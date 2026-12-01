package postgres

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ============================================================
// OperatorTranslator 测试
// ============================================================

func TestTranslateEqualityOp(t *testing.T) {
	tests := []struct {
		name        string
		column      string
		op          model.EqualityOp[string]
		placeholder string
		wantSQL     string
		wantArgs    []interface{}
	}{
		{
			name:        "is operator",
			column:      "b.library_id",
			op:          model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-123"},
			placeholder: "?",
			wantSQL:     "b.library_id = ?",
			wantArgs:    []interface{}{"lib-123"},
		},
		{
			name:        "isNot operator",
			column:      "s.library_id",
			op:          model.EqualityOp[string]{Operator: model.OpIsNot, Value: "lib-456"},
			placeholder: "?",
			wantSQL:     "s.library_id != ?",
			wantArgs:    []interface{}{"lib-456"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSQL, gotArgs := TranslateEqualityOp(tt.column, tt.op, tt.placeholder)
			if gotSQL != tt.wantSQL {
				t.Errorf("SQL mismatch: got %q, want %q", gotSQL, tt.wantSQL)
			}
			if !argsEqual(gotArgs, tt.wantArgs) {
				t.Errorf("Args mismatch: got %v, want %v", gotArgs, tt.wantArgs)
			}
		})
	}
}

func TestTranslateStringOp(t *testing.T) {
	tests := []struct {
		name        string
		column      string
		op          model.StringOp
		placeholder string
		wantSQL     string
		wantArgs    []interface{}
	}{
		{
			name:        "is operator",
			column:      "bm.title",
			op:          model.StringOp{Operator: model.OpIs, Value: "Test Book"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("bm.title") + " = " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"Test Book"},
		},
		{
			name:        "isNot operator",
			column:      "bm.title",
			op:          model.StringOp{Operator: model.OpIsNot, Value: "Bad Book"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("bm.title") + " != " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"Bad Book"},
		},
		{
			name:        "contains operator",
			column:      "bm.title",
			op:          model.StringOp{Operator: model.OpContains, Value: "manga"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("bm.title") + " LIKE " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"%manga%"},
		},
		{
			name:        "doesNotContain operator",
			column:      "bm.title",
			op:          model.StringOp{Operator: model.OpDoesNotContain, Value: "bad"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("bm.title") + " NOT LIKE " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"%bad%"},
		},
		{
			name:        "beginsWith operator",
			column:      "sm.title",
			op:          model.StringOp{Operator: model.OpBeginsWith, Value: "One"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("sm.title") + " LIKE " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"One%"},
		},
		{
			name:        "doesNotBeginWith operator",
			column:      "sm.title",
			op:          model.StringOp{Operator: model.OpDoesNotBeginWith, Value: "Bad"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("sm.title") + " NOT LIKE " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"Bad%"},
		},
		{
			name:        "endsWith operator",
			column:      "sm.title",
			op:          model.StringOp{Operator: model.OpEndsWith, Value: "Vol.1"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("sm.title") + " LIKE " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"%Vol.1"},
		},
		{
			name:        "doesNotEndWith operator",
			column:      "sm.title",
			op:          model.StringOp{Operator: model.OpDoesNotEndWith, Value: ".tmp"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("sm.title") + " NOT LIKE " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"%.tmp"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSQL, gotArgs := TranslateStringOp(tt.column, tt.op, tt.placeholder)
			if gotSQL != tt.wantSQL {
				t.Errorf("SQL mismatch: got %q, want %q", gotSQL, tt.wantSQL)
			}
			if !argsEqual(gotArgs, tt.wantArgs) {
				t.Errorf("Args mismatch: got %v, want %v", gotArgs, tt.wantArgs)
			}
		})
	}
}

