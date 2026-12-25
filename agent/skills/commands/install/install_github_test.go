package install

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-artifactory/agent/skills/common"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/jfrog/jfrog-client-go/utils/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	commitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	labelA  = "0.0.0-20261204153020-aaaaaaaaaaaa"
)

// fakeSkillsServer answers the Skills API calls of the install command and records the requests.
type fakeSkillsServer struct {
	mu            sync.Mutex
	requests      []string
	localVersions map[string][]string // slug -> versions
	searchResults []map[string]any
	// download answers: status 0 means 200.
	downloadStatus int
	downloadCommit string
	downloadLabel  string
}

func (f *fakeSkillsServer) start(t *testing.T) *config.ServerDetails {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.URL.RequestURI())
		f.mu.Unlock()
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/api/v1/download"):
			if f.downloadStatus != 0 {
				w.WriteHeader(f.downloadStatus)
				writeBody(t, w, []byte(`{"errors":[{"message":"denied"}]}`))
				return
			}
			zipBytes := skillZip(t, "---\nname: s\n---\n")
			w.Header().Set("X-JFrog-Skill-Version", f.downloadCommit)
			if f.downloadLabel != "" {
				w.Header().Set("X-JFrog-Skill-Label", f.downloadLabel)
			}
			writeBody(t, w, zipBytes)
		case strings.HasSuffix(path, "/api/v1/search"):
			writeJSON(t, w, map[string]any{"results": f.searchResults, "total": len(f.searchResults)})
		case strings.HasSuffix(path, "/versions"):
			parts := strings.Split(path, "/")
			slug := parts[len(parts)-2]
			items := []map[string]any{}
			for _, v := range f.localVersions[slug] {
				items = append(items, map[string]any{"version": v})
			}
			writeJSON(t, w, map[string]any{"items": items})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return &config.ServerDetails{Url: srv.URL + "/", ArtifactoryUrl: srv.URL + "/artifactory/"}
}

func (f *fakeSkillsServer) downloadQuery() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.requests {
		if strings.Contains(r, "/api/v1/download") {
			return r
		}
	}
	return ""
}

func (f *fakeSkillsServer) calls(substr string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.requests {
		if strings.Contains(r, substr) {
			n++
		}
	}
	return n
}

func claudeHarness() common.AgentSpec {
	return common.AgentSpec{Name: "claude-code", Config: agentcommon.AgentConfig{ProjectDir: ".claude/skills"}}
}

func cursorHarness() common.AgentSpec {
	return common.AgentSpec{Name: "cursor", Config: agentcommon.AgentConfig{ProjectDir: ".cursor/skills"}}
}

func readManifest(t *testing.T, dir string) *agentcommon.InstallInfoManifest {
	t.Helper()
	m, err := agentcommon.ReadInstallInfoManifest(dir, common.SkillInfoManifestFile)
	require.NoError(t, err)
	require.NotNil(t, m)
	return m
}

// --path: default branch. The summary shows the label; the manifest keeps the full commit.
func TestInstallGitHub_Path_DefaultBranch_LabelAndManifest(t *testing.T) {
	fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: labelA}
	base := t.TempDir()
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetInstallPath(base).SetQuiet(true)
	require.NoError(t, ic.Run())

	assert.Equal(t, labelA, ic.DisplayVersion())
	m := readManifest(t, filepath.Join(base, "find-skills"))
	assert.Equal(t, "vercel-labs/skills", m.Source)
	assert.Equal(t, commitA, m.InstalledVersion)
	assert.Empty(t, m.RequestedRef)
	assert.NotContains(t, fake.downloadQuery(), "tag=")
	assert.NotContains(t, fake.downloadQuery(), "commit=")
	assert.Zero(t, fake.calls("/versions"), "a GitHub skill makes no versions call")
}

