package publish

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	agentcommon "github.com/jfrog/jfrog-cli-artifactory/agent/common"
	"github.com/jfrog/jfrog-cli-core/v2/utils/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func zipSkillFolder(skillDir string) (zipPath, tmpDir, hash string, err error) {
	return agentcommon.ZipPublishBundle(agentcommon.ZipPublishOptions{
		SourceDir:      skillDir,
		Slug:           "test",
		Version:        "1.0.0",
		TempDirPrefix:  "skill-publish-",
		ContentLabel:   "skill",
		HashWhileWrite: true,
	})
}

func TestParseSkillMeta(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: my-test-skill
description: A test skill for unit testing
version: 1.0.0
---

# My Test Skill

This is a test.
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	meta, err := ParseSkillMeta(dir)
	require.NoError(t, err)
	assert.Equal(t, "my-test-skill", meta.Name)
	assert.Equal(t, "A test skill for unit testing", meta.Description)
	assert.Equal(t, "1.0.0", meta.Version)
}

func TestParseSkillMeta_MissingName(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
description: No name here
version: 1.0.0
---
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	_, err := ParseSkillMeta(dir)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "missing required 'name' field")
}

func TestParseSkillMeta_NoFrontmatter(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# No frontmatter"), 0644))

	_, err := ParseSkillMeta(dir)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "frontmatter delimiter")
}

func TestParseSkillMeta_FileNotFound(t *testing.T) {
	_, err := ParseSkillMeta("/nonexistent/dir")
	assert.Error(t, err)
}

func TestStripQuotes(t *testing.T) {
	assert.Equal(t, "1.0.0", stripQuotes(`"1.0.0"`))
	assert.Equal(t, "1.0.0", stripQuotes(`'1.0.0'`))
	assert.Equal(t, "no-quotes", stripQuotes("no-quotes"))
	assert.Equal(t, "", stripQuotes(`""`))
	assert.Equal(t, "", stripQuotes(`''`))
	assert.Equal(t, "a", stripQuotes("a"))
	assert.Equal(t, `"mismatched'`, stripQuotes(`"mismatched'`))
}

func TestParseSkillMeta_QuotedVersion(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: quoted-skill
description: "A skill with quoted values"
version: "2.3.4"
---

# Quoted Skill
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	meta, err := ParseSkillMeta(dir)
	require.NoError(t, err)
	assert.Equal(t, "quoted-skill", meta.Name)
	assert.Equal(t, "A skill with quoted values", meta.Description)
	assert.Equal(t, "2.3.4", meta.Version)
}

func TestParseSkillMeta_SingleQuotedVersion(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: single-quoted-skill
version: '1.5.0'
---
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	meta, err := ParseSkillMeta(dir)
	require.NoError(t, err)
	assert.Equal(t, "single-quoted-skill", meta.Name)
	assert.Equal(t, "1.5.0", meta.Version)
}

func TestParseSkillMeta_FoldedBlockDescription(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: my-skill
version: 1.0.0
description: >
  Generates a structured test plan for a new package type.
  Use this skill whenever a developer wants test coverage.
---
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	meta, err := ParseSkillMeta(dir)
	require.NoError(t, err)
	assert.Equal(t, "Generates a structured test plan for a new package type. Use this skill whenever a developer wants test coverage.", meta.Description)
}

func TestParseSkillMeta_LiteralBlockDescription(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: my-skill
version: 1.0.0
description: |-
  First line.
  Second line.
---
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	meta, err := ParseSkillMeta(dir)
	require.NoError(t, err)
	assert.Equal(t, "First line. Second line.", meta.Description)
}

func TestUpdateSkillMetaVersion_ReplacesExisting(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: my-skill
description: A great skill
version: 1.0.0
---

# My Skill

Body content here.
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	err := UpdateSkillMetaVersion(dir, "2.0.0")
	require.NoError(t, err)

	meta, err := ParseSkillMeta(dir)
	require.NoError(t, err)
	assert.Equal(t, "2.0.0", meta.Version)
	assert.Equal(t, "my-skill", meta.Name)
	assert.Equal(t, "A great skill", meta.Description)

	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "Body content here.")
}

