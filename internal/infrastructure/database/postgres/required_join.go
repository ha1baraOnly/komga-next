package postgres

import (
	"fmt"
	"strings"

	db "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// ============================================================
// RequiredJoin 类型定义（SB5）
// 定义查询构建器需要的 JOIN 表类型
// ============================================================

// RequiredJoin 需要的 JOIN 类型接口
// 标记接口，用于类型安全地收集所需的 JOIN
type RequiredJoin interface {
	// IsRequiredJoin 标记方法
	IsRequiredJoin()
	// TableName 返回要 JOIN 的表名
	TableName() string
	// Alias 返回表别名
	Alias() string
	// BuildJoinClause 构建 JOIN 子句
	BuildJoinClause(mainAlias string) JoinClause
}

// ============================================================
// 基础 JOIN 类型（无参数）
// ============================================================

// BookMetadataJoin Book 元数据表 JOIN
// 用于访问 book_metadata 表字段（如 title, number_sort, release_date 等）
type BookMetadataJoin struct{}

func (BookMetadataJoin) IsRequiredJoin()   {}
func (BookMetadataJoin) TableName() string { return "book_metadata" }
func (BookMetadataJoin) Alias() string     { return "bm" }
func (j BookMetadataJoin) BuildJoinClause(mainAlias string) JoinClause {
	return JoinClause{
		Type:  JoinTypeLeft,
		Table: j.TableName(),
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.book_id = %s.id", j.Alias(), mainAlias),
	}
}

// MediaJoin 媒体表 JOIN
// 用于访问 media 表字段（如 media_type, status, page_count 等）
type MediaJoin struct{}

func (MediaJoin) IsRequiredJoin()   {}
func (MediaJoin) TableName() string { return "media" }
func (MediaJoin) Alias() string     { return "m" }
func (j MediaJoin) BuildJoinClause(mainAlias string) JoinClause {
	return JoinClause{
		Type:  JoinTypeLeft,
		Table: j.TableName(),
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.book_id = %s.id", j.Alias(), mainAlias),
	}
}

// SeriesMetadataJoin Series 元数据表 JOIN
// 用于访问 series_metadata 表字段（如 title_sort, age_rating, status 等）
type SeriesMetadataJoin struct{}

func (SeriesMetadataJoin) IsRequiredJoin()   {}
func (SeriesMetadataJoin) TableName() string { return "series_metadata" }
func (SeriesMetadataJoin) Alias() string     { return "sm" }
func (j SeriesMetadataJoin) BuildJoinClause(mainAlias string) JoinClause {
	return JoinClause{
		Type:  JoinTypeLeft,
		Table: j.TableName(),
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.series_id = %s.id", j.Alias(), mainAlias),
	}
}

// BookMetadataAggregationJoin Book 元数据聚合表 JOIN
// 用于 Series 查询访问聚合字段（如 release_date 等）
type BookMetadataAggregationJoin struct{}

func (BookMetadataAggregationJoin) IsRequiredJoin()   {}
func (BookMetadataAggregationJoin) TableName() string { return "book_metadata_aggregation" }
func (BookMetadataAggregationJoin) Alias() string     { return "bma" }
func (j BookMetadataAggregationJoin) BuildJoinClause(mainAlias string) JoinClause {
	return JoinClause{
		Type:  JoinTypeLeft,
		Table: j.TableName(),
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.series_id = %s.id", j.Alias(), mainAlias),
	}
}

// ============================================================
// 带参数的 JOIN 类型
// ============================================================

// ReadProgressJoin 阅读进度表 JOIN
// 需要 UserID 参数，用于获取特定用户的阅读进度
type ReadProgressJoin struct {
	UserID string
}

func (ReadProgressJoin) IsRequiredJoin()   {}
func (ReadProgressJoin) TableName() string { return "read_progress" }
func (ReadProgressJoin) Alias() string     { return "rp" }
func (j ReadProgressJoin) BuildJoinClause(mainAlias string) JoinClause {
	return JoinClause{
		Type:  JoinTypeLeft,
		Table: j.TableName(),
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.book_id = %s.id AND %s.user_id = ?", j.Alias(), mainAlias, j.Alias()),
		Args:  []interface{}{j.UserID}, // 添加参数
	}
}

// SeriesReadProgressJoin Series 阅读进度表 JOIN
// 基于 read_progress 聚合的 Series 阅读状态
type SeriesReadProgressJoin struct {
	UserID string
}

func (SeriesReadProgressJoin) IsRequiredJoin()   {}
func (SeriesReadProgressJoin) TableName() string { return "read_progress" }
func (SeriesReadProgressJoin) Alias() string     { return "rps" }
func (j SeriesReadProgressJoin) BuildJoinClause(mainAlias string) JoinClause {
	// Series 阅读进度需要聚合 read_progress 表
	// 使用子查询获取每个 series 的阅读统计
	return JoinClause{
		Type: JoinTypeLeft,
		// 使用子查询聚合阅读进度，使用占位符而不是硬编码
		Table: `(
			SELECT b.series_id,
				   COUNT(*) AS total_book_count,
				   CASE
					   WHEN COUNT(rp.book_id) = 0 THEN NULL
					   ELSE SUM(CASE WHEN rp.completed = true THEN 1 ELSE 0 END)
				   END AS read_count,
				   CASE
					   WHEN COUNT(rp.book_id) = 0 THEN NULL
					   ELSE SUM(CASE WHEN rp.completed = false AND rp.page > 0 THEN 1 ELSE 0 END)
				   END AS in_progress_count,
				   MAX(rp.read_date) AS most_recent_read_date
			FROM book b
			LEFT JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = ?
			WHERE b.deleted_date IS NULL
			GROUP BY b.series_id
		)`,
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.series_id = %s.id", j.Alias(), mainAlias),
		Args:  []interface{}{j.UserID}, // 添加参数
	}
}

// ReadListJoin ReadList 关联表 JOIN
// 需要 ReadListID 参数，用于按 ReadList 过滤和排序
type ReadListJoin struct {
	ReadListID string
}

func (ReadListJoin) IsRequiredJoin()   {}
func (ReadListJoin) TableName() string { return db.TableReadListBook }
func (j ReadListJoin) Alias() string {
	// 动态别名，支持多个 ReadList JOIN
	return fmt.Sprintf("rlb_%s", sanitizeIdentifierSuffix(j.ReadListID))
}
func (j ReadListJoin) BuildJoinClause(mainAlias string) JoinClause {
	return JoinClause{
		Type: JoinTypeLeft,
		// Share the scoped readlist membership contract: relation rows are authoritative,
		// with legacy JSON used only when no relation rows exist for the list.
		// A book contributes one row, retaining its earliest position for count/page parity.
		Table: `(
			SELECT rl.id AS read_list_id, member.book_id, MIN(member.number) AS number
			FROM readlist rl
			CROSS JOIN LATERAL (` + readListMembersSQL("rl") + `) member
			GROUP BY rl.id, member.book_id
		)`,
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.book_id = %s.id AND %s.%s = ?", j.Alias(), mainAlias, j.Alias(), db.ColReadListBookReadListID),
		Args:  []interface{}{j.ReadListID}, // 添加参数
	}
}

// CollectionJoin Collection 关联表 JOIN
// 需要 CollectionID 参数，用于按 Collection 过滤和排序
type CollectionJoin struct {
	CollectionID string
}

const collectionSeriesRelation = `(
	SELECT c.id AS collection_id, member.series_id, member.number
	FROM collection c
	CROSS JOIN LATERAL jsonb_array_elements_text(
		COALESCE(NULLIF(convert_from(c.series_ids, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)
	) WITH ORDINALITY AS member(series_id, number)
)`

func (CollectionJoin) IsRequiredJoin()   {}
func (CollectionJoin) TableName() string { return "collection" }
func (j CollectionJoin) Alias() string {
	// 动态别名，支持多个 Collection JOIN
	return fmt.Sprintf("cs_%s", sanitizeIdentifierSuffix(j.CollectionID))
}
func (j CollectionJoin) BuildJoinClause(mainAlias string) JoinClause {
	return JoinClause{
		Type:  JoinTypeLeft,
		Table: collectionSeriesRelation,
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.series_id = %s.id AND %s.collection_id = ?", j.Alias(), mainAlias, j.Alias()),
		Args:  []interface{}{j.CollectionID}, // 添加参数
	}
}

func sanitizeIdentifierSuffix(raw string) string {
	if raw == "" {
		return "id"
	}

	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}

	sanitized := b.String()
	if sanitized == "" {
		return "id"
	}
	if sanitized[0] >= '0' && sanitized[0] <= '9' {
		return "_" + sanitized
	}
	return sanitized
}

