package service

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBookPageEditor_RemovePages(t *testing.T) {
	editor := NewBookPageEditor()
	bookPath := filepath.Join(t.TempDir(), "book.cbz")
	require.NoError(t, writeZip(bookPath, map[string]string{
		"001.jpg":  "page1",
		"002.jpg":  "page2",
		"meta.txt": "meta",
	}))

	result, err := editor.RemovePages(bookPath, []string{"002.jpg"})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Success)
	assert.Equal(t, 1, result.RemovedCount)
	assert.Equal(t, 2, result.RemainingCount)
	assert.Equal(t, []string{"002.jpg"}, result.RemovedPages)
	assert.Equal(t, bookPath, result.ModifiedPath)

	names, readErr := zipEntryNames(bookPath)
	require.NoError(t, readErr)
	assert.Equal(t, []string{"001.jpg", "meta.txt"}, names)
}

func TestBookPageEditor_RemovePages_ErrorOpenZip(t *testing.T) {
	editor := NewBookPageEditor()

	result, err := editor.RemovePages(filepath.Join(t.TempDir(), "missing.cbz"), []string{"001.jpg"})
	require.Error(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Success)
	assert.Contains(t, err.Error(), "failed to open ZIP")
}

func TestBookPageEditor_RemovePages_CopyEntryError(t *testing.T) {
	editor := NewBookPageEditor()
	bookPath := filepath.Join(t.TempDir(), "broken.cbz")
	require.NoError(t, writeZip(bookPath, map[string]string{"001.jpg": "page1"}))
	require.NoError(t, rewriteZipCompressionMethod(bookPath, 99))

	result, err := editor.RemovePages(bookPath, nil)
	require.Error(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Success)
	assert.Contains(t, err.Error(), "failed to copy file")
}

func TestBookPageEditor_RemovePages_RenameFallbackCopy(t *testing.T) {
	editor := NewBookPageEditor()
	if _, err := os.Stat("/dev/shm"); err != nil {
		t.Skip("/dev/shm unavailable for cross-device rename fallback test")
	}
	dir, err := os.MkdirTemp("/dev/shm", "book-page-editor-*")
	if err != nil {
		if os.IsPermission(err) {
			t.Skipf("/dev/shm unavailable for write in current environment: %v", err)
		}
		require.NoError(t, err)
	}
	defer os.RemoveAll(dir)

	bookPath := filepath.Join(dir, "book.cbz")
	require.NoError(t, writeZip(bookPath, map[string]string{
		"001.jpg": "page1",
		"002.jpg": "page2",
	}))

	// os.CreateTemp uses /tmp, so replacing /dev/shm file triggers cross-device rename fallback.
	result, err := editor.RemovePages(bookPath, []string{"001.jpg"})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Success)
	assert.Equal(t, []string{"001.jpg"}, result.RemovedPages)
}