// --harness claude-code with a tag: the tag is sent, the manifest records the requested ref and the commit.
func TestInstallGitHub_HarnessClaude_Tag(t *testing.T) {
	fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: "v1.2.0"}
	project := t.TempDir()
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetVersion("v1.2.0").SetAgents([]common.AgentSpec{claudeHarness()}).
		SetProjectDir(project).SetQuiet(true)
	require.NoError(t, ic.Run())

	assert.Contains(t, fake.downloadQuery(), "tag=v1.2.0")
	assert.Equal(t, "v1.2.0", ic.DisplayVersion())
	m := readManifest(t, filepath.Join(project, ".claude", "skills", "find-skills"))
	assert.Equal(t, "v1.2.0", m.RequestedRef)
	assert.Equal(t, commitA, m.InstalledVersion)
	assert.Equal(t, "claude-code", m.Agent)
}

// --harness cursor with a full commit.
func TestInstallGitHub_HarnessCursor_FullCommit(t *testing.T) {
	fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: labelA}
	project := t.TempDir()
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetVersion(commitA).SetAgents([]common.AgentSpec{cursorHarness()}).
		SetProjectDir(project).SetQuiet(true)
	require.NoError(t, ic.Run())

	q := fake.downloadQuery()
	assert.Contains(t, q, "commit="+commitA)
	assert.NotContains(t, q, "tag=")
	m := readManifest(t, filepath.Join(project, ".cursor", "skills", "find-skills"))
	assert.Equal(t, commitA, m.RequestedRef)
}

// A 0.0.0-<time>-<sha12> label goes to the server in the tag parameter. The CLI does not search or resolve it.
func TestInstallGitHub_VersionLabelIsSentAsTag(t *testing.T) {
	fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: labelA}
	project := t.TempDir()
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetVersion(labelA).SetAgents([]common.AgentSpec{cursorHarness()}).
		SetProjectDir(project).SetQuiet(true)
	require.NoError(t, ic.Run())
	assert.Contains(t, fake.downloadQuery(), "tag="+labelA)
	assert.NotContains(t, fake.downloadQuery(), "commit=")
	assert.Zero(t, fake.calls("/api/v1/search"))
	m := readManifest(t, filepath.Join(project, ".cursor", "skills", "find-skills"))
	assert.Equal(t, commitA, m.InstalledVersion)
	assert.Equal(t, labelA, m.InstalledLabel)
	assert.Equal(t, labelA, m.RequestedRef)
}

// A short commit is not special: the CLI sends it to the server as a tag, with no search. A tag named like a
// short commit (deadbeef) works. A short commit that is not a tag gets the not found error of the server.
func TestInstallGitHub_ShortCommitIsSentAsTag(t *testing.T) {
	fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: labelA}
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetVersion("deadbeef").SetInstallPath(t.TempDir()).SetQuiet(true)
	require.NoError(t, ic.Run())
	assert.Contains(t, fake.downloadQuery(), "tag=deadbeef")
	assert.NotContains(t, fake.downloadQuery(), "commit=")
	assert.Zero(t, fake.calls("/api/v1/search"))
}

// Several sources and no --source: in quiet mode the command fails and lists the sources. Nothing is downloaded.
func TestInstallGitHub_SeveralSourcesWithoutSource_FailsAndListsSources(t *testing.T) {
	fake := &fakeSkillsServer{searchResults: []map[string]any{
		{"name": "find-skills", "version": labelA, "commit": commitA, "source": "a/one"},
		{"name": "find-skills", "version": labelA, "commit": commitB, "source": "b/two"},
		{"name": "find-skills-extra", "version": labelA, "commit": commitB, "source": "c/three"},
	}}
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetInstallPath(t.TempDir()).SetQuiet(true)
	err := ic.Run()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "a/one")
	assert.Contains(t, err.Error(), "b/two")
	assert.NotContains(t, err.Error(), "c/three", "a substring match is not a source")
	assert.Contains(t, err.Error(), "--source")
	assert.Zero(t, fake.calls("/api/v1/download"))
}

