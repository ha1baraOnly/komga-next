package postgres

import (
	"fmt"
	"strings"
	"unicode"
)

// ============================================================
// 全文搜索工具 (SB9)
// ============================================================

// FullTextSearchMode 全文搜索模式
type FullTextSearchMode string

const (
	// FullTextSearchModeSimple 使用简单 ILIKE 查询
	FullTextSearchModeSimple FullTextSearchMode = "simple"
	// FullTextSearchModePostgres 使用 PostgreSQL ts_vector/ts_query
	FullTextSearchModePostgres FullTextSearchMode = "postgres"
	// FullTextSearchModeExtended 使用 PostgreSQL 扩展查询模式
	FullTextSearchModeExtended FullTextSearchMode = "extended"
)

// FullTextSearchConfig 全文搜索配置
type FullTextSearchConfig struct {
	Mode          FullTextSearchMode // 搜索模式
	MinWordLength int                // 最小词长（忽略更短的词）
	UseRanking    bool               // 是否使用相关性排序
	Highlight     bool               // 是否返回高亮片段
	RankWeight    float64            // 标题权重
	SummaryWeight float64            // 摘要权重
}

// DefaultFullTextSearchConfig 默认全文搜索配置
func DefaultFullTextSearchConfig() FullTextSearchConfig {
	return FullTextSearchConfig{
		Mode:          FullTextSearchModePostgres,
		MinWordLength: 2,
		UseRanking:    true,
		Highlight:     false,
		RankWeight:    1.0,
		SummaryWeight: 0.5,
	}
}

// FullTextSearchBuilder 全文搜索构建器
type FullTextSearchBuilder struct {
	config FullTextSearchConfig
}

// NewFullTextSearchBuilder 创建全文搜索构建器
func NewFullTextSearchBuilder() *FullTextSearchBuilder {
	return &FullTextSearchBuilder{
		config: DefaultFullTextSearchConfig(),
	}
}

// WithConfig 设置配置
func (b *FullTextSearchBuilder) WithConfig(config FullTextSearchConfig) *FullTextSearchBuilder {
	b.config = config
	return b
}

// Build 构建全文搜索 SQL 片段
// searchTerm: 搜索词
// columnMappings: 列名映射，key 为列别名，value 为列名或表达式
// Returns: (conditionSQL, args, hasSearch)
func (b *FullTextSearchBuilder) Build(searchTerm string, columnMappings map[string]string) (string, []interface{}, bool) {
	if searchTerm == "" || len(columnMappings) == 0 {
		return "", nil, false
	}

	switch b.config.Mode {
	case FullTextSearchModeSimple:
		return b.buildSimpleSearch(searchTerm, columnMappings)
	case FullTextSearchModePostgres:
		return b.buildPostgresSearch(searchTerm, columnMappings)
	case FullTextSearchModeExtended:
		return b.buildExtendedSearch(searchTerm, columnMappings)
	default:
		return b.buildSimpleSearch(searchTerm, columnMappings)
	}
}

// buildSimpleSearch 构建简单 ILIKE 查询
func (b *FullTextSearchBuilder) buildSimpleSearch(searchTerm string, columnMappings map[string]string) (string, []interface{}, bool) {
	if len(columnMappings) == 0 {
		return "", nil, false
	}

	// 转义特殊字符用于 LIKE
	escapedTerm := strings.ReplaceAll(searchTerm, "%", "\\%")
	escapedTerm = strings.ReplaceAll(escapedTerm, "_", "\\_")
	escapedTerm = "%" + strings.ToLower(escapedTerm) + "%"

	var conditions []string
	for _, column := range columnMappings {
		conditions = append(conditions, fmt.Sprintf("LOWER(%s) LIKE ?", column))
	}

	condition := strings.Join(conditions, " OR ")
	args := make([]interface{}, 0, len(columnMappings))
	for range columnMappings {
		args = append(args, escapedTerm)
	}

	return "(" + condition + ")", args, false
}

// buildPostgresSearch 构建 PostgreSQL ts_vector/ts_query 查询
func (b *FullTextSearchBuilder) buildPostgresSearch(searchTerm string, columnMappings map[string]string) (string, []interface{}, bool) {
	if len(columnMappings) == 0 {
		return "", nil, false
	}

	// 解析搜索词
	query := b.parseSearchTerm(searchTerm)
	if query == "" {
		return "", nil, false
	}

	// 构建 ts_vector 表达式
	var tsExpressions []string
	for _, column := range columnMappings {
		tsExpressions = append(tsExpressions, fmt.Sprintf("to_tsvector('simple', COALESCE(%s, ''))", column))
	}

	tsVector := strings.Join(tsExpressions, " || ")

	// 构建查询条件
	condition := fmt.Sprintf("ts_match(%s, to_tsquery('simple', ?))", tsVector)

	return condition, []interface{}{query}, true
}

