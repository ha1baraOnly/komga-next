package archive

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSevenZipArchiver_ListImagesAndEntryAccess(t *testing.T) {
	archivePath := createTest7z(t)

	archiver, err := NewSevenZipArchiver(archivePath)
	require.NoError(t, err)
	defer archiver.Close()

	pages, err := archiver.ListImages(context.Background())
	require.NoError(t, err)
	assert.Empty(t, pages)

	content, err := archiver.GetEntryContent(context.Background(), "hello.txt")
	require.NoError(t, err)
	assert.Equal(t, []byte("world\n"), content)

	_, err = archiver.GetEntryContent(context.Background(), "missing.txt")
	require.Error(t, err)
	assert.True(t, errors.Is(err, os.ErrNotExist))
}

func TestSevenZipArchiver_GetEntryStream(t *testing.T) {
	archivePath := createTest7z(t)

	archiver, err := NewSevenZipArchiver(archivePath)
	require.NoError(t, err)
	defer archiver.Close()

	rc, err := archiver.GetEntryStream(context.Background(), "hello.txt")
	require.NoError(t, err)

	b, err := io.ReadAll(rc)
	require.NoError(t, err)
	assert.Equal(t, "world\n", string(b))
	require.NoError(t, rc.Close())

	_, err = archiver.GetEntryStream(context.Background(), "missing.txt")
	require.Error(t, err)
	assert.True(t, errors.Is(err, os.ErrNotExist))
}
