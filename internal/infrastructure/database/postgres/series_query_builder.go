package postgres

import (
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ============================================================
// SeriesQueryBuilder (SB7)
// 将 SeriesCond 转换为 SQL WHERE 子句
// ============================================================

// SeriesQueryBuilder Series 查询构建器
type SeriesQueryBuilder struct {
	userID string              // 当前用户 ID（用于 ReadProgress JOIN）
	pm     *PlaceholderManager // 占位符管理器
}

// NewSeriesQueryBuilder 创建 Series 查询构建器
func NewSeriesQueryBuilder(userID string) *SeriesQueryBuilder {
	return &SeriesQueryBuilder{
		userID: userID,
		pm:     NewPlaceholderManager(1),
	}
}

// Build 构建查询条件
func (b *SeriesQueryBuilder) Build(cond model.SeriesCond) QueryResult {
	if cond == nil {
		return QueryResult{}
	}

	joins := NewJoinSet()
	whereSQL, args := b.buildCondition(cond, joins)

	return QueryResult{
		WhereClause: whereSQL,
		Args:        args,
		Joins:       joins.ToSlice("s"),
		UseDistinct: !joins.IsEmpty(),
	}
}

// buildCondition 递归构建条件
func (b *SeriesQueryBuilder) buildCondition(cond model.SeriesCond, joins JoinSet) (string, []interface{}) {
	if cond == nil {
		return "", nil
	}

	if sql, args, ok := b.buildConditionGroupOne(cond, joins); ok {
		return sql, args
	}
	if sql, args, ok := b.buildConditionGroupTwo(cond, joins); ok {
		return sql, args
	}
	return b.buildConditionGroupThree(cond, joins)
}

func (b *SeriesQueryBuilder) buildConditionGroupOne(cond model.SeriesCond, joins JoinSet) (string, []interface{}, bool) {
	switch c := cond.(type) {
	case *model.SeriesAllOf:
		sql, args := b.buildAllOf(c, joins)
		return sql, args, true
	case *model.SeriesAnyOf:
		sql, args := b.buildAnyOf(c, joins)
		return sql, args, true
	case *model.LibraryIdCondition:
		sql, args := TranslateEqualityOp("s.library_id", c.Operator, b.pm.Next())
		return sql, args, true
	case *model.CollectionIdCondition:
		sql, args := b.buildCollectionIdCondition(c, joins)
		return sql, args, true
	case *model.TitleCondition:
		joins.Add(SeriesMetadataJoin{})
		sql, args := TranslateStringOp("sm.title", c.Operator, b.pm.Next())
		return sql, args, true
	case *model.TitleSortCondition:
		joins.Add(SeriesMetadataJoin{})
		sql, args := TranslateStringOp("sm.title_sort", c.Operator, b.pm.Next())
		return sql, args, true
	case *model.TagCondition:
		joins.Add(SeriesMetadataJoin{})
		sql, args := b.buildSeriesTagCondition(c)
		return sql, args, true
	case *model.AuthorCondition:
		sql, args := b.buildSeriesAuthorCondition(c)
		return sql, args, true
	case *model.GenreCondition:
		joins.Add(SeriesMetadataJoin{})
		sql, args := b.buildGenreCondition(c)
		return sql, args, true
	default:
		return "", nil, false
	}
}

func (b *SeriesQueryBuilder) buildConditionGroupTwo(cond model.SeriesCond, joins JoinSet) (string, []interface{}, bool) {
	switch c := cond.(type) {
	case *model.PublisherCondition:
		joins.Add(SeriesMetadataJoin{})
		sql, args := b.buildPublisherCondition(c)
		return sql, args, true
	case *model.LanguageCondition:
		joins.Add(SeriesMetadataJoin{})
		sql, args := b.buildLanguageCondition(c)
		return sql, args, true
	case *model.ReleaseDateCondition:
		joins.Add(BookMetadataAggregationJoin{})
		sql, args := TranslateDateOp("bma.release_date", c.Operator, b.pm.NextFunc())
		return sql, args, true
	case *model.OneShotCondition:
		sql, args := TranslateBooleanOp("s.one_shot", c.Operator)
		return sql, args, true
	case *model.DeletedCondition:
		sql, args := TranslateDeletedOp("s", c.Operator)
		return sql, args, true
	case *model.CompleteCondition:
		sql, args := b.buildCompleteCondition(c, joins)
		return sql, args, true
	case *model.AgeRatingCondition:
		joins.Add(SeriesMetadataJoin{})
		sql, args := b.buildAgeRatingCondition(c)
		return sql, args, true
	case *model.SeriesStatusCondition:
		joins.Add(SeriesMetadataJoin{})
		sql, args := b.buildSeriesStatusCondition(c)
		return sql, args, true
	default:
		return "", nil, false
	}
}

func (b *SeriesQueryBuilder) buildConditionGroupThree(cond model.SeriesCond, joins JoinSet) (string, []interface{}) {
	switch c := cond.(type) {
	case *model.ReadStatusCondition:
		return b.buildReadStatusCondition(c, joins)
	case *model.SharingLabelCondition:
		joins.Add(SeriesMetadataJoin{})
		return b.buildSharingLabelCondition(c)
	default:
		return "", nil
	}
}

// buildAllOf 构建 AND 组合条件
func (b *SeriesQueryBuilder) buildAllOf(c *model.SeriesAllOf, joins JoinSet) (string, []interface{}) {
	return BuildAllOf(c.Conditions, joins, b.buildCondition)
}

// buildAnyOf 构建 OR 组合条件
func (b *SeriesQueryBuilder) buildAnyOf(c *model.SeriesAnyOf, joins JoinSet) (string, []interface{}) {
	return BuildAnyOf(c.Conditions, joins, b.buildCondition)
}

// ============================================================
// 复杂条件构建方法
// ============================================================

// buildCollectionIdCondition 构建 Collection ID 条件
func (b *SeriesQueryBuilder) buildCollectionIdCondition(c *model.CollectionIdCondition, joins JoinSet) (string, []interface{}) {
	placeholder := b.pm.Next()
	if c.Operator.Operator == model.OpIs {
		// IS 条件需要动态 JOIN（用于排序）
		join := CollectionJoin{CollectionID: c.Operator.Value}
		joins.Add(join)
		return fmt.Sprintf("%s.collection_id = %s", join.Alias(), placeholder), []interface{}{c.Operator.Value}
	}
	// NOT EXISTS also keeps null legacy member IDs from denying unrelated series.
	return fmt.Sprintf("NOT EXISTS (SELECT 1 FROM %s cs_excluded WHERE cs_excluded.collection_id = %s AND cs_excluded.series_id = s.id)", collectionSeriesRelation, placeholder), []interface{}{c.Operator.Value}
}

// buildSeriesTagCondition 构建 Series 标签条件
// 注意: 此条件查询两个来源:
// 1. series_metadata.tags JSON 数组 (直接设置在系列上的标签)
// 2. book_metadata_aggregation_tag 表 (从所有书籍聚合的标签)
func (b *SeriesQueryBuilder) buildSeriesTagCondition(c *model.TagCondition) (string, []interface{}) {
	op := c.Operator
	switch op.Operator {
	case model.OpIsNull:
		// 没有任何标签：series_metadata.tags 为空或 NULL，且 book_metadata_aggregation_tag 中没有记录
		return `(
			(sm.tags IS NULL OR jsonb_array_length(convert_from(sm.tags, 'UTF8')::jsonb) = 0)
			AND NOT EXISTS (SELECT 1 FROM book_metadata_aggregation_tag bmat WHERE bmat.series_id = s.id)
		)`, nil
	case model.OpIsNotNull:
		// 有标签：series_metadata.tags 非空，或 book_metadata_aggregation_tag 中有记录
		return `(
			(sm.tags IS NOT NULL AND jsonb_array_length(convert_from(sm.tags, 'UTF8')::jsonb) > 0)
			OR EXISTS (SELECT 1 FROM book_metadata_aggregation_tag bmat WHERE bmat.series_id = s.id)
		)`, nil
	case model.OpIs:
		if op.Value != nil {
			placeholder := b.pm.Next()
			placeholder2 := b.pm.Next()
			// 匹配指定标签（大小写不敏感）
			return fmt.Sprintf(`(
				(sm.tags IS NOT NULL AND EXISTS (
					SELECT 1
					FROM jsonb_array_elements_text(COALESCE(convert_from(sm.tags, 'UTF8')::jsonb, '[]'::jsonb)) AS tag(value)
					WHERE %s = %s
				))
				OR EXISTS (SELECT 1 FROM book_metadata_aggregation_tag bmat WHERE bmat.series_id = s.id AND %s = %s)
			)`,
				normalizeTextExpr("tag.value"),
				normalizeTextPlaceholder(placeholder),
				normalizeTextExpr("bmat.tag"),
				normalizeTextPlaceholder(placeholder2),
			), []interface{}{*op.Value, *op.Value}
		}
	case model.OpIsNot:
		if op.Value != nil {
			placeholder := b.pm.Next()
			placeholder2 := b.pm.Next()
			// 不匹配指定标签（大小写不敏感）
			return fmt.Sprintf(`(
				(sm.tags IS NULL OR NOT EXISTS (
					SELECT 1
					FROM jsonb_array_elements_text(COALESCE(convert_from(sm.tags, 'UTF8')::jsonb, '[]'::jsonb)) AS tag(value)
					WHERE %s = %s
				))
				AND NOT EXISTS (SELECT 1 FROM book_metadata_aggregation_tag bmat WHERE bmat.series_id = s.id AND %s = %s)
			)`,
				normalizeTextExpr("tag.value"),
				normalizeTextPlaceholder(placeholder),
				normalizeTextExpr("bmat.tag"),
				normalizeTextPlaceholder(placeholder2),
			), []interface{}{*op.Value, *op.Value}
		}
	}
	return "", nil
}

// buildSeriesAuthorCondition 构建 Series 作者条件（使用聚合表）
func (b *SeriesQueryBuilder) buildSeriesAuthorCondition(c *model.AuthorCondition) (string, []interface{}) {
	op := c.Operator
	author := op.Value

	var conditions []string
	var args []interface{}

	// 作者名称条件
	if author.HasName() {
		placeholder := b.pm.Next()
		conditions = append(conditions, fmt.Sprintf("%s = %s", normalizeTextExpr("bmaa.name"), normalizeTextPlaceholder(placeholder)))
		args = append(args, *author.Name)
	}

	// 作者角色条件
	if author.HasRole() {
		placeholder := b.pm.Next()
		conditions = append(conditions, fmt.Sprintf("%s = %s", normalizeTextExpr("bmaa.role"), normalizeTextPlaceholder(placeholder)))
		args = append(args, *author.Role)
	}

	if len(conditions) == 0 {
		return "", nil
	}

	innerWhere := strings.Join(conditions, " AND ")
	if op.Operator == model.OpIs {
		return fmt.Sprintf("EXISTS (SELECT 1 FROM book_metadata_aggregation_author bmaa WHERE bmaa.series_id = s.id AND %s)", innerWhere), args
	}
	return fmt.Sprintf("NOT EXISTS (SELECT 1 FROM book_metadata_aggregation_author bmaa WHERE bmaa.series_id = s.id AND %s)", innerWhere), args
}

// buildGenreCondition 构建类型条件（使用 JSON 查询）
// genres 存储在 series_metadata.genres JSON 数组中
func (b *SeriesQueryBuilder) buildGenreCondition(c *model.GenreCondition) (string, []interface{}) {
	op := c.Operator
	switch op.Operator {
	case model.OpIsNull:
		return `(sm.genres IS NULL OR jsonb_array_length(convert_from(sm.genres, 'UTF8')::jsonb) = 0)`, nil
	case model.OpIsNotNull:
		return `(sm.genres IS NOT NULL AND jsonb_array_length(convert_from(sm.genres, 'UTF8')::jsonb) > 0)`, nil
	case model.OpIs:
		if op.Value != nil {
			placeholder := b.pm.Next()
			return fmt.Sprintf(`(
				sm.genres IS NOT NULL
				AND EXISTS (
					SELECT 1
					FROM jsonb_array_elements_text(COALESCE(convert_from(sm.genres, 'UTF8')::jsonb, '[]'::jsonb)) AS genre(value)
					WHERE %s = %s
				)
			)`, normalizeTextExpr("genre.value"), normalizeTextPlaceholder(placeholder)), []interface{}{*op.Value}
		}
	case model.OpIsNot:
		if op.Value != nil {
			placeholder := b.pm.Next()
			return fmt.Sprintf(`(
				sm.genres IS NULL
				OR NOT EXISTS (
					SELECT 1
					FROM jsonb_array_elements_text(COALESCE(convert_from(sm.genres, 'UTF8')::jsonb, '[]'::jsonb)) AS genre(value)
					WHERE %s = %s
				)
			)`, normalizeTextExpr("genre.value"), normalizeTextPlaceholder(placeholder)), []interface{}{*op.Value}
		}
	}
	return "", nil
}

// buildPublisherCondition 构建出版商条件
func (b *SeriesQueryBuilder) buildPublisherCondition(c *model.PublisherCondition) (string, []interface{}) {
	return TranslateEqualityOpIgnoreCase("sm.publisher", c.Operator, b.pm.Next())
}

// buildLanguageCondition 构建语言条件
func (b *SeriesQueryBuilder) buildLanguageCondition(c *model.LanguageCondition) (string, []interface{}) {
	return TranslateEqualityOpIgnoreCase("sm.language", c.Operator, b.pm.Next())
}

// buildCompleteCondition 构建完结状态条件
func (b *SeriesQueryBuilder) buildCompleteCondition(c *model.CompleteCondition, joins JoinSet) (string, []interface{}) {
	joins.Add(SeriesMetadataJoin{})
	// 完结 = total_book_count 等于实际书籍数量（对齐 Komga）
	if c.Operator.Operator == model.OpIsTrue {
		return `sm.total_book_count IS NOT NULL AND sm.total_book_count = s.book_count`, nil
	}
	return `sm.total_book_count IS NOT NULL AND sm.total_book_count != s.book_count`, nil
}

// buildAgeRatingCondition 构建年龄评级条件
func (b *SeriesQueryBuilder) buildAgeRatingCondition(c *model.AgeRatingCondition) (string, []interface{}) {
	return TranslateNumericNullableOp("sm.age_rating", c.Operator, b.pm.NextFunc())
}

// buildSeriesStatusCondition 构建系列状态条件
func (b *SeriesQueryBuilder) buildSeriesStatusCondition(c *model.SeriesStatusCondition) (string, []interface{}) {
	placeholder := b.pm.Next()
	if c.Operator.Operator == model.OpIs {
		return fmt.Sprintf("sm.status = %s", placeholder), []interface{}{string(c.Operator.Value)}
	}
	return fmt.Sprintf("sm.status != %s", placeholder), []interface{}{string(c.Operator.Value)}
}

// buildReadStatusCondition 构建阅读状态条件
func (b *SeriesQueryBuilder) buildReadStatusCondition(c *model.ReadStatusCondition, joins JoinSet) (string, []interface{}) {
	if b.userID == "" {
		return "1 = 0", nil
	}

	joins.Add(SeriesReadProgressJoin{UserID: b.userID})
	status := c.Operator.Value
	if c.Operator.Operator == model.OpIs {
		switch status {
		case model.ReadStatusUnread:
			return "rps.read_count IS NULL", nil
		case model.ReadStatusRead:
			return "rps.read_count = s.book_count", nil
		case model.ReadStatusInProgress:
			return "rps.read_count != s.book_count", nil
		default:
			return "", nil
		}
	}

	switch status {
	case model.ReadStatusUnread:
		return "rps.read_count IS NOT NULL", nil
	case model.ReadStatusRead:
		return "(rps.read_count != s.book_count OR rps.read_count IS NULL)", nil
	case model.ReadStatusInProgress:
		return "(rps.read_count = s.book_count OR rps.read_count IS NULL)", nil
	default:
		return "", nil
	}
}

// buildSharingLabelCondition 构建分享标签条件（使用 JSON 查询）
// sharing_labels 存储在 series_metadata.sharing_labels JSON 数组中
func (b *SeriesQueryBuilder) buildSharingLabelCondition(c *model.SharingLabelCondition) (string, []interface{}) {
	op := c.Operator
	switch op.Operator {
	case model.OpIsNull:
		return `(sm.sharing_labels IS NULL OR jsonb_array_length(convert_from(sm.sharing_labels, 'UTF8')::jsonb) = 0)`, nil
	case model.OpIsNotNull:
		return `(sm.sharing_labels IS NOT NULL AND jsonb_array_length(convert_from(sm.sharing_labels, 'UTF8')::jsonb) > 0)`, nil
	case model.OpIs:
		if op.Value != nil {
			placeholder := b.pm.Next()
			return fmt.Sprintf(`(
				sm.sharing_labels IS NOT NULL
				AND EXISTS (
					SELECT 1
					FROM jsonb_array_elements_text(COALESCE(convert_from(sm.sharing_labels, 'UTF8')::jsonb, '[]'::jsonb)) AS label(value)
					WHERE %s = %s
				)
			)`, normalizeTextExpr("label.value"), normalizeTextPlaceholder(placeholder)), []interface{}{*op.Value}
		}
	case model.OpIsNot:
		if op.Value != nil {
			placeholder := b.pm.Next()
			return fmt.Sprintf(`(
				sm.sharing_labels IS NULL
				OR NOT EXISTS (
					SELECT 1
					FROM jsonb_array_elements_text(COALESCE(convert_from(sm.sharing_labels, 'UTF8')::jsonb, '[]'::jsonb)) AS label(value)
					WHERE %s = %s
				)
			)`, normalizeTextExpr("label.value"), normalizeTextPlaceholder(placeholder)), []interface{}{*op.Value}
		}
	}
	return "", nil
}
