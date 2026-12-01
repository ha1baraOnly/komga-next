package model

import (
	"path/filepath"
	"strings"
)

// MediaProfile 媒体配置文件类型
type MediaProfile string

const (
	MediaProfileDivina MediaProfile = "DIVINA"
	MediaProfilePDF    MediaProfile = "PDF"
	MediaProfileEPUB   MediaProfile = "EPUB"
)

// BookMediaType 书籍媒体类型 (与原版 MediaType 枚举对应)
type BookMediaType struct {
	Type          string
	Profile       MediaProfile
	FileExtension string
	ExportType    string
}

// 预定义的书籍媒体类型
var (
	BookMediaTypeZIP = BookMediaType{
		Type:          "application/zip",
		Profile:       MediaProfileDivina,
		FileExtension: "cbz",
		ExportType:    "application/zip",
	}
	BookMediaTypeRARGeneric = BookMediaType{
		Type:          "application/x-rar-compressed",
		Profile:       MediaProfileDivina,
		FileExtension: "cbr",
		ExportType:    "application/x-rar-compressed",
	}
	BookMediaTypeRAR4 = BookMediaType{
		Type:          "application/x-rar-compressed; version=4",
		Profile:       MediaProfileDivina,
		FileExtension: "cbr",
		ExportType:    "application/vnd.comicbook-rar",
	}
	BookMediaTypeRAR5 = BookMediaType{
		Type:          "application/x-rar-compressed; version=5",
		Profile:       MediaProfileDivina,
		FileExtension: "cbr",
		ExportType:    "application/vnd.comicbook-rar",
	}
	BookMediaTypeEPUB = BookMediaType{
		Type:          "application/epub",
		Profile:       MediaProfileEPUB,
		FileExtension: "epub",
		ExportType:    "application/epub",
	}
	BookMediaTypePDF = BookMediaType{
		Type:          "application/pdf",
		Profile:       MediaProfilePDF,
		FileExtension: "pdf",
		ExportType:    "application/pdf",
	}
	BookMediaType7Z = BookMediaType{
		Type:          "application/x-7z-compressed",
		Profile:       MediaProfileDivina,
		FileExtension: "cb7",
		ExportType:    "application/x-7z-compressed",
	}
)

// AllBookMediaTypes 所有书籍媒体类型
var AllBookMediaTypes = []BookMediaType{
	BookMediaTypeZIP,
	BookMediaTypeRARGeneric,
	BookMediaTypeRAR4,
	BookMediaTypeRAR5,
	BookMediaTypeEPUB,
	BookMediaTypePDF,
	BookMediaType7Z,
}

// BookMediaTypeFromMediaType 从媒体类型字符串获取 BookMediaType
func BookMediaTypeFromMediaType(mediaType string) *BookMediaType {
	for _, bmt := range AllBookMediaTypes {
		if bmt.Type == mediaType {
			return &bmt
		}
	}
	return nil
}

// MediaProfileForMediaType 从存储的 media_type 字符串反查 MediaProfile。
// 除上游 canonical media type 外，也接受本仓库扫描器与历史数据实际使用的
// comicbook/cb7 变体；未知类型返回 false。
func MediaProfileForMediaType(mediaType string) (MediaProfile, bool) {
	switch mediaType {
	case "application/pdf":
		return MediaProfilePDF, true
	case "application/epub+zip", "application/epub":
		return MediaProfileEPUB, true
	case "application/zip",
		"application/vnd.comicbook+zip",
		"application/x-cbz",
		"application/x-rar-compressed",
		"application/x-rar-compressed; version=4",
		"application/x-rar-compressed; version=5",
		"application/vnd.rar",
		"application/vnd.comicbook-rar",
		"application/vnd.comicbook+rar",
		"application/x-rar",
		"application/x-cbr",
		"application/x-7z-compressed",
		"application/x-cb7",
		"application/x-cb7-compressed":
		return MediaProfileDivina, true
	default:
		return "", false
	}
}

// MatchingMediaProfile 获取匹配指定配置文件的所有媒体类型
func MatchingMediaProfile(profile MediaProfile) []BookMediaType {
	var result []BookMediaType
	for _, bmt := range AllBookMediaTypes {
		if bmt.Profile == profile {
			result = append(result, bmt)
		}
	}
	return result
}

// MediaType 媒体类型 (通用MIME类型)
type MediaType string