func TestTranslateBooleanOp(t *testing.T) {
	tests := []struct {
		name    string
		column  string
		op      model.BooleanOp
		wantSQL string
	}{
		{
			name:    "isTrue operator",
			column:  "b.one_shot",
			op:      model.BooleanOp{Operator: model.OpIsTrue},
			wantSQL: "b.one_shot = true",
		},
		{
			name:    "isFalse operator",
			column:  "s.one_shot",
			op:      model.BooleanOp{Operator: model.OpIsFalse},
			wantSQL: "s.one_shot = false",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSQL, gotArgs := TranslateBooleanOp(tt.column, tt.op)
			if gotSQL != tt.wantSQL {
				t.Errorf("SQL mismatch: got %q, want %q", gotSQL, tt.wantSQL)
			}
			if len(gotArgs) != 0 {
				t.Errorf("Expected no args, got %v", gotArgs)
			}
		})
	}
}

func TestTranslateDeletedOp(t *testing.T) {
	tests := []struct {
		name       string
		tableAlias string
		op         model.BooleanOp
		wantSQL    string
	}{
		{
			name:       "book deleted true",
			tableAlias: "b",
			op:         model.BooleanOp{Operator: model.OpIsTrue},
			wantSQL:    "b.deleted_date IS NOT NULL",
		},
		{
			name:       "book deleted false",
			tableAlias: "b",
			op:         model.BooleanOp{Operator: model.OpIsFalse},
			wantSQL:    "b.deleted_date IS NULL",
		},
		{
			name:       "series deleted true",
			tableAlias: "s",
			op:         model.BooleanOp{Operator: model.OpIsTrue},
			wantSQL:    "s.deleted_date IS NOT NULL",
		},
		{
			name:       "series deleted false",
			tableAlias: "s",
			op:         model.BooleanOp{Operator: model.OpIsFalse},
			wantSQL:    "s.deleted_date IS NULL",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSQL, gotArgs := TranslateDeletedOp(tt.tableAlias, tt.op)
			if gotSQL != tt.wantSQL {
				t.Errorf("SQL mismatch: got %q, want %q", gotSQL, tt.wantSQL)
			}
			if len(gotArgs) != 0 {
				t.Errorf("Expected no args, got %v", gotArgs)
			}
		})
	}
}

func TestTranslateNumericOp(t *testing.T) {
	tests := []struct {
		name        string
		column      string
		op          model.NumericOp[float32]
		placeholder string
		wantSQL     string
		wantArgs    []interface{}
	}{
		{
			name:        "is operator",
			column:      "bm.number_sort",
			op:          model.NumericOp[float32]{Operator: model.OpIs, Value: 1.0},
			placeholder: "?",
			wantSQL:     "bm.number_sort = ?",
			wantArgs:    []interface{}{float32(1.0)},
		},
		{
			name:        "isNot operator",
			column:      "bm.number_sort",
			op:          model.NumericOp[float32]{Operator: model.OpIsNot, Value: 0.0},
			placeholder: "?",
			wantSQL:     "bm.number_sort != ?",
			wantArgs:    []interface{}{float32(0.0)},
		},
		{
			name:        "greaterThan operator",
			column:      "bm.number_sort",
			op:          model.NumericOp[float32]{Operator: model.OpGreaterThan, Value: 5.0},
			placeholder: "?",
			wantSQL:     "bm.number_sort > ?",
			wantArgs:    []interface{}{float32(5.0)},
		},
		{
			name:        "lessThan operator",
			column:      "bm.number_sort",
			op:          model.NumericOp[float32]{Operator: model.OpLessThan, Value: 10.0},
			placeholder: "?",
			wantSQL:     "bm.number_sort < ?",
			wantArgs:    []interface{}{float32(10.0)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSQL, gotArgs := TranslateNumericOp(tt.column, tt.op, tt.placeholder)
			if gotSQL != tt.wantSQL {
				t.Errorf("SQL mismatch: got %q, want %q", gotSQL, tt.wantSQL)
			}
			if !argsEqual(gotArgs, tt.wantArgs) {
				t.Errorf("Args mismatch: got %v, want %v", gotArgs, tt.wantArgs)
			}
		})
	}
}

