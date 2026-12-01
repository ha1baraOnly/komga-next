package postgres

import (
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	db "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// ============================================================
// BookQueryBuilder (SB6)
// 将 BookCond 转换为 SQL WHERE 子句
// ============================================================

// BookQueryBuilder Book 查询构建器
type BookQueryBuilder struct {
	userID string              // 当前用户 ID（用于 ReadProgress JOIN）
	pm     *PlaceholderManager // 占位符管理器
}

// NewBookQueryBuilder 创建 Book 查询构建器
func NewBookQueryBuilder(userID string) *BookQueryBuilder {
	return &BookQueryBuilder{
		userID: userID,
		pm:     NewPlaceholderManager(1),
	}
}

// Build 构建查询条件
func (b *BookQueryBuilder) Build(cond model.BookCond) QueryResult {
	if cond == nil {
		return QueryResult{}
	}

	joins := NewJoinSet()
	whereSQL, args := b.buildCondition(cond, joins)

	return QueryResult{
		WhereClause: whereSQL,
		Args:        args,
		Joins:       joins.ToSlice("b"),
		UseDistinct: !joins.IsEmpty(),
	}
}

// buildCondition 递归构建条件
func (b *BookQueryBuilder) buildCondition(cond model.BookCond, joins JoinSet) (string, []interface{}) {
	if cond == nil {
		return "", nil
	}

	if sql, args, ok := b.buildPrimaryCondition(cond, joins); ok {
		return sql, args
	}
	return b.buildSecondaryCondition(cond, joins)
}

func (b *BookQueryBuilder) buildPrimaryCondition(cond model.BookCond, joins JoinSet) (string, []interface{}, bool) {
	switch c := cond.(type) {
	case *model.BookAllOf:
		sql, args := b.buildAllOf(c, joins)
		return sql, args, true
	case *model.BookAnyOf:
		sql, args := b.buildAnyOf(c, joins)
		return sql, args, true
	case *model.LibraryIdCondition:
		sql, args := TranslateEqualityOp("b.library_id", c.Operator, b.pm.Next())
		return sql, args, true
	case *model.BookIdCondition:
		sql, args := TranslateEqualityOp("b.id", c.Operator, b.pm.Next())
		return sql, args, true
	case *model.SeriesIdCondition:
		sql, args := TranslateEqualityOp("b.series_id", c.Operator, b.pm.Next())
		return sql, args, true
	case *model.ReadListIdCondition:
		sql, args := b.buildReadListIdCondition(c, joins)
		return sql, args, true
	case *model.TitleCondition:
		joins.Add(BookMetadataJoin{})
		sql, args := TranslateStringOp("bm.title", c.Operator, b.pm.Next())
		return sql, args, true
	case *model.TagCondition:
		sql, args := b.buildTagCondition(c)
		return sql, args, true
	case *model.AuthorCondition:
		sql, args := b.buildAuthorCondition(c)
		return sql, args, true
	case *model.ReleaseDateCondition:
		joins.Add(BookMetadataJoin{})
		sql, args := TranslateDateOp("bm.release_date", c.Operator, b.pm.NextFunc())
		return sql, args, true
	default:
		return "", nil, false
	}
}

func (b *BookQueryBuilder) buildSecondaryCondition(cond model.BookCond, joins JoinSet) (string, []interface{}) {
	switch c := cond.(type) {
	case *model.OneShotCondition:
		return TranslateBooleanOp("b.one_shot", c.Operator)
	case *model.DeletedCondition:
		return TranslateDeletedOp("b", c.Operator)
	case *model.ReadStatusCondition:
		return b.buildReadStatusCondition(c, joins)
	case *model.MediaStatusCondition:
		joins.Add(MediaJoin{})
		return b.buildMediaStatusCondition(c)
	case *model.MediaProfileCondition:
		joins.Add(MediaJoin{})
		return b.buildMediaProfileCondition(c)
	case *model.PosterCondition:
		return b.buildPosterCondition(c)
	case *model.NumberSortCondition:
		joins.Add(BookMetadataJoin{})
		return TranslateNumericOp("bm.number_sort", c.Operator, b.pm.Next())
	default:
		return "", nil
	}
}

// buildAllOf 构建 AND 组合条件
func (b *BookQueryBuilder) buildAllOf(c *model.BookAllOf, joins JoinSet) (string, []interface{}) {
	return BuildAllOf(c.Conditions, joins, b.buildCondition)
}

// buildAnyOf 构建 OR 组合条件
func (b *BookQueryBuilder) buildAnyOf(c *model.BookAnyOf, joins JoinSet) (string, []interface{}) {
	return BuildAnyOf(c.Conditions, joins, b.buildCondition)
}

// ============================================================
// 复杂条件构建方法
// ============================================================

// buildReadListIdCondition 构建 ReadList ID 条件
func (b *BookQueryBuilder) buildReadListIdCondition(c *model.ReadListIdCondition, joins JoinSet) (string, []interface{}) {
	placeholder := b.pm.Next()
	if c.Operator.Operator == model.OpIs {
		// IS 条件需要 JOIN（用于排序）
		join := ReadListJoin{ReadListID: c.Operator.Value}
		joins.Add(join)
		return fmt.Sprintf("%s.%s = %s", join.Alias(), db.ColReadListBookReadListID, placeholder), []interface{}{c.Operator.Value}
	}
	// Use the same canonical/legacy membership for IS NOT. NOT EXISTS also
	// prevents a NULL member from excluding every unrelated book.
	return fmt.Sprintf(`NOT EXISTS (
		SELECT 1 FROM readlist rl
		CROSS JOIN LATERAL (%s) member
		WHERE rl.id = %s AND member.book_id = b.id
	)`, readListMembersSQL("rl"), placeholder), []interface{}{c.Operator.Value}
}

// buildTagCondition 构建标签条件（使用 EXISTS）
// PostgreSQL 侧书籍标签存放于 book_metadata.tags (bytea JSON 文本数组)，
// 通过 jsonb_array_elements_text 展开后按规范化文本比较，语义对齐上游 book_metadata_tag 表查询。
func (b *BookQueryBuilder) buildTagCondition(c *model.TagCondition) (string, []interface{}) {
	op := c.Operator
	exists := func(innerWhere string) string {
		clause := fmt.Sprintf(
			"SELECT 1 FROM book_metadata bmt CROSS JOIN LATERAL jsonb_array_elements_text(%s) AS tag_elem WHERE bmt.book_id = b.id",
			referentialJSONArray("bmt.tags"),
		)
		if innerWhere != "" {
			clause += " AND " + innerWhere
		}
		return clause
	}
	switch op.Operator {
	case model.OpIsNull:
		return fmt.Sprintf("NOT EXISTS (%s)", exists("")), nil
	case model.OpIsNotNull:
		return fmt.Sprintf("EXISTS (%s)", exists("")), nil
	case model.OpIs:
		if op.Value != nil {
			placeholder := b.pm.Next()
			inner := fmt.Sprintf("%s = %s", normalizeTextExpr("tag_elem"), normalizeTextPlaceholder(placeholder))
			return fmt.Sprintf("EXISTS (%s)", exists(inner)), []interface{}{*op.Value}
		}
	case model.OpIsNot:
		if op.Value != nil {
			placeholder := b.pm.Next()
			inner := fmt.Sprintf("%s = %s", normalizeTextExpr("tag_elem"), normalizeTextPlaceholder(placeholder))
			return fmt.Sprintf("NOT EXISTS (%s)", exists(inner)), []interface{}{*op.Value}
		}
	}
	return "", nil
}

// buildAuthorCondition 构建作者条件（使用 EXISTS）
func (b *BookQueryBuilder) buildAuthorCondition(c *model.AuthorCondition) (string, []interface{}) {
	op := c.Operator
	author := op.Value

	var conditions []string
	var args []interface{}

	// 作者名称条件
	if author.HasName() {
		placeholder := b.pm.Next()
		conditions = append(conditions, fmt.Sprintf("%s = %s", normalizeTextExpr("author_elem->>'name'"), normalizeTextPlaceholder(placeholder)))
		args = append(args, *author.Name)
	}

	// 作者角色条件
	if author.HasRole() {
		placeholder := b.pm.Next()
		conditions = append(conditions, fmt.Sprintf("%s = %s", normalizeTextExpr("author_elem->>'role'"), normalizeTextPlaceholder(placeholder)))
		args = append(args, *author.Role)
	}

	if len(conditions) == 0 {
		return "", nil
	}

	innerWhere := strings.Join(conditions, " AND ")
	if op.Operator == model.OpIs {
		return fmt.Sprintf("EXISTS (%s)", b.buildAuthorExistsClause(innerWhere)), args
	}
	return fmt.Sprintf("NOT EXISTS (%s)", b.buildAuthorExistsClause(innerWhere)), args
}

// buildAuthorExistsClause 构建作者匹配子查询
// PostgreSQL 侧书籍作者存放于 book_metadata.authors (bytea JSON 对象数组)，
// 展开后按规范化文本比较 name/role，语义对齐上游 book_metadata_author 表查询。
func (b *BookQueryBuilder) buildAuthorExistsClause(innerWhere string) string {
	return fmt.Sprintf(
		"SELECT 1 FROM book_metadata bma CROSS JOIN LATERAL jsonb_array_elements(%s) AS author_elem WHERE bma.book_id = b.id AND %s",
		referentialJSONArray("bma.authors"),
		innerWhere,
	)
}

// buildReadStatusCondition 构建阅读状态条件
func (b *BookQueryBuilder) buildReadStatusCondition(c *model.ReadStatusCondition, joins JoinSet) (string, []interface{}) {
	if b.userID == "" {
		return "1 = 0", nil
	}

	joins.Add(ReadProgressJoin{UserID: b.userID})
	status := c.Operator.Value
	isNegated := c.Operator.Operator == model.OpIsNot

	switch status {
	case model.ReadStatusUnread:
		if isNegated {
			return "rp.completed IS NOT NULL", nil
		}
		return "rp.completed IS NULL", nil
	case model.ReadStatusInProgress:
		if isNegated {
			return "(rp.completed = true OR rp.completed IS NULL)", nil
		}
		return "rp.completed = false", nil
	case model.ReadStatusRead:
		if isNegated {
			return "(rp.completed IS NULL OR rp.completed = false)", nil
		}
		return "rp.completed = true", nil
	default:
		return "", nil
	}
}

// buildMediaStatusCondition 构建媒体状态条件
func (b *BookQueryBuilder) buildMediaStatusCondition(c *model.MediaStatusCondition) (string, []interface{}) {
	placeholder := b.pm.Next()
	if c.Operator.Operator == model.OpIs {
		return fmt.Sprintf("m.status = %s", placeholder), []interface{}{string(c.Operator.Value)}
	}
	return fmt.Sprintf("m.status != %s", placeholder), []interface{}{string(c.Operator.Value)}
}

// buildMediaProfileCondition 构建媒体格式条件
func (b *BookQueryBuilder) buildMediaProfileCondition(c *model.MediaProfileCondition) (string, []interface{}) {
	mediaTypes := model.GetMediaTypesForProfile(c.Operator.Value)
	if len(mediaTypes) == 0 {
		return "", nil
	}

	placeholders := make([]string, len(mediaTypes))
	args := make([]interface{}, len(mediaTypes))
	for i, mt := range mediaTypes {
		placeholders[i] = b.pm.Next()
		args[i] = mt
	}

	if c.Operator.Operator == model.OpIs {
		return fmt.Sprintf("m.media_type IN (%s)", strings.Join(placeholders, ", ")), args
	}
	return fmt.Sprintf("m.media_type NOT IN (%s)", strings.Join(placeholders, ", ")), args
}

// buildPosterCondition 构建封面条件（使用 EXISTS）
func (b *BookQueryBuilder) buildPosterCondition(c *model.PosterCondition) (string, []interface{}) {
	poster := c.Operator.Value
	isNegated := c.Operator.Operator == model.OpIsNot

	// 空条件检查：如果 type 和 selected 都未指定，返回空条件（不过滤）
	// 对应 Komga: if (type == null && selected == null) DSL.noCondition()
	if !poster.HasType() && !poster.HasSelected() {
		return "", nil
	}

	var conditions []string
	var args []interface{}

	// 封面类型条件
	if poster.HasType() {
		placeholder := b.pm.Next()
		conditions = append(conditions, fmt.Sprintf("tb.type = %s", placeholder))
		args = append(args, string(*poster.Type))
	}

	// 是否选中条件
	// 对应 Komga:
	//   if (selected != null && selected) and(SELECTED.isTrue)
	//   if (selected != null && !selected) and(SELECTED.isFalse)
	if poster.HasSelected() {
		if *poster.Selected {
			conditions = append(conditions, "tb.selected = true")
		} else {
			conditions = append(conditions, "tb.selected = false")
		}
	}

	innerWhere := "tb.book_id = b.id"
	if len(conditions) > 0 {
		innerWhere += " AND " + strings.Join(conditions, " AND ")
	}

	sql := fmt.Sprintf("EXISTS (SELECT 1 FROM thumbnail_book tb WHERE %s)", innerWhere)
	if isNegated {
		sql = "NOT " + sql
	}
	return sql, args
}

// ============================================================
// 辅助方法
// ============================================================
