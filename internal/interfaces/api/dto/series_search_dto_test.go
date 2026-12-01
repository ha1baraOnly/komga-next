package dto

import (
	"encoding/json"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// TestSeriesCondWrapper_UnmarshalJSON 测试 Series 条件 JSON 反序列化
func TestSeriesCondWrapper_UnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
		check   func(*testing.T, model.SeriesCond)
	}{
		{
			name:    "libraryId is",
			input:   `{"libraryId":{"operator":"is","value":"lib-123"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.LibraryIdCondition)
				if !ok {
					t.Fatalf("expected *LibraryIdCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIs {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIs)
				}
			},
		},
		{
			name:    "title contains",
			input:   `{"title":{"operator":"contains","value":"test"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.TitleCondition)
				if !ok {
					t.Fatalf("expected *TitleCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpContains {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpContains)
				}
			},
		},
		{
			name:    "titleSort beginsWith",
			input:   `{"titleSort":{"operator":"beginsWith","value":"The"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.TitleSortCondition)
				if !ok {
					t.Fatalf("expected *TitleSortCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpBeginsWith {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpBeginsWith)
				}
			},
		},
		{
			name:    "collectionId isNot",
			input:   `{"collectionId":{"operator":"isNot","value":"col-456"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.CollectionIdCondition)
				if !ok {
					t.Fatalf("expected *CollectionIdCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIsNot {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIsNot)
				}
			},
		},
		{
			name:    "publisher is",
			input:   `{"publisher":{"operator":"is","value":"DC Comics"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.PublisherCondition)
				if !ok {
					t.Fatalf("expected *PublisherCondition, got %T", cond)
				}
				if c.Operator.Value != "DC Comics" {
					t.Errorf("Value = %s, want DC Comics", c.Operator.Value)
				}
			},
		},
		{
			name:    "language is",
			input:   `{"language":{"operator":"is","value":"ja"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.LanguageCondition)
				if !ok {
					t.Fatalf("expected *LanguageCondition, got %T", cond)
				}
				if c.Operator.Value != "ja" {
					t.Errorf("Value = %s, want ja", c.Operator.Value)
				}
			},
		},
		{
			name:    "tag isNull",
			input:   `{"tag":{"operator":"isNull"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.TagCondition)
				if !ok {
					t.Fatalf("expected *TagCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIsNull {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIsNull)
				}
			},
		},
		{
			name:    "genre is",
			input:   `{"genre":{"operator":"is","value":"Action"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.GenreCondition)
				if !ok {
					t.Fatalf("expected *GenreCondition, got %T", cond)
				}
				if c.Operator.Value == nil || *c.Operator.Value != "Action" {
					t.Errorf("Value = %v, want Action", c.Operator.Value)
				}
			},
		},
		{
			name:    "sharingLabel isNotNull",
			input:   `{"sharingLabel":{"operator":"isNotNull"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.SharingLabelCondition)
				if !ok {
					t.Fatalf("expected *SharingLabelCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIsNotNull {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIsNotNull)
				}
			},
		},
		{
			name:    "releaseDate after",
			input:   `{"releaseDate":{"operator":"after","dateTime":"2023-01-01T00:00:00Z"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.ReleaseDateCondition)
				if !ok {
					t.Fatalf("expected *ReleaseDateCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpAfter {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpAfter)
				}
			},
		},
		{
			name:    "releaseDate isInTheLast",
			input:   `{"releaseDate":{"operator":"isInTheLast","duration":"P30D"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.ReleaseDateCondition)
				if !ok {
					t.Fatalf("expected *ReleaseDateCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIsInTheLast {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIsInTheLast)
				}
				if c.Operator.Duration == nil || *c.Operator.Duration != "P30D" {
					t.Errorf("Duration = %v, want P30D", c.Operator.Duration)
				}
			},
		},
		{
			name:    "oneshot isTrue",
			input:   `{"oneshot":{"operator":"isTrue"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				if _, ok := cond.(*model.OneShotCondition); !ok {
					t.Fatalf("expected *OneShotCondition, got %T", cond)
				}
			},
		},
		{
			name:    "complete isTrue",
			input:   `{"complete":{"operator":"isTrue"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				if _, ok := cond.(*model.CompleteCondition); !ok {
					t.Fatalf("expected *CompleteCondition, got %T", cond)
				}
			},
		},
		{
			name:    "ageRating greaterThan",
			input:   `{"ageRating":{"operator":"greaterThan","value":18}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.AgeRatingCondition)
				if !ok {
					t.Fatalf("expected *AgeRatingCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpGreaterThan {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpGreaterThan)
				}
			},
		},
		{
			name:    "seriesStatus is",
			input:   `{"seriesStatus":{"operator":"is","value":"ONGOING"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.SeriesStatusCondition)
				if !ok {
					t.Fatalf("expected *SeriesStatusCondition, got %T", cond)
				}
				if c.Operator.Value != model.SeriesStatusOngoing {
					t.Errorf("Value = %s, want ONGOING", c.Operator.Value)
				}
			},
		},
		{
			name:    "allOf container",
			input:   `{"allOf":[{"libraryId":{"operator":"is","value":"lib-1"}},{"publisher":{"operator":"is","value":"DC"}}]}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.SeriesAllOf)
				if !ok {
					t.Fatalf("expected *SeriesAllOf, got %T", cond)
				}
				if len(c.Conditions) != 2 {
					t.Errorf("len(Conditions) = %d, want 2", len(c.Conditions))
				}
			},
		},
		{
			name:    "anyOf container",
			input:   `{"anyOf":[{"genre":{"operator":"is","value":"Action"}},{"genre":{"operator":"is","value":"Adventure"}}]}`,
			wantErr: false,
			check: func(t *testing.T, cond model.SeriesCond) {
				c, ok := cond.(*model.SeriesAnyOf)
				if !ok {
					t.Fatalf("expected *SeriesAnyOf, got %T", cond)
				}
				if len(c.Conditions) != 2 {
					t.Errorf("len(Conditions) = %d, want 2", len(c.Conditions))
				}
			},
		},
		{
			name:    "unknown condition type",
			input:   `{"unknownField":{"operator":"is","value":"test"}}`,
			wantErr: true,
			check:   nil,
		},
		{
			name:    "multiple fields error",
			input:   `{"libraryId":{"operator":"is","value":"lib-1"},"title":{"operator":"contains","value":"test"}}`,
			wantErr: true,
			check:   nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var wrapper SeriesCondWrapper
			err := json.Unmarshal([]byte(tt.input), &wrapper)
			if (err != nil) != tt.wantErr {
				t.Errorf("UnmarshalJSON() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if err == nil && tt.check != nil {
				tt.check(t, wrapper.Condition)
			}
		})
	}
}

// TestSeriesCondWrapper_ToModel 测试转换为 domain model
func TestSeriesCondWrapper_ToModel(t *testing.T) {
	t.Run("nil wrapper", func(t *testing.T) {
		var w *SeriesCondWrapper
		if got := w.ToModel(); got != nil {
			t.Errorf("ToModel() = %v, want nil", got)
		}
	})

	t.Run("nil condition", func(t *testing.T) {
		w := &SeriesCondWrapper{Condition: nil}
		if got := w.ToModel(); got != nil {
			t.Errorf("ToModel() = %v, want nil", got)
		}
	})

	t.Run("with condition", func(t *testing.T) {
		w := &SeriesCondWrapper{
			Condition: &model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-123"}},
		}
		got := w.ToModel()
		if _, ok := got.(*model.LibraryIdCondition); !ok {
			t.Errorf("ToModel() = %T, want *LibraryIdCondition", got)
		}
	})
}

// TestSeriesSearchRequest_Unmarshal 测试完整请求反序列化
func TestSeriesSearchRequest_Unmarshal(t *testing.T) {
	input := `{
		"page": 1,
		"size": 50,
		"sort": ["created,desc"],
		"libraryIds": ["lib-1"],
		"searchTerm": "spider",
		"publishers": ["Marvel"],
		"genres": ["Action"],
		"condition": {
			"anyOf": [
				{"title": {"operator": "contains", "value": "spiderman"}},
				{"publisher": {"operator": "is", "value": "Marvel"}}
			]
		}
	}`

	var req SeriesSearchRequest
	err := json.Unmarshal([]byte(input), &req)
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if req.Page != 1 {
		t.Errorf("Page = %d, want 1", req.Page)
	}
	if req.Size != 50 {
		t.Errorf("Size = %d, want 50", req.Size)
	}
	if len(req.LibraryIDs) != 1 {
		t.Errorf("len(LibraryIDs) = %d, want 1", len(req.LibraryIDs))
	}
	if len(req.Publishers) != 1 || req.Publishers[0] != "Marvel" {
		t.Errorf("Publishers = %v, want [Marvel]", req.Publishers)
	}
	if req.Condition == nil {
		t.Fatal("Condition is nil")
	}
	if _, ok := req.Condition.Condition.(*model.SeriesAnyOf); !ok {
		t.Errorf("Condition = %T, want *SeriesAnyOf", req.Condition.Condition)
	}
}
