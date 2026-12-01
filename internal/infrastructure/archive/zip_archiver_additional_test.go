package archive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestZipArchiver_ListImagesAndEntryContent(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "book.zip")
	require.NoError(t, CreateZip(zipPath, map[string][]byte{
		"page10.jpg": []byte("p10"),
		"page2.jpg":  []byte("p2"),
		"notes.txt":  []byte("notes"),
		"测试.jpg":     []byte("cn"),
	}))

	a, err := NewZipArchiver(zipPath)
	require.NoError(t, err)
	defer a.Close()

	pages, err := a.ListImages(context.Background())
	require.NoError(t, err)
	require.Len(t, pages, 3)
	assert.Equal(t, "page2.jpg", pages[0].FileName)
	assert.Equal(t, "page10.jpg", pages[1].FileName)
	assert.Equal(t, "测试.jpg", pages[2].FileName)

	// second call should hit cached pages branch
	pagesCached, err := a.ListImages(context.Background())
	require.NoError(t, err)
	assert.Equal(t, pages, pagesCached)

	content, err := a.GetEntryContent(context.Background(), "测试.jpg")
	require.NoError(t, err)
	assert.Equal(t, []byte("cn"), content)

	_, err = a.GetEntryContent(context.Background(), "missing.jpg")
	require.Error(t, err)
	assert.True(t, errors.Is(err, os.ErrNotExist))
}

func TestZipArchiver_ContextCancellationAndClose(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "book.zip")
	require.NoError(t, CreateZip(zipPath, map[string][]byte{
		"page.jpg": []byte("p"),
	}))

	a, err := NewZipArchiver(zipPath)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = a.GetEntryContent(ctx, "page.jpg")
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled))

	_, err = a.GetEntryStream(ctx, "page.jpg")
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled))

	require.NoError(t, a.Close())
}