func TestUpdateSkillMetaVersion_QuotedVersion(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: quoted-skill
version: "1.0.0"
---

# Quoted
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	err := UpdateSkillMetaVersion(dir, "3.0.0")
	require.NoError(t, err)

	meta, err := ParseSkillMeta(dir)
	require.NoError(t, err)
	assert.Equal(t, "3.0.0", meta.Version)
}

func TestUpdateSkillMetaVersion_SingleQuotedVersion(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: sq-skill
version: '1.5.0'
---
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	err := UpdateSkillMetaVersion(dir, "1.6.0")
	require.NoError(t, err)

	meta, err := ParseSkillMeta(dir)
	require.NoError(t, err)
	assert.Equal(t, "1.6.0", meta.Version)
}

func TestUpdateSkillMetaVersion_NoVersionField(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: no-version-skill
description: No version here
---

# Content
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	err := UpdateSkillMetaVersion(dir, "1.0.0")
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	require.NoError(t, err)
	assert.Equal(t, skillMD, string(data))
}

func TestUpdateSkillMetaVersion_PreservesBody(t *testing.T) {
	dir := t.TempDir()
	skillMD := `---
name: body-skill
version: 0.1.0
---

# My Skill

Some **markdown** content with [links](https://example.com).

` + "```python\nprint('hello')\n```\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0644))

	err := UpdateSkillMetaVersion(dir, "0.2.0")
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	require.NoError(t, err)
	content := string(data)
	assert.Contains(t, content, "version: 0.2.0")
	assert.Contains(t, content, "Some **markdown** content with [links](https://example.com).")
	assert.Contains(t, content, "print('hello')")
}

func TestGeneratePredicateFile(t *testing.T) {
	dir := t.TempDir()
	path, err := GeneratePredicateFile(dir, "test-skill", "1.0.0")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	var p predicate
	require.NoError(t, json.Unmarshal(data, &p))
	assert.Equal(t, "test-skill", p.Skill)
	assert.Equal(t, "1.0.0", p.Version)
	assert.NotEmpty(t, p.PublishedAt)
	assert.True(t, strings.HasSuffix(p.PublishedAt, "Z"))
}

func TestGenerateMarkdownFile(t *testing.T) {
	dir := t.TempDir()
	path, err := GenerateMarkdownFile(dir, "test-skill", "2.0.0")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	content := string(data)
	assert.Contains(t, content, "# Publish Attestation")
	assert.Contains(t, content, "| Skill | test-skill |")
	assert.Contains(t, content, "| Version | 2.0.0 |")
	assert.Contains(t, content, "| Published at |")
}

func TestZipSkillFolder(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: test\n---"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.py"), []byte("print('hello')"), 0644))

	subDir := filepath.Join(dir, "utils")
	require.NoError(t, os.MkdirAll(subDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(subDir, "helper.py"), []byte("pass"), 0644))

	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".jfrog"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".jfrog", "skill-info.json"), []byte(`{"schemaVersion":1}`), 0644))

	// Create excludable files
	require.NoError(t, os.WriteFile(filepath.Join(dir, "test.pyc"), []byte("compiled"), 0644))

	zipPath, tmpDir, _, err := zipSkillFolder(dir)
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpDir) }()

	info, err := os.Stat(zipPath)
	require.NoError(t, err)
	assert.True(t, info.Size() > 0)

	r, err := zip.OpenReader(zipPath)
	require.NoError(t, err)
	defer func() { _ = r.Close() }()
	for _, f := range r.File {
		assert.False(t, strings.HasPrefix(filepath.ToSlash(f.Name), ".jfrog"), "zip must not include .jfrog: %s", f.Name)
	}
}

