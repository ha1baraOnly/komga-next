package media

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBookAnalyzer_EpubSpineOrdersFilesAndDirectImages(t *testing.T) {
	first, second, cover := epubTestPNG(t, 1), epubTestPNG(t, 2), epubTestPNG(t, 3)
	book := createComicEpubFixture(t, "OPS/Package/content.opf", `
<item id="a" href="../Images/a%20one.png" media-type="image/png"/>
<item id="cover" href="../Images/cover.png" media-type="image/png"/>
<item id="b" href="../Images/b.png" media-type="image/png"/>`, `<itemref idref="b" linear="no"/><itemref idref="a"/><itemref idref="b"/>`, map[string][]byte{
		"OPS/Images/a one.png": first,
		"OPS/Images/b.png":     second,
		"OPS/Images/cover.png": cover,
	})
	for _, pooled := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "pooled"}[pooled], func(t *testing.T) {
			analyzer := epubTestAnalyzer(t, pooled)
			result := analyzeComicEpub(t, analyzer, book)
			assert.Equal(t, []string{"OPS/Images/b.png", "OPS/Images/a one.png", "OPS/Images/b.png"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
			assert.Equal(t, []string{"OPS/Images/cover.png"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubAsset))
			assertComicEpubBytes(t, analyzer, book, result, []string{"OPS/Images/b.png", "OPS/Images/a one.png", "OPS/Images/b.png"}, [][]byte{second, first, second})
		})
	}
}

func TestBookAnalyzer_EpubDivinaPositionsUseFixedLayout(t *testing.T) {
	picture := epubTestPNG(t, 24)
	// 让 XHTML wrapper 本身超过 1024 字节：若错误地按 reflowable 计算，
	// positions 会拆成多个位置；上游对 Divina EPUB 按 fixed-layout 每资源 1 个位置。
	wrapper := []byte(`<html><body data-padding="` + strings.Repeat("x", 2200) + `"><img src="../Images/page.png"/></body></html>`)
	book := createComicEpubFixture(t, "OPS/content.opf", `
<item id="page" href="Text/page.xhtml" media-type="application/xhtml+xml"/>
<item id="image" href="Images/page.png" media-type="image/png"/>`, `<itemref idref="page"/>`, map[string][]byte{
		"OPS/Text/page.xhtml": wrapper,
		"OPS/Images/page.png": picture,
	})

	result := analyzeComicEpub(t, NewBookAnalyzer(), book)
	require.True(t, result.EpubDivina)
	require.NotNil(t, result.Extension)
	assert.True(t, result.Extension.IsFixedLayout, "Divina EPUB 应按上游语义视为 fixed-layout")
	require.Len(t, result.Extension.Positions, 1, "fixed-layout positions 不按 wrapper 文件大小拆分")
	assert.Equal(t, "OPS/Text/page.xhtml", result.Extension.Positions[0].Href)
	require.NotNil(t, result.Extension.Positions[0].Locations)
	require.NotNil(t, result.Extension.Positions[0].Locations.TotalProgression)
	assert.Equal(t, 1.0, *result.Extension.Positions[0].Locations.TotalProgression)
}

