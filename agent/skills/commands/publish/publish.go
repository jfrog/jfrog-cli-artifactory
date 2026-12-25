package publish

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jfrog/build-info-go/entities"
	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/common"
	"github.com/jfrog/jfrog-cli-core/v2/artifactory/utils"
	"github.com/jfrog/jfrog-cli-core/v2/common/build"
	pluginsCommon "github.com/jfrog/jfrog-cli-core/v2/plugins/common"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/artifactory"
	"github.com/jfrog/jfrog-client-go/artifactory/services"
	rtServicesUtils "github.com/jfrog/jfrog-client-go/artifactory/services/utils"
	"github.com/jfrog/jfrog-client-go/utils/io/content"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

type PublishCommand struct {
	serverDetails       *config.ServerDetails
	repoKey             string
	skillDir            string
	version             string
	signingKey          string
	keyAlias            string
	quiet               bool
	skipScan            bool
	autoDeleteOnFailure bool
	buildConfiguration  *build.BuildConfiguration
	// repoUnresolved is set when a virtual repository did not show its default deployment repository, so the
	// repository that stores the file is known only after the upload.
	repoUnresolved bool
}

func NewPublishCommand() *PublishCommand {
	return &PublishCommand{}
}

func (pc *PublishCommand) SetServerDetails(details *config.ServerDetails) *PublishCommand {
	pc.serverDetails = details
	return pc
}

func (pc *PublishCommand) SetRepoKey(repoKey string) *PublishCommand {
	pc.repoKey = repoKey
	return pc
}

func (pc *PublishCommand) SetSkillDir(dir string) *PublishCommand {
	pc.skillDir = dir
	return pc
}

func (pc *PublishCommand) SetVersion(version string) *PublishCommand {
	pc.version = version
	return pc
}

func (pc *PublishCommand) SetSigningKey(path string) *PublishCommand {
	pc.signingKey = path
	return pc
}

func (pc *PublishCommand) SetKeyAlias(alias string) *PublishCommand {
	pc.keyAlias = alias
	return pc
}

func (pc *PublishCommand) SetQuiet(quiet bool) *PublishCommand {
	pc.quiet = quiet
	return pc
}

func (pc *PublishCommand) SetSkipScan(skip bool) *PublishCommand {
	pc.skipScan = skip
	return pc
}

func (pc *PublishCommand) SetAutoDeleteOnFailure(autoDelete bool) *PublishCommand {
	pc.autoDeleteOnFailure = autoDelete
	return pc
}

func (pc *PublishCommand) SetBuildConfiguration(buildConfig *build.BuildConfiguration) *PublishCommand {
	pc.buildConfiguration = buildConfig
	return pc
}

func (pc *PublishCommand) ServerDetails() (*config.ServerDetails, error) {
	return pc.serverDetails, nil
}

func (pc *PublishCommand) CommandName() string {
	return "skills_publish"
}

