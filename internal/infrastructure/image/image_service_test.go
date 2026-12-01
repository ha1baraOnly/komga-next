package image

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/bmp"
)

func createSamplePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 200, A: 255})
		}
	}

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func decodeImageBounds(t *testing.T, data []byte) image.Rectangle {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	return img.Bounds()
}

func TestImageService_FluentOptions(t *testing.T) {
	svc := NewImageService()
	assert.Equal(t, 300, svc.thumbnailWidth)
	assert.Equal(t, 0, svc.thumbnailHeight)
	assert.Equal(t, 85, svc.quality)

	ret := svc.WithSize(120, 80).WithQuality(75)
	assert.Same(t, svc, ret)
	assert.Equal(t, 120, svc.thumbnailWidth)
	assert.Equal(t, 80, svc.thumbnailHeight)
	assert.Equal(t, 75, svc.quality)
}

func TestImageService_GenerateThumbnail(t *testing.T) {
	source := createSamplePNG(t, 100, 50)

	t.Run("auto height keeps ratio", func(t *testing.T) {
		svc := NewImageService().WithSize(20, 0)
		thumbnail, err := svc.GenerateThumbnail(source)
		require.NoError(t, err)
		require.NotEmpty(t, thumbnail)

		bounds := decodeImageBounds(t, thumbnail)
		assert.Equal(t, 20, bounds.Dx())
		assert.Equal(t, 10, bounds.Dy())
	})

	t.Run("fixed width and height", func(t *testing.T) {
		svc := NewImageService().WithSize(32, 16).WithQuality(90)
		thumbnail, err := svc.GenerateThumbnail(source)
		require.NoError(t, err)
		require.NotEmpty(t, thumbnail)

		bounds := decodeImageBounds(t, thumbnail)
		assert.Equal(t, 32, bounds.Dx())
		assert.Equal(t, 16, bounds.Dy())
	})

	t.Run("invalid image bytes", func(t *testing.T) {
		svc := NewImageService()
		_, err := svc.GenerateThumbnail([]byte("not-an-image"))
		require.Error(t, err)
	})
}

func TestImageService_FileAndSaveHelpers(t *testing.T) {
	svc := NewImageService()
	source := createSamplePNG(t, 64, 64)

	tmpDir := t.TempDir()
	input := filepath.Join(tmpDir, "input.png")
	require.NoError(t, os.WriteFile(input, source, 0o644))

	thumb, err := svc.GenerateThumbnailFromFile(input)
	require.NoError(t, err)
	assert.NotEmpty(t, thumb)

	_, err = svc.GenerateThumbnailFromFile(filepath.Join(tmpDir, "missing.png"))
	require.Error(t, err)

	outPath := filepath.Join(tmpDir, "nested", "thumb.jpg")
	require.NoError(t, svc.SaveThumbnail(thumb, outPath))
	assert.FileExists(t, outPath)

	blockingPath := filepath.Join(tmpDir, "blocking-file")
	require.NoError(t, os.WriteFile(blockingPath, []byte("x"), 0o644))
	err = svc.SaveThumbnail(thumb, filepath.Join(blockingPath, "thumb.jpg"))
	require.Error(t, err)
}

func TestImageService_Dimensions(t *testing.T) {
	svc := NewImageService()
	source := createSamplePNG(t, 77, 33)

	w, h, err := svc.GetImageDimensions(source)
	require.NoError(t, err)
	assert.Equal(t, 77, w)
	assert.Equal(t, 33, h)

	_, _, err = svc.GetImageDimensions([]byte("bad-image"))
	require.Error(t, err)

	w, h, err = svc.GetImageDimensionsFromReader(bytes.NewReader(source))
	require.NoError(t, err)
	assert.Equal(t, 77, w)
	assert.Equal(t, 33, h)

	_, _, err = svc.GetImageDimensionsFromReader(bytes.NewReader([]byte("bad-reader-image")))
	require.Error(t, err)
}