// One source known and no --source: the command asks first. When it cannot ask, it fails and names the source.
func TestInstallGitHub_SingleKnownSourceWithoutSource(t *testing.T) {
	tests := []struct {
		name         string
		quiet        bool
		answer       bool
		wantAsked    bool
		wantDownload bool
		wantErr      string
	}{
		{name: "quiet mode fails and asks for --source", quiet: true, wantErr: "pass --source owner/repo"},
		{name: "the user agrees", answer: true, wantAsked: true, wantDownload: true},
		{name: "the user refuses", answer: false, wantAsked: true, wantErr: "--source owner/repo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !tt.quiet && agentcommon.IsNonInteractive() {
				t.Skip("the question is asked only in an interactive terminal")
			}
			asked := false
			previous := askYesNo
			t.Cleanup(func() { askYesNo = previous })
			askYesNo = func(string, bool) bool {
				asked = true
				return tt.answer
			}
			fake := &fakeSkillsServer{
				downloadCommit: commitA, downloadLabel: labelA,
				searchResults: []map[string]any{{"name": "find-skills", "version": labelA, "commit": commitA, "source": "vercel-labs/skills"}},
			}
			ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
				SetInstallPath(t.TempDir()).SetQuiet(tt.quiet)
			err := ic.Run()
			assert.Equal(t, tt.wantAsked, asked)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			if tt.wantDownload {
				assert.Contains(t, fake.downloadQuery(), "source=vercel-labs%2Fskills")
				return
			}
			assert.Zero(t, fake.calls("/api/v1/download"))
		})
	}
}

// In quiet or CI mode a GitHub skill is never installed without --source, unless --allow-github-install or
// JFROG_SKILLS_ALLOW_GITHUB_INSTALL=true allows it. JFROG_SKILLS_DISABLE_QUIET_FAILURE is another opt-in (evidence of
// local skills) and does not allow it. The opt-in cannot choose between several sources.
func TestInstallGitHub_QuietOptIn(t *testing.T) {
	oneSource := []map[string]any{{"name": "find-skills", "version": labelA, "commit": commitA, "source": "vercel-labs/skills"}}
	twoSources := []map[string]any{
		{"name": "find-skills", "version": labelA, "commit": commitA, "source": "a/one"},
		{"name": "find-skills", "version": labelA, "commit": commitB, "source": "b/two"},
	}
	tests := []struct {
		name         string
		env          map[string]string
		flag         bool
		version      string
		results      []map[string]any
		wantDownload bool
		wantErr      string
	}{
		{name: "no version, fails by default", results: oneSource, wantErr: "--allow-github-install"},
		{name: "no version, the error names the variable", results: oneSource, wantErr: "JFROG_SKILLS_ALLOW_GITHUB_INSTALL"},
		{name: "no version, the flag installs the one source", flag: true, results: oneSource, wantDownload: true},
		{name: "no version, the variable installs the one source", env: map[string]string{"JFROG_SKILLS_ALLOW_GITHUB_INSTALL": "true"}, results: oneSource, wantDownload: true},
		{name: "no version, the variable set to false still fails", env: map[string]string{"JFROG_SKILLS_ALLOW_GITHUB_INSTALL": "false"}, results: oneSource, wantErr: "pass --source owner/repo"},
		{name: "no version, the evidence opt-in does not allow it", env: map[string]string{"JFROG_SKILLS_DISABLE_QUIET_FAILURE": "true"}, results: oneSource, wantErr: "pass --source owner/repo"},
		{name: "no version, the opt-in cannot choose between sources", flag: true, results: twoSources, wantErr: "several GitHub sources"},
		{name: "version, fails by default", version: "v1.2.0", results: oneSource, wantErr: "--allow-github-install"},
		{name: "version, the flag uses it as a tag", flag: true, version: "v1.2.0", results: oneSource, wantDownload: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A case without an env entry must not inherit the opt-in from the process.
			t.Setenv("JFROG_SKILLS_ALLOW_GITHUB_INSTALL", "")
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			previous := askYesNo
			t.Cleanup(func() { askYesNo = previous })
			askYesNo = func(string, bool) bool {
				t.Error("a command that cannot ask must not ask")
				return false
			}
			fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: labelA, searchResults: tt.results}
			ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
				SetInstallPath(t.TempDir()).SetQuiet(true).SetAllowGitHubInstall(tt.flag)
			if tt.version != "" {
				ic.SetVersion(tt.version)
			}
			err := ic.Run()
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Zero(t, fake.calls("/api/v1/download"))
				return
			}
			require.NoError(t, err)
			assert.Contains(t, fake.downloadQuery(), "source=vercel-labs%2Fskills")
			if tt.version != "" {
				assert.Contains(t, fake.downloadQuery(), "tag="+tt.version)
			}
		})
	}
}