const (
	MediaTypeZIP  MediaType = "application/zip"
	MediaTypeCBZ  MediaType = "application/vnd.comicbook+zip"
	MediaTypeRAR  MediaType = "application/vnd.rar"
	MediaTypeCBR  MediaType = "application/vnd.comicbook-rar"
	MediaTypeRAR5 MediaType = "application/x-rar-compressed"
	MediaType7Z   MediaType = "application/x-7z-compressed"
	MediaTypeCB7  MediaType = "application/x-cb7"
	MediaTypeEPUB MediaType = "application/epub+zip"
	MediaTypePDF  MediaType = "application/pdf"

	// 图片类型
	MediaTypeJPEG MediaType = "image/jpeg"
	MediaTypePNG  MediaType = "image/png"
	MediaTypeGIF  MediaType = "image/gif"
	MediaTypeWEBP MediaType = "image/webp"
	MediaTypeAVIF MediaType = "image/avif"
	MediaTypeHEIF MediaType = "image/heif"
	MediaTypeJXL  MediaType = "image/jxl"
	MediaTypeBMP  MediaType = "image/bmp"
	MediaTypeSVG  MediaType = "image/svg+xml"
)

// IsImage 检查是否为图片类型
func (m MediaType) IsImage() bool {
	return strings.HasPrefix(string(m), "image/")
}

// IsArchive 检查是否为压缩包类型
func (m MediaType) IsArchive() bool {
	switch m {
	case MediaTypeZIP, MediaTypeCBZ, MediaTypeRAR, MediaTypeCBR,
		MediaTypeRAR5, MediaType7Z, MediaTypeCB7:
		return true
	}
	return false
}

// IsEbook 检查是否为电子书类型
func (m MediaType) IsEbook() bool {
	return m == MediaTypeEPUB || m == MediaTypePDF
}

// Extension 返回媒体类型对应的扩展名
func (m MediaType) Extension() string {
	return mediaTypeToExtension[m]
}

// MediaTypeFromExtension 根据扩展名获取媒体类型
func MediaTypeFromExtension(filename string) MediaType {
	ext := strings.ToLower(filepath.Ext(filename))
	return extensionToMediaType[ext]
}

// SupportedArchiveExtensions 支持的压缩包扩展名
var SupportedArchiveExtensions = []string{".zip", ".cbz", ".rar", ".cbr", ".7z", ".cb7"}

// SupportedEbookExtensions 支持的电子书扩展名
var SupportedEbookExtensions = []string{".epub", ".pdf"}

// SupportedImageExtensions 支持的图片扩展名
var SupportedImageExtensions = []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".heif", ".heic", ".jxl", ".bmp"}

var mediaTypeToExtension = map[MediaType]string{
	MediaTypeZIP:  ".zip",
	MediaTypeCBZ:  ".cbz",
	MediaTypeRAR:  ".rar",
	MediaTypeCBR:  ".rar",
	MediaTypeRAR5: ".rar",
	MediaType7Z:   ".7z",
	MediaTypeCB7:  ".cb7",
	MediaTypeEPUB: ".epub",
	MediaTypePDF:  ".pdf",
	MediaTypeJPEG: ".jpg",
	MediaTypePNG:  ".png",
	MediaTypeGIF:  ".gif",
	MediaTypeWEBP: ".webp",
	MediaTypeAVIF: ".avif",
	MediaTypeHEIF: ".heif",
	MediaTypeJXL:  ".jxl",
	MediaTypeBMP:  ".bmp",
	MediaTypeSVG:  ".svg",
}

var extensionToMediaType = map[string]MediaType{
	".zip":  MediaTypeZIP,
	".cbz":  MediaTypeCBZ,
	".rar":  MediaTypeRAR,
	".cbr":  MediaTypeRAR,
	".7z":   MediaType7Z,
	".cb7":  MediaTypeCB7,
	".epub": MediaTypeEPUB,
	".pdf":  MediaTypePDF,
	".jpg":  MediaTypeJPEG,
	".jpeg": MediaTypeJPEG,
	".png":  MediaTypePNG,
	".gif":  MediaTypeGIF,
	".webp": MediaTypeWEBP,
	".avif": MediaTypeAVIF,
	".heif": MediaTypeHEIF,
	".heic": MediaTypeHEIF,
	".jxl":  MediaTypeJXL,
	".bmp":  MediaTypeBMP,
	".svg":  MediaTypeSVG,
}

// BookAction 书籍操作
type BookAction string

const (
	BookActionRegenerateThumbnail BookAction = "REGENERATE_THUMBNAIL"
	BookActionRepairExtension     BookAction = "REPAIR_EXTENSION"
	BookActionConvertToCbz        BookAction = "CONVERT_TO_CBZ"
	BookActionAnalyze             BookAction = "ANALYZE"
	BookActionRefreshMetadata     BookAction = "REFRESH_METADATA"
	BookActionHashPages           BookAction = "HASH_PAGES"
)

// CopyMode 复制模式
type CopyMode string

const (
	CopyModeCopy     CopyMode = "COPY"
	CopyModeMove     CopyMode = "MOVE"
	CopyModeHardLink CopyMode = "HARDLINK"
)
