package update

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/commands/install"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/common"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReserveUpdateBackupPath(t *testing.T) {
	base := t.TempDir()
	p, err := reserveUpdateBackupPath(base, "skill-a")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(base, skillBackupDirName), filepath.Dir(p))
	assert.Contains(t, filepath.Base(p), "skill-a-backup-")
	_, err = os.Stat(p)
	require.True(t, errors.Is(err, fs.ErrNotExist), "reserved path must not exist until rename")
}

func TestPreUpdateTargets_NotInstalled(t *testing.T) {
	base := t.TempDir()
	target := common.AgentTarget{
		Agent:          common.AgentSpec{Name: "cursor"},
		Scope:          common.ScopeProject,
		DestinationDir: filepath.Join(base, "missing"),
	}
	checks := preUpdateTargets([]common.AgentTarget{target}, "1.0.0", "1.0.0", updatePin{}, false, true)
	require.Len(t, checks, 1)
	assert.Contains(t, checks[0].failureReason, "not installed")
}

func TestPreUpdateTargets_UpToDate(t *testing.T) {
	dir := skillDir(t, "---\nname: web\nversion: 2.0.0\n---\n")
	target := common.AgentTarget{
		Agent:          common.AgentSpec{Name: "cursor"},
		Scope:          common.ScopeProject,
		DestinationDir: dir,
	}
	checks := preUpdateTargets([]common.AgentTarget{target}, "2.0.0", "2.0.0", updatePin{}, false, true)
	require.Len(t, checks, 1)
	assert.True(t, checks[0].alreadyAtTargetVersion)
	assert.Equal(t, "2.0.0", checks[0].installedVersion)
}

func TestPreUpdateTargets_UpToDate_UsesManifestVersion(t *testing.T) {
	dir := skillDir(t, "---\nname: web\nversion: 1.0.0\n---\n")
	require.NoError(t, agentcommon.WriteInstallInfoManifest(dir, common.SkillInfoManifestFile, common.SkillInfoManifest{
		Repo:             "r",
		Slug:             "web",
		InstalledVersion: "2.0.0",
		Scope:            "project",
		Agent:            "cursor",
	}))
	target := common.AgentTarget{
		Agent:          common.AgentSpec{Name: "cursor"},
		Scope:          common.ScopeProject,
		DestinationDir: dir,
	}
	checks := preUpdateTargets([]common.AgentTarget{target}, "2.0.0", "2.0.0", updatePin{}, false, true)
	require.Len(t, checks, 1)
	assert.True(t, checks[0].alreadyAtTargetVersion)
	assert.Equal(t, "2.0.0", checks[0].installedVersion)
}

func TestPreUpdateTargets_ForceOverridesUpToDate(t *testing.T) {
	dir := skillDir(t, "---\nname: web\nversion: 2.0.0\n---\n")
	target := common.AgentTarget{
		Agent:          common.AgentSpec{Name: "cursor"},
		Scope:          common.ScopeProject,
		DestinationDir: dir,
	}
	checks := preUpdateTargets([]common.AgentTarget{target}, "2.0.0", "2.0.0", updatePin{}, true, true)
	require.Len(t, checks, 1)
	assert.False(t, checks[0].alreadyAtTargetVersion)
}

func TestInitialResultsAndUpdatable_Mixed(t *testing.T) {
	checks := []preUpdate{
		{agentTarget: common.AgentTarget{Agent: common.AgentSpec{Name: "a1"}, Scope: common.ScopeProject, DestinationDir: "/x/a1"}, failureReason: "not installed"},
		{agentTarget: common.AgentTarget{Agent: common.AgentSpec{Name: "a2"}, Scope: common.ScopeProject, DestinationDir: "/x/a2"}, alreadyAtTargetVersion: true, installedVersion: "1.0.0"},
		{agentTarget: common.AgentTarget{Agent: common.AgentSpec{Name: "a3"}, Scope: common.ScopeProject, DestinationDir: "/x/a3"}, installedVersion: "1.0.0"},
	}
	results, updatable := initialResultsAndUpdatable(checks, "2.0.0")
	require.Len(t, results, 2)
	require.Len(t, updatable, 1)
	assert.Equal(t, agentcommon.SummaryStatusFailed, results[0].Status)
	assert.Equal(t, agentcommon.SummaryStatusSkipped, results[1].Status)
	assert.Equal(t, "a3", updatable[0].agentTarget.Agent.Name)
}

func TestFinalError_AllOK(t *testing.T) {
	results := []agentcommon.SummaryRow{
		{Status: agentcommon.SummaryStatusOK},
		{Status: agentcommon.SummaryStatusSkipped},
	}
	require.NoError(t, finalError(results))
}

func TestFinalError_PartialSuccess(t *testing.T) {
	results := []agentcommon.SummaryRow{
		{Status: agentcommon.SummaryStatusFailed},
		{Status: agentcommon.SummaryStatusOK},
	}
	require.NoError(t, finalError(results))
}