// SeriesJoin Series 表 JOIN（用于 Book 查询）
// 用于 Book 查询中获取 Series 信息
type SeriesJoin struct{}

func (SeriesJoin) IsRequiredJoin()   {}
func (SeriesJoin) TableName() string { return "series" }
func (SeriesJoin) Alias() string     { return "s" }
func (j SeriesJoin) BuildJoinClause(mainAlias string) JoinClause {
	return JoinClause{
		Type:  JoinTypeLeft,
		Table: j.TableName(),
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.id = %s.series_id", j.Alias(), mainAlias),
	}
}

// SeriesMetadataForBookJoin 用于 Book 查询的 Series 元数据 JOIN
// 通过 Book -> Series -> SeriesMetadata 路径
type SeriesMetadataForBookJoin struct{}

func (SeriesMetadataForBookJoin) IsRequiredJoin()   {}
func (SeriesMetadataForBookJoin) TableName() string { return "series_metadata" }
func (SeriesMetadataForBookJoin) Alias() string     { return "sd" }
func (j SeriesMetadataForBookJoin) BuildJoinClause(mainAlias string) JoinClause {
	// 注意：此 JOIN 依赖于 SeriesJoin 已存在
	return JoinClause{
		Type:  JoinTypeLeft,
		Table: j.TableName(),
		Alias: j.Alias(),
		On:    fmt.Sprintf("%s.series_id = %s.series_id", j.Alias(), mainAlias),
	}
}

