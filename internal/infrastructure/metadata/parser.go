package metadata

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

// ComicInfo ComicInfo.xml 结构
type ComicInfo struct {
	XMLName         xml.Name `xml:"ComicInfo"`
	Title           string   `xml:"Title,omitempty"`
	Series          string   `xml:"Series,omitempty"`
	Number          string   `xml:"Number,omitempty"`
	Count           string   `xml:"Count,omitempty"`
	AlternateSeries string   `xml:"AlternateSeries,omitempty"`
	AlternateNumber string   `xml:"AlternateNumber,omitempty"`
	Volume          string   `xml:"Volume,omitempty"`
	Summary         string   `xml:"Summary,omitempty"`
	Publisher       string   `xml:"Publisher,omitempty"`
	Genre           string   `xml:"Genre,omitempty"`
	Tags            string   `xml:"Tags,omitempty"`
	Web             string   `xml:"Web,omitempty"`
	GTIN            string   `xml:"GTIN,omitempty"`
	PageCount       int      `xml:"PageCount,omitempty"`
	Year            int      `xml:"Year,omitempty"`
	Month           int      `xml:"Month,omitempty"`
	Day             int      `xml:"Day,omitempty"`
	Writer          string   `xml:"Writer,omitempty"`
	Penciller       string   `xml:"Penciller,omitempty"`
	Inker           string   `xml:"Inker,omitempty"`
	Colorist        string   `xml:"Colorist,omitempty"`
	Letterer        string   `xml:"Letterer,omitempty"`
	CoverArtist     string   `xml:"CoverArtist,omitempty"`
	Editor          string   `xml:"Editor,omitempty"`
	Translator      string   `xml:"Translator,omitempty"`
	LanguageISO     string   `xml:"LanguageISO,omitempty"`
	AgeRating       string   `xml:"AgeRating,omitempty"`
	Manga           string   `xml:"Manga,omitempty"`
	SeriesGroup     string   `xml:"SeriesGroup,omitempty"`
	StoryArc        string   `xml:"StoryArc,omitempty"`
	StoryArcNumber  string   `xml:"StoryArcNumber,omitempty"`
	Pages           *Pages   `xml:"Pages,omitempty"`
}

// Pages 页面信息
type Pages struct {
	Page []PageInfo `xml:"Page"`
}

// PageInfo 单页信息
type PageInfo struct {
	Image       int    `xml:"Image,attr"`
	Type        string `xml:"Type,attr,omitempty"`
	Bookmark    string `xml:"Bookmark,attr,omitempty"`
	ImageSize   int    `xml:"ImageSize,attr,omitempty"`
	ImageWidth  int    `xml:"ImageWidth,attr,omitempty"`
	ImageHeight int    `xml:"ImageHeight,attr,omitempty"`
}

// ReadComicInfoFromZip 从 ZIP 文件读取 ComicInfo.xml
func ReadComicInfoFromZip(path string) (*ComicInfo, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	for _, file := range reader.File {
		name := strings.ToLower(filepath.Base(file.Name))
		if name == "comicinfo.xml" {
			rc, err := file.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()

			data, err := io.ReadAll(rc)
			if err != nil {
				return nil, err
			}

			return ParseComicInfo(data)
		}
	}

	return nil, nil // 没有找到 ComicInfo.xml
}