func TestBookPageEditor_RemoveHashedPages(t *testing.T) {
	editor := NewBookPageEditor()

	t.Run("book without media", func(t *testing.T) {
		result, err := editor.RemoveHashedPages(model.Book{ID: "book-1"}, map[string]bool{"hash-a": true})
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.True(t, result.Success)
		assert.Equal(t, "book-1", result.BookID)
	})

	t.Run("no hash matched", func(t *testing.T) {
		bookPath := filepath.Join(t.TempDir(), "book.cbz")
		require.NoError(t, writeZip(bookPath, map[string]string{"001.jpg": "page1", "002.jpg": "page2"}))

		book := model.Book{
			ID:  "book-2",
			URL: bookPath,
			Media: &model.Media{
				Pages: []model.MediaPage{
					{FileName: "001.jpg", FileHash: "hash-1"},
					{FileName: "002.jpg", FileHash: "hash-2"},
				},
			},
		}

		result, err := editor.RemoveHashedPages(book, map[string]bool{"hash-x": true})
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.True(t, result.Success)
		assert.Equal(t, "book-2", result.BookID)
		assert.Equal(t, 2, result.RemainingCount)
		assert.Equal(t, bookPath, result.OriginalPath)
	})

	t.Run("remove matched pages", func(t *testing.T) {
		bookPath := filepath.Join(t.TempDir(), "book.cbz")
		require.NoError(t, writeZip(bookPath, map[string]string{
			"001.jpg": "page1",
			"002.jpg": "page2",
			"003.jpg": "page3",
		}))

		book := model.Book{
			ID:  "book-3",
			URL: bookPath,
			Media: &model.Media{
				Pages: []model.MediaPage{
					{FileName: "001.jpg", FileHash: "hash-1"},
					{FileName: "002.jpg", FileHash: "hash-2"},
					{FileName: "003.jpg", FileHash: ""},
				},
			},
		}

		result, err := editor.RemoveHashedPages(book, map[string]bool{"hash-2": true})
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.True(t, result.Success)
		assert.Equal(t, "book-3", result.BookID)
		assert.Equal(t, []string{"002.jpg"}, result.RemovedPages)

		names, readErr := zipEntryNames(bookPath)
		require.NoError(t, readErr)
		assert.Equal(t, []string{"001.jpg", "003.jpg"}, names)
	})
}

func TestBookPageEditor_copyFile(t *testing.T) {
	editor := NewBookPageEditor()

	t.Run("source open error", func(t *testing.T) {
		err := editor.copyFile(filepath.Join(t.TempDir(), "missing.cbz"), filepath.Join(t.TempDir(), "dst.cbz"))
		require.Error(t, err)
	})

	t.Run("destination create error", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "src.cbz")
		require.NoError(t, os.WriteFile(src, []byte("x"), 0o644))
		err := editor.copyFile(src, t.TempDir()) // os.Create on directory must fail
		require.Error(t, err)
	})

	t.Run("success", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "src.cbz")
		dst := filepath.Join(t.TempDir(), "dst.cbz")
		require.NoError(t, os.WriteFile(src, []byte("copy"), 0o644))
		require.NoError(t, editor.copyFile(src, dst))
		got, err := os.ReadFile(dst)
		require.NoError(t, err)
		assert.Equal(t, "copy", string(got))
	})
}

func TestBookPageEditor_GetRemovablePagesCount(t *testing.T) {
	editor := NewBookPageEditor()

	assert.Equal(t, 0, editor.GetRemovablePagesCount(model.Book{}, map[string]bool{"h1": true}))

	book := model.Book{
		Media: &model.Media{
			Pages: []model.MediaPage{
				{FileName: "001.jpg", FileHash: "h1"},
				{FileName: "002.jpg", FileHash: "h2"},
				{FileName: "003.jpg", FileHash: ""},
			},
		},
	}
	assert.Equal(t, 1, editor.GetRemovablePagesCount(book, map[string]bool{"h1": true}))
}

