package dto

import (
	"encoding/json"
	"fmt"
)

// MylarStatus Mylar 系列状态枚举
type MylarStatus string

const (
	// MylarStatusEnded 已完结
	MylarStatusEnded MylarStatus = "Ended"
	// MylarStatusContinuing 连载中
	MylarStatusContinuing MylarStatus = "Continuing"
)

// IsValid 检查状态是否有效
func (s MylarStatus) IsValid() bool {
	switch s {
	case MylarStatusEnded, MylarStatusContinuing:
		return true
	default:
		return false
	}
}

// MylarAgeRating Mylar 年龄分级枚举
type MylarAgeRating string

const (
	// MylarAgeRatingAll 全年龄
	MylarAgeRatingAll MylarAgeRating = "All"
	// MylarAgeRatingNine 9+
	MylarAgeRatingNine MylarAgeRating = "9+"
	// MylarAgeRatingTwelve 12+
	MylarAgeRatingTwelve MylarAgeRating = "12+"
	// MylarAgeRatingFifteen 15+
	MylarAgeRatingFifteen MylarAgeRating = "15+"
	// MylarAgeRatingSeventeen 17+
	MylarAgeRatingSeventeen MylarAgeRating = "17+"
	// MylarAgeRatingAdult 成人
	MylarAgeRatingAdult MylarAgeRating = "Adult"
)

// ToAgeRatingInt 转换为年龄数值
func (r MylarAgeRating) ToAgeRatingInt() *int {
	var age int
	switch r {
	case MylarAgeRatingAll:
		age = 0
	case MylarAgeRatingNine:
		age = 9
	case MylarAgeRatingTwelve:
		age = 12
	case MylarAgeRatingFifteen:
		age = 15
	case MylarAgeRatingSeventeen:
		age = 17
	case MylarAgeRatingAdult:
		age = 18
	default:
		return nil
	}
	return &age
}

// IsValid 检查年龄分级是否有效
func (r MylarAgeRating) IsValid() bool {
	switch r {
	case MylarAgeRatingAll, MylarAgeRatingNine, MylarAgeRatingTwelve,
		MylarAgeRatingFifteen, MylarAgeRatingSeventeen, MylarAgeRatingAdult:
		return true
	default:
		return false
	}
}

// MylarMetadata Mylar 系列元数据
type MylarMetadata struct {
	// Type 类型 (如 "comicSeries")
	Type string `json:"type"`
	// Publisher 出版商
	Publisher string `json:"publisher"`
	// Imprint 印记/子品牌
	Imprint *string `json:"imprint,omitempty"`
	// Name 系列名称
	Name string `json:"name"`
	// ComicID 漫画 ID (可能来自 "comicid" 或 "cid")
	ComicID string `json:"comicid"`
	// Year 出版年份
	Year int `json:"year"`
	// DescriptionText 纯文本描述
	DescriptionText *string `json:"description_text,omitempty"`
	// DescriptionFormatted 格式化描述 (可能包含 HTML)
	DescriptionFormatted *string `json:"description_formatted,omitempty"`
	// Volume 卷号
	Volume *int `json:"volume,omitempty"`
	// BookType 书籍类型 (如 "TPB", "HC")
	BookType string `json:"booktype"`
	// AgeRating 年龄分级
	AgeRating *MylarAgeRating `json:"age_rating,omitempty"`
	// ComicImage 封面图片 URL
	ComicImage string `json:"comic_image"`
	// TotalIssues 总期数
	TotalIssues int `json:"total_issues"`
	// PublicationRun 出版期间 (如 "2020 - Present")
	PublicationRun string `json:"publication_run"`
	// Status 状态
	Status MylarStatus `json:"status"`
}

// UnmarshalJSON 自定义 JSON 反序列化，处理 cid 别名
func (m *MylarMetadata) UnmarshalJSON(data []byte) error {
	type Alias MylarMetadata
	aux := &struct {
		CID        string `json:"cid"`
		ComicImage string `json:"ComicImage"`
		*Alias
	}{
		Alias: (*Alias)(m),
	}

	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}

	// 如果 comicid 为空但 cid 有值，使用 cid
	if m.ComicID == "" && aux.CID != "" {
		m.ComicID = aux.CID
	}

	// 处理 ComicImage 大写形式
	if m.ComicImage == "" && aux.ComicImage != "" {
		m.ComicImage = aux.ComicImage
	}

	return nil
}

// GetDescription 获取描述，优先返回格式化版本
func (m *MylarMetadata) GetDescription() string {
	if m.DescriptionFormatted != nil && *m.DescriptionFormatted != "" {
		return *m.DescriptionFormatted
	}
	if m.DescriptionText != nil {
		return *m.DescriptionText
	}
	return ""
}

// GetEffectiveTitle 获取有效标题，考虑卷号
func (m *MylarMetadata) GetEffectiveTitle() string {
	if m.Volume == nil || *m.Volume <= 1 {
		return m.Name
	}
	return fmt.Sprintf("%s (%d)", m.Name, m.Year)
}

// MylarSeries Mylar series.json 根结构
type MylarSeries struct {
	Metadata MylarMetadata `json:"metadata"`
}

// ParseMylarSeries 解析 Mylar series.json 文件内容
func ParseMylarSeries(data []byte) (*MylarSeries, error) {
	var series MylarSeries
	if err := json.Unmarshal(data, &series); err != nil {
		return nil, fmt.Errorf("failed to parse Mylar series.json: %w", err)
	}
	return &series, nil
}
