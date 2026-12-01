package content

import (
	"io"
	"net/http"
	"strings"
)

type imageTypeMatcher struct {
	imageType string
	match     func(data []byte) bool
}

var imageTypeMatchers = []imageTypeMatcher{
	{imageType: "jpeg", match: isJPEGImage},
	{imageType: "png", match: isPNGImage},
	{imageType: "gif", match: isGIFImage},
	{imageType: "webp", match: isWEBPImage},
	{imageType: "bmp", match: isBMPImage},
	{imageType: "tiff", match: isTIFFImage},
}

var extensionToMimeType = map[string]string{
	"jpg":   "image/jpeg",
	"jpeg":  "image/jpeg",
	"png":   "image/png",
	"gif":   "image/gif",
	"webp":  "image/webp",
	"bmp":   "image/bmp",
	"tiff":  "image/tiff",
	"tif":   "image/tiff",
	"svg":   "image/svg+xml",
	"pdf":   "application/pdf",
	"epub":  "application/epub+zip",
	"zip":   "application/zip",
	"cbz":   "application/zip",
	"rar":   "application/x-rar-compressed",
	"cbr":   "application/x-rar-compressed",
	"7z":    "application/x-7z-compressed",
	"cb7":   "application/x-7z-compressed",
	"html":  "text/html",
	"htm":   "text/html",
	"xhtml": "text/html",
	"xml":   "application/xml",
	"json":  "application/json",
	"css":   "text/css",
	"js":    "application/javascript",
	"txt":   "text/plain",
}

// ContentDetector 内容类型检测器
type ContentDetector struct{}

// NewContentDetector 创建内容类型检测器
func NewContentDetector() *ContentDetector {
	return &ContentDetector{}
}

// Detect 检测内容类型
func (d *ContentDetector) Detect(data []byte) string {
	return http.DetectContentType(data)
}

// DetectFromReader 从 Reader 检测内容类型
func (d *ContentDetector) DetectFromReader(r io.Reader) (string, error) {
	// 读取前 512 字节用于检测
	buf := make([]byte, 512)
	n, err := r.Read(buf)
	if err != nil && err != io.EOF {
		return "", err
	}

	return http.DetectContentType(buf[:n]), nil
}

// IsImage 检查是否为图片
func (d *ContentDetector) IsImage(data []byte) bool {
	contentType := d.Detect(data)
	return strings.HasPrefix(contentType, "image/")
}

// IsPDF 检查是否为 PDF
func (d *ContentDetector) IsPDF(data []byte) bool {
	if len(data) < 5 {
		return false
	}
	return string(data[:5]) == "%PDF-"
}

// IsZip 检查是否为 ZIP
func (d *ContentDetector) IsZip(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	return data[0] == 0x50 && data[1] == 0x4B && data[2] == 0x03 && data[3] == 0x04
}

// IsEpub 检查是否为 EPUB
func (d *ContentDetector) IsEpub(data []byte) bool {
	// EPUB 是带有特定 mimetype 的 ZIP
	if !d.IsZip(data) {
		return false
	}
	// 简化检查：EPUB 的 mimetype 应该在文件开头
	if len(data) > 38 {
		end := len(data)
		if end > 100 {
			end = 100
		}
		return strings.Contains(string(data[:end]), "application/epub+zip")
	}
	return false
}

// IsRar 检查是否为 RAR
func (d *ContentDetector) IsRar(data []byte) bool {
	if len(data) < 7 {
		return false
	}
	// RAR4: "Rar!\x1a\x07\x00"
	// RAR5: "Rar!\x1a\x07\x01"
	return data[0] == 0x52 && data[1] == 0x61 && data[2] == 0x72 && data[3] == 0x21
}

// Is7z 检查是否为 7z
func (d *ContentDetector) Is7z(data []byte) bool {
	if len(data) < 6 {
		return false
	}
	// 7z: 37 7A BC AF 27 1C
	return data[0] == 0x37 && data[1] == 0x7A && data[2] == 0xBC && data[3] == 0xAF && data[4] == 0x27 && data[5] == 0x1C
}

func isJPEGImage(data []byte) bool {
	return data[0] == 0xFF && data[1] == 0xD8
}

func isPNGImage(data []byte) bool {
	return data[0] == 0x89 && string(data[1:4]) == "PNG"
}

func isGIFImage(data []byte) bool {
	return string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"
}

func isWEBPImage(data []byte) bool {
	return len(data) > 11 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
}

func isBMPImage(data []byte) bool {
	return data[0] == 0x42 && data[1] == 0x4D
}

func isTIFFImage(data []byte) bool {
	return (data[0] == 0x49 && data[1] == 0x49 && data[2] == 0x2A && data[3] == 0x00) ||
		(data[0] == 0x4D && data[1] == 0x4D && data[2] == 0x00 && data[3] == 0x2A)
}

// GetImageType 获取图片类型
func (d *ContentDetector) GetImageType(data []byte) string {
	if len(data) < 8 {
		return ""
	}
	for _, matcher := range imageTypeMatchers {
		if matcher.match(data) {
			return matcher.imageType
		}
	}

	return ""
}

// MimeTypeFromExtension 从扩展名获取 MIME 类型
func MimeTypeFromExtension(ext string) string {
	normalized := strings.ToLower(strings.TrimPrefix(ext, "."))
	if mimeType, ok := extensionToMimeType[normalized]; ok {
		return mimeType
	}
	return "application/octet-stream"
}

// ExtensionFromMimeType 从 MIME 类型获取扩展名
func ExtensionFromMimeType(mimeType string) string {
	switch mimeType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/bmp":
		return ".bmp"
	case "image/tiff":
		return ".tiff"
	case "image/svg+xml":
		return ".svg"
	case "application/pdf":
		return ".pdf"
	case "application/epub+zip":
		return ".epub"
	case "application/zip":
		return ".zip"
	case "application/x-rar-compressed":
		return ".rar"
	case "application/x-7z-compressed":
		return ".7z"
	default:
		return ""
	}
}
