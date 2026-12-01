package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// TestBookCondWrapper_UnmarshalJSON 测试 Book 条件 JSON 反序列化
func TestBookCondWrapper_UnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
		check   func(*testing.T, model.BookCond)
	}{
		{
			name:    "libraryId is",
			input:   `{"libraryId":{"operator":"is","value":"lib-123"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.LibraryIdCondition)
				if !ok {
					t.Fatalf("expected *LibraryIdCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIs {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIs)
				}
				if c.Operator.Value != "lib-123" {
					t.Errorf("Value = %s, want lib-123", c.Operator.Value)
				}
			},
		},
		{
			name:    "title contains",
			input:   `{"title":{"operator":"contains","value":"test"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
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
			name:    "bookId isNot",
			input:   `{"bookId":{"operator":"isNot","value":"book-456"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.BookIdCondition)
				if !ok {
					t.Fatalf("expected *BookIdCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIsNot {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIsNot)
				}
				if c.Operator.Value != "book-456" {
					t.Errorf("Value = %s, want book-456", c.Operator.Value)
				}
			},
		},
		{
			name:    "seriesId isNot",
			input:   `{"seriesId":{"operator":"isNot","value":"series-456"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.SeriesIdCondition)
				if !ok {
					t.Fatalf("expected *SeriesIdCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIsNot {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIsNot)
				}
			},
		},
		{
			name:    "tag isNull",
			input:   `{"tag":{"operator":"isNull"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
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
			name:    "author with name and role",
			input:   `{"author":{"operator":"is","value":{"name":"John Doe","role":"writer"}}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.AuthorCondition)
				if !ok {
					t.Fatalf("expected *AuthorCondition, got %T", cond)
				}
				if c.Operator.Value.Name == nil || *c.Operator.Value.Name != "John Doe" {
					t.Errorf("Name = %v, want John Doe", c.Operator.Value.Name)
				}
				if c.Operator.Value.Role == nil || *c.Operator.Value.Role != "writer" {
					t.Errorf("Role = %v, want writer", c.Operator.Value.Role)
				}
			},
		},
		{
			name:    "oneshot isTrue",
			input:   `{"oneshot":{"operator":"isTrue"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.OneShotCondition)
				if !ok {
					t.Fatalf("expected *OneShotCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIsTrue {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIsTrue)
				}
			},
		},
		{
			name:    "deleted isFalse",
			input:   `{"deleted":{"operator":"isFalse"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.DeletedCondition)
				if !ok {
					t.Fatalf("expected *DeletedCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpIsFalse {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpIsFalse)
				}
			},
		},
		{
			name:    "releaseDate before",
			input:   `{"releaseDate":{"operator":"before","dateTime":"2024-01-01T00:00:00Z"}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.ReleaseDateCondition)
				if !ok {
					t.Fatalf("expected *ReleaseDateCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpBefore {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpBefore)
				}
				if c.Operator.DateTime == nil {
					t.Fatal("DateTime is nil")
				}
				expected := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
				if !c.Operator.DateTime.Equal(expected) {
					t.Errorf("DateTime = %v, want %v", c.Operator.DateTime, expected)
				}
			},
		},
		{
			name:    "numberSort greaterThan",
			input:   `{"numberSort":{"operator":"greaterThan","value":5.5}}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.NumberSortCondition)
				if !ok {
					t.Fatalf("expected *NumberSortCondition, got %T", cond)
				}
				if c.Operator.Operator != model.OpGreaterThan {
					t.Errorf("Operator = %s, want %s", c.Operator.Operator, model.OpGreaterThan)
				}
			},
		},
		{
			name:    "allOf container",
			input:   `{"allOf":[{"libraryId":{"operator":"is","value":"lib-1"}},{"title":{"operator":"contains","value":"test"}}]}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.BookAllOf)
				if !ok {
					t.Fatalf("expected *BookAllOf, got %T", cond)
				}
				if len(c.Conditions) != 2 {
					t.Errorf("len(Conditions) = %d, want 2", len(c.Conditions))
				}
			},
		},
		{
			name:    "anyOf container",
			input:   `{"anyOf":[{"libraryId":{"operator":"is","value":"lib-1"}},{"libraryId":{"operator":"is","value":"lib-2"}}]}`,
			wantErr: false,
			check: func(t *testing.T, cond model.BookCond) {
				c, ok := cond.(*model.BookAnyOf)
				if !ok {
					t.Fatalf("expected *BookAnyOf, got %T", cond)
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
			var wrapper BookCondWrapper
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

// TestBookCondWrapper_ToModel 测试转换为 domain model
func TestBookCondWrapper_ToModel(t *testing.T) {
	t.Run("nil wrapper", func(t *testing.T) {
		var w *BookCondWrapper
		if got := w.ToModel(); got != nil {
			t.Errorf("ToModel() = %v, want nil", got)
		}
	})

	t.Run("nil condition", func(t *testing.T) {
		w := &BookCondWrapper{Condition: nil}
		if got := w.ToModel(); got != nil {
			t.Errorf("ToModel() = %v, want nil", got)
		}
	})

	t.Run("with condition", func(t *testing.T) {
		w := &BookCondWrapper{
			Condition: &model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-123"}},
		}
		got := w.ToModel()
		if _, ok := got.(*model.LibraryIdCondition); !ok {
			t.Errorf("ToModel() = %T, want *LibraryIdCondition", got)
		}
	})
}

// TestBookSearchRequest_Unmarshal 测试完整请求反序列化
func TestBookSearchRequest_Unmarshal(t *testing.T) {
	input := `{
		"page": 0,
		"size": 20,
		"sort": ["title,ASC"],
		"libraryIds": ["lib-1", "lib-2"],
		"searchTerm": "test",
		"condition": {
			"allOf": [
				{"libraryId": {"operator": "is", "value": "lib-1"}},
				{"title": {"operator": "contains", "value": "manga"}}
			]
		}
	}`

	var req BookSearchRequest
	err := json.Unmarshal([]byte(input), &req)
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if req.Page != 0 {
		t.Errorf("Page = %d, want 0", req.Page)
	}
	if req.Size != 20 {
		t.Errorf("Size = %d, want 20", req.Size)
	}
	if len(req.LibraryIDs) != 2 {
		t.Errorf("len(LibraryIDs) = %d, want 2", len(req.LibraryIDs))
	}
	if req.Condition == nil {
		t.Fatal("Condition is nil")
	}
	if _, ok := req.Condition.Condition.(*model.BookAllOf); !ok {
		t.Errorf("Condition = %T, want *BookAllOf", req.Condition.Condition)
	}
}

func TestBookCondWrapper_ToSearchQuery_PosterAndNumberSort(t *testing.T) {
	selected := true
	w := &BookCondWrapper{
		Condition: &model.BookAllOf{
			Conditions: []model.BookCond{
				&model.PosterCondition{
					Operator: model.EqualityOp[model.PosterMatch]{
						Operator: model.OpIsNot,
						Value: model.PosterMatch{
							Selected: &selected,
						},
					},
				},
				&model.NumberSortCondition{
					Operator: model.NumericOp[float32]{
						Operator: model.OpGreaterThan,
						Value:    5.5,
					},
				},
			},
		},
	}

	query := w.ToSearchQuery()
	if query == nil {
		t.Fatal("ToSearchQuery() returned nil")
	}
	if len(query.AllOf) != 2 {
		t.Fatalf("len(AllOf) = %d, want 2", len(query.AllOf))
	}

	var posterCond *model.SearchCondition
	var numberSortCond *model.SearchCondition
	for i := range query.AllOf {
		switch query.AllOf[i].Type {
		case model.SearchConditionPoster:
			posterCond = &query.AllOf[i]
		case model.SearchConditionNumberSort:
			numberSortCond = &query.AllOf[i]
		}
	}

	if posterCond == nil {
		t.Fatal("poster condition not converted into SearchQuery")
	}
	if posterCond.Operator != model.SearchOperatorIsNot {
		t.Fatalf("poster operator = %s, want %s", posterCond.Operator, model.SearchOperatorIsNot)
	}
	poster, ok := posterCond.Value.(model.PosterMatch)
	if !ok {
		t.Fatalf("poster value type = %T, want model.PosterMatch", posterCond.Value)
	}
	if poster.Selected == nil || !*poster.Selected {
		t.Fatalf("poster selected = %v, want true", poster.Selected)
	}

	if numberSortCond == nil {
		t.Fatal("numberSort condition not converted into SearchQuery")
	}
	if numberSortCond.Operator != model.SearchOperatorGreaterThan {
		t.Fatalf("numberSort operator = %s, want %s", numberSortCond.Operator, model.SearchOperatorGreaterThan)
	}
	value, ok := numberSortCond.Value.(float32)
	if !ok {
		t.Fatalf("numberSort value type = %T, want float32", numberSortCond.Value)
	}
	if value != 5.5 {
		t.Fatalf("numberSort value = %v, want 5.5", value)
	}
}
