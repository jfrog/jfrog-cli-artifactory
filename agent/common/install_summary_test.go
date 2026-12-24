package common

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"testing"

	"github.com/jfrog/jfrog-client-go/utils/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppendUpdateAllSummaryRows(t *testing.T) {
	rows := []SummaryRow{
		{Agent: "cursor", Scope: "project", Path: "/a/foo", Status: SummaryStatusOK, Detail: SummaryDetailOKInstall},
		{Agent: "cursor", Scope: "project", Path: "/a/bar", Status: SummaryStatusSkipped, Detail: "already at version"},
	}
	combined := AppendUpdateAllSummaryRows(nil, "foo", "1.0.0", rows)
	require.Len(t, combined, 2)
	assert.Equal(t, "cursor", combined[0].Agent)
	assert.Equal(t, "foo", combined[0].Name)
	assert.Equal(t, "project", combined[0].Scope)
	assert.Equal(t, "/a/foo", combined[0].Path)
	assert.Equal(t, "1.0.0", combined[0].Version)
	assert.Equal(t, "foo", combined[1].Name)
	assert.Equal(t, "/a/bar", combined[1].Path)
}

func TestAppendUpdateAllSummaryRows_PreservesFailedRows(t *testing.T) {
	rows := []SummaryRow{
		{
			Agent:  "claude",
			Scope:  "global",
			Path:   "/home/.claude/plugins/web",
			Status: SummaryStatusFailed,
			Detail: "download failed: connection reset",
		},
		{
			Agent:  "cursor",
			Scope:  "project",
			Path:   "/proj/.cursor/plugins/web",
			Status: SummaryStatusFailed,
			Detail: "plugin not installed at /proj/.cursor/plugins/web; run 'jf agent plugins install' first",
		},
	}
	combined := AppendUpdateAllSummaryRows(nil, "web", "2.0.0", rows)
	require.Len(t, combined, 2)

	assert.Equal(t, "web", combined[0].Name)
	assert.Equal(t, "2.0.0", combined[0].Version)
	assert.Equal(t, SummaryStatusFailed, combined[0].Status)
	assert.Equal(t, "download failed: connection reset", combined[0].Detail)

	assert.Equal(t, "web", combined[1].Name)
	assert.Equal(t, SummaryStatusFailed, combined[1].Status)
	assert.Contains(t, combined[1].Detail, "not installed")
}

func TestAppendUpdateAllSummaryRows_EmptyInput(t *testing.T) {
	combined := AppendUpdateAllSummaryRows(nil, "foo", "1.0.0", nil)
	assert.Empty(t, combined)

	combined = AppendUpdateAllSummaryRows(combined, "foo", "1.0.0", []SummaryRow{})
	assert.Empty(t, combined)
}

func TestAppendUpdateAllSummaryRows_AppendsToExistingDest(t *testing.T) {
	existing := []UpdateAllSummaryRow{
		{Agent: "cursor", Name: "alpha", Scope: "project", Path: "/a/alpha", Status: SummaryStatusOK, Version: "1.0.0"},
	}
	rows := []SummaryRow{
		{Agent: "claude", Scope: "global", Path: "/g/beta", Status: SummaryStatusSkipped, Detail: "already at version"},
	}
	combined := AppendUpdateAllSummaryRows(existing, "beta", "2.0.0", rows)
	require.Len(t, combined, 2)
	assert.Equal(t, "alpha", combined[0].Name)
	assert.Equal(t, "beta", combined[1].Name)
	assert.Equal(t, "2.0.0", combined[1].Version)
	assert.Equal(t, SummaryStatusSkipped, combined[1].Status)
}

func TestAppendUpdateAllSummaryRows_MultipleSlugs(t *testing.T) {
	var combined []UpdateAllSummaryRow
	combined = AppendUpdateAllSummaryRows(combined, "foo", "1.0.0", []SummaryRow{
		{Agent: "cursor", Scope: "project", Path: "/a/foo", Status: SummaryStatusOK, Detail: SummaryDetailOKInstall},
	})
	combined = AppendUpdateAllSummaryRows(combined, "bar", "3.0.0", []SummaryRow{
		{Agent: "cursor", Scope: "project", Path: "/a/bar", Status: SummaryStatusFailed, Detail: "could not move current plugin aside"},
	})
	require.Len(t, combined, 2)
	assert.Equal(t, "foo", combined[0].Name)
	assert.Equal(t, "1.0.0", combined[0].Version)
	assert.Equal(t, SummaryStatusOK, combined[0].Status)
	assert.Equal(t, "bar", combined[1].Name)
	assert.Equal(t, "3.0.0", combined[1].Version)
	assert.Equal(t, SummaryStatusFailed, combined[1].Status)
}

