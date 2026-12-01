package archive

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestZipExtractor(t *testing.T) {
	extractor := NewZipExtractor()
	tmpDir := t.TempDir()
	zipFile := filepath.Join(tmpDir, "test.zip")

	// Create a test zip file
	files := map[string][]byte{
		"test.txt":        []byte("hello world"),
		"image.jpg":       []byte("fake image content"),
		"folder/file.txt": []byte("nested"),
	}
	err := CreateZip(zipFile, files)
	require.NoError(t, err)

	t.Run("ListFiles", func(t *testing.T) {
		list, err := extractor.ListFiles(zipFile)
		require.NoError(t, err)
		assert.Contains(t, list, "test.txt")
		assert.Contains(t, list, "image.jpg")
		assert.Contains(t, list, "folder/file.txt")
	})

	t.Run("GetFileContent", func(t *testing.T) {
		content, err := extractor.GetFileContent(zipFile, "test.txt")
		require.NoError(t, err)
		assert.Equal(t, []byte("hello world"), content)
	})

	t.Run("GetSortedPages", func(t *testing.T) {
		pages, err := extractor.GetSortedPages(zipFile)
		require.NoError(t, err)
		// Only image.jpg should be returned as page because GetSortedPages filters by image extension
		require.Len(t, pages, 1)
		assert.Equal(t, "image.jpg", pages[0].FileName)
		assert.Equal(t, "image/jpeg", pages[0].MediaType)
	})

	t.Run("Extract", func(t *testing.T) {
		extractDir := filepath.Join(tmpDir, "extracted")
		err := extractor.Extract(zipFile, extractDir)
		require.NoError(t, err)

		content, err := os.ReadFile(filepath.Join(extractDir, "test.txt"))
		require.NoError(t, err)
		assert.Equal(t, []byte("hello world"), content)

		content, err = os.ReadFile(filepath.Join(extractDir, "folder/file.txt"))
		require.NoError(t, err)
		assert.Equal(t, []byte("nested"), content)
	})

	t.Run("AddToZip", func(t *testing.T) {
		err := AddToZip(zipFile, "new.txt", []byte("new content"))
		require.NoError(t, err)

		content, err := extractor.GetFileContent(zipFile, "new.txt")
		require.NoError(t, err)
		assert.Equal(t, []byte("new content"), content)

		// Verify old content still exists
		content, err = extractor.GetFileContent(zipFile, "test.txt")
		require.NoError(t, err)
		assert.Equal(t, []byte("hello world"), content)
	})
}
