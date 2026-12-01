package postgres

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// TestBookQueryBuilder_Build 测试基础构建
func TestBookQueryBuilder_Build(t *testing.T) {
	t.Run("nil condition", func(t *testing.T) {
		builder := NewBookQueryBuilder("user-123")
		result := builder.Build(nil)

		if result.WhereClause != "" {
			t.Errorf("WhereClause = %v, want empty", result.WhereClause)
		}
		if len(result.Joins) != 0 {
			t.Errorf("len(Joins) = %d, want 0", len(result.Joins))
		}
	})
}

func TestBookQueryBuilder_MediaProfile_DivinaTypes(t *testing.T) {
	builder := NewBookQueryBuilder("")
	result := builder.Build(&model.MediaProfileCondition{
		Operator: model.EqualityOp[model.MediaProfile]{
			Operator: model.OpIs,
			Value:    model.MediaProfileDivina,
		},
	})

	if !strings.Contains(result.WhereClause, "m.media_type IN") {
		t.Fatalf("WhereClause = %v, should contain m.media_type IN", result.WhereClause)
	}

	got := make([]string, 0, len(result.Args))
	for _, arg := range result.Args {
		value, ok := arg.(string)
		if !ok {
			t.Fatalf("expected media type arg to be string, got %T", arg)
		}
		got = append(got, value)
	}

	want := []string{
		"application/zip",
		"application/x-rar-compressed",
		"application/x-rar-compressed; version=4",
		"application/x-rar-compressed; version=5",
		"application/x-7z-compressed",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("media types mismatch:\n got: %v\nwant: %v", got, want)
	}
}

// TestBookQueryBuilder_LibraryId 测试图书馆 ID 条件
func TestBookQueryBuilder_LibraryId(t *testing.T) {
	tests := []struct {
		name     string
		userID   string
		cond     model.BookCond
		wantSQL  string
		wantArgs int
	}{
		{
			name:   "libraryId is",
			userID: "",
			cond: &model.LibraryIdCondition{
				Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-123"},
			},
			wantSQL:  "b.library_id = ?",
			wantArgs: 1,
		},
		{
			name:   "libraryId isNot",
			userID: "",
			cond: &model.LibraryIdCondition{
				Operator: model.EqualityOp[string]{Operator: model.OpIsNot, Value: "lib-456"},
			},
			wantSQL:  "b.library_id != ?",
			wantArgs: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBookQueryBuilder(tt.userID)
			result := builder.Build(tt.cond)

			if result.WhereClause != tt.wantSQL {
				t.Errorf("WhereClause = %v, want %v", result.WhereClause, tt.wantSQL)
			}
			if len(result.Args) != tt.wantArgs {
				t.Errorf("len(Args) = %d, want %d", len(result.Args), tt.wantArgs)
			}
			if result.Args[0] != "lib-123" && result.Args[0] != "lib-456" {
				t.Errorf("Args[0] = %v", result.Args[0])
			}
		})
	}
}

func TestBookQueryBuilder_BookId(t *testing.T) {
	tests := []struct {
		name     string
		cond     model.BookCond
		wantSQL  string
		wantArgs []interface{}
	}{
		{
			name: "bookId is",
			cond: &model.BookIdCondition{
				Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "book-123"},
			},
			wantSQL:  "b.id = ?",
			wantArgs: []interface{}{"book-123"},
		},
		{
			name: "bookId isNot",
			cond: &model.BookIdCondition{
				Operator: model.EqualityOp[string]{Operator: model.OpIsNot, Value: "book-456"},
			},
			wantSQL:  "b.id != ?",
			wantArgs: []interface{}{"book-456"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBookQueryBuilder("")
			result := builder.Build(tt.cond)

			if result.WhereClause != tt.wantSQL {
				t.Errorf("WhereClause = %v, want %v", result.WhereClause, tt.wantSQL)
			}
			if !reflect.DeepEqual(result.Args, tt.wantArgs) {
				t.Errorf("Args = %v, want %v", result.Args, tt.wantArgs)
			}
		})
	}
}

