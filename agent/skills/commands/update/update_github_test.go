package update

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/install"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/common"
	"github.com/jfrog/jfrog-cli-core/v2/plugins/components"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/utils/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	commitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// updateServer is a fake Skills API: the GitHub download answers the current commit and label.
type updateServer struct {
	mu       sync.Mutex
	commit   string
	label    string
	requests []string
	// versions answers the local versions call (slug -> versions).
	versions map[string][]string
}

func (u *updateServer) downloads() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	var out []string
	for _, r := range u.requests {
		if strings.Contains(r, "/api/v1/download") {
			out = append(out, r)
		}
	}
	return out
}

func (u *updateServer) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.requests = append(u.requests, r.URL.RequestURI())
		commit, label := u.commit, u.label
		u.mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/api/v1/download"):
			zipBytes := skillZip(t, "---\nname: s\nversion: "+commit[:6]+"\n---\n")
			w.Header().Set("X-JFrog-Skill-Version", commit)
			w.Header().Set("X-JFrog-Skill-Label", label)
			writeBody(t, w, zipBytes)
		case strings.HasSuffix(r.URL.Path, "/versions"):
			parts := strings.Split(r.URL.Path, "/")
			items := []map[string]any{}
			for _, v := range u.versions[parts[len(parts)-2]] {
				items = append(items, map[string]any{"version": v})
			}
			writeJSON(t, w, map[string]any{"items": items})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func updateContext(serverURL, base string, extra map[string]string) *components.Context {
	ctx := &components.Context{Arguments: []string{"find-skills"}}
	ctx.PrintCommandHelp = func(string) error { return nil }
	flags := map[string]string{"url": serverURL + "/", "access-token": "t", "repo": "skills", "path": base}
	for k, v := range extra {
		flags[k] = v
	}
	for k, v := range flags {
		ctx.AddStringFlag(k, v)
	}
	ctx.AddBoolFlag("quiet", true)
	return ctx
}

func installedManifest(t *testing.T, base string) *agentcommon.InstallInfoManifest {
	t.Helper()
	m, err := agentcommon.ReadInstallInfoManifest(filepath.Join(base, "find-skills"), common.SkillInfoManifestFile)
	require.NoError(t, err)
	require.NotNil(t, m)
	return m
}

func seedGitHubInstall(t *testing.T, base, requestedRef string) {
	t.Helper()
	dir := filepath.Join(base, "find-skills")
	require.NoError(t, agentcommon.EnsureDestinationDir(dir))
	require.NoError(t, agentcommon.WriteInstallInfoManifest(dir, common.SkillInfoManifestFile, agentcommon.InstallInfoManifest{
		Repo: "skills", Slug: "find-skills", InstalledVersion: commitA, Scope: "project", Agent: "path",
		Source: "vercel-labs/skills", RequestedRef: requestedRef,
	}))
}

// Same commit: update is skipped and the install is not changed.
func TestRunUpdateGitHub_SameCommitIsSkipped(t *testing.T) {
	srv := &updateServer{commit: commitA, label: "0.0.0-20261204153020-aaaaaaaaaaaa"}
	url := srv.start(t)
	base := t.TempDir()
	seedGitHubInstall(t, base, "")

	require.NoError(t, RunUpdate(updateContext(url, base, nil)), "a skipped update is not an error")
	assert.Len(t, srv.downloads(), 1, "update downloads again to learn the commit")
	assert.Equal(t, commitA, installedManifest(t, base).InstalledVersion)
	assert.NoDirExists(t, filepath.Join(base, skillBackupDirName), "nothing was replaced")
}

// A new commit: update installs it and the manifest keeps the source and records the new commit.
func TestRunUpdateGitHub_NewCommitIsInstalled(t *testing.T) {
	srv := &updateServer{commit: commitB, label: "0.0.0-20261205090000-bbbbbbbbbbbb"}
	url := srv.start(t)
	base := t.TempDir()
	seedGitHubInstall(t, base, "")

	require.NoError(t, RunUpdate(updateContext(url, base, nil)))
	m := installedManifest(t, base)
	assert.Equal(t, commitB, m.InstalledVersion)
	assert.Equal(t, "vercel-labs/skills", m.Source)
}

