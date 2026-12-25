package install

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	prompt "github.com/c-bata/go-prompt"
	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/common"
	"github.com/jfrog/jfrog-cli-core/v2/artifactory/utils"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-cli-core/v2/utils/coreutils"
	"github.com/jfrog/jfrog-cli-core/v2/utils/ioutils"
	"github.com/jfrog/jfrog-client-go/artifactory/services"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// gitHubZipLimits bound a skill from GitHub, which is content from a third party. They are the limits of
// the "skills" tool of Vercel (npx skills): 25 MiB after extraction and 1000 files.
var gitHubZipLimits = agentcommon.ExtractLimits{MaxFiles: 1000, MaxTotalBytes: 25 * 1024 * 1024}

// InstallCommand installs a skill for configured agents or legacy --path (update).
type InstallCommand struct {
	serverDetails *config.ServerDetails
	repoKey       string
	slug          string
	version       string
	agents        []common.AgentSpec
	scope         agentcommon.InstallScope
	projectDir    string // project root for project scope (--project-dir)
	// installPath is the base directory for jf agent skills install --path. The skill is installed at
	// <installPath>/<slug> and takes precedence over --harness / --project-dir / --global.
	installPath string
	format      string
	quiet       bool
	// explicitTargets, when set, overrides resolveAgentTargetDirectories (used by skills update).
	explicitTargets []common.AgentTarget
	suppressSummary bool
	// GitHub skills (served by a Skills remote or a virtual repository with a GitHub remote member).
	// A skill with a source is a GitHub skill; its version is the commit. A skill without one is local.
	source string // owner/repo
	tag    string
	commit string
	// requestedRef records what the user asked for (tag or commit); empty means default branch.
	requestedRef string
	// label is the version label sent by the server for a GitHub skill; it can be empty.
	label string
	// allowGitHub is --allow-github-install: use a cached GitHub skill without --source and without asking.
	allowGitHub bool
}

func NewInstallCommand() *InstallCommand {
	return &InstallCommand{scope: agentcommon.InstallScopeProject}
}

func (ic *InstallCommand) SetServerDetails(details *config.ServerDetails) *InstallCommand {
	ic.serverDetails = details
	return ic
}

func (ic *InstallCommand) SetRepoKey(repoKey string) *InstallCommand {
	ic.repoKey = repoKey
	return ic
}

func (ic *InstallCommand) SetSlug(slug string) *InstallCommand {
	ic.slug = slug
	return ic
}

func (ic *InstallCommand) SetVersion(version string) *InstallCommand {
	ic.version = version
	return ic
}

func (ic *InstallCommand) SetAgents(agents []common.AgentSpec) *InstallCommand {
	ic.agents = agents
	return ic
}

// SetGlobal sets global vs project scope.
func (ic *InstallCommand) SetGlobal(isGlobal bool) *InstallCommand {
	if isGlobal {
		ic.scope = agentcommon.InstallScopeGlobal
	} else {
		ic.scope = agentcommon.InstallScopeProject
	}
	return ic
}

// SetProjectDir sets absolute project root for project scope.
func (ic *InstallCommand) SetProjectDir(projectRoot string) *InstallCommand {
	ic.projectDir = projectRoot
	return ic
}

// SetSource sets the GitHub owner/repo; a skill with a source is installed with the GitHub download.
func (ic *InstallCommand) SetSource(source string) *InstallCommand {
	ic.source = strings.TrimSpace(source)
	return ic
}

// SetRef selects the tag or the commit of a GitHub skill: a full 40-character commit is a commit,
// any other value is a tag. Empty means the default branch.
func (ic *InstallCommand) SetRef(ref string) *InstallCommand {
	ic.tag, ic.commit = common.SplitRef(ref)
	return ic
}

// IsGitHub reports whether the install uses the GitHub download.
func (ic *InstallCommand) IsGitHub() bool { return ic.source != "" }

// Source is the GitHub owner/repo of the skill; empty for a local skill.
func (ic *InstallCommand) Source() string { return ic.source }

// Version returns the resolved version (the commit for GitHub skills).
func (ic *InstallCommand) Version() string { return ic.version }

