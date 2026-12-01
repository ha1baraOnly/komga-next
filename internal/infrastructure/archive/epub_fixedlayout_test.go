package archive

import (
	"archive/zip"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildFixedLayoutTestPackage(t *testing.T, metadataXML string) *EpubPackage {
	t.Helper()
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
  <metadata>` + metadataXML + `</metadata>
  <manifest>
    <item id="chapter-1" href="Text/ch1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="chapter-1"/>
  </spine>
</package>`,
		"OPS/Text/ch1.xhtml": "<html><body>c1</body></html>",
	})

	// 与生产路径一致：先索引 zip entries，再解析 package
	reader, err := zip.OpenReader(epubPath)
	require.NoError(t, err)
	defer reader.Close()
	entries := make(map[string]*zip.File, len(reader.File))
	for _, f := range reader.File {
		entries[f.Name] = f
	}
	pkg, err := ReadEpubPackage(context.Background(), entries)
	require.NoError(t, err)
	return pkg
}

func TestReadEpubPackage_FixedLayoutRenditionMeta(t *testing.T) {
	pkg := buildFixedLayoutTestPackage(t, `
    <title>x</title>
    <meta property="rendition:layout">pre-paginated</meta>`)
	assert.True(t, pkg.FixedLayout, "rendition:layout=pre-paginated 应判定为 fixed-layout")
}

func TestReadEpubPackage_FixedLayoutLegacyMeta(t *testing.T) {
	pkg := buildFixedLayoutTestPackage(t, `
    <title>x</title>
    <meta name="fixed-layout" content="true"/>`)
	assert.True(t, pkg.FixedLayout, "fixed-layout=true 应判定为 fixed-layout")
}

func TestReadEpubPackage_ReflowableByDefault(t *testing.T) {
	pkg := buildFixedLayoutTestPackage(t, `
    <title>x</title>
    <meta property="rendition:layout">reflowable</meta>`)
	assert.False(t, pkg.FixedLayout)

	pkg = buildFixedLayoutTestPackage(t, `
    <title>x</title>`)
	assert.False(t, pkg.FixedLayout, "无 meta 时默认为 reflowable")
}
