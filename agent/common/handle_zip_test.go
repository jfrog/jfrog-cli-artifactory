package common

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jfrog/jfrog-cli-artifactory/agent/common/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnzipFile(t *testing.T) {
	srcDir := t.TempDir()
	destDir := t.TempDir()

	zipPath := filepath.Join(srcDir, "test.zip")
	testutil.CreateTestZip(t, zipPath, map[string]string{
		"SKILL.md":        "---\nname: test\n---",
		"main.py":         "print('hello')",
		"utils/helper.py": "pass",
	})

	err := UnzipFile(zipPath, destDir)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(destDir, "SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "name: test")

	data, err = os.ReadFile(filepath.Join(destDir, "main.py"))
	require.NoError(t, err)
	assert.Equal(t, "print('hello')", string(data))

	data, err = os.ReadFile(filepath.Join(destDir, "utils", "helper.py"))
	require.NoError(t, err)
	assert.Equal(t, "pass", string(data))
}

func TestUnzipFile_RejectsPathTraversal(t *testing.T) {
	srcDir := t.TempDir()
	destDir := t.TempDir()

	zipPath := filepath.Join(srcDir, "evil.zip")
	testutil.CreateTestZip(t, zipPath, map[string]string{
		"../../outside.txt": "escaped",
	})

	err := UnzipFile(zipPath, destDir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "illegal file path in zip")
	assert.Contains(t, err.Error(), "../../outside.txt")

	_, err = os.Stat(filepath.Join(filepath.Dir(destDir), "outside.txt"))
	assert.True(t, os.IsNotExist(err))
}

func TestUnzipFileWithLimits(t *testing.T) {
	files := map[string]string{"a.txt": "12345", "b.txt": "12345", "c.txt": "12345"}
	zipPath := filepath.Join(t.TempDir(), "s.zip")
	testutil.CreateTestZip(t, zipPath, files)

	require.NoError(t, UnzipFileWithLimits(zipPath, t.TempDir(), ExtractLimits{MaxFiles: 3, MaxTotalBytes: 15}), "at the limits")
	require.NoError(t, UnzipFileWithLimits(zipPath, t.TempDir(), ExtractLimits{}), "no limits")

	err := UnzipFileWithLimits(zipPath, t.TempDir(), ExtractLimits{MaxFiles: 2})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "3 entries; the limit is 2")

	dest := t.TempDir()
	err = UnzipFileWithLimits(zipPath, dest, ExtractLimits{MaxTotalBytes: 14})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "larger than 14 bytes")
	entries, readErr := os.ReadDir(dest)
	require.NoError(t, readErr)
	assert.Empty(t, entries, "nothing is written when the headers already exceed the limit")
}

// The sizes in the zip headers can be wrong, so the copy itself stops at the limit.
func TestByteBudgetStopsAfterTheLimit(t *testing.T) {
	budget := newByteBudget(10)
	var out strings.Builder
	require.NoError(t, budget.copy(&out, strings.NewReader("123456")))
	err := budget.copy(&out, strings.NewReader("123456"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "larger than 10 bytes")
	assert.LessOrEqual(t, out.Len(), 11, "the writer gets at most one byte more than the limit")

	var free strings.Builder
	require.NoError(t, (*byteBudget)(nil).copy(&free, strings.NewReader("any size")))
	assert.Equal(t, "any size", free.String())
}