// ParseComicInfo 解析 ComicInfo.xml
func ParseComicInfo(data []byte) (*ComicInfo, error) {
	var info ComicInfo
	if err := xml.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// GetGenres 获取类型列表
func (c *ComicInfo) GetGenres() []string {
	if c.Genre == "" {
		return nil
	}
	genres := strings.Split(c.Genre, ",")
	for i, g := range genres {
		genres[i] = strings.TrimSpace(g)
	}
	return genres
}

// GetTags 获取标签列表
func (c *ComicInfo) GetTags() []string {
	if c.Tags == "" {
		return nil
	}
	rawTags := strings.Split(c.Tags, ",")
	tags := make([]string, 0, len(rawTags))
	for _, tag := range rawTags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

// GetAuthors 获取作者列表
func (c *ComicInfo) GetAuthors() map[string][]string {
	authors := make(map[string][]string)

	addAuthor := func(role, name string) {
		if name == "" {
			return
		}
		names := strings.Split(name, ",")
		for _, n := range names {
			n = strings.TrimSpace(n)
			if n != "" {
				authors[role] = append(authors[role], n)
			}
		}
	}

	addAuthor("writer", c.Writer)
	addAuthor("penciller", c.Penciller)
	addAuthor("inker", c.Inker)
	addAuthor("colorist", c.Colorist)
	addAuthor("letterer", c.Letterer)
	addAuthor("cover", c.CoverArtist)
	addAuthor("editor", c.Editor)
	addAuthor("translator", c.Translator)

	return authors
}

// GetAgeRating 获取年龄限制
func (c *ComicInfo) GetAgeRating() *int {
	if c.AgeRating == "" {
		return nil
	}

	ratings := map[string]int{
		"everyone":       0,
		"g":              0,
		"earlychildhood": 3,
		"everyone10+":    10,
		"kidstoadults":   6,
		"pg":             8,
		"teen":           13,
		"pg-13":          13,
		"ma15+":          15,
		"mature17+":      17,
		"m":              17,
		"r18+":           18,
		"x18+":           18,
		"adultsonly18+":  18,
	}

	lowerRating := strings.ReplaceAll(strings.ToLower(c.AgeRating), " ", "")
	if age, ok := ratings[lowerRating]; ok {
		return &age
	}

	// 尝试解析数字
	if age, err := strconv.Atoi(c.AgeRating); err == nil {
		return &age
	}

	return nil
}

// EpubMetadata EPUB 元数据
type EpubMetadata struct {
	Title            string
	Creator          string
	Creators         []EpubCreator
	Publisher        string
	Language         string
	Description      string
	Subject          []string
	Date             string
	Identifier       string
	Identifiers      []string
	Series           string
	SeriesIndex      string
	ReadingDirection string
}

type EpubCreator struct {
	Name string
	Role string
}

// ReadEpubMetadata 从 EPUB 读取元数据
func ReadEpubMetadata(path string) (*EpubMetadata, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	// 查找 content.opf
	for _, file := range reader.File {
		if strings.HasSuffix(strings.ToLower(file.Name), ".opf") {
			rc, err := file.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()

			data, err := io.ReadAll(rc)
			if err != nil {
				return nil, err
			}

			return parseOPF(data)
		}
	}

	return nil, nil
}

// OPF 结构
type opfPackage struct {
	XMLName  xml.Name    `xml:"package"`
	Metadata opfMetadata `xml:"metadata"`
	Spine    opfSpine    `xml:"spine"`
}

type opfMetadata struct {
	Title       string       `xml:"title"`
	Creators    []opfCreator `xml:"creator"`
	Publisher   string       `xml:"publisher"`
	Language    string       `xml:"language"`
	Description string       `xml:"description"`
	Subject     []string     `xml:"subject"`
	Date        string       `xml:"date"`
	Identifiers []string     `xml:"identifier"`
	Meta        []opfMeta    `xml:"meta"`
}

type opfCreator struct {
	Attrs []xml.Attr `xml:",any,attr"`
	Value string     `xml:",chardata"`
}

type opfMeta struct {
	ID       string `xml:"id,attr"`
	Refines  string `xml:"refines,attr"`
	Property string `xml:"property,attr"`
	Scheme   string `xml:"scheme,attr"`
	Value    string `xml:",chardata"`
}

type opfSpine struct {
	PageProgressionDirection string `xml:"page-progression-direction,attr"`
}

func parseOPF(data []byte) (*EpubMetadata, error) {
	var pkg opfPackage
	if err := xml.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}

	series, seriesIndex := epubSeriesMetadata(pkg.Metadata.Meta)
	creators := epubCreators(pkg.Metadata.Creators, pkg.Metadata.Meta)
	identifiers := epubIdentifiers(pkg.Metadata.Identifiers)
	return &EpubMetadata{
		Title:            pkg.Metadata.Title,
		Creator:          firstEpubCreatorName(creators),
		Creators:         creators,
		Publisher:        pkg.Metadata.Publisher,
		Language:         pkg.Metadata.Language,
		Description:      pkg.Metadata.Description,
		Subject:          pkg.Metadata.Subject,
		Date:             pkg.Metadata.Date,
		Identifier:       firstEpubIdentifier(identifiers),
		Identifiers:      identifiers,
		Series:           series,
		SeriesIndex:      seriesIndex,
		ReadingDirection: pkg.Spine.PageProgressionDirection,
	}, nil
}

func epubIdentifiers(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		identifier := strings.TrimSpace(value)
		if identifier != "" {
			result = append(result, identifier)
		}
	}
	return result
}