func TestTranslateEqualityNullableOp(t *testing.T) {
	strVal := "test-value"
	pm := NewPlaceholderManager(1)

	tests := []struct {
		name     string
		column   string
		op       model.EqualityNullableOp[string]
		wantSQL  string
		wantArgs []interface{}
	}{
		{
			name:     "isNull operator",
			column:   "sm.publisher",
			op:       model.EqualityNullableOp[string]{Operator: model.OpIsNull},
			wantSQL:  "sm.publisher IS NULL",
			wantArgs: nil,
		},
		{
			name:     "isNotNull operator",
			column:   "sm.publisher",
			op:       model.EqualityNullableOp[string]{Operator: model.OpIsNotNull},
			wantSQL:  "sm.publisher IS NOT NULL",
			wantArgs: nil,
		},
		{
			name:     "is operator with value",
			column:   "sm.publisher",
			op:       model.EqualityNullableOp[string]{Operator: model.OpIs, Value: &strVal},
			wantSQL:  "sm.publisher = ?",
			wantArgs: []interface{}{"test-value"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pm = NewPlaceholderManager(1) // Reset for each test
			gotSQL, gotArgs := TranslateEqualityNullableOp(tt.column, tt.op, pm.NextFunc())
			if gotSQL != tt.wantSQL {
				t.Errorf("SQL mismatch: got %q, want %q", gotSQL, tt.wantSQL)
			}
			if !argsEqual(gotArgs, tt.wantArgs) {
				t.Errorf("Args mismatch: got %v, want %v", gotArgs, tt.wantArgs)
			}
		})
	}
}

func TestTranslateNumericNullableOp(t *testing.T) {
	intVal := 18
	pm := NewPlaceholderManager(1)

	tests := []struct {
		name     string
		column   string
		op       model.NumericNullableOp[int]
		wantSQL  string
		wantArgs []interface{}
	}{
		{
			name:     "isNot should include nulls",
			column:   "sm.age_rating",
			op:       model.NumericNullableOp[int]{Operator: model.OpIsNot, Value: &intVal},
			wantSQL:  "sm.age_rating != ? OR sm.age_rating IS NULL",
			wantArgs: []interface{}{intVal},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pm = NewPlaceholderManager(1)
			gotSQL, gotArgs := TranslateNumericNullableOp(tt.column, tt.op, pm.NextFunc())
			if gotSQL != tt.wantSQL {
				t.Errorf("SQL mismatch: got %q, want %q", gotSQL, tt.wantSQL)
			}
			if !argsEqual(gotArgs, tt.wantArgs) {
				t.Errorf("Args mismatch: got %v, want %v", gotArgs, tt.wantArgs)
			}
		})
	}
}

func TestTranslateEqualityOpIgnoreCase(t *testing.T) {
	tests := []struct {
		name        string
		column      string
		op          model.EqualityOp[string]
		placeholder string
		wantSQL     string
		wantArgs    []interface{}
	}{
		{
			name:        "is operator",
			column:      "sm.publisher",
			op:          model.EqualityOp[string]{Operator: model.OpIs, Value: "Marvel"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("sm.publisher") + " = " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"Marvel"},
		},
		{
			name:        "isNot operator",
			column:      "sm.language",
			op:          model.EqualityOp[string]{Operator: model.OpIsNot, Value: "en"},
			placeholder: "?",
			wantSQL:     normalizeTextExpr("sm.language") + " != " + normalizeTextPlaceholder("?"),
			wantArgs:    []interface{}{"en"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSQL, gotArgs := TranslateEqualityOpIgnoreCase(tt.column, tt.op, tt.placeholder)
			if gotSQL != tt.wantSQL {
				t.Errorf("SQL mismatch: got %q, want %q", gotSQL, tt.wantSQL)
			}
			if !argsEqual(gotArgs, tt.wantArgs) {
				t.Errorf("Args mismatch: got %v, want %v", gotArgs, tt.wantArgs)
			}
		})
	}
}

