package metadata

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	mylardto "github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata/dto"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sidecar"
)

// MylarProvider Mylar 元数据提供者
type MylarProvider struct{}

// NewMylarProvider 创建 Mylar 元数据提供者
func NewMylarProvider() *MylarProvider {
	return &MylarProvider{}
}

// GetSeriesMetadata 从 series.json 获取系列元数据
func (p *MylarProvider) GetSeriesMetadata(seriesDir string) (*model.MylarSeriesMetadata, error) {
	jsonPath := filepath.Join(seriesDir, "series.json")

	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return nil, err
	}

	if metadata, ok, err := parseMylarSeriesJSON(data); ok || err != nil {
		return metadata, err
	}

	var metadata model.MylarSeriesMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return nil, err
	}

	return &metadata, nil
}

func parseMylarSeriesJSON(data []byte) (*model.MylarSeriesMetadata, bool, error) {
	var root struct {
		Metadata json.RawMessage `json:"metadata"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, false, err
	}
	if len(root.Metadata) == 0 || string(root.Metadata) == "null" {
		return nil, false, nil
	}

	series, err := mylardto.ParseMylarSeries(data)
	if err != nil {
		return nil, true, err
	}
	return mylarSeriesMetadataFromDTO(series.Metadata), true, nil
}

func mylarSeriesMetadataFromDTO(metadata mylardto.MylarMetadata) *model.MylarSeriesMetadata {
	ageRating := ""
	if metadata.AgeRating != nil {
		ageRating = string(*metadata.AgeRating)
	}

	comicID, _ := strconv.Atoi(metadata.ComicID)
	return &model.MylarSeriesMetadata{
		Type:        metadata.Type,
		Name:        metadata.Name,
		Description: metadata.GetDescription(),
		Status:      string(metadata.Status),
		Year:        metadata.Year,
		Volume:      metadata.Volume,
		ComicImage:  metadata.ComicImage,
		Publisher:   metadata.Publisher,
		Booktype:    metadata.BookType,
		AgeRating:   ageRating,
		ComicID:     comicID,
		TotalIssues: metadata.TotalIssues,
	}
}

// HasSeriesJson 检查是否存在 series.json
func (p *MylarProvider) HasSeriesJson(seriesDir string) bool {
	jsonPath := filepath.Join(seriesDir, "series.json")
	_, err := os.Stat(jsonPath)
	return err == nil
}

var mylarStatusToSeriesStatus = map[string]model.SeriesStatus{
	"Continuing": model.SeriesStatusOngoing,
	"Ended":      model.SeriesStatusEnded,
}

var mylarAgeRatingMap = map[string]int{
	"All":   0,
	"9+":    9,
	"12+":   12,
	"15+":   15,
	"17+":   17,
	"Adult": 18,
}

func applyMylarStringField(value string, locked bool, setter func(string)) {
	if value != "" && !locked {
		setter(value)
	}
}

func MylarSeriesTitle(mylar *model.MylarSeriesMetadata) string {
	if mylar == nil {
		return ""
	}
	title := strings.TrimSpace(mylar.Name)
	if title == "" {
		return ""
	}
	if mylar.Volume == nil || *mylar.Volume <= 1 {
		return title
	}
	return title + " (" + strconv.Itoa(mylar.Year) + ")"
}

// ApplyToSeriesMetadata 应用 Mylar 元数据到系列
func (p *MylarProvider) ApplyToSeriesMetadata(mylar *model.MylarSeriesMetadata, meta *model.SeriesMetadata) {
	applyMylarStringField(MylarSeriesTitle(mylar), meta.TitleLock, func(value string) {
		meta.Title = value
	})
	applyMylarStringField(mylar.Description, meta.SummaryLock, func(value string) {
		meta.Summary = value
	})
	applyMylarStringField(mylar.Publisher, meta.PublisherLock, func(value string) {
		meta.Publisher = value
	})

	if !meta.StatusLock {
		if status, ok := mylarStatusToSeriesStatus[mylar.Status]; ok {
			meta.Status = status
		}
	}

	if !meta.AgeRatingLock {
		if ageRating, ok := mylarAgeRatingMap[mylar.AgeRating]; ok {
			value := ageRating
			meta.AgeRating = &value
		}
	}
}

// ============ SidecarSeriesConsumer 接口实现 ============

// GetSidecarSeriesType 返回边车文件类型
func (p *MylarProvider) GetSidecarSeriesType() sidecar.SidecarType {
	return sidecar.SidecarTypeMetadata
}

// GetSidecarSeriesFilenames 返回系列边车文件名列表
func (p *MylarProvider) GetSidecarSeriesFilenames() []string {
	return []string{"series.json"}
}

// 编译时接口检查
var _ sidecar.SidecarSeriesConsumer = (*MylarProvider)(nil)

// CBLReadList ComicRack CBL 阅读列表
type CBLReadList struct {
	Name        string    `xml:"Name,attr"`
	NameElement string    `xml:"Name"`
	Books       []CBLBook `xml:"Books>Book"`
}

// CBLBook CBL 书籍条目
type CBLBook struct {
	Series        string  `xml:"Series,attr"`
	SeriesElement string  `xml:"Series"`
	Number        *string `xml:"Number,attr"`
	NumberElement string  `xml:"Number"`
	Volume        *int    `xml:"Volume,attr"`
	Year          *int    `xml:"Year,attr"`
	FileName      string  `xml:"FileName,attr"`
}

// NumberValue returns the trimmed ComicRack number attribute.
func (b CBLBook) NumberValue() string {
	if b.Number == nil {
		return ""
	}
	return strings.TrimSpace(*b.Number)
}

// VolumeValue returns the optional ComicRack volume attribute as an int.
func (b CBLBook) VolumeValue() int {
	if b.Volume == nil {
		return 0
	}
	return *b.Volume
}

// YearValue returns the optional ComicRack year attribute as an int.
func (b CBLBook) YearValue() int {
	if b.Year == nil {
		return 0
	}
	return *b.Year
}

// ReadListProvider 阅读列表提供者
type ReadListProvider struct{}

// NewReadListProvider 创建阅读列表提供者
func NewReadListProvider() *ReadListProvider {
	return &ReadListProvider{}
}

// ParseCBL 解析 CBL 文件
func (p *ReadListProvider) ParseCBL(cblPath string) (*CBLReadList, error) {
	data, err := os.ReadFile(cblPath)
	if err != nil {
		return nil, err
	}

	return p.ImportFromCBL(data)
}

// ImportFromCBLBytes parses and validates a CBL payload into the domain match request.
func (p *ReadListProvider) ImportFromCBLBytes(data []byte) (*model.ComicRackReadListRequest, error) {
	list, err := p.ImportFromCBL(data)
	if err != nil {
		return nil, err
	}

	books := make([]model.ReadListRequestBook, 0, len(list.Books))
	for _, book := range list.Books {
		books = append(books, model.ReadListRequestBook{
			Series: computeComicRackSeriesAliases(book.Series, book.Volume),
			Number: book.NumberValue(),
		})
	}

	return &model.ComicRackReadListRequest{
		Name:  strings.TrimSpace(list.Name),
		Books: books,
	}, nil
}

// ImportFromCBL parses and validates a ComicRack CBL payload.
func (p *ReadListProvider) ImportFromCBL(data []byte) (*CBLReadList, error) {
	var readList CBLReadList
	if err := xml.Unmarshal(data, &readList); err != nil {
		return nil, model.NewComicRackListException("Error while trying to parse ComicRack ReadingList", "ERR_1015")
	}

	normalizeCBLReadList(&readList)
	if strings.TrimSpace(readList.Name) == "" {
		return nil, model.NewComicRackListException("ReadingList has no Name element", "ERR_1030")
	}
	if len(readList.Books) == 0 {
		return nil, model.NewComicRackListException("ReadingList does not contain any Book element", "ERR_1029")
	}

	for i := range readList.Books {
		book := &readList.Books[i]
		book.Series = strings.TrimSpace(book.Series)
		if book.Series == "" || book.Number == nil {
			return nil, model.NewComicRackListException("Book is missing series or number", "ERR_1031")
		}
		number := strings.TrimSpace(*book.Number)
		if number == "" {
			return nil, model.NewComicRackListException("Book is missing series or number", "ERR_1031")
		}
		book.Number = &number
	}

	return &readList, nil
}

func normalizeCBLReadList(readList *CBLReadList) {
	readList.Name = strings.TrimSpace(firstNotBlank(readList.Name, readList.NameElement))
	for i := range readList.Books {
		book := &readList.Books[i]
		book.Series = strings.TrimSpace(firstNotBlank(book.Series, book.SeriesElement))
		if book.Number == nil && strings.TrimSpace(book.NumberElement) != "" {
			number := strings.TrimSpace(book.NumberElement)
			book.Number = &number
		}
	}
}

func firstNotBlank(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func computeComicRackSeriesAliases(series string, volume *int) []string {
	base := strings.TrimSpace(series)
	if base == "" {
		return nil
	}

	var aliases []string
	if volume != nil {
		withVolume := base
		if *volume != 1 {
			withVolume = base + " (" + strconv.Itoa(*volume) + ")"
		}
		aliases = append(aliases, withVolume)
	}
	aliases = append(aliases, base)

	seen := make(map[string]struct{}, len(aliases))
	out := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		key := strings.ToLower(alias)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, alias)
	}
	return out
}

// OneshotProvider 单册系列提供者
type OneshotProvider struct{}

// NewOneshotProvider 创建单册系列提供者
func NewOneshotProvider() *OneshotProvider {
	return &OneshotProvider{}
}

// IsOneshot 检查是否为单册
func (p *OneshotProvider) IsOneshot(book *model.Book) bool {
	// 检查书籍名称是否与系列名称相同
	// 或者检查特定标记
	return false
}