// Label returns the version label of a GitHub skill (the tag, or 0.0.0-<time>-<sha12>). It can be empty.
func (ic *InstallCommand) Label() string { return ic.label }

// DisplayVersion is the version to show to the user: the label of a GitHub skill, or the commit
// when the server sent no label.
func (ic *InstallCommand) DisplayVersion() string { return ic.displayVersion() }

// fullCommit is the full commit of a GitHub skill, or empty for a local skill. The JSON summary has it
// in the commit field for scripts. The table does not print it.
func (ic *InstallCommand) fullCommit() string {
	if ic.IsGitHub() && common.IsFullCommit(ic.version) {
		return ic.version
	}
	return ""
}

func (ic *InstallCommand) displayVersion() string {
	if ic.IsGitHub() {
		if ic.label != "" {
			return ic.label
		}
		return ic.version
	}
	return ic.version
}

// SetAllowGitHubInstall is --allow-github-install. The environment variable JFROG_SKILLS_ALLOW_GITHUB_INSTALL does the same.
func (ic *InstallCommand) SetAllowGitHubInstall(allow bool) *InstallCommand {
	ic.allowGitHub = allow
	return ic
}

func (ic *InstallCommand) SetQuiet(quiet bool) *InstallCommand {
	ic.quiet = quiet
	return ic
}

// SetFormat sets summary output: "table" (default) or "json".
func (ic *InstallCommand) SetFormat(format string) *InstallCommand {
	ic.format = format
	return ic
}

// SetInstallPath sets direct install base (same as skills update --path): skill at <base>/<slug>.
func (ic *InstallCommand) SetInstallPath(installPath string) *InstallCommand {
	ic.installPath = installPath
	return ic
}

// SetTargets overrides target resolution. Used by skills update for a filtered subset.
func (ic *InstallCommand) SetTargets(targets []common.AgentTarget) *InstallCommand {
	ic.explicitTargets = targets
	return ic
}

// SetSuppressSummary skips PrintSummary at the end of Run (caller prints a merged summary).
func (ic *InstallCommand) SetSuppressSummary(suppress bool) *InstallCommand {
	ic.suppressSummary = suppress
	return ic
}

func (ic *InstallCommand) ServerDetails() (*config.ServerDetails, error) {
	return ic.serverDetails, nil
}

func (ic *InstallCommand) CommandName() string {
	return "skills_install"
}

func (ic *InstallCommand) Run() error {
	if ic.installPath == "" && len(ic.agents) == 0 && len(ic.explicitTargets) == 0 {
		return fmt.Errorf("--harness is required")
	}

	installTargets, err := ic.resolveAgentTargetDirectories()
	if err != nil {
		return err
	}

	if err := ic.resolveVersionOrSource(); err != nil {
		return err
	}

	switch {
	case ic.IsGitHub() && ic.installPath != "":
		log.Info(fmt.Sprintf("Installing skill '%s' from GitHub source '%s' to %s", ic.slug, ic.source, installTargets[0].DestinationDir))
	case ic.IsGitHub():
		log.Info(fmt.Sprintf("Installing skill '%s' from GitHub source '%s' for %d harness(es)", ic.slug, ic.source, len(installTargets)))
	case ic.installPath != "":
		log.Info(fmt.Sprintf("Installing skill '%s' version '%s' to %s", ic.slug, ic.version, installTargets[0].DestinationDir))
	default:
		log.Info(fmt.Sprintf("Installing skill '%s' version '%s' for %d harness(es)", ic.slug, ic.version, len(installTargets)))
	}

	tmpDir, err := os.MkdirTemp("", "skill-install-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer func() {
		// Best-effort cleanup of install temp dir.
		_ = os.RemoveAll(tmpDir)
	}()

	unzipDir, err := ic.FetchAndExtractTo(tmpDir)
	if err != nil {
		return err
	}

	results := ic.CopyExtractedToTargets(unzipDir, installTargets)

	if !ic.suppressSummary {
		if err := agentcommon.PrintInstallSummaryWithCommit("Skill", ic.slug, ic.displayVersion(), ic.fullCommit(), ic.IsGitHub(), results, ic.format); err != nil {
			return err
		}
	}

	for _, result := range results {
		if result.Status != agentcommon.SummaryStatusOK {
			if ic.suppressSummary {
				return fmt.Errorf("installation failed for one or more targets")
			}
			return fmt.Errorf("installation failed for one or more agents (see summary above)")
		}
	}
	return nil
}