// ============================================================
// JOIN 子句结构
// ============================================================

// JoinType JOIN 类型
type JoinType string

const (
	JoinTypeLeft  JoinType = "LEFT"
	JoinTypeInner JoinType = "INNER"
)

// JoinClause JOIN 子句
// 表示一个完整的 JOIN 语句
type JoinClause struct {
	Type  JoinType      // JOIN 类型 (LEFT, INNER)
	Table string        // 表名或子查询
	Alias string        // 表别名
	On    string        // ON 条件
	Args  []interface{} // 绑定参数（用于子查询中的占位符）
}

// ToSQL 生成 SQL JOIN 子句
func (j JoinClause) ToSQL() string {
	return fmt.Sprintf("%s JOIN %s %s ON %s", j.Type, j.Table, j.Alias, j.On)
}

// ============================================================
// 查询构建结果
// ============================================================

// QueryResult 查询构建结果
// 包含生成的 SQL 片段和绑定参数
type QueryResult struct {
	WhereClause string        // WHERE 条件 SQL（不含 WHERE 关键字）
	Args        []interface{} // 绑定参数
	Joins       []JoinClause  // 需要的 JOIN 子句列表
	UseDistinct bool          // 是否需要 DISTINCT（多对多 JOIN 时需要）
}

// HasConditions 检查是否有有效条件
func (r QueryResult) HasConditions() bool {
	return r.WhereClause != ""
}

// HasJoins 检查是否有 JOIN
func (r QueryResult) HasJoins() bool {
	return len(r.Joins) > 0
}

// BuildJoinsSQL 构建所有 JOIN 子句的 SQL
func (r QueryResult) BuildJoinsSQL() string {
	if len(r.Joins) == 0 {
		return ""
	}
	sql := ""
	for _, j := range r.Joins {
		sql += " " + j.ToSQL()
	}
	return sql
}

// ============================================================
// JoinSet JOIN 集合
// 用于去重和管理多个 JOIN
// ============================================================

// JoinSet JOIN 集合
// 使用 map 实现去重
type JoinSet map[string]RequiredJoin

// NewJoinSet 创建新的 JOIN 集合
func NewJoinSet() JoinSet {
	return make(JoinSet)
}

// Add 添加一个 JOIN
// 使用表名+别名作为 key 实现去重
func (s JoinSet) Add(join RequiredJoin) {
	key := join.TableName() + ":" + join.Alias()
	s[key] = join
}

// AddAll 添加多个 JOIN
func (s JoinSet) AddAll(other JoinSet) {
	for k, v := range other {
		s[k] = v
	}
}

// Contains 检查是否包含某个 JOIN
func (s JoinSet) Contains(join RequiredJoin) bool {
	key := join.TableName() + ":" + join.Alias()
	_, ok := s[key]
	return ok
}

// IsEmpty 检查是否为空
func (s JoinSet) IsEmpty() bool {
	return len(s) == 0
}

// ToSlice 转换为 JoinClause 切片
func (s JoinSet) ToSlice(mainAlias string) []JoinClause {
	clauses := make([]JoinClause, 0, len(s))
	for _, join := range s {
		clauses = append(clauses, join.BuildJoinClause(mainAlias))
	}
	return clauses
}