func TestTranslateExistsOp(t *testing.T) {
	tagVal := "action"
	pm := NewPlaceholderManager(1)

	tests := []struct {
		name        string
		config      ExistsSubqueryBuilder
		op          model.EqualityNullableOp[string]
		valueColumn string
		wantSQL     string
		wantArgs    []interface{}
	}{
		{
			name: "isNull - no tags",
			config: ExistsSubqueryBuilder{
				Table:       "book_metadata_tag",
				Alias:       "bmt",
				JoinColumn:  "book_id",
				ParentAlias: "b",
			},
			op:          model.EqualityNullableOp[string]{Operator: model.OpIsNull},
			valueColumn: "tag",
			wantSQL:     "NOT EXISTS (SELECT 1 FROM book_metadata_tag bmt WHERE bmt.book_id = b.id)",
			wantArgs:    nil,
		},
		{
			name: "isNotNull - has tags",
			config: ExistsSubqueryBuilder{
				Table:       "book_metadata_tag",
				Alias:       "bmt",
				JoinColumn:  "book_id",
				ParentAlias: "b",
			},
			op:          model.EqualityNullableOp[string]{Operator: model.OpIsNotNull},
			valueColumn: "tag",
			wantSQL:     "EXISTS (SELECT 1 FROM book_metadata_tag bmt WHERE bmt.book_id = b.id)",
			wantArgs:    nil,
		},
		{
			name: "is - specific tag",
			config: ExistsSubqueryBuilder{
				Table:       "book_metadata_tag",
				Alias:       "bmt",
				JoinColumn:  "book_id",
				ParentAlias: "b",
			},
			op:          model.EqualityNullableOp[string]{Operator: model.OpIs, Value: &tagVal},
			valueColumn: "tag",
			wantSQL:     "EXISTS (SELECT 1 FROM book_metadata_tag bmt WHERE bmt.book_id = b.id AND bmt.tag = ?)",
			wantArgs:    []interface{}{"action"},
		},
		{
			name: "isNot - exclude tag",
			config: ExistsSubqueryBuilder{
				Table:       "book_metadata_tag",
				Alias:       "bmt",
				JoinColumn:  "book_id",
				ParentAlias: "b",
			},
			op:          model.EqualityNullableOp[string]{Operator: model.OpIsNot, Value: &tagVal},
			valueColumn: "tag",
			wantSQL:     "NOT EXISTS (SELECT 1 FROM book_metadata_tag bmt WHERE bmt.book_id = b.id AND bmt.tag = ?)",
			wantArgs:    []interface{}{"action"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pm = NewPlaceholderManager(1) // Reset for each test
			gotSQL, gotArgs := TranslateExistsOp(tt.config, tt.op, tt.valueColumn, pm.NextFunc())
			if gotSQL != tt.wantSQL {
				t.Errorf("SQL mismatch: got %q, want %q", gotSQL, tt.wantSQL)
			}
			if !argsEqual(gotArgs, tt.wantArgs) {
				t.Errorf("Args mismatch: got %v, want %v", gotArgs, tt.wantArgs)
			}
		})
	}
}

// ============================================================
// PlaceholderManager 测试
// ============================================================

func TestPlaceholderManager(t *testing.T) {
	pm := NewPlaceholderManager(1)

	// 测试连续生成占位符
	if got := pm.Next(); got != "?" {
		t.Errorf("Expected ?, got %s", got)
	}
	if got := pm.Next(); got != "?" {
		t.Errorf("Expected ?, got %s", got)
	}
	if got := pm.Next(); got != "?" {
		t.Errorf("Expected ?, got %s", got)
	}

	// 测试当前索引
	if got := pm.CurrentIndex(); got != 4 {
		t.Errorf("Expected index 4, got %d", got)
	}
}

func TestPlaceholderManager_StartIndex(t *testing.T) {
	pm := NewPlaceholderManager(5)

	if got := pm.Next(); got != "?" {
		t.Errorf("Expected ?, got %s", got)
	}
	if got := pm.Next(); got != "?" {
		t.Errorf("Expected ?, got %s", got)
	}
}
