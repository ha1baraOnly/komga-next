package archive

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEpubExtractor_GetMetadataManifestSpinePagesAndCover(t *testing.T) {
	epubPath := createTestEPUBFile(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"OPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata>
    <title>Book Title</title>
    <creator>Author Name</creator>
    <publisher>Pub</publisher>
    <language>en</language>
    <description>Desc</description>
    <subject>Fiction</subject>
    <subject>Drama</subject>
    <date>2026-02-14</date>
    <identifier>isbn:123</identifier>
    <rights>all-rights</rights>
  </metadata>
  <manifest>
    <item id="cover-image" href="Images/cover.jpg" media-type="image/jpeg"/>
    <item id="chapter-1" href="Text/ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="chapter-2" href="Text/ch2.xhtml" media-type="application/xhtml+xml"/>
    <item id="page-image" href="Images/page-1.png" media-type="image/png"/>
  </manifest>
  <spine>
    <itemref idref="chapter-1"/>
    <itemref idref="chapter-2" linear="no"/>
  </spine>
</package>`,
		"OPS/Images/cover.jpg":  "cover-bytes",
		"OPS/Images/page-1.png": "png-bytes",
		"OPS/Text/ch1.xhtml":    "<html><body>c1</body></html>",
		"OPS/Text/ch2.xhtml":    "<html><body>c2</body></html>",
	})

	extractor := NewEpubExtractor()

	metadata, err := extractor.GetMetadata(epubPath)
	require.NoError(t, err)
	require.NotNil(t, metadata)
	assert.Equal(t, "Book Title", metadata.Title)
	assert.Equal(t, "Author Name", metadata.Creator)
	assert.Equal(t, []string{"Fiction", "Drama"}, metadata.Subject)
	assert.Equal(t, "2026-02-14", metadata.Date)

	manifest, err := extractor.GetManifest(epubPath)
	require.NoError(t, err)
	require.Len(t, manifest, 4)
	assert.Equal(t, "OPS/Images/cover.jpg", manifest[0].Href)
	assert.Equal(t, "OPS/Text/ch1.xhtml", manifest[1].Href)

	spine, err := extractor.GetSpine(epubPath)
	require.NoError(t, err)
	require.Len(t, spine, 2)
	assert.Equal(t, "chapter-1", spine[0].IDRef)
	assert.True(t, spine[0].Linear)
	assert.False(t, spine[1].Linear)

	pages, err := extractor.GetPages(epubPath)
	require.NoError(t, err)
	require.Len(t, pages, 2)
	pageTypes := map[string]string{}
	for _, page := range pages {
		pageTypes[page.FileName] = page.MediaType
	}
	assert.Equal(t, "image/jpeg", pageTypes["OPS/Images/cover.jpg"])
	assert.Equal(t, "image/png", pageTypes["OPS/Images/page-1.png"])

	cover, mediaType, err := extractor.GetCover(epubPath)
	require.NoError(t, err)
	assert.Equal(t, "image/jpeg", mediaType)
	assert.Equal(t, []byte("cover-bytes"), cover)
}

func TestEpubExtractor_GetCoverFallsBackToFirstImage(t *testing.T) {
	epubPath := createTestEPUBFile(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <manifest>
    <item id="page-image" href="images/page.jpg" media-type="image/jpeg"/>
  </manifest>
  <spine/>
</package>`,
		"images/page.jpg": "page-bytes",
	})

	extractor := NewEpubExtractor()
	cover, mediaType, err := extractor.GetCover(epubPath)
	require.NoError(t, err)
	assert.Equal(t, "image/jpeg", mediaType)
	assert.Equal(t, []byte("page-bytes"), cover)
}