func TestResolveZipBuildsBundle(t *testing.T) {
	dir := createSkillDir(t)
	pc := NewPublishCommand().SetSkillDir(dir)

	zipPath, zipTmpDir, sha256Hex, err := pc.resolveZip("test", "1.0.0")
	require.NoError(t, err)
	// Guards against a leak if an assertion below fails before the explicit cleanup.
	defer func() { _ = os.RemoveAll(zipTmpDir) }()

	assert.Regexp(t, "^[0-9a-f]{64}$", sha256Hex, "third return value must be the SHA256 digest")

	require.NotEmpty(t, zipTmpDir)
	assert.Equal(t, zipTmpDir, filepath.Dir(zipPath), "second return value must be the temp dir holding the zip")

	onDisk, err := agentcommon.ComputeSHA256(zipPath)
	require.NoError(t, err)
	assert.Equal(t, onDisk, sha256Hex)

	require.NoError(t, os.RemoveAll(zipTmpDir))
	_, err = os.Stat(zipPath)
	assert.True(t, os.IsNotExist(err), "removing the returned temp dir must delete the zip")
}

func TestResolveZipReturnsTempDirOnWriteFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks on Windows requires elevated privileges")
	}

	dir := createSkillDir(t)
	// A dangling symlink is collected as a regular entry but fails to open during
	// the write, after the temp dir has already been created.
	require.NoError(t, os.Symlink(filepath.Join(dir, "missing.py"), filepath.Join(dir, "broken.py")))

	pc := NewPublishCommand().SetSkillDir(dir)

	_, zipTmpDir, _, err := pc.resolveZip("test", "1.0.0")
	require.Error(t, err)
	require.NotEmpty(t, zipTmpDir, "temp dir must be returned on failure so the caller can remove it")
	defer func() { _ = os.RemoveAll(zipTmpDir) }()

	_, statErr := os.Stat(zipTmpDir)
	assert.NoError(t, statErr, "temp dir is left on disk and would leak without caller cleanup")
}

func TestResolveZipUsesPrebuiltWhenPresent(t *testing.T) {
	dir := createSkillDir(t)
	zipDir := filepath.Join(dir, "zip")
	require.NoError(t, os.MkdirAll(zipDir, 0755))
	prebuilt := filepath.Join(zipDir, "test_1.0.0.zip")
	require.NoError(t, os.WriteFile(prebuilt, []byte("prebuilt-content"), 0644))

	pc := NewPublishCommand().SetSkillDir(dir)

	zipPath, zipTmpDir, sha256Hex, err := pc.resolveZip("test", "1.0.0")
	require.NoError(t, err)
	assert.Equal(t, prebuilt, zipPath)
	assert.Empty(t, sha256Hex, "prebuilt zips are hashed by the caller")
	assert.Empty(t, zipTmpDir, "prebuilt zips have no temp dir to clean up")

	// The flat upload keeps this base name, so evidence and the Xray gate must use
	// it rather than assuming the generated "{slug}-{version}.zip" form.
	assert.Equal(t, "test_1.0.0.zip", filepath.Base(zipPath))
}

func TestZipSkillFolderUsesForwardSlashPaths(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: test\n---"), 0644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "scripts", "helpers"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "scripts", "run.py"), []byte("print(1)"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "scripts", "helpers", "util.py"), []byte("pass"), 0644))

	zipPath, tmpDir, _, err := zipSkillFolder(dir)
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpDir) }()

	r, err := zip.OpenReader(zipPath)
	require.NoError(t, err)
	defer func() { _ = r.Close() }()

	names := make(map[string]bool, len(r.File))
	for _, file := range r.File {
		assert.NotContains(t, file.Name, "\\", "zip entry must use forward slashes")
		names[file.Name] = true
	}

	for _, want := range []string{"SKILL.md", "scripts/run.py", "scripts/helpers/util.py"} {
		assert.True(t, names[want], "expected entry %q in zip, got %v", want, names)
	}
}

func TestComputeSHA256(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "test.txt")
	require.NoError(t, os.WriteFile(testFile, []byte("hello world"), 0644))

	hash, err := agentcommon.ComputeSHA256(testFile)
	require.NoError(t, err)
	assert.Len(t, hash, 64)
	// SHA256 of "hello world"
	assert.Equal(t, "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9", hash)
}