func TestBookAnalyzer_EpubTextSpineOrderAndRepeatedCompressedCount(t *testing.T) {
	book := createComicEpubFixture(t, "OPS/content.opf", `<item id="a" href="a.xhtml" media-type="application/xhtml+xml"/><item id="b" href="b.xhtml" media-type="application/xhtml+xml"/><item id="cover" href="cover.png" media-type="image/png"/>`, `<itemref idref="b" linear="no"/><itemref idref="a"/><itemref idref="b"/>`, map[string][]byte{
		"OPS/a.xhtml":   []byte(`<html><body>` + strings.Repeat("A", 5000) + `</body></html>`),
		"OPS/b.xhtml":   []byte(`<html><body>` + strings.Repeat("B", 10000) + `</body></html>`),
		"OPS/cover.png": epubTestPNG(t, 26),
	})
	result := analyzeComicEpub(t, NewBookAnalyzer(), book)
	assert.False(t, result.EpubDivina)
	assert.Empty(t, result.Pages)
	assert.Equal(t, []string{"OPS/b.xhtml", "OPS/a.xhtml", "OPS/b.xhtml"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
	assert.Equal(t, compressedEpubPageCount(t, book, result.Files), result.PageCount)
	assert.Equal(t, 3, result.PageCount)
}

func TestBookAnalyzer_EpubWrapperImagesResolveAgainstEachPage(t *testing.T) {
	first, second := epubTestPNG(t, 4), epubTestPNG(t, 5)
	firstPage := []byte(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Long ignored title</title></head><body><img src="../../Images/one%20plus+%23%3F%2520.png?query=1#section"/><img src="../../Images/one%20plus+%23%3F%2520.png#other"/></body></html>`)
	secondPage := []byte(`<h:html xmlns:h="http://www.w3.org/1999/xhtml" xmlns:s="http://www.w3.org/2000/svg" xmlns:link="http://www.w3.org/1999/xlink"><h:body><s:svg><s:image link:href="../Images/two.png"/><s:image href="../Images/two.png"/></s:svg></h:body></h:html>`)
	book := createComicEpubFixture(t, "OPS/Package/content.opf", `
<item id="second" href="../Text/second.xhtml" media-type="application/xhtml+xml"/>
<item id="first-image" href="../Images/one%20plus+%23%3F%2520.png" media-type="image/png"/>
<item id="first" href="../Text/Deep/first.xhtml" media-type="application/xhtml+xml"/>
<item id="second-image" href="../Images/two.png" media-type="image/png"/>`, `<itemref idref="first"/><itemref idref="second" linear="no"/><itemref idref="first"/>`, map[string][]byte{
		"OPS/Text/Deep/first.xhtml":     firstPage,
		"OPS/Text/second.xhtml":         secondPage,
		"OPS/Images/one plus+#?%20.png": first,
		"OPS/Images/two.png":            second,
	})
	for _, pooled := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "pooled"}[pooled], func(t *testing.T) {
			analyzer := epubTestAnalyzer(t, pooled)
			result := analyzeComicEpub(t, analyzer, book)
			assert.Equal(t, []string{"OPS/Text/Deep/first.xhtml", "OPS/Text/second.xhtml", "OPS/Text/Deep/first.xhtml"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
			assertComicEpubBytes(t, analyzer, book, result, []string{"OPS/Images/one plus+#?%20.png", "OPS/Images/two.png", "OPS/Images/one plus+#?%20.png"}, [][]byte{first, second, first})
			content, _, err := analyzer.GetFileContent(book, result.Files[0].FileName)
			require.NoError(t, err)
			assert.Equal(t, "application/xhtml+xml", result.Files[0].MediaType)
			assert.Equal(t, firstPage, content)
		})
	}
}

func TestBookAnalyzer_EpubVisibleTextThreshold(t *testing.T) {
	cases := []struct {
		name      string
		text      string
		threshold int
		defaulted bool
		comic     bool
	}{
		{"default ASCII boundary", strings.Repeat("A", 15), 15, true, true},
		{"default ASCII overflow", strings.Repeat("A", 16), 15, true, false},
		{"CJK boundary", strings.Repeat("\u4e2d", 15), 15, false, true},
		{"CJK overflow", strings.Repeat("\u4e2d", 16), 15, false, false},
		{"UTF16 boundary", strings.Repeat("\U0001f600", 7) + "a", 15, false, true},
		{"UTF16 overflow", strings.Repeat("\U0001f600", 8), 15, false, false},
		{"zero whitespace", " \n\t &nbsp; ", 0, false, true},
		{"zero punctuation", "!", 0, false, false},
		{"decoded entity", "&amp;", 1, false, true},
		{"custom boundary", "a b", 3, false, true},
		{"custom overflow", "a bc", 3, false, false},
		{"normalized body", "<p> A \n B </p><p>C</p><script>" + strings.Repeat("ignored", 20) + "</script><style>" + strings.Repeat("ignored", 20) + "</style>", 5, false, true},
		{"normalized body overflow", "<p> A \n B </p><p>C</p>", 4, false, false},
		{"inline text", "<span>A</span><span>B</span>", 2, false, true},
		{"block separator", "<div>A</div><div>B</div>", 2, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			content := []byte(`<html><head><title>` + strings.Repeat("ignored", 20) + `</title></head><body>` + tc.text + `<img src="../Images/a.png"/></body></html>`)
			picture := epubTestPNG(t, 7)
			book := createComicEpubFixture(t, "OPS/content.opf", `<item id="p" href="Text/p.xhtml" media-type="application/xhtml+xml"/><item id="a" href="Images/a.png" media-type="image/png"/>`, `<itemref idref="p"/>`, map[string][]byte{"OPS/Text/p.xhtml": content, "OPS/Images/a.png": picture})
			analyzer := NewBookAnalyzer(WithEpubDivinaLetterCountThreshold(tc.threshold))
			if tc.defaulted {
				analyzer = NewBookAnalyzer()
			}
			result := analyzeComicEpub(t, analyzer, book)
			assert.Equal(t, tc.comic, result.EpubDivina)
			if tc.comic {
				assertComicEpubBytes(t, analyzer, book, result, []string{"OPS/Images/a.png"}, [][]byte{picture})
			} else {
				assert.Empty(t, result.Pages)
				assert.Equal(t, compressedEpubPageCount(t, book, result.Files), result.PageCount)
			}
		})
	}
}

func TestBookAnalyzer_EpubWrapperRejectsIncompleteComicSequence(t *testing.T) {
	for name, body := range map[string]string{
		"no image":              `<p/>`,
		"multiple images":       `<img src="../Images/a.png"/><img src="../Images/b.png"/>`,
		"missing plus valid":    `<img src="../Images/a.png"/><img src="../Images/missing.png"/>`,
		"undeclared":            `<img src="../Images/undeclared.png"/>`,
		"declared nonimage":     `<img src="../Images/nonimage.png"/>`,
		"wrong case":            `<img src="../images/a.png"/>`,
		"external HTTP":         `<img src="https://example.invalid/a.png"/>`,
		"external file":         `<img src="file:///a.png"/>`,
		"authority":             `<img src="//example.invalid/a.png"/>`,
		"archive escape":        `<img src="../../../a.png"/>`,
		"encoded escape":        `<img src="%2e%2e/%2e%2e/%2e%2e/a.png"/>`,
		"absolute":              `<img src="/OPS/Images/a.png"/>`,
		"malformed escape":      `<img src="../Images/%XX.png"/>`,
		"NUL":                   `<img src="../Images/a%00.png"/>`,
		"empty reference":       `<img src=""/>`,
		"fragment only":         `<img src="#image"/>`,
		"xml base":              `<div xml:base="../../"><img src="../Images/a.png"/></div>`,
		"html base":             `<base href="../../"/><img src="../Images/a.png"/>`,
		"responsive image":      `<img srcset="../Images/b.png 2x" src="../Images/a.png"/>`,
		"responsive attributes": `<img src="../Images/a.png" srcset="../Images/b.png 2x"/>`,
		"responsive picture":    `<picture><source srcset="../Images/b.png"/><img src="../Images/a.png"/></picture>`,
		"video plus image":      `<video src="movie.mp4"/><img src="../Images/a.png"/>`,
		"SVG conflicting hrefs": `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image href="../Images/a.png" xlink:href="../Images/b.png"/></svg>`,
		"malformed XML":         `<img src="../Images/a.png">`,
	} {
		t.Run(name, func(t *testing.T) {
			good := []byte(`<html><body><img src="../Images/a.png"/></body></html>`)
			bad := []byte(`<html><body>` + body + `</body></html>`)
			book := createComicEpubFixture(t, "OPS/content.opf", `
<item id="good" href="Text/good.xhtml" media-type="application/xhtml+xml"/>
<item id="bad" href="Text/bad.xhtml" media-type="application/xhtml+xml"/>
<item id="a" href="Images/a.png" media-type="image/png"/>
<item id="b" href="Images/b.png" media-type="image/png"/>
<item id="nonimage" href="Images/nonimage.png" media-type="text/plain"/>`, `<itemref idref="good"/><itemref idref="bad"/>`, map[string][]byte{
				"OPS/Text/good.xhtml": good, "OPS/Text/bad.xhtml": bad,
				"OPS/Images/a.png": epubTestPNG(t, 8), "OPS/Images/b.png": epubTestPNG(t, 9),
				"OPS/Images/nonimage.png": []byte("plain"), "OPS/Images/undeclared.png": epubTestPNG(t, 10),
			})
			result := analyzeComicEpub(t, NewBookAnalyzer(), book)
			assert.False(t, result.EpubDivina)
			assert.Empty(t, result.Pages)
			assert.Equal(t, []string{"OPS/Text/good.xhtml", "OPS/Text/bad.xhtml"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
			assert.Equal(t, compressedEpubPageCount(t, book, result.Files), result.PageCount)
		})
	}
}

func TestBookAnalyzer_EpubInvalidSpineCannotFallbackToAssets(t *testing.T) {
	cases := []struct{ name, manifest, spine string }{
		{"unknown ID", `<item id="a" href="a.png" media-type="image/png"/>`, `<itemref idref="unknown"/>`},
		{"empty ID", `<item id="a" href="a.png" media-type="image/png"/>`, `<itemref/>`},
		{"missing page", `<item id="a" href="a.png" media-type="image/png"/><item id="missing" href="missing.png" media-type="image/png"/>`, `<itemref idref="a"/><itemref idref="missing"/>`},
		{"unsafe page", `<item id="a" href="a.png" media-type="image/png"/><item id="missing" href="../../a.png" media-type="image/png"/>`, `<itemref idref="a"/><itemref idref="missing"/>`},
		{"duplicate ID", `<item id="a" href="a.png" media-type="image/png"/><item id="a" href="b.png" media-type="image/png"/>`, `<itemref idref="a"/>`},
		{"conflicting MIME", `<item id="a" href="a.png" media-type="image/png"/><item id="other" href="a.png" media-type="text/plain"/>`, `<itemref idref="a"/>`},
		{"missing asset", `<item id="a" href="a.png" media-type="image/png"/><item id="other" href="missing.css" media-type="text/css"/>`, `<itemref idref="a"/>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			book := createComicEpubFixture(t, "OPS/content.opf", tc.manifest, tc.spine, map[string][]byte{"OPS/a.png": epubTestPNG(t, 11), "OPS/b.png": epubTestPNG(t, 12)})
			result, err := NewBookAnalyzer().Analyze(context.Background(), book)
			require.NoError(t, err)
			require.NotNil(t, result)
			assert.False(t, result.EpubDivina)
			assert.Empty(t, result.Pages)
			for _, file := range result.Files {
				assert.NotContains(t, file.FileName, "missing")
			}
		})
	}
}