func (pc *PublishCommand) Run() error {
	meta, err := ParseSkillMeta(pc.skillDir)
	if err != nil {
		return err
	}

	slug := meta.Name
	if err := agentcommon.ValidateSlug(slug); err != nil {
		return err
	}

	if err := pc.checkRepoClass(); err != nil {
		return err
	}

	version := pc.version
	if version == "" {
		version = meta.Version
	}
	if version == "" {
		version, err = pc.resolveMissingVersion(slug)
		if err != nil {
			return err
		}
	}

	if err := agentcommon.ValidateSemver(version); err != nil {
		return err
	}

	version, err = pc.resolveVersionCollision(slug, version)
	if err != nil {
		return err
	}

	if meta.Version != "" && meta.Version != version {
		if updateErr := UpdateSkillMetaVersion(pc.skillDir, version); updateErr != nil {
			return fmt.Errorf("failed to update SKILL.md version: %w", updateErr)
		}
		log.Info(fmt.Sprintf("Updated SKILL.md version from '%s' to '%s'", meta.Version, version))
	}

	log.Info(fmt.Sprintf("Publishing skill '%s' version '%s'", slug, version))

	zipPath, zipTmpDir, sha256Hex, err := pc.resolveZip(slug, version)
	// The temp dir is created before the archive is written, so it can exist even
	// when the write fails. Register cleanup before checking err.
	defer func() {
		if zipTmpDir != "" {
			_ = os.RemoveAll(zipTmpDir) // best-effort temp cleanup after upload
		}
	}()
	if err != nil {
		return err
	}
	if sha256Hex == "" {
		// Prebuilt zips bypass the streaming hasher; hash on disk in that case.
		if sha256Hex, err = agentcommon.ComputeSHA256(zipPath); err != nil {
			return fmt.Errorf("failed to compute SHA256: %w", err)
		}
	}

	collectBuildInfo := false
	if pc.buildConfiguration != nil {
		collectBuildInfo, err = pc.buildConfiguration.IsCollectBuildInfo()
		if err != nil {
			return err
		}
		if collectBuildInfo && pc.buildConfiguration.GetModule() == "" {
			pc.buildConfiguration.SetModule(slug)
		}
	}

	// The upload goes to the given key. A virtual repository stores the file in its default deployment repository.
	// Evidence and the Xray scan belong to the stored file, so they use that repository.
	storedRepo := pc.storageRepo()

	target := fmt.Sprintf("%s/%s/%s/", pc.repoKey, slug, version)
	artifactsDetailsReader, err := pc.upload(zipPath, target, collectBuildInfo)
	if err != nil {
		return fmt.Errorf("upload failed: %w", err)
	}
	if artifactsDetailsReader != nil {
		defer func() { _ = artifactsDetailsReader.Close() }()
		buildArtifacts, err := rtServicesUtils.ConvertArtifactsDetailsToBuildInfoArtifacts(artifactsDetailsReader)
		if err != nil {
			return fmt.Errorf("failed to convert artifacts for build-info: %w", err)
		}
		if err := build.PopulateBuildArtifactsAsPartials(buildArtifacts, pc.buildConfiguration, entities.Generic); err != nil {
			return fmt.Errorf("failed to save build-info partials: %w", err)
		}
	}

	zipName := filepath.Base(zipPath)
	storedRepo = pc.resolveStoredRepo(storedRepo, slug, version, zipName)

	log.Info("Upload complete. Attaching evidence...")
	// The upload is flat, so the artifact keeps the zip's base name. Prebuilt zips
	// use a different name than generated ones, so derive it instead of rebuilding it.
	pc.attachEvidence(slug, version, sha256Hex, fmt.Sprintf("%s/%s/%s/%s", storedRepo, slug, version, zipName))

	// Post-publish Xray scan gate check
	artifactPath := fmt.Sprintf("%s/%s/%s", slug, version, zipName)
	if err := common.CheckXrayGate(common.XrayGateParams{
		ServerDetails:       pc.serverDetails,
		RepoKey:             storedRepo,
		ArtifactPath:        artifactPath,
		Slug:                slug,
		Version:             version,
		SkipScan:            pc.skipScan,
		AutoDeleteOnFailure: pc.autoDeleteOnFailure,
		Quiet:               pc.quiet,
	}); err != nil {
		return err
	}

	log.Info(fmt.Sprintf("Skill '%s' version '%s' published successfully.", slug, version))
	return nil
}

// checkRepoClass fails before any upload when the repository is a remote repository: it only caches skills from
// GitHub and cannot receive a file. When the class cannot be read, it does not block: the server answers the upload.
func (pc *PublishCommand) checkRepoClass() error {
	class, _, ok := agentcommon.LookupRepoClass(pc.serverDetails, pc.repoKey)
	if ok && class == "remote" {
		return fmt.Errorf("cannot publish to remote repository '%s': a remote repository only caches skills from GitHub, publish to a local repository, or to a virtual repository that has a default deployment repository", pc.repoKey)
	}
	return nil
}

