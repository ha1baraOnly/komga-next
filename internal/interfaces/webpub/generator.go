package webpub

import (
	"encoding/json"
	"fmt"
	"time"
)

// WebPubGenerator WebPub 格式生成器
// 用于为 EPUB/DIVINA 阅读器生成 WebPub 清单
type WebPubGenerator struct{}

// NewWebPubGenerator 创建 WebPub 生成器
func NewWebPubGenerator() *WebPubGenerator {
	return &WebPubGenerator{}
}

// WebPubManifest WebPub 清单
type WebPubManifest struct {
	Context      []string        `json:"@context"`
	Metadata     WebPubMetadata  `json:"metadata"`
	Links        []WebPubLink    `json:"links,omitempty"`
	ReadingOrder []WebPubLink    `json:"readingOrder"`
	Resources    []WebPubLink    `json:"resources,omitempty"`
	TOC          []WebPubTOCItem `json:"toc,omitempty"`
}

// WebPubMetadata WebPub 元数据
type WebPubMetadata struct {
	Type          string    `json:"@type,omitempty"`
	Title         string    `json:"title"`
	Author        []string  `json:"author,omitempty"`
	Identifier    string    `json:"identifier,omitempty"`
	Language      string    `json:"language,omitempty"`
	Published     string    `json:"published,omitempty"`
	Modified      time.Time `json:"modified,omitempty"`
	Description   string    `json:"description,omitempty"`
	NumberOfPages int       `json:"numberOfPages,omitempty"`
}

// WebPubLink WebPub 链接
type WebPubLink struct {
	Href       string            `json:"href"`
	Type       string            `json:"type,omitempty"`
	Rel        string            `json:"rel,omitempty"`
	Title      string            `json:"title,omitempty"`
	Width      int               `json:"width,omitempty"`
	Height     int               `json:"height,omitempty"`
	Properties *WebPubProperties `json:"properties,omitempty"`
}

// WebPubProperties WebPub 属性
type WebPubProperties struct {
	Page     string `json:"page,omitempty"`     // left, right, center
	Spread   string `json:"spread,omitempty"`   // none, landscape, both
	Fit      string `json:"fit,omitempty"`      // contain, cover, width, height
	Overflow string `json:"overflow,omitempty"` // auto, paginated, scrolled
}

// WebPubTOCItem 目录条目
type WebPubTOCItem struct {
	Href     string          `json:"href"`
	Title    string          `json:"title"`
	Children []WebPubTOCItem `json:"children,omitempty"`
}

// GenerateDIVINAManifest 生成 DIVINA (漫画) 格式清单
func (g *WebPubGenerator) GenerateDIVINAManifest(bookID, title string, pages []PageInfo) *WebPubManifest {
	manifest := &WebPubManifest{
		Context: []string{
			"https://readium.org/webpub-manifest/context.jsonld",
			"https://readium.org/webpub-manifest/contexts/divina/context.jsonld",
		},
		Metadata: WebPubMetadata{
			Type:          "https://schema.org/ComicStory",
			Title:         title,
			Identifier:    bookID,
			NumberOfPages: len(pages),
			Modified:      time.Now(),
		},
		ReadingOrder: make([]WebPubLink, len(pages)),
	}

	for i, page := range pages {
		manifest.ReadingOrder[i] = WebPubLink{
			Href:   page.URL,
			Type:   page.MediaType,
			Width:  page.Width,
			Height: page.Height,
		}
	}

	return manifest
}

// PageInfo 页面信息
type PageInfo struct {
	URL       string
	MediaType string
	Width     int
	Height    int
}

// GenerateEPUBManifest 生成 EPUB 格式清单
func (g *WebPubGenerator) GenerateEPUBManifest(bookID, title string, chapters []ChapterInfo, resources []ResourceInfo) *WebPubManifest {
	manifest := &WebPubManifest{
		Context: []string{
			"https://readium.org/webpub-manifest/context.jsonld",
		},
		Metadata: WebPubMetadata{
			Type:       "https://schema.org/Book",
			Title:      title,
			Identifier: bookID,
			Modified:   time.Now(),
		},
		ReadingOrder: make([]WebPubLink, len(chapters)),
		Resources:    make([]WebPubLink, len(resources)),
	}

	for i, chapter := range chapters {
		manifest.ReadingOrder[i] = WebPubLink{
			Href:  chapter.URL,
			Type:  "application/xhtml+xml",
			Title: chapter.Title,
		}
	}

	for i, res := range resources {
		manifest.Resources[i] = WebPubLink{
			Href: res.URL,
			Type: res.MediaType,
		}
	}

	return manifest
}

// ChapterInfo 章节信息
type ChapterInfo struct {
	URL   string
	Title string
}

// ResourceInfo 资源信息
type ResourceInfo struct {
	URL       string
	MediaType string
}

// ToJSON 转换为 JSON
func (g *WebPubGenerator) ToJSON(manifest *WebPubManifest) ([]byte, error) {
	return json.MarshalIndent(manifest, "", "  ")
}

// AddSelfLink 添加自引用链接
func (g *WebPubGenerator) AddSelfLink(manifest *WebPubManifest, selfURL string) {
	manifest.Links = append(manifest.Links, WebPubLink{
		Rel:  "self",
		Href: selfURL,
		Type: "application/webpub+json",
	})
}

// AddCoverLink 添加封面链接
func (g *WebPubGenerator) AddCoverLink(manifest *WebPubManifest, coverURL, mediaType string, width, height int) {
	manifest.Links = append(manifest.Links, WebPubLink{
		Rel:    "cover",
		Href:   coverURL,
		Type:   mediaType,
		Width:  width,
		Height: height,
	})
}

// GenerateTOC 生成目录
func (g *WebPubGenerator) GenerateTOC(chapters []ChapterInfo) []WebPubTOCItem {
	toc := make([]WebPubTOCItem, len(chapters))
	for i, chapter := range chapters {
		toc[i] = WebPubTOCItem{
			Href:  chapter.URL,
			Title: chapter.Title,
		}
	}
	return toc
}

// ValidateManifest 验证清单
func (g *WebPubGenerator) ValidateManifest(manifest *WebPubManifest) error {
	if manifest.Metadata.Title == "" {
		return fmt.Errorf("title is required")
	}
	if len(manifest.ReadingOrder) == 0 {
		return fmt.Errorf("readingOrder is required")
	}
	return nil
}
