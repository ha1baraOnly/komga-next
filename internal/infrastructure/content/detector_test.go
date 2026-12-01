package content

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type errorReader struct {
	err error
}

func (r errorReader) Read(_ []byte) (int, error) {
	return 0, r.err
}

func TestContentDetector_DetectFromReader(t *testing.T) {
	detector := NewContentDetector()

	contentType, err := detector.DetectFromReader(bytes.NewReader([]byte("%PDF-1.7\n")))
	require.NoError(t, err)
	assert.Equal(t, "application/pdf", contentType)

	contentType, err = detector.DetectFromReader(bytes.NewReader(nil))
	require.NoError(t, err)
	assert.Equal(t, "text/plain; charset=utf-8", contentType)

	_, err = detector.DetectFromReader(errorReader{err: errors.New("read failed")})
	require.EqualError(t, err, "read failed")
}

func TestContentDetector_FormatChecks(t *testing.T) {
	detector := NewContentDetector()

	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	assert.True(t, detector.IsImage(png))
	assert.False(t, detector.IsImage([]byte("%PDF-1.7")))

	assert.True(t, detector.IsPDF([]byte("%PDF-1.7")))
	assert.False(t, detector.IsPDF([]byte("%PDF")))

	zip := []byte{0x50, 0x4B, 0x03, 0x04, 0x14}
	assert.True(t, detector.IsZip(zip))
	assert.False(t, detector.IsZip([]byte{0x50, 0x4B, 0x03}))

	epubData := []byte{0x50, 0x4B, 0x03, 0x04}
	epubData = append(epubData, []byte("mimetypeapplication/epub+zip")...)
	epubData = append(epubData, bytes.Repeat([]byte{'x'}, 20)...)
	require.Greater(t, len(epubData), 38)
	require.Less(t, len(epubData), 100)
	require.NotPanics(t, func() {
		assert.True(t, detector.IsEpub(epubData))
	})

	assert.False(t, detector.IsEpub(zip))
	assert.False(t, detector.IsEpub(append([]byte{0x50, 0x4B, 0x03, 0x04}, bytes.Repeat([]byte{'a'}, 120)...)))

	rar := []byte{0x52, 0x61, 0x72, 0x21, 0x1A, 0x07, 0x00}
	assert.True(t, detector.IsRar(rar))
	assert.False(t, detector.IsRar([]byte{0x52, 0x61, 0x72}))

	sevenZ := []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C}
	assert.True(t, detector.Is7z(sevenZ))
	assert.False(t, detector.Is7z([]byte{0x37, 0x7A, 0xBC}))
}

func TestContentDetector_GetImageType(t *testing.T) {
	detector := NewContentDetector()

	tests := []struct {
		name     string
		data     []byte
		expected string
	}{
		{name: "jpeg", data: []byte{0xFF, 0xD8, 0, 0, 0, 0, 0, 0}, expected: "jpeg"},
		{name: "png", data: []byte{0x89, 'P', 'N', 'G', 0, 0, 0, 0}, expected: "png"},
		{name: "gif", data: []byte("GIF89a00"), expected: "gif"},
		{name: "webp", data: []byte("RIFF\x00\x00\x00\x00WEBP"), expected: "webp"},
		{name: "bmp", data: []byte{0x42, 0x4D, 0, 0, 0, 0, 0, 0}, expected: "bmp"},
		{name: "tiff", data: []byte{0x49, 0x49, 0x2A, 0x00, 0, 0, 0, 0}, expected: "tiff"},
		{name: "unknown", data: []byte("12345678"), expected: ""},
		{name: "short", data: []byte{0xFF, 0xD8}, expected: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, detector.GetImageType(tt.data))
		})
	}
}

func TestContentDetector_MimeMappings(t *testing.T) {
	tests := []struct {
		name     string
		ext      string
		expected string
	}{
		{name: "jpg", ext: ".JPG", expected: "image/jpeg"},
		{name: "jpeg", ext: "jpeg", expected: "image/jpeg"},
		{name: "png", ext: "png", expected: "image/png"},
		{name: "gif", ext: "gif", expected: "image/gif"},
		{name: "webp", ext: "webp", expected: "image/webp"},
		{name: "bmp", ext: "bmp", expected: "image/bmp"},
		{name: "tiff", ext: "tiff", expected: "image/tiff"},
		{name: "tif", ext: "tif", expected: "image/tiff"},
		{name: "svg", ext: "svg", expected: "image/svg+xml"},
		{name: "pdf", ext: "pdf", expected: "application/pdf"},
		{name: "epub", ext: "epub", expected: "application/epub+zip"},
		{name: "zip", ext: "zip", expected: "application/zip"},
		{name: "cbz", ext: "cbz", expected: "application/zip"},
		{name: "rar", ext: "rar", expected: "application/x-rar-compressed"},
		{name: "cbr", ext: "cbr", expected: "application/x-rar-compressed"},
		{name: "7z", ext: "7z", expected: "application/x-7z-compressed"},
		{name: "cb7", ext: "cb7", expected: "application/x-7z-compressed"},
		{name: "html", ext: "html", expected: "text/html"},
		{name: "htm", ext: "htm", expected: "text/html"},
		{name: "xhtml", ext: "xhtml", expected: "text/html"},
		{name: "xml", ext: "xml", expected: "application/xml"},
		{name: "json", ext: "json", expected: "application/json"},
		{name: "css", ext: "css", expected: "text/css"},
		{name: "js", ext: "js", expected: "application/javascript"},
		{name: "txt", ext: "txt", expected: "text/plain"},
		{name: "unknown", ext: "unknown", expected: "application/octet-stream"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, MimeTypeFromExtension(tt.ext))
		})
	}

	reverseTests := []struct {
		name     string
		mimeType string
		expected string
	}{
		{name: "image/jpeg", mimeType: "image/jpeg", expected: ".jpg"},
		{name: "image/png", mimeType: "image/png", expected: ".png"},
		{name: "image/gif", mimeType: "image/gif", expected: ".gif"},
		{name: "image/webp", mimeType: "image/webp", expected: ".webp"},
		{name: "image/bmp", mimeType: "image/bmp", expected: ".bmp"},
		{name: "image/tiff", mimeType: "image/tiff", expected: ".tiff"},
		{name: "image/svg+xml", mimeType: "image/svg+xml", expected: ".svg"},
		{name: "application/pdf", mimeType: "application/pdf", expected: ".pdf"},
		{name: "application/epub+zip", mimeType: "application/epub+zip", expected: ".epub"},
		{name: "application/zip", mimeType: "application/zip", expected: ".zip"},
		{name: "application/x-rar-compressed", mimeType: "application/x-rar-compressed", expected: ".rar"},
		{name: "application/x-7z-compressed", mimeType: "application/x-7z-compressed", expected: ".7z"},
		{name: "unknown", mimeType: "text/plain", expected: ""},
	}

	for _, tt := range reverseTests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, ExtensionFromMimeType(tt.mimeType))
		})
	}
}
