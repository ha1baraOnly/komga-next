package dto

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ============================================================
// Book 搜索 DTO
// 处理 POST /api/v1/books/list 的 JSON 反序列化
// ============================================================

// BookSearchRequest Book 搜索请求
// 对应 POST /api/v1/books/list 的请求体
type BookSearchRequest struct {
	PageRequest
	LibraryIDs     []string         `json:"libraryIds,omitempty"`
	SeriesIDs      []string         `json:"seriesIds,omitempty"`
	SearchTerm     string           `json:"searchTerm,omitempty"`
	Status         []string         `json:"status,omitempty"`
	ReadStatus     []string         `json:"readStatus,omitempty"`
	Tags           []string         `json:"tags,omitempty"`
	Authors        []string         `json:"authors,omitempty"`
	Condition      *BookCondWrapper `json:"condition,omitempty"`
	FullTextSearch string           `json:"fullTextSearch,omitempty"`
}

// ============================================================
// Book 条件包装器（用于 JSON 反序列化）
// ============================================================

// BookCondWrapper Book 条件包装器
// 实现 exactly-one-of JSON 反序列化逻辑
type BookCondWrapper struct {
	Condition model.BookCond
}

// UnmarshalJSON 自定义 JSON 反序列化
// 实现 exactly-one-of 校验：每个条件对象必须只有一个字段
func (w *BookCondWrapper) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("failed to parse book condition: %w", err)
	}

	// exactly-one-of 校验
	if len(raw) != 1 {
		return fmt.Errorf("book condition must have exactly one field, got %d", len(raw))
	}

	for key, value := range raw {
		cond, err := parseBookCondition(key, value)
		if err != nil {
			return err
		}
		w.Condition = cond
	}
	return nil
}

// parseBookCondition 解析单个 Book 条件
func parseBookCondition(key string, value json.RawMessage) (model.BookCond, error) {
	parser, ok := bookConditionParsers[key]
	if !ok {
		return nil, fmt.Errorf("unknown book condition type: %s", key)
	}
	return parser(value)
}

type bookConditionParser func(json.RawMessage) (model.BookCond, error)

var bookConditionParsers = map[string]bookConditionParser{
	"allOf": parseBookAllOfCondition,
	"anyOf": parseBookAnyOfCondition,
	"libraryId": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "libraryId", func(op model.EqualityOp[string]) model.BookCond { return &model.LibraryIdCondition{Operator: op} })
	},
	"bookId": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "bookId", func(op model.EqualityOp[string]) model.BookCond { return &model.BookIdCondition{Operator: op} })
	},
	"seriesId": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "seriesId", func(op model.EqualityOp[string]) model.BookCond { return &model.SeriesIdCondition{Operator: op} })
	},
	"readListId": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "readListId", func(op model.EqualityOp[string]) model.BookCond { return &model.ReadListIdCondition{Operator: op} })
	},
	"title": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "title", func(op model.StringOp) model.BookCond { return &model.TitleCondition{Operator: op} })
	},
	"tag": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "tag", func(op model.EqualityNullableOp[string]) model.BookCond { return &model.TagCondition{Operator: op} })
	},
	"author": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "author", func(op model.EqualityOp[model.AuthorMatch]) model.BookCond {
			return &model.AuthorCondition{Operator: op}
		})
	},
	"releaseDate": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "releaseDate", func(op model.DateOp) model.BookCond { return &model.ReleaseDateCondition{Operator: op} })
	},
	"oneshot": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "oneshot", func(op model.BooleanOp) model.BookCond { return &model.OneShotCondition{Operator: op} })
	},
	"oneShot": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "oneshot", func(op model.BooleanOp) model.BookCond { return &model.OneShotCondition{Operator: op} })
	},
	"deleted": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "deleted", func(op model.BooleanOp) model.BookCond { return &model.DeletedCondition{Operator: op} })
	},
	"readStatus": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "readStatus", func(op model.EqualityOp[model.ReadStatus]) model.BookCond {
			return &model.ReadStatusCondition{Operator: op}
		})
	},
	"mediaStatus": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "mediaStatus", func(op model.EqualityOp[model.MediaStatus]) model.BookCond {
			return &model.MediaStatusCondition{Operator: op}
		})
	},
	"mediaProfile": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "mediaProfile", func(op model.EqualityOp[model.MediaProfile]) model.BookCond {
			return &model.MediaProfileCondition{Operator: op}
		})
	},
	"poster": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "poster", func(op model.EqualityOp[model.PosterMatch]) model.BookCond {
			return &model.PosterCondition{Operator: op}
		})
	},
	"numberSort": func(v json.RawMessage) (model.BookCond, error) {
		return parseBookTypedCondition(v, "numberSort", func(op model.NumericOp[float32]) model.BookCond { return &model.NumberSortCondition{Operator: op} })
	},
}

