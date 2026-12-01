package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveEpubReference(t *testing.T) {
	for _, tc := range []struct{ base, reference, expected string }{
		{"OPS/Package/content.opf", "../Images/a.png", "OPS/Images/a.png"},
		{"OPS/Text/Deep/page.xhtml", "../../Images/a.png", "OPS/Images/a.png"},
		{"OPS/content.opf", "Images/a%20+%23%3F%2520.png?query=1#fragment", "OPS/Images/a +#?%20.png"},
		{"content.opf", "./Images/a.png", "Images/a.png"},
		{"OPS/content.opf", "../a.png", "a.png"},
	} {
		t.Run(tc.reference, func(t *testing.T) {
			resolved, err := ResolveEpubReference(tc.base, tc.reference)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, resolved)
		})
	}
	for _, reference := range []string{"", "#part", "?q=1", "../../a.png", "%2e%2e/%2e%2e/a.png", "https://example.invalid/a.png", "file:///a.png", "//example.invalid/a.png", "/a.png", "a%XX.png", "a%00.png", `a\b.png`, "data:image/png;base64,AAAA"} {
		t.Run(reference, func(t *testing.T) {
			_, err := ResolveEpubReference("OPS/content.opf", reference)
			require.ErrorIs(t, err, ErrEpubInvalidReference)
		})
	}
}

func TestEpubExtractor_ParentRelativeAndEscapedManifestReadsActualCover(t *testing.T) {
	book := createTestEPUBFile(t, map[string]string{
		"META-INF/container.xml":  `<container><rootfiles><rootfile full-path="OPS/Package/content.opf"/></rootfiles></container>`,
		"OPS/Package/content.opf": `<package><manifest><item id="cover" href="../Images/a%20+%23%3F%2520.png?x=1#part" media-type="image/png"/></manifest><spine/></package>`,
		"OPS/Images/a +#?%20.png": "original-image-bytes",
	})
	extractor := NewEpubExtractor()
	manifest, err := extractor.GetManifest(book)
	require.NoError(t, err)
	require.Len(t, manifest, 1)
	assert.Equal(t, "OPS/Images/a +#?%20.png", manifest[0].Href)
	content, mime, err := extractor.GetCover(book)
	require.NoError(t, err)
	assert.Equal(t, "image/png", mime)
	assert.Equal(t, []byte("original-image-bytes"), content)
}

func TestInspectEpubXMLClosesEachStreamAndHonorsCancellation(t *testing.T) {
	reader, entry := createInspectableEpubXML(t, `<html><body><img src="a.png"/></body></html>`)
	opens, closes := 0, 0
	reader.RegisterDecompressor(99, func(source io.Reader) io.ReadCloser {
		opens++
		return epubXMLCloseSpy{Reader: source, close: func() { closes++ }}
	})
	for range 3 {
		require.NoError(t, InspectEpubXML(context.Background(), entry, nil))
		assert.Equal(t, opens, closes)
	}
	ctx, cancel := context.WithCancel(context.Background())
	err := InspectEpubXML(ctx, entry, func(token xml.Token) error {
		if _, ok := token.(xml.StartElement); ok {
			cancel()
		}
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 4, opens)
	assert.Equal(t, opens, closes)
	_, err = ReadEpubPackage(ctx, nil)
	require.ErrorIs(t, err, context.Canceled)
}

func TestInspectEpubXMLBoundsActualBytesDepthAndReferences(t *testing.T) {
	for name, content := range map[string]string{
		"bytes":      `<html>` + strings.Repeat(" ", EpubMaxXMLBytes) + `</html>`,
		"depth":      strings.Repeat(`<div>`, EpubMaxXMLDepth+1) + strings.Repeat(`</div>`, EpubMaxXMLDepth+1),
		"references": `<html>` + strings.Repeat(`<img src="a.png"/>`, EpubMaxReferences+1) + `</html>`,
	} {
		t.Run(name, func(t *testing.T) {
			_, entry := createInspectableEpubXML(t, content)
			require.ErrorIs(t, InspectEpubXML(context.Background(), entry, nil), ErrEpubXMLLimit)
			if name == "bytes" {
				// ZIP checksum validation can reject a misleading size before the cap fires.
				entry.UncompressedSize64 = EpubMaxXMLBytes
				require.Error(t, InspectEpubXML(context.Background(), entry, nil))
			}
		})
	}
	_, exact := createInspectableEpubXML(t, `<html>`+strings.Repeat(" ", EpubMaxXMLBytes-len(`<html></html>`))+`</html>`)
	require.NoError(t, InspectEpubXML(context.Background(), exact, nil))
	for _, malformed := range []string{"", `<html/><html/>`, `<html/>outside`, `<html><body></html>`} {
		_, entry := createInspectableEpubXML(t, malformed)
		require.Error(t, InspectEpubXML(context.Background(), entry, nil))
	}
}

type epubXMLCloseSpy struct {
	io.Reader
	close func()
}

func (r epubXMLCloseSpy) Close() error {
	r.close()
	return nil
}

type epubXMLWriter struct{ io.Writer }

func (epubXMLWriter) Close() error { return nil }

func createInspectableEpubXML(t *testing.T, content string) (*zip.Reader, *zip.File) {
	t.Helper()
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	writer.RegisterCompressor(99, func(target io.Writer) (io.WriteCloser, error) { return epubXMLWriter{target}, nil })
	stream, err := writer.CreateHeader(&zip.FileHeader{Name: "document.xml", Method: 99})
	require.NoError(t, err)
	_, err = io.WriteString(stream, content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	reader, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	require.NoError(t, err)
	reader.RegisterDecompressor(99, func(source io.Reader) io.ReadCloser { return io.NopCloser(source) })
	return reader, reader.File[0]
}