// FetchAndExtractTo downloads the skill zip into tmpDir, extracts it, and runs evidence checks.
// The returned unzipDir is under tmpDir; callers must keep tmpDir until copies finish.
func (ic *InstallCommand) FetchAndExtractTo(tmpDir string) (unzipDir string, err error) {
	if ic.IsGitHub() {
		return ic.fetchGitHubSkill(tmpDir)
	}
	zipPath, err := ic.downloadZip(tmpDir)
	if err != nil {
		if strings.Contains(err.Error(), "403") {
			return "", ic.diagnoseDownloadForbidden(err)
		}
		return "", fmt.Errorf("download failed: %w", err)
	}

	unzipDir = filepath.Join(tmpDir, "contents")
	if err := agentcommon.UnzipFile(zipPath, unzipDir); err != nil {
		return "", fmt.Errorf("unzip failed: %w", err)
	}

	if err := ic.handleEvidenceVerification(zipSHA256(zipPath)); err != nil {
		return "", err
	}
	return unzipDir, nil
}

// CopyExtractedToTargets copies an unpacked skill tree to the given resolved targets and
// writes a skill-info manifest per target.
func (ic *InstallCommand) CopyExtractedToTargets(unzipDir string, installTargets []common.AgentTarget) []agentcommon.SummaryRow {
	results := make([]agentcommon.SummaryRow, 0, len(installTargets))
	for _, target := range installTargets {
		if err := ic.installToTarget(unzipDir, target); err != nil {
			results = append(results, agentcommon.InstallFailureRow(target.Agent.Name, string(target.Scope), target.DestinationDir, err))
			continue
		}
		results = append(results, agentcommon.SummaryRow{
			Agent:  target.Agent.Name,
			Scope:  string(target.Scope),
			Path:   target.DestinationDir,
			Status: agentcommon.SummaryStatusOK,
			Detail: agentcommon.SummaryDetailOKInstall,
		})
	}
	return results
}

// installToTarget copies the skill into one target. When the skill there came from another source,
// the old copy is replaced as a whole, so no file of the old skill stays in the new one.
func (ic *InstallCommand) installToTarget(unzipDir string, target common.AgentTarget) error {
	if !WarnIfSourceChanges(target.DestinationDir, ic.source) {
		return ic.copyToTarget(unzipDir, target)
	}
	return ic.replaceTarget(unzipDir, target)
}

func (ic *InstallCommand) copyToTarget(unzipDir string, target common.AgentTarget) error {
	created, err := agentcommon.EnsureDestinationDirTracked(target.DestinationDir)
	if err != nil {
		return err
	}
	if err := agentcommon.CopyDir(unzipDir, target.DestinationDir); err != nil {
		removeCreatedDir(created)
		return err
	}
	if err := ic.writeSkillInfoManifest(target); err != nil {
		removeCreatedDir(created)
		return err
	}
	return nil
}

// removeCreatedDir removes the folders that this install created, so a failed install leaves no
// half-filled skill folder. The error of the install is the one to report, so a failed cleanup is
// only logged.
func removeCreatedDir(created string) {
	if created == "" {
		return
	}
	if err := os.RemoveAll(created); err != nil {
		log.Warn(fmt.Sprintf("Could not remove the folder %s that the failed install created: %s", created, err.Error()))
	}
}

// replaceTarget moves the old copy aside, installs the new one, and restores the old copy on failure.
func (ic *InstallCommand) replaceTarget(unzipDir string, target common.AgentTarget) error {
	backupPath, err := reserveBackupPath(target.DestinationDir)
	if err != nil {
		return err
	}
	if err := os.Rename(target.DestinationDir, backupPath); err != nil {
		return fmt.Errorf("could not move the current skill aside: %w", err)
	}
	if err := ic.copyToTarget(unzipDir, target); err != nil {
		if removeErr := os.RemoveAll(target.DestinationDir); removeErr != nil {
			return fmt.Errorf("%w; cleanup failed (%v); the previous copy is at %s", err, removeErr, backupPath)
		}
		if restoreErr := os.Rename(backupPath, target.DestinationDir); restoreErr != nil {
			return fmt.Errorf("%w; restore failed (%v); the previous copy is at %s", err, restoreErr, backupPath)
		}
		return err
	}
	if err := os.RemoveAll(backupPath); err != nil {
		log.Warn(fmt.Sprintf("The previous copy at %s could not be deleted: %s", backupPath, err.Error()))
	}
	return nil
}