func TestPrintUpdateAllSummary_Empty(t *testing.T) {
	require.NoError(t, PrintUpdateAllSummary("Plugin", nil, "table"))
}

func TestPrintUpdateAllSummary_MixedStatuses_NoError(t *testing.T) {
	results := AppendUpdateAllSummaryRows(nil, "web", "2.0.0", []SummaryRow{
		{Agent: "cursor", Scope: "project", Path: "/p/web", Status: SummaryStatusOK, Detail: SummaryDetailOKInstall},
		{Agent: "claude", Scope: "global", Path: "/g/web", Status: SummaryStatusFailed, Detail: "download failed"},
	})
	require.NoError(t, PrintUpdateAllSummary("Plugin", results, "table"))
	require.NoError(t, PrintUpdateAllSummary("Plugin", results, "json"))
}

func TestPrintUpdateAllSummary_JSONRoundTrip_MixedStatuses(t *testing.T) {
	results := AppendUpdateAllSummaryRows(nil, "slug-a", "1.2.3", []SummaryRow{
		{Agent: "a1", Scope: "project", Path: "/p/a", Status: SummaryStatusOK, Detail: SummaryDetailOKInstall},
		{Agent: "a2", Scope: "project", Path: "/p/b", Status: SummaryStatusSkipped, Detail: "version already 1.2.3"},
		{Agent: "a3", Scope: "project", Path: "/p/c", Status: SummaryStatusFailed, Detail: "evidence verification failed"},
	})
	data, err := json.MarshalIndent(updateAllSummaryJSON{Results: results}, "", "  ")
	require.NoError(t, err)

	var payload updateAllSummaryJSON
	require.NoError(t, json.Unmarshal(data, &payload))
	require.Len(t, payload.Results, 3)
	assert.Equal(t, "slug-a", payload.Results[0].Name)
	assert.Equal(t, SummaryStatusFailed, payload.Results[2].Status)
	assert.Contains(t, payload.Results[2].Detail, "evidence")
}

func TestWithVersionPrefix(t *testing.T) {
	assert.Equal(t, "v1.0.0", WithVersionPrefix("1.0.0"))
	assert.Equal(t, "v1.0.0", WithVersionPrefix("v1.0.0"))
	assert.Equal(t, "v0.0.0-20261204153020-3f2a9c1e4b7d", WithVersionPrefix("0.0.0-20261204153020-3f2a9c1e4b7d"), "a local version gets the prefix; GitHub callers do not use this function")
	assert.Equal(t, "main", WithVersionPrefix("main"), "a branch name gets no prefix")
	assert.Equal(t, "release-1", WithVersionPrefix("release-1"))
	assert.Equal(t, "0123456789ab", WithVersionPrefix("0123456789ab"), "a short commit gets no prefix")
	assert.Equal(t, "0123456789abcdef0123456789abcdef01234567", WithVersionPrefix("0123456789abcdef0123456789abcdef01234567"), "a full commit gets no prefix")
	assert.Equal(t, "v123456789012.0", WithVersionPrefix("123456789012.0"), "a version with a dot is not a commit")
}

// captureStdout returns what fn prints to standard output.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	original := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = original }()
	fn()
	require.NoError(t, writer.Close())
	out, err := io.ReadAll(reader)
	require.NoError(t, err)
	return string(out)
}

// The JSON summary of a GitHub skill has the label (or tag) in version and the full commit in commit.
// A local skill has no commit field.
func TestPrintInstallSummaryWithCommit_JSON(t *testing.T) {
	label := "0.0.0-20261204153020-0123456789ab"
	commit := "0123456789abcdef0123456789abcdef01234567"
	rows := []SummaryRow{{Agent: "cursor", Scope: "project", Path: "/p", Status: SummaryStatusOK, Detail: SummaryDetailOKInstall}}

	out := captureStdout(t, func() {
		require.NoError(t, PrintInstallSummaryWithCommit("Skill", "s", label, commit, true, rows, "json"))
	})
	var payload map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &payload))
	assert.Equal(t, label, payload["version"])
	assert.Equal(t, commit, payload["commit"])

	out = captureStdout(t, func() {
		require.NoError(t, PrintInstallSummary("Skill", "s", "1.0.0", rows, "json"))
	})
	payload = map[string]any{}
	require.NoError(t, json.Unmarshal([]byte(out), &payload))
	assert.Equal(t, "1.0.0", payload["version"])
	assert.NotContains(t, payload, "commit", "a local skill has no commit")
}