func TestBookPageEditor_ValidateZipIntegrity(t *testing.T) {
	editor := NewBookPageEditor()

	validPath := filepath.Join(t.TempDir(), "valid.cbz")
	require.NoError(t, writeZip(validPath, map[string]string{"001.jpg": "ok"}))
	require.NoError(t, editor.ValidateZipIntegrity(validPath))

	invalidPath := filepath.Join(t.TempDir(), "invalid.cbz")
	require.NoError(t, os.WriteFile(invalidPath, []byte("not-a-zip"), 0o644))
	err := editor.ValidateZipIntegrity(invalidPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to open ZIP")

	brokenEntryPath := filepath.Join(t.TempDir(), "broken-entry.cbz")
	require.NoError(t, writeZip(brokenEntryPath, map[string]string{"001.jpg": "ok"}))
	require.NoError(t, rewriteZipCompressionMethod(brokenEntryPath, 99))

	err = editor.ValidateZipIntegrity(brokenEntryPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to open file")
}

func TestBookPageEditor_CreateBackup(t *testing.T) {
	editor := NewBookPageEditor()

	t.Run("success", func(t *testing.T) {
		bookPath := filepath.Join(t.TempDir(), "book.cbz")
		require.NoError(t, os.WriteFile(bookPath, []byte("backup-me"), 0o644))

		backupPath, err := editor.CreateBackup(bookPath)
		require.NoError(t, err)
		assert.FileExists(t, backupPath)
		assert.Equal(t, filepath.Join(filepath.Dir(bookPath), "book.backup.cbz"), backupPath)

		got, readErr := os.ReadFile(backupPath)
		require.NoError(t, readErr)
		assert.Equal(t, "backup-me", string(got))
	})

	t.Run("source missing", func(t *testing.T) {
		_, err := editor.CreateBackup(filepath.Join(t.TempDir(), "missing.cbz"))
		require.Error(t, err)
	})
}

func TestBookPageEditor_copyZipFile(t *testing.T) {
	editor := NewBookPageEditor()
	srcPath := filepath.Join(t.TempDir(), "src.cbz")
	require.NoError(t, writeZip(srcPath, map[string]string{"a.txt": "A"}))

	reader, err := zip.OpenReader(srcPath)
	require.NoError(t, err)
	require.NotEmpty(t, reader.File)
	srcFile := reader.File[0]

	dstPath := filepath.Join(t.TempDir(), "dst.cbz")
	dstFile, err := os.Create(dstPath)
	require.NoError(t, err)
	writer := zip.NewWriter(dstFile)

	require.NoError(t, editor.copyZipFile(writer, srcFile))
	require.NoError(t, writer.Close())
	require.NoError(t, dstFile.Close())
	require.NoError(t, reader.Close())

	names, readErr := zipEntryNames(dstPath)
	require.NoError(t, readErr)
	assert.Equal(t, []string{"a.txt"}, names)

	t.Run("error when source file uses unsupported method", func(t *testing.T) {
		reader, err := zip.OpenReader(srcPath)
		require.NoError(t, err)
		require.NotEmpty(t, reader.File)
		srcFile := *reader.File[0]
		srcFile.Method = 99 // unsupported compression method to force file.Open error
		defer reader.Close()

		dst, createErr := os.Create(filepath.Join(t.TempDir(), "unsupported-method.cbz"))
		require.NoError(t, createErr)
		writer := zip.NewWriter(dst)
		defer func() {
			_ = writer.Close()
			_ = dst.Close()
		}()

		err = editor.copyZipFile(writer, &srcFile)
		require.Error(t, err)
	})
}

func writeZip(path string, files map[string]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := zip.NewWriter(f)
	for name, content := range files {
		entryWriter, createErr := w.Create(name)
		if createErr != nil {
			_ = w.Close()
			return createErr
		}
		if _, writeErr := entryWriter.Write([]byte(content)); writeErr != nil {
			_ = w.Close()
			return writeErr
		}
	}
	return w.Close()
}

func zipEntryNames(path string) ([]string, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	names := make([]string, 0, len(r.File))
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	return names, nil
}

func rewriteZipCompressionMethod(path string, method uint16) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	methodBytes := make([]byte, 2)
	binary.LittleEndian.PutUint16(methodBytes, method)

	localSig := []byte{0x50, 0x4b, 0x03, 0x04}
	localPos := bytes.Index(data, localSig)
	if localPos >= 0 && localPos+10 <= len(data) {
		copy(data[localPos+8:localPos+10], methodBytes)
	}

	centralSig := []byte{0x50, 0x4b, 0x01, 0x02}
	centralPos := bytes.Index(data, centralSig)
	if centralPos >= 0 && centralPos+12 <= len(data) {
		copy(data[centralPos+10:centralPos+12], methodBytes)
	}

	return os.WriteFile(path, data, 0o644)
}