// reserveBackupPath returns an unused path next to dir for the old copy.
func reserveBackupPath(dir string) (string, error) {
	backupPath, err := os.MkdirTemp(filepath.Dir(dir), "."+filepath.Base(dir)+"-old-")
	if err != nil {
		return "", fmt.Errorf("could not reserve a backup path: %w", err)
	}
	if err := os.Remove(backupPath); err != nil {
		return "", fmt.Errorf("could not prepare a backup path: %w", err)
	}
	return backupPath, nil
}

// WarnIfSourceChanges logs a warning and returns true when the skill installed in dir came from another
// source than newSource. An empty source means a local repository. A missing manifest is not a change.
func WarnIfSourceChanges(dir, newSource string) bool {
	manifest, err := agentcommon.ReadInstallInfoManifest(dir, common.SkillInfoManifestFile)
	if err != nil || manifest == nil || strings.EqualFold(manifest.Source, newSource) {
		return false
	}
	log.Warn(fmt.Sprintf("Replacing the skill at %s: it came from %s and now comes from %s.", dir, sourceName(manifest.Source), sourceName(newSource)))
	return true
}

func sourceName(source string) string {
	if source == "" {
		return "a local repository"
	}
	return "GitHub source " + source
}

// fetchGitHubSkill downloads the skill with GET api/v1/download?source=&skill=. GitHub skills carry
// no JFrog evidence, so the evidence check and the Xray status diagnosis are skipped.
func (ic *InstallCommand) fetchGitHubSkill(tmpDir string) (string, error) {
	// The tag parameter takes a Git tag or a version label. The commit parameter takes a full commit.
	req := common.GitHubSkillRequest{Source: ic.source, Skill: ic.slug, Tag: ic.tag, Commit: ic.commit}
	result, err := common.DownloadSkillFromSource(ic.serverDetails, ic.repoKey, req, tmpDir)
	if err != nil {
		var downloadErr *common.SourceDownloadError
		if errors.As(err, &downloadErr) {
			return "", downloadErr
		}
		return "", fmt.Errorf("download failed: %w", err)
	}
	ic.version = result.Commit
	ic.label = result.Label
	log.Warn("Skills from GitHub carry no evidence. The evidence check is skipped.")
	ic.requestedRef = req.RequestedRef()
	unzipDir := filepath.Join(tmpDir, "contents")
	if err := agentcommon.UnzipFileWithLimits(result.ZipPath, unzipDir, gitHubZipLimits); err != nil {
		return "", fmt.Errorf("unzip failed: %w", err)
	}
	return unzipDir, nil
}

// resolveVersionOrSource decides by the skill, never by the repository type:
// a skill with a source is a GitHub skill; a skill without one is a local skill.
func (ic *InstallCommand) resolveVersionOrSource() error {
	switch {
	case ic.source != "":
		return ic.prepareGitHubRef()
	case ic.version != "":
		return ic.resolveExplicitVersion()
	default:
		return ic.resolveWithoutFlags()
	}
}

// resolveExplicitVersion handles --version without --source. The value is a local version. When the
// repository has no such skill, it can be a tag or a commit of a GitHub skill that was already
// downloaded through the repository.
func (ic *InstallCommand) resolveExplicitVersion() error {
	versions, listErr := common.ListVersions(ic.serverDetails, ic.repoKey, ic.slug)
	if noLocalSkill(versions, listErr) {
		usedAsGitHubRef, err := ic.tryVersionAsGitHubRef()
		if err != nil || usedAsGitHubRef {
			return err
		}
	}
	resolved, err := common.ResolveSkillVersion(ic.serverDetails, ic.repoKey, ic.slug, ic.version, ic.quiet)
	if err != nil {
		return err
	}
	ic.version = resolved
	return nil
}

