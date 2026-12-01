package service

import (
	"sort"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// MetadataAggregator 元数据聚合器
// 从书籍元数据汇总生成系列元数据
type MetadataAggregator struct{}

// NewMetadataAggregator 创建元数据聚合器
func NewMetadataAggregator() *MetadataAggregator {
	return &MetadataAggregator{}
}

// AggregatedMetadata 聚合后的元数据
type AggregatedMetadata struct {
	Authors       []model.Author // 去重后的作者列表
	Tags          []string       // 去重后的标签列表
	Genres        []string       // 去重后的类型列表
	Languages     []string       // 去重后的语言列表
	Publisher     string         // 最常见的出版商
	AgeRating     *int           // 最高年龄分级
	Summary       string         // numberSort 最靠前且有内容的摘要
	SummaryNumber string         // summary 对应书籍的 number
	ReleaseDate   *time.Time     // 最早的发布日期
}

type metadataAggregateState struct {
	authorSet      map[string]model.Author
	tagSet         map[string]string
	genreSet       map[string]bool
	languageSet    map[string]bool
	publisherCount map[string]int
	maxAgeRating   *int
	minReleaseDate *time.Time
}

func newMetadataAggregateState() *metadataAggregateState {
	return &metadataAggregateState{
		authorSet:      make(map[string]model.Author),
		tagSet:         make(map[string]string),
		genreSet:       make(map[string]bool),
		languageSet:    make(map[string]bool),
		publisherCount: make(map[string]int),
	}
}

func (a *MetadataAggregator) collectAuthor(authorSet map[string]model.Author, author model.Author) {
	key := strings.ToLower(author.Name) + ":" + strings.ToLower(author.Role)
	if _, exists := authorSet[key]; exists {
		return
	}
	authorSet[key] = author
}

func (a *MetadataAggregator) collectTag(tagSet map[string]string, tag string) {
	lowerTag := strings.ToLower(tag)
	if _, exists := tagSet[lowerTag]; exists {
		return
	}
	tagSet[lowerTag] = tag
}

func (a *MetadataAggregator) applySummary(meta *model.BookMetadata, result *AggregatedMetadata) {
	if result.Summary == "" && strings.TrimSpace(meta.Summary) != "" {
		result.Summary = meta.Summary
		result.SummaryNumber = meta.Number
	}
}

func (a *MetadataAggregator) applyReleaseDate(meta *model.BookMetadata, aggregate *metadataAggregateState) {
	if meta.ReleaseDate == nil {
		return
	}
	if aggregate.minReleaseDate == nil || meta.ReleaseDate.Before(*aggregate.minReleaseDate) {
		aggregate.minReleaseDate = meta.ReleaseDate
	}
}

func (a *MetadataAggregator) collectBookMetadata(meta *model.BookMetadata, result *AggregatedMetadata, aggregate *metadataAggregateState) {
	for _, author := range meta.Authors {
		a.collectAuthor(aggregate.authorSet, author)
	}
	for _, tag := range meta.Tags {
		a.collectTag(aggregate.tagSet, tag)
	}
	a.applySummary(meta, result)
	a.applyReleaseDate(meta, aggregate)
}

func (a *MetadataAggregator) fillAuthors(result *AggregatedMetadata, authorSet map[string]model.Author) {
	for _, author := range authorSet {
		result.Authors = append(result.Authors, author)
	}
	sort.Slice(result.Authors, func(i, j int) bool {
		return result.Authors[i].Name < result.Authors[j].Name
	})
}

func (a *MetadataAggregator) fillTags(result *AggregatedMetadata, tagSet map[string]string) {
	for _, tag := range tagSet {
		result.Tags = append(result.Tags, tag)
	}
	sort.Strings(result.Tags)
}

func (a *MetadataAggregator) fillGenres(result *AggregatedMetadata, genreSet map[string]bool) {
	for genre := range genreSet {
		result.Genres = append(result.Genres, genre)
	}
	sort.Strings(result.Genres)
}

func (a *MetadataAggregator) fillLanguages(result *AggregatedMetadata, languageSet map[string]bool) {
	for language := range languageSet {
		result.Languages = append(result.Languages, language)
	}
	sort.Strings(result.Languages)
}

func (a *MetadataAggregator) fillPublisher(result *AggregatedMetadata, publisherCount map[string]int) {
	maxCount := 0
	for publisher, count := range publisherCount {
		if count > maxCount {
			maxCount = count
			result.Publisher = publisher
		}
	}
}

func (a *MetadataAggregator) sortBooksByMetadataNumberSort(books []model.Book) []model.Book {
	sorted := append([]model.Book(nil), books...)
	sort.SliceStable(sorted, func(i, j int) bool {
		leftMeta := sorted[i].Metadata
		rightMeta := sorted[j].Metadata

		switch {
		case leftMeta == nil && rightMeta == nil:
			return false
		case leftMeta == nil:
			return false
		case rightMeta == nil:
			return true
		default:
			return leftMeta.NumberSort < rightMeta.NumberSort
		}
	})
	return sorted
}

// AggregateFromBooks 从书籍列表聚合元数据
func (a *MetadataAggregator) AggregateFromBooks(books []model.Book) *AggregatedMetadata {
	if len(books) == 0 {
		return &AggregatedMetadata{}
	}

	result := &AggregatedMetadata{}
	aggregate := newMetadataAggregateState()
	sortedBooks := a.sortBooksByMetadataNumberSort(books)

	for _, book := range sortedBooks {
		if book.Metadata == nil {
			continue
		}
		a.collectBookMetadata(book.Metadata, result, aggregate)
	}

	a.fillAuthors(result, aggregate.authorSet)
	a.fillTags(result, aggregate.tagSet)
	a.fillGenres(result, aggregate.genreSet)
	a.fillLanguages(result, aggregate.languageSet)
	a.fillPublisher(result, aggregate.publisherCount)

	// 使用最高年龄分级
	result.AgeRating = aggregate.maxAgeRating

	// 使用最早发布日期
	result.ReleaseDate = aggregate.minReleaseDate

	return result
}

// MergeAuthors 合并作者列表（去重）
func (a *MetadataAggregator) MergeAuthors(existing, new []model.Author) []model.Author {
	authorSet := make(map[string]model.Author)

	// 添加现有作者
	for _, author := range existing {
		key := strings.ToLower(author.Name) + ":" + strings.ToLower(author.Role)
		authorSet[key] = author
	}

	// 添加新作者
	for _, author := range new {
		key := strings.ToLower(author.Name) + ":" + strings.ToLower(author.Role)
		if _, exists := authorSet[key]; !exists {
			authorSet[key] = author
		}
	}

	// 转换为切片
	result := make([]model.Author, 0, len(authorSet))
	for _, author := range authorSet {
		result = append(result, author)
	}

	// 排序
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result
}

// MergeTags 合并标签列表（去重）
func (a *MetadataAggregator) MergeTags(existing, new []string) []string {
	tagSet := make(map[string]string)

	for _, tag := range existing {
		tagSet[strings.ToLower(tag)] = tag
	}
	for _, tag := range new {
		lower := strings.ToLower(tag)
		if _, exists := tagSet[lower]; !exists {
			tagSet[lower] = tag
		}
	}

	result := make([]string, 0, len(tagSet))
	for _, tag := range tagSet {
		result = append(result, tag)
	}
	sort.Strings(result)

	return result
}

// GetHighestAgeRating 获取最高年龄分级
func (a *MetadataAggregator) GetHighestAgeRating(ratings []*int) *int {
	var max *int
	for _, rating := range ratings {
		if rating != nil {
			if max == nil || *rating > *max {
				max = rating
			}
		}
	}
	return max
}
