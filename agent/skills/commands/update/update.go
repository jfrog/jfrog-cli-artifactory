package update

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/install"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/publish"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/common"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/utils/log"
)

// skillBackupDirName is the directory under the skills parent where update backups are stored.
const skillBackupDirName = ".skill-backup"

type preUpdate struct {
	agentTarget            common.AgentTarget
	installedVersion       string
	alreadyAtTargetVersion bool
	failureReason          string
}

// RunUpdate is the CLI action for `jf agent skills update`.
func RunUpdate(c *components.Context) error {
	if c.GetNumberOfArgs() < 1 {
		return fmt.Errorf("usage: jf agent skills update <slug> (--harness <name[,name...]> [--global] [--project-dir <dir>] | --path <dir>) [--repo <repo>] [--version <ver>] [--dry-run] [--force] [--format <table|json>]")
	}

	slug := c.GetArgumentAt(0)
	if err := agentcommon.ValidateSlug(slug); err != nil {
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

	requestedVersion := c.GetStringFlagValue("version")
	dryRun := c.GetBoolFlagValue("dry-run")
	force := c.GetBoolFlagValue("force")
	format := "table"
	if c.GetStringFlagValue("format") != "" {
		format = c.GetStringFlagValue("format")
	}

	targets, err := agentcommon.ResolveAgentTargets(slug, flags.AbsoluteInstallBaseDir, flags.Specs, flags.ProjectDirAbs, flags.IsGlobal)
	if err != nil {
		return err
	}

	sourceFlags, err := common.ReadSourceFlags(c)
	if err != nil {
		return err
	}
	ghSource, groups, err := planGroups(slug, sourceFlags, requestedVersion, targets)
	if err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp("", "skill-update-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()

	run := &updateRun{
		cmd: install.NewInstallCommand().
			SetServerDetails(serverDetails).
			SetRepoKey(repoKey).
			SetSlug(slug).
			SetQuiet(quiet).
			SetSuppressSummary(true).
			SetProjectDir(flags.ProjectDirAbs).
			SetGlobal(flags.IsGlobal),
		serverDetails: serverDetails, repoKey: repoKey, slug: slug, source: ghSource,
		requestedVersion: requestedVersion, quiet: quiet, dryRun: dryRun, force: force, tmpDir: tmpDir,
	}
	results, displays, commits, err := run.runGroups(groups)
	if err != nil {
		return err
	}

	shownVersion := summaryVersion(displays, format)
	if len(commits) > 0 {
		// A GitHub skill shows its label as the server sent it, without a "v" prefix.
		shownVersion = strings.Join(displays, ", ")
	}
	if err := agentcommon.PrintInstallSummaryWithCommit("Skill", slug, shownVersion, strings.Join(commits, ", "), results, format); err != nil {
		return err
	}
	if dryRun {
		return nil
	}
	return finalError(results)
}

// pinGroup is a set of targets that are updated to the same ref (one download).
type pinGroup struct {
	ref     string
	targets []common.AgentTarget
}

// updateRun holds what the update of one group of targets needs.
type updateRun struct {
	cmd              *install.InstallCommand
	serverDetails    *config.ServerDetails
	repoKey, slug    string
	source           string
	requestedVersion string
	quiet            bool
	dryRun           bool
	force            bool
	tmpDir           string
}

// updateGroup downloads the skill once for the group and updates its targets. It returns the summary
// rows, the version to show, and the full commit of a GitHub skill (empty for a local skill).
func (u *updateRun) updateGroup(group pinGroup) ([]agentcommon.SummaryRow, string, string, error) {
	groupDir, err := os.MkdirTemp(u.tmpDir, "group-*")
	if err != nil {
		return nil, "", "", fmt.Errorf("failed to create temp dir: %w", err)
	}

	targetVersion, targetDisplay, unzipDir, err := u.resolveGroupVersion(group, groupDir)
	if err != nil {
		return nil, "", "", err
	}
	commit := ""
	if u.source != "" && common.IsFullCommit(targetVersion) {
		commit = targetVersion
	}

	checks := preUpdateTargets(group.targets, targetVersion, targetDisplay, updatePin{source: u.source, ref: group.ref}, u.force, u.quiet)
	if u.source != "" {
		reportMovedRef(checks, group.ref, targetVersion)
	}
	results, updatable := initialResultsAndUpdatable(checks, targetDisplay)

	if u.dryRun {
		logDryRun(u.slug, targetDisplay, checks)
		return results, targetDisplay, commit, nil
	}
	if len(updatable) == 0 {
		return results, targetDisplay, commit, nil
	}

	if u.source == "" {
		unzipDir, err = u.cmd.FetchAndExtractTo(groupDir)
		if err != nil {
			return nil, "", "", err
		}
	}
	for _, preUpdateCheck := range updatable {
		results = append(results, updateOneSkill(unzipDir, u.cmd, preUpdateCheck))
	}
	return results, targetDisplay, commit, nil
}

// resolveGroupVersion finds the version that the group updates to. A GitHub skill is downloaded now, to
// learn its commit, and its unzip directory is returned. A local skill resolves the version only; it is
// downloaded later, when a target needs the update.
func (u *updateRun) resolveGroupVersion(group pinGroup, groupDir string) (version, display, unzipDir string, err error) {
	if u.source == "" {
		version, err = common.ResolveSkillVersion(u.serverDetails, u.repoKey, u.slug, u.requestedVersion, u.quiet)
		if err != nil {
			return "", "", "", err
		}
		u.cmd.SetVersion(version)
		return version, version, "", nil
	}
	if u.dryRun {
		log.Info("Note: --dry-run downloads the GitHub skill once to learn its commit. The remote repository caches the download.")
	}
	u.cmd.SetSource(u.source).SetRef(group.ref)
	unzipDir, err = u.cmd.FetchAndExtractTo(groupDir)
	if err != nil {
		return "", "", "", err
	}
	return u.cmd.Version(), u.cmd.DisplayVersion(), unzipDir, nil
}

// groupByPin groups the targets by the ref that their install from this source recorded, so that each
// target keeps its own pin. A target from another source has no pin.
func groupByPin(source string, targets []common.AgentTarget) []pinGroup {
	var groups []pinGroup
	for _, target := range targets {
		ref := pinOf(target, source)
		index := indexOfRef(groups, ref)
		if index < 0 {
			groups = append(groups, pinGroup{ref: ref})
			index = len(groups) - 1
		}
		groups[index].targets = append(groups[index].targets, target)
	}
	return groups
}

func indexOfRef(groups []pinGroup, ref string) int {
	for index, group := range groups {
		if group.ref == ref {
			return index
		}
	}
	return -1
}

func failedRows(targets []common.AgentTarget, err error) []agentcommon.SummaryRow {
	rows := make([]agentcommon.SummaryRow, 0, len(targets))
	for _, target := range targets {
		rows = append(rows, summaryRowFor(target, agentcommon.SummaryStatusFailed, err.Error()))
	}
	return rows
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// resolveGitHubSource returns the GitHub source and ref of an update, and the targets that it applies to.
// The --source flag wins, and then all targets are used. Without it, the first install manifest that records
// a source decides. A target that was installed from another source, or from a local repository, is
// skipped with a warning, because one update cannot move it to this source.
// For a GitHub skill, --version is a tag or a commit and applies to every target of the source. Without it,
// each target keeps the ref that its manifest recorded (planGroups groups the targets by that ref).
func resolveGitHubSource(flags common.SourceFlags, version string, targets []common.AgentTarget) (source, ref string, matching []common.AgentTarget) {
	source, ref = flags.Source, strings.TrimSpace(version)
	if source != "" {
		return source, ref, targets
	}
	manifests := make([]*agentcommon.InstallInfoManifest, len(targets))
	unreadable := make([]error, len(targets))
	chosen := -1
	for index, target := range targets {
		manifest, err := agentcommon.ReadInstallInfoManifest(target.DestinationDir, common.SkillInfoManifestFile)
		if err != nil {
			unreadable[index] = err
			continue
		}
		manifests[index] = manifest
		if chosen < 0 && manifest != nil && manifest.Source != "" {
			chosen = index
		}
	}
	if chosen < 0 {
		// No GitHub source is known: this is a local update. It works as before, and an unreadable
		// manifest does not stop it (the local flow reads the version from SKILL.md).
		return "", ref, targets
	}
	source = manifests[chosen].Source
	if ref == "" {
		ref = manifests[chosen].RequestedRef
	}
	for index, target := range targets {
		if unreadable[index] != nil {
			log.Warn(fmt.Sprintf("Skipping %s: its install manifest cannot be read (%s). Install it again, or update it with --source.", target.DestinationDir, unreadable[index].Error()))
			continue
		}
		manifest := manifests[index]
		if manifest != nil && strings.EqualFold(manifest.Source, source) {
			matching = append(matching, target)
			continue
		}
		log.Warn(fmt.Sprintf("Skipping %s: it was installed from another source than %s. Update it with --source.", target.DestinationDir, source))
	}
	return source, ref, matching
}

// pinOf returns the ref that the install in this target recorded when it came from the same source. It returns
// "" for no pin, for another source, and for a manifest that cannot be read.
func pinOf(target common.AgentTarget, source string) string {
	manifest, err := agentcommon.ReadInstallInfoManifest(target.DestinationDir, common.SkillInfoManifestFile)
	if err != nil || manifest == nil || !strings.EqualFold(manifest.Source, source) {
		return ""
	}
	return manifest.RequestedRef
}

// reportMovedRef tells the user that a tag or a branch now points to another commit than the installed one.
// A commit pin cannot move. The update then continues and installs the new commit.
func reportMovedRef(checks []preUpdate, ref, newCommit string) {
	if common.IsFullCommit(ref) {
		return
	}
	name := "The default branch"
	if ref != "" {
		name = fmt.Sprintf("The ref '%s'", ref)
	}
	for _, check := range checks {
		if check.failureReason != "" || !common.IsFullCommit(check.installedVersion) || check.installedVersion == newCommit {
			continue
		}
		log.Info(fmt.Sprintf("%s moved from commit %s to commit %s at %s. Installing the new commit.",
			name, common.ShortCommit(check.installedVersion), common.ShortCommit(newCommit), check.agentTarget.DestinationDir))
	}
}

// planGroups finds the GitHub source of the installed copies and groups the targets that update together.
func planGroups(slug string, sourceFlags common.SourceFlags, requestedVersion string, targets []common.AgentTarget) (string, []pinGroup, error) {
	ghSource, ghRef, matching := resolveGitHubSource(sourceFlags, requestedVersion, targets)
	if len(matching) == 0 {
		return "", nil, fmt.Errorf("no installed copy of skill '%s' matches the source and ref of this update", slug)
	}
	if ghSource != "" && strings.TrimSpace(requestedVersion) == "" {
		return ghSource, groupByPin(ghSource, matching), nil
	}
	return ghSource, []pinGroup{{ref: ghRef, targets: matching}}, nil
}

// runGroups updates every group. With one group, its error is returned. With several groups, a failed
// group is shown as failed rows and the other groups continue.
func (u *updateRun) runGroups(groups []pinGroup) (results []agentcommon.SummaryRow, displays, commits []string, err error) {
	for _, group := range groups {
		groupResults, display, commit, groupErr := u.updateGroup(group)
		if groupErr != nil {
			if len(groups) == 1 {
				return nil, nil, nil, groupErr
			}
			groupResults = failedRows(group.targets, groupErr)
		} else {
			displays = appendUnique(displays, display)
			if commit != "" {
				commits = appendUnique(commits, commit)
			}
		}
		results = append(results, groupResults...)
	}
	return results, displays, commits, nil
}

// summaryVersion joins the versions that the groups updated to. JSON keeps the raw values. The table
// shows each one with the "v" prefix, as the other commands do.
func summaryVersion(displays []string, format string) string {
	shown := displays
	if !strings.EqualFold(format, "json") {
		shown = make([]string, len(displays))
		for i, display := range displays {
			shown[i] = agentcommon.WithVersionPrefix(display)
		}
	}
	return strings.Join(shown, ", ")
}

// updatePin is the GitHub source and ref that an update installs. The source is empty for a local skill.
type updatePin struct {
	source string
	ref    string
}

// changesPin reports whether the install in target was made from another source or ref than pin. Then the same
// commit is still reinstalled, so that the manifest records the new source and ref. A local update never changes it.
func (pin updatePin) changesPin(target common.AgentTarget) bool {
	if pin.source == "" {
		return false
	}
	manifest, err := agentcommon.ReadInstallInfoManifest(target.DestinationDir, common.SkillInfoManifestFile)
	if err != nil || manifest == nil {
		return false
	}
	return !strings.EqualFold(manifest.Source, pin.source) || manifest.RequestedRef != pin.ref
}

func preUpdateTargets(targets []common.AgentTarget, targetVersion, targetDisplay string, pin updatePin, force, quiet bool) []preUpdate {
	out := make([]preUpdate, 0, len(targets))
	for _, agentTarget := range targets {
		record := preUpdate{agentTarget: agentTarget}
		installedVersion, err := publish.ReadInstalledSkillVersion(agentTarget.DestinationDir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				record.failureReason = fmt.Sprintf("skill not installed at %s; run 'jf agent skills install' first", agentTarget.DestinationDir)
			} else {
				record.failureReason = err.Error()
			}
			if !quiet {
				log.Info(fmt.Sprintf("Skipping update for agent %s at %s: %s", agentTarget.Agent.Name, agentTarget.DestinationDir, record.failureReason))
			}
			out = append(out, record)
			continue
		}
		record.installedVersion = installedVersion
		if installedVersion == targetVersion && !force && !pin.changesPin(agentTarget) {
			record.alreadyAtTargetVersion = true
			if !quiet {
				log.Info(fmt.Sprintf("Skipping update for agent %s at %s: already at version %s (use --force to re-download)", agentTarget.Agent.Name, agentTarget.DestinationDir, targetDisplay))
			}
		}
		out = append(out, record)
	}
	return out
}

func initialResultsAndUpdatable(checks []preUpdate, targetDisplay string) ([]agentcommon.SummaryRow, []preUpdate) {
	results := make([]agentcommon.SummaryRow, 0, len(checks))
	updatable := make([]preUpdate, 0, len(checks))
	for _, preUpdateCheck := range checks {
		switch {
		case preUpdateCheck.failureReason != "":
			results = append(results, summaryRowFor(preUpdateCheck.agentTarget, agentcommon.SummaryStatusFailed, preUpdateCheck.failureReason))
		case preUpdateCheck.alreadyAtTargetVersion:
			results = append(results, summaryRowFor(preUpdateCheck.agentTarget, agentcommon.SummaryStatusSkipped, fmt.Sprintf("version already %s; use --force to reinstall", targetDisplay)))
		default:
			updatable = append(updatable, preUpdateCheck)
		}
	}
	return results, updatable
}

func summaryRowFor(agentTarget common.AgentTarget, status, detail string) agentcommon.SummaryRow {
	return agentcommon.SummaryRow{
		Agent:  agentTarget.Agent.Name,
		Scope:  string(agentTarget.Scope),
		Path:   agentTarget.DestinationDir,
		Status: status,
		Detail: detail,
	}
}

func logDryRun(slug, targetDisplay string, checks []preUpdate) {
	for _, preUpdateCheck := range checks {
		switch {
		case preUpdateCheck.failureReason != "":
			log.Info(fmt.Sprintf("[dry-run] Would skip %s at %s: %s", slug, preUpdateCheck.agentTarget.DestinationDir, preUpdateCheck.failureReason))
		case preUpdateCheck.alreadyAtTargetVersion:
			log.Info(fmt.Sprintf("[dry-run] Skill '%s' already at %s at %s", slug, agentcommon.WithVersionPrefix(targetDisplay), preUpdateCheck.agentTarget.DestinationDir))
		case preUpdateCheck.installedVersion == "":
			log.Info(fmt.Sprintf("[dry-run] Would install skill '%s' %s to %s", slug, agentcommon.WithVersionPrefix(targetDisplay), preUpdateCheck.agentTarget.DestinationDir))
		default:
			log.Info(fmt.Sprintf("[dry-run] Would update skill '%s' from %s -> %s at %s", slug, agentcommon.WithVersionPrefix(common.ShortCommit(preUpdateCheck.installedVersion)), agentcommon.WithVersionPrefix(targetDisplay), preUpdateCheck.agentTarget.DestinationDir))
		}
	}
}

// updateOneSkill updates a single install target using the already-fetched tree in unzipDir:
// it renames the live install aside, copies from unzipDir, restores the backup on failure, then removes the backup on success.
func updateOneSkill(unzipDir string, installCommand *install.InstallCommand, check preUpdate) agentcommon.SummaryRow {
	agentTarget := check.agentTarget
	slugBase := filepath.Base(agentTarget.DestinationDir)
	parent := filepath.Dir(agentTarget.DestinationDir)

	install.WarnIfSourceChanges(agentTarget.DestinationDir, installCommand.Source())
	backupPath, err := reserveUpdateBackupPath(parent, slugBase)
	if err != nil {
		return summaryRowFor(agentTarget, agentcommon.SummaryStatusFailed, err.Error())
	}
	if err := os.Rename(agentTarget.DestinationDir, backupPath); err != nil {
		return summaryRowFor(agentTarget, agentcommon.SummaryStatusFailed, fmt.Sprintf("could not move current skill aside for update: %s", err.Error()))
	}

	rows := installCommand.CopyExtractedToTargets(unzipDir, []common.AgentTarget{agentTarget})
	if len(rows) != 1 {
		_ = os.RemoveAll(agentTarget.DestinationDir)
		if restoreErr := os.Rename(backupPath, agentTarget.DestinationDir); restoreErr != nil {
			return summaryRowFor(agentTarget, agentcommon.SummaryStatusFailed, fmt.Sprintf("internal error: unexpected copy result count; restore failed: %s", restoreErr.Error()))
		}
		return summaryRowFor(agentTarget, agentcommon.SummaryStatusFailed, "internal error: unexpected copy result count")
	}
	row := rows[0]
	if row.Status != agentcommon.SummaryStatusOK {
		_ = os.RemoveAll(agentTarget.DestinationDir)
		if restoreErr := os.Rename(backupPath, agentTarget.DestinationDir); restoreErr != nil {
			row.Detail = fmt.Sprintf("%s; could not restore previous install: %s", row.Detail, restoreErr.Error())
		}
		return row
	}

	if err := os.RemoveAll(backupPath); err != nil {
		log.Warn(fmt.Sprintf("Update succeeded but previous copy at %s could not be deleted: %s", backupPath, err.Error()))
	} else {
		backupRoot := filepath.Join(parent, skillBackupDirName)
		_ = os.Remove(backupRoot)
	}

	return summaryRowFor(agentTarget, agentcommon.SummaryStatusOK, agentcommon.SummaryDetailOKInstall)
}

func finalError(results []agentcommon.SummaryRow) error {
	if len(results) == 0 {
		return nil
	}
	for _, result := range results {
		if result.Status != agentcommon.SummaryStatusFailed {
			return nil
		}
	}
	return fmt.Errorf("update failed for all targets (see summary above)")
}

func reserveUpdateBackupPath(installBase, slug string) (string, error) {
	backupRoot := filepath.Join(installBase, skillBackupDirName)
	// #nosec G301 -- update backup dir under user skill tree; permissive mode matches install copy behavior for tooling access.
	if err := os.MkdirAll(backupRoot, 0o755); err != nil {
		return "", fmt.Errorf("could not create %s directory: %w", skillBackupDirName, err)
	}
	pattern := slug + "-backup-*"
	d, err := os.MkdirTemp(backupRoot, pattern)
	if err != nil {
		return "", fmt.Errorf("could not reserve update backup path: %w", err)
	}
	if err := os.Remove(d); err != nil {
		return "", fmt.Errorf("could not prepare update backup path: %w", err)
	}
	return d, nil
}