// tryVersionAsGitHubRef asks to use --version as a tag or a commit of a known GitHub source.
// It returns true when a source is chosen and the GitHub ref is prepared.
func (ic *InstallCommand) tryVersionAsGitHubRef() (bool, error) {
	// Never replace a requested local version with a GitHub skill without the user's say. A terminal asks.
	// A command that cannot ask fails, unless --allow-github-install or JFROG_SKILLS_ALLOW_GITHUB_INSTALL allows it.
	allowed := ic.githubInstallAllowed()
	// Look for known GitHub sources first. A skill without any source gets the plain "not found" error, not the opt-in hint.
	sources, err := ic.knownSources()
	if err != nil {
		return false, err
	}
	if len(sources) == 0 {
		return false, nil
	}
	if ic.cannotAsk() && !allowed {
		return false, fmt.Errorf("skill '%s' has no local versions in repository '%s'. To use --version as a GitHub tag or commit, %s", ic.slug, ic.repoKey, githubInstallHint())
	}
	if !allowed {
		// One known source is not enough: the user asked for a local version, so ask before the
		// value is used as a GitHub tag or commit. With several sources, the user picks one.
		if err := ic.confirmVersionAsGitHubRef(sources); err != nil {
			return false, err
		}
	}
	source, err := ic.chooseSource(sources)
	if err != nil {
		return false, err
	}
	if allowed {
		warnOptIn(fmt.Sprintf("Skill '%s' has no local version '%s'. Using it as a tag or commit of GitHub source %s", ic.slug, ic.version, source))
	}
	ic.source = source
	return true, ic.prepareGitHubRef()
}

// knownSources returns the GitHub sources of the skill that the repository already downloaded. A failed search gives
// no sources (the normal not-found path). A search that stopped at its page limit is an error: the list is partial.
func (ic *InstallCommand) knownSources() ([]string, error) {
	sources, err := common.DiscoverSources(ic.serverDetails, ic.repoKey, ic.slug)
	if err != nil {
		if errors.Is(err, common.ErrSourceListIncomplete) {
			return nil, err
		}
		log.Debug("Search for GitHub sources failed: " + err.Error())
		return nil, nil
	}
	return sources, nil
}

// resolveWithoutFlags handles install with neither --source nor --version: a local skill when the
// repository has versions of it; otherwise a GitHub skill that was already downloaded.
func (ic *InstallCommand) resolveWithoutFlags() error {
	versions, listErr := common.ListVersions(ic.serverDetails, ic.repoKey, ic.slug)
	if listErr == nil && len(versions) > 0 {
		return ic.selectLocalVersion(versions)
	}
	if !noLocalSkill(versions, listErr) {
		return fmt.Errorf("failed to list versions: %w", listErr)
	}
	sources, err := ic.knownSources()
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		hint := ""
		if common.RepoMayHoldGitHubSkills(ic.serverDetails, ic.repoKey) {
			hint = ", if it is a GitHub skill, pass --source owner/repo"
		}
		if listErr != nil {
			return fmt.Errorf("failed to list versions: %w%s", listErr, hint)
		}
		return fmt.Errorf("skill '%s' was not found in JFrog repository '%s'%s", ic.slug, ic.repoKey, hint)
	}
	if err := ic.confirmKnownSources(sources); err != nil {
		return err
	}
	source, err := ic.chooseSource(sources)
	if err != nil {
		return err
	}
	if ic.githubInstallAllowed() {
		warnOptIn(fmt.Sprintf("Skill '%s' has no local version in repository '%s'. Installing it from GitHub source %s", ic.slug, ic.repoKey, source))
	}
	ic.source = source
	return nil
}

// cannotAsk reports whether the command cannot ask the user a question.
func (ic *InstallCommand) cannotAsk() bool {
	return ic.quiet || agentcommon.IsNonInteractive()
}

// githubInstallAllowed reports whether --allow-github-install or JFROG_SKILLS_ALLOW_GITHUB_INSTALL=true lets
// the command use a GitHub skill without --source and without asking. It is a separate opt-in from
// JFROG_SKILLS_DISABLE_QUIET_FAILURE, which controls the evidence check of local skills.
func (ic *InstallCommand) githubInstallAllowed() bool {
	return ic.allowGitHub || agentcommon.IsEnvTrue(common.EnvAllowGitHubInstall)
}

