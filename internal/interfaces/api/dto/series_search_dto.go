package dto

import (
	"encoding/json"
	"fmt"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ============================================================
// Series 搜索 DTO
// 处理 POST /api/v1/series/list 的 JSON 反序列化
// ============================================================

// SeriesSearchRequest Series 搜索请求
// 对应 POST /api/v1/series/list 的请求体
type SeriesSearchRequest struct {
	PageRequest
	LibraryIDs     []string           `json:"libraryIds,omitempty"`
	SearchTerm     string             `json:"searchTerm,omitempty"`
	Status         []string           `json:"status,omitempty"`
	ReadStatus     []string           `json:"readStatus,omitempty"`
	Publishers     []string           `json:"publishers,omitempty"`
	Languages      []string           `json:"languages,omitempty"`
	Genres         []string           `json:"genres,omitempty"`
	Tags           []string           `json:"tags,omitempty"`
	Authors        []string           `json:"authors,omitempty"`
	Condition      *SeriesCondWrapper `json:"condition,omitempty"`
	FullTextSearch string             `json:"fullTextSearch,omitempty"`
}

// ============================================================
// Series 条件包装器（用于 JSON 反序列化）
// ============================================================

// SeriesCondWrapper Series 条件包装器
// 实现 exactly-one-of JSON 反序列化逻辑
type SeriesCondWrapper struct {
	Condition model.SeriesCond
}

// UnmarshalJSON 自定义 JSON 反序列化
// 实现 exactly-one-of 校验：每个条件对象必须只有一个字段
func (w *SeriesCondWrapper) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("failed to parse series condition: %w", err)
	}

	// exactly-one-of 校验
	if len(raw) != 1 {
		return fmt.Errorf("series condition must have exactly one field, got %d", len(raw))
	}

	for key, value := range raw {
		cond, err := parseSeriesCondition(key, value)
		if err != nil {
			return err
		}
		w.Condition = cond
	}
	return nil
}

// parseSeriesCondition 解析单个 Series 条件
func parseSeriesCondition(key string, value json.RawMessage) (model.SeriesCond, error) {
	parser, ok := seriesConditionParsers[key]
	if !ok {
		return nil, fmt.Errorf("unknown series condition type: %s", key)
	}
	return parser(value)
}

type seriesConditionParser func(json.RawMessage) (model.SeriesCond, error)

var seriesConditionParsers = map[string]seriesConditionParser{
	"allOf": parseSeriesAllOfCondition,
	"anyOf": parseSeriesAnyOfCondition,
	"libraryId": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "libraryId", func(op model.EqualityOp[string]) model.SeriesCond { return &model.LibraryIdCondition{Operator: op} })
	},
	"collectionId": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "collectionId", func(op model.EqualityOp[string]) model.SeriesCond { return &model.CollectionIdCondition{Operator: op} })
	},
	"publisher": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "publisher", func(op model.EqualityOp[string]) model.SeriesCond { return &model.PublisherCondition{Operator: op} })
	},
	"language": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "language", func(op model.EqualityOp[string]) model.SeriesCond { return &model.LanguageCondition{Operator: op} })
	},
	"title": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "title", func(op model.StringOp) model.SeriesCond { return &model.TitleCondition{Operator: op} })
	},
	"titleSort": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "titleSort", func(op model.StringOp) model.SeriesCond { return &model.TitleSortCondition{Operator: op} })
	},
	"tag": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "tag", func(op model.EqualityNullableOp[string]) model.SeriesCond { return &model.TagCondition{Operator: op} })
	},
	"genre": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "genre", func(op model.EqualityNullableOp[string]) model.SeriesCond { return &model.GenreCondition{Operator: op} })
	},
	"sharingLabel": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "sharingLabel", func(op model.EqualityNullableOp[string]) model.SeriesCond {
			return &model.SharingLabelCondition{Operator: op}
		})
	},
	"author": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "author", func(op model.EqualityOp[model.AuthorMatch]) model.SeriesCond {
			return &model.AuthorCondition{Operator: op}
		})
	},
	"releaseDate": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "releaseDate", func(op model.DateOp) model.SeriesCond { return &model.ReleaseDateCondition{Operator: op} })
	},
	"oneshot": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "oneshot", func(op model.BooleanOp) model.SeriesCond { return &model.OneShotCondition{Operator: op} })
	},
	"oneShot": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "oneshot", func(op model.BooleanOp) model.SeriesCond { return &model.OneShotCondition{Operator: op} })
	},
	"deleted": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "deleted", func(op model.BooleanOp) model.SeriesCond { return &model.DeletedCondition{Operator: op} })
	},
	"complete": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "complete", func(op model.BooleanOp) model.SeriesCond { return &model.CompleteCondition{Operator: op} })
	},
	"readStatus": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "readStatus", func(op model.EqualityOp[model.ReadStatus]) model.SeriesCond {
			return &model.ReadStatusCondition{Operator: op}
		})
	},
	"seriesStatus": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "seriesStatus", func(op model.EqualityOp[model.SeriesStatus]) model.SeriesCond {
			return &model.SeriesStatusCondition{Operator: op}
		})
	},
	"ageRating": func(v json.RawMessage) (model.SeriesCond, error) {
		return parseSeriesTypedCondition(v, "ageRating", func(op model.NumericNullableOp[int]) model.SeriesCond { return &model.AgeRatingCondition{Operator: op} })
	},
}

func parseSeriesAllOfCondition(value json.RawMessage) (model.SeriesCond, error) {
	return parseSeriesContainerCondition(value, "allOf", func(conditions []model.SeriesCond) model.SeriesCond {
		return &model.SeriesAllOf{Conditions: conditions}
	})
}

func parseSeriesAnyOfCondition(value json.RawMessage) (model.SeriesCond, error) {
	return parseSeriesContainerCondition(value, "anyOf", func(conditions []model.SeriesCond) model.SeriesCond {
		return &model.SeriesAnyOf{Conditions: conditions}
	})
}

func parseSeriesContainerCondition(
	value json.RawMessage,
	key string,
	build func([]model.SeriesCond) model.SeriesCond,
) (model.SeriesCond, error) {
	var items []SeriesCondWrapper
	if err := json.Unmarshal(value, &items); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", key, err)
	}
	conditions := make([]model.SeriesCond, len(items))
	for i, item := range items {
		conditions[i] = item.Condition
	}
	return build(conditions), nil
}

func parseSeriesTypedCondition[T any](
	value json.RawMessage,
	key string,
	build func(T) model.SeriesCond,
) (model.SeriesCond, error) {
	var op T
	if err := json.Unmarshal(value, &op); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", key, err)
	}
	return build(op), nil
}

// ToModel 转换为 domain model 条件
func (w *SeriesCondWrapper) ToModel() model.SeriesCond {
	if w == nil {
		return nil
	}
	return w.Condition
}
