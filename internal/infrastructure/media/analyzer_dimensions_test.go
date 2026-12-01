package media

import (
	"archive/zip"
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func writeDimensionedCBZ(t *testing.T, path string, images map[string][2]int) {
	t.Helper()
	file, err := os.Create(path)
	require.NoError(t, err)
	defer file.Close()

	writer := zip.NewWriter(file)
	for name, dims := range images {
		img := image.NewRGBA(image.Rect(0, 0, dims[0], dims[1]))
		entry, err := writer.Create(name)
		require.NoError(t, err)
		require.NoError(t, jpeg.Encode(entry, img, nil))
	}
	require.NoError(t, writer.Close())
}

func TestBookAnalyzer_ExtractsImageDimensionsForArchives(t *testing.T) {
	analyzer := NewBookAnalyzer()

	t.Run("cbz pages carry decoded dimensions", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "book.cbz")
		writeDimensionedCBZ(t, path, map[string][2]int{
			"page01.jpg": {800, 1200},
			"page02.jpg": {1920, 800}, // 横版跨页:宽大于高
			"page03.jpg": {700, 1050},
		})

		result, err := analyzer.Analyze(context.Background(), path)
		require.NoError(t, err)
		require.Equal(t, model.MediaStatusReady, result.Status)
		require.Len(t, result.Pages, 3)

		dims := make(map[string][2]int)
		for _, page := range result.Pages {
			dims[page.FileName] = [2]int{page.Width, page.Height}
		}
		assert.Equal(t, [2]int{800, 1200}, dims["page01.jpg"])
		assert.Equal(t, [2]int{1920, 800}, dims["page02.jpg"], "landscape spread pages must be detectable")
		assert.Equal(t, [2]int{700, 1050}, dims["page03.jpg"])
	})

	t.Run("zip fixture", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "book.zip")
		writeDimensionedCBZ(t, path, map[string][2]int{"page01.jpg": {48, 48}})
		result, err := analyzer.Analyze(context.Background(), path)
		require.NoError(t, err)
		require.Equal(t, model.MediaStatusReady, result.Status)
		require.NotEmpty(t, result.Pages)
		for _, page := range result.Pages {
			assert.Equal(t, 48, page.Width)
			assert.Equal(t, 48, page.Height)
		}
	})

	t.Run("rar fixture", func(t *testing.T) {
		result, err := analyzer.Analyze(context.Background(), resolveArchiveFixturePath(t, "rar4.rar"))
		require.NoError(t, err)
		require.Equal(t, model.MediaStatusReady, result.Status)
		require.NotEmpty(t, result.Pages)
		for _, page := range result.Pages {
			assert.Equal(t, 48, page.Width)
			assert.Equal(t, 48, page.Height)
		}
	})

	t.Run("7z fixture", func(t *testing.T) {
		result, err := analyzer.Analyze(context.Background(), resolveArchiveFixturePath(t, "7zip.7z"))
		require.NoError(t, err)
		require.Equal(t, model.MediaStatusReady, result.Status)
		require.NotEmpty(t, result.Pages)
		for _, page := range result.Pages {
			assert.Equal(t, 48, page.Width)
			assert.Equal(t, 48, page.Height)
		}
	})

	t.Run("undecodable images keep zero dimensions", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "garbage.cbz")
		file, err := os.Create(path)
		require.NoError(t, err)
		writer := zip.NewWriter(file)
		entry, err := writer.Create("page01.jpg")
		require.NoError(t, err)
		_, err = entry.Write(make([]byte, 4096))
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		require.NoError(t, file.Close())

		result, err := analyzer.Analyze(context.Background(), path)
		require.NoError(t, err)
		require.Equal(t, model.MediaStatusReady, result.Status, "undecodable images must not fail analysis")
		require.Len(t, result.Pages, 1)
		assert.Equal(t, 0, result.Pages[0].Width)
		assert.Equal(t, 0, result.Pages[0].Height)
	})
}