// With the opt-in, a terminal does not ask either.
func TestInstallGitHub_OptInSkipsTheQuestion(t *testing.T) {
	if agentcommon.IsNonInteractive() {
		t.Skip("the question is asked only in an interactive terminal")
	}
	previous := askYesNo
	t.Cleanup(func() { askYesNo = previous })
	askYesNo = func(string, bool) bool {
		t.Error("the opt-in must skip the question")
		return false
	}
	fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: labelA, searchResults: []map[string]any{
		{"name": "find-skills", "version": labelA, "commit": commitA, "source": "vercel-labs/skills"},
	}}
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetInstallPath(t.TempDir()).SetAllowGitHubInstall(true)
	require.NoError(t, ic.Run())
	assert.Contains(t, fake.downloadQuery(), "source=vercel-labs%2Fskills")
}

// Nothing found without --source: the error asks for --source.
func TestInstallGitHub_NothingFoundAsksForSource(t *testing.T) {
	fake := &fakeSkillsServer{}
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("nope").
		SetInstallPath(t.TempDir()).SetQuiet(true)
	err := ic.Run()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--source owner/repo")
}

// Same name as a local skill and no --source: the local skill is chosen. No search, no GitHub download.
func TestInstall_LocalWinsOverGitHubWithoutSource(t *testing.T) {
	fake := &fakeSkillsServer{
		localVersions: map[string][]string{"frontend-design": {"2.1.0"}},
		searchResults: []map[string]any{{"name": "frontend-design", "version": "v1.2.0", "commit": commitA, "source": "anthropics/skills"}},
	}
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("frontend-design").
		SetInstallPath(t.TempDir()).SetQuiet(true)
	require.NoError(t, ic.resolveVersionOrSource())
	assert.Equal(t, "2.1.0", ic.Version())
	assert.False(t, ic.IsGitHub())
	assert.Zero(t, fake.calls("/api/v1/search"))
	assert.Zero(t, fake.calls("/api/v1/download"))
}

// With --source the GitHub skill is chosen, even when a local skill has the same name.
func TestInstallGitHub_SourceWinsOverLocal(t *testing.T) {
	fake := &fakeSkillsServer{
		downloadCommit: commitA, downloadLabel: "v1.2.0",
		localVersions: map[string][]string{"frontend-design": {"2.1.0"}},
	}
	base := t.TempDir()
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("frontend-design").
		SetSource("anthropics/skills").SetInstallPath(base).SetQuiet(true)
	require.NoError(t, ic.Run())
	assert.Equal(t, "anthropics/skills", readManifest(t, filepath.Join(base, "frontend-design")).Source)
}