func TestShouldExclude(t *testing.T) {
	tests := []struct {
		name    string
		relPath string
		isDir   bool
		exclude bool
	}{
		{"git dir", ".git", true, true},
		{"pycache", "__pycache__", true, true},
		{"node_modules", "node_modules", true, true},
		{"jfrog dir", ".jfrog", true, true},
		{"pyc file", "module.pyc", false, true},
		{"normal file", "main.py", false, false},
		{"ds store", ".DS_Store", false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := fakeFileInfo{name: filepath.Base(tt.relPath), dir: tt.isDir}
			assert.Equal(t, tt.exclude, agentcommon.ShouldExcludePublishPath(tt.relPath, info))
		})
	}
}

type fakeFileInfo struct {
	name string
	dir  bool
}

func (f fakeFileInfo) Name() string       { return f.name }
func (f fakeFileInfo) Size() int64        { return 0 }
func (f fakeFileInfo) Mode() os.FileMode  { return 0 }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return f.dir }
func (f fakeFileInfo) Sys() any           { return nil }

// ── Deterministic zip tests ──

func createSkillDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: test\n---"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.py"), []byte("print('hello')"), 0644))
	sub := filepath.Join(dir, "utils")
	require.NoError(t, os.MkdirAll(sub, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(sub, "helper.py"), []byte("pass"), 0644))
	return dir
}

func zipAndHash(t *testing.T, dir string) string {
	t.Helper()
	_, tmpDir, hash, err := zipSkillFolder(dir)
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpDir) }()
	require.NotEmpty(t, hash)
	return hash
}

func TestZipDeterministic_SameContentSameHash(t *testing.T) {
	dir := createSkillDir(t)
	hash1 := zipAndHash(t, dir)
	hash2 := zipAndHash(t, dir)
	assert.Equal(t, hash1, hash2, "zipping the same directory twice should produce identical checksums")
}

func TestZipDeterministic_ContentChangeDifferentHash(t *testing.T) {
	dir := createSkillDir(t)
	hash1 := zipAndHash(t, dir)

	// Change file content
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.py"), []byte("print('changed')"), 0644))
	hash2 := zipAndHash(t, dir)

	assert.NotEqual(t, hash1, hash2, "different content should produce different checksums")
}

func TestZipDeterministic_AllEntriesShareMaxMtime(t *testing.T) {
	dir := createSkillDir(t)

	// Set different mtimes on files
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	newest := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	require.NoError(t, os.Chtimes(filepath.Join(dir, "SKILL.md"), past, past))
	require.NoError(t, os.Chtimes(filepath.Join(dir, "main.py"), newest, newest))
	require.NoError(t, os.Chtimes(filepath.Join(dir, "utils", "helper.py"), past, past))

	zipPath, tmpDir, _, err := zipSkillFolder(dir)
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpDir) }()

	r, err := zip.OpenReader(zipPath)
	require.NoError(t, err)
	defer func() { _ = r.Close() }()

	for _, f := range r.File {
		assert.Equal(t, newest.Unix(), f.Modified.Unix(),
			"entry %s should have max mtime, got %v", f.Name, f.Modified)
	}
}

func TestZipDeterministic_ExtraFieldConsistent(t *testing.T) {
	dir := createSkillDir(t)

	// Zip twice and verify the Extra fields are identical across runs.
	// Go's zip writer adds a UT (Unix Timestamp) extra field via CreateHeader;
	// since our timestamps are uniform (max mtime), the extra bytes are deterministic.
	zipPath1, tmpDir1, _, err := zipSkillFolder(dir)
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpDir1) }()
	zipPath2, tmpDir2, _, err := zipSkillFolder(dir)
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpDir2) }()

	r1, err := zip.OpenReader(zipPath1)
	require.NoError(t, err)
	defer func() { _ = r1.Close() }()
	r2, err := zip.OpenReader(zipPath2)
	require.NoError(t, err)
	defer func() { _ = r2.Close() }()

	require.Equal(t, len(r1.File), len(r2.File))
	for i := range r1.File {
		assert.Equal(t, r1.File[i].Extra, r2.File[i].Extra,
			"Extra field for %s should be identical across runs", r1.File[i].Name)
	}
}

