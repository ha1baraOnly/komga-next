package media

import (
	"archive/zip"
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestBookAnalyzer_Analyze_NativeKepubBuildsKoboSpanPositions(t *testing.T) {
	chapter := "<html><body>" +
		`<span class="koboSpan" id="kobo.1.1">` + strings.Repeat("a", 1100) + "</span>" +
		`<span class="koboSpan" id="kobo.1.2">` + strings.Repeat("b", 1100) + "</span>" +
		`<span class="koboSpan" id="kobo.1.3">` + strings.Repeat("c", 1100) + "</span></body></html>"
	epubPath := createEpubWithNCXFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`,
		"OEBPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <manifest><item id="ch1" href="Text/chapter-1.xhtml" media-type="application/xhtml+xml"/></manifest>
  <spine><itemref idref="ch1"/></spine>
</package>`,
		"OEBPS/Text/chapter-1.xhtml": chapter,
	})
	result, err := NewBookAnalyzer().Analyze(context.Background(), epubPath)
	if err != nil {
		t.Fatalf("Analyze returned unexpected error: %v", err)
	}
	if result == nil || result.Extension == nil {
		t.Fatal("expected EPUB extension")
	}
	if !result.EpubIsKepub {
		t.Fatal("native koboSpan markup should mark the book as KEPUB")
	}
	if len(result.Extension.Positions) < 4 {
		t.Fatalf("expected multiple Readium positions, got %d", len(result.Extension.Positions))
	}
	if got := result.Extension.Positions[1].KoboSpan; got != "kobo.1.2" {
		t.Fatalf("second position koboSpan=%q want kobo.1.2", got)
	}
}

func TestBookAnalyzer_Analyze_EpubBuildsPageAndAssetResources(t *testing.T) {
	analyzer := NewBookAnalyzer()
	epubPath := createEpubWithNCXFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`,
		"OPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <manifest>
    <item id="chapter" href="chapter.xhtml" media-type="application/xhtml+xml"/>
    <item id="style" href="style.css" media-type="text/css"/>
    <item id="image" href="image.png" media-type="image/png"/>
  </manifest>
  <spine><itemref idref="chapter"/></spine>
</package>`,
		"OPS/chapter.xhtml": `<html xmlns="http://www.w3.org/1999/xhtml"><head><link rel="stylesheet" href="style.css"/></head><body><p>A test chapter with readable text.</p><img src="image.png"/></body></html>`,
		"OPS/style.css":     "p { color: #333; }",
		"OPS/image.png":     string(epubTestPNG(t, 42)),
	})

	result, err := analyzer.Analyze(context.Background(), epubPath)
	if err != nil {
		t.Fatalf("Analyze returned unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil analysis result")
	}
	if result.Status != model.MediaStatusReady {
		t.Fatalf("expected status READY, got %s", result.Status)
	}
	if result.MediaType != string(model.MediaTypeEPUB) {
		t.Fatalf("expected media type %s, got %s", model.MediaTypeEPUB, result.MediaType)
	}
	if result.PageCount <= 0 {
		t.Fatalf("expected positive page count, got %d", result.PageCount)
	}
	if len(result.Files) == 0 {
		t.Fatal("expected EPUB files to be populated")
	}

	pageCount := 0
	assetCount := 0
	imageAsset := false
	for _, file := range result.Files {
		switch file.SubType {
		case model.MediaFileSubTypeEpubPage:
			pageCount++
		case model.MediaFileSubTypeEpubAsset:
			assetCount++
			imageAsset = imageAsset || file.FileName == "OPS/image.png" && file.MediaType == "image/png"
		}
	}
	if pageCount == 0 {
		t.Fatal("expected at least one EPUB_PAGE resource")
	}
	if assetCount == 0 {
		t.Fatal("expected at least one EPUB_ASSET resource")
	}
	if !imageAsset {
		t.Fatal("expected the image to be an EPUB_ASSET resource")
	}
}

