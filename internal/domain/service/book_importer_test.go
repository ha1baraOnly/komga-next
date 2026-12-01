package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBookImporter_ImportBook_CopySuccess(t *testing.T) {
	importer := NewBookImporter()
	srcDir := t.TempDir()
	destDir := t.TempDir()

	sourcePath := filepath.Join(srcDir, "a.cbz")
	require.NoError(t, os.WriteFile(sourcePath, []byte("content-copy"), 0o644))

	result, err := importer.ImportBook(sourcePath, destDir, CopyModeCopy)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Success)
	assert.Equal(t, sourcePath, result.SourcePath)
	assert.Equal(t, CopyModeCopy, result.CopyMode)
	assert.NotEmpty(t, result.BookID)
	assert.FileExists(t, result.DestPath)
	assert.FileExists(t, sourcePath)

	got, readErr := os.ReadFile(result.DestPath)
	require.NoError(t, readErr)
	assert.Equal(t, "content-copy", string(got))
}

func TestBookImporter_ImportBook_MoveSuccess(t *testing.T) {
	importer := NewBookImporter()
	srcDir := t.TempDir()
	destDir := t.TempDir()

	sourcePath := filepath.Join(srcDir, "move.cbz")
	require.NoError(t, os.WriteFile(sourcePath, []byte("content-move"), 0o644))

	result, err := importer.ImportBook(sourcePath, destDir, CopyModeMove)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Success)
	assert.FileExists(t, result.DestPath)
	assert.NoFileExists(t, sourcePath)
}

func TestBookImporter_ImportBook_MoveFallbackCopyError(t *testing.T) {
	importer := NewBookImporter()
	srcDir := t.TempDir()
	destDir := t.TempDir()

	sourcePath := filepath.Join(srcDir, "move-fallback.cbz")
	require.NoError(t, os.WriteFile(sourcePath, []byte("content"), 0o644))

	// Make destination path a directory to force rename fail, then os.Create(dst) fail in fallback copy.
	require.NoError(t, os.Mkdir(filepath.Join(destDir, filepath.Base(sourcePath)), 0o755))

	result, err := importer.ImportBook(sourcePath, destDir, CopyModeMove)
	require.Error(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Success)
	assert.ErrorIs(t, result.Error, err)
}

func TestBookImporter_ImportBook_HardlinkFallbackToCopy(t *testing.T) {
	importer := NewBookImporter()
	srcDir := t.TempDir()
	destDir := t.TempDir()

	sourcePath := filepath.Join(srcDir, "hardlink.cbz")
	require.NoError(t, os.WriteFile(sourcePath, []byte("new-content"), 0o644))

	// Pre-create destination so hardlink fails with EEXIST, then importer should fallback to copy.
	destPath := filepath.Join(destDir, filepath.Base(sourcePath))
	require.NoError(t, os.WriteFile(destPath, []byte("old-content"), 0o644))

	result, err := importer.ImportBook(sourcePath, destDir, CopyModeHardlink)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Success)
	assert.Equal(t, CopyModeHardlink, result.CopyMode)
	assert.FileExists(t, result.DestPath)
	assert.FileExists(t, sourcePath)

	got, readErr := os.ReadFile(destPath)
	require.NoError(t, readErr)
	assert.Equal(t, "new-content", string(got))
}

func TestBookImporter_ImportBook_ErrorCases(t *testing.T) {
	importer := NewBookImporter()

	t.Run("mkdir all failure", func(t *testing.T) {
		srcDir := t.TempDir()
		sourcePath := filepath.Join(srcDir, "book.cbz")
		require.NoError(t, os.WriteFile(sourcePath, []byte("x"), 0o644))

		invalidDestDir := filepath.Join(t.TempDir(), "dest-file")
		require.NoError(t, os.WriteFile(invalidDestDir, []byte("not-dir"), 0o644))

		result, err := importer.ImportBook(sourcePath, invalidDestDir, CopyModeCopy)
		require.Error(t, err)
		require.NotNil(t, result)
		assert.False(t, result.Success)
		assert.Contains(t, err.Error(), "failed to create dest dir")
	})

	t.Run("source not found", func(t *testing.T) {
		result, err := importer.ImportBook(filepath.Join(t.TempDir(), "missing.cbz"), t.TempDir(), CopyModeCopy)
		require.Error(t, err)
		require.NotNil(t, result)
		assert.False(t, result.Success)
		assert.Contains(t, err.Error(), "source file not found")
	})

	t.Run("unknown mode", func(t *testing.T) {
		srcDir := t.TempDir()
		sourcePath := filepath.Join(srcDir, "book.cbz")
		require.NoError(t, os.WriteFile(sourcePath, []byte("x"), 0o644))

		result, err := importer.ImportBook(sourcePath, t.TempDir(), CopyMode("UNKNOWN"))
		require.Error(t, err)
		require.NotNil(t, result)
		assert.False(t, result.Success)
		assert.Contains(t, err.Error(), "unknown copy mode")
	})
}

