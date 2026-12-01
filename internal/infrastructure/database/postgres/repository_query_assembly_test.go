package postgres

import (
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestBookRepositorySearchQueryArgsOrder(t *testing.T) {
	builder := NewBookQueryBuilder("user-1")
	cond := &model.ReadListIdCondition{
		Operator: model.EqualityOp[string]{
			Operator: model.OpIs,
			Value:    "rl-123",
		},
	}

	result := builder.Build(cond)
	if len(result.Joins) == 0 {
		t.Fatal("expected dynamic join for readListId IS")
	}

	joinSQL, joinArgs := flattenJoinClauses(result.Joins)
	if !strings.Contains(joinSQL, "readlist_book") {
		t.Fatalf("expected readlist join in SQL, got %q", joinSQL)
	}

	whereClauses := []string{"1=1"}
	whereArgs := []interface{}{}
	if result.WhereClause != "" {
		whereClauses = append(whereClauses, result.WhereClause)
		whereArgs = append(whereArgs, result.Args...)
	}

	queryArgs := combineJoinAndWhereArgs(joinArgs, whereArgs)
	if len(queryArgs) < 2 {
		t.Fatalf("expected at least 2 args, got %v", queryArgs)
	}

	if got, want := queryArgs[0], "rl-123"; got != want {
		t.Fatalf("expected first arg to be join arg %q, got %v", want, got)
	}

	if got, want := queryArgs[1], "rl-123"; got != want {
		t.Fatalf("expected second arg to be where arg %q, got %v", want, got)
	}

	whereSQL := strings.Join(whereClauses, " AND ")
	if !strings.Contains(whereSQL, "rlb_rl_123.read_list_id") {
		t.Fatalf("expected sanitized alias in where clause, got %q", whereSQL)
	}
}

func TestSeriesRepositorySearchQueryArgsOrder(t *testing.T) {
	builder := NewSeriesQueryBuilder("user-1")
	cond := &model.CollectionIdCondition{
		Operator: model.EqualityOp[string]{
			Operator: model.OpIs,
			Value:    "col-456",
		},
	}

	result := builder.Build(cond)
	if len(result.Joins) == 0 {
		t.Fatal("expected dynamic join for collectionId IS")
	}

	joinSQL, joinArgs := flattenJoinClauses(result.Joins)
	if !strings.Contains(joinSQL, "WITH ORDINALITY") {
		t.Fatalf("expected collection join in SQL, got %q", joinSQL)
	}

	whereClauses := []string{"s.deleted_date IS NULL"}
	whereArgs := []interface{}{}
	if result.WhereClause != "" {
		whereClauses = append(whereClauses, result.WhereClause)
		whereArgs = append(whereArgs, result.Args...)
	}

	queryArgs := combineJoinAndWhereArgs(joinArgs, whereArgs)
	if len(queryArgs) < 2 {
		t.Fatalf("expected at least 2 args, got %v", queryArgs)
	}

	if got, want := queryArgs[0], "col-456"; got != want {
		t.Fatalf("expected first arg to be join arg %q, got %v", want, got)
	}

	if got, want := queryArgs[1], "col-456"; got != want {
		t.Fatalf("expected second arg to be where arg %q, got %v", want, got)
	}

	whereSQL := strings.Join(whereClauses, " AND ")
	if !strings.Contains(whereSQL, "cs_col_456.collection_id") {
		t.Fatalf("expected sanitized alias in where clause, got %q", whereSQL)
	}
}

func TestSeriesDTOCountAndDataJoinEquivalence(t *testing.T) {
	repo := &SeriesDtoRepository{}
	releaseDate := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	search := model.SeriesSearch{
		Condition: &model.SeriesAllOf{
			Conditions: []model.SeriesCond{
				&model.CollectionIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "col-456"}},
				&model.ReleaseDateCondition{Operator: model.DateOp{Operator: model.OpAfter, DateTime: &releaseDate}},
				&model.ReadStatusCondition{Operator: model.EqualityOp[model.ReadStatus]{Operator: model.OpIs, Value: model.ReadStatusRead}},
			},
		},
	}
	searchCtx := model.SearchContext{UserID: "user-1"}

	_, _, dynamicJoins := repo.buildSearchWhere(search, searchCtx)
	if len(dynamicJoins) == 0 {
		t.Fatal("expected dynamic joins from search condition")
	}

	whereClauses, _, _ := repo.buildSearchWhere(search, searchCtx)
	joinedWhere := strings.Join(whereClauses, " AND ")
	if !strings.Contains(joinedWhere, "bma.release_date") {
		t.Fatalf("expected where clause to reference bma.release_date, got %q", joinedWhere)
	}

	skipAliases := map[string]struct{}{
		"sm":  {},
		"bma": {},
		"rps": {},
	}
	dataJoinSQL, dataJoinArgs := buildJoinSQLAndArgs(dynamicJoins, skipAliases)
	if dataJoinSQL == "" {
		t.Fatal("expected non-empty data join SQL")
	}

	countJoins := append([]JoinClause{SeriesMetadataJoin{}.BuildJoinClause("s")}, dynamicJoins...)
	countJoinSQL, countJoinArgs := buildJoinSQLAndArgs(countJoins, nil)
	if countJoinSQL == "" {
		t.Fatal("expected non-empty count join SQL")
	}

	if !strings.Contains(dataJoinSQL, "WITH ORDINALITY") {
		t.Fatalf("expected collection join in data SQL, got %q", dataJoinSQL)
	}
	if !strings.Contains(countJoinSQL, "WITH ORDINALITY") {
		t.Fatalf("expected collection join in count SQL, got %q", countJoinSQL)
	}

	if strings.Contains(dataJoinSQL, "book_metadata_aggregation") {
		t.Fatalf("did not expect bma join duplicated in data SQL, got %q", dataJoinSQL)
	}
	if !strings.Contains(countJoinSQL, "book_metadata_aggregation") {
		t.Fatalf("expected bma join in count SQL, got %q", countJoinSQL)
	}

	if !strings.Contains(countJoinSQL, "series_metadata") {
		t.Fatalf("expected sm join in count SQL, got %q", countJoinSQL)
	}

	if strings.Contains(dataJoinSQL, "series_metadata") {
		t.Fatalf("did not expect sm join duplicated in data SQL, got %q", dataJoinSQL)
	}

	if strings.Contains(dataJoinSQL, "rps") {
		t.Fatalf("did not expect rps join duplicated in data SQL, got %q", dataJoinSQL)
	}

	if !strings.Contains(countJoinSQL, "rps") {
		t.Fatalf("expected rps join in count SQL, got %q", countJoinSQL)
	}

	if len(dataJoinArgs) != 1 {
		t.Fatalf("expected 1 data join arg (collection), got %v", dataJoinArgs)
	}
	if len(countJoinArgs) != 2 {
		t.Fatalf("expected 2 count join args (collection/user), got %v", countJoinArgs)
	}
}

func TestSeriesDTOCountByFirstCharacterIncludesJoinArgs(t *testing.T) {
	repo := &SeriesDtoRepository{}
	search := model.SeriesSearch{
		Condition: &model.CollectionIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "col-456"}},
	}

	_, _, dynamicJoins := repo.buildSearchWhere(search, model.EmptySearchContext())
	joins := append([]JoinClause{SeriesMetadataJoin{}.BuildJoinClause("s")}, dynamicJoins...)
	joinSQL, joinArgs := buildJoinSQLAndArgs(joins, nil)

	if !strings.Contains(joinSQL, "WITH ORDINALITY") {
		t.Fatalf("expected collection join in query SQL, got %q", joinSQL)
	}
	if len(joinArgs) != 1 {
		t.Fatalf("expected one join arg for collection condition, got %v", joinArgs)
	}
	if joinArgs[0] != "col-456" {
		t.Fatalf("expected join arg col-456, got %v", joinArgs[0])
	}
}