// A copy from another source is replaced as a whole: no file of the old skill stays.
func TestInstallGitHub_OverLocalCopyReplacesItCleanly(t *testing.T) {
	fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: labelA}
	base := t.TempDir()
	dir := filepath.Join(base, "find-skills")
	require.NoError(t, agentcommon.EnsureDestinationDir(dir))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "STALE.txt"), []byte("old"), 0o600))
	require.NoError(t, agentcommon.WriteInstallInfoManifest(dir, common.SkillInfoManifestFile, agentcommon.InstallInfoManifest{
		Repo: "skills", Slug: "find-skills", InstalledVersion: "1.0.0", Scope: "project", Agent: "path",
	}))

	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetInstallPath(base).SetQuiet(true)
	require.NoError(t, ic.Run())

	assert.NoFileExists(t, filepath.Join(dir, "STALE.txt"))
	assert.Equal(t, "vercel-labs/skills", readManifest(t, dir).Source)
	entries, err := os.ReadDir(base)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "the backup of the old copy is removed")
}

// A copy from the same source is installed over as before: the source did not change.
func TestInstallGitHub_SameSourceKeepsMergeBehavior(t *testing.T) {
	fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: labelA}
	base := t.TempDir()
	dir := filepath.Join(base, "find-skills")
	require.NoError(t, agentcommon.EnsureDestinationDir(dir))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "NOTES.txt"), []byte("mine"), 0o600))
	require.NoError(t, agentcommon.WriteInstallInfoManifest(dir, common.SkillInfoManifestFile, agentcommon.InstallInfoManifest{
		Repo: "skills", Slug: "find-skills", InstalledVersion: commitB, Scope: "project", Agent: "path", Source: "vercel-labs/skills",
	}))

	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("Vercel-Labs/skills").SetInstallPath(base).SetQuiet(true)
	require.NoError(t, ic.Run())
	assert.FileExists(t, filepath.Join(dir, "NOTES.txt"))
}

func TestWarnIfSourceChanges(t *testing.T) {
	dir := t.TempDir()
	assert.False(t, WarnIfSourceChanges(dir, "o/r"), "no manifest is not a change")
	require.NoError(t, agentcommon.WriteInstallInfoManifest(dir, common.SkillInfoManifestFile, agentcommon.InstallInfoManifest{Source: "o/r"}))
	assert.False(t, WarnIfSourceChanges(dir, "O/R"))
	assert.True(t, WarnIfSourceChanges(dir, "x/y"))
	assert.True(t, WarnIfSourceChanges(dir, ""), "GitHub to local is a change")
}

// A tag that moved: the same --version gives another commit, so update sees a change (it compares commits).
func TestInstallGitHub_MovedTagGivesNewCommit(t *testing.T) {
	fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: "v1.2.0"}
	sd := fake.start(t)
	first := NewInstallCommand().SetServerDetails(sd).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetRef("v1.2.0").SetInstallPath(t.TempDir()).SetQuiet(true)
	require.NoError(t, first.Run())

	fake.downloadCommit = commitB
	second := NewInstallCommand().SetServerDetails(sd).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetRef("v1.2.0").SetInstallPath(t.TempDir()).SetQuiet(true)
	require.NoError(t, second.Run())

	assert.Equal(t, commitA, first.Version())
	assert.Equal(t, commitB, second.Version())
	assert.Equal(t, first.Label(), second.Label(), "the label is the same tag, the commit differs")
}

// A 403 on download: the error is a permission error and no Xray call is made.
func TestInstallGitHub_Forbidden_NoXrayCall(t *testing.T) {
	fake := &fakeSkillsServer{downloadStatus: http.StatusForbidden}
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetInstallPath(t.TempDir()).SetQuiet(true)
	err := ic.Run()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read permission")
	assert.Zero(t, fake.calls("xray"))
	assert.Zero(t, fake.calls("graphql"))
}

// The server sends no label: the summary falls back to the commit.
func TestInstallGitHub_NoLabelFallsBackToCommit(t *testing.T) {
	fake := &fakeSkillsServer{downloadCommit: commitA}
	ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
		SetSource("vercel-labs/skills").SetInstallPath(t.TempDir()).SetQuiet(true)
	require.NoError(t, ic.Run())
	assert.Equal(t, commitA, ic.DisplayVersion())
}