func TestBookAnalyzer_Analyze_EpubPageCountUsesCompressedSize(t *testing.T) {
	epubPath, expectedPageCount := createCompressibleEpubFixture(t)

	analyzer := NewBookAnalyzer()
	result, err := analyzer.Analyze(context.Background(), epubPath)
	if err != nil {
		t.Fatalf("Analyze returned unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil analysis result")
	}
	if result.Status != model.MediaStatusReady {
		t.Fatalf("expected status READY, got %s", result.Status)
	}
	if result.PageCount != expectedPageCount {
		t.Fatalf("expected page count %d from compressed size, got %d", expectedPageCount, result.PageCount)
	}
	if result.PageCount <= 0 {
		t.Fatalf("expected positive page count, got %d", result.PageCount)
	}
}

func TestBookAnalyzer_Analyze_EpubExtractsTOCFromNcxWithNestedPath(t *testing.T) {
	epubPath := createEpubWithNCXFixture(t, map[string]string{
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
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="chap1" href="Text/chapter-1.xhtml" media-type="application/xhtml+xml"/>
    <item id="chap2" href="Text/chapter-2.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="chap1"/>
    <itemref idref="chap2"/>
  </spine>
</package>`,
		"OEBPS/toc.ncx": `<?xml version="1.0" encoding="utf-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
    <navPoint id="n1" playOrder="1">
      <navLabel><text>Chapter 1</text></navLabel>
      <content src="Text/chapter-1.xhtml#s1"/>
    </navPoint>
    <navPoint id="n2" playOrder="2">
      <navLabel><text>Chapter 2</text></navLabel>
      <content src="Text/chapter-2.xhtml"/>
    </navPoint>
  </navMap>
</ncx>`,
		"OEBPS/Text/chapter-1.xhtml": "<html><body>chapter 1</body></html>",
		"OEBPS/Text/chapter-2.xhtml": "<html><body>chapter 2</body></html>",
	})

	analyzer := NewBookAnalyzer()
	result, err := analyzer.Analyze(context.Background(), epubPath)
	if err != nil {
		t.Fatalf("Analyze returned unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil analysis result")
	}
	if result.Extension == nil {
		t.Fatal("expected EPUB extension with TOC")
	}
	if len(result.Extension.TOC) < 2 {
		t.Fatalf("expected at least 2 TOC entries, got %d", len(result.Extension.TOC))
	}
	if result.Extension.TOC[0].Href != "Text/chapter-1.xhtml#s1" {
		t.Fatalf("unexpected first TOC href: %s", result.Extension.TOC[0].Href)
	}
	if result.Extension.TOC[1].Href != "Text/chapter-2.xhtml" {
		t.Fatalf("unexpected second TOC href: %s", result.Extension.TOC[1].Href)
	}
	if len(result.Extension.Positions) != 2 {
		t.Fatalf("expected 2 EPUB positions, got %d", len(result.Extension.Positions))
	}
	if result.Extension.Positions[0].Href != "OEBPS/Text/chapter-1.xhtml" || result.Extension.Positions[1].Href != "OEBPS/Text/chapter-2.xhtml" {
		t.Fatalf("positions must follow spine order, got %#v", result.Extension.Positions)
	}
	if result.Extension.Positions[0].Locations == nil || result.Extension.Positions[0].Locations.TotalProgression == nil {
		t.Fatalf("expected totalProgression on first position: %#v", result.Extension.Positions[0])
	}
	if math.Abs(*result.Extension.Positions[0].Locations.TotalProgression-0.5) > 1e-9 {
		t.Fatalf("unexpected first totalProgression: %f", *result.Extension.Positions[0].Locations.TotalProgression)
	}
}

func TestBookAnalyzer_Analyze_EpubExtractsFixedLayoutPositions(t *testing.T) {
	epubPath := createEpubWithNCXFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"OEBPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata><meta property="rendition:layout">pre-paginated</meta></metadata>
  <manifest>
    <item id="page1" href="Text/page-1.xhtml" media-type="application/xhtml+xml"/>
    <item id="page2" href="Text/page-2.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="page1"/>
    <itemref idref="page2"/>
  </spine>
</package>`,
		"OEBPS/Text/page-1.xhtml": "<html><body>" + strings.Repeat("a", 4096) + "</body></html>",
		"OEBPS/Text/page-2.xhtml": "<html><body>" + strings.Repeat("b", 4096) + "</body></html>",
	})

	result, err := NewBookAnalyzer().Analyze(context.Background(), epubPath)
	if err != nil {
		t.Fatalf("Analyze returned unexpected error: %v", err)
	}
	if result == nil || result.Extension == nil {
		t.Fatal("expected EPUB extension")
	}
	if !result.Extension.IsFixedLayout {
		t.Fatal("expected fixed-layout EPUB extension")
	}
	if len(result.Extension.Positions) != 2 {
		t.Fatalf("fixed-layout must create one position per resource regardless of size, got %d", len(result.Extension.Positions))
	}
	for i, locator := range result.Extension.Positions {
		if locator.KoboSpan != "kobo.1.1" {
			t.Fatalf("expected default koboSpan on fixed-layout position %d, got %q", i, locator.KoboSpan)
		}
	}
}

