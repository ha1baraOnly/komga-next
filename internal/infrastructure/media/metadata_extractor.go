package media

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/nwaples/rardecode/v2"
)

// MetadataExtractor 元数据提取器
type MetadataExtractor struct{}

// NewMetadataExtractor 创建元数据提取器
func NewMetadataExtractor() *MetadataExtractor {
	return &MetadataExtractor{}
}

// ComicInfo ComicInfo.xml 结构
type ComicInfo struct {
	XMLName     xml.Name `xml:"ComicInfo"`
	Title       string   `xml:"Title,omitempty"`
	Series      string   `xml:"Series,omitempty"`
	Number      string   `xml:"Number,omitempty"`
	Summary     string   `xml:"Summary,omitempty"`
	Publisher   string   `xml:"Publisher,omitempty"`
	Year        int      `xml:"Year,omitempty"`
	Month       int      `xml:"Month,omitempty"`
	Day         int      `xml:"Day,omitempty"`
	Writer      string   `xml:"Writer,omitempty"`
	Penciller   string   `xml:"Penciller,omitempty"`
	Inker       string   `xml:"Inker,omitempty"`
	Colorist    string   `xml:"Colorist,omitempty"`
	Letterer    string   `xml:"Letterer,omitempty"`
	CoverArtist string   `xml:"CoverArtist,omitempty"`
	Editor      string   `xml:"Editor,omitempty"`
	Genre       string   `xml:"Genre,omitempty"`
	Tags        string   `xml:"Tags,omitempty"`
	Web         string   `xml:"Web,omitempty"`
	PageCount   int      `xml:"PageCount,omitempty"`
	LanguageISO string   `xml:"LanguageISO,omitempty"`
	Format      string   `xml:"Format,omitempty"`
	BlackWhite  string   `xml:"BlackAndWhite,omitempty"`
	Manga       string   `xml:"Manga,omitempty"`
}

// ExtractMetadata 从书籍文件中提取元数据
func (e *MetadataExtractor) ExtractMetadata(bookPath string) (*model.TransientMetadata, error) {
	ext := strings.ToLower(filepath.Ext(bookPath))

	var comicInfo *ComicInfo
	var err error

	switch ext {
	case ".zip", ".cbz":
		comicInfo, err = e.extractFromZip(bookPath)
	case ".rar", ".cbr":
		comicInfo, err = e.extractFromRar(bookPath)
	case ".7z", ".cb7":
		comicInfo, err = e.extractFromSevenZip(bookPath)
	case ".epub":
		// EPUB 使用不同的元数据格式，暂时不支持
		return nil, nil
	case ".pdf":
		// PDF 使用不同的元数据格式，暂时不支持
		return nil, nil
	default:
		return nil, nil
	}

	if err != nil || comicInfo == nil {
		return nil, err
	}

	return e.convertToTransientMetadata(comicInfo), nil
}

// extractFromZip 从 ZIP 文件中提取 ComicInfo.xml
func (e *MetadataExtractor) extractFromZip(bookPath string) (*ComicInfo, error) {
	reader, err := zip.OpenReader(bookPath)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	for _, file := range reader.File {
		if strings.EqualFold(filepath.Base(file.Name), "ComicInfo.xml") {
			rc, err := file.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()

			data, err := io.ReadAll(rc)
			if err != nil {
				return nil, err
			}

			var comicInfo ComicInfo
			if err := xml.Unmarshal(data, &comicInfo); err != nil {
				return nil, err
			}

			return &comicInfo, nil
		}
	}

	return nil, nil // 没有找到 ComicInfo.xml
}

// extractFromRar 从 RAR 文件中提取 ComicInfo.xml
func (e *MetadataExtractor) extractFromRar(bookPath string) (*ComicInfo, error) {
	file, err := os.Open(bookPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader, err := rardecode.NewReader(file)
	if err != nil {
		return nil, err
	}

	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		if strings.EqualFold(filepath.Base(header.Name), "ComicInfo.xml") {
			data, err := io.ReadAll(reader)
			if err != nil {
				return nil, err
			}

			var comicInfo ComicInfo
			if err := xml.Unmarshal(data, &comicInfo); err != nil {
				return nil, err
			}

			return &comicInfo, nil
		}
	}

	return nil, nil // 没有找到 ComicInfo.xml
}