func firstEpubIdentifier(identifiers []string) string {
	if len(identifiers) == 0 {
		return ""
	}
	return identifiers[0]
}

func firstEpubCreatorName(creators []EpubCreator) string {
	for _, creator := range creators {
		if name := strings.TrimSpace(creator.Name); name != "" {
			return name
		}
	}
	return ""
}

func epubCreators(creators []opfCreator, meta []opfMeta) []EpubCreator {
	refinedRoles := epubCreatorRefinedRoles(meta)
	result := make([]EpubCreator, 0, len(creators))
	for _, creator := range creators {
		name := strings.TrimSpace(creator.Value)
		if name == "" {
			continue
		}

		role := epubCreatorRole(creator, refinedRoles)
		result = append(result, EpubCreator{Name: name, Role: role})
	}
	return result
}

func epubCreatorRefinedRoles(meta []opfMeta) map[string]string {
	roles := make(map[string]string)
	for _, entry := range meta {
		if strings.TrimSpace(entry.Property) != "role" || strings.TrimSpace(entry.Scheme) != "marc:relators" {
			continue
		}
		refines := strings.TrimPrefix(strings.TrimSpace(entry.Refines), "#")
		role := strings.TrimSpace(entry.Value)
		if refines != "" && role != "" {
			roles[refines] = role
		}
	}
	return roles
}

func epubCreatorRole(creator opfCreator, refinedRoles map[string]string) string {
	role := strings.TrimSpace(opfCreatorAttr(creator, "role"))
	if role == "" {
		role = refinedRoles[strings.TrimSpace(opfCreatorAttr(creator, "id"))]
	}
	if mapped, ok := epubRelatorRoles[role]; ok {
		return mapped
	}
	return "writer"
}

func opfCreatorAttr(creator opfCreator, localName string) string {
	for _, attr := range creator.Attrs {
		if attr.Name.Local == localName {
			return strings.TrimSpace(attr.Value)
		}
	}
	return ""
}

var epubRelatorRoles = map[string]string{
	"aut": "writer",
	"clr": "colorist",
	"cov": "cover",
	"edt": "editor",
	"art": "penciller",
	"ill": "penciller",
	"trl": "translator",
}

func epubSeriesMetadata(meta []opfMeta) (string, string) {
	for _, entry := range meta {
		if strings.TrimSpace(entry.Property) != "belongs-to-collection" {
			continue
		}
		series := strings.TrimSpace(entry.Value)
		if series == "" {
			return "", ""
		}
		return series, epubGroupPosition(meta, entry.ID)
	}
	return "", ""
}

func epubGroupPosition(meta []opfMeta, collectionID string) string {
	if strings.TrimSpace(collectionID) == "" {
		return ""
	}
	refines := "#" + strings.TrimSpace(collectionID)
	for _, entry := range meta {
		if strings.TrimSpace(entry.Property) == "group-position" && strings.TrimSpace(entry.Refines) == refines {
			return strings.TrimSpace(entry.Value)
		}
	}
	return ""
}
