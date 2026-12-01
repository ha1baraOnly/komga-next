package postgres

import (
	"strings"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// TestSeriesQueryBuilder_Build 测试基础构建
func TestSeriesQueryBuilder_Build(t *testing.T) {
	t.Run("nil condition", func(t *testing.T) {
		builder := NewSeriesQueryBuilder("user-123")
		result := builder.Build(nil)

		if result.WhereClause != "" {
			t.Errorf("WhereClause = %v, want empty", result.WhereClause)
		}
		if len(result.Joins) != 0 {
			t.Errorf("len(Joins) = %d, want 0", len(result.Joins))
		}
	})
}

// TestSeriesQueryBuilder_LibraryId 测试图书馆 ID 条件
func TestSeriesQueryBuilder_LibraryId(t *testing.T) {
	tests := []struct {
		name     string
		cond     model.SeriesCond
		wantSQL  string
		wantArgs int
	}{
		{
			name: "is",
			cond: &model.LibraryIdCondition{
				Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-123"},
			},
			wantSQL:  "s.library_id = ?",
			wantArgs: 1,
		},
		{
			name: "isNot",
			cond: &model.LibraryIdCondition{
				Operator: model.EqualityOp[string]{Operator: model.OpIsNot, Value: "lib-456"},
			},
			wantSQL:  "s.library_id != ?",
			wantArgs: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("")
			result := builder.Build(tt.cond)

			if result.WhereClause != tt.wantSQL {
				t.Errorf("WhereClause = %v, want %v", result.WhereClause, tt.wantSQL)
			}
			if len(result.Args) != tt.wantArgs {
				t.Errorf("len(Args) = %d, want %d", len(result.Args), tt.wantArgs)
			}
		})
	}
}

// TestSeriesQueryBuilder_Title 测试标题条件
func TestSeriesQueryBuilder_Title(t *testing.T) {
	tests := []struct {
		name     string
		operator string
		value    string
		wantSQL  string
	}{
		{"contains", model.OpContains, "manga", "LOWER(unaccent(COALESCE(sm.title, ''))) LIKE LOWER(unaccent(COALESCE(?::text, '')))"},
		{"doesNotContain", model.OpDoesNotContain, "test", "LOWER(unaccent(COALESCE(sm.title, ''))) NOT LIKE LOWER(unaccent(COALESCE(?::text, '')))"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("")
			result := builder.Build(&model.TitleCondition{
				Operator: model.StringOp{Operator: tt.operator, Value: tt.value},
			})

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			if len(result.Joins) == 0 {
				t.Error("Should have SeriesMetadataJoin")
			}
		})
	}
}

// TestSeriesQueryBuilder_TitleSort 测试排序标题条件
func TestSeriesQueryBuilder_TitleSort(t *testing.T) {
	tests := []struct {
		name     string
		operator string
		value    string
		wantSQL  string
	}{
		{"is", model.OpIs, "manga", "LOWER(unaccent(COALESCE(sm.title_sort, ''))) = LOWER(unaccent(COALESCE(?::text, '')))"},
		{"contains", model.OpContains, "test", "LOWER(unaccent(COALESCE(sm.title_sort, ''))) LIKE LOWER(unaccent(COALESCE(?::text, '')))"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("")
			result := builder.Build(&model.TitleSortCondition{
				Operator: model.StringOp{Operator: tt.operator, Value: tt.value},
			})

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			if len(result.Joins) == 0 {
				t.Error("Should have SeriesMetadataJoin")
			}
		})
	}
}