func parseBookAllOfCondition(value json.RawMessage) (model.BookCond, error) {
	return parseBookContainerCondition(value, "allOf", func(conditions []model.BookCond) model.BookCond {
		return &model.BookAllOf{Conditions: conditions}
	})
}

func parseBookAnyOfCondition(value json.RawMessage) (model.BookCond, error) {
	return parseBookContainerCondition(value, "anyOf", func(conditions []model.BookCond) model.BookCond {
		return &model.BookAnyOf{Conditions: conditions}
	})
}

func parseBookContainerCondition(
	value json.RawMessage,
	key string,
	build func([]model.BookCond) model.BookCond,
) (model.BookCond, error) {
	var items []BookCondWrapper
	if err := json.Unmarshal(value, &items); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", key, err)
	}
	conditions := make([]model.BookCond, len(items))
	for i, item := range items {
		conditions[i] = item.Condition
	}
	return build(conditions), nil
}

func parseBookTypedCondition[T any](
	value json.RawMessage,
	key string,
	build func(T) model.BookCond,
) (model.BookCond, error) {
	var op T
	if err := json.Unmarshal(value, &op); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", key, err)
	}
	return build(op), nil
}

// ToModel 转换为 domain model 条件
func (w *BookCondWrapper) ToModel() model.BookCond {
	if w == nil {
		return nil
	}
	return w.Condition
}

// ToSearchQuery 将 BookCond 转换为旧的 SearchQuery 格式
// 用于兼容现有的 handler 和 repository 代码
func (w *BookCondWrapper) ToSearchQuery() *model.SearchQuery {
	if w == nil || w.Condition == nil {
		return nil
	}
	query := &model.SearchQuery{}
	convertBookCondToQuery(w.Condition, query, true)
	return query
}

// convertBookCondToQuery 递归转换 BookCond 到 SearchQuery
func convertBookCondToQuery(cond model.BookCond, query *model.SearchQuery, isAllOf bool) {
	if cond == nil {
		return
	}

	if handled := convertBookCompositeCondition(cond, query); handled {
		return
	}
	if handled := convertBookMetadataCondition(cond, query, isAllOf); handled {
		return
	}
	convertBookStateCondition(cond, query, isAllOf)
}

func convertBookCompositeCondition(cond model.BookCond, query *model.SearchQuery) bool {
	switch c := cond.(type) {
	case *model.BookAllOf:
		for _, sub := range c.Conditions {
			convertBookCondToQuery(sub, query, true)
		}
		return true
	case *model.BookAnyOf:
		for _, sub := range c.Conditions {
			convertBookCondToQuery(sub, query, false)
		}
		return true
	default:
		return false
	}
}

func convertBookMetadataCondition(cond model.BookCond, query *model.SearchQuery, isAllOf bool) bool {
	switch c := cond.(type) {
	case *model.LibraryIdCondition:
		appendCondition(query, convertEqualityToSearchCondition(model.SearchConditionLibraryID, c.Operator), isAllOf)
		return true
	case *model.BookIdCondition:
		appendCondition(query, convertEqualityToSearchCondition(model.SearchConditionBookID, c.Operator), isAllOf)
		return true
	case *model.SeriesIdCondition:
		appendCondition(query, convertEqualityToSearchCondition(model.SearchConditionSeriesID, c.Operator), isAllOf)
		return true
	case *model.ReadListIdCondition:
		appendCondition(query, convertEqualityToSearchCondition(model.SearchConditionReadListID, c.Operator), isAllOf)
		return true
	case *model.TitleCondition:
		appendCondition(query, convertStringToSearchCondition(model.SearchConditionTitle, c.Operator), isAllOf)
		return true
	case *model.TagCondition:
		appendCondition(query, convertEqualityNullableToSearchCondition(model.SearchConditionTag, c.Operator), isAllOf)
		return true
	case *model.AuthorCondition:
		appendCondition(query, model.SearchCondition{
			Type:     model.SearchConditionAuthor,
			Operator: mapOperator(c.Operator.Operator),
			Value:    c.Operator.Value,
		}, isAllOf)
		return true
	case *model.ReleaseDateCondition:
		appendCondition(query, convertDateToSearchCondition(model.SearchConditionReleaseDate, c.Operator), isAllOf)
		return true
	default:
		return false
	}
}