// storageRepo returns the repository that holds the published file: the default deployment repository of a
// virtual repository, or the repository itself. When a virtual repository does not show its default deployment
// repository, it warns that evidence and the Xray scan may be skipped, and returns the given key.
func (pc *PublishCommand) storageRepo() string {
	sm, err := utils.CreateServiceManager(pc.serverDetails, 3, 0, false)
	if err != nil {
		log.Debug("Could not create a service manager to read the repository settings:", err.Error())
		return pc.repoKey
	}
	repo, err := agentcommon.ResolveDeploymentRepo(sm, pc.repoKey)
	switch {
	case errors.Is(err, agentcommon.ErrNoDeploymentRepo):
		pc.repoUnresolved = true
		log.Warn(fmt.Sprintf("Could not find the default deployment repository of virtual repository '%s'. Either none is set, or you cannot see it (it is shown only to users with update permission). If none is set, the upload fails. Evidence and the Xray scan check may be skipped.", pc.repoKey))
	case err != nil:
		log.Debug(fmt.Sprintf("Could not read the settings of repository '%s': %s", pc.repoKey, err.Error()))
	case repo != pc.repoKey:
		log.Debug(fmt.Sprintf("Virtual repository '%s': the file is stored in '%s'.", pc.repoKey, repo))
	}
	return repo
}

// resolveStoredRepo returns the repository that holds the uploaded file. It is the given repository, unless a
// virtual repository did not show its default deployment repository: then the server is asked after the upload.
func (pc *PublishCommand) resolveStoredRepo(storedRepo, slug, version, zipName string) string {
	if !pc.repoUnresolved {
		return storedRepo
	}
	return pc.storedRepoAfterUpload(slug, version, zipName)
}

// storedRepoAfterUpload finds the repository that holds the uploaded file with an AQL search. The storage API does
// not help here: read through a virtual repository, it names the virtual repository. The search names the member
// repository, so the evidence and the Xray scan check use it, as they do for a user who sees the default
// deployment repository. The newest match is the file just uploaded. When the search fails or finds nothing, it
// returns the given key and the checks behave as before.
func (pc *PublishCommand) storedRepoAfterUpload(slug, version, zipName string) string {
	serviceManager, err := utils.CreateServiceManager(pc.serverDetails, 3, 0, false)
	if err != nil {
		log.Debug("Could not create a service manager to find the repository of the file:", err.Error())
		return pc.repoKey
	}
	name, nameErr := json.Marshal(zipName)
	path, pathErr := json.Marshal(slug + "/" + version)
	if nameErr != nil || pathErr != nil {
		return pc.repoKey
	}
	query := fmt.Sprintf(`items.find({"name":%s,"path":%s}).include("repo").sort({"$desc":["created"]}).limit(1)`, name, path)
	reader, err := serviceManager.Aql(query)
	if err != nil {
		log.Debug(fmt.Sprintf("Could not search for the repository that holds the file in '%s': %s", pc.repoKey, err.Error()))
		return pc.repoKey
	}
	defer func() { _ = reader.Close() }() // read-side close: the answer is already read
	var answer struct {
		Results []struct {
			Repo string `json:"repo"`
		} `json:"results"`
	}
	if err := json.NewDecoder(reader).Decode(&answer); err != nil || len(answer.Results) == 0 || answer.Results[0].Repo == "" {
		log.Debug(fmt.Sprintf("Could not find the repository that holds the file in '%s'.", pc.repoKey))
		return pc.repoKey
	}
	log.Debug(fmt.Sprintf("Virtual repository '%s': the file is stored in '%s'.", pc.repoKey, answer.Results[0].Repo))
	return answer.Results[0].Repo
}