// warnOptIn warns that a GitHub skill is used without asking, and names the opt-in that allowed it.
func warnOptIn(action string) {
	log.Warn(fmt.Sprintf("%s without asking, because %s.", action, githubInstallReason()))
}

// githubInstallReason names the opt-in that allowed the install, for the log.
func githubInstallReason() string {
	return "--allow-github-install or " + common.EnvAllowGitHubInstall + " is set"
}

// githubInstallHint tells how to install a GitHub skill when the command cannot ask.
func githubInstallHint() string {
	return fmt.Sprintf("pass --source owner/repo, or use --allow-github-install (or set %s=true) to allow it", common.EnvAllowGitHubInstall)
}

// confirmKnownSources runs when the skill has no local version and only GitHub sources are known. A GitHub
// skill is third-party content, so the command never picks one without the user's say. With the opt-in
// (--allow-github-install or JFROG_SKILLS_ALLOW_GITHUB_INSTALL=true), it goes on and warns. Otherwise a terminal
// asks when there is one source, and the user picks one in chooseSource when there are several. A command
// that cannot ask (quiet or CI) fails.
func (ic *InstallCommand) confirmKnownSources(sources []string) error {
	if ic.githubInstallAllowed() {
		return nil // the caller warns once a source is chosen
	}
	if ic.cannotAsk() {
		return fmt.Errorf("skill '%s' is not a local skill in repository '%s', but it is known from GitHub source(s) %s: %s", ic.slug, ic.repoKey, strings.Join(sources, ", "), githubInstallHint())
	}
	if len(sources) != 1 {
		return nil
	}
	question := fmt.Sprintf("Skill '%s' has no local version in repository '%s'. Install it from GitHub source '%s'?", ic.slug, ic.repoKey, sources[0])
	if !askYesNo(question, false) {
		return fmt.Errorf("skill '%s' was not installed. Pass --source owner/repo to choose a GitHub source", ic.slug)
	}
	return nil
}

// selectLocalVersion picks the latest local version, or asks when the command can ask.
func (ic *InstallCommand) selectLocalVersion(versions []services.SkillVersion) error {
	available := make([]string, len(versions))
	for idx, skillVersion := range versions {
		available[idx] = skillVersion.Version
	}
	resolved, err := agentcommon.SelectPackageVersion(agentcommon.SelectPackageVersionOpts{
		Available: available, Requested: "", RepoKey: ic.repoKey, Quiet: ic.quiet,
	})
	if err != nil {
		return err
	}
	ic.version = resolved
	return nil
}

// noLocalSkill reports whether the repository has no local skill of that name: the list is empty, or the
// server answered "not found". Any other error is not a reason to look for a GitHub skill.
func noLocalSkill(versions []services.SkillVersion, err error) bool {
	if err == nil {
		return len(versions) == 0
	}
	return agentcommon.IsHTTPNotFound(err)
}

// prepareGitHubRef turns --version into the tag or the commit of the GitHub download and checks the request.
func (ic *InstallCommand) prepareGitHubRef() error {
	if ic.version != "" {
		ic.SetRef(ic.version)
		ic.version = ""
	}
	return common.GitHubSkillRequest{Source: ic.source, Skill: ic.slug, Tag: ic.tag, Commit: ic.commit}.Validate()
}

// confirmVersionAsGitHubRef asks before --version of a skill without local versions is used as a GitHub tag
// or commit. With several sources, the user picks one in chooseSource, so no extra question is needed.
func (ic *InstallCommand) confirmVersionAsGitHubRef(sources []string) error {
	if len(sources) != 1 {
		return nil
	}
	question := fmt.Sprintf("Skill '%s' has no local version '%s'. Use '%s' as a tag or commit of GitHub source '%s'?", ic.slug, ic.version, ic.version, sources[0])
	if !askYesNo(question, false) {
		return fmt.Errorf("skill '%s' has no local version '%s' in repository '%s'. Use --source owner/repo to install a GitHub tag or commit", ic.slug, ic.version, ic.repoKey)
	}
	return nil
}

// askYesNo asks the user a yes or no question. Tests replace it.
var askYesNo = coreutils.AskYesNo