func TestBookImporter_copyFile(t *testing.T) {
	importer := NewBookImporter()

	t.Run("open source error", func(t *testing.T) {
		err := importer.copyFile(filepath.Join(t.TempDir(), "missing.cbz"), filepath.Join(t.TempDir(), "dst.cbz"))
		require.Error(t, err)
	})

	t.Run("create destination error", func(t *testing.T) {
		srcDir := t.TempDir()
		sourcePath := filepath.Join(srcDir, "source.cbz")
		require.NoError(t, os.WriteFile(sourcePath, []byte("x"), 0o644))

		destDir := t.TempDir()
		err := importer.copyFile(sourcePath, destDir) // destDir is a directory, os.Create must fail.
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		srcDir := t.TempDir()
		sourcePath := filepath.Join(srcDir, "source.cbz")
		require.NoError(t, os.WriteFile(sourcePath, []byte("copy-ok"), 0o640))

		destPath := filepath.Join(t.TempDir(), "dest.cbz")
		require.NoError(t, importer.copyFile(sourcePath, destPath))

		got, err := os.ReadFile(destPath)
		require.NoError(t, err)
		assert.Equal(t, "copy-ok", string(got))
	})
}

func TestBookImporter_BatchImport(t *testing.T) {
	importer := NewBookImporter()
	srcDir := t.TempDir()
	destDir := t.TempDir()

	okPath := filepath.Join(srcDir, "ok.cbz")
	require.NoError(t, os.WriteFile(okPath, []byte("ok"), 0o644))
	missingPath := filepath.Join(srcDir, "missing.cbz")

	results := importer.BatchImport([]string{okPath, missingPath}, destDir, CopyModeCopy)
	require.Len(t, results, 2)
	assert.True(t, results[0].Success)
	assert.False(t, results[1].Success)
}

func TestBookImporter_ImportToSeries_AndUpgradeBookID(t *testing.T) {
	importer := NewBookImporter()
	srcDir := t.TempDir()
	seriesDir := t.TempDir()

	sourcePath := filepath.Join(srcDir, "series.cbz")
	require.NoError(t, os.WriteFile(sourcePath, []byte("series"), 0o644))

	series := model.Series{URL: seriesDir}
	result, err := importer.ImportToSeries(sourcePath, series, CopyModeCopy)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Success)
	assert.Contains(t, result.DestPath, seriesDir)

	id1 := importer.UpgradeBookID(model.Book{ID: "old-1"})
	id2 := importer.UpgradeBookID(model.Book{ID: "old-2"})
	assert.NotEmpty(t, id1)
	assert.NotEmpty(t, id2)
	assert.NotEqual(t, id1, id2)
}

func TestBookImporter_ValidateImportPath(t *testing.T) {
	importer := NewBookImporter()

	t.Run("not found", func(t *testing.T) {
		err := importer.ValidateImportPath(filepath.Join(t.TempDir(), "missing.cbz"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "file not found")
	})

	t.Run("directory", func(t *testing.T) {
		dir := t.TempDir()
		err := importer.ValidateImportPath(dir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "path is a directory")
	})

	t.Run("unsupported extension", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "book.txt")
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
		err := importer.ValidateImportPath(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported file format")
	})

	t.Run("supported extension", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "book.cbz")
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
		require.NoError(t, importer.ValidateImportPath(path))
	})
}

func TestBookImporter_GetImportStats_AndCleanupFailedImport(t *testing.T) {
	importer := NewBookImporter()

	results := []ImportResult{
		{Success: true, CopyMode: CopyModeCopy},
		{Success: true, CopyMode: CopyModeMove},
		{Success: true, CopyMode: CopyModeHardlink},
		{Success: false, CopyMode: CopyModeCopy},
	}
	stats := importer.GetImportStats(results)
	assert.Equal(t, 4, stats["total"])
	assert.Equal(t, 3, stats["success"])
	assert.Equal(t, 1, stats["failed"])
	assert.Equal(t, 1, stats["copied"])
	assert.Equal(t, 1, stats["moved"])
	assert.Equal(t, 1, stats["hardlink"])

	t.Run("skip cleanup for success", func(t *testing.T) {
		require.NoError(t, importer.CleanupFailedImport(ImportResult{Success: true, DestPath: filepath.Join(t.TempDir(), "x.cbz")}))
	})

	t.Run("skip cleanup for empty dest path", func(t *testing.T) {
		require.NoError(t, importer.CleanupFailedImport(ImportResult{Success: false, DestPath: ""}))
	})

	t.Run("remove incomplete destination file", func(t *testing.T) {
		destPath := filepath.Join(t.TempDir(), "incomplete.cbz")
		require.NoError(t, os.WriteFile(destPath, []byte("partial"), 0o644))

		require.NoError(t, importer.CleanupFailedImport(ImportResult{
			Success:  false,
			DestPath: destPath,
		}))
		assert.NoFileExists(t, destPath)
	})

	t.Run("missing destination file is ignored", func(t *testing.T) {
		destPath := filepath.Join(t.TempDir(), "missing.cbz")
		require.NoError(t, importer.CleanupFailedImport(ImportResult{
			Success:  false,
			DestPath: destPath,
		}))
	})
}
