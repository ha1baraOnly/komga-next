package media

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	domainmodel "github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestNewPDFExtractor(t *testing.T) {
	t.Run("default config", func(t *testing.T) {
		extractor := NewPDFExtractor(nil)
		if extractor == nil {
			t.Fatal("Expected non-nil extractor")
		}
		if extractor.config.ImageType != "jpeg" {
			t.Errorf("Expected imageType 'jpeg', got %q", extractor.config.ImageType)
		}
		if extractor.config.Resolution != 150.0 {
			t.Errorf("Expected resolution 150.0, got %f", extractor.config.Resolution)
		}
		if extractor.config.ImageQuality != 85 {
			t.Errorf("Expected imageQuality 85, got %d", extractor.config.ImageQuality)
		}
	})

	t.Run("custom config", func(t *testing.T) {
		config := &PDFExtractorConfig{
			ImageType:    "png",
			Resolution:   300.0,
			ImageQuality: 95,
		}
		extractor := NewPDFExtractor(config)
		if extractor.config.ImageType != "png" {
			t.Errorf("Expected imageType 'png', got %q", extractor.config.ImageType)
		}
		if extractor.config.Resolution != 300.0 {
			t.Errorf("Expected resolution 300.0, got %f", extractor.config.Resolution)
		}
	})
}