func (ic *InstallCommand) chooseSource(sources []string) (string, error) {
	switch len(sources) {
	case 0:
		return "", fmt.Errorf("no GitHub source known for skill '%s' in repository '%s': pass --source owner/repo", ic.slug, ic.repoKey)
	case 1:
		log.Info(fmt.Sprintf("Using GitHub source '%s' for skill '%s'", sources[0], ic.slug))
		return sources[0], nil
	}
	if ic.quiet || agentcommon.IsNonInteractive() {
		return "", fmt.Errorf("skill '%s' exists in several GitHub sources (%s): pass --source owner/repo", ic.slug, strings.Join(sources, ", "))
	}
	options := make([]prompt.Suggest, len(sources))
	for idx, src := range sources {
		options[idx] = prompt.Suggest{Text: src}
	}
	return ioutils.AskFromListWithMismatchConfirmation(
		fmt.Sprintf("Select the GitHub source of skill '%s':", ic.slug), "Not in the list of known sources.", options), nil
}

func (ic *InstallCommand) handleEvidenceVerification(zipSHA256 string) error {
	err := ic.verifyEvidence(zipSHA256)
	if err == nil {
		return nil
	}
	if ic.quiet || agentcommon.IsNonInteractive() {
		if agentcommon.ShouldFailOnMissingEvidenceForSkills() {
			return fmt.Errorf("evidence verification failed for skill '%s': %s.\n%s", ic.slug, err.Error(), agentcommon.DisableQuietFailureEvidenceHintForSkills())
		}
		log.Warn(fmt.Sprintf("Evidence verification failed for skill '%s': %s. Proceeding with installation.", ic.slug, err.Error()))
		return nil
	}
	log.Warn("Evidence verification failed:", err.Error())
	if !coreutils.AskYesNo("The skill is unattested. Continue with installation?", false) {
		return fmt.Errorf("installation aborted by user")
	}
	return nil
}

// resolveAgentTargetDirectories builds per-agent dest dirs, or one direct target if installPath is set (install/update --path).
func (ic *InstallCommand) resolveAgentTargetDirectories() ([]common.AgentTarget, error) {
	if len(ic.explicitTargets) > 0 {
		return ic.explicitTargets, nil
	}
	if ic.installPath != "" {
		// projectDirAbs is "" because --path mode uses an absolute path directly
		// e.g., jf agent skills install web --path /home/user/skills
		return agentcommon.ResolveAgentTargets(ic.slug, ic.installPath, nil, "", false)
	}
	if ic.scope == agentcommon.InstallScopeProject && ic.projectDir == "" {
		return nil, fmt.Errorf("project directory is required for project-scoped install")
	}
	isGlobal := ic.scope == agentcommon.InstallScopeGlobal
	// Path is "" because harness mode uses project or global scope
	// e.g., jf agent skills install web --harness cursor --global
	return agentcommon.ResolveAgentTargets(ic.slug, "", ic.agents, ic.projectDir, isGlobal)
}

func (ic *InstallCommand) writeSkillInfoManifest(target common.AgentTarget) error {
	dirName := filepath.Base(target.DestinationDir)
	slug := ic.slug
	if dirName != "" && dirName != slug {
		log.Warn(fmt.Sprintf("Install directory name %q differs from slug %q; manifest will record slug %q for API consistency", dirName, slug, slug))
	}
	manifest := agentcommon.InstallInfoManifest{
		SchemaVersion:    agentcommon.InstallInfoManifestSchemaVersion,
		Repo:             ic.repoKey,
		Slug:             slug,
		InstalledVersion: ic.version,
		InstalledLabel:   ic.label,
		Scope:            string(target.Scope),
		Agent:            target.Agent.Name,
		Source:           ic.source,
		RequestedRef:     ic.requestedRef,
	}
	if target.Scope == common.ScopeProject && ic.projectDir != "" {
		manifest.ProjectDir = ic.projectDir
	}
	return agentcommon.WriteInstallInfoManifest(target.DestinationDir, common.SkillInfoManifestFile, manifest)
}

func (ic *InstallCommand) downloadZip(tmpDir string) (string, error) {
	return agentcommon.DownloadPackageZip(ic.serverDetails, ic.repoKey, ic.slug, ic.version, tmpDir, "skill")
}