// TestBookQueryBuilder_Title 测试标题条件
func TestBookQueryBuilder_Title(t *testing.T) {
	tests := []struct {
		name     string
		operator string
		value    string
		wantSQL  string
	}{
		{"contains", model.OpContains, "manga", "LOWER(unaccent(COALESCE(bm.title, ''))) LIKE LOWER(unaccent(COALESCE(?::text, '')))"},
		{"doesNotContain", model.OpDoesNotContain, "test", "LOWER(unaccent(COALESCE(bm.title, ''))) NOT LIKE LOWER(unaccent(COALESCE(?::text, '')))"},
		{"beginsWith", model.OpBeginsWith, "The", "LOWER(unaccent(COALESCE(bm.title, ''))) LIKE LOWER(unaccent(COALESCE(?::text, '')))"},
		{"endsWith", model.OpEndsWith, "vol", "LOWER(unaccent(COALESCE(bm.title, ''))) LIKE LOWER(unaccent(COALESCE(?::text, '')))"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBookQueryBuilder("")
			result := builder.Build(&model.TitleCondition{
				Operator: model.StringOp{Operator: tt.operator, Value: tt.value},
			})

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			if len(result.Joins) == 0 {
				t.Error("Should have BookMetadataJoin")
			}
		})
	}
}

// TestBookQueryBuilder_Tag 测试标签条件
func TestBookQueryBuilder_Tag(t *testing.T) {
	tests := []struct {
		name     string
		operator string
		wantSQL  string
	}{
		{"isNull", model.OpIsNull, "NOT EXISTS (SELECT 1 FROM book_metadata bmt CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(NULLIF(convert_from(bmt.tags, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)) AS tag_elem WHERE bmt.book_id = b.id)"},
		{"isNotNull", model.OpIsNotNull, "EXISTS (SELECT 1 FROM book_metadata bmt CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(NULLIF(convert_from(bmt.tags, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)) AS tag_elem WHERE bmt.book_id = b.id)"},
		{"is", model.OpIs, "EXISTS (SELECT 1 FROM book_metadata bmt CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(NULLIF(convert_from(bmt.tags, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)) AS tag_elem WHERE bmt.book_id = b.id AND LOWER(unaccent(COALESCE(tag_elem, ''))) = LOWER(unaccent(COALESCE(?::text, ''))))"},
		{"isNot", model.OpIsNot, "NOT EXISTS (SELECT 1 FROM book_metadata bmt CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(NULLIF(convert_from(bmt.tags, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)) AS tag_elem WHERE bmt.book_id = b.id AND LOWER(unaccent(COALESCE(tag_elem, ''))) = LOWER(unaccent(COALESCE(?::text, ''))))"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cond model.TagCondition
			cond.Operator.Operator = tt.operator
			if tt.operator == model.OpIs || tt.operator == model.OpIsNot {
				val := "shounen"
				cond.Operator.Value = &val
			}

			builder := NewBookQueryBuilder("")
			result := builder.Build(&cond)

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
		})
	}
}

