package opds

import (
	"encoding/xml"
	"strconv"
	"time"
)

// OPDSController OPDS v1 协议控制器
type OPDSController struct {
	feedGenerator *FeedGenerator
}

// NewOPDSController 创建 OPDS 控制器
func NewOPDSController() *OPDSController {
	return &OPDSController{
		feedGenerator: NewFeedGenerator(),
	}
}

// FeedGenerator OPDS Feed 生成器
type FeedGenerator struct{}

// NewFeedGenerator 创建 Feed 生成器
func NewFeedGenerator() *FeedGenerator {
	return &FeedGenerator{}
}

// Feed OPDS Feed
type Feed struct {
	XMLName xml.Name `xml:"feed"`
	XMLNS   string   `xml:"xmlns,attr"`
	Title   string   `xml:"title"`
	ID      string   `xml:"id"`
	Updated string   `xml:"updated"`
	Author  *Author  `xml:"author,omitempty"`
	Links   []Link   `xml:"link"`
	Entries []Entry  `xml:"entry"`
}

// Author 作者
type Author struct {
	Name string `xml:"name"`
	URI  string `xml:"uri,omitempty"`
}

// Link OPDS 链接
type Link struct {
	Rel   string `xml:"rel,attr,omitempty"`
	Href  string `xml:"href,attr"`
	Type  string `xml:"type,attr,omitempty"`
	Title string `xml:"title,attr,omitempty"`
}

// Entry OPDS 条目
type Entry struct {
	Title     string   `xml:"title"`
	ID        string   `xml:"id"`
	Updated   string   `xml:"updated"`
	Content   *Content `xml:"content,omitempty"`
	Summary   string   `xml:"summary,omitempty"`
	Links     []Link   `xml:"link"`
	Authors   []Author `xml:"author,omitempty"`
	Published string   `xml:"published,omitempty"`
}

// Content 内容
type Content struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}

// GenerateNavigationFeed 生成导航 Feed
func (g *FeedGenerator) GenerateNavigationFeed(title, id string, entries []NavigationEntry) *Feed {
	feed := &Feed{
		XMLNS:   "http://www.w3.org/2005/Atom",
		Title:   title,
		ID:      id,
		Updated: time.Now().Format(time.RFC3339),
		Links: []Link{
			{Rel: "self", Href: "/opds/v1", Type: "application/atom+xml;profile=opds-catalog;kind=navigation"},
			{Rel: "start", Href: "/opds/v1", Type: "application/atom+xml;profile=opds-catalog;kind=navigation"},
		},
	}

	for _, entry := range entries {
		feed.Entries = append(feed.Entries, Entry{
			Title:   entry.Title,
			ID:      entry.ID,
			Updated: time.Now().Format(time.RFC3339),
			Content: &Content{Type: "text", Value: entry.Description},
			Links: []Link{
				{Href: entry.Href, Type: "application/atom+xml;profile=opds-catalog;kind=navigation"},
			},
		})
	}

	return feed
}

// NavigationEntry 导航条目
type NavigationEntry struct {
	Title       string
	ID          string
	Href        string
	Description string
}

// GenerateAcquisitionFeed 生成获取 Feed
func (g *FeedGenerator) GenerateAcquisitionFeed(title, id string, books []BookEntry) *Feed {
	feed := &Feed{
		XMLNS:   "http://www.w3.org/2005/Atom",
		Title:   title,
		ID:      id,
		Updated: time.Now().Format(time.RFC3339),
		Links: []Link{
			{Rel: "self", Href: "/opds/v1/books", Type: "application/atom+xml;profile=opds-catalog;kind=acquisition"},
		},
	}

	for _, book := range books {
		entry := Entry{
			Title:   book.Title,
			ID:      book.ID,
			Updated: time.Now().Format(time.RFC3339),
			Summary: book.Summary,
			Links: []Link{
				{Rel: "http://opds-spec.org/acquisition", Href: book.DownloadHref, Type: book.MediaType},
			},
		}

		if book.ThumbnailHref != "" {
			entry.Links = append(entry.Links, Link{
				Rel:  "http://opds-spec.org/image/thumbnail",
				Href: book.ThumbnailHref,
				Type: "image/jpeg",
			})
		}

		for _, author := range book.Authors {
			entry.Authors = append(entry.Authors, Author{Name: author})
		}

		feed.Entries = append(feed.Entries, entry)
	}

	return feed
}

// BookEntry 书籍条目
type BookEntry struct {
	ID            string
	Title         string
	Summary       string
	Authors       []string
	DownloadHref  string
	ThumbnailHref string
	MediaType     string
}

// ToXML 转换为 XML
func (g *FeedGenerator) ToXML(feed *Feed) ([]byte, error) {
	return xml.MarshalIndent(feed, "", "  ")
}

// GenerateSearchFeed 生成搜索结果 Feed
func (g *FeedGenerator) GenerateSearchFeed(query string, books []BookEntry) *Feed {
	return g.GenerateAcquisitionFeed("Search: "+query, "search:"+query, books)
}

// AddPaginationLinks 添加分页链接
func (g *FeedGenerator) AddPaginationLinks(feed *Feed, currentPage, totalPages int, baseHref string) {
	if currentPage > 1 {
		feed.Links = append(feed.Links, Link{
			Rel:  "previous",
			Href: baseHref + "?page=" + strconv.Itoa(currentPage-1),
			Type: "application/atom+xml;profile=opds-catalog;kind=acquisition",
		})
	}

	if currentPage < totalPages {
		feed.Links = append(feed.Links, Link{
			Rel:  "next",
			Href: baseHref + "?page=" + strconv.Itoa(currentPage+1),
			Type: "application/atom+xml;profile=opds-catalog;kind=acquisition",
		})
	}
}