// A tag that moved: the manifest requestedRef is a tag, the update sends the tag and installs the new commit.
func TestRunUpdateGitHub_MovedTagIsInstalled(t *testing.T) {
	srv := &updateServer{commit: commitB, label: "v1.2.0"}
	url := srv.start(t)
	base := t.TempDir()
	seedGitHubInstall(t, base, "v1.2.0")

	require.NoError(t, RunUpdate(updateContext(url, base, nil)))
	downloads := srv.downloads()
	require.Len(t, downloads, 1)
	assert.Contains(t, downloads[0], "tag=v1.2.0")
	m := installedManifest(t, base)
	assert.Equal(t, commitB, m.InstalledVersion)
	assert.Equal(t, "v1.2.0", m.RequestedRef)
}

// --version moves the skill to another tag.
func TestRunUpdateGitHub_VersionFlagSelectsTag(t *testing.T) {
	srv := &updateServer{commit: commitB, label: "v1.3.0"}
	url := srv.start(t)
	base := t.TempDir()
	seedGitHubInstall(t, base, "")

	require.NoError(t, RunUpdate(updateContext(url, base, map[string]string{"version": "v1.3.0"})))
	assert.Contains(t, srv.downloads()[0], "tag=v1.3.0")
	assert.Equal(t, "v1.3.0", installedManifest(t, base).RequestedRef)
}

// A manifest without a source is a local skill: update works as before (no GitHub download).
func TestRunUpdateLocalManifestUsesVersionsCall(t *testing.T) {
	srv := &updateServer{commit: commitA, versions: map[string][]string{"find-skills": {"2.0.0", "1.0.0"}}}
	url := srv.start(t)
	base := t.TempDir()
	dir := filepath.Join(base, "find-skills")
	require.NoError(t, agentcommon.EnsureDestinationDir(dir))
	require.NoError(t, agentcommon.WriteInstallInfoManifest(dir, common.SkillInfoManifestFile, agentcommon.InstallInfoManifest{
		Repo: "skills", Slug: "find-skills", InstalledVersion: "2.0.0", Scope: "project", Agent: "path",
	}))

	// Already at the latest local version: skipped, and no GitHub download is made.
	require.NoError(t, RunUpdate(updateContext(url, base, nil)))
	assert.Empty(t, srv.downloads())
	srv.mu.Lock()
	defer srv.mu.Unlock()
	called := false
	for _, r := range srv.requests {
		if strings.Contains(r, "/versions") {
			called = true
		}
	}
	assert.True(t, called, "a local skill resolves its version with the versions call")
}

func TestReportMovedRef(t *testing.T) {
	commit := "0123456789abcdef0123456789abcdef01234567"
	older := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tests := []struct {
		name          string
		ref           string
		installed     string
		recordedRef   string // the pin that the manifest recorded; "-" means another source
		wantInMessage string
	}{
		{name: "a commit pin never moves", ref: commit, installed: older, recordedRef: commit},
		{name: "a tag that moved is reported", ref: "v1", installed: older, recordedRef: "v1", wantInMessage: "The ref 'v1' of owner/repo moved"},
		{name: "the default branch that moved is reported", ref: "", installed: older, recordedRef: "", wantInMessage: "The default branch of owner/repo moved"},
		{name: "an unchanged commit is not reported", ref: "v1", installed: commit, recordedRef: "v1"},
		{name: "a changed pin is not a moved ref", ref: "v2", installed: older, recordedRef: "v1"},
		{name: "a target from another source is not a moved ref", ref: "", installed: older, recordedRef: "-"},
		{name: "an installed label is not reported", ref: "v1", installed: "0.0.0-20260101000000-0123456789ab", recordedRef: "v1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			previous := log.GetLogger()
			log.SetLogger(log.NewLogger(log.INFO, buf))
			t.Cleanup(func() { log.SetLogger(previous) })

			source, recorded := "owner/repo", tt.recordedRef
			if recorded == "-" {
				source, recorded = "other/repo", ""
			}
			target := writeTargetManifest(t, filepath.Join(t.TempDir(), "t"), source, recorded)
			reportMovedRef([]preUpdate{{agentTarget: target, installedVersion: tt.installed}}, "owner/repo", tt.ref, commit)

			if tt.wantInMessage == "" {
				assert.Empty(t, buf.String())
				return
			}
			assert.Contains(t, buf.String(), tt.wantInMessage)
		})
	}
}

