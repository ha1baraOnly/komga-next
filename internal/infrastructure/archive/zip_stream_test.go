package archive

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestZipArchiver_GetEntryStream(t *testing.T) {
	tmpDir := t.TempDir()
	zipFile := filepath.Join(tmpDir, "test_stream.zip")

	// Create a test zip file
	files := map[string][]byte{
		"page1.jpg": []byte("image content 1"),
		"page2.jpg": []byte("image content 2"),
		"测试.jpg":    []byte("chinese content"),
	}
	err := CreateZip(zipFile, files)
	require.NoError(t, err)

	archiver, err := NewZipArchiver(zipFile)
	require.NoError(t, err)
	defer archiver.Close()

	ctx := context.Background()

	t.Run("ASCII", func(t *testing.T) {
		stream, err := archiver.GetEntryStream(ctx, "page1.jpg")
		require.NoError(t, err)
		defer stream.Close()

		content, err := io.ReadAll(stream)
		require.NoError(t, err)
		assert.Equal(t, []byte("image content 1"), content)
	})

	t.Run("UTF-8", func(t *testing.T) {
		stream, err := archiver.GetEntryStream(ctx, "测试.jpg")
		require.NoError(t, err)
		defer stream.Close()

		content, err := io.ReadAll(stream)
		require.NoError(t, err)
		assert.Equal(t, []byte("chinese content"), content)
	})

	t.Run("NotFound", func(t *testing.T) {
		_, err := archiver.GetEntryStream(ctx, "not_exist.jpg")
		assert.Error(t, err)
	})
}
