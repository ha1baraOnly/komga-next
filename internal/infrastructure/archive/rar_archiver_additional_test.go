package archive

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRarArchiver_ErrorPathsAndClose(t *testing.T) {
	archiver, err := NewRarArchiver("/non-existent/book.rar")
	require.NoError(t, err)

	_, err = archiver.ListImages(context.Background())
	require.Error(t, err)

	_, err = archiver.GetEntryContent(context.Background(), "page.jpg")
	require.Error(t, err)

	_, err = archiver.GetEntryStream(context.Background(), "page.jpg")
	require.Error(t, err)

	require.NoError(t, archiver.Close())
}
