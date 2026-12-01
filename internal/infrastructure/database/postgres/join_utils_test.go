package postgres

import (
	"strings"
	"testing"
)

func TestFlattenJoinClauses(t *testing.T) {
	joins := []JoinClause{
		{
			Type:  JoinTypeLeft,
			Table: "series_metadata",
			Alias: "sm",
			On:    "sm.series_id = s.id",
		},
		{
			Type:  JoinTypeLeft,
			Table: "read_progress",
			Alias: "rp",
			On:    "rp.book_id = b.id AND rp.user_id = ?",
			Args:  []interface{}{"user-1"},
		},
		{
			Type:  JoinTypeInner,
			Table: "book_metadata_aggregation",
			Alias: "bma",
			On:    "bma.series_id = s.id AND bma.release_date > ?",
			Args:  []interface{}{"2024-01-01"},
		},
	}

	gotSQL, gotArgs := flattenJoinClauses(joins)

	wantSQL := "LEFT JOIN series_metadata sm ON sm.series_id = s.id LEFT JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = ? INNER JOIN book_metadata_aggregation bma ON bma.series_id = s.id AND bma.release_date > ?"
	if gotSQL != wantSQL {
		t.Fatalf("flattenJoinClauses() SQL = %q, want %q", gotSQL, wantSQL)
	}

	wantArgs := []interface{}{"user-1", "2024-01-01"}
	if !argsEqual(gotArgs, wantArgs) {
		t.Fatalf("flattenJoinClauses() args = %v, want %v", gotArgs, wantArgs)
	}
}

func TestFlattenJoinClauses_Empty(t *testing.T) {
	gotSQL, gotArgs := flattenJoinClauses(nil)
	if gotSQL != "" {
		t.Fatalf("flattenJoinClauses() SQL = %q, want empty", gotSQL)
	}
	if gotArgs != nil {
		t.Fatalf("flattenJoinClauses() args = %v, want nil", gotArgs)
	}
}

func TestCombineJoinAndWhereArgs(t *testing.T) {
	joinArgs := []interface{}{"join-1", "join-2"}
	whereArgs := []interface{}{"where-1", "where-2"}

	got := combineJoinAndWhereArgs(joinArgs, whereArgs)
	want := []interface{}{"join-1", "join-2", "where-1", "where-2"}

	if !argsEqual(got, want) {
		t.Fatalf("combineJoinAndWhereArgs() = %v, want %v", got, want)
	}
}

func TestMergeJoinClauses_DedupAndAppend(t *testing.T) {
	base := []JoinClause{
		BookMetadataJoin{}.BuildJoinClause("b"),
	}
	required := []RequiredJoin{
		BookMetadataJoin{},
		MediaJoin{},
	}

	got := mergeJoinClauses(base, required, "b")
	if len(got) != 2 {
		t.Fatalf("mergeJoinClauses() len = %d, want 2", len(got))
	}
	if got[0].Alias != "bm" {
		t.Fatalf("first join alias = %q, want bm", got[0].Alias)
	}
	if got[1].Alias != "m" {
		t.Fatalf("second join alias = %q, want m", got[1].Alias)
	}
}

func TestMergeJoinClauses_DefaultBookSortAddsBookMetadataJoin(t *testing.T) {
	builder := NewBookQueryBuilder("")
	result := builder.Build(nil)
	sortBuilder := NewSortBuilder()

	joins := mergeJoinClauses(result.Joins, sortBuilder.GetRequiredJoinsForBookSort(nil), "b")
	joinSQL, _ := flattenJoinClauses(joins)
	if !strings.Contains(joinSQL, "book_metadata bm") {
		t.Fatalf("expected book_metadata join for default book sort, got %q", joinSQL)
	}
}

func TestMergeJoinClauses_DefaultSeriesSortAddsSeriesMetadataJoin(t *testing.T) {
	builder := NewSeriesQueryBuilder("")
	result := builder.Build(nil)
	sortBuilder := NewSortBuilder()

	joins := mergeJoinClauses(result.Joins, sortBuilder.GetRequiredJoinsForSeriesSort(nil), "s")
	joinSQL, _ := flattenJoinClauses(joins)
	if !strings.Contains(joinSQL, "series_metadata sm") {
		t.Fatalf("expected series_metadata join for default series sort, got %q", joinSQL)
	}
}

func TestBuildJoinSQLAndArgs(t *testing.T) {
	joins := []JoinClause{
		{
			Type:  JoinTypeLeft,
			Table: "series_metadata",
			Alias: "sm",
			On:    "sm.series_id = s.id",
		},
		{
			Type:  JoinTypeLeft,
			Table: "collection_series",
			Alias: "cs_col_1",
			On:    "cs_col_1.series_id = s.id AND cs_col_1.collection_id = ?",
			Args:  []interface{}{"col-1"},
		},
		{
			Type:  JoinTypeLeft,
			Table: "collection_series",
			Alias: "cs_col_1",
			On:    "cs_col_1.series_id = s.id AND cs_col_1.collection_id = ?",
			Args:  []interface{}{"dup"},
		},
		{
			Type:  JoinTypeLeft,
			Table: "read_progress",
			Alias: "rps",
			On:    "rps.series_id = s.id AND rps.user_id = ?",
			Args:  []interface{}{"user-1"},
		},
	}

	skip := map[string]struct{}{"sm": {}}
	gotSQL, gotArgs := buildJoinSQLAndArgs(joins, skip)

	wantSQL := "LEFT JOIN collection_series cs_col_1 ON cs_col_1.series_id = s.id AND cs_col_1.collection_id = ? LEFT JOIN read_progress rps ON rps.series_id = s.id AND rps.user_id = ?"
	if gotSQL != wantSQL {
		t.Fatalf("buildJoinSQLAndArgs() SQL = %q, want %q", gotSQL, wantSQL)
	}

	wantArgs := []interface{}{"col-1", "user-1"}
	if !argsEqual(gotArgs, wantArgs) {
		t.Fatalf("buildJoinSQLAndArgs() args = %v, want %v", gotArgs, wantArgs)
	}
}