// TestSeriesQueryBuilder_CollectionId 测试合集 ID 条件
func TestSeriesQueryBuilder_CollectionId(t *testing.T) {
	tests := []struct {
		name     string
		op       string
		wantJoin bool
		wantSQL  string
	}{
		{
			name:     "is",
			op:       model.OpIs,
			wantJoin: true,
			wantSQL:  "cs_col_456.collection_id = ?",
		},
		{
			name:     "isNot",
			op:       model.OpIsNot,
			wantJoin: false,
			wantSQL:  "cs_excluded.collection_id = ? AND cs_excluded.series_id = s.id",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("")
			result := builder.Build(&model.CollectionIdCondition{
				Operator: model.EqualityOp[string]{Operator: tt.op, Value: "col-456"},
			})

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			if tt.wantJoin && len(result.Joins) == 0 {
				t.Error("Should have CollectionJoin")
			}
			if !tt.wantJoin {
				if !strings.Contains(result.WhereClause, "NOT EXISTS") || !strings.Contains(result.WhereClause, "WITH ORDINALITY") {
					t.Errorf("IS NOT must exclude members using the JSON relation: %s", result.WhereClause)
				}
				if strings.Contains(result.WhereClause, "collection_series") {
					t.Errorf("IS NOT references nonexistent collection_series table: %s", result.WhereClause)
				}
			}
		})
	}
}

// TestSeriesQueryBuilder_Tag 测试标签条件（使用 JSON 数组查询 + book_metadata_aggregation_tag）
func TestSeriesQueryBuilder_Tag(t *testing.T) {
	tests := []struct {
		name    string
		cond    model.TagCondition
		wantSQL string
	}{
		{
			name: "isNull",
			cond: model.TagCondition{
				Operator: model.EqualityNullableOp[string]{Operator: model.OpIsNull},
			},
			wantSQL: "sm.tags IS NULL OR jsonb_array_length",
		},
		{
			name: "isNotNull",
			cond: model.TagCondition{
				Operator: model.EqualityNullableOp[string]{Operator: model.OpIsNotNull},
			},
			wantSQL: "sm.tags IS NOT NULL AND jsonb_array_length",
		},
		{
			name: "is",
			cond: model.TagCondition{
				Operator: model.EqualityNullableOp[string]{
					Operator: model.OpIs,
					Value:    ptr("action"),
				},
			},
			wantSQL: "jsonb_array_elements_text",
		},
		{
			name: "isNot",
			cond: model.TagCondition{
				Operator: model.EqualityNullableOp[string]{
					Operator: model.OpIsNot,
					Value:    ptr("action"),
				},
			},
			wantSQL: "NOT EXISTS",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("")
			result := builder.Build(&tt.cond)

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			// 应该有 SeriesMetadataJoin
			if len(result.Joins) == 0 {
				t.Error("Should have SeriesMetadataJoin")
			}
		})
	}
}

// TestSeriesQueryBuilder_Genre 测试类型条件（使用 JSON 数组查询）
func TestSeriesQueryBuilder_Genre(t *testing.T) {
	tests := []struct {
		name    string
		cond    model.GenreCondition
		wantSQL string
	}{
		{
			name: "isNull",
			cond: model.GenreCondition{
				Operator: model.EqualityNullableOp[string]{Operator: model.OpIsNull},
			},
			wantSQL: "sm.genres IS NULL OR jsonb_array_length",
		},
		{
			name: "is",
			cond: model.GenreCondition{
				Operator: model.EqualityNullableOp[string]{
					Operator: model.OpIs,
					Value:    ptr("Action"),
				},
			},
			wantSQL: "jsonb_array_elements_text",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("")
			result := builder.Build(&tt.cond)

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			// 应该有 SeriesMetadataJoin
			if len(result.Joins) == 0 {
				t.Error("Should have SeriesMetadataJoin")
			}
		})
	}
}

// TestSeriesQueryBuilder_Publisher 测试出版商条件
func TestSeriesQueryBuilder_Publisher(t *testing.T) {
	builder := NewSeriesQueryBuilder("")
	result := builder.Build(&model.PublisherCondition{
		Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "DC Comics"},
	})

	if !strings.Contains(result.WhereClause, "LOWER(unaccent(COALESCE(sm.publisher, ''))) = LOWER(unaccent(COALESCE(?::text, '')))") {
		t.Errorf("WhereClause = %v, should contain normalized publisher compare", result.WhereClause)
	}
	if len(result.Joins) == 0 {
		t.Error("Should have SeriesMetadataJoin")
	}
}

