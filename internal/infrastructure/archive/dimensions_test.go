package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func encodePNG(t testing.TB, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func encodeJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, nil))
	return buf.Bytes()
}

func TestDecodeImageDimensions(t *testing.T) {
	t.Run("png", func(t *testing.T) {
		w, h, ok := DecodeImageDimensions(bytes.NewReader(encodePNG(t, 800, 1200)))
		assert.True(t, ok)
		assert.Equal(t, 800, w)
		assert.Equal(t, 1200, h)
	})

	t.Run("jpeg", func(t *testing.T) {
		w, h, ok := DecodeImageDimensions(bytes.NewReader(encodeJPEG(t, 1600, 900)))
		assert.True(t, ok)
		assert.Equal(t, 1600, w)
		assert.Equal(t, 900, h)
	})

	t.Run("garbage bytes degrade gracefully", func(t *testing.T) {
		_, _, ok := DecodeImageDimensions(bytes.NewReader(make([]byte, 4096)))
		assert.False(t, ok)
	})

	t.Run("empty input", func(t *testing.T) {
		_, _, ok := DecodeImageDimensions(bytes.NewReader(nil))
		assert.False(t, ok)
	})
}

func writeZipArchive(t testing.TB, path string, entries map[string][]byte) {
	t.Helper()
	file, err := os.Create(path)
	require.NoError(t, err)
	defer file.Close()

	writer := zip.NewWriter(file)
	for name, data := range entries {
		entry, err := writer.Create(name)
		require.NoError(t, err)
		_, err = entry.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
}

func TestZipArchiverFillImageDimensions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cbz")
	writeZipArchive(t, path, map[string][]byte{
		"page01.jpg": encodeJPEG(t, 1280, 720),
		"page02.png": encodePNG(t, 700, 1000),
		"page03.jpg": bytes.Repeat([]byte{0xAB}, 2048), // 损坏内容保持零值
	})

	archiver, err := NewZipArchiver(path)
	require.NoError(t, err)
	defer archiver.Close()

	pages, err := archiver.ListImages(context.Background())
	require.NoError(t, err)
	require.Len(t, pages, 3)

	archiver.FillImageDimensions(context.Background(), pages)

	dims := make(map[string][2]int)
	for _, page := range pages {
		dims[page.FileName] = [2]int{page.Width, page.Height}
	}
	assert.Equal(t, [2]int{1280, 720}, dims["page01.jpg"])
	assert.Equal(t, [2]int{700, 1000}, dims["page02.png"])
	assert.Equal(t, [2]int{0, 0}, dims["page03.jpg"], "undecodable entries keep zero dimensions")
}

func TestZipArchiverFillImageDimensionsSkipsKnown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cbz")
	writeZipArchive(t, path, map[string][]byte{
		"page01.jpg": encodeJPEG(t, 500, 500),
	})

	archiver, err := NewZipArchiver(path)
	require.NoError(t, err)
	defer archiver.Close()

	pages, err := archiver.ListImages(context.Background())
	require.NoError(t, err)
	pages[0].Width = 111
	pages[0].Height = 222

	archiver.FillImageDimensions(context.Background(), pages)
	assert.Equal(t, 111, pages[0].Width, "already-known dimensions are not overwritten")
	assert.Equal(t, 222, pages[0].Height)
}

func TestRarArchiverFillImageDimensionsWithFixtures(t *testing.T) {
	for _, fixture := range []string{"rar4.rar", "rar5.rar", "rar4-solid.rar", "rar5-solid.rar"} {
		t.Run(fixture, func(t *testing.T) {
			archiver, err := NewRarArchiver(resolveArchiveFixturePath(t, fixture))
			require.NoError(t, err)
			defer archiver.Close()

			pages, err := archiver.ListImages(context.Background())
			require.NoError(t, err)
			require.Len(t, pages, 3)

			archiver.FillImageDimensions(context.Background(), pages)

			for _, page := range pages {
				assert.Equal(t, 48, page.Width, "%s should decode width", page.FileName)
				assert.Equal(t, 48, page.Height, "%s should decode height", page.FileName)
			}
		})
	}
}

func TestSevenZipArchiverFillImageDimensionsWithFixture(t *testing.T) {
	archiver, err := NewSevenZipArchiver(resolveArchiveFixturePath(t, "7zip.7z"))
	require.NoError(t, err)
	defer archiver.Close()

	pages, err := archiver.ListImages(context.Background())
	require.NoError(t, err)
	require.Len(t, pages, 3)

	archiver.FillImageDimensions(context.Background(), pages)

	for _, page := range pages {
		assert.Equal(t, 48, page.Width)
		assert.Equal(t, 48, page.Height)
	}
}

func TestFillImageDimensionsRespectsContextCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cbz")
	writeZipArchive(t, path, map[string][]byte{
		"page01.jpg": encodeJPEG(t, 100, 100),
	})

	archiver, err := NewZipArchiver(path)
	require.NoError(t, err)
	defer archiver.Close()

	pages := []model.MediaPage{{FileName: "page01.jpg", MediaType: "image/jpeg"}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	archiver.FillImageDimensions(ctx, pages)
	assert.Equal(t, 0, pages[0].Width, "cancelled context must not fill dimensions")
}
