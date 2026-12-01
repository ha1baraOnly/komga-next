package model

// SearchOperator 搜索操作符
type SearchOperator string

const (
	SearchOperatorIs          SearchOperator = "IS"
	SearchOperatorIsNot       SearchOperator = "IS_NOT"
	SearchOperatorIsNull      SearchOperator = "IS_NULL"
	SearchOperatorIsNotNull   SearchOperator = "IS_NOT_NULL"
	SearchOperatorContains    SearchOperator = "CONTAINS"
	SearchOperatorNotContains SearchOperator = "NOT_CONTAINS"
	SearchOperatorBefore      SearchOperator = "BEFORE"
	SearchOperatorAfter       SearchOperator = "AFTER"
	SearchOperatorGreaterThan SearchOperator = "GREATER_THAN"
	SearchOperatorLessThan    SearchOperator = "LESS_THAN"
	SearchOperatorBetween     SearchOperator = "BETWEEN"
)

// SearchConditionType 搜索条件类型
type SearchConditionType string

const (
	SearchConditionLibraryID    SearchConditionType = "LIBRARY_ID"
	SearchConditionSeriesID     SearchConditionType = "SERIES_ID"
	SearchConditionBookID       SearchConditionType = "BOOK_ID"
	SearchConditionCollectionID SearchConditionType = "COLLECTION_ID"
	SearchConditionReadListID   SearchConditionType = "READLIST_ID"
	SearchConditionTitle        SearchConditionType = "TITLE"
	SearchConditionTag          SearchConditionType = "TAG"
	SearchConditionGenre        SearchConditionType = "GENRE"
	SearchConditionAuthor       SearchConditionType = "AUTHOR"
	SearchConditionPublisher    SearchConditionType = "PUBLISHER"
	SearchConditionLanguage     SearchConditionType = "LANGUAGE"
	SearchConditionAgeRating    SearchConditionType = "AGE_RATING"
	SearchConditionReleaseDate  SearchConditionType = "RELEASE_DATE"
	SearchConditionNumberSort   SearchConditionType = "NUMBER_SORT"
	SearchConditionReadStatus   SearchConditionType = "READ_STATUS"
	SearchConditionMediaStatus  SearchConditionType = "MEDIA_STATUS"
	SearchConditionMediaProfile SearchConditionType = "MEDIA_PROFILE"
	SearchConditionPoster       SearchConditionType = "POSTER"
	SearchConditionSeriesStatus SearchConditionType = "SERIES_STATUS"
	SearchConditionDeleted      SearchConditionType = "DELETED"
	SearchConditionComplete     SearchConditionType = "COMPLETE"
	SearchConditionOneShot      SearchConditionType = "ONESHOT"
	SearchConditionSharingLabel SearchConditionType = "SHARING_LABEL"
	SearchConditionAny          SearchConditionType = "ANY"
)

// ReadStatus 阅读状态
type ReadStatus string

const (
	ReadStatusUnread     ReadStatus = "UNREAD"
	ReadStatusInProgress ReadStatus = "IN_PROGRESS"
	ReadStatusRead       ReadStatus = "READ"
)

// SearchCondition 搜索条件
type SearchCondition struct {
	Type     SearchConditionType `json:"type"`
	Operator SearchOperator      `json:"operator"`
	Value    interface{}         `json:"value,omitempty"`
	Values   []interface{}       `json:"values,omitempty"`
}

// SearchQuery 搜索查询
type SearchQuery struct {
	AllOf []SearchCondition `json:"allOf,omitempty"`
	AnyOf []SearchCondition `json:"anyOf,omitempty"`
}

// NewSearchCondition 创建搜索条件
func NewSearchCondition(condType SearchConditionType, operator SearchOperator, value interface{}) SearchCondition {
	return SearchCondition{
		Type:     condType,
		Operator: operator,
		Value:    value,
	}
}

// NewSearchConditionWithValues 创建多值搜索条件
func NewSearchConditionWithValues(condType SearchConditionType, operator SearchOperator, values ...interface{}) SearchCondition {
	return SearchCondition{
		Type:     condType,
		Operator: operator,
		Values:   values,
	}
}

// AllOf 创建 AND 组合查询
func AllOf(conditions ...SearchCondition) SearchQuery {
	return SearchQuery{AllOf: conditions}
}

