package archive

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/nwaples/rardecode/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRarExtractor_WithFixtureArchives(t *testing.T) {
	extractor := NewRarExtractor()

	for _, fixture := range []string{"rar4.rar", "rar5.rar"} {
		t.Run(fixture, func(t *testing.T) {
			rawPath := resolveArchiveFixturePath(t, fixture)

			files, err := extractor.ListFiles(rawPath)
			require.NoError(t, err)
			require.NotEmpty(t, files)

			pages, err := extractor.GetSortedPages(rawPath)
			require.NoError(t, err)
			require.NotEmpty(t, pages)

			content, err := extractor.GetFileContent(rawPath, pages[0].FileName)
			require.NoError(t, err)
			assert.NotEmpty(t, content)

			tmpDir := t.TempDir()
			require.NoError(t, extractor.Extract(rawPath, tmpDir))

			extracted := filepath.Join(tmpDir, pages[0].FileName)
			_, statErr := os.Stat(extracted)
			assert.NoError(t, statErr)
		})
	}
}

func TestRarArchiver_WithFixtureArchives(t *testing.T) {
	for _, fixture := range []string{"rar4.rar", "rar5.rar"} {
		t.Run(fixture, func(t *testing.T) {
			rawPath := resolveArchiveFixturePath(t, fixture)
			archiver, err := NewRarArchiver(rawPath)
			require.NoError(t, err)
			defer archiver.Close()

			pages, err := archiver.ListImages(context.Background())
			require.NoError(t, err)
			require.NotEmpty(t, pages)

			// cached branch
			cached, err := archiver.ListImages(context.Background())
			require.NoError(t, err)
			assert.Equal(t, pages, cached)

			content, err := archiver.GetEntryContent(context.Background(), pages[0].FileName)
			require.NoError(t, err)
			assert.NotEmpty(t, content)

			stream, err := archiver.GetEntryStream(context.Background(), pages[0].FileName)
			require.NoError(t, err)
			streamData, err := io.ReadAll(stream)
			require.NoError(t, err)
			assert.NotEmpty(t, streamData)
			require.NoError(t, stream.Close())

			_, err = archiver.GetEntryContent(context.Background(), "missing.file")
			require.Error(t, err)
			assert.True(t, errors.Is(err, os.ErrNotExist))

			_, err = archiver.GetEntryStream(context.Background(), "missing.file")
			require.Error(t, err)
			assert.True(t, errors.Is(err, os.ErrNotExist))
		})
	}
}

func TestRarArchiver_IndexIgnoresDirectoryEntries(t *testing.T) {
	path := resolveArchiveFixturePath(t, "rar5-directories.rar")
	reader, err := rardecode.OpenReader(path)
	require.NoError(t, err)
	defer reader.Close()
	hasDirectory := false
	for {
		header, nextErr := reader.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		require.NoError(t, nextErr)
		hasDirectory = hasDirectory || header.IsDir
	}
	require.True(t, hasDirectory, "fixture must contain an explicit directory entry")

	archiver, err := NewRarArchiver(path)
	require.NoError(t, err)
	defer archiver.Close()

	pages, err := archiver.ListImages(context.Background())
	require.NoError(t, err)
	require.Len(t, pages, 2)

	imageData, err := archiver.GetEntryContent(context.Background(), "root.png")
	require.NoError(t, err)
	require.NotEmpty(t, imageData)
	content, err := archiver.GetEntryContent(context.Background(), "folder/nested.png")
	require.NoError(t, err)
	assert.Equal(t, imageData, content)

	stream, err := archiver.GetEntryStream(context.Background(), "folder/nested.png")
	require.NoError(t, err)
	streamData, err := io.ReadAll(stream)
	require.NoError(t, err)
	require.NoError(t, stream.Close())
	assert.Equal(t, imageData, streamData)
}

func TestSevenZipExtractor_WithFixtureArchive(t *testing.T) {
	extractor := NewSevenZipExtractor()
	sevenZipPath := resolveArchiveFixturePath(t, "7zip.7z")

	files, err := extractor.ListFiles(sevenZipPath)
	require.NoError(t, err)
	require.NotEmpty(t, files)

	pages, err := extractor.GetSortedPages(sevenZipPath)
	require.NoError(t, err)
	require.NotEmpty(t, pages)

	content, err := extractor.GetFileContent(sevenZipPath, pages[0].FileName)
	require.NoError(t, err)
	assert.NotEmpty(t, content)

	tmpDir := t.TempDir()
	require.NoError(t, extractor.Extract(sevenZipPath, tmpDir))
	_, statErr := os.Stat(filepath.Join(tmpDir, pages[0].FileName))
	assert.NoError(t, statErr)
}

func TestSevenZipArchiver_WithFixtureArchive(t *testing.T) {
	sevenZipPath := resolveArchiveFixturePath(t, "7zip.7z")
	archiver, err := NewSevenZipArchiver(sevenZipPath)
	require.NoError(t, err)
	defer archiver.Close()

	pages, err := archiver.ListImages(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, pages)

	content, err := archiver.GetEntryContent(context.Background(), pages[0].FileName)
	require.NoError(t, err)
	assert.NotEmpty(t, content)

	stream, err := archiver.GetEntryStream(context.Background(), pages[0].FileName)
	require.NoError(t, err)
	streamData, err := io.ReadAll(stream)
	require.NoError(t, err)
	assert.NotEmpty(t, streamData)
	require.NoError(t, stream.Close())
}

func resolveArchiveFixturePath(t *testing.T, name string) string {
	t.Helper()

	fixturePath := filepath.Join("testdata", name)
	if _, err := os.Stat(fixturePath); err != nil {
		t.Fatalf("fixture not found: %s (%v)", fixturePath, err)
	}
	return fixturePath
}