// TestBookQueryBuilder_Author 测试作者条件
func TestBookQueryBuilder_Author(t *testing.T) {
	name := "John Doe"
	role := "writer"

	tests := []struct {
		name    string
		cond    model.AuthorCondition
		wantSQL string
	}{
		{
			name: "author with name",
			cond: model.AuthorCondition{
				Operator: model.EqualityOp[model.AuthorMatch]{
					Operator: model.OpIs,
					Value:    model.AuthorMatch{Name: &name},
				},
			},
			wantSQL: "EXISTS (SELECT 1 FROM book_metadata bma CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(convert_from(bma.authors, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)) AS author_elem WHERE bma.book_id = b.id AND LOWER(unaccent(COALESCE(author_elem->>'name', ''))) = LOWER(unaccent(COALESCE(?::text, ''))))",
		},
		{
			name: "author with name and role",
			cond: model.AuthorCondition{
				Operator: model.EqualityOp[model.AuthorMatch]{
					Operator: model.OpIs,
					Value:    model.AuthorMatch{Name: &name, Role: &role},
				},
			},
			wantSQL: "EXISTS (SELECT 1 FROM book_metadata bma CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(convert_from(bma.authors, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)) AS author_elem WHERE bma.book_id = b.id AND LOWER(unaccent(COALESCE(author_elem->>'name', ''))) = LOWER(unaccent(COALESCE(?::text, ''))) AND LOWER(unaccent(COALESCE(author_elem->>'role', ''))) = LOWER(unaccent(COALESCE(?::text, ''))))",
		},
		{
			name: "author isNot",
			cond: model.AuthorCondition{
				Operator: model.EqualityOp[model.AuthorMatch]{
					Operator: model.OpIsNot,
					Value:    model.AuthorMatch{Name: &name},
				},
			},
			wantSQL: "NOT EXISTS (SELECT 1 FROM book_metadata bma CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(convert_from(bma.authors, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)) AS author_elem WHERE bma.book_id = b.id AND LOWER(unaccent(COALESCE(author_elem->>'name', ''))) = LOWER(unaccent(COALESCE(?::text, ''))))",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBookQueryBuilder("")
			result := builder.Build(&tt.cond)

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
		})
	}
}

// TestBookQueryBuilder_ReleaseDate 测试发布日期条件
func TestBookQueryBuilder_ReleaseDate(t *testing.T) {
	tests := []struct {
		name    string
		cond    model.ReleaseDateCondition
		wantSQL string
	}{
		{
			name: "before",
			cond: model.ReleaseDateCondition{
				Operator: model.DateOp{
					Operator: model.OpBefore,
					DateTime: ptr(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)),
				},
			},
			wantSQL: "bm.release_date < ?",
		},
		{
			name: "after",
			cond: model.ReleaseDateCondition{
				Operator: model.DateOp{
					Operator: model.OpAfter,
					DateTime: ptr(time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)),
				},
			},
			wantSQL: "bm.release_date > ?",
		},
		{
			name: "isNull",
			cond: model.ReleaseDateCondition{
				Operator: model.DateOp{Operator: model.OpIsNull},
			},
			wantSQL: "bm.release_date IS NULL",
		},
		{
			name: "isNotNull",
			cond: model.ReleaseDateCondition{
				Operator: model.DateOp{Operator: model.OpIsNotNull},
			},
			wantSQL: "bm.release_date IS NOT NULL",
		},
		{
			name: "isInTheLast",
			cond: model.ReleaseDateCondition{
				Operator: model.DateOp{
					Operator: model.OpIsInTheLast,
					Duration: ptr("P30D"),
				},
			},
			wantSQL: "bm.release_date >= NOW() - ?::interval",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBookQueryBuilder("")
			result := builder.Build(&tt.cond)

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			if len(result.Joins) == 0 {
				t.Error("Should have BookMetadataJoin")
			}
		})
	}
}

// TestBookQueryBuilder_OneShot 测试单册条件
func TestBookQueryBuilder_OneShot(t *testing.T) {
	tests := []struct {
		name    string
		op      string
		wantSQL string
	}{
		{"isTrue", model.OpIsTrue, "b.one_shot = true"},
		{"isFalse", model.OpIsFalse, "b.one_shot = false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBookQueryBuilder("")
			result := builder.Build(&model.OneShotCondition{
				Operator: model.BooleanOp{Operator: tt.op},
			})

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
		})
	}
}

// TestBookQueryBuilder_Deleted 测试删除状态条件
func TestBookQueryBuilder_Deleted(t *testing.T) {
	tests := []struct {
		name    string
		op      string
		wantSQL string
	}{
		{"isTrue", model.OpIsTrue, "b.deleted_date IS NOT NULL"},
		{"isFalse", model.OpIsFalse, "b.deleted_date IS NULL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBookQueryBuilder("")
			result := builder.Build(&model.DeletedCondition{
				Operator: model.BooleanOp{Operator: tt.op},
			})

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
		})
	}
}

