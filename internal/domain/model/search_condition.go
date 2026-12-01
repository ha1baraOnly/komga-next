package model

// ============================================================
// Komga 风格搜索条件接口层级
// 用于 POST /api/v1/books/list 和 POST /api/v1/series/list
// ============================================================

// Condition 搜索条件标记接口（基础接口）
// 所有搜索条件都必须实现此接口
type Condition interface {
	// IsCondition 标记方法，用于类型识别
	IsCondition()
}

// BookCond Book 搜索条件接口
// 用于 POST /api/v1/books/list 的搜索条件
type BookCond interface {
	Condition
	// IsBookCond 标记方法
	IsBookCond()
}

// SeriesCond Series 搜索条件接口
// 用于 POST /api/v1/series/list 的搜索条件
type SeriesCond interface {
	Condition
	// IsSeriesCond 标记方法
	IsSeriesCond()
}

// ============================================================
// Book 容器条件（递归）
// ============================================================

// BookAllOf AND 组合条件
// 所有子条件必须同时满足
type BookAllOf struct {
	Conditions []BookCond
}

// IsCondition 实现 Condition 接口
func (*BookAllOf) IsCondition() {}

// IsBookCond 实现 BookCond 接口
func (*BookAllOf) IsBookCond() {}

// BookAnyOf OR 组合条件
// 任一子条件满足即可
type BookAnyOf struct {
	Conditions []BookCond
}

// IsCondition 实现 Condition 接口
func (*BookAnyOf) IsCondition() {}

// IsBookCond 实现 BookCond 接口
func (*BookAnyOf) IsBookCond() {}

// ============================================================
// Series 容器条件（递归）
// ============================================================

// SeriesAllOf AND 组合条件
// 所有子条件必须同时满足
type SeriesAllOf struct {
	Conditions []SeriesCond
}

// IsCondition 实现 Condition 接口
func (*SeriesAllOf) IsCondition() {}

// IsSeriesCond 实现 SeriesCond 接口
func (*SeriesAllOf) IsSeriesCond() {}

// SeriesAnyOf OR 组合条件
// 任一子条件满足即可
type SeriesAnyOf struct {
	Conditions []SeriesCond
}

// IsCondition 实现 Condition 接口
func (*SeriesAnyOf) IsCondition() {}

// IsSeriesCond 实现 SeriesCond 接口
func (*SeriesAnyOf) IsSeriesCond() {}

// ============================================================
// 搜索请求 DTO
// ============================================================

// BookListRequest Book 列表搜索请求
// 对应 POST /api/v1/books/list 的请求体
type BookListRequest struct {
	Condition      BookCond `json:"condition,omitempty"`
	FullTextSearch string   `json:"fullTextSearch,omitempty"`
}

// SeriesListRequest Series 列表搜索请求
// 对应 POST /api/v1/series/list 的请求体
type SeriesListRequest struct {
	Condition      SeriesCond `json:"condition,omitempty"`
	FullTextSearch string     `json:"fullTextSearch,omitempty"`
}

// ============================================================
// 搜索上下文（增强版）
// ============================================================

// QueryContext 查询上下文
// 包含用户信息、权限限制、授权图书馆等
type QueryContext struct {
	UserID       string              // 当前用户 ID（空表示匿名）
	Restrictions ContentRestrictions // 内容限制
	LibraryIDs   []string            // 授权的图书馆 ID 列表（nil 表示全部）
}

// NewQueryContext 创建查询上下文
func NewQueryContext(userID string, restrictions ContentRestrictions, libraryIDs []string) QueryContext {
	return QueryContext{
		UserID:       userID,
		Restrictions: restrictions,
		LibraryIDs:   libraryIDs,
	}
}

// EmptyQueryContext 创建空查询上下文
func EmptyQueryContext() QueryContext {
	return QueryContext{
		Restrictions: ContentRestrictions{},
	}
}

// AnonymousQueryContext 创建匿名查询上下文
func AnonymousQueryContext() QueryContext {
	return QueryContext{
		UserID:       "UNUSED",
		Restrictions: ContentRestrictions{},
	}
}

// HasUser 检查是否有用户上下文
func (ctx QueryContext) HasUser() bool {
	return ctx.UserID != "" && ctx.UserID != "UNUSED"
}

// HasLibraryRestriction 检查是否有图书馆限制
func (ctx QueryContext) HasLibraryRestriction() bool {
	return ctx.LibraryIDs != nil
}