func TestEpubExtractor_ParseAndLookupErrorPaths(t *testing.T) {
	extractor := NewEpubExtractor()

	_, err := extractor.GetMetadata("/non-existent/book.epub")
	require.Error(t, err)

	epubMissingContainer := createTestEPUBFile(t, map[string]string{
		"content.opf": `<package xmlns="http://www.idpf.org/2007/opf"><metadata/></package>`,
	})

	_, err = extractor.GetManifest(epubMissingContainer)
	require.Error(t, err)

	epubInvalidOPF := createTestEPUBFile(t, map[string]string{
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"content.opf": `<package><manifest><item></package`,
	})

	_, err = extractor.GetMetadata(epubInvalidOPF)
	require.Error(t, err)
	_, err = extractor.GetManifest(epubInvalidOPF)
	require.Error(t, err)
	_, err = extractor.GetSpine(epubInvalidOPF)
	require.Error(t, err)

	_, _, err = extractor.GetCover(epubInvalidOPF)
	require.Error(t, err)
}

func TestEpubExtractor_TocFallbackHelpers(t *testing.T) {
	nav := []byte(`<html><body><nav><ol><li><a href="chapter-1.xhtml"> Chapter 1 </a></li><li><a href='chapter-2.xhtml'></a></li></ol></nav>`) // malformed xml => fallback
	toc := parseNavToc(nav)
	require.Len(t, toc, 2)
	assert.Equal(t, "Chapter 1", toc[0].Label)
	assert.Equal(t, "chapter-1.xhtml", toc[0].Href)
	assert.Equal(t, "chapter-2.xhtml", toc[1].Label)
	assert.Equal(t, "chapter-2.xhtml", toc[1].Href)

	ncx := []byte(`<ncx><navMap><navPoint><navLabel><text>Start</text></navLabel><content src='index.xhtml'></navMap>`) // malformed xml => fallback
	ncxToc := parseNCXToc(ncx)
	require.Len(t, ncxToc, 1)
	assert.Equal(t, "Start", ncxToc[0].Label)
	assert.Equal(t, "index.xhtml", ncxToc[0].Href)

	assert.Equal(t, "chapter.xhtml", extractFirstAttributeValue(`<a class="x" href="chapter.xhtml">`, "href"))
	assert.Equal(t, "chapter.xhtml", extractFirstAttributeValue(`<a href='chapter.xhtml'>`, "href"))
	assert.Equal(t, "", extractFirstAttributeValue(`<a class="x">`, "href"))
}

func TestEpubExtractor_TocUtilityHelpers(t *testing.T) {
	assert.True(t, hasPropertyToken(" nav page-list ", "nav"))
	assert.False(t, hasPropertyToken("page-list", ""))

	assert.True(t, isLikelyNavDocument("OPS/nav.xhtml", "application/xhtml+xml"))
	assert.True(t, isLikelyNavDocument("OPS/toc.html", "text/html"))
	assert.False(t, isLikelyNavDocument("OPS/chapter.xhtml", "application/xml"))

	assert.Equal(t, "OPS/Text/ch1.xhtml", resolveOPFItemHref("OPS", "Text/ch1.xhtml#frag?query=1"))
	assert.Equal(t, "", resolveOPFItemHref("OPS", " "))

	assert.Equal(t, "OPS/Text/ch1.xhtml", normalizeArchivePath(` \\OPS\\Text\\ch1.xhtml `))
	assert.Equal(t, "", normalizeArchivePath("."))

	matches := findFilesBySuffix([]string{"OPS/nav.xhtml", "OPS/toc.ncx", "OPS/cover.jpg"}, "nav.xhtml", ".ncx")
	assert.ElementsMatch(t, []string{"OPS/nav.xhtml", "OPS/toc.ncx"}, matches)

	unique := uniqueTOCFileCandidates([]string{" OPS/nav.xhtml ", "ops/nav.xhtml", "OPS/toc.ncx", ""})
	assert.Equal(t, []string{"OPS/nav.xhtml", "OPS/toc.ncx"}, unique)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	zipPath := createTestEPUBFile(t, map[string]string{"META-INF/container.xml": "x"})
	archiver, err := NewZipArchiver(zipPath)
	require.NoError(t, err)
	defer archiver.Close()

	_, err = archiver.ListImages(ctx)
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled))
}