// TestSeriesQueryBuilder_Language 测试语言条件
func TestSeriesQueryBuilder_Language(t *testing.T) {
	builder := NewSeriesQueryBuilder("")
	result := builder.Build(&model.LanguageCondition{
		Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "ja"},
	})

	if !strings.Contains(result.WhereClause, "LOWER(unaccent(COALESCE(sm.language, ''))) = LOWER(unaccent(COALESCE(?::text, '')))") {
		t.Errorf("WhereClause = %v, should contain normalized language compare", result.WhereClause)
	}
}

// TestSeriesQueryBuilder_Complete 测试完结状态条件
func TestSeriesQueryBuilder_Complete(t *testing.T) {
	tests := []struct {
		name    string
		op      string
		wantSQL string
	}{
		{
			name:    "isTrue",
			op:      model.OpIsTrue,
			wantSQL: "sm.total_book_count IS NOT NULL AND sm.total_book_count = s.book_count",
		},
		{
			name:    "isFalse",
			op:      model.OpIsFalse,
			wantSQL: "sm.total_book_count IS NOT NULL AND sm.total_book_count != s.book_count",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("")
			result := builder.Build(&model.CompleteCondition{
				Operator: model.BooleanOp{Operator: tt.op},
			})

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			if len(result.Joins) == 0 {
				t.Error("Should have SeriesMetadataJoin")
			}
		})
	}
}

// TestSeriesQueryBuilder_AgeRating 测试年龄评级条件
func TestSeriesQueryBuilder_AgeRating(t *testing.T) {
	tests := []struct {
		name    string
		cond    model.AgeRatingCondition
		wantSQL string
	}{
		{
			name: "isNull",
			cond: model.AgeRatingCondition{
				Operator: model.NumericNullableOp[int]{Operator: model.OpIsNull},
			},
			wantSQL: "sm.age_rating IS NULL",
		},
		{
			name: "is",
			cond: model.AgeRatingCondition{
				Operator: model.NumericNullableOp[int]{
					Operator: model.OpIs,
					Value:    ptr(int(18)),
				},
			},
			wantSQL: "sm.age_rating = ?",
		},
		{
			name: "greaterThan",
			cond: model.AgeRatingCondition{
				Operator: model.NumericNullableOp[int]{
					Operator: model.OpGreaterThan,
					Value:    ptr(int(12)),
				},
			},
			wantSQL: "sm.age_rating > ?",
		},
		{
			name: "lessThan",
			cond: model.AgeRatingCondition{
				Operator: model.NumericNullableOp[int]{
					Operator: model.OpLessThan,
					Value:    ptr(int(18)),
				},
			},
			wantSQL: "sm.age_rating < ?",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("")
			result := builder.Build(&tt.cond)

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
		})
	}
}

// TestSeriesQueryBuilder_SeriesStatus 测试系列状态条件
func TestSeriesQueryBuilder_SeriesStatus(t *testing.T) {
	builder := NewSeriesQueryBuilder("")
	result := builder.Build(&model.SeriesStatusCondition{
		Operator: model.EqualityOp[model.SeriesStatus]{
			Operator: model.OpIs,
			Value:    model.SeriesStatusOngoing,
		},
	})

	if !strings.Contains(result.WhereClause, "sm.status = ?") {
		t.Errorf("WhereClause = %v, should contain sm.status = ?", result.WhereClause)
	}
	if len(result.Args) == 0 || result.Args[0] != "ONGOING" {
		t.Errorf("Args[0] = %v, want ONGOING", result.Args)
	}
}

// TestSeriesQueryBuilder_AllOf 测试 AND 组合条件
func TestSeriesQueryBuilder_AllOf(t *testing.T) {
	builder := NewSeriesQueryBuilder("")
	result := builder.Build(&model.SeriesAllOf{
		Conditions: []model.SeriesCond{
			&model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-1"}},
			&model.PublisherCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "DC"}},
		},
	})

	if !strings.Contains(result.WhereClause, "AND") {
		t.Error("WhereClause should contain AND")
	}
}

