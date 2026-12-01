package archive

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEpubExtractor_GetToc_UsesManifestNavPropertyWithCustomNavFileName(t *testing.T) {
	epubPath := createTestEPUBFile(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"OEBPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <manifest>
    <item id="toc-nav" href="Text/toc-main.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="chapter1" href="Text/chapter-1.xhtml" media-type="application/xhtml+xml"/>
    <item id="chapter2" href="Text/chapter-2.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="chapter1"/>
    <itemref idref="chapter2"/>
  </spine>
</package>`,
		"OEBPS/Text/toc-main.xhtml": `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
  <body>
    <nav epub:type="toc">
      <ol>
        <li><a href="chapter-1.xhtml#s1">Chapter 1</a></li>
        <li>
          <span>Part 2</span>
          <ol>
            <li><a href="chapter-2.xhtml">Chapter 2</a></li>
          </ol>
        </li>
      </ol>
    </nav>
  </body>
</html>`,
		"OEBPS/Text/chapter-1.xhtml": "<html><body id='s1'>chapter 1</body></html>",
		"OEBPS/Text/chapter-2.xhtml": "<html><body>chapter 2</body></html>",
	})

	extractor := NewEpubExtractor()
	toc, err := extractor.GetToc(epubPath)
	require.NoError(t, err)
	require.Len(t, toc, 2)

	assert.Equal(t, "Chapter 1", toc[0].Label)
	assert.Equal(t, "chapter-1.xhtml#s1", toc[0].Href)

	assert.Equal(t, "Part 2", toc[1].Label)
	require.Len(t, toc[1].Children, 1)
	assert.Equal(t, "Chapter 2", toc[1].Children[0].Label)
	assert.Equal(t, "chapter-2.xhtml", toc[1].Children[0].Href)
}

func TestEpubExtractor_GetToc_ParsesNestedNCXNavPoints(t *testing.T) {
	epubPath := createTestEPUBFile(t, map[string]string{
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
    <item id="ch1" href="Text/ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="Text/ch2.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
  </spine>
</package>`,
		"toc.ncx": `<?xml version="1.0" encoding="utf-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
    <navPoint id="p1" playOrder="1">
      <navLabel><text>Part 1</text></navLabel>
      <content src="Text/ch1.xhtml#s1"/>
      <navPoint id="p1-1" playOrder="2">
        <navLabel><text>Part 1.1</text></navLabel>
        <content src="Text/ch2.xhtml"/>
      </navPoint>
    </navPoint>
  </navMap>
</ncx>`,
		"Text/ch1.xhtml": "<html><body id='s1'>chapter 1</body></html>",
		"Text/ch2.xhtml": "<html><body>chapter 2</body></html>",
	})

	extractor := NewEpubExtractor()
	toc, err := extractor.GetToc(epubPath)
	require.NoError(t, err)
	require.Len(t, toc, 1)

	assert.Equal(t, "Part 1", toc[0].Label)
	assert.Equal(t, "Text/ch1.xhtml#s1", toc[0].Href)
	require.Len(t, toc[0].Children, 1)
	assert.Equal(t, "Part 1.1", toc[0].Children[0].Label)
	assert.Equal(t, "Text/ch2.xhtml", toc[0].Children[0].Href)
}

func createTestEPUBFile(t *testing.T, entries map[string]string) string {
	t.Helper()

	epubPath := filepath.Join(t.TempDir(), "test.epub")
	files := make(map[string][]byte, len(entries))
	for name, content := range entries {
		files[name] = []byte(content)
	}
	require.NoError(t, CreateZip(epubPath, files))
	return epubPath
}
