package buildinfo

import (
	"fmt"
	"strings"
	"time"

	buildinfo "github.com/jfrog/build-info-go/entities"
	"github.com/jfrog/jfrog-cli-artifactory/artifactory/commands/generic"
	"github.com/jfrog/jfrog-cli-core/v2/common/spec"
	"github.com/jfrog/jfrog-client-go/artifactory"
	"github.com/jfrog/jfrog-client-go/artifactory/services"
	clientutils "github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	"github.com/jfrog/jfrog-client-go/auth"
	"github.com/jfrog/jfrog-client-go/http/jfroghttpclient"
	"github.com/jfrog/jfrog-client-go/utils/io/content"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

const maxRetries = 3

// retryDelayBase is the base delay between retries. Exposed as a var so tests can zero it out.
var retryDelayBase = time.Second

// constructPresentArtifactPath returns "repo/path" when OriginalDeploymentRepo is present,
// or "" when it is missing (caller routes those to the build-artifacts search).
func constructPresentArtifactPath(artifact buildinfo.Artifact) string {
	if artifact.OriginalDeploymentRepo == "" {
		return ""
	}
	if artifact.Path != "" {
		return artifact.OriginalDeploymentRepo + "/" + strings.TrimPrefix(artifact.Path, "/")
	}
	if artifact.Name != "" {
		return artifact.OriginalDeploymentRepo + "/" + artifact.Name
	}
	return ""
}

// propsOutcome reports the result of a lookup-and-tag step.
type propsOutcome struct {
	// found is the number of items the lookup returned (the highest over the attempts).
	found int
	// tagged is the highest SetProps success count over the attempts.
	tagged int
	// err is the last lookup or SetProps error. It is nil when the step ended without an error.
	err error
	// lookupFailed is true when the last attempt ended in a lookup error rather than a result.
	lookupFailed bool
}

// extractArtifactPaths splits build-info artifacts into de-duplicated direct paths
// (OriginalDeploymentRepo present, first-seen order preserved) and a count of de-duplicated artifacts
// missing it (routed to the build-artifacts search). Missing artifacts are keyed on Path and Name, so
// an artifact listed in several modules counts once.
func extractArtifactPaths(bi *buildinfo.BuildInfo) (present []string, missingCount int) {
	seenPresent := make(map[string]struct{})
	seenMissing := make(map[string]struct{})
	for _, m := range bi.Modules {
		for _, a := range m.Artifacts {
			p := constructPresentArtifactPath(a)
			if p == "" {
				key := a.Path + "|" + a.Name + "|" + a.Sha1
				if _, duplicate := seenMissing[key]; !duplicate {
					seenMissing[key] = struct{}{}
					missingCount++
				}
				continue
			}
			if _, duplicate := seenPresent[p]; duplicate {
				continue
			}
			seenPresent[p] = struct{}{}
			present = append(present, p)
		}
	}
	return present, missingCount
}

// setPropsOnArtifacts sets properties on artifacts with known exact paths and reports the outcome.
// Its found count is compared by the caller with len(artifactPaths) to detect paths the search missed.
func setPropsOnArtifacts(servicesManager artifactory.ArtifactoryServicesManager, artifactPaths []string, props string) propsOutcome {
	if len(artifactPaths) == 0 {
		return propsOutcome{}
	}
	return setPropsViaSpecSearch(servicesManager, buildSpecFromPaths(artifactPaths), props)
}

// setPropsViaBuildSearch resolves the build's artifacts through the dedicated build-artifacts API
// (indexed, no AQL JOINs, no OriginalDeploymentRepo dependency) and sets VCS properties on them.
// Used for artifacts missing OriginalDeploymentRepo, and as the fallback when the exact-path search
// misses artifacts (e.g. Maven SNAPSHOTs, stored under a timestamped name). Never fails the build:
// the result is reported through the outcome. Missing build name/number tags nothing.
func setPropsViaBuildSearch(servicesManager artifactory.ArtifactoryServicesManager, buildName, buildNumber, project, props string) propsOutcome {
	if buildName == "" || buildNumber == "" {
		log.Debug("CI VCS: build name/number missing, skipping build-search tagging")
		return propsOutcome{}
	}
	return setPropsFromSearchWithRetry(servicesManager, func() (*content.ContentReader, error) {
		return resolveBuildArtifacts(servicesManager, buildName, buildNumber, project)
	}, props)
}

// managerCommonConf adapts a services manager to the CommonConf the build-artifacts API expects,
// reusing the manager's already-configured HTTP client instead of building a new one.
type managerCommonConf struct {
	servicesManager artifactory.ArtifactoryServicesManager
}

func (c managerCommonConf) GetArtifactoryDetails() auth.ServiceDetails {
	return c.servicesManager.GetConfig().GetServiceDetails()
}

func (c managerCommonConf) GetJfrogHttpClient() *jfroghttpclient.JfrogHttpClient {
	return c.servicesManager.Client()
}

// resolveBuildArtifacts fetches a build's artifacts from the dedicated build-artifacts API.
// A spec-based build search would additionally fetch properties and checksums through AQL, which
// SetProps never reads. Declared as a var so tests can substitute it without a live Artifactory.
var resolveBuildArtifacts = func(servicesManager artifactory.ArtifactoryServicesManager, buildName, buildNumber, project string) (*content.ContentReader, error) {
	builds := []clientutils.Build{{BuildName: buildName, BuildNumber: buildNumber}}
	return clientutils.GetBuildArtifacts(builds, project, managerCommonConf{servicesManager})
}

// setPropsViaSpecSearch searches the given spec, sets props on the results and reports the outcome.
func setPropsViaSpecSearch(sm artifactory.ArtifactoryServicesManager, specFiles *spec.SpecFiles, props string) propsOutcome {
	return setPropsFromSearchWithRetry(sm, func() (*content.ContentReader, error) {
		return generic.SearchItems(specFiles, sm)
	}, props)
}

// setPropsFromSearchWithRetry resolves artifacts through searchArtifacts and sets props on them,
// with exponential-backoff retry. Stops early on 404 or 403-after-first-retry from SetProps.
// Never fails the build: it returns an outcome with the highest number of items a lookup returned
// (found), the highest SetProps success count over the attempts (tagged) and the last lookup or
// SetProps error (err, nil when the final attempt succeeded or the search came back empty).
// Each call can sleep up to 3s across its retries. When the exact-path search fails on every attempt,
// the build-artifacts fallback runs its own retries, so the worst-case backoff is about 6s.
func setPropsFromSearchWithRetry(sm artifactory.ArtifactoryServicesManager, searchArtifacts func() (*content.ContentReader, error), props string) propsOutcome {
	closeReader := func(r *content.ContentReader) {
		if err := r.Close(); err != nil {
			log.Debug("CI VCS: failed to close search reader:", err)
		}
	}
	var outcome propsOutcome
	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(retryDelayBase * time.Duration(1<<(attempt-1)))
		}
		reader, err := searchArtifacts()
		if err != nil {
			// generic.SearchItems can return a merged reader together with the error.
			if reader != nil {
				closeReader(reader)
			}
			// generic.SearchItems wraps all SearchFiles errors into a generic message,
			// so HTTP status codes (404, 403) cannot be detected here — always retry.
			outcome.err = err
			outcome.lookupFailed = true
			continue
		}
		length, err := reader.Length()
		if err != nil {
			log.Debug("CI VCS: failed to read search result length:", err)
			closeReader(reader)
			outcome.err = err
			outcome.lookupFailed = true
			continue
		}
		outcome.lookupFailed = false
		outcome.found = max(outcome.found, length)
		if length == 0 {
			closeReader(reader)
			outcome.err = nil
			return outcome
		}
		successCount, err := sm.SetProps(services.PropsParams{Reader: reader, Props: props, UseDebugLogs: true})
		closeReader(reader)
		outcome.tagged = max(outcome.tagged, successCount)
		outcome.err = err
		if err == nil {
			log.Debug("CI VCS: set properties on", successCount, "artifacts")
			return outcome
		}
		if is404Error(err) {
			return outcome
		}
		if is403Error(err) && attempt >= 1 {
			return outcome
		}
	}
	if outcome.err != nil {
		log.Debug("CI VCS: failed to set properties after retries:", outcome.err)
	}
	return outcome
}

// warnIfUntagged logs one warning when fewer artifacts were tagged than the build info lists.
func warnIfUntagged(total, tagged int, lastErr error) {
	if tagged >= total {
		return
	}
	msg := fmt.Sprintf("CI VCS: %d of %d artifacts were not tagged with VCS properties. "+
		"Likely causes: missing Annotate permission on the target repository, or the artifact was not found in the repository.",
		total-tagged, total)
	if lastErr != nil {
		msg += " Last error: " + lastErr.Error()
	}
	log.Warn(msg)
}

// buildSpecFromPaths creates a SpecFiles object from artifact paths for search-based resolution.
func buildSpecFromPaths(artifactPaths []string) *spec.SpecFiles {
	specFiles := &spec.SpecFiles{Files: make([]spec.File, 0, len(artifactPaths))}
	for _, artifactPath := range artifactPaths {
		specFiles.Files = append(specFiles.Files, spec.File{Pattern: artifactPath})
	}
	return specFiles
}

// is404Error checks if the error indicates a 404 Not Found response.
func is404Error(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "404") ||
		strings.Contains(errStr, "not found")
}

// is403Error checks if the error indicates a 403 Forbidden response.
func is403Error(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "403") ||
		strings.Contains(errStr, "forbidden")
}