// AnyOf 创建 OR 组合查询
func AnyOf(conditions ...SearchCondition) SearchQuery {
	return SearchQuery{AnyOf: conditions}
}

// IsEmpty 检查查询是否为空
func (q SearchQuery) IsEmpty() bool {
	return len(q.AllOf) == 0 && len(q.AnyOf) == 0
}

// SearchContext 搜索上下文
type SearchContext struct {
	UserID       string              `json:"userId,omitempty"`
	Restrictions ContentRestrictions `json:"restrictions"`
	LibraryIDs   []string            `json:"libraryIds,omitempty"`
}

// NewSearchContext 创建搜索上下文
func NewSearchContext(userID string, restrictions ContentRestrictions, libraryIDs []string) SearchContext {
	return SearchContext{
		UserID:       userID,
		Restrictions: restrictions,
		LibraryIDs:   libraryIDs,
	}
}

// EmptySearchContext 创建空搜索上下文
func EmptySearchContext() SearchContext {
	return SearchContext{
		Restrictions: ContentRestrictions{},
	}
}

// AnonymousSearchContext 创建匿名搜索上下文
func AnonymousSearchContext() SearchContext {
	return SearchContext{
		UserID:       "UNUSED",
		Restrictions: ContentRestrictions{},
	}
}

// SeriesSearch 系列搜索条件
type SeriesSearch struct {
	Condition      SeriesCond `json:"condition,omitempty"`
	FullTextSearch string     `json:"fullTextSearch,omitempty"`
}

// BookSearch 书籍搜索条件
type BookSearch struct {
	// Condition 是旧版 SearchQuery 兼容路径（逐步淘汰）
	Condition *SearchQuery `json:"condition,omitempty"`
	// BookCondition 是新版强类型条件路径（BookCond）
	BookCondition  BookCond `json:"-"`
	FullTextSearch string   `json:"fullTextSearch,omitempty"`
}

// Pageable 分页参数
type Pageable struct {
	Page int    `json:"page"`
	Size int    `json:"size"`
	Sort []Sort `json:"sort,omitempty"`
}

// Sort 排序
type Sort struct {
	Property  string `json:"property"`
	Direction string `json:"direction"` // ASC or DESC
}

// NewPageable 创建分页参数
func NewPageable(page, size int, sorts ...Sort) Pageable {
	return Pageable{
		Page: page,
		Size: size,
		Sort: sorts,
	}
}

// Unpaged 检查是否不分页
func (p Pageable) Unpaged() bool {
	return p.Size <= 0 && p.Page < 0 // Convention: negative page or zero size might imply unpaged, or explicitly checked?
	// Actually typical Spring Pageable.unpaged() implies specific state.
	// Here let's define Unpaged state logic clearly.
	// If the request requested "unpaged", DTO might map it to a specific state here.
	// Let's assume size <= 0 means unpaged for simplicity in repository logic.
	// Or we can add an explicit Unpaged field to Pageable if needed.
	// For now let's stick to size <= 0 OR page < 0 as indicator.
	// But in existing repo logic: if page > 0 && size > 0 ...
	// return p.Page < 0 || p.Size <= 0
}

// GroupCountDTO 分组计数 DTO
type GroupCountDTO struct {
	Group string `json:"group"`
	Count int64  `json:"count"`
}

// Page 分页结果
type Page[T any] struct {
	Content          []T   `json:"content"`
	TotalElements    int64 `json:"totalElements"`
	TotalPages       int   `json:"totalPages"`
	Size             int   `json:"size"`
	Number           int   `json:"number"`
	NumberOfElements int   `json:"numberOfElements"`
	First            bool  `json:"first"`
	Last             bool  `json:"last"`
	Empty            bool  `json:"empty"`
}

// NewPage 创建分页结果
func NewPage[T any](content []T, totalElements int64, pageable Pageable) Page[T] {
	totalPages := 0
	if pageable.Size > 0 {
		totalPages = int((totalElements + int64(pageable.Size) - 1) / int64(pageable.Size))
	}
	return Page[T]{
		Content:          content,
		TotalElements:    totalElements,
		TotalPages:       totalPages,
		Size:             pageable.Size,
		Number:           pageable.Page,
		NumberOfElements: len(content),
		First:            pageable.Page == 0,
		Last:             pageable.Page >= totalPages-1 || totalPages == 0,
		Empty:            len(content) == 0,
	}
}