// TestSeriesQueryBuilder_AnyOf 测试 OR 组合条件
func TestSeriesQueryBuilder_AnyOf(t *testing.T) {
	builder := NewSeriesQueryBuilder("")
	result := builder.Build(&model.SeriesAnyOf{
		Conditions: []model.SeriesCond{
			&model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-1"}},
			&model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-2"}},
		},
	})

	if !strings.Contains(result.WhereClause, "OR") {
		t.Error("WhereClause should contain OR")
	}
}

// TestSeriesQueryBuilder_ReadStatus 测试阅读状态条件
func TestSeriesQueryBuilder_ReadStatus(t *testing.T) {
	tests := []struct {
		name    string
		status  model.ReadStatus
		op      string
		wantSQL string
	}{
		{
			name:    "unread is",
			status:  model.ReadStatusUnread,
			op:      model.OpIs,
			wantSQL: "rps.read_count IS NULL",
		},
		{
			name:    "inProgress is",
			status:  model.ReadStatusInProgress,
			op:      model.OpIs,
			wantSQL: "rps.read_count != s.book_count",
		},
		{
			name:    "read is",
			status:  model.ReadStatusRead,
			op:      model.OpIs,
			wantSQL: "rps.read_count = s.book_count",
		},
		{
			name:    "unread isNot",
			status:  model.ReadStatusUnread,
			op:      model.OpIsNot,
			wantSQL: "rps.read_count IS NOT NULL",
		},
		{
			name:    "read isNot",
			status:  model.ReadStatusRead,
			op:      model.OpIsNot,
			wantSQL: "(rps.read_count != s.book_count OR rps.read_count IS NULL)",
		},
		{
			name:    "inProgress isNot",
			status:  model.ReadStatusInProgress,
			op:      model.OpIsNot,
			wantSQL: "(rps.read_count = s.book_count OR rps.read_count IS NULL)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("user-123")
			result := builder.Build(&model.ReadStatusCondition{
				Operator: model.EqualityOp[model.ReadStatus]{
					Operator: tt.op,
					Value:    tt.status,
				},
			})

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			if len(result.Joins) == 0 {
				t.Error("Should have SeriesReadProgressJoin")
			}
		})
	}

	t.Run("no user", func(t *testing.T) {
		builder := NewSeriesQueryBuilder("") // empty user ID
		result := builder.Build(&model.ReadStatusCondition{
			Operator: model.EqualityOp[model.ReadStatus]{
				Operator: model.OpIs,
				Value:    model.ReadStatusRead,
			},
		})

		if result.WhereClause != "1 = 0" {
			t.Errorf("WhereClause = %v, want 1 = 0", result.WhereClause)
		}
	})
}

// TestSeriesQueryBuilder_SharingLabel 测试分享标签条件（使用 JSON 数组查询）
func TestSeriesQueryBuilder_SharingLabel(t *testing.T) {
	tests := []struct {
		name    string
		cond    model.SharingLabelCondition
		wantSQL string
	}{
		{
			name: "isNull",
			cond: model.SharingLabelCondition{
				Operator: model.EqualityNullableOp[string]{Operator: model.OpIsNull},
			},
			wantSQL: "sm.sharing_labels IS NULL OR jsonb_array_length",
		},
		{
			name: "is",
			cond: model.SharingLabelCondition{
				Operator: model.EqualityNullableOp[string]{
					Operator: model.OpIs,
					Value:    ptr("public"),
				},
			},
			wantSQL: "jsonb_array_elements_text",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewSeriesQueryBuilder("")
			result := builder.Build(&tt.cond)

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			// 应该有 SeriesMetadataJoin
			if len(result.Joins) == 0 {
				t.Error("Should have SeriesMetadataJoin")
			}
		})
	}
}
