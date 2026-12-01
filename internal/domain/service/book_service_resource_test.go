package service

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	mediaanalyzer "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestBookService_GetResourceContent_UsesDeclaredMediaTypeForEpubResources(t *testing.T) {
	ctx := context.Background()
	bookID := "book-epub"
	epubPath := createTestEpubFixture(t, map[string]string{
		"mimetype":     "application/epub+zip",
		"page_1.xhtml": "<html><body>epub page</body></html>",
	})

	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	service := &BookServiceImpl{
		bookRepo:  bookRepo,
		mediaRepo: mediaRepo,
		analyzer:  mediaanalyzer.NewBookAnalyzer(),
	}

	bookRepo.On("FindByID", mock.Anything, bookID).Return(&model.Book{
		ID:  bookID,
		URL: epubPath,
	}, nil).Once()

	mediaRepo.On("FindByBookID", mock.Anything, bookID).Return(&model.Media{
		BookID:    bookID,
		MediaType: string(model.MediaTypeEPUB),
		Files: model.MediaFiles{
			{
				FileName:  "page_1.xhtml",
				MediaType: "application/xhtml+xml",
				SubType:   model.MediaFileSubTypeEpubPage,
			},
		},
	}, nil).Once()

	content, mediaType, err := service.GetResourceContent(ctx, bookID, "page_1.xhtml")
	require.NoError(t, err)
	require.Contains(t, string(content), "epub page")
	require.Equal(t, "application/xhtml+xml", mediaType)

	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestBookService_GetResourceContent_ResolvesTOCStyleRelativePath(t *testing.T) {
	ctx := context.Background()
	bookID := "book-epub-relative"
	epubPath := createTestEpubFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"OEBPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <manifest>
    <item id="chap10" href="Text/10.htm" media-type="text/html"/>
  </manifest>
  <spine>
    <itemref idref="chap10"/>
  </spine>
</package>`,
		"OEBPS/Text/10.htm": "<html><body>chapter-10</body></html>",
	})

	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	service := &BookServiceImpl{
		bookRepo:  bookRepo,
		mediaRepo: mediaRepo,
		analyzer:  mediaanalyzer.NewBookAnalyzer(),
	}

	bookRepo.On("FindByID", mock.Anything, bookID).Return(&model.Book{
		ID:  bookID,
		URL: epubPath,
	}, nil).Once()

	mediaRepo.On("FindByBookID", mock.Anything, bookID).Return(&model.Media{
		BookID:    bookID,
		MediaType: string(model.MediaTypeEPUB),
		Files: model.MediaFiles{
			{
				FileName:  "OEBPS/Text/10.htm",
				MediaType: "text/html",
				SubType:   model.MediaFileSubTypeEpubPage,
			},
		},
	}, nil).Once()

	content, mediaType, err := service.GetResourceContent(ctx, bookID, "Text/10.htm")
	require.NoError(t, err)
	require.Contains(t, string(content), "chapter-10")
	require.Equal(t, "text/html", mediaType)

	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestBookService_GetResourceContent_ResolvesParentRelativePath(t *testing.T) {
	ctx := context.Background()
	bookID := "book-epub-parent-relative"
	epubPath := createTestEpubFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"OPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <manifest>
    <item id="chap10" href="Text/10.htm" media-type="text/html"/>
  </manifest>
  <spine>
    <itemref idref="chap10"/>
  </spine>
</package>`,
		"OPS/Text/10.htm": "<html><body>chapter-parent-relative</body></html>",
	})

	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	service := &BookServiceImpl{
		bookRepo:  bookRepo,
		mediaRepo: mediaRepo,
		analyzer:  mediaanalyzer.NewBookAnalyzer(),
	}

	bookRepo.On("FindByID", mock.Anything, bookID).Return(&model.Book{
		ID:  bookID,
		URL: epubPath,
	}, nil).Once()

	mediaRepo.On("FindByBookID", mock.Anything, bookID).Return(&model.Media{
		BookID:    bookID,
		MediaType: string(model.MediaTypeEPUB),
		Files: model.MediaFiles{
			{
				FileName:  "OPS/Text/10.htm",
				MediaType: "text/html",
				SubType:   model.MediaFileSubTypeEpubPage,
			},
		},
	}, nil).Once()

	content, mediaType, err := service.GetResourceContent(ctx, bookID, "../Text/10.htm")
	require.NoError(t, err)
	require.Contains(t, string(content), "chapter-parent-relative")
	require.Equal(t, "text/html", mediaType)

	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func createTestEpubFixture(t *testing.T, entries map[string]string) string {
	t.Helper()

	epubPath := filepath.Join(t.TempDir(), "test.epub")
	file, err := os.Create(epubPath)
	if err != nil {
		t.Fatalf("failed to create temp epub: %v", err)
	}

	zipWriter := zip.NewWriter(file)
	for name, content := range entries {
		writer, createErr := zipWriter.Create(name)
		if createErr != nil {
			t.Fatalf("failed to create entry %s: %v", name, createErr)
		}
		if _, writeErr := writer.Write([]byte(content)); writeErr != nil {
			t.Fatalf("failed to write entry %s: %v", name, writeErr)
		}
	}

	if err := zipWriter.Close(); err != nil {
		t.Fatalf("failed to close zip writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("failed to close temp epub file: %v", err)
	}

	if _, err := os.Stat(epubPath); err != nil {
		t.Fatalf("failed to stat generated epub: %v", err)
	}
	return epubPath
}