func TestFinalError_AllFailed(t *testing.T) {
	results := []agentcommon.SummaryRow{
		{Status: agentcommon.SummaryStatusFailed},
		{Status: agentcommon.SummaryStatusFailed},
	}
	err := finalError(results)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed for all targets")
}

func TestUpdateOneSkill_SuccessRemovesBackup(t *testing.T) {
	dir := skillDir(t, "---\nname: web\nversion: 1.0.0\n---\n")
	check := preUpdate{
		agentTarget: common.AgentTarget{
			Agent:          common.AgentSpec{Name: "cursor"},
			Scope:          common.ScopeProject,
			DestinationDir: dir,
		},
		installedVersion: "1.0.0",
	}

	src := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("---\nname: web\nversion: 2.0.0\n---\n"), 0o644))

	installCommand := install.NewInstallCommand()
	row := updateOneSkill(src, installCommand, check)
	assert.Equal(t, agentcommon.SummaryStatusOK, row.Status)
	assert.Equal(t, agentcommon.SummaryDetailOKInstall, row.Detail)

	entries, err := os.ReadDir(filepath.Dir(dir))
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.ElementsMatch(t, []string{"web"}, names)

	backupRoot := filepath.Join(filepath.Dir(dir), skillBackupDirName)
	_, statErr := os.Stat(backupRoot)
	require.Error(t, statErr)
	assert.True(t, os.IsNotExist(statErr), skillBackupDirName+" should be removed when empty after successful update")
	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "2.0.0")
}

func skillDir(t *testing.T, skillMD string) string {
	t.Helper()
	base := t.TempDir()
	dir := filepath.Join(base, "web")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0o644))
	return dir
}

func TestSummaryVersion(t *testing.T) {
	tests := []struct {
		name     string
		displays []string
		format   string
		want     string
	}{
		{name: "json keeps the raw version", displays: []string{"2.0.0"}, format: "json", want: "2.0.0"},
		{name: "json is case-insensitive", displays: []string{"2.0.0"}, format: "JSON", want: "2.0.0"},
		{name: "json joins raw versions", displays: []string{"1.0.0", "v2.0.0"}, format: "json", want: "1.0.0, v2.0.0"},
		{name: "table adds the prefix", displays: []string{"2.0.0"}, format: "table", want: "v2.0.0"},
		{name: "table keeps a tag prefix", displays: []string{"v1.2.0"}, format: "table", want: "v1.2.0"},
		{name: "table prefixes each version", displays: []string{"1.0.0", "2.0.0"}, format: "table", want: "v1.0.0, v2.0.0"},
		{name: "table keeps a branch label", displays: []string{"main"}, format: "table", want: "main"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, summaryVersion(tt.displays, tt.format))
		})
	}
}

func TestNotInstalledRows(t *testing.T) {
	missing := common.AgentTarget{Agent: common.AgentSpec{Name: "cursor"}, Scope: common.ScopeProject, DestinationDir: filepath.Join(t.TempDir(), "missing")}
	installed := common.AgentTarget{Agent: common.AgentSpec{Name: "claude"}, Scope: common.ScopeProject, DestinationDir: skillDir(t, "---\nname: web\nversion: 2.0.0\n---\n")}

	rows := notInstalledRows([]common.AgentTarget{missing})
	require.Len(t, rows, 1)
	assert.Equal(t, agentcommon.SummaryStatusFailed, rows[0].Status)
	assert.Contains(t, rows[0].Detail, "skill not installed at "+missing.DestinationDir)

	assert.Nil(t, notInstalledRows([]common.AgentTarget{missing, installed}), "one installed target lets the update go on")
	assert.Nil(t, notInstalledRows([]common.AgentTarget{installed}))
}

// A skill that is installed nowhere makes no request: a GitHub skill has no local versions, so the version list
// would only answer 404 and hide the real reason.
func TestUpdateGroupNotInstalledMakesNoServerCall(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	target := common.AgentTarget{Agent: common.AgentSpec{Name: "path"}, Scope: common.ScopePath, DestinationDir: filepath.Join(t.TempDir(), "tagged-skill")}
	run := &updateRun{
		cmd:           install.NewInstallCommand(),
		serverDetails: &config.ServerDetails{ArtifactoryUrl: srv.URL + "/artifactory/"},
		repoKey:       "skills-remote", slug: "tagged-skill", tmpDir: t.TempDir(),
	}

	rows, display, commit, err := run.updateGroup(pinGroup{targets: []common.AgentTarget{target}})

	require.NoError(t, err)
	assert.Equal(t, 0, requests)
	assert.Empty(t, display)
	assert.Empty(t, commit)
	require.Len(t, rows, 1)
	assert.Contains(t, rows[0].Detail, "skill not installed at")
	assert.Error(t, finalError(rows), "every target failed, so the command fails")
}
