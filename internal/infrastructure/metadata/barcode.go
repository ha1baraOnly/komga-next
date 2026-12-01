package metadata

import (
	"bytes"
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/pkg/validation"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
	_ "golang.org/x/image/webp"
)

const (
	barcodePagesFirst = 3
	barcodePagesLast  = 3
)

// PageContentReader provides page bytes for barcode-based metadata providers.
type PageContentReader interface {
	GetPageContent(ctx context.Context, bookPath string, pageIndex int, pages []model.MediaPage) ([]byte, string, error)
	GetPDFPageImageContent(ctx context.Context, bookPath string, pageIndex int, format string) ([]byte, string, error)
}

// BarcodeISBNProvider scans book pages for EAN-13 ISBN barcodes.
type BarcodeISBNProvider struct {
	reader PageContentReader
}

// NewBarcodeISBNProvider creates an ISBN barcode provider backed by a page reader.
func NewBarcodeISBNProvider(reader PageContentReader) *BarcodeISBNProvider {
	return &BarcodeISBNProvider{reader: reader}
}

// FindISBN scans the last 3 pages in reverse order, then the first 3 pages.
func (p *BarcodeISBNProvider) FindISBN(ctx context.Context, bookPath string, media *model.Media) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if p == nil || p.reader == nil || media == nil || strings.TrimSpace(bookPath) == "" {
		return "", nil
	}
	pageCount := barcodeScanPageCount(media)
	if media.MediaType == string(model.MediaTypeEPUB) || pageCount <= 0 {
		return "", nil
	}

	for _, pageIndex := range barcodePagesToTry(pageCount) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}

		data, err := p.pageImageBytes(ctx, bookPath, media, pageIndex)
		if err != nil {
			log.Printf("Error while processing page for barcode ISBN: %v", err)
			continue
		}

		isbn, err := decodeEAN13ISBN(data)
		if err != nil {
			log.Printf("Error while decoding page barcode ISBN: %v", err)
			continue
		}
		if isbn != "" {
			return isbn, nil
		}
	}

	return "", nil
}

func barcodeScanPageCount(media *model.Media) int {
	if media == nil {
		return 0
	}
	if media.MediaType == string(model.MediaTypePDF) {
		return media.PageCount
	}
	if len(media.Pages) > 0 && (media.PageCount <= 0 || len(media.Pages) < media.PageCount) {
		return len(media.Pages)
	}
	return media.PageCount
}

func (p *BarcodeISBNProvider) pageImageBytes(ctx context.Context, bookPath string, media *model.Media, pageIndex int) ([]byte, error) {
	if media.MediaType == string(model.MediaTypePDF) {
		data, _, err := p.reader.GetPDFPageImageContent(ctx, bookPath, pageIndex, "png")
		return data, err
	}
	data, _, err := p.reader.GetPageContent(ctx, bookPath, pageIndex, media.Pages)
	return data, err
}

func barcodePagesToTry(pageCount int) []int {
	if pageCount <= 0 {
		return nil
	}

	seen := make(map[int]struct{}, barcodePagesFirst+barcodePagesLast)
	pages := make([]int, 0, barcodePagesFirst+barcodePagesLast)
	appendPage := func(pageIndex int) {
		if pageIndex < 0 || pageIndex >= pageCount {
			return
		}
		if _, ok := seen[pageIndex]; ok {
			return
		}
		seen[pageIndex] = struct{}{}
		pages = append(pages, pageIndex)
	}

	for i := 0; i < barcodePagesLast; i++ {
		appendPage(pageCount - 1 - i)
	}
	for i := 0; i < barcodePagesFirst; i++ {
		appendPage(i)
	}

	return pages
}

func decodeEAN13ISBN(data []byte) (string, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}

	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}

	result, err := oned.NewEAN13Reader().Decode(bitmap, map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_TRY_HARDER: true,
	})
	if err != nil || result == nil {
		return "", nil
	}

	return normalizeValidBarcodeISBN(result.GetText()), nil
}

func normalizeValidBarcodeISBN(value string) string {
	isbn := validation.NormalizeISBN(strings.TrimSpace(value))
	if isbn == "" || !validation.IsValidISBN(isbn) {
		return ""
	}
	return isbn
}