func TestBookAnalyzer_Analyze_EpubExtractsTOCFromNcxAtRoot(t *testing.T) {
	epubPath := createEpubWithNCXFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="index" href="index.html" media-type="text/html"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="index"/>
  </spine>
</package>`,
		"toc.ncx": `<?xml version="1.0" encoding="utf-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
    <navPoint id="n1" playOrder="1">
      <navLabel><text>Start</text></navLabel>
      <content src="index.html#top"/>
    </navPoint>
  </navMap>
</ncx>`,
		"index.html": "<html><body id='top'>start</body></html>",
	})

	analyzer := NewBookAnalyzer()
	result, err := analyzer.Analyze(context.Background(), epubPath)
	if err != nil {
		t.Fatalf("Analyze returned unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil analysis result")
	}
	if result.Extension == nil {
		t.Fatal("expected EPUB extension with TOC")
	}
	if len(result.Extension.TOC) != 1 {
		t.Fatalf("expected 1 TOC entry, got %d", len(result.Extension.TOC))
	}
	if result.Extension.TOC[0].Href != "index.html#top" {
		t.Fatalf("unexpected TOC href: %s", result.Extension.TOC[0].Href)
	}
}

func createCompressibleEpubFixture(t *testing.T) (string, int) {
	t.Helper()

	epubPath := filepath.Join(t.TempDir(), "compressible.epub")
	file, err := os.Create(epubPath)
	if err != nil {
		t.Fatalf("failed to create temp epub: %v", err)
	}

	zipWriter := zip.NewWriter(file)
	writeEntry := func(name, content string) {
		t.Helper()
		w, createErr := zipWriter.Create(name)
		if createErr != nil {
			t.Fatalf("failed to create zip entry %s: %v", name, createErr)
		}
		if _, writeErr := w.Write([]byte(content)); writeErr != nil {
			t.Fatalf("failed to write zip entry %s: %v", name, writeErr)
		}
	}

	writeEntry("mimetype", "application/epub+zip")
	writeEntry("META-INF/container.xml", `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`)
	writeEntry("OPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <manifest>
    <item id="chap1" href="chapter.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="chap1"/>
  </spine>
</package>`)
	writeEntry("OPS/chapter.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body>`+strings.Repeat("A", 128*1024)+`</body></html>`)

	if err := zipWriter.Close(); err != nil {
		t.Fatalf("failed to close zip writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("failed to close epub file: %v", err)
	}

	reader, err := zip.OpenReader(epubPath)
	if err != nil {
		t.Fatalf("failed to open generated epub: %v", err)
	}
	defer reader.Close()

	var compressedSize int64
	for _, f := range reader.File {
		if f.Name == "OPS/chapter.xhtml" {
			compressedSize = int64(f.CompressedSize64)
			break
		}
	}
	if compressedSize <= 0 {
		t.Fatal("expected non-zero compressed size for chapter.xhtml")
	}

	expectedPageCount := int(math.Ceil(float64(compressedSize) / 1024.0))
	if expectedPageCount < 1 {
		expectedPageCount = 1
	}
	return epubPath, expectedPageCount
}

func createEpubWithNCXFixture(t *testing.T, entries map[string]string) string {
	t.Helper()

	epubPath := filepath.Join(t.TempDir(), "toc.epub")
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
		t.Fatalf("failed to close epub file: %v", err)
	}

	return epubPath
}
