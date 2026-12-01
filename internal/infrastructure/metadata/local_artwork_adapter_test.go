package metadata

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalArtworkProviderAdapter_FindSeriesArtwork(t *testing.T) {
	adapter := NewLocalArtworkProviderAdapter()
	seriesDir := t.TempDir()

	artwork, err := adapter.FindSeriesArtwork(seriesDir)
	require.NoError(t, err)
	assert.Nil(t, artwork)

	expectedPath := filepath.Join(seriesDir, "poster.JPG")
	require.NoError(t, os.WriteFile(expectedPath, []byte("fake image"), 0o644))

	artwork, err = adapter.FindSeriesArtwork(seriesDir)
	require.NoError(t, err)
	require.NotNil(t, artwork)
	assert.Equal(t, expectedPath, artwork.Path)
	assert.Equal(t, "image/jpeg", artwork.MediaType)
}

func TestLocalArtworkProviderAdapter_FindBookArtwork(t *testing.T) {
	adapter := NewLocalArtworkProviderAdapter()
	bookDir := t.TempDir()
	bookPath := filepath.Join(bookDir, "MyBook.cbz")

	artwork, err := adapter.FindBookArtwork(bookPath)
	require.NoError(t, err)
	assert.Nil(t, artwork)

	expectedPath := filepath.Join(bookDir, "MyBook.PNG")
	require.NoError(t, os.WriteFile(expectedPath, []byte("fake image"), 0o644))

	artwork, err = adapter.FindBookArtwork(bookPath)
	require.NoError(t, err)
	require.NotNil(t, artwork)
	assert.Equal(t, expectedPath, artwork.Path)
	assert.Equal(t, "image/png", artwork.MediaType)
}