// resolveMissingVersion handles the case where neither --version nor SKILL.md frontmatter
// provides a version. It delegates to the common version resolver and adds skills-specific validation.
func (pc *PublishCommand) resolveMissingVersion(slug string) (string, error) {
	newVersion, err := agentcommon.ResolveMissingVersion(agentcommon.ResolveMissingVersionOpts{
		ServerDetails: pc.serverDetails,
		RepoKey:       pc.repoKey,
		Slug:          slug,
		Quiet:         pc.quiet,
		ListVersions: func(sd *config.ServerDetails, repo, s string) ([]agentcommon.PublishableVersion, error) {
			versions, err := common.ListVersions(sd, repo, s)
			if err != nil {
				return nil, err
			}
			// Convert SkillVersion to PublishableVersion
			result := make([]agentcommon.PublishableVersion, len(versions))
			for i, v := range versions {
				result[i] = agentcommon.PublishableVersion{Version: v.Version}
			}
			return result, nil
		},
	})
	if err != nil {
		return "", err
	}

	// Skills-specific validation for path traversal
	if strings.Contains(newVersion, "..") || strings.ContainsAny(newVersion, "/\\") {
		return "", fmt.Errorf("invalid version '%s': contains path traversal characters", newVersion)
	}

	return newVersion, nil
}

// resolveVersionCollision checks whether the given version already exists in Artifactory.
// In interactive mode it lets the user pick: overwrite, enter a new version, or abort.
// In quiet/CI mode it fails hard so pipelines don't silently overwrite artifacts.
func (pc *PublishCommand) resolveVersionCollision(slug, version string) (string, error) {
	exists, err := common.VersionExists(pc.serverDetails, pc.repoKey, slug, version)
	if err != nil {
		log.Debug("Could not check version existence:", err.Error())
		return version, nil
	}
	if !exists {
		return version, nil
	}

	if pc.quiet {
		return "", fmt.Errorf("version %s of skill '%s' already exists. Use a different version or remove the existing one", version, slug)
	}

	log.Warn(fmt.Sprintf("Version %s of skill '%s' already exists in repository '%s'.", version, slug, pc.repoKey))
	fmt.Println("Choose an action:")
	fmt.Println("  [o] Overwrite the existing version")
	fmt.Println("  [n] Enter a new version")
	fmt.Println("  [a] Abort")

	input, err := agentcommon.PromptLine("Your choice (o/n/a): ")
	if err != nil {
		return "", err
	}
	choice := strings.ToLower(input)

	switch choice {
	case "o":
		log.Info(fmt.Sprintf("Overwriting version %s...", version))
		return version, nil
	case "n":
		newVersion, err := agentcommon.PromptLine("Enter new version: ")
		if err != nil {
			return "", err
		}
		if newVersion == "" {
			return "", fmt.Errorf("no version provided, aborting")
		}
		if err := agentcommon.ValidateSemver(newVersion); err != nil {
			return "", err
		}
		return pc.resolveVersionCollision(slug, newVersion)
	default:
		return "", fmt.Errorf("publish aborted by user")
	}
}

// resolveZip locates or builds the publish zip and, when it was built locally,
// also returns the temp directory holding the zip and its SHA256 (computed in the
// same pass as the write). zipTmpDir is empty for prebuilt zips; callers should
// defer os.RemoveAll(zipTmpDir) when non-empty, including on error, because the
// temp directory is created before the archive is written. The result order mirrors
// agentcommon.ZipPublishBundle so the values cannot be transposed on their way out.
func (pc *PublishCommand) resolveZip(slug, version string) (zipPath, zipTmpDir, sha256Hex string, err error) {
	if agentcommon.IsPrebuiltPublishZip(pc.skillDir, slug, version) {
		prebuiltPath := agentcommon.PrebuiltPublishZipPath(pc.skillDir, slug, version)
		log.Info("Using pre-built zip:", prebuiltPath)
		return prebuiltPath, "", "", nil
	}

	return agentcommon.ZipPublishBundle(agentcommon.ZipPublishOptions{
		SourceDir:      pc.skillDir,
		Slug:           slug,
		Version:        version,
		TempDirPrefix:  "skill-publish-",
		ContentLabel:   "skill",
		HashWhileWrite: true,
	})
}