func writeTargetManifest(t *testing.T, dir, source, requestedRef string) common.AgentTarget {
	t.Helper()
	require.NoError(t, agentcommon.EnsureDestinationDir(dir))
	require.NoError(t, agentcommon.WriteInstallInfoManifest(dir, common.SkillInfoManifestFile, agentcommon.InstallInfoManifest{
		Repo: "skills", Slug: "find-skills", InstalledVersion: commitA, Scope: "project", Agent: "path",
		Source: source, RequestedRef: requestedRef,
	}))
	return common.AgentTarget{DestinationDir: dir}
}

func TestResolveGitHubSourceKeepsEachTargetsOwnSource(t *testing.T) {
	base := t.TempDir()
	pinned := writeTargetManifest(t, filepath.Join(base, "pinned"), "o/r", "v1")
	sameAgain := writeTargetManifest(t, filepath.Join(base, "same"), "O/R", "v1")
	otherRef := writeTargetManifest(t, filepath.Join(base, "other-ref"), "o/r", "")
	otherSource := writeTargetManifest(t, filepath.Join(base, "other-source"), "x/y", "v1")
	local := writeTargetManifest(t, filepath.Join(base, "local"), "", "")

	groups := resolveGitHubSource("", []common.AgentTarget{pinned, sameAgain, otherRef, otherSource, local})
	require.Len(t, groups, 3, "one group for each source and ref; the local install is skipped")
	assert.Equal(t, pinGroup{source: "o/r", ref: "v1", targets: []common.AgentTarget{pinned, sameAgain}}, groups[0])
	assert.Equal(t, pinGroup{source: "o/r", ref: "", targets: []common.AgentTarget{otherRef}}, groups[1])
	assert.Equal(t, pinGroup{source: "x/y", ref: "v1", targets: []common.AgentTarget{otherSource}}, groups[2], "another source is updated from its own source")
}

// Without --source and --version, each target is updated by the source and ref that it recorded.
func TestPlanGroupsKeepsEveryPinWithoutFlags(t *testing.T) {
	base := t.TempDir()
	pinnedV1 := writeTargetManifest(t, filepath.Join(base, "a"), "o/r", "v1")
	pinnedV2 := writeTargetManifest(t, filepath.Join(base, "b"), "o/r", "v2")
	otherSource := writeTargetManifest(t, filepath.Join(base, "c"), "x/y", "v1")

	groups, err := planGroups("find-skills", common.SourceFlags{}, "", []common.AgentTarget{pinnedV1, pinnedV2, otherSource})
	require.NoError(t, err)
	require.Len(t, groups, 3)
	assert.Equal(t, pinGroup{source: "o/r", ref: "v1", targets: []common.AgentTarget{pinnedV1}}, groups[0])
	assert.Equal(t, pinGroup{source: "o/r", ref: "v2", targets: []common.AgentTarget{pinnedV2}}, groups[1])
	assert.Equal(t, pinGroup{source: "x/y", ref: "v1", targets: []common.AgentTarget{otherSource}}, groups[2])

	groups, err = planGroups("find-skills", common.SourceFlags{}, "v3", []common.AgentTarget{pinnedV1, pinnedV2})
	require.NoError(t, err)
	require.Len(t, groups, 1, "an explicit --version applies to every target of the same source")
	assert.Equal(t, "v3", groups[0].ref)
}

