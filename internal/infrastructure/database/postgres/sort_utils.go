package postgres

import (
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ============================================================
// 排序白名单常量 (SB8)
// ============================================================

// BookSortableFields Book 可排序字段白名单
var BookSortableFields = map[string]BookSortField{
	// 标准字段
	"name":             {Column: normalizeTextExpr("b.name"), Table: "book"},
	"series":           {Column: normalizeTextExpr("COALESCE(NULLIF(sm.title_sort, ''), s.name)"), Table: "series_metadata"},
	"seriesId":         {Column: "b.series_id", Table: "book"},
	"series_id":        {Column: "b.series_id", Table: "book"},
	"title":            {Column: normalizeTextExpr("bm.title"), Table: "book_metadata"},
	"numberSort":       {Column: "COALESCE(bm.number_sort, b.number)", Table: "book"},
	"number_sort":      {Column: "COALESCE(bm.number_sort, b.number)", Table: "book"},
	"releaseDate":      {Column: "bm.release_date", Table: "book_metadata"},
	"release_date":     {Column: "bm.release_date", Table: "book_metadata"},
	"fileSize":         {Column: "b.file_size", Table: "book"},
	"file_size":        {Column: "b.file_size", Table: "book"},
	"fileHash":         {Column: "b.file_hash", Table: "book"},
	"file_hash":        {Column: "b.file_hash", Table: "book"},
	"created":          {Column: "b.created_at", Table: "book"},
	"createdAt":        {Column: "b.created_at", Table: "book"},
	"created_at":       {Column: "b.created_at", Table: "book"},
	"createdDate":      {Column: "b.created_at", Table: "book"},
	"lastModified":     {Column: "b.file_last_modified", Table: "book"},
	"updatedAt":        {Column: "b.updated_at", Table: "book"},
	"updated_at":       {Column: "b.updated_at", Table: "book"},
	"lastModifiedDate": {Column: "b.file_last_modified", Table: "book"},
	"url":              {Column: "b.url", Table: "book"},
	"size":             {Column: "b.file_size", Table: "book"},
	"media.status":     {Column: "m.status", Table: "media"},
	"media.comment":    {Column: "m.comment", Table: "media"},
	"mediaType":        {Column: "m.media_type", Table: "media"},
	"media_type":       {Column: "m.media_type", Table: "media"},
	"pageCount":        {Column: "m.page_count", Table: "media"},
	"pagesCount":       {Column: "m.page_count", Table: "media"},
	"page_count":       {Column: "m.page_count", Table: "media"},
	"pages_count":      {Column: "m.page_count", Table: "media"},
	"random":           {Column: "RANDOM()", Table: ""},
	// 完整路径字段（兼容前端）
	"metadata.title":        {Column: normalizeTextExpr("bm.title"), Table: "book_metadata"},
	"metadata.numberSort":   {Column: "COALESCE(bm.number_sort, b.number)", Table: "book"},
	"metadata.number_sort":  {Column: "COALESCE(bm.number_sort, b.number)", Table: "book"},
	"metadata.releaseDate":  {Column: "bm.release_date", Table: "book_metadata"},
	"metadata.release_date": {Column: "bm.release_date", Table: "book_metadata"},
	"media.mediaType":       {Column: "m.media_type", Table: "media"},
	"media.media_type":      {Column: "m.media_type", Table: "media"},
	"media.pageCount":       {Column: "m.page_count", Table: "media"},
	"media.pagesCount":      {Column: "m.page_count", Table: "media"},
	"media.page_count":      {Column: "m.page_count", Table: "media"},
	"media.pages_count":     {Column: "m.page_count", Table: "media"},
	// 阅读进度字段
	"readProgress.lastModified": {Column: "rp.updated_at", Table: "read_progress"},
	"readProgress.readDate":     {Column: "rp.read_date", Table: "read_progress"},
	"read_progress.read_date":   {Column: "rp.read_date", Table: "read_progress"},
}

// SeriesSortableFields Series 可排序字段白名单
var SeriesSortableFields = map[string]SeriesSortField{
	// 标准字段
	"name":                      {Column: normalizeTextExpr("s.name"), Table: "series"},
	"title":                     {Column: normalizeTextExpr("COALESCE(NULLIF(sm.title_sort, ''), s.name)"), Table: "series_metadata"},
	"titleSort":                 {Column: normalizeTextExpr("COALESCE(NULLIF(sm.title_sort, ''), s.name)"), Table: "series_metadata"},
	"title_sort":                {Column: normalizeTextExpr("COALESCE(NULLIF(sm.title_sort, ''), s.name)"), Table: "series_metadata"},
	"created":                   {Column: "s.created_at", Table: "series"},
	"createdAt":                 {Column: "s.created_at", Table: "series"},
	"created_at":                {Column: "s.created_at", Table: "series"},
	"createdDate":               {Column: "s.created_at", Table: "series"},
	"updatedAt":                 {Column: "s.updated_at", Table: "series"},
	"updated_at":                {Column: "s.updated_at", Table: "series"},
	"lastModifiedDate":          {Column: "s.file_last_modified", Table: "series"},
	"bookCount":                 {Column: "s.book_count", Table: "series"},
	"booksCount":                {Column: "s.book_count", Table: "series"},
	"book_count":                {Column: "s.book_count", Table: "series"},
	"books_count":               {Column: "s.book_count", Table: "series"},
	"lastModified":              {Column: "s.file_last_modified", Table: "series"},
	"fileModified":              {Column: "s.file_last_modified", Table: "series"},
	"readDate":                  {Column: "bma.release_date", Table: "book_metadata_aggregation"},
	"booksMetadata.releaseDate": {Column: "bma.release_date", Table: "book_metadata_aggregation"},
	"releaseDate":               {Column: "bma.release_date", Table: "book_metadata_aggregation"},
	"release_date":              {Column: "bma.release_date", Table: "book_metadata_aggregation"},
	"random":                    {Column: "RANDOM()", Table: ""},
	// 完整路径字段（兼容前端）
	"metadata.title":      {Column: normalizeTextExpr("COALESCE(NULLIF(sm.title_sort, ''), s.name)"), Table: "series_metadata"},
	"metadata.titleSort":  {Column: normalizeTextExpr("COALESCE(NULLIF(sm.title_sort, ''), s.name)"), Table: "series_metadata"},
	"metadata.title_sort": {Column: normalizeTextExpr("COALESCE(NULLIF(sm.title_sort, ''), s.name)"), Table: "series_metadata"},
}

// ============================================================
// 排序字段类型
// ============================================================

// BookSortField Book 排序字段定义
type BookSortField struct {
	Column string // SQL 列名或表达式
	Table  string // 所属表名（用于确定 JOIN）
}

// SeriesSortField Series 排序字段定义
type SeriesSortField struct {
	Column string // SQL 列名或表达式
	Table  string // 所属表名（用于确定 JOIN）
}

// ============================================================
// 排序构建器 (SB8)
// ============================================================

// SortBuilder 统一排序构建器
type SortBuilder struct {
	bookDefaultFields   []string
	seriesDefaultFields []string
}

// NewSortBuilder 创建排序构建器
func NewSortBuilder() *SortBuilder {
	return &SortBuilder{
		bookDefaultFields:   []string{"COALESCE(bm.number_sort, b.number)", normalizeTextExpr("b.name")},
		seriesDefaultFields: []string{normalizeTextExpr("COALESCE(NULLIF(sm.title_sort, ''), s.name)"), normalizeTextExpr("s.name")},
	}
}

// BuildBookOrderBy 构建 Book ORDER BY 子句
func (b *SortBuilder) BuildBookOrderBy(sorts []model.Sort, useDistinct bool) string {
	if len(sorts) == 0 {
		return " ORDER BY " + strings.Join(b.bookDefaultFields, ", ") + " ASC"
	}

	var orderClauses []string
	for _, s := range sorts {
		field, ok := BookSortableFields[s.Property]
		if !ok {
			// 未知字段使用默认值
			continue
		}

		direction := b.normalizeDirection(s.Direction)
		orderClauses = append(orderClauses, field.Column+" "+direction)
	}

	if len(orderClauses) == 0 {
		return " ORDER BY " + strings.Join(b.bookDefaultFields, ", ") + " ASC"
	}

	return " ORDER BY " + strings.Join(orderClauses, ", ")
}

// BuildSeriesOrderBy 构建 Series ORDER BY 子句
func (b *SortBuilder) BuildSeriesOrderBy(sorts []model.Sort) string {
	if len(sorts) == 0 {
		return " ORDER BY " + strings.Join(b.seriesDefaultFields, ", ") + " ASC"
	}

	var orderClauses []string
	for _, s := range sorts {
		field, ok := SeriesSortableFields[s.Property]
		if !ok {
			// 未知字段使用默认值
			continue
		}

		direction := b.normalizeDirection(s.Direction)
		orderClause := field.Column + " " + direction
		orderClauses = append(orderClauses, orderClause)
	}

	if len(orderClauses) == 0 {
		return " ORDER BY " + strings.Join(b.seriesDefaultFields, ", ") + " ASC"
	}

	return " ORDER BY " + strings.Join(orderClauses, ", ")
}

// normalizeDirection 规范化排序方向
func (b *SortBuilder) normalizeDirection(direction string) string {
	if strings.ToUpper(direction) == "DESC" {
		return "DESC"
	}
	return "ASC"
}

// GetRequiredJoinsForBookSort 获取 Book 排序所需的 JOIN
func (b *SortBuilder) GetRequiredJoinsForBookSort(sorts []model.Sort) []RequiredJoin {
	if len(sorts) == 0 {
		// 默认排序需要 book_metadata JOIN
		return []RequiredJoin{BookMetadataJoin{}}
	}

	joins := make(map[string]RequiredJoin)
	for _, s := range sorts {
		field, ok := BookSortableFields[s.Property]
		if !ok {
			continue
		}

		switch field.Table {
		case "book_metadata":
			joins["book_metadata"] = BookMetadataJoin{}
		case "media":
			joins["media"] = MediaJoin{}
		case "read_progress":
			joins["read_progress"] = ReadProgressJoin{}
		}
	}

	result := make([]RequiredJoin, 0, len(joins))
	for _, j := range joins {
		result = append(result, j)
	}
	return result
}

// GetRequiredJoinsForSeriesSort 获取 Series 排序所需的 JOIN
func (b *SortBuilder) GetRequiredJoinsForSeriesSort(sorts []model.Sort) []RequiredJoin {
	if len(sorts) == 0 {
		// 默认排序需要 series_metadata JOIN
		return []RequiredJoin{SeriesMetadataJoin{}}
	}

	joins := make(map[string]RequiredJoin)
	for _, s := range sorts {
		field, ok := SeriesSortableFields[s.Property]
		if !ok {
			continue
		}

		// Series 排序目前只需要 series_metadata
		if field.Table == "series_metadata" {
			joins["series_metadata"] = SeriesMetadataJoin{}
		}
	}

	result := make([]RequiredJoin, 0, len(joins))
	for _, j := range joins {
		result = append(result, j)
	}
	return result
}

// ============================================================
// 特殊排序类型 (SB10)
// ============================================================

// RandomSort 随机排序
type RandomSort struct {
	Seed string // 可选的随机种子
}

// IsRandomSort 判断是否为随机排序
func IsRandomSort(sorts []model.Sort) bool {
	for _, s := range sorts {
		if strings.EqualFold(s.Property, "random") {
			return true
		}
	}
	return false
}

// BuildRandomOrderBy 构建随机排序 ORDER BY 子句
func BuildRandomOrderBy(seed string) string {
	if seed != "" {
		escapedSeed := strings.ReplaceAll(seed, "'", "''")
		return " ORDER BY md5('" + escapedSeed + "' || b.id) ASC"
	}
	return " ORDER BY random() ASC"
}

// RelevanceSort 全文搜索相关性排序
type RelevanceSort struct {
	SearchTerm string // 搜索词
}

// BuildRelevanceOrderBy 构建相关性排序 ORDER BY 子句
// 注意：需要配合 tsvector 使用
func BuildRelevanceOrderBy(searchTerm string, useSeries bool) string {
	if searchTerm == "" {
		return ""
	}

	// 使用 PostgreSQL 的 ts_rank 和 ts_headline 进行相关性排序
	if useSeries {
		return ` ORDER BY (
			ts_rank(to_tsvector('simple', COALESCE(sm.title, '')), to_tsvector('simple', $1)) +
			ts_rank(to_tsvector('simple', COALESCE(sm.summary, '')), to_tsvector('simple', $1)) * 0.5
		) DESC`
	}

	return ` ORDER BY (
		ts_rank(to_tsvector('simple', COALESCE(bm.title, '')), to_tsvector('simple', $1)) +
		ts_rank(to_tsvector('simple', COALESCE(bm.summary, '')), to_tsvector('simple', $1)) * 0.5
	) DESC`
}
