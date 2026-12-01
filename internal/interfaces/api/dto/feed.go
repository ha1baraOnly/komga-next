package dto

import "time"

// JsonFeedDTO JSON Feed 标准格式 DTO - 匹配 Kotlin JsonFeedDto
type JsonFeedDTO struct {
	Version     string            `json:"version"`
	Title       string            `json:"title"`
	HomePageURL *string           `json:"home_page_url,omitempty"`
	Description *string           `json:"description,omitempty"`
	Items       []JsonFeedItemDTO `json:"items"`
}

// JsonFeedItemDTO JSON Feed 项目 DTO
type JsonFeedItemDTO struct {
	ID             string                     `json:"id"`
	URL            *string                    `json:"url,omitempty"`
	Title          *string                    `json:"title,omitempty"`
	Summary        *string                    `json:"summary,omitempty"`
	ContentHTML    *string                    `json:"content_html,omitempty"`
	DateModified   *time.Time                 `json:"date_modified,omitempty"`
	Author         *JsonFeedAuthorDTO         `json:"author,omitempty"`
	Tags           []string                   `json:"tags,omitempty"`
	KomgaExtension *JsonFeedKomgaExtensionDTO `json:"_komga,omitempty"`
}

// JsonFeedAuthorDTO JSON Feed 作者 DTO
type JsonFeedAuthorDTO struct {
	Name *string `json:"name,omitempty"`
	URL  *string `json:"url,omitempty"`
}

// JsonFeedKomgaExtensionDTO Komga 扩展字段 DTO
type JsonFeedKomgaExtensionDTO struct {
	Read bool `json:"read"`
}

// GithubReleaseDTO Github 发布信息 DTO - 匹配 Kotlin GithubReleaseDto
// 注意: 使用 snake_case JSON tag 匹配 Github API
type GithubReleaseDTO struct {
	HTMLUrl     string    `json:"html_url"`
	TagName     string    `json:"tag_name"`
	PublishedAt time.Time `json:"published_at"`
	Body        string    `json:"body"`
	Prerelease  bool      `json:"prerelease"`
}

// NewJsonFeedDTO 创建新的 JSON Feed DTO
func NewJsonFeedDTO(title string, homePageURL *string, description *string) JsonFeedDTO {
	return JsonFeedDTO{
		Version:     "https://jsonfeed.org/version/1.1",
		Title:       title,
		HomePageURL: homePageURL,
		Description: description,
		Items:       []JsonFeedItemDTO{},
	}
}

// AddItem 添加 Feed 项目
func (f *JsonFeedDTO) AddItem(item JsonFeedItemDTO) {
	f.Items = append(f.Items, item)
}

// NewJsonFeedItemDTO 创建新的 JSON Feed 项目
func NewJsonFeedItemDTO(id string, title, url *string, dateModified *time.Time) JsonFeedItemDTO {
	return JsonFeedItemDTO{
		ID:           id,
		Title:        title,
		URL:          url,
		DateModified: dateModified,
		Tags:         []string{},
	}
}

// WithSummary 设置摘要
func (i JsonFeedItemDTO) WithSummary(summary string) JsonFeedItemDTO {
	i.Summary = &summary
	return i
}

// WithContentHTML 设置 HTML 内容
func (i JsonFeedItemDTO) WithContentHTML(content string) JsonFeedItemDTO {
	i.ContentHTML = &content
	return i
}

// WithAuthor 设置作者
func (i JsonFeedItemDTO) WithAuthor(name, url *string) JsonFeedItemDTO {
	i.Author = &JsonFeedAuthorDTO{Name: name, URL: url}
	return i
}

// WithKomgaExtension 设置 Komga 扩展
func (i JsonFeedItemDTO) WithKomgaExtension(read bool) JsonFeedItemDTO {
	i.KomgaExtension = &JsonFeedKomgaExtensionDTO{Read: read}
	return i
}