func convertBookStateCondition(cond model.BookCond, query *model.SearchQuery, isAllOf bool) {
	switch c := cond.(type) {
	case *model.OneShotCondition:
		appendCondition(query, convertBooleanToSearchCondition(model.SearchConditionOneShot, c.Operator), isAllOf)
	case *model.DeletedCondition:
		appendCondition(query, convertBooleanToSearchCondition(model.SearchConditionDeleted, c.Operator), isAllOf)
	case *model.ReadStatusCondition:
		appendCondition(query, model.SearchCondition{
			Type:     model.SearchConditionReadStatus,
			Operator: mapOperator(c.Operator.Operator),
			Value:    string(c.Operator.Value),
		}, isAllOf)
	case *model.MediaStatusCondition:
		appendCondition(query, model.SearchCondition{
			Type:     model.SearchConditionMediaStatus,
			Operator: mapOperator(c.Operator.Operator),
			Value:    string(c.Operator.Value),
		}, isAllOf)
	case *model.MediaProfileCondition:
		appendCondition(query, model.SearchCondition{
			Type:     model.SearchConditionMediaProfile,
			Operator: mapOperator(c.Operator.Operator),
			Value:    string(c.Operator.Value),
		}, isAllOf)
	case *model.PosterCondition:
		appendCondition(query, model.SearchCondition{
			Type:     model.SearchConditionPoster,
			Operator: mapOperator(c.Operator.Operator),
			Value:    c.Operator.Value,
		}, isAllOf)
	case *model.NumberSortCondition:
		appendCondition(query, model.SearchCondition{
			Type:     model.SearchConditionNumberSort,
			Operator: mapOperator(c.Operator.Operator),
			Value:    c.Operator.Value,
		}, isAllOf)
	}
}

func appendCondition(query *model.SearchQuery, sc model.SearchCondition, isAllOf bool) {
	if isAllOf {
		query.AllOf = append(query.AllOf, sc)
	} else {
		query.AnyOf = append(query.AnyOf, sc)
	}
}

func mapOperator(op string) model.SearchOperator {
	switch op {
	case model.OpIs:
		return model.SearchOperatorIs
	case model.OpIsNot:
		return model.SearchOperatorIsNot
	case model.OpIsNull:
		return model.SearchOperatorIsNull
	case model.OpIsNotNull:
		return model.SearchOperatorIsNotNull
	case model.OpContains:
		return model.SearchOperatorContains
	case model.OpDoesNotContain:
		return model.SearchOperatorNotContains
	case model.OpBefore:
		return model.SearchOperatorBefore
	case model.OpAfter:
		return model.SearchOperatorAfter
	case model.OpGreaterThan:
		return model.SearchOperatorGreaterThan
	case model.OpLessThan:
		return model.SearchOperatorLessThan
	default:
		return model.SearchOperatorIs
	}
}

func convertEqualityToSearchCondition[T any](condType model.SearchConditionType, op model.EqualityOp[T]) model.SearchCondition {
	return model.SearchCondition{
		Type:     condType,
		Operator: mapOperator(op.Operator),
		Value:    op.Value,
	}
}

func convertEqualityNullableToSearchCondition[T any](condType model.SearchConditionType, op model.EqualityNullableOp[T]) model.SearchCondition {
	sc := model.SearchCondition{
		Type:     condType,
		Operator: mapOperator(op.Operator),
	}
	if op.Value != nil {
		sc.Value = *op.Value
	}
	return sc
}

func convertStringToSearchCondition(condType model.SearchConditionType, op model.StringOp) model.SearchCondition {
	return model.SearchCondition{
		Type:     condType,
		Operator: mapOperator(op.Operator),
		Value:    op.Value,
	}
}

func convertDateToSearchCondition(condType model.SearchConditionType, op model.DateOp) model.SearchCondition {
	sc := model.SearchCondition{
		Type:     condType,
		Operator: mapOperator(op.Operator),
	}
	if op.DateTime != nil {
		sc.Value = *op.DateTime
	}
	return sc
}

func convertBooleanToSearchCondition(condType model.SearchConditionType, op model.BooleanOp) model.SearchCondition {
	// Boolean 条件转换为 IS true/false
	value := op.Operator == model.OpIsTrue
	return model.SearchCondition{
		Type:     condType,
		Operator: model.SearchOperatorIs,
		Value:    value,
	}
}

// ============================================================
// 辅助类型（用于复杂值的中间解析）
// ============================================================

// DateTimeValue 日期时间值（兼容多种格式）
type DateTimeValue struct {
	time.Time
}

// UnmarshalJSON 解析日期时间
func (d *DateTimeValue) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	// 尝试多种日期格式
	formats := []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z",
		"2006-01-02T15:04:05",
		"2006-01-02",
	}

	var parseErr error
	for _, format := range formats {
		t, err := time.Parse(format, s)
		if err == nil {
			d.Time = t
			return nil
		}
		parseErr = err
	}
	return fmt.Errorf("failed to parse datetime '%s': %w", s, parseErr)
}