// extractFromSevenZip 从 7z 文件中提取 ComicInfo.xml
func (e *MetadataExtractor) extractFromSevenZip(bookPath string) (*ComicInfo, error) {
	reader, err := sevenzip.OpenReader(bookPath)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	for _, file := range reader.File {
		if strings.EqualFold(filepath.Base(file.Name), "ComicInfo.xml") {
			rc, err := file.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()

			data, err := io.ReadAll(rc)
			if err != nil {
				return nil, err
			}

			var comicInfo ComicInfo
			if err := xml.Unmarshal(data, &comicInfo); err != nil {
				return nil, err
			}

			return &comicInfo, nil
		}
	}

	return nil, nil // 没有找到 ComicInfo.xml
}

// convertToTransientMetadata 将 ComicInfo 转换为 TransientMetadata
func (e *MetadataExtractor) convertToTransientMetadata(comicInfo *ComicInfo) *model.TransientMetadata {
	metadata := &model.TransientMetadata{
		Number:    comicInfo.Number,
		Publisher: comicInfo.Publisher,
	}

	metadata.Title = preferredComicInfoTitle(comicInfo)
	metadata.Summary = comicInfo.Summary
	metadata.Authors = extractComicInfoAuthors(comicInfo)
	metadata.Tags = extractComicInfoTags(comicInfo)
	metadata.ReleaseDate = extractComicInfoReleaseDate(comicInfo)

	return metadata
}

func preferredComicInfoTitle(comicInfo *ComicInfo) string {
	if comicInfo.Title != "" {
		return comicInfo.Title
	}
	return comicInfo.Series
}

func extractComicInfoAuthors(comicInfo *ComicInfo) []model.Author {
	roles := []struct {
		names string
		role  string
	}{
		{names: comicInfo.Writer, role: "writer"},
		{names: comicInfo.Penciller, role: "penciller"},
		{names: comicInfo.Inker, role: "inker"},
		{names: comicInfo.Colorist, role: "colorist"},
		{names: comicInfo.Letterer, role: "letterer"},
		{names: comicInfo.CoverArtist, role: "cover"},
		{names: comicInfo.Editor, role: "editor"},
	}

	var authors []model.Author
	for _, entry := range roles {
		for _, name := range splitCommaValues(entry.names) {
			authors = append(authors, model.Author{Name: name, Role: entry.role})
		}
	}
	return authors
}

func extractComicInfoTags(comicInfo *ComicInfo) []string {
	tags := splitCommaValues(comicInfo.Genre)
	tags = append(tags, splitCommaValues(comicInfo.Tags)...)
	return tags
}

func extractComicInfoReleaseDate(comicInfo *ComicInfo) string {
	if comicInfo.Year <= 0 {
		return ""
	}
	if comicInfo.Month > 0 && comicInfo.Day > 0 {
		return formatDate(comicInfo.Year, comicInfo.Month, comicInfo.Day)
	}
	if comicInfo.Month > 0 {
		return formatDate(comicInfo.Year, comicInfo.Month, 1)
	}
	return formatDate(comicInfo.Year, 1, 1)
}

func splitCommaValues(value string) []string {
	var items []string
	for _, raw := range strings.Split(value, ",") {
		trimmed := strings.TrimSpace(raw)
		if trimmed != "" {
			items = append(items, trimmed)
		}
	}
	return items
}

// formatDate 格式化日期为 ISO 8601 格式
func formatDate(year, month, day int) string {
	if month < 1 || month > 12 {
		month = 1
	}
	if day < 1 || day > 31 {
		day = 1
	}
	return strings.TrimSpace(strings.Join([]string{
		padZero(year, 4),
		"-",
		padZero(month, 2),
		"-",
		padZero(day, 2),
	}, ""))
}

// padZero 补零
func padZero(n, width int) string {
	s := ""
	for i := 0; i < width; i++ {
		s = "0" + s
	}
	ns := ""
	for n > 0 {
		ns = string(rune('0'+n%10)) + ns
		n /= 10
	}
	if len(ns) >= width {
		return ns
	}
	return s[:width-len(ns)] + ns
}
