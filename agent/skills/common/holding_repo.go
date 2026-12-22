package common

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-core/v2/artifactory/utils"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/utils/errorutils"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

const maxVirtualDepth = 3

// repoLookup reads repositories. It is a struct of functions, so that tests can replace the server.
type repoLookup struct {
	// details returns the class (local, remote, virtual) and the members of a virtual repository.
	details func(repoKey string) (class string, members []string, err error)
	// fileSHA256 returns the SHA-256 of the file. exists is false (with no error) when the file is not in the
	// repository. Any other failure of the lookup is returned as an error.
	fileSHA256 func(repoPath string) (sha256 string, exists bool, err error)
}

// holder is a repository that holds the zip of the skill, with the SHA-256 of that zip.
type holder struct {
	repo   string
	sha256 string
}

// ErrEvidenceZipMismatch means that no repository holds a zip with the SHA-256 of the zip that was installed.
// The evidence of another zip must never count for the installed one.
var ErrEvidenceZipMismatch = errors.New("the zip in the repository is not the zip that was installed")

// ResolveHoldingRepo returns the repository where the evidence of a local skill is stored.
// For a virtual repository, it returns the member repository that holds the skill zip. The member must hold
// the zip with installedSHA256, the SHA-256 of the zip that was installed, so that the evidence belongs to the
// installed bytes. When a repository holds the skill zip but none has that SHA-256 (or the SHA-256 is unknown),
// it returns ErrEvidenceZipMismatch. When no repository holds the zip (for example a remote repository), it
// returns repoKey. When a repository or a file cannot be read, it returns that error: the evidence must not be
// looked up in a repository that was not checked.
func ResolveHoldingRepo(serverDetails *config.ServerDetails, repoKey, slug, version, installedSHA256 string) (string, error) {
	sm, err := utils.CreateServiceManager(serverDetails, 3, 0, false)
	if err != nil {
		return "", fmt.Errorf("could not look up the repository of the evidence: %w", err)
	}
	lookup := repoLookup{
		details: func(key string) (string, []string, error) {
			return agentcommon.RepoClassAndMembers(sm, key)
		},
		fileSHA256: func(repoPath string) (string, bool, error) {
			info, err := sm.FileInfo(repoPath)
			if err != nil {
				var httpErr *errorutils.HttpResponseError
				if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound {
					return "", false, nil
				}
				return "", false, err
			}
			return info.Checksums.Sha256, true, nil
		},
	}
	return resolveHoldingRepo(lookup, repoKey, slug, version, installedSHA256)
}

func resolveHoldingRepo(lookup repoLookup, repoKey, slug, version, installedSHA256 string) (string, error) {
	holders, err := findHolders(lookup, repoKey, slug, version, 0)
	if err != nil {
		return "", err
	}
	if len(holders) == 0 {
		return repoKey, nil
	}
	if installedSHA256 != "" {
		for _, candidate := range holders {
			if strings.EqualFold(candidate.sha256, installedSHA256) {
				if candidate.repo != repoKey {
					log.Debug(fmt.Sprintf("Virtual repository %q: the installed skill zip is in member %q. Looking up evidence there.", repoKey, candidate.repo))
				}
				return candidate.repo, nil
			}
		}
	}
	return "", fmt.Errorf("%w: no member of '%s' holds a zip of %s %s with the SHA-256 of the installed zip", ErrEvidenceZipMismatch, repoKey, slug, version)
}

// findHolders lists the repositories that hold the skill zip, in the member order of the virtual repository.
// It fails when a repository or a file cannot be read, so that a repository that was not checked is never skipped.
func findHolders(lookup repoLookup, repoKey, slug, version string, depth int) ([]holder, error) {
	class, members, err := lookup.details(repoKey)
	if err != nil {
		return nil, fmt.Errorf("could not read repository %q: %w", repoKey, err)
	}
	if class == "remote" {
		return nil, nil // A remote repository holds GitHub skills only. Do not ask it for a local file.
	}
	if class != "virtual" {
		sha, exists, err := lookup.fileSHA256(fmt.Sprintf("%s/%s/%s/%s-%s.zip", repoKey, slug, version, slug, version))
		if err != nil {
			return nil, fmt.Errorf("could not read the skill zip in repository %q: %w", repoKey, err)
		}
		if exists {
			return []holder{{repo: repoKey, sha256: sha}}, nil
		}
		return nil, nil
	}
	if depth >= maxVirtualDepth {
		// Do not report "no holder" for a repository that was not read: the evidence lookup would then use the virtual key.
		return nil, fmt.Errorf("virtual repository %q is nested deeper than %d levels, so the repository of the skill zip cannot be found. Use --repo with a member repository or a shallower virtual repository", repoKey, maxVirtualDepth)
	}
	var holders []holder
	for _, member := range members {
		found, err := findHolders(lookup, member, slug, version, depth+1)
		if err != nil {
			return nil, err
		}
		holders = append(holders, found...)
	}
	return holders, nil
}