// buildExtendedSearch 构建 PostgreSQL 扩展查询模式
func (b *FullTextSearchBuilder) buildExtendedSearch(searchTerm string, columnMappings map[string]string) (string, []interface{}, bool) {
	if len(columnMappings) == 0 {
		return "", nil, false
	}

	// 解析搜索词
	query := b.parseSearchTerm(searchTerm)
	if query == "" {
		return "", nil, false
	}

	// 构建 ts_vector 表达式
	var tsExpressions []string
	for _, column := range columnMappings {
		tsExpressions = append(tsExpressions, fmt.Sprintf("to_tsvector('simple', COALESCE(%s, ''))", column))
	}

	tsVector := strings.Join(tsExpressions, " || ")

	// 使用 @@~ 操作符进行更灵活的匹配
	condition := fmt.Sprintf("%s @@ to_tsquery('simple', ?)", tsVector)

	return condition, []interface{}{query}, true
}

// parseSearchTerm 解析搜索词为 ts_query 格式
func (b *FullTextSearchBuilder) parseSearchTerm(searchTerm string) string {
	// 清理搜索词
	words := b.tokenize(searchTerm)

	if len(words) == 0 {
		return ""
	}

	// 转换为 ts_query 格式
	// 默认使用 AND 连接多个词
	return strings.Join(words, " & ")
}

// tokenize 分词
func (b *FullTextSearchBuilder) tokenize(text string) []string {
	// 简单分词：按空格和标点分割，过滤短词
	var words []string

	// 转小写
	text = strings.ToLower(text)

	// 简单分词：按空白字符和常见标点分割
	splitter := func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r)
	}
	tokens := strings.FieldsFunc(text, splitter)

	for _, word := range tokens {
		// 过滤过短的词
		if len(word) >= b.config.MinWordLength {
			// 移除可能的特殊字符
			cleaned := b.cleanWord(word)
			if cleaned != "" {
				words = append(words, cleaned)
			}
		}
	}

	return words
}

// cleanWord 清理单个词
func (b *FullTextSearchBuilder) cleanWord(word string) string {
	// 移除非字母数字字符
	var result strings.Builder
	for _, r := range word {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			result.WriteRune(r)
		}
	}
	return result.String()
}

// BuildRankingSQL 构建相关性排序 SQL
func (b *FullTextSearchBuilder) BuildRankingSQL(searchTerm string, columnMappings map[string]string) string {
	if !b.config.UseRanking || searchTerm == "" || len(columnMappings) == 0 {
		return ""
	}

	query := b.parseSearchTerm(searchTerm)
	if query == "" {
		return ""
	}

	var rankExpressions []string
	for _, column := range columnMappings {
		tsVector := fmt.Sprintf("to_tsvector('simple', COALESCE(%s, ''))", column)
		rank := fmt.Sprintf("ts_rank(%s, to_tsquery('simple', ?))", tsVector)
		rankExpressions = append(rankExpressions, rank)
	}

	// 加权求和
	weights := fmt.Sprintf("(%s * %g + %s * %g)",
		rankExpressions[0], b.config.RankWeight,
		rankExpressions[1], b.config.SummaryWeight)

	return fmt.Sprintf(" ORDER BY %s DESC", weights)
}

// BuildHighlight 构建高亮 SQL
// 返回 ts_headline 表达式
func (b *FullTextSearchBuilder) BuildHighlight(column string, searchTerm string) string {
	if !b.config.Highlight || searchTerm == "" {
		return column
	}

	query := b.parseSearchTerm(searchTerm)
	if query == "" {
		return column
	}

	return fmt.Sprintf("ts_headline('simple', %s, to_tsquery('simple', ?))", column)
}

// ============================================================
// 便捷函数
// ============================================================

// BuildBookFullTextSearch 构建 Book 全文搜索条件
func BuildBookFullTextSearch(searchTerm string) (string, []interface{}, bool) {
	if searchTerm == "" {
		return "", nil, false
	}

	builder := NewFullTextSearchBuilder()
	columns := map[string]string{
		"title": "COALESCE(bm.title, b.name)",
	}
	return builder.Build(searchTerm, columns)
}

// BuildSeriesFullTextSearch 构建 Series 全文搜索条件
func BuildSeriesFullTextSearch(searchTerm string) (string, []interface{}, bool) {
	if searchTerm == "" {
		return "", nil, false
	}

	builder := NewFullTextSearchBuilder()
	columns := map[string]string{
		"title":   "COALESCE(sm.title, s.name)",
		"summary": "COALESCE(sm.summary, '')",
	}
	return builder.Build(searchTerm, columns)
}

// FullTextSearchExists 检查全文搜索是否可能匹配
func FullTextSearchExists(searchTerm string) bool {
	if searchTerm == "" {
		return false
	}

	builder := NewFullTextSearchBuilder()
	words := builder.tokenize(searchTerm)
	return len(words) > 0
}
