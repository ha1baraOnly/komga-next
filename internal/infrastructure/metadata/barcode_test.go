package metadata

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBarcodeISBNProvider_FindISBN(t *testing.T) {
	t.Run("scans last pages before first pages", func(t *testing.T) {
		blank := blankPNG(t)
		valid := ean13PNG(t, "9780306406157")
		reader := &fakeBarcodePageReader{
			pageContent: map[int][]byte{
				4: blank,
				3: valid,
			},
		}
		provider := NewBarcodeISBNProvider(reader)

		isbn, err := provider.FindISBN(context.Background(), "/books/book.cbz", &model.Media{
			MediaType: string(model.MediaTypeCBZ),
			PageCount: 5,
			Pages: model.MediaPages{
				{FileName: "001.jpg"},
				{FileName: "002.jpg"},
				{FileName: "003.jpg"},
				{FileName: "004.jpg"},
				{FileName: "005.jpg"},
			},
		})
		require.NoError(t, err)

		assert.Equal(t, "9780306406157", isbn)
		assert.Equal(t, []int{4, 3}, reader.pageCalls)
	})

	t.Run("skips epub", func(t *testing.T) {
		reader := &fakeBarcodePageReader{}
		provider := NewBarcodeISBNProvider(reader)

		isbn, err := provider.FindISBN(context.Background(), "/books/book.epub", &model.Media{
			MediaType: string(model.MediaTypeEPUB),
			PageCount: 10,
		})
		require.NoError(t, err)

		assert.Empty(t, isbn)
		assert.Empty(t, reader.pageCalls)
		assert.Empty(t, reader.pdfCalls)
	})

	t.Run("uses rendered pdf page images", func(t *testing.T) {
		reader := &fakeBarcodePageReader{
			pdfContent: map[int][]byte{
				1: ean13PNG(t, "9780306406157"),
			},
		}
		provider := NewBarcodeISBNProvider(reader)

		isbn, err := provider.FindISBN(context.Background(), "/books/book.pdf", &model.Media{
			MediaType: string(model.MediaTypePDF),
			PageCount: 2,
		})
		require.NoError(t, err)

		assert.Equal(t, "9780306406157", isbn)
		assert.Equal(t, []int{1}, reader.pdfCalls)
		assert.Empty(t, reader.pageCalls)
	})
}

func TestBarcodePagesToTry(t *testing.T) {
	assert.Equal(t, []int{4, 3, 2, 0, 1}, barcodePagesToTry(5))
	assert.Equal(t, []int{2, 1, 0}, barcodePagesToTry(3))
	assert.Nil(t, barcodePagesToTry(0))
}

func TestBarcodeScanPageCount(t *testing.T) {
	assert.Equal(t, 2, barcodeScanPageCount(&model.Media{
		MediaType: string(model.MediaTypeCBZ),
		PageCount: 5,
		Pages:     model.MediaPages{{}, {}},
	}))
	assert.Equal(t, 5, barcodeScanPageCount(&model.Media{
		MediaType: string(model.MediaTypePDF),
		PageCount: 5,
	}))
}

func TestDecodeEAN13ISBN(t *testing.T) {
	isbn, err := decodeEAN13ISBN(ean13PNG(t, "9780306406157"))
	require.NoError(t, err)
	assert.Equal(t, "9780306406157", isbn)

	isbn, err = decodeEAN13ISBN(ean13PNG(t, "8413000065504"))
	require.NoError(t, err)
	assert.Empty(t, isbn)
}

type fakeBarcodePageReader struct {
	pageContent map[int][]byte
	pdfContent  map[int][]byte
	pageCalls   []int
	pdfCalls    []int
}

func (r *fakeBarcodePageReader) GetPageContent(_ context.Context, _ string, pageIndex int, _ []model.MediaPage) ([]byte, string, error) {
	r.pageCalls = append(r.pageCalls, pageIndex)
	return r.pageContent[pageIndex], "image/png", nil
}

func (r *fakeBarcodePageReader) GetPDFPageImageContent(_ context.Context, _ string, pageIndex int, _ string) ([]byte, string, error) {
	r.pdfCalls = append(r.pdfCalls, pageIndex)
	return r.pdfContent[pageIndex], "image/png", nil
}

func ean13PNG(t *testing.T, value string) []byte {
	t.Helper()

	matrix, err := oned.NewEAN13Writer().Encode(value, gozxing.BarcodeFormat_EAN_13, 220, 80, nil)
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, matrix))
	return buf.Bytes()
}

func blankPNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 220, 80))
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			img.Set(x, y, color.White)
		}
	}

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}