// The same commit is not a no-op when the source or the requested ref changes: the manifest must record the new pin.
func TestPreUpdateTargetsReinstallsWhenSourceOrRefChanges(t *testing.T) {
	base := t.TempDir()
	target := writeTargetManifest(t, filepath.Join(base, "t"), "o/r", "main")
	require.NoError(t, os.WriteFile(filepath.Join(target.DestinationDir, "SKILL.md"), []byte("---\nname: find-skills\n---\n"), 0o600))

	tests := []struct {
		name        string
		pin         updatePin
		wantSkipped bool
	}{
		{name: "same source and ref", pin: updatePin{source: "o/r", ref: "main"}, wantSkipped: true},
		{name: "source differs in case only", pin: updatePin{source: "O/R", ref: "main"}, wantSkipped: true},
		{name: "ref changes to a commit pin", pin: updatePin{source: "o/r", ref: commitA}},
		{name: "ref changes to the default branch", pin: updatePin{source: "o/r", ref: ""}},
		{name: "source changes", pin: updatePin{source: "x/y", ref: "main"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checks := preUpdateTargets([]common.AgentTarget{target}, commitA, commitA, tt.pin, false, true)
			require.Len(t, checks, 1)
			assert.Equal(t, tt.wantSkipped, checks[0].alreadyAtTargetVersion)
		})
	}
}

func TestPlanGroupsFlagsApplyToAllTargets(t *testing.T) {
	base := t.TempDir()
	first := writeTargetManifest(t, filepath.Join(base, "first"), "o/r", "v1")
	second := writeTargetManifest(t, filepath.Join(base, "second"), "", "")

	groups, err := planGroups("find-skills", common.SourceFlags{Source: "a/b"}, "v2", []common.AgentTarget{first, second})
	require.NoError(t, err)
	require.Len(t, groups, 1)
	assert.Equal(t, pinGroup{source: "a/b", ref: "v2", targets: []common.AgentTarget{first, second}}, groups[0])

	groups = resolveGitHubSource("v3", []common.AgentTarget{first, second})
	require.Len(t, groups, 1)
	assert.Equal(t, pinGroup{source: "o/r", ref: "v3", targets: []common.AgentTarget{first}}, groups[0], "a local install is still skipped")
}

func TestResolveGitHubSourceLocalInstallsOnly(t *testing.T) {
	local := writeTargetManifest(t, filepath.Join(t.TempDir(), "local"), "", "")
	groups := resolveGitHubSource("", []common.AgentTarget{local})
	require.Len(t, groups, 1)
	assert.Equal(t, pinGroup{targets: []common.AgentTarget{local}}, groups[0])
}

// A manifest that cannot be parsed does not tell where the skill came from. When no GitHub source is known, this is a
// local update and it works as before: no target is dropped. When a GitHub source is found, the target is skipped.
func TestResolveGitHubSourceUnreadableManifest(t *testing.T) {
	base := t.TempDir()
	broken := writeTargetManifest(t, filepath.Join(base, "broken"), "o/r", "")
	require.NoError(t, os.WriteFile(filepath.Join(broken.DestinationDir, ".jfrog", common.SkillInfoManifestFile), []byte("{not json"), 0o600))
	local := writeTargetManifest(t, filepath.Join(base, "local"), "", "")
	github := writeTargetManifest(t, filepath.Join(base, "github"), "o/r", "")

	groups := resolveGitHubSource("", []common.AgentTarget{broken, local})
	require.Len(t, groups, 1)
	assert.Equal(t, []common.AgentTarget{broken, local}, groups[0].targets, "a local update keeps every target")
	assert.Empty(t, groups[0].source)

	groups = resolveGitHubSource("", []common.AgentTarget{broken, github})
	require.Len(t, groups, 1)
	assert.Equal(t, []common.AgentTarget{github}, groups[0].targets, "with a GitHub source, the unreadable target is skipped")

	groups, err := planGroups("find-skills", common.SourceFlags{Source: "o/r"}, "", []common.AgentTarget{broken})
	require.NoError(t, err)
	require.Len(t, groups, 1, "--source names the source, so the target is used")
}