func TestImageService_ConvertFormats(t *testing.T) {
	svc := NewImageService().WithQuality(82)
	source := createSamplePNG(t, 40, 20)

	jpegBytes, err := svc.ConvertToJPEG(source)
	require.NoError(t, err)
	assert.NotEmpty(t, jpegBytes)
	assert.Equal(t, []byte{0xFF, 0xD8}, jpegBytes[:2])

	pngBytes, err := svc.ConvertToPNG(source)
	require.NoError(t, err)
	assert.NotEmpty(t, pngBytes)
	assert.Equal(t, []byte{0x89, 'P', 'N', 'G'}, pngBytes[:4])

	_, err = svc.ConvertToJPEG([]byte("invalid"))
	require.Error(t, err)
	_, err = svc.ConvertToPNG([]byte("invalid"))
	require.Error(t, err)
}

func TestImageService_DetectMediaType(t *testing.T) {
	svc := NewImageService()

	pngBytes := createSamplePNG(t, 8, 8)

	jpegImg := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var jpegBuf bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpegBuf, jpegImg, nil))

	gifImg := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Black, color.White})
	var gifBuf bytes.Buffer
	require.NoError(t, gif.Encode(&gifBuf, gifImg, nil))

	webpHeader := []byte("RIFFxxxxWEBP")

	assert.Equal(t, "", svc.DetectMediaType([]byte{0xFF}))
	assert.Equal(t, "image/jpeg", svc.DetectMediaType(jpegBuf.Bytes()))
	assert.Equal(t, "image/png", svc.DetectMediaType(pngBytes))
	assert.Equal(t, "image/gif", svc.DetectMediaType(gifBuf.Bytes()))
	assert.Equal(t, "image/webp", svc.DetectMediaType(webpHeader))
	assert.Equal(t, "", svc.DetectMediaType([]byte("unknown-format-data")))
}

func TestImageService_IsSupportedImage(t *testing.T) {
	svc := NewImageService()

	assert.True(t, svc.IsSupportedImage("a.jpg"))
	assert.True(t, svc.IsSupportedImage("a.JPEG"))
	assert.True(t, svc.IsSupportedImage("a.png"))
	assert.True(t, svc.IsSupportedImage("a.gif"))
	assert.True(t, svc.IsSupportedImage("a.webp"))
	assert.False(t, svc.IsSupportedImage("a.bmp"))
	assert.False(t, svc.IsSupportedImage("noext"))
}

func TestResize(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 16, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			src.Set(x, y, color.RGBA{R: 255, G: uint8(x), B: uint8(y), A: 255})
		}
	}

	dst := resize(src, 4, 2)
	assert.Equal(t, 4, dst.Bounds().Dx())
	assert.Equal(t, 2, dst.Bounds().Dy())
}

func TestImageService_MaxEdge(t *testing.T) {
	svc := NewImageService().WithSize(17, 19).WithQuality(10)
	for _, tc := range []struct {
		name                                       string
		width, height, edge, wantWidth, wantHeight int
	}{
		{"portrait", 400, 800, 300, 150, 300},
		{"landscape", 900, 300, 300, 300, 100},
		{"small", 20, 40, 300, 20, 40},
		{"thin", 1, 900, 300, 1, 300},
		{"custom size", 400, 800, 120, 60, 120},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, mediaType, err := svc.GenerateThumbnailMaxEdge(context.Background(), createSamplePNG(t, tc.width, tc.height), "image/png", tc.edge)
			require.NoError(t, err)
			require.Equal(t, "image/jpeg", mediaType)
			bounds := decodeImageBounds(t, data)
			require.Equal(t, tc.wantWidth, bounds.Dx())
			require.Equal(t, tc.wantHeight, bounds.Dy())
		})
	}
	require.Equal(t, 17, svc.thumbnailWidth)
	require.Equal(t, 19, svc.thumbnailHeight)
	require.Equal(t, 10, svc.quality)
}