// uploadRetries is the number of times a failed upload is tried again, after the first attempt.
const uploadRetries = 3

// uploadRetryWait is the wait before a retry: 1 s, 2 s, then 4 s. A test replaces it.
var uploadRetryWait = func(attempt int) time.Duration { return time.Second << attempt }

// upload sends the zip. A failure that cannot pass on a second try (a status below 500, except 429: no permission,
// no such repository, a repository that refuses the file, or an error of the CLI itself) is returned at once.
// jfrog-client-go retries every failed upload, so the retries are done here, with the client set to none.
func (pc *PublishCommand) upload(zipPath, target string, collectBuildInfo bool) (*content.ContentReader, error) {
	for attempt := 0; ; attempt++ {
		reader, err := pc.uploadOnce(zipPath, target, collectBuildInfo)
		if err == nil || attempt >= uploadRetries || !isRetryableUploadError(err) {
			return reader, err
		}
		log.Warn(fmt.Sprintf("Upload failed (%s). Trying again (%d of %d).", firstLine(err.Error()), attempt+1, uploadRetries))
		time.Sleep(uploadRetryWait(attempt))
	}
}

// isRetryableUploadError reports whether a second try can succeed: a server error, a rate limit, or a network
// error. A failure without an HTTP status that is not a network error comes from the CLI itself, and it fails at once.
func isRetryableUploadError(err error) bool {
	if status, ok := agentcommon.HTTPStatusOf(err); ok {
		return status >= http.StatusInternalServerError || status == http.StatusTooManyRequests
	}
	return isNetworkError(err)
}

// networkErrorTexts are parts of the text of a network error. jfrog-client-go can return the error as text only.
var networkErrorTexts = []string{"connection reset", "connection refused", "connection aborted", "forcibly closed",
	"broken pipe", "unexpected eof", "timeout", "timed out", "no such host", "tls handshake", "i/o"}

func isNetworkError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	text := strings.ToLower(err.Error())
	for _, part := range networkErrorTexts {
		if strings.Contains(text, part) {
			return true
		}
	}
	return text == "eof" || strings.HasSuffix(text, ": eof")
}

// firstLine returns the text up to the first line break, so that a retry message does not repeat a JSON body.
func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// uploadOnce makes one upload attempt. The client retry is set to none, because upload decides which failures to repeat.
func (pc *PublishCommand) uploadOnce(zipPath, target string, collectBuildInfo bool) (*content.ContentReader, error) {
	serviceManager, err := utils.CreateUploadServiceManager(pc.serverDetails, 1, 0, 0, false, nil)
	if err != nil {
		return nil, err
	}

	uploadParams := services.NewUploadParams()
	uploadParams.Pattern = zipPath
	uploadParams.Target = target
	uploadParams.Flat = true

	if collectBuildInfo {
		if pc.buildConfiguration == nil {
			return nil, fmt.Errorf("build-info collection requested, but build configuration is nil")
		}
		buildProps, err := build.CreateBuildPropsFromConfiguration(pc.buildConfiguration)
		if err != nil {
			return nil, err
		}
		uploadParams.BuildProps = buildProps

		summary, err := serviceManager.UploadFilesWithSummary(artifactory.UploadServiceOptions{}, uploadParams)
		if err != nil {
			return nil, err
		}
		if summary != nil {
			if summary.TransferDetailsReader != nil {
				_ = summary.TransferDetailsReader.Close()
			}
			return summary.ArtifactsDetailsReader, nil
		}
		return nil, nil
	}

	_, _, err = serviceManager.UploadFiles(artifactory.UploadServiceOptions{}, uploadParams)
	return nil, err
}