// TestBookQueryBuilder_AllOf 测试 AND 组合条件
func TestBookQueryBuilder_AllOf(t *testing.T) {
	builder := NewBookQueryBuilder("")
	result := builder.Build(&model.BookAllOf{
		Conditions: []model.BookCond{
			&model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-1"}},
			&model.TitleCondition{Operator: model.StringOp{Operator: model.OpContains, Value: "manga"}},
		},
	})

	if !strings.Contains(result.WhereClause, "AND") {
		t.Error("WhereClause should contain AND")
	}
	if !strings.Contains(result.WhereClause, "b.library_id = ?") {
		t.Error("Should contain library_id condition")
	}
	if !strings.Contains(result.WhereClause, "LIKE") {
		t.Error("Should contain LIKE for title search")
	}
}

// TestBookQueryBuilder_AnyOf 测试 OR 组合条件
func TestBookQueryBuilder_AnyOf(t *testing.T) {
	builder := NewBookQueryBuilder("")
	result := builder.Build(&model.BookAnyOf{
		Conditions: []model.BookCond{
			&model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-1"}},
			&model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-2"}},
		},
	})

	if !strings.Contains(result.WhereClause, "OR") {
		t.Error("WhereClause should contain OR")
	}
}

// TestBookQueryBuilder_ReadListId 测试阅读列表 ID 条件
func TestBookQueryBuilder_ReadListId(t *testing.T) {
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
			wantSQL:  "rlb_rl_123.read_list_id = ?",
		},
		{
			name:     "isNot",
			op:       model.OpIsNot,
			wantJoin: false,
			wantSQL:  "WHERE rl.id = ? AND member.book_id = b.id",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBookQueryBuilder("")
			result := builder.Build(&model.ReadListIdCondition{
				Operator: model.EqualityOp[string]{Operator: tt.op, Value: "rl-123"},
			})

			if !strings.Contains(result.WhereClause, tt.wantSQL) {
				t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, tt.wantSQL)
			}
			if tt.wantJoin != (len(result.Joins) > 0) {
				t.Errorf("Has joins = %v, want %v", len(result.Joins) > 0, tt.wantJoin)
			}
			if len(result.Args) != 1 || result.Args[0] != "rl-123" {
				t.Errorf("Args = %v, want [rl-123]", result.Args)
			}
			if tt.op == model.OpIsNot {
				for _, fragment := range []string{"NOT EXISTS", "FROM readlist rl", "WITH ORDINALITY", "canonical.read_list_id = rl.id"} {
					if !strings.Contains(result.WhereClause, fragment) {
						t.Errorf("WhereClause = %v, should contain %v", result.WhereClause, fragment)
					}
				}
				if strings.Contains(result.WhereClause, "NOT IN") {
					t.Errorf("WhereClause must remain NULL-safe: %v", result.WhereClause)
				}
			}
		})
	}
}

// TestBookQueryBuilder_ReadStatus 测试阅读状态条件
func TestBookQueryBuilder_ReadStatus(t *testing.T) {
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
			wantSQL: "rp.completed IS NULL",
		},
		{
			name:    "inProgress is",
			status:  model.ReadStatusInProgress,
			op:      model.OpIs,
			wantSQL: "rp.completed = false",
		},
		{
			name:    "read is",
			status:  model.ReadStatusRead,
			op:      model.OpIs,
			wantSQL: "rp.completed = true",
		},
		{
			name:    "unread isNot",
			status:  model.ReadStatusUnread,
			op:      model.OpIsNot,
			wantSQL: "rp.completed IS NOT NULL",
		},
		{
			name:    "read isNot",
			status:  model.ReadStatusRead,
			op:      model.OpIsNot,
			wantSQL: "(rp.completed IS NULL OR rp.completed = false)",
		},
		{
			name:    "inProgress isNot",
			status:  model.ReadStatusInProgress,
			op:      model.OpIsNot,
			wantSQL: "(rp.completed = true OR rp.completed IS NULL)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBookQueryBuilder("user-123")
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
				t.Error("Should have ReadProgressJoin")
			}
		})
	}

	t.Run("no user", func(t *testing.T) {
		builder := NewBookQueryBuilder("") // empty user ID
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
