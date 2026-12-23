package common

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ExtractLimits bounds what a zip from an untrusted source may write. A zero value means no limit.
type ExtractLimits struct {
	// MaxFiles is the largest number of entries in the zip.
	MaxFiles int
	// MaxTotalBytes is the largest total size of all entries after extraction.
	MaxTotalBytes int64
}

// UnzipFile extracts src into dest, rejecting entries that escape the destination directory.
func UnzipFile(src, dest string) error {
	return UnzipFileWithLimits(src, dest, ExtractLimits{})
}

// UnzipFileWithLimits is UnzipFile for a zip from an untrusted source: it also stops when the zip
// has more entries or writes more bytes than the limits allow.
func UnzipFileWithLimits(src, dest string, limits ExtractLimits) error {
	zipReader, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer func() {
		// Best-effort close after zip read.
		_ = zipReader.Close()
	}()

	if err := checkDeclaredSize(zipReader.File, limits); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, InstallDirMode); err != nil {
		return err
	}
	budget := newByteBudget(limits.MaxTotalBytes)

	for _, entry := range zipReader.File {
		// #nosec G305 -- path traversal is checked immediately below
		entryPath := filepath.Join(dest, entry.Name)

		if !strings.HasPrefix(filepath.Clean(entryPath), filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("illegal file path in zip: %s", entry.Name)
		}

		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(entryPath, entry.Mode()); err != nil {
				return err
			}
			continue
		}

		// #nosec G301 -- install files need to be readable
		if err := os.MkdirAll(filepath.Dir(entryPath), InstallDirMode); err != nil {
			return err
		}

		if err := extractZipEntry(entry, entryPath, budget); err != nil {
			return err
		}
	}
	return nil
}

func extractZipEntry(entry *zip.File, outputPath string, budget *byteBudget) error {
	if strings.Contains(outputPath, "..") {
		return fmt.Errorf("illegal file path: %s", outputPath)
	}

	entryReader, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() {
		// Best-effort close after zip entry read.
		_ = entryReader.Close()
	}()

	cleanOutputPath := filepath.Clean(outputPath)
	// #nosec G304 -- outputPath is validated in UnzipFile and above to be under the extraction directory
	outputFile, err := os.OpenFile(cleanOutputPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, entry.Mode())
	if err != nil {
		return err
	}
	defer func() {
		// Best-effort close after extract write.
		_ = outputFile.Close()
	}()

	return budget.copy(outputFile, entryReader)
}

// checkDeclaredSize rejects a zip whose headers already exceed the limits. The sizes in the headers can be
// wrong, so the copy is bounded as well (see byteBudget).
func checkDeclaredSize(entries []*zip.File, limits ExtractLimits) error {
	if limits.MaxFiles > 0 && len(entries) > limits.MaxFiles {
		return fmt.Errorf("zip has %d entries; the limit is %d", len(entries), limits.MaxFiles)
	}
	if limits.MaxTotalBytes <= 0 {
		return nil
	}
	limit := uint64(limits.MaxTotalBytes)
	var total uint64
	for _, entry := range entries {
		// Compare before adding: a huge declared size must not wrap the sum.
		if entry.UncompressedSize64 > limit || total > limit-entry.UncompressedSize64 {
			return fmt.Errorf("zip is larger than %d bytes after extraction", limits.MaxTotalBytes)
		}
		total += entry.UncompressedSize64
	}
	return nil
}

// byteBudget limits the bytes that all entries of one zip may write. A nil budget means no limit.
type byteBudget struct {
	left  int64
	total int64
}

func newByteBudget(total int64) *byteBudget {
	if total <= 0 {
		return nil
	}
	return &byteBudget{left: total, total: total}
}

func (b *byteBudget) copy(dst io.Writer, src io.Reader) error {
	if b == nil {
		// #nosec G110 -- zips without limits come from Artifactory, which bounds them by upload limits
		_, err := io.Copy(dst, src)
		return err
	}
	written, err := io.Copy(dst, io.LimitReader(src, b.left+1))
	b.left -= written
	if err != nil {
		return err
	}
	if b.left < 0 {
		return fmt.Errorf("zip is larger than %d bytes after extraction", b.total)
	}
	return nil
}