func (pc *PublishCommand) attachEvidence(slug, version, sha256Hex, subjectRepoPath string) {
	// Flags take precedence over environment variables
	keyPath := pc.signingKey
	if keyPath == "" {
		keyPath = os.Getenv("EVD_SIGNING_KEY_PATH")
	}
	if keyPath == "" {
		keyPath = os.Getenv("JFROG_CLI_SIGNING_KEY")
	}

	alias := pc.keyAlias
	if alias == "" {
		alias = os.Getenv("EVD_KEY_ALIAS")
	}

	if keyPath == "" {
		log.Info("No signing key configured. Provide --signing-key flag or set EVD_SIGNING_KEY_PATH env var. Skipping evidence creation.")
		return
	}

	tmpDir, err := os.MkdirTemp("", "skill-evidence-*")
	if err != nil {
		log.Warn("Failed to create temp dir for evidence:", err.Error())
		return
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()

	predicatePath, err := GeneratePredicateFile(tmpDir, slug, version)
	if err != nil {
		log.Warn("Failed to generate predicate:", err.Error())
		return
	}

	markdownPath, err := GenerateMarkdownFile(tmpDir, slug, version)
	if err != nil {
		log.Warn("Failed to generate attestation markdown:", err.Error())
		return
	}

	opts := agentcommon.CreateEvidenceOpts{
		SubjectRepoPath: subjectRepoPath,
		SubjectSHA256:   sha256Hex,
		PredicatePath:   predicatePath,
		PredicateType:   predicateTypePublishAttestation,
		MarkdownPath:    markdownPath,
		KeyPath:         keyPath,
		KeyAlias:        alias,
	}

	// Suppress the evidence library's internal error/warn logs during this call.
	// On 403 (license issue), they are noise — we handle the error ourselves below.
	err = agentcommon.WithSuppressedLogs(func() error {
		return agentcommon.CreateEvidence(pc.serverDetails, opts)
	})
	if err != nil {
		if agentcommon.IsEvidenceLicenseError(err) {
			log.Info("Evidence not attached: evidence requires an Enterprise+ license. Skill upload succeeded.")
		} else {
			log.Warn("Evidence creation failed (skill upload succeeded):", err.Error())
		}
		return
	}

	log.Info("Evidence successfully attached.")
}

// RunPublish is the CLI action for `jf agent skills publish`.
func RunPublish(c *components.Context) error {
	if c.GetNumberOfArgs() < 1 {
		return fmt.Errorf("usage: jf agent skills publish <path-to-skill-folder> [--repo <repo>] [options]")
	}

	skillDir := c.GetArgumentAt(0)
	absDir, err := filepath.Abs(skillDir)
	if err != nil {
		return fmt.Errorf("invalid skill path: %w", err)
	}

	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("skill path '%s' is not a valid directory", skillDir)
	}

	serverDetails, err := agentcommon.GetServerDetails(c)
	if err != nil {
		return err
	}

	quiet := agentcommon.IsQuiet(c)
	repoKey, err := agentcommon.ResolveRepo(serverDetails, c.GetStringFlagValue("repo"), quiet, common.PublishRepoOptions())
	if err != nil {
		return err
	}

	buildConfig, err := pluginsCommon.CreateBuildConfigurationWithModule(c)
	if err != nil {
		return err
	}

	cmd := NewPublishCommand().
		SetServerDetails(serverDetails).
		SetRepoKey(repoKey).
		SetSkillDir(absDir).
		SetVersion(c.GetStringFlagValue("version")).
		SetSigningKey(c.GetStringFlagValue("signing-key")).
		SetKeyAlias(c.GetStringFlagValue("key-alias")).
		SetQuiet(quiet).
		SetSkipScan(c.GetBoolFlagValue("skip-scan")).
		SetAutoDeleteOnFailure(c.GetBoolFlagValue("auto-delete-on-failure")).
		SetBuildConfiguration(buildConfig)

	return cmd.Run()
}