func TestBookAnalyzer_EpubStandaloneSVG(t *testing.T) {
	for _, reference := range []string{`href`, `xlink:href`} {
		t.Run(reference, func(t *testing.T) {
			picture := epubTestPNG(t, 13)
			svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image ` + reference + `="../Images/a.png"/></svg>`)
			book := createComicEpubFixture(t, "OPS/content.opf", `<item id="s" href="Text/page.svg" media-type="image/svg+xml"/><item id="a" href="Images/a.png" media-type="image/png"/>`, `<itemref idref="s"/>`, map[string][]byte{"OPS/Text/page.svg": svg, "OPS/Images/a.png": picture})
			analyzer := NewBookAnalyzer()
			result := analyzeComicEpub(t, analyzer, book)
			assert.Equal(t, []string{"OPS/Text/page.svg"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
			assertComicEpubBytes(t, analyzer, book, result, []string{"OPS/Images/a.png"}, [][]byte{picture})
		})
	}
	vector := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><defs><linearGradient id="g"><stop offset="0" stop-color="red"/></linearGradient></defs><style>.p {fill:url(#g)}</style><rect class="p" width="10" height="20"/></svg>`)
	book := createComicEpubFixture(t, "OPS/content.opf", `<item id="s" href="page.svg" media-type="image/svg+xml"/>`, `<itemref idref="s"/>`, map[string][]byte{"OPS/page.svg": vector})
	analyzer := NewBookAnalyzer()
	result := analyzeComicEpub(t, analyzer, book)
	assertComicEpubBytes(t, analyzer, book, result, []string{"OPS/page.svg"}, [][]byte{vector})
	assert.Equal(t, "image/svg+xml", result.Pages[0].MediaType)
	for name, content := range map[string]string{
		"two images":        `<image href="Images/a.png"/><image href="Images/b.png"/>`,
		"vector overlay":    `<image href="Images/a.png"/><rect width="5" height="5"/>`,
		"external use":      `<use href="remote.svg#part"/>`,
		"external CSS":      `<style>rect {fill:url(remote.svg#part)}</style><rect/>`,
		"CSS import":        `<style>@import "remote.css";</style><rect/>`,
		"stylesheet PI":     `<?xml-stylesheet href="remote.css"?><rect/>`,
		"foreign object":    `<foreignObject><html/></foreignObject>`,
		"nested dependency": `<image href="other.svg"/>`,
	} {
		t.Run(name, func(t *testing.T) {
			book := createComicEpubFixture(t, "OPS/content.opf", `<item id="s" href="page.svg" media-type="image/svg+xml"/><item id="a" href="Images/a.png" media-type="image/png"/><item id="b" href="Images/b.png" media-type="image/png"/><item id="other" href="other.svg" media-type="image/svg+xml"/>`, `<itemref idref="s"/>`, map[string][]byte{
				"OPS/page.svg":     []byte(`<svg xmlns="http://www.w3.org/2000/svg">` + content + `</svg>`),
				"OPS/other.svg":    []byte(`<svg xmlns="http://www.w3.org/2000/svg"><image href="Images/a.png"/></svg>`),
				"OPS/Images/a.png": epubTestPNG(t, 14), "OPS/Images/b.png": epubTestPNG(t, 15),
			})
			result := analyzeComicEpub(t, NewBookAnalyzer(), book)
			assert.False(t, result.EpubDivina)
			assert.Empty(t, result.Pages)
			assert.Equal(t, []string{"OPS/page.svg"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
		})
	}
}

func TestBookAnalyzer_EpubEmptySpineFallback(t *testing.T) {
	for _, withSpine := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "empty"}[withSpine], func(t *testing.T) {
			first, second := epubTestPNG(t, 16), epubTestPNG(t, 17)
			entries := comicEpubFixtureEntries("OPS/content.opf", `<item id="b" href="b.png" media-type="image/png"/><item id="a" href="a.png" media-type="image/png"/>`, "", map[string][]byte{"OPS/a.png": first, "OPS/b.png": second})
			if !withSpine {
				entries[2].data = bytes.ReplaceAll(entries[2].data, []byte("<spine></spine>"), nil)
			}
			book := writeComicEpubEntries(t, entries)
			analyzer := NewBookAnalyzer()
			result := analyzeComicEpub(t, analyzer, book)
			assertComicEpubBytes(t, analyzer, book, result, []string{"OPS/b.png", "OPS/a.png"}, [][]byte{second, first})
		})
	}
	book := createComicEpubFixture(t, "OPS/content.opf", `<item id="p" href="p.xhtml" media-type="application/xhtml+xml"/><item id="a" href="a.png" media-type="image/png"/>`, "", map[string][]byte{"OPS/p.xhtml": []byte(`<html><body>` + strings.Repeat("text ", 1000) + `</body></html>`), "OPS/a.png": epubTestPNG(t, 18)})
	result := analyzeComicEpub(t, NewBookAnalyzer(), book)
	assert.False(t, result.EpubDivina)
	assert.Equal(t, []string{"OPS/p.xhtml"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
	assert.Equal(t, compressedEpubPageCount(t, book, result.Files), result.PageCount)
}

func TestBookAnalyzer_EpubDocumentBoundsAndCancellation(t *testing.T) {
	for name, body := range map[string]string{
		"byte cap":      strings.Repeat(" ", archive.EpubMaxXMLBytes) + `<img src="../Images/a.png"/>`,
		"depth cap":     strings.Repeat("<div>", archive.EpubMaxXMLDepth) + `<img src="../Images/a.png"/>` + strings.Repeat("</div>", archive.EpubMaxXMLDepth),
		"reference cap": strings.Repeat(`<img src="../Images/a.png"/>`, epubMaxPageImageReferences+1),
	} {
		t.Run(name, func(t *testing.T) {
			book := createComicEpubFixture(t, "OPS/content.opf", `<item id="p" href="Text/p.xhtml" media-type="application/xhtml+xml"/><item id="a" href="Images/a.png" media-type="image/png"/>`, `<itemref idref="p"/>`, map[string][]byte{"OPS/Text/p.xhtml": []byte(`<html><body>` + body + `</body></html>`), "OPS/Images/a.png": epubTestPNG(t, 19)})
			result := analyzeComicEpub(t, NewBookAnalyzer(), book)
			assert.False(t, result.EpubDivina)
			assert.Empty(t, result.Pages)
			assert.Equal(t, []string{"OPS/Text/p.xhtml"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
			assert.Equal(t, compressedEpubPageCount(t, book, result.Files), result.PageCount)
			assert.Contains(t, result.Comment, "document limits")
		})
	}
	book := createComicEpubFixture(t, "OPS/content.opf", `<item id="a" href="a.png" media-type="image/png"/>`, `<itemref idref="a"/>`, map[string][]byte{"OPS/a.png": epubTestPNG(t, 20)})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := NewBookAnalyzer().Analyze(ctx, book)
	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, result)
	_, err = NewBookAnalyzer(WithEpubDivinaLetterCountThreshold(-1)).Analyze(context.Background(), book)
	require.ErrorContains(t, err, "nonnegative")
}

func TestBookAnalyzer_EpubAcceptsDocumentDepthAndReferenceBoundaries(t *testing.T) {
	for name, body := range map[string]string{
		"depth boundary":     strings.Repeat("<div>", archive.EpubMaxXMLDepth-3) + `<img src="../Images/a.png"/>` + strings.Repeat("</div>", archive.EpubMaxXMLDepth-3),
		"reference boundary": strings.Repeat(`<img src="../Images/a.png"/>`, epubMaxPageImageReferences),
	} {
		t.Run(name, func(t *testing.T) {
			picture := epubTestPNG(t, 23)
			book := createComicEpubFixture(t, "OPS/content.opf", `<item id="p" href="Text/p.xhtml" media-type="application/xhtml+xml"/><item id="a" href="Images/a.png" media-type="image/png"/>`, `<itemref idref="p"/>`, map[string][]byte{"OPS/Text/p.xhtml": []byte(`<html><body>` + body + `</body></html>`), "OPS/Images/a.png": picture})
			analyzer := NewBookAnalyzer()
			result := analyzeComicEpub(t, analyzer, book)
			assertComicEpubBytes(t, analyzer, book, result, []string{"OPS/Images/a.png"}, [][]byte{picture})
		})
	}
}

func TestBookAnalyzer_EpubBrokenPackageRetainsResourcesWithoutComicFallback(t *testing.T) {
	for name, replace := range map[string]func([]epubZipEntry){
		"malformed OPF": func(entries []epubZipEntry) { entries[2].data = append(entries[2].data, []byte(`<broken>`)...) },
		"OPF byte cap": func(entries []epubZipEntry) {
			entries[2].data = append(entries[2].data, bytes.Repeat([]byte(" "), archive.EpubMaxXMLBytes)...)
		},
		"OPF reference cap": func(entries []epubZipEntry) {
			entries[2].data = []byte(`<package><manifest>` + strings.Repeat(`<item id="a" href="Images/a.png" media-type="image/png"/>`, archive.EpubMaxReferences+1) + `</manifest><spine><itemref idref="p"/></spine></package>`)
		},
		"container byte cap": func(entries []epubZipEntry) {
			entries[1].data = append(entries[1].data, bytes.Repeat([]byte(" "), archive.EpubMaxXMLBytes)...)
		},
		"package base": func(entries []epubZipEntry) {
			entries[2].data = bytes.Replace(entries[2].data, []byte(`<manifest>`), []byte(`<manifest xml:base="../">`), 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			entries := comicEpubFixtureEntries("OPS/content.opf", `<item id="p" href="Text/p.xhtml" media-type="application/xhtml+xml"/><item id="a" href="Images/a.png" media-type="image/png"/>`, `<itemref idref="p"/>`, map[string][]byte{"OPS/Text/p.xhtml": []byte(`<html><body><img src="../Images/a.png"/></body></html>`), "OPS/Images/a.png": epubTestPNG(t, 24)})
			replace(entries)
			book := writeComicEpubEntries(t, entries)
			result := analyzeComicEpub(t, NewBookAnalyzer(), book)
			assert.False(t, result.EpubDivina)
			assert.Empty(t, result.Pages)
			assert.Equal(t, []string{"OPS/Text/p.xhtml"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
			assert.Equal(t, compressedEpubPageCount(t, book, result.Files), result.PageCount)
			assert.Contains(t, result.Comment, "package could not be parsed")
		})
	}
}

func TestBookAnalyzer_EpubFallbackDoesNotDropDeclaredText(t *testing.T) {
	book := createComicEpubFixture(t, "OPS/content.opf", `<item id="a" href="a.png" media-type="image/png"/><item id="text" href="notes.txt" media-type="text/plain"/>`, "", map[string][]byte{"OPS/a.png": epubTestPNG(t, 25), "OPS/notes.txt": []byte("readable text")})
	result, err := NewBookAnalyzer().Analyze(context.Background(), book)
	require.NoError(t, err)
	assert.Equal(t, model.MediaStatusError, result.Status)
	assert.False(t, result.EpubDivina)
	assert.Empty(t, result.Pages)
	assert.Equal(t, []string{"OPS/a.png", "OPS/notes.txt"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubAsset))
}

func TestBookAnalyzer_EpubRejectsCanonicalEntryAliases(t *testing.T) {
	for name, alias := range map[string]string{"dot": "OPS/./a.png", "parent": "OPS/Images/../a.png", "duplicate": "OPS/a.png"} {
		t.Run(name, func(t *testing.T) {
			entries := comicEpubFixtureEntries("OPS/content.opf", `<item id="a" href="a.png" media-type="image/png"/><item id="p" href="p.xhtml" media-type="application/xhtml+xml"/>`, `<itemref idref="p"/><itemref idref="a"/>`, map[string][]byte{"OPS/a.png": epubTestPNG(t, 21), "OPS/p.xhtml": []byte(`<html><body>ordinary text</body></html>`)})
			book := writeComicEpubEntries(t, entries, epubZipEntry{name: alias, data: epubTestPNG(t, 22)})
			result := analyzeComicEpub(t, NewBookAnalyzer(), book)
			assert.False(t, result.EpubDivina)
			assert.Empty(t, result.Pages)
			assert.Equal(t, []string{"OPS/p.xhtml"}, epubFileNames(result.Files, model.MediaFileSubTypeEpubPage))
		})
	}
}

type epubZipEntry struct {
	name string
	data []byte
}

func BenchmarkEpubImageDocument(b *testing.B) {
	for _, tc := range []struct {
		name string
		size int
	}{{"128KiB", 128 << 10}, {"1MiB", 1 << 20}, {"4MiB", archive.EpubMaxXMLBytes}} {
		b.Run(tc.name, func(b *testing.B) {
			prefix, suffix := `<html><body>`, `<img src="a.png"/></body></html>`
			content := []byte(prefix + strings.Repeat(" ", tc.size-len(prefix)-len(suffix)) + suffix)
			book := writeComicEpubEntries(b, []epubZipEntry{{name: "page.xhtml", data: content}})
			reader, err := zip.OpenReader(book)
			require.NoError(b, err)
			b.Cleanup(func() { require.NoError(b, reader.Close()) })
			b.SetBytes(int64(tc.size))
			b.ReportAllocs()
			for b.Loop() {
				_, err := inspectEpubImageDocument(context.Background(), reader.File[0], false, 0)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func createComicEpubFixture(t *testing.T, opf, manifest, spine string, contents map[string][]byte) string {
	t.Helper()
	return writeComicEpubEntries(t, comicEpubFixtureEntries(opf, manifest, spine, contents))
}

func comicEpubFixtureEntries(opf, manifest, spine string, contents map[string][]byte) []epubZipEntry {
	entries := []epubZipEntry{
		{"mimetype", []byte("application/epub+zip")},
		{"META-INF/container.xml", []byte(`<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="` + opf + `"/></rootfiles></container>`)},
		{opf, []byte(`<package xmlns="http://www.idpf.org/2007/opf"><manifest>` + manifest + `</manifest><spine>` + spine + `</spine></package>`)},
	}
	for name, data := range contents {
		entries = append(entries, epubZipEntry{name, data})
	}
	return entries
}

func writeComicEpubEntries(t testing.TB, entries []epubZipEntry, extra ...epubZipEntry) string {
	t.Helper()
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, entry := range append(entries, extra...) {
		stream, err := writer.Create(entry.name)
		require.NoError(t, err)
		_, err = stream.Write(entry.data)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	book := filepath.Join(t.TempDir(), "comic.epub")
	require.NoError(t, os.WriteFile(book, output.Bytes(), 0o600))
	return book
}

func epubTestPNG(t *testing.T, value uint8) []byte {
	t.Helper()
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	picture.SetNRGBA(0, 0, color.NRGBA{R: value, G: 100, B: 200, A: 255})
	var output bytes.Buffer
	require.NoError(t, png.Encode(&output, picture))
	return output.Bytes()
}

func epubTestAnalyzer(t *testing.T, pooled bool) *BookAnalyzer {
	t.Helper()
	if !pooled {
		return NewBookAnalyzer()
	}
	pool := archive.NewArchiverPool(time.Minute)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	return NewBookAnalyzerWithPool(pool)
}

func analyzeComicEpub(t *testing.T, analyzer *BookAnalyzer, book string) *AnalysisResult {
	t.Helper()
	result, err := analyzer.Analyze(context.Background(), book)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, model.MediaStatusReady, result.Status)
	return result
}

func epubFileNames(files []model.MediaFile, subtype string) []string {
	var names []string
	for _, file := range files {
		if file.SubType == subtype {
			names = append(names, file.FileName)
		}
	}
	return names
}

func assertComicEpubBytes(t *testing.T, analyzer *BookAnalyzer, book string, result *AnalysisResult, names []string, expected [][]byte) {
	t.Helper()
	require.True(t, result.EpubDivina)
	require.Equal(t, len(expected), result.PageCount)
	require.Len(t, result.Pages, len(expected))
	for i, page := range result.Pages {
		assert.Equal(t, names[i], page.FileName)
		assert.Equal(t, int64(len(expected[i])), page.FileSize)
		require.Positive(t, page.FileSize)
		content, mime, err := analyzer.GetPageContent(context.Background(), book, i, result.Pages)
		require.NoError(t, err)
		assert.Equal(t, page.MediaType, mime)
		assert.Equal(t, expected[i], content)
		stream, streamMime, err := analyzer.GetPageStream(context.Background(), book, i, result.Pages)
		require.NoError(t, err)
		streamContent, readErr := io.ReadAll(stream)
		closeErr := stream.Close()
		require.NoError(t, readErr)
		require.NoError(t, closeErr)
		assert.Equal(t, page.MediaType, streamMime)
		assert.Equal(t, expected[i], streamContent)
	}
}

func compressedEpubPageCount(t *testing.T, book string, files []model.MediaFile) int {
	t.Helper()
	reader, err := zip.OpenReader(book)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reader.Close()) })
	compressed := make(map[string]uint64)
	for _, entry := range reader.File {
		compressed[entry.Name] = entry.CompressedSize64
	}
	count := 0
	for _, file := range files {
		if file.SubType == model.MediaFileSubTypeEpubPage {
			count += int(math.Ceil(float64(compressed[file.FileName]) / 1024.0))
		}
	}
	return count
}
