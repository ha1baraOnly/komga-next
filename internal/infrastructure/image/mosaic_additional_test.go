package image

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMosaicGenerator_GenerateMosaic_TwoAndThreeImages(t *testing.T) {
	gen := NewMosaicGenerator(100, 240)
	tmpDir := t.TempDir()

	mk := func(name string, c color.Color) string {
		p := filepath.Join(tmpDir, name)
		createTestImage(t, p, 120, 80, c)
		return p
	}

	two := []string{
		mk("a.jpg", color.RGBA{R: 255, A: 255}),
		mk("b.jpg", color.RGBA{G: 255, A: 255}),
	}
	three := append(append([]string{}, two...), mk("c.jpg", color.RGBA{B: 255, A: 255}))

	twoOut := filepath.Join(tmpDir, "two.jpg")
	require.NoError(t, gen.GenerateMosaic(two, twoOut))
	assert.FileExists(t, twoOut)
	verifyImageSize(t, twoOut, 240, 240)

	threeOut := filepath.Join(tmpDir, "three.jpg")
	require.NoError(t, gen.GenerateMosaic(three, threeOut))
	assert.FileExists(t, threeOut)
	verifyImageSize(t, threeOut, 240, 240)
}

func TestMosaicGenerator_GenerateMosaic_InvalidInputsFallbackAndSaveError(t *testing.T) {
	gen := NewMosaicGenerator(100, 120)
	tmpDir := t.TempDir()

	out := filepath.Join(tmpDir, "fallback.jpg")
	require.NoError(t, gen.GenerateMosaic([]string{filepath.Join(tmpDir, "missing.jpg")}, out))
	assert.FileExists(t, out)

	// saveImage should return error when parent directory doesn't exist.
	err := gen.GenerateMosaic([]string{}, filepath.Join(tmpDir, "missing-dir", "out.jpg"))
	require.Error(t, err)
}

func verifyImageSize(t *testing.T, path string, w, h int) {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()

	img, _, err := image.Decode(f)
	require.NoError(t, err)
	assert.Equal(t, w, img.Bounds().Dx())
	assert.Equal(t, h, img.Bounds().Dy())
}