// A missing manifest keeps the old behavior: the skill is updated as a local skill.
func TestResolveGitHubSourceKeepsTargetWithoutManifest(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "by-hand")
	require.NoError(t, agentcommon.EnsureDestinationDir(dir))
	target := common.AgentTarget{DestinationDir: dir}
	groups := resolveGitHubSource("", []common.AgentTarget{target})
	require.Len(t, groups, 1)
	assert.Empty(t, groups[0].source)
	assert.Equal(t, []common.AgentTarget{target}, groups[0].targets)
}

// "update --source" keeps the pin of each target that came from the same source.
func TestGroupByPinKeepsOnePinPerTarget(t *testing.T) {
	base := t.TempDir()
	pinnedV1 := writeTargetManifest(t, filepath.Join(base, "a"), "o/r", "v1")
	pinnedV1Again := writeTargetManifest(t, filepath.Join(base, "b"), "O/R", "v1")
	pinnedV2 := writeTargetManifest(t, filepath.Join(base, "c"), "o/r", "v2")
	unpinned := writeTargetManifest(t, filepath.Join(base, "d"), "o/r", "")
	local := writeTargetManifest(t, filepath.Join(base, "e"), "", "")

	groups := groupByPin("o/r", []common.AgentTarget{pinnedV1, pinnedV1Again, pinnedV2, unpinned, local})
	require.Len(t, groups, 3)
	assert.Equal(t, pinGroup{source: "o/r", ref: "v1", targets: []common.AgentTarget{pinnedV1, pinnedV1Again}}, groups[0])
	assert.Equal(t, pinGroup{source: "o/r", ref: "v2", targets: []common.AgentTarget{pinnedV2}}, groups[1])
	assert.Equal(t, pinGroup{source: "o/r", ref: "", targets: []common.AgentTarget{unpinned, local}}, groups[2], "another source has no pin")
}

// A group that fails gets a failed row for each of its targets, so that the summary still shows the other groups.
func TestFailedRowsNamesEveryTarget(t *testing.T) {
	first := common.AgentTarget{DestinationDir: "/a/find-skills"}
	second := common.AgentTarget{DestinationDir: "/b/find-skills"}
	rows := failedRows([]common.AgentTarget{first, second}, errors.New("tag not found"))
	require.Len(t, rows, 2)
	for index, row := range rows {
		assert.Equal(t, agentcommon.SummaryStatusFailed, row.Status)
		assert.Equal(t, "tag not found", row.Detail)
		assert.Equal(t, []string{"/a/find-skills", "/b/find-skills"}[index], row.Path)
	}
}

// skillZip returns a zip with one SKILL.md. Errors fail the test.
func skillZip(t *testing.T, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zipWriter := zip.NewWriter(&buf)
	file, err := zipWriter.Create("SKILL.md")
	require.NoError(t, err)
	_, err = file.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, zipWriter.Close())
	return buf.Bytes()
}

// writeJSON writes body as JSON. An error fails the test (t.Errorf is safe in a handler goroutine).
func writeJSON(t *testing.T, w http.ResponseWriter, body any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("write json: %v", err)
	}
}

// writeBody writes raw bytes. An error fails the test.
func writeBody(t *testing.T, w http.ResponseWriter, body []byte) {
	t.Helper()
	if _, err := w.Write(body); err != nil {
		t.Errorf("write body: %v", err)
	}
}

