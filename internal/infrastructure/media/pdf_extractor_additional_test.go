package media

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	domainmodel "github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type readErrReader struct{}

func (r readErrReader) Read(_ []byte) (int, error) {
	return 0, errors.New("read failed")
}

func TestPDFExtractor_GetPageCountAndPages_ValidFixture(t *testing.T) {
	extractor := NewPDFExtractor(nil)
	ctx := context.Background()
	pdfPath := resolvePDFFixturePath(t)

	count, err := extractor.GetPageCount(ctx, pdfPath)
	require.NoError(t, err)
	require.Greater(t, count, 0)

	pagesWithoutDims, err := extractor.GetPages(ctx, pdfPath, false)
	require.NoError(t, err)
	require.Len(t, pagesWithoutDims, count)
	assert.Equal(t, 1, pagesWithoutDims[0].Number)
	assert.Nil(t, pagesWithoutDims[0].Dimension)

	pagesWithDims, err := extractor.GetPages(ctx, pdfPath, true)
	require.NoError(t, err)
	require.Len(t, pagesWithDims, count)
	assert.Equal(t, 612, pagesWithDims[0].Width)
	assert.Equal(t, 792, pagesWithDims[0].Height)
	require.NotNil(t, pagesWithDims[0].Dimension)
	assert.Equal(t, 612, pagesWithDims[0].Dimension.Width)
	assert.Equal(t, 792, pagesWithDims[0].Dimension.Height)
}

func TestPDFExtractor_ExtractPageAsPDF_InvalidPageNumber(t *testing.T) {
	extractor := NewPDFExtractor(nil)
	ctx := context.Background()
	pdfPath := resolvePDFFixturePath(t)

	_, err := extractor.ExtractPageAsPDF(ctx, pdfPath, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid page number")

	_, err = extractor.ExtractPageAsPDF(ctx, pdfPath, 9999)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid page number")
}

func TestPDFExtractor_BuildPdftoppmArgs(t *testing.T) {
	t.Run("default empty format to jpeg", func(t *testing.T) {
		extractor := NewPDFExtractor(nil)
		outExt, mediaType, args, err := extractor.buildPdftoppmArgs(3, "")
		require.NoError(t, err)
		assert.Equal(t, "jpg", outExt)
		assert.Equal(t, "image/jpeg", mediaType)
		assert.Contains(t, args, "-jpeg")
		assert.Contains(t, args, "quality=85")
	})

	t.Run("jpg alias to jpeg", func(t *testing.T) {
		extractor := NewPDFExtractor(&PDFExtractorConfig{ImageType: "jpeg", Resolution: 150, ImageQuality: 77})
		outExt, mediaType, args, err := extractor.buildPdftoppmArgs(2, "jpg")
		require.NoError(t, err)
		assert.Equal(t, "jpg", outExt)
		assert.Equal(t, "image/jpeg", mediaType)
		assert.Contains(t, args, "quality=77")
	})

	t.Run("jpeg quality upper bound", func(t *testing.T) {
		extractor := NewPDFExtractor(&PDFExtractorConfig{ImageType: "jpeg", Resolution: 150, ImageQuality: 200})
		_, _, args, err := extractor.buildPdftoppmArgs(1, "jpeg")
		require.NoError(t, err)
		assert.Contains(t, args, "quality=100")
	})

	t.Run("png format", func(t *testing.T) {
		extractor := NewPDFExtractor(nil)
		outExt, mediaType, args, err := extractor.buildPdftoppmArgs(1, "png")
		require.NoError(t, err)
		assert.Equal(t, "png", outExt)
		assert.Equal(t, "image/png", mediaType)
		assert.Contains(t, args, "-png")
	})

	t.Run("unsupported format", func(t *testing.T) {
		extractor := NewPDFExtractor(nil)
		_, _, _, err := extractor.buildPdftoppmArgs(1, "bmp")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported PDF page image format")
	})
}

func TestPDFExtractor_ExtractPageAsImage_ErrorPaths(t *testing.T) {
	extractor := NewPDFExtractor(nil)
	ctx := context.Background()
	pdfPath := resolvePDFFixturePath(t)

	_, err := extractor.ExtractPageAsImage(ctx, pdfPath, 0, "jpeg")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid page number")

	// Force command lookup/execution failure regardless of system pdftoppm installation.
	originalPath := os.Getenv("PATH")
	require.NoError(t, os.Setenv("PATH", filepath.Dir(pdfPath))) // directory without pdftoppm
	defer func() { _ = os.Setenv("PATH", originalPath) }()

	_, err = extractor.ExtractPageAsImage(ctx, pdfPath, 1, "jpeg")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to render PDF page")
}

func TestPDFExtractor_GetScaleZeroMinDimension(t *testing.T) {
	extractor := NewPDFExtractor(&PDFExtractorConfig{Resolution: 120})
	assert.Equal(t, 1.0, extractor.getScale(0, 100))
	assert.Equal(t, 1.0, extractor.getScale(100, 0))

	scaled := extractor.ScaleDimension(domainmodel.Dimension{Width: 200, Height: 100})
	assert.Equal(t, 240, scaled.Width)
	assert.Equal(t, 120, scaled.Height)
}

func TestPDFExtractor_ValidateAndInfo_ValidFixture(t *testing.T) {
	extractor := NewPDFExtractor(nil)
	pdfPath := resolvePDFFixturePath(t)

	require.NoError(t, extractor.ValidatePDF(pdfPath))

	info, err := extractor.GetPDFInfo(pdfPath)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.Greater(t, info.PageCount, 0)
	assert.NotEmpty(t, info.Version)
}

func TestIsPDFFile_ReadError(t *testing.T) {
	ok, err := IsPDFFile(readErrReader{})
	require.Error(t, err)
	assert.False(t, ok)
	assert.Contains(t, err.Error(), "read failed")
}

func TestTypedBytesAndPDFInfoStructures(t *testing.T) {
	tb := TypedBytes{Data: []byte("abc"), MediaType: "application/pdf"}
	assert.Equal(t, 3, len(tb.Data))
	assert.Equal(t, "application/pdf", tb.MediaType)

	info := PDFInfo{PageCount: 2, Version: "1.4", Title: "x"}
	assert.Equal(t, 2, info.PageCount)
	assert.Equal(t, "1.4", info.Version)
	assert.Equal(t, "x", info.Title)

	page := PDFPage{Number: 1, Dimension: &domainmodel.Dimension{Width: 10, Height: 20}}
	assert.Equal(t, 1, page.Number)
	assert.Equal(t, 10, page.Dimension.Width)
	assert.Equal(t, 20, page.Dimension.Height)
}

func TestIsPDFFile_ReaderEOFBoundary(t *testing.T) {
	ok, err := IsPDFFile(bytes.NewReader([]byte("%PDF")))
	require.NoError(t, err)
	assert.False(t, ok)

	ok, err = IsPDFFile(io.LimitReader(bytes.NewReader([]byte("%PDF-")), 5))
	require.NoError(t, err)
	assert.True(t, ok)
}