// diagnoseDownloadForbidden checks the Xray status API when a download returns 403.
// If the artifact is blocked by Xray, it returns a specific error message.
// Otherwise, it returns the original error.
func (ic *InstallCommand) diagnoseDownloadForbidden(originalErr error) error {
	artifactPath := fmt.Sprintf("%s/%s/%s-%s.zip", ic.slug, ic.version, ic.slug, ic.version)
	sm, err := utils.CreateServiceManager(ic.serverDetails, 3, 0, false)
	if err != nil {
		return fmt.Errorf("download blocked (403): %w", originalErr)
	}
	resp, err := sm.GetSkillXrayStatus(ic.repoKey, artifactPath)
	if err != nil {
		return fmt.Errorf("download blocked (403): %w", originalErr)
	}
	if resp.Status == services.SkillXrayStatusBlocked {
		return fmt.Errorf("skill '%s' v%s is blocked by Xray security scan. The artifact has security or license violations and cannot be downloaded", ic.slug, ic.version)
	}
	return fmt.Errorf("download failed: %w", originalErr)
}

func (ic *InstallCommand) verifyEvidence(zipSHA256 string) error {
	// A virtual key does not hold the evidence. Look it up in the member repository that holds the installed zip.
	evidenceRepo, err := common.ResolveHoldingRepo(ic.serverDetails, ic.repoKey, ic.slug, ic.version, zipSHA256)
	if err != nil {
		return err
	}
	return agentcommon.VerifyPackageEvidence(ic.serverDetails, evidenceRepo, ic.slug, ic.version)
}

// RunInstall is the CLI action for `jf agent skills install`.
func RunInstall(c *components.Context) error {
	if c.GetNumberOfArgs() < 1 {
		return fmt.Errorf("usage: jf agent skills install <slug> (--harness <name[,name...]> [--global] [--project-dir <dir>] | --path <dir>) [--repo <repo>] [--source <owner/repo>] [--version <ver>]")
	}

	slug := c.GetArgumentAt(0)
	if err := agentcommon.ValidateSlug(slug); err != nil {
		return err
	}

	sourceFlags, err := common.ReadSourceFlags(c)
	if err != nil {
		return err
	}

	flags, err := agentcommon.ValidateInstallFlags(c, common.Agents, agentcommon.SkillsAgentsKey, common.RegistryHelp)
	if err != nil {
		return err
	}

	serverDetails, err := agentcommon.GetServerDetails(c)
	if err != nil {
		return err
	}
	quiet := agentcommon.IsQuiet(c)
	repoKey, err := agentcommon.ResolveRepo(serverDetails, c.GetStringFlagValue("repo"), quiet, common.RepoOptions())
	if err != nil {
		return err
	}

	version := c.GetStringFlagValue("version")
	format := "table"
	if c.GetStringFlagValue("format") != "" {
		format = c.GetStringFlagValue("format")
	}
	if flags.PathMode() {
		return NewInstallCommand().
			SetServerDetails(serverDetails).
			SetRepoKey(repoKey).
			SetSlug(slug).
			SetVersion(version).
			SetSource(sourceFlags.Source).
			SetAllowGitHubInstall(c.GetBoolFlagValue("allow-github-install")).
			SetInstallPath(flags.AbsoluteInstallBaseDir).
			SetFormat(format).
			SetQuiet(quiet).
			Run()
	}

	return NewInstallCommand().
		SetServerDetails(serverDetails).
		SetRepoKey(repoKey).
		SetSlug(slug).
		SetVersion(version).
		SetSource(sourceFlags.Source).
		SetAllowGitHubInstall(c.GetBoolFlagValue("allow-github-install")).
		SetAgents(flags.Specs).
		SetGlobal(flags.IsGlobal).
		SetProjectDir(flags.ProjectDirAbs).
		SetFormat(format).
		SetQuiet(quiet).
		Run()
}

// zipSHA256 returns the SHA-256 of the downloaded zip, or "" when it cannot be read.
func zipSHA256(zipPath string) string {
	file, err := os.Open(zipPath)
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return ""
	}
	return hex.EncodeToString(hash.Sum(nil))
}
