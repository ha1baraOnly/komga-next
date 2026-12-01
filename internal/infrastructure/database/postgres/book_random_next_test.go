package postgres

import (
	"strings"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestRandomNextCandidateQueryEnforcesFixedFilters(t *testing.T) {
	repo := &BookDtoRepository{}
	tag := "reading"
	search := model.BookSearch{
		BookCondition: &model.TagCondition{
			Operator: model.EqualityNullableOp[string]{Operator: model.OpIs, Value: &tag},
		},
		FullTextSearch: "needle",
	}
	searchCtx := model.NewSearchContext("user-1", model.ContentRestrictions{}, []string{"lib-1"})

	candidate := repo.buildNextBookCandidateQuery(
		search,
		searchCtx,
		nextBookCandidateOptions{
			libraryID:          "lib-1",
			excludeBookID:      "book-current",
			requireActiveReady: true,
			excludeCompleted:   true,
		},
	)

	checks := []string{
		"b.library_id IN (?)",
		"b.library_id = ?",
		"b.id <> ?",
		"b.deleted_date IS NULL",
		"m.status = ?",
		"NOT EXISTS",
		"rp_completed.completed = true",
		"websearch_to_tsquery",
		"jsonb_array_elements_text",
	}
	for _, check := range checks {
		if !strings.Contains(candidate.whereSQL, check) {
			t.Fatalf("candidate SQL missing %q:\n%s", check, candidate.whereSQL)
		}
	}

	wantArgs := []interface{}{"lib-1", "lib-1", "book-current", "READY", "user-1", "needle", "reading"}
	if !argsEqual(candidate.whereArgs, wantArgs) {
		t.Fatalf("candidate args = %#v, want %#v", candidate.whereArgs, wantArgs)
	}
}

func TestRandomNextSampleQueriesAreBoundedAndIDOnly(t *testing.T) {
	candidate := nextBookCandidateQuery{
		whereSQL:  "b.deleted_date IS NULL AND b.id <> ?",
		whereArgs: []interface{}{"book-current"},
	}
	seed := deriveNextBookRandomSeed("cycle:7")

	tests := []struct {
		name         string
		sampleClause string
		wantSample   string
	}{
		{name: "current library", sampleClause: randomNextCurrentLibrarySample, wantSample: "TABLESAMPLE SYSTEM (1)"},
		{name: "all libraries", sampleClause: randomNextAllLibrariesSample, wantSample: "TABLESAMPLE SYSTEM (0.5)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query, args := buildRandomSampleCandidateQuery(candidate, "user-1", tt.sampleClause, seed)
			upper := strings.ToUpper(query)
			if !strings.Contains(query, tt.wantSample) || !strings.Contains(query, "REPEATABLE (?::double precision)") {
				t.Fatalf("sample query has wrong TABLESAMPLE clause:\n%s", query)
			}
			if !strings.Contains(query, "SELECT DISTINCT b.id") || !strings.Contains(query, "ORDER BY md5(id || ?) ASC, id ASC") {
				t.Fatalf("sample query must select and sort sampled IDs only:\n%s", query)
			}
			for _, forbidden := range []string{"COUNT(", " OFFSET ", "RANDOM()"} {
				if strings.Contains(upper, forbidden) {
					t.Fatalf("sample query contains forbidden %q:\n%s", forbidden, query)
				}
			}
			if len(args) != 4 {
				t.Fatalf("sample args = %#v, want repeatable/user/filter/order", args)
			}
		})
	}
}

func TestRandomNextFallbackUsesOneStableHashRing(t *testing.T) {
	candidate := nextBookCandidateQuery{
		whereSQL:  "b.deleted_date IS NULL AND b.id <> ?",
		whereArgs: []interface{}{"book-current"},
	}
	seed := deriveNextBookRandomSeed("cycle:8")
	query, args := buildRandomFallbackCandidateQuery(candidate, "user-1", seed)
	upper := strings.ToUpper(query)

	if strings.Contains(query, "TABLESAMPLE") {
		t.Fatalf("fallback must scan the full filtered ID relation:\n%s", query)
	}
	if !strings.Contains(query, "CASE WHEN md5(id) > ? THEN 0 ELSE 1 END") {
		t.Fatalf("fallback must seek then wrap in one stable ring operation:\n%s", query)
	}
	if strings.Contains(query, "md5(id ||") {
		t.Fatalf("fallback must not use a changing-seed full-set sort:\n%s", query)
	}
	for _, forbidden := range []string{"COUNT(", " OFFSET ", "RANDOM()"} {
		if strings.Contains(upper, forbidden) {
			t.Fatalf("fallback query contains forbidden %q:\n%s", forbidden, query)
		}
	}
	if len(args) != 3 || args[2] != seed.pivot {
		t.Fatalf("fallback args = %#v, want user/filter/pivot", args)
	}
}

func TestFollowingBookQueryUsesSingleOrderedRelationAndStableIDTieBreak(t *testing.T) {
	repo := &BookDtoRepository{}
	candidate := nextBookCandidateQuery{whereSQL: "b.library_id = ?", whereArgs: []interface{}{"lib-1"}}
	query, args := repo.buildFollowingBookCandidateQuery(
		candidate,
		"user-1",
		model.BookSearch{},
		[]model.Sort{{Property: "name", Direction: "ASC"}},
		"book-current",
	)

	checks := []string{
		"WITH ordered_candidates AS MATERIALIZED",
		"LEAD(b.id) OVER candidate_order",
		"ORDER BY LOWER(unaccent(COALESCE(b.name, ''))) ASC, b.id ASC",
		"WHERE id = ? AND next_id IS NOT NULL",
		"WHERE NOT EXISTS (SELECT 1 FROM ordered_candidates WHERE id = ?)",
	}
	for _, check := range checks {
		if !strings.Contains(query, check) {
			t.Fatalf("following query missing %q:\n%s", check, query)
		}
	}
	upper := strings.ToUpper(query)
	for _, forbidden := range []string{"COUNT(", " OFFSET "} {
		if strings.Contains(upper, forbidden) {
			t.Fatalf("following query contains forbidden %q:\n%s", forbidden, query)
		}
	}
	wantArgs := []interface{}{"user-1", "lib-1", "book-current", "book-current"}
	if !argsEqual(args, wantArgs) {
		t.Fatalf("following args = %#v, want %#v", args, wantArgs)
	}
}

func TestRandomNextSeedChangesWithCursor(t *testing.T) {
	first := deriveNextBookRandomSeed("123:1")
	second := deriveNextBookRandomSeed("123:2")
	if first == second {
		t.Fatalf("different cursors produced identical seeds: %#v", first)
	}
	if len(first.pivot) != 32 {
		t.Fatalf("pivot length = %d, want 32", len(first.pivot))
	}
}