// The dry run prints a GitHub tag, label or commit as the server sent it. A local version gets the "v" prefix.
func TestLogDryRunVersionPrefix(t *testing.T) {
	label := "0.0.0-20261204153020-3f2a9c1e4b7d"
	tests := []struct {
		name       string
		version    string
		fromGitHub bool
		want       string
	}{
		{name: "github label has no prefix", version: label, fromGitHub: true, want: "Would install skill 'find-skills' " + label + " to"},
		{name: "local version gets the prefix", version: "2.0.0", want: "Would install skill 'find-skills' v2.0.0 to"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			previous := log.GetLogger()
			log.SetLogger(log.NewLogger(log.INFO, buf))
			t.Cleanup(func() { log.SetLogger(previous) })
			logDryRun("find-skills", tt.version, []preUpdate{{agentTarget: common.AgentTarget{DestinationDir: "/d"}}}, tt.fromGitHub)
			assert.Contains(t, buf.String(), tt.want)
		})
	}
}

// A failed target did not get the new commit, so its row shows none.
func TestSetRowCommitSkipsFailedRows(t *testing.T) {
	rows := []agentcommon.SummaryRow{
		{Status: agentcommon.SummaryStatusOK},
		{Status: agentcommon.SummaryStatusSkipped},
		{Status: agentcommon.SummaryStatusFailed},
	}
	setRowCommit(rows, commitB)
	assert.Equal(t, commitB, rows[0].Commit)
	assert.Equal(t, commitB, rows[1].Commit)
	assert.Empty(t, rows[2].Commit, "a failed row has no commit")
}

// A dry run fails when every target fails, as the update does.
func TestFinalErrorAllFailed(t *testing.T) {
	failed := agentcommon.SummaryRow{Status: agentcommon.SummaryStatusFailed}
	assert.Error(t, finalError([]agentcommon.SummaryRow{failed, failed}))
	assert.NoError(t, finalError([]agentcommon.SummaryRow{failed, {Status: agentcommon.SummaryStatusOK}}))
}

// A dry run with one failed target and one target that an update would change does not fail.
func TestDryRunWithOneFailedTargetDoesNotFail(t *testing.T) {
	srv := &updateServer{commit: commitA, label: "v1", versions: map[string][]string{"find-skills": {"2.0.0"}}}
	url := srv.start(t)
	base := t.TempDir()
	good := writeTargetManifest(t, filepath.Join(base, "good"), "", "")
	missing := common.AgentTarget{DestinationDir: filepath.Join(base, "missing")}
	run := &updateRun{
		cmd:           install.NewInstallCommand(),
		serverDetails: &config.ServerDetails{ArtifactoryUrl: url + "/", AccessToken: "t"},
		repoKey:       "skills", slug: "find-skills", requestedVersion: "2.0.0", quiet: true, dryRun: true, tmpDir: t.TempDir(),
	}
	results, _, _, err := run.updateGroup(pinGroup{ref: "2.0.0", targets: []common.AgentTarget{good, missing}})
	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.NoError(t, finalError(results), "the good target would update, so the dry run does not fail")
	for _, row := range results {
		assert.Empty(t, row.Commit, "a dry run installs nothing, so a row has no commit")
	}

	results, _, _, err = run.updateGroup(pinGroup{ref: "2.0.0", targets: []common.AgentTarget{missing}})
	require.NoError(t, err)
	assert.Error(t, finalError(results), "every target fails")
}

// An unreadable manifest in a local update logs a warning that says how the target is treated.
func TestResolveGitHubSourceWarnsForUnreadableManifestInLocalUpdate(t *testing.T) {
	broken := writeTargetManifest(t, filepath.Join(t.TempDir(), "broken"), "", "")
	require.NoError(t, os.WriteFile(filepath.Join(broken.DestinationDir, ".jfrog", common.SkillInfoManifestFile), []byte("{not json"), 0o600))
	buf := &bytes.Buffer{}
	previous := log.GetLogger()
	log.SetLogger(log.NewLogger(log.WARN, buf))
	t.Cleanup(func() { log.SetLogger(previous) })

	groups := resolveGitHubSource("", []common.AgentTarget{broken})
	require.Len(t, groups, 1)
	assert.Empty(t, groups[0].source)
	assert.Contains(t, buf.String(), "treated as a local install")
	assert.Contains(t, buf.String(), "--source")
}