func TestImageService_MaxEdgeFormatAndErrors(t *testing.T) {
	svc := NewImageService()
	img := image.NewRGBA(image.Rect(0, 0, 20, 40))
	var jpg, gifImage, bmpImage bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpg, img, nil))
	require.NoError(t, gif.Encode(&gifImage, img, nil))
	require.NoError(t, bmp.Encode(&bmpImage, img))
	// A 20x40 red raster encoded once with ImageMagick; no external codec is needed by the test.
	webpImage, err := base64.StdEncoding.DecodeString("UklGRk4AAABXRUJQVlA4IEIAAABQAwCdASoUACgAPpFGnkslo6KhpWgAsBIJZwDQRoAAK/fDcAD+7qY//3HYG68W//7nA/7nA/7nA/jbD6LouVoAAAA=")
	require.NoError(t, err)
	for mediaType, data := range map[string][]byte{"image/jpeg": jpg.Bytes(), "image/gif": gifImage.Bytes(), "image/bmp": bmpImage.Bytes(), "image/webp": webpImage} {
		out, actualType, err := svc.GenerateThumbnailMaxEdge(context.Background(), data, mediaType, 10)
		require.NoError(t, err)
		require.Equal(t, "image/jpeg", actualType)
		require.Equal(t, image.Rect(0, 0, 5, 10), decodeImageBounds(t, out))
	}
	for _, mediaType := range []string{"image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp"} {
		_, _, err := svc.GenerateThumbnailMaxEdge(context.Background(), []byte("corrupt"), mediaType, 300)
		require.Error(t, err)
	}
	for _, mediaType := range []string{"image/avif", "image/heif", "image/heic", "image/jxl", "image/svg+xml"} {
		data := []byte("format handled by the client")
		out, actualType, err := svc.GenerateThumbnailMaxEdge(context.Background(), data, mediaType, 300)
		require.NoError(t, err)
		require.Equal(t, data, out)
		require.Equal(t, mediaType, actualType)
	}
	_, _, err = svc.GenerateThumbnailMaxEdge(context.Background(), jpg.Bytes(), "image/jpeg", 0)
	require.Error(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = svc.GenerateThumbnailMaxEdge(ctx, jpg.Bytes(), "image/jpeg", 300)
	require.ErrorIs(t, err, context.Canceled)
}

func TestImageService_MaxEdgeJPEGQuality(t *testing.T) {
	source := createSamplePNG(t, 20, 40)
	img, _, err := image.Decode(bytes.NewReader(source))
	require.NoError(t, err)
	var want bytes.Buffer
	require.NoError(t, jpeg.Encode(&want, img, &jpeg.Options{Quality: 85}))
	data, _, err := NewImageService().WithQuality(10).GenerateThumbnailMaxEdge(context.Background(), source, "image/png", 300)
	require.NoError(t, err)
	require.Equal(t, want.Bytes(), data)
}

func TestImageService_MaxEdgeConcurrentSizes(t *testing.T) {
	svc := NewImageService().WithSize(17, 19)
	source := createSamplePNG(t, 400, 800)
	type result struct {
		edge   int
		config image.Config
		err    error
	}
	done := make(chan result, 8)
	for i := 1; i <= cap(done); i++ {
		go func(edge int) {
			data, _, err := svc.GenerateThumbnailMaxEdge(context.Background(), source, "image/png", edge)
			if err != nil {
				done <- result{edge: edge, err: err}
				return
			}
			config, _, err := image.DecodeConfig(bytes.NewReader(data))
			done <- result{edge, config, err}
		}(i * 30)
	}
	for i := 0; i < cap(done); i++ {
		result := <-done
		require.NoError(t, result.err)
		require.Equal(t, result.edge, result.config.Height)
		require.Equal(t, result.edge/2, result.config.Width)
	}
	require.Equal(t, 17, svc.thumbnailWidth)
	require.Equal(t, 19, svc.thumbnailHeight)
}