func TestPDFExtractor_GetMediaType(t *testing.T) {
	tests := []struct {
		imageType string
		expected  string
	}{
		{"jpeg", "image/jpeg"},
		{"jpg", "image/jpeg"},
		{"png", "image/png"},
		{"unknown", "image/jpeg"},
		{"", "image/jpeg"},
	}

	for _, tt := range tests {
		t.Run(tt.imageType, func(t *testing.T) {
			extractor := NewPDFExtractor(&PDFExtractorConfig{ImageType: tt.imageType})
			result := extractor.GetMediaType()
			if result != tt.expected {
				t.Errorf("GetMediaType() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestPDFExtractor_ScaleDimension(t *testing.T) {
	extractor := NewPDFExtractor(&PDFExtractorConfig{
		Resolution: 100.0,
	})

	tests := []struct {
		name   string
		input  domainmodel.Dimension
		expect domainmodel.Dimension
	}{
		{
			name:   "square",
			input:  domainmodel.Dimension{Width: 100, Height: 100},
			expect: domainmodel.Dimension{Width: 100, Height: 100},
		},
		{
			name:   "landscape",
			input:  domainmodel.Dimension{Width: 200, Height: 100},
			expect: domainmodel.Dimension{Width: 200, Height: 100},
		},
		{
			name:   "portrait",
			input:  domainmodel.Dimension{Width: 100, Height: 200},
			expect: domainmodel.Dimension{Width: 100, Height: 200},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractor.ScaleDimension(tt.input)
			if result.Width != tt.expect.Width || result.Height != tt.expect.Height {
				t.Errorf("ScaleDimension(%+v) = %+v, want %+v", tt.input, result, tt.expect)
			}
		})
	}
}

func TestIsPDFFile(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		expected bool
	}{
		{
			name:     "valid PDF header",
			data:     []byte("%PDF-1.4 rest of content"),
			expected: true,
		},
		{
			name:     "valid PDF 2.0",
			data:     []byte("%PDF-2.0 rest of content"),
			expected: true,
		},
		{
			name:     "not a PDF",
			data:     []byte("not a PDF file"),
			expected: false,
		},
		{
			name:     "too short",
			data:     []byte("%PDF"),
			expected: false,
		},
		{
			name:     "empty",
			data:     []byte{},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := bytes.NewReader(tt.data)
			result, err := IsPDFFile(reader)
			if err != nil {
				t.Fatalf("IsPDFFile error: %v", err)
			}
			if result != tt.expected {
				t.Errorf("IsPDFFile() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestPDFExtractor_GetPageCount_InvalidFile(t *testing.T) {
	extractor := NewPDFExtractor(nil)
	ctx := context.Background()

	_, err := extractor.GetPageCount(ctx, "/nonexistent/path.pdf")
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestPDFExtractor_GetPages_InvalidFile(t *testing.T) {
	extractor := NewPDFExtractor(nil)
	ctx := context.Background()

	_, err := extractor.GetPages(ctx, "/nonexistent/path.pdf", false)
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestPDFExtractor_ExtractPageAsPDF_InvalidFile(t *testing.T) {
	extractor := NewPDFExtractor(nil)
	ctx := context.Background()

	_, err := extractor.ExtractPageAsPDF(ctx, "/nonexistent/path.pdf", 1)
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestPDFExtractor_ExtractPageAsPDF_ValidFixture(t *testing.T) {
	extractor := NewPDFExtractor(nil)
	ctx := context.Background()

	pdfPath := resolvePDFFixturePath(t)

	result, err := extractor.ExtractPageAsPDF(ctx, pdfPath, 1)
	if err != nil {
		t.Fatalf("ExtractPageAsPDF failed: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.MediaType != "application/pdf" {
		t.Fatalf("unexpected media type: %s", result.MediaType)
	}
	if len(result.Data) == 0 {
		t.Fatal("expected non-empty PDF bytes")
	}
	if !strings.HasPrefix(string(result.Data), "%PDF-") {
		t.Fatal("expected extracted page bytes to start with PDF header")
	}
}

func TestPDFExtractor_ExtractPageAsImage_ValidFixtureJpeg(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm not installed")
	}

	extractor := NewPDFExtractor(nil)
	ctx := context.Background()
	pdfPath := resolvePDFFixturePath(t)

	result, err := extractor.ExtractPageAsImage(ctx, pdfPath, 1, "jpeg")
	if err != nil {
		t.Fatalf("ExtractPageAsImage failed: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.MediaType != "image/jpeg" {
		t.Fatalf("unexpected media type: %s", result.MediaType)
	}
	if len(result.Data) < 4 {
		t.Fatalf("expected non-empty jpeg bytes, got len=%d", len(result.Data))
	}
	// JPEG SOI marker
	if result.Data[0] != 0xff || result.Data[1] != 0xd8 {
		t.Fatalf("expected JPEG magic number, got % x", result.Data[:4])
	}
}

func TestPDFExtractor_ExtractPageAsImage_UnsupportedFormat(t *testing.T) {
	extractor := NewPDFExtractor(nil)
	ctx := context.Background()
	pdfPath := resolvePDFFixturePath(t)

	_, err := extractor.ExtractPageAsImage(ctx, pdfPath, 1, "webp")
	if err == nil {
		t.Fatal("expected error for unsupported image format")
	}
}

func TestPDFExtractor_ValidatePDF_InvalidFile(t *testing.T) {
	extractor := NewPDFExtractor(nil)

	err := extractor.ValidatePDF("/nonexistent/path.pdf")
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestPDFExtractor_GetPDFInfo_InvalidFile(t *testing.T) {
	extractor := NewPDFExtractor(nil)

	_, err := extractor.GetPDFInfo("/nonexistent/path.pdf")
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestIsPDFFileByPath(t *testing.T) {
	t.Run("nonexistent file", func(t *testing.T) {
		_, err := IsPDFFileByPath("/nonexistent/path.pdf")
		if err == nil {
			t.Error("Expected error for nonexistent file")
		}
	})

	t.Run("not a PDF", func(t *testing.T) {
		tmpDir := t.TempDir()
		notPDF := filepath.Join(tmpDir, "not_a_pdf.pdf")
		if err := os.WriteFile(notPDF, []byte("not a PDF"), 0644); err != nil {
			t.Fatal(err)
		}

		isPDF, err := IsPDFFileByPath(notPDF)
		if err != nil {
			t.Fatalf("IsPDFFileByPath error: %v", err)
		}
		if isPDF {
			t.Error("Expected isPDF = false for non-PDF file")
		}
	})

	t.Run("valid PDF header", func(t *testing.T) {
		tmpDir := t.TempDir()
		fakePDF := filepath.Join(tmpDir, "fake.pdf")
		if err := os.WriteFile(fakePDF, []byte("%PDF-1.4 fake content"), 0644); err != nil {
			t.Fatal(err)
		}

		isPDF, err := IsPDFFileByPath(fakePDF)
		if err != nil {
			t.Fatalf("IsPDFFileByPath error: %v", err)
		}
		if !isPDF {
			t.Error("Expected isPDF = true for valid PDF header")
		}
	})
}

func TestTypedBytes(t *testing.T) {
	tb := TypedBytes{
		Data:      []byte("test data"),
		MediaType: "application/pdf",
	}

	if len(tb.Data) != 9 {
		t.Errorf("Expected data length 9, got %d", len(tb.Data))
	}
	if tb.MediaType != "application/pdf" {
		t.Errorf("Expected MediaType 'application/pdf', got %q", tb.MediaType)
	}
}

func TestPDFPage(t *testing.T) {
	page := PDFPage{
		Number: 1,
		Width:  612,
		Height: 792,
		Dimension: &domainmodel.Dimension{
			Width:  612,
			Height: 792,
		},
	}

	if page.Number != 1 {
		t.Errorf("Expected Number 1, got %d", page.Number)
	}
	if page.Width != 612 {
		t.Errorf("Expected Width 612, got %d", page.Width)
	}
	if page.Height != 792 {
		t.Errorf("Expected Height 792, got %d", page.Height)
	}
	if page.Dimension == nil {
		t.Error("Expected non-nil Dimension")
	}
}

func TestPDFInfo(t *testing.T) {
	info := PDFInfo{
		PageCount: 10,
		Title:     "Test PDF",
		Author:    "Test Author",
		Subject:   "Test Subject",
		Creator:   "Test Creator",
		Producer:  "Test Producer",
		Version:   "1.4",
	}

	if info.PageCount != 10 {
		t.Errorf("Expected PageCount 10, got %d", info.PageCount)
	}
	if info.Title != "Test PDF" {
		t.Errorf("Expected Title 'Test PDF', got %q", info.Title)
	}
	if info.Version != "1.4" {
		t.Errorf("Expected Version '1.4', got %q", info.Version)
	}
}

func resolvePDFFixturePath(t *testing.T) string {
	t.Helper()

	// Build a one-page PDF with a valid cross-reference table for pdfcpu and pdftoppm.
	content := "q 128 0 0 128 72 600 cm /Im0 Do Q\n"
	pixels := string([]byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 255, 255, 255})
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /XObject << /Im0 4 0 R >> >> /Contents 5 0 R >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Length %d >>\nstream\n%s\nendstream", len(pixels), pixels),
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content),
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xrefOffset := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefOffset)

	pdfPath := filepath.Join(t.TempDir(), "fixture.pdf")
	if err := os.WriteFile(pdfPath, pdf.Bytes(), 0o644); err != nil {
		t.Fatalf("write PDF fixture: %v", err)
	}
	return pdfPath
}
