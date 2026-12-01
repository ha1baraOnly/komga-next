package opds

import (
	"encoding/xml"
	"fmt"
	"time"
)

// Feed OPDS Feed
type Feed struct {
	XMLName   xml.Name `xml:"feed"`
	XMLNS     string   `xml:"xmlns,attr"`
	XMLNSPSE  string   `xml:"xmlns:pse,attr,omitempty"`
	XMLNSOPDS string   `xml:"xmlns:opds,attr,omitempty"`
	ID        string   `xml:"id"`
	Title     string   `xml:"title"`
	Updated   string   `xml:"updated"`
	Author    *Author  `xml:"author,omitempty"`
	Links     []Link   `xml:"link"`
	Entries   []Entry  `xml:"entry"`
}

// Author 作者信息
type Author struct {
	Name string `xml:"name"`
	URI  string `xml:"uri,omitempty"`
}

// Link 链接
type Link struct {
	Rel             string `xml:"rel,attr,omitempty"`
	Href            string `xml:"href,attr"`
	Type            string `xml:"type,attr,omitempty"`
	Title           string `xml:"title,attr,omitempty"`
	PSECount        int    `xml:"pse:count,attr,omitempty"`
	PSELastRead     int    `xml:"pse:lastRead,attr,omitempty"`
	PSELastReadDate string `xml:"pse:lastReadDate,attr,omitempty"`
	OPDSFacetGroup  string `xml:"opds:facetGroup,attr,omitempty"`
	OPDSActiveFacet bool   `xml:"opds:activeFacet,attr,omitempty"`
	ThrCount        int    `xml:"thr:count,attr,omitempty"`
}

// Entry 条目
type Entry struct {
	ID        string     `xml:"id"`
	Title     string     `xml:"title"`
	Updated   string     `xml:"updated"`
	Published string     `xml:"published,omitempty"`
	Author    []Author   `xml:"author,omitempty"`
	Content   *Content   `xml:"content,omitempty"`
	Summary   string     `xml:"summary,omitempty"`
	Links     []Link     `xml:"link"`
	Category  []Category `xml:"category,omitempty"`
}

// Content 内容
type Content struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}

// Category 分类
type Category struct {
	Term   string `xml:"term,attr"`
	Label  string `xml:"label,attr,omitempty"`
	Scheme string `xml:"scheme,attr,omitempty"`
}

// OPDS MIME Types
const (
	MimeTypeOPDS       = "application/atom+xml;profile=opds-catalog"
	MimeTypeOPDSEntry  = "application/atom+xml;type=entry;profile=opds-catalog"
	MimeTypeOPDSNav    = "application/atom+xml;profile=opds-catalog;kind=navigation"
	MimeTypeOPDSAcq    = "application/atom+xml;profile=opds-catalog;kind=acquisition"
	MimeTypeOpenSearch = "application/opensearchdescription+xml"
	MimeTypeEPUB       = "application/epub+zip"
	MimeTypeCBZ        = "application/vnd.comicbook+zip"
	MimeTypeCBR        = "application/vnd.comicbook-rar"
	MimeTypePDF        = "application/pdf"
	MimeTypeJPEG       = "image/jpeg"
	MimeTypePNG        = "image/png"
)

// Link Relations
const (
	RelSelf        = "self"
	RelStart       = "start"
	RelUp          = "up"
	RelSubsection  = "subsection"
	RelSearch      = "search"
	RelNext        = "next"
	RelPrev        = "previous"
	RelFirst       = "first"
	RelLast        = "last"
	RelAcquisition = "http://opds-spec.org/acquisition"
	RelOpenAccess  = "http://opds-spec.org/acquisition/open-access"
	RelImage       = "http://opds-spec.org/image"
	RelThumbnail   = "http://opds-spec.org/image/thumbnail"
	RelPageStream  = "http://vaemendis.net/opds-pse/stream"
	RelWebReader   = "http://opds-spec.org/acquisition/web"
)

// NewFeed 创建新的 Feed
func NewFeed(id, title string) *Feed {
	return &Feed{
		XMLNS:     "http://www.w3.org/2005/Atom",
		XMLNSPSE:  "http://vaemendis.net/opds-pse/ns",
		XMLNSOPDS: "http://opds-spec.org/2010/catalog",
		ID:        id,
		Title:     title,
		Updated:   time.Now().UTC().Format(time.RFC3339),
		Author: &Author{
			Name: "Komga Next",
		},
	}
}

// AddLink 添加链接
func (f *Feed) AddLink(rel, href, mimeType string) {
	f.Links = append(f.Links, Link{
		Rel:  rel,
		Href: href,
		Type: mimeType,
	})
}

// AddEntry 添加条目
func (f *Feed) AddEntry(entry Entry) {
	f.Entries = append(f.Entries, entry)
}

// NewEntry 创建新条目
func NewEntry(id, title string) Entry {
	return Entry{
		ID:      id,
		Title:   title,
		Updated: time.Now().UTC().Format(time.RFC3339),
	}
}

// AddLink 添加链接到条目
func (e *Entry) AddLink(rel, href, mimeType string) {
	e.Links = append(e.Links, Link{
		Rel:  rel,
		Href: href,
		Type: mimeType,
	})
}

// AddPSELink 添加 OPDS-PSE 流式阅读链接。
// pageCount 是总页数；lastRead 是上次读到的页码（0 表示未读，可省略）。
// KyBook 3 等客户端通过 pse:count 知道总页数，从而实现逐页流式阅读，
// 不需要下载整本书文件。
func (e *Entry) AddPSELink(href string, pageCount, lastRead int) {
	link := Link{
		Rel:      RelPageStream,
		Href:     href,
		Type:     MimeTypeJPEG,
		PSECount: pageCount,
	}
	if lastRead > 0 {
		link.PSELastRead = lastRead
	}
	e.Links = append(e.Links, link)
}

// ToXML 转换为 XML
func (f *Feed) ToXML() ([]byte, error) {
	return xml.MarshalIndent(f, "", "  ")
}

// BuildCatalogRoot 构建目录根
func BuildCatalogRoot(baseURL string) *Feed {
	feed := NewFeed(
		fmt.Sprintf("%s/opds/v2/catalog", baseURL),
		"Komga OPDS",
	)

	feed.AddLink(RelSelf, "/opds/v2/catalog", MimeTypeOPDSNav)
	feed.AddLink(RelStart, "/opds/v2/catalog", MimeTypeOPDSNav)
	feed.AddLink(RelSearch, "/opds/v2/opensearch.xml", MimeTypeOpenSearch)

	// 图书馆入口
	libraryEntry := NewEntry("libraries", "Libraries")
	libraryEntry.Content = &Content{Type: "text", Value: "Browse libraries"}
	libraryEntry.AddLink(RelSubsection, "/opds/v2/libraries", MimeTypeOPDSNav)
	feed.AddEntry(libraryEntry)

	// 最新添加入口
	latestEntry := NewEntry("latest", "Latest")
	latestEntry.Content = &Content{Type: "text", Value: "Recently added books"}
	latestEntry.AddLink(RelSubsection, "/opds/v2/books/latest", MimeTypeOPDSAcq)
	feed.AddEntry(latestEntry)

	// 继续阅读入口
	keepReadingEntry := NewEntry("keep-reading", "Keep Reading")
	keepReadingEntry.Content = &Content{Type: "text", Value: "Continue reading where you left off"}
	keepReadingEntry.AddLink(RelSubsection, "/opds/v2/books/keep-reading", MimeTypeOPDSAcq)
	feed.AddEntry(keepReadingEntry)

	return feed
}
