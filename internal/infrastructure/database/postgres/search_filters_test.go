package postgres

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestVisibilityFilter_LibraryScope(t *testing.T) {
	tests := []struct {
		name string
		ids  []string
		want []string
		args []interface{}
	}{
		{name: "nil is unrestricted", want: []string{"existing = ?"}, args: []interface{}{"existing"}},
		{name: "empty denies all", ids: []string{}, want: []string{"existing = ?", "1 = 0"}, args: []interface{}{"existing"}},
		{name: "explicit libraries are parameters", ids: []string{"lib-a", "lib-b' OR 1=1 --"}, want: []string{"existing = ?", "b.library_id IN (?,?)"}, args: []interface{}{"existing", "lib-a", "lib-b' OR 1=1 --"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clauses, args := appendVisibilityFilter([]string{"existing = ?"}, []interface{}{"existing"}, "b.library_id", "sm", model.SearchContext{LibraryIDs: tt.ids})
			if !reflect.DeepEqual(clauses, tt.want) || !reflect.DeepEqual(args, tt.args) {
				t.Fatalf("clauses=%v, args=%v; want %v, %v", clauses, args, tt.want, tt.args)
			}
		})
	}
}

func TestVisibilityFilter_PositiveOrAndExclusionPrecedence(t *testing.T) {
	clauses, args := appendVisibilityFilter(nil, []interface{}{"existing"}, "member.library_id", "metadata", model.SearchContext{
		LibraryIDs: []string{"lib-a"},
		Restrictions: model.ContentRestrictions{
			AgeRestriction: &model.AgeRestriction{Age: 12, Restriction: model.AllowExcludeAllowOnly},
			LabelsAllow:    []string{" SAFE ", "safe", "blocked", "safe' OR true --"},
			LabelsExclude:  []string{" BLOCKED ", "blocked"},
		},
	})
	if len(clauses) != 3 || !strings.Contains(clauses[1], "metadata.age_rating <= ?) OR EXISTS") || !strings.HasPrefix(clauses[2], "NOT EXISTS") {
		t.Fatalf("positive rules must be OR and exclusions remain an AND clause: %v", clauses)
	}
	if strings.Contains(strings.Join(clauses, " AND "), "safe' OR true --") {
		t.Fatal("sharing label was interpolated into SQL")
	}
	wantArgs := []interface{}{"existing", "lib-a", 12, "safe", "safe' or true --", "blocked"}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args=%v, want normalized parameter order %v", args, wantArgs)
	}
}

func TestVisibilityFilter_SharedByBookSeriesAndNext(t *testing.T) {
	scope := model.SearchContext{
		LibraryIDs: []string{"lib-a"},
		Restrictions: model.ContentRestrictions{
			AgeRestriction: &model.AgeRestriction{Age: 12, Restriction: model.AllowExcludeAllowOnly},
			LabelsAllow:    []string{"safe"},
			LabelsExclude:  []string{"blocked"},
		},
	}
	bookRepo := &BookDtoRepository{}
	bookClauses, bookArgs := bookRepo.buildSearchWhere(model.BookSearch{}, scope)
	seriesClauses, seriesArgs, _ := (&SeriesDtoRepository{}).buildSearchWhere(model.SeriesSearch{}, scope)
	bookSQL := strings.Join(bookClauses, " AND ")
	if strings.ReplaceAll(bookSQL, "b.library_id", "s.library_id") != strings.Join(seriesClauses, " AND ") || !reflect.DeepEqual(bookArgs, seriesArgs) {
		t.Fatalf("book/series visibility differs: book=%v (%v), series=%v (%v)", bookClauses, bookArgs, seriesClauses, seriesArgs)
	}
	next := bookRepo.buildNextBookCandidateQuery(model.BookSearch{}, scope, nextBookCandidateOptions{excludeBookID: "current"})
	if !strings.HasPrefix(next.whereSQL, bookSQL+" AND ") || !reflect.DeepEqual(next.whereArgs[:len(bookArgs)], bookArgs) {
		t.Fatalf("next candidates did not preserve book visibility: %s, args=%v", next.whereSQL, next.whereArgs)
	}
}
