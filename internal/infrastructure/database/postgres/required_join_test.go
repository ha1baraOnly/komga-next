package postgres

import (
	"strings"
	"testing"
)

// TestJoinClause_ToSQL 测试 JOIN 子句 SQL 生成
func TestJoinClause_ToSQL(t *testing.T) {
	tests := []struct {
		name string
		jc   JoinClause
		want string
	}{
		{
			name: "left join",
			jc: JoinClause{
				Type:  JoinTypeLeft,
				Table: "book_metadata",
				Alias: "bm",
				On:    "bm.book_id = b.id",
			},
			want: "LEFT JOIN book_metadata bm ON bm.book_id = b.id",
		},
		{
			name: "inner join",
			jc: JoinClause{
				Type:  JoinTypeInner,
				Table: "read_progress",
				Alias: "rp",
				On:    "rp.book_id = b.id AND rp.user_id = 'user-123'",
			},
			want: "INNER JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = 'user-123'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.jc.ToSQL(); got != tt.want {
				t.Errorf("ToSQL() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestQueryResult_HasConditions 测试条件检查
func TestQueryResult_HasConditions(t *testing.T) {
	tests := []struct {
		name string
		r    QueryResult
		want bool
	}{
		{"empty", QueryResult{}, false},
		{"with where clause", QueryResult{WhereClause: "b.id = ?"}, true},
		{"with empty where clause", QueryResult{WhereClause: ""}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.HasConditions(); got != tt.want {
				t.Errorf("HasConditions() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestQueryResult_HasJoins 测试 JOIN 检查
func TestQueryResult_HasJoins(t *testing.T) {
	tests := []struct {
		name string
		r    QueryResult
		want bool
	}{
		{"empty", QueryResult{}, false},
		{"with joins", QueryResult{Joins: []JoinClause{{}}}, true},
		{"empty joins slice", QueryResult{Joins: []JoinClause{}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.HasJoins(); got != tt.want {
				t.Errorf("HasJoins() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestQueryResult_BuildJoinsSQL 测试 JOIN SQL 构建
func TestQueryResult_BuildJoinsSQL(t *testing.T) {
	tests := []struct {
		name string
		r    QueryResult
		want string
	}{
		{"empty", QueryResult{}, ""},
		{
			"single join",
			QueryResult{
				Joins: []JoinClause{
					{Type: JoinTypeLeft, Table: "book_metadata", Alias: "bm", On: "bm.book_id = b.id"},
				},
			},
			" LEFT JOIN book_metadata bm ON bm.book_id = b.id",
		},
		{
			"multiple joins",
			QueryResult{
				Joins: []JoinClause{
					{Type: JoinTypeLeft, Table: "book_metadata", Alias: "bm", On: "bm.book_id = b.id"},
					{Type: JoinTypeLeft, Table: "media", Alias: "m", On: "m.book_id = b.id"},
				},
			},
			" LEFT JOIN book_metadata bm ON bm.book_id = b.id LEFT JOIN media m ON m.book_id = b.id",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.BuildJoinsSQL(); got != tt.want {
				t.Errorf("BuildJoinsSQL() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestJoinSet_Add 测试 JOIN 添加
func TestJoinSet_Add(t *testing.T) {
	js := NewJoinSet()
	js.Add(BookMetadataJoin{})
	js.Add(MediaJoin{})

	if js.IsEmpty() {
		t.Error("JoinSet should not be empty after adding joins")
	}
	if len(js) != 2 {
		t.Errorf("len(JoinSet) = %d, want 2", len(js))
	}
}

// TestJoinSet_AddAll 测试批量添加 JOIN
func TestJoinSet_AddAll(t *testing.T) {
	js1 := NewJoinSet()
	js1.Add(BookMetadataJoin{})

	js2 := NewJoinSet()
	js2.Add(MediaJoin{})
	js2.Add(SeriesMetadataJoin{})

	js1.AddAll(js2)

	if len(js1) != 3 {
		t.Errorf("len(JoinSet) = %d, want 3", len(js1))
	}
}

// TestJoinSet_Contains 测试 JOIN 包含检查
func TestJoinSet_Contains(t *testing.T) {
	js := NewJoinSet()
	js.Add(BookMetadataJoin{})

	if !js.Contains(BookMetadataJoin{}) {
		t.Error("JoinSet should contain BookMetadataJoin")
	}
	if js.Contains(MediaJoin{}) {
		t.Error("JoinSet should not contain MediaJoin")
	}
}

// TestJoinSet_IsEmpty 测试空检查
func TestJoinSet_IsEmpty(t *testing.T) {
	js := NewJoinSet()
	if !js.IsEmpty() {
		t.Error("NewJoinSet should be empty")
	}

	js.Add(BookMetadataJoin{})
	if js.IsEmpty() {
		t.Error("JoinSet should not be empty after adding")
	}
}

// TestJoinSet_ToSlice 测试转换为切片
func TestJoinSet_ToSlice(t *testing.T) {
	js := NewJoinSet()
	js.Add(BookMetadataJoin{})
	js.Add(MediaJoin{})

	clauses := js.ToSlice("b")
	if len(clauses) != 2 {
		t.Errorf("len(clauses) = %d, want 2", len(clauses))
	}
}

// TestJoinSet_Deduplication 测试 JOIN 去重
func TestJoinSet_Deduplication(t *testing.T) {
	js := NewJoinSet()
	js.Add(BookMetadataJoin{})
	js.Add(BookMetadataJoin{}) // duplicate
	js.Add(MediaJoin{})

	if len(js) != 2 {
		t.Errorf("len(JoinSet) = %d, want 2 (should deduplicate)", len(js))
	}
}

func TestSanitizeIdentifierSuffix(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "dash", input: "abc-123", want: "abc_123"},
		{name: "space", input: "abc 123", want: "abc_123"},
		{name: "leading digit", input: "123abc", want: "_123abc"},
		{name: "empty", input: "", want: "id"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sanitizeIdentifierSuffix(tt.input); got != tt.want {
				t.Errorf("sanitizeIdentifierSuffix() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestReadProgressJoin 构建阅读进度 JOIN
func TestReadProgressJoin_BuildJoinClause(t *testing.T) {
	join := ReadProgressJoin{UserID: "user-123"}
	clause := join.BuildJoinClause("b")

	expected := "LEFT JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = ?"
	if clause.ToSQL() != expected {
		t.Errorf("BuildJoinClause() = %v, want %v", clause.ToSQL(), expected)
	}

	// 验证参数
	if len(clause.Args) != 1 || clause.Args[0] != "user-123" {
		t.Errorf("Args = %v, want [user-123]", clause.Args)
	}
}

// TestReadListJoin 构建阅读列表 JOIN
func TestReadListJoin_BuildJoinClause(t *testing.T) {
	join := ReadListJoin{ReadListID: "rl-123"}
	clause := join.BuildJoinClause("b")

	sql := clause.ToSQL()
	for _, expected := range []string{
		"SELECT rl.id AS read_list_id, member.book_id, MIN(member.number) AS number",
		"FROM readlist rl",
		"FROM readlist_book rlb WHERE rlb.read_list_id = rl.id",
		"convert_from(rl.book_ids, 'UTF8')",
		"WITH ORDINALITY",
		"legacy.ordinality - 1 AS number",
		"NOT EXISTS (SELECT 1 FROM readlist_book canonical WHERE canonical.read_list_id = rl.id)",
		"GROUP BY rl.id, member.book_id",
		"rlb_rl_123 ON rlb_rl_123.book_id = b.id AND rlb_rl_123.read_list_id = ?",
	} {
		if !strings.Contains(sql, expected) {
			t.Errorf("BuildJoinClause() = %v, want fragment %v", sql, expected)
		}
	}

	// 验证参数
	if len(clause.Args) != 1 || clause.Args[0] != "rl-123" {
		t.Errorf("Args = %v, want [rl-123]", clause.Args)
	}
}

// TestCollectionJoin 构建合集 JOIN
func TestCollectionJoin_BuildJoinClause(t *testing.T) {
	join := CollectionJoin{CollectionID: "col-456"}
	clause := join.BuildJoinClause("s")

	sql := clause.ToSQL()
	for _, expected := range []string{
		"FROM collection c",
		"convert_from(c.series_ids, 'UTF8')::jsonb",
		"WITH ORDINALITY",
		"member.number",
		"cs_col_456 ON cs_col_456.series_id = s.id AND cs_col_456.collection_id = ?",
	} {
		if !strings.Contains(sql, expected) {
			t.Errorf("BuildJoinClause() = %v, want fragment %v", sql, expected)
		}
	}
	if strings.Contains(sql, "collection_series") {
		t.Errorf("BuildJoinClause() references nonexistent collection_series table: %s", sql)
	}

	// 验证参数
	if len(clause.Args) != 1 || clause.Args[0] != "col-456" {
		t.Errorf("Args = %v, want [col-456]", clause.Args)
	}
}