func TestZipDeterministic_PermissionsPreserved(t *testing.T) {
	dir := createSkillDir(t)

	if runtime.GOOS == "windows" {
		// Windows normalizes all files to 0644 since it doesn't support Unix permissions.
		zipPath, tmpDir, _, err := zipSkillFolder(dir)
		require.NoError(t, err)
		defer func() { _ = os.RemoveAll(tmpDir) }()
		r, err := zip.OpenReader(zipPath)
		require.NoError(t, err)
		defer func() { _ = r.Close() }()
		for _, f := range r.File {
			if f.Name == "main.py" {
				assert.Equal(t, os.FileMode(0644), f.Mode().Perm(),
					"main.py should have default 0644 on Windows")
			}
		}
		return
	}

	require.NoError(t, os.Chmod(filepath.Join(dir, "main.py"), 0755))
	zipPath, tmpDir, _, err := zipSkillFolder(dir)
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpDir) }()
	r, err := zip.OpenReader(zipPath)
	require.NoError(t, err)
	defer func() { _ = r.Close() }()
	for _, f := range r.File {
		if f.Name == "main.py" {
			assert.Equal(t, os.FileMode(0755), f.Mode().Perm(),
				"main.py should preserve 0755 permission")
		}
	}
}

func TestZipDeterministic_PermissionChangeDifferentHash(t *testing.T) {
	if runtime.GOOS == "windows" {
		// On Windows, chmod is a no-op so hashes stay the same.
		dir := createSkillDir(t)
		hash1 := zipAndHash(t, dir)
		_ = os.Chmod(filepath.Join(dir, "main.py"), 0755)
		hash2 := zipAndHash(t, dir)
		assert.Equal(t, hash1, hash2, "on Windows, chmod is a no-op so hashes should match")
		return
	}

	dir := createSkillDir(t)
	hash1 := zipAndHash(t, dir)
	require.NoError(t, os.Chmod(filepath.Join(dir, "main.py"), 0755))
	hash2 := zipAndHash(t, dir)
	assert.NotEqual(t, hash1, hash2, "permission change should produce different checksum")
}

func TestZipDeterministic_FilesSorted(t *testing.T) {
	dir := createSkillDir(t)
	// Add files that sort differently than filesystem order
	require.NoError(t, os.WriteFile(filepath.Join(dir, "zzz.py"), []byte("last"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aaa.py"), []byte("first"), 0644))

	zipPath, tmpDir, _, err := zipSkillFolder(dir)
	require.NoError(t, err)
	defer func() { _ = os.RemoveAll(tmpDir) }()

	r, err := zip.OpenReader(zipPath)
	require.NoError(t, err)
	defer func() { _ = r.Close() }()

	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	assert.True(t, sort.StringsAreSorted(names), "zip entries should be sorted, got: %v", names)
}

func TestCollectFiles_ExcludesCorrectly(t *testing.T) {
	dir := createSkillDir(t)
	// Add excluded files
	require.NoError(t, os.WriteFile(filepath.Join(dir, "cached.pyc"), []byte("x"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".DS_Store"), []byte("x"), 0644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "__pycache__"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "__pycache__", "mod.pyc"), []byte("x"), 0644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".jfrog"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".jfrog", "skill-info.json"), []byte("{}"), 0644))

	files, _, err := agentcommon.CollectPublishFiles(dir)
	require.NoError(t, err)

	var names []string
	for _, f := range files {
		names = append(names, f.RelPath)
		assert.NotContains(t, f.RelPath, ".pyc", "should exclude .pyc files")
		assert.NotContains(t, f.RelPath, ".DS_Store", "should exclude .DS_Store")
		assert.NotContains(t, f.RelPath, "__pycache__", "should exclude __pycache__")
		assert.NotContains(t, f.RelPath, ".jfrog", "should exclude .jfrog")
	}
	assert.Contains(t, names, "SKILL.md")
	assert.Contains(t, names, "main.py")
}

func TestCollectFiles_Sorted(t *testing.T) {
	dir := createSkillDir(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "zzz.py"), []byte("z"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aaa.py"), []byte("a"), 0644))

	files, _, err := agentcommon.CollectPublishFiles(dir)
	require.NoError(t, err)
	for i := 1; i < len(files); i++ {
		assert.True(t, filepath.ToSlash(files[i-1].RelPath) < filepath.ToSlash(files[i].RelPath),
			"files should be sorted: %s should come before %s", files[i-1].RelPath, files[i].RelPath)
	}
}

// Evidence and the Xray scan belong to the stored file. A virtual repository stores it in its default deployment repository.
func TestStorageRepo(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{name: "virtual with a default deployment repository", status: http.StatusOK, body: `{"rclass":"virtual","defaultDeploymentRepo":"skills-local"}`, want: "skills-local"},
		{name: "virtual without a visible default deployment repository", status: http.StatusOK, body: `{"rclass":"virtual"}`, want: "skills-virtual"},
		{name: "local repository", status: http.StatusOK, body: `{"rclass":"local"}`, want: "skills-virtual"},
		{name: "repository settings cannot be read", status: http.StatusForbidden, body: `{}`, want: "skills-virtual"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			pc := (&PublishCommand{}).SetServerDetails(&config.ServerDetails{Url: srv.URL + "/", ArtifactoryUrl: srv.URL + "/artifactory/"}).SetRepoKey("skills-virtual")
			assert.Equal(t, tt.want, pc.storageRepo())
		})
	}
}