func TestConfirmVersionAsGitHubRef(t *testing.T) {
	previous := askYesNo
	t.Cleanup(func() { askYesNo = previous })
	ic := &InstallCommand{slug: "find-skills", version: "1.2.3", repoKey: "skills"}

	tests := []struct {
		name    string
		sources []string
		answer  bool
		asked   bool
		wantErr bool
	}{
		{name: "one source and the user agrees", sources: []string{"o/r"}, answer: true, asked: true},
		{name: "one source and the user declines", sources: []string{"o/r"}, answer: false, asked: true, wantErr: true},
		{name: "several sources are chosen by the user later", sources: []string{"o/r", "x/y"}, asked: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked := false
			askYesNo = func(string, bool) bool {
				asked = true
				return tt.answer
			}
			err := ic.confirmVersionAsGitHubRef(tt.sources)
			assert.Equal(t, tt.asked, asked)
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "--source owner/repo")
			} else {
				assert.NoError(t, err)
			}
		})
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

// The warning "without asking" names the chosen source. With several sources the command fails, so it must not
// say that it installs the skill.
func TestInstallGitHub_OptInWarningNamesTheChosenSource(t *testing.T) {
	t.Setenv("JFROG_SKILLS_ALLOW_GITHUB_INSTALL", "")
	twoSources := []map[string]any{
		{"name": "find-skills", "version": labelA, "commit": commitA, "source": "a/one"},
		{"name": "find-skills", "version": labelA, "commit": commitB, "source": "b/two"},
	}
	oneSource := []map[string]any{{"name": "find-skills", "version": labelA, "commit": commitA, "source": "a/one"}}
	for _, tt := range []struct {
		name        string
		results     []map[string]any
		version     string
		wantWarning bool
	}{
		{name: "several sources, no version", results: twoSources},
		{name: "several sources, with a version", results: twoSources, version: "v1.2.0"},
		{name: "one source, no version", results: oneSource, wantWarning: true},
		{name: "one source, with a version", results: oneSource, version: "v1.2.0", wantWarning: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			logged := &bytes.Buffer{}
			previous := log.GetLogger()
			log.SetLogger(log.NewLogger(log.INFO, logged))
			t.Cleanup(func() { log.SetLogger(previous) })
			fake := &fakeSkillsServer{downloadCommit: commitA, downloadLabel: labelA, searchResults: tt.results}
			ic := NewInstallCommand().SetServerDetails(fake.start(t)).SetRepoKey("skills").SetSlug("find-skills").
				SetInstallPath(t.TempDir()).SetQuiet(true).SetAllowGitHubInstall(true)
			if tt.version != "" {
				ic.SetVersion(tt.version)
			}

			err := ic.Run()

			if tt.wantWarning {
				require.NoError(t, err)
				assert.Contains(t, logged.String(), "GitHub source a/one without asking")
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "several GitHub sources")
			assert.NotContains(t, logged.String(), "without asking")
		})
	}
}

// A failed copy removes the folders that this install created, down to the topmost new one.
func TestCopyToTarget_FailureRemovesCreatedFolders(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "new-base", "find-skills")
	ic := &InstallCommand{slug: "find-skills"}

	err := ic.copyToTarget(filepath.Join(root, "missing-unzip-dir"), common.AgentTarget{DestinationDir: dest})
	require.Error(t, err)

	assert.NoDirExists(t, filepath.Join(root, "new-base"))
}

// A failed copy keeps a folder that existed before the install.
func TestCopyToTarget_FailureKeepsExistingFolder(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "find-skills")
	require.NoError(t, os.MkdirAll(dest, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dest, "NOTES.txt"), []byte("mine"), 0o600))
	ic := &InstallCommand{slug: "find-skills"}

	err := ic.copyToTarget(filepath.Join(root, "missing-unzip-dir"), common.AgentTarget{DestinationDir: dest})
	require.Error(t, err)

	assert.FileExists(t, filepath.Join(dest, "NOTES.txt"))
}