// With several commits, the JSON has no top-level commit, and each row has its own. The table never shows a commit,
// and a GitHub label that starts with a digit keeps its form (no added "v").
func TestPrintInstallSummaryWithCommitSeveralCommits(t *testing.T) {
	label := "0.0.0-20261204153020-3f2a9c1e4b7d"
	rows := []SummaryRow{
		{Agent: "cursor", Scope: "project", Path: "/p/a", Status: SummaryStatusOK, Commit: "1111111111111111111111111111111111111111"},
		{Agent: "claude-code", Scope: "project", Path: "/p/b", Status: SummaryStatusOK, Commit: "2222222222222222222222222222222222222222"},
	}
	out := captureStdout(t, func() {
		require.NoError(t, PrintInstallSummaryWithCommit("Skill", "s", label+", v1.0.0", "", true, rows, "json"))
	})
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	assert.NotContains(t, got, "commit", "no single commit when the commits differ")
	results, ok := got["results"].([]any)
	require.True(t, ok, "results is a list")
	require.Len(t, results, 2)
	for i, row := range rows {
		result, ok := results[i].(map[string]any)
		require.True(t, ok, "each result is an object")
		assert.Equal(t, row.Commit, result["commit"])
	}

	logged := &bytes.Buffer{}
	previous := log.GetLogger()
	log.SetLogger(log.NewLogger(log.INFO, logged))
	t.Cleanup(func() { log.SetLogger(previous) })
	table := captureStdout(t, func() {
		require.NoError(t, PrintInstallSummaryWithCommit("Skill", "s", label, "", true, rows, "table"))
	})
	assert.NotContains(t, table, "1111111111", "the table never shows a commit")
	assert.NotContains(t, logged.String(), "1111111111", "the table never shows a commit")
	assert.Contains(t, logged.String(), "'s' "+label+":", "the table heading keeps the label as it is, without a v")
	assert.NotContains(t, logged.String(), "v"+label)
}

// An update summary must not say "Installed": the skill can be current, and a dry run changes no file.
func TestPrintUpdateSummaryWithCommitWording(t *testing.T) {
	rows := []SummaryRow{{Agent: "path", Scope: "path", Path: "/p", Status: SummaryStatusSkipped, Detail: "version already 2.0.0"}}
	for _, tc := range []struct {
		name         string
		dryRun       bool
		wantHeading  string
		wantTitle    string
		wantNotInOut []string
	}{
		{name: "update", wantHeading: "Skill update summary for 's' v2.0.0:", wantTitle: "Updated", wantNotInOut: []string{"Installed", "installation summary"}},
		{name: "dry run", dryRun: true, wantHeading: "Skill update summary (dry run) for 's' v2.0.0:", wantTitle: "Dry run", wantNotInOut: []string{"Installed", "installation summary"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logged := &bytes.Buffer{}
			previous := log.GetLogger()
			log.SetLogger(log.NewLogger(log.INFO, logged))
			t.Cleanup(func() { log.SetLogger(previous) })

			table := captureStdout(t, func() {
				require.NoError(t, PrintUpdateSummaryWithCommit("Skill", "s", "2.0.0", "", false, tc.dryRun, rows, "table"))
			})

			assert.Contains(t, logged.String(), tc.wantHeading)
			assert.Contains(t, logged.String()+table, tc.wantTitle)
			for _, word := range tc.wantNotInOut {
				assert.NotContains(t, logged.String()+table, word)
			}
		})
	}

	logged := &bytes.Buffer{}
	previous := log.GetLogger()
	log.SetLogger(log.NewLogger(log.INFO, logged))
	t.Cleanup(func() { log.SetLogger(previous) })
	captureStdout(t, func() {
		require.NoError(t, PrintInstallSummaryWithCommit("Skill", "s", "2.0.0", "", false, rows, "table"))
	})
	assert.Contains(t, logged.String(), "Skill installation summary for 's' v2.0.0:", "install keeps its heading")
}