// A remote repository cannot receive a skill. The check runs before any upload.
func TestCheckRepoClass(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{name: "remote repository", status: http.StatusOK, body: `{"rclass":"remote"}`, wantErr: true},
		{name: "local repository", status: http.StatusOK, body: `{"rclass":"local"}`},
		{name: "virtual repository", status: http.StatusOK, body: `{"rclass":"virtual","defaultDeploymentRepo":"skills-local"}`},
		{name: "settings cannot be read", status: http.StatusForbidden, body: `{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Method+" "+r.URL.Path)
				w.WriteHeader(tt.status)
				writeBody(t, w, tt.body)
			}))
			defer srv.Close()
			pc := (&PublishCommand{}).SetServerDetails(&config.ServerDetails{Url: srv.URL + "/", ArtifactoryUrl: srv.URL + "/artifactory/"}).SetRepoKey("skills-repo")

			err := pc.checkRepoClass()

			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "cannot publish to remote repository 'skills-repo'")
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, []string{"GET /artifactory/api/repositories/skills-repo"}, requests, "only the settings request, never an upload")
		})
	}
}

func TestIsRetryableUploadError(t *testing.T) {
	assert.False(t, isRetryableUploadError(fmt.Errorf("server response: 403 Forbidden")))
	assert.False(t, isRetryableUploadError(fmt.Errorf("server response: 404 Not Found")))
	assert.False(t, isRetryableUploadError(fmt.Errorf("server response: 405 Method Not Allowed")))
	assert.True(t, isRetryableUploadError(fmt.Errorf("server response: 429 Too Many Requests")))
	assert.True(t, isRetryableUploadError(fmt.Errorf("server response: 503 Service Unavailable")))
	assert.True(t, isRetryableUploadError(fmt.Errorf("connection reset by peer")), "no status: a network error")
	assert.True(t, isRetryableUploadError(fmt.Errorf("Post \"https://x/y\": EOF")), "no status: the server closed the connection")
	assert.False(t, isRetryableUploadError(fmt.Errorf("no default server configured")), "no status: an error of the CLI itself")
}

// A failure that cannot pass is sent once. A server error is tried again, up to uploadRetries times.
func TestUploadTriesAgainOnlyWhenItCanHelp(t *testing.T) {
	oldWait := uploadRetryWait
	uploadRetryWait = func(int) time.Duration { return 0 }
	defer func() { uploadRetryWait = oldWait }()
	zip := filepath.Join(t.TempDir(), "skill-1.0.0.zip")
	require.NoError(t, os.WriteFile(zip, []byte("zip content"), 0o600))
	for _, tc := range []struct {
		name        string
		status      int
		wantUploads int
	}{
		{name: "403 is not repeated", status: http.StatusForbidden, wantUploads: 1},
		{name: "405 is not repeated", status: http.StatusMethodNotAllowed, wantUploads: 1},
		{name: "503 is repeated", status: http.StatusServiceUnavailable, wantUploads: 1 + uploadRetries},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uploads := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Checksum-Deploy") != "true" {
					uploads++
				}
				// Read the body first: on Windows a server that answers before it reads the zip gives the client
				// "connection forcibly closed" and no status.
				_, _ = io.Copy(io.Discard, r.Body)
				w.WriteHeader(tc.status)
				writeBody(t, w, `{"errors":[{"status":`+strconv.Itoa(tc.status)+`}]}`)
			}))
			defer srv.Close()
			pc := (&PublishCommand{}).SetServerDetails(&config.ServerDetails{Url: srv.URL + "/", ArtifactoryUrl: srv.URL + "/artifactory/"})

			_, err := pc.upload(zip, "skills-repo/skill/1.0.0/", false)

			require.Error(t, err)
			assert.Equal(t, tc.wantUploads, uploads)
		})
	}
}

// A user who cannot read the default deployment repository of a virtual repository still gets the Xray check on the
// repository that holds the file: an AQL search names it.
func TestStoredRepoAfterUpload(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{name: "the file is in a member repository", status: http.StatusOK, body: `{"results":[{"repo":"skills-local"}]}`, want: "skills-local"},
		{name: "no match", status: http.StatusOK, body: `{"results":[]}`, want: "skills-virtual"},
		{name: "the search fails", status: http.StatusForbidden, body: `{}`, want: "skills-virtual"},
		{name: "not JSON", status: http.StatusOK, body: `<html>`, want: "skills-virtual"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var query string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read request body: %v", err)
				}
				query = r.Method + " " + r.URL.Path + " " + string(body)
				w.WriteHeader(tc.status)
				writeBody(t, w, tc.body)
			}))
			defer srv.Close()
			pc := (&PublishCommand{}).SetServerDetails(&config.ServerDetails{Url: srv.URL + "/", ArtifactoryUrl: srv.URL + "/artifactory/"}).SetRepoKey("skills-virtual")

			assert.Equal(t, tc.want, pc.storedRepoAfterUpload("skill", "1.0.0", "skill-1.0.0.zip"))
			assert.Contains(t, query, "POST /artifactory/api/search/aql")
			assert.Contains(t, query, `"name":"skill-1.0.0.zip"`)
			assert.Contains(t, query, `"path":"skill/1.0.0"`)
		})
	}
}

// Only a virtual repository that hid its default deployment repository is searched after the upload.
func TestResolveStoredRepoSearchesOnlyWhenUnresolved(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		writeBody(t, w, `{"results":[{"repo":"skills-local"}]}`)
	}))
	defer srv.Close()
	pc := (&PublishCommand{}).SetServerDetails(&config.ServerDetails{Url: srv.URL + "/", ArtifactoryUrl: srv.URL + "/artifactory/"}).SetRepoKey("skills-virtual")

	assert.Equal(t, "skills-local", pc.resolveStoredRepo("skills-local", "skill", "1.0.0", "skill-1.0.0.zip"), "resolved before: no search")
	assert.Equal(t, 0, requests)

	pc.repoUnresolved = true
	assert.Equal(t, "skills-local", pc.resolveStoredRepo("skills-virtual", "skill", "1.0.0", "skill-1.0.0.zip"))
	assert.Equal(t, 1, requests)
}

func TestStorageRepoMarksAnUnresolvedVirtualRepository(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, `{"rclass":"virtual"}`) // a user without update permission does not see the default
	}))
	defer srv.Close()
	pc := (&PublishCommand{}).SetServerDetails(&config.ServerDetails{Url: srv.URL + "/", ArtifactoryUrl: srv.URL + "/artifactory/"}).SetRepoKey("skills-virtual")

	assert.Equal(t, "skills-virtual", pc.storageRepo())
	assert.True(t, pc.repoUnresolved)
}

// writeBody writes text to the response. A write error fails the test.
func writeBody(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		t.Errorf("write body: %v", err)
	}
}
