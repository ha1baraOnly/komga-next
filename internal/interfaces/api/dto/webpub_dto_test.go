package dto

import (
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestBuildWebPubManifest_PDFUsesRawPageLinks(t *testing.T) {
	book := &model.Book{
		ID:   "book-pdf",
		Name: "PDF Book",
		Metadata: &model.BookMetadata{
			Title: "PDF Book",
		},
		Media: &model.Media{
			MediaType: string(model.MediaTypePDF),
			PageCount: 2,
		},
		UpdatedAt: time.Now(),
	}

	manifest := BuildWebPubManifest(book, nil)
	if len(manifest.ReadingOrder) != 2 {
		t.Fatalf("expected 2 readingOrder entries, got %d", len(manifest.ReadingOrder))
	}
	if manifest.ReadingOrder[0].Href != "/api/v1/books/book-pdf/pages/1/raw" {
		t.Fatalf("unexpected first PDF href: %s", manifest.ReadingOrder[0].Href)
	}
	if manifest.ReadingOrder[0].Type != string(model.MediaTypePDF) {
		t.Fatalf("unexpected first PDF type: %s", manifest.ReadingOrder[0].Type)
	}
}

func TestBuildWebPubManifest_EpubBuildsReadingOrderFromPageResources(t *testing.T) {
	book := &model.Book{
		ID:   "book-epub",
		Name: "EPUB Book",
		Metadata: &model.BookMetadata{
			Title: "EPUB Book",
		},
		Media: &model.Media{
			MediaType: string(model.MediaTypeEPUB),
			Files: model.MediaFiles{
				{FileName: "OEBPS/Text 001.xhtml", MediaType: "application/xhtml+xml", SubType: model.MediaFileSubTypeEpubPage},
				{FileName: "OEBPS/style/main.css", MediaType: "text/css", SubType: model.MediaFileSubTypeEpubAsset},
				{FileName: "OEBPS/images/cover.jpg", MediaType: "image/jpeg", SubType: model.MediaFileSubTypeEpubAsset},
			},
		},
		UpdatedAt: time.Now(),
	}

	manifest := BuildWebPubManifest(book, nil)
	if len(manifest.ReadingOrder) != 1 {
		t.Fatalf("expected 1 readingOrder entry, got %d", len(manifest.ReadingOrder))
	}
	if !strings.Contains(manifest.ReadingOrder[0].Href, "/api/v1/books/book-epub/resource/") {
		t.Fatalf("unexpected readingOrder href: %s", manifest.ReadingOrder[0].Href)
	}
	if !strings.Contains(manifest.ReadingOrder[0].Href, "Text%20001.xhtml") {
		t.Fatalf("expected escaped resource name, got %s", manifest.ReadingOrder[0].Href)
	}
	if len(manifest.Resources) != 2 {
		t.Fatalf("expected 2 resource entries, got %d", len(manifest.Resources))
	}
}

func TestBuildWebPubManifest_EpubInfersPageFilesWhenSubtypeMissing(t *testing.T) {
	book := &model.Book{
		ID:   "book-epub-fallback",
		Name: "EPUB Fallback",
		Metadata: &model.BookMetadata{
			Title: "EPUB Fallback",
		},
		Media: &model.Media{
			MediaType: string(model.MediaTypeEPUB),
			Files: model.MediaFiles{
				{FileName: "chapter-1.xhtml", MediaType: "application/xhtml+xml"},
				{FileName: "style.css", MediaType: "text/css"},
			},
		},
		UpdatedAt: time.Now(),
	}

	manifest := BuildWebPubManifest(book, nil)
	if len(manifest.ReadingOrder) != 1 {
		t.Fatalf("expected 1 inferred page entry, got %d", len(manifest.ReadingOrder))
	}
	if !strings.Contains(manifest.ReadingOrder[0].Href, "chapter-1.xhtml") {
		t.Fatalf("unexpected inferred page href: %s", manifest.ReadingOrder[0].Href)
	}
	if len(manifest.Resources) != 1 {
		t.Fatalf("expected 1 inferred asset entry, got %d", len(manifest.Resources))
	}
}

func TestBuildWebPubManifest_EpubTOCResolvesHrefAgainstManifestFiles(t *testing.T) {
	book := &model.Book{
		ID:   "book-epub-toc",
		Name: "EPUB TOC",
		Metadata: &model.BookMetadata{
			Title: "EPUB TOC",
		},
		Media: &model.Media{
			MediaType: string(model.MediaTypeEPUB),
			Files: model.MediaFiles{
				{FileName: "OEBPS/Text/10.htm", MediaType: "text/html", SubType: model.MediaFileSubTypeEpubPage},
				{FileName: "OEBPS/Text/11.htm", MediaType: "text/html", SubType: model.MediaFileSubTypeEpubPage},
			},
			Extension: &model.MediaExtensionEpub{
				TOC: model.EpubTocEntries{
					{Title: "Chapter 10", Href: "Text/10.htm#pgfId-1029296"},
				},
			},
		},
		UpdatedAt: time.Now(),
	}

	manifest := BuildWebPubManifest(book, nil)
	if len(manifest.TOC) != 1 {
		t.Fatalf("expected 1 toc entry, got %d", len(manifest.TOC))
	}
	expectedHref := "/api/v1/books/book-epub-toc/resource/OEBPS/Text/10.htm#pgfId-1029296"
	if manifest.TOC[0].Href != expectedHref {
		t.Fatalf("unexpected toc href: got %s want %s", manifest.TOC[0].Href, expectedHref)
	}
}

func TestBuildWebPubManifest_EpubTOCResolvesParentRelativeHref(t *testing.T) {
	book := &model.Book{
		ID:   "book-epub-toc-relative",
		Name: "EPUB TOC Relative",
		Metadata: &model.BookMetadata{
			Title: "EPUB TOC Relative",
		},
		Media: &model.Media{
			MediaType: string(model.MediaTypeEPUB),
			Files: model.MediaFiles{
				{FileName: "OPS/Text/10.htm", MediaType: "text/html", SubType: model.MediaFileSubTypeEpubPage},
			},
			Extension: &model.MediaExtensionEpub{
				TOC: model.EpubTocEntries{
					{Title: "Chapter 10", Href: "../Text/10.htm#section-1"},
				},
			},
		},
		UpdatedAt: time.Now(),
	}

	manifest := BuildWebPubManifest(book, nil)
	if len(manifest.TOC) != 1 {
		t.Fatalf("expected 1 toc entry, got %d", len(manifest.TOC))
	}
	expectedHref := "/api/v1/books/book-epub-toc-relative/resource/OPS/Text/10.htm#section-1"
	if manifest.TOC[0].Href != expectedHref {
		t.Fatalf("unexpected toc href: got %s want %s", manifest.TOC[0].Href, expectedHref)
	}
}
