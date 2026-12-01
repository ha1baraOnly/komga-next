package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func TestSearchDocuments_IntegrationAuthorizedCountPageAndDedup(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedSearchQueryFixture(t, db)
	ctx := context.Background()
	books := &BookDtoRepository{db: db}
	series := &SeriesDtoRepository{db: db}
	visible := model.SearchContext{UserID: "search-user", LibraryIDs: []string{"lib-visible"}}
	bookSearch := model.BookSearch{FullTextSearch: "needle"}
	seriesSearch := model.SeriesSearch{FullTextSearch: "needle"}

	bookPage, err := books.FindAllWithSearch(ctx, bookSearch, visible, model.NewPageable(5, 20))
	require.NoError(t, err)
	require.Equal(t, int64(105), bookPage.TotalElements)
	require.Len(t, bookPage.Content, 5)
	require.Equal(t, "book-01201", bookPage.Content[0].ID)
	require.Equal(t, "book-01205", bookPage.Content[4].ID)
	require.Equal(t, "Needle", bookPage.Content[4].Title)
	require.Equal(t, float64(1205), bookPage.Content[4].NumberSort)

	seriesPage, err := series.FindAllWithSearch(ctx, seriesSearch, visible, model.NewPageable(5, 20))
	require.NoError(t, err)
	require.Equal(t, int64(105), seriesPage.TotalElements)
	require.Len(t, seriesPage.Content, 5)
	require.Equal(t, "series-01201", seriesPage.Content[0].ID)
	require.Equal(t, "series-01205", seriesPage.Content[4].ID)

	allBooks, err := books.FindAllWithSearch(ctx, bookSearch, model.EmptySearchContext(), model.NewPageable(0, 1))
	require.NoError(t, err)
	require.Equal(t, int64(1205), allBooks.TotalElements)
	emptyBooks, err := books.FindAllWithSearch(ctx, bookSearch, model.SearchContext{LibraryIDs: []string{}}, model.NewPageable(0, 20))
	require.NoError(t, err)
	require.Zero(t, emptyBooks.TotalElements)
	require.Empty(t, emptyBooks.Content)
	emptySeries, err := series.FindAllWithSearch(ctx, seriesSearch, model.SearchContext{LibraryIDs: []string{}}, model.NewPageable(0, 20))
	require.NoError(t, err)
	require.Zero(t, emptySeries.TotalElements)

	restricted := visible
	restricted.Restrictions = model.ContentRestrictions{
		AgeRestriction: &model.AgeRestriction{Age: 12, Restriction: model.AllowExcludeAllowOnly},
		LabelsAllow:    []string{"safe"},
	}
	restrictedBooks, err := books.FindAllWithSearch(ctx, bookSearch, restricted, model.NewPageable(0, 100))
	require.NoError(t, err)
	require.Equal(t, int64(50), restrictedBooks.TotalElements)
	restrictedSeries, err := series.FindAllWithSearch(ctx, seriesSearch, restricted, model.NewPageable(0, 100))
	require.NoError(t, err)
	require.Equal(t, int64(50), restrictedSeries.TotalElements)

	readyBooks, err := books.FindAllWithSearch(ctx, model.BookSearch{
		FullTextSearch: "needle",
		BookCondition: &model.MediaStatusCondition{Operator: model.EqualityOp[model.MediaStatus]{
			Operator: model.OpIs, Value: model.MediaStatusReady,
		}},
	}, visible, model.NewPageable(3, 20))
	require.NoError(t, err)
	require.Equal(t, int64(80), readyBooks.TotalElements)
	require.Len(t, readyBooks.Content, 20)
	require.Equal(t, "book-01161", readyBooks.Content[0].ID)

	groups, err := series.CountByFirstCharacter(ctx, seriesSearch, visible)
	require.NoError(t, err)
	require.Equal(t, []model.GroupCountDTO{{Group: "N", Count: 105}}, groups)
	restrictedGroups, err := series.CountByFirstCharacter(ctx, seriesSearch, restricted)
	require.NoError(t, err)
	require.Equal(t, []model.GroupCountDTO{{Group: "N", Count: 50}}, restrictedGroups)
	explicitBookSort, err := books.FindAllWithSearch(ctx, bookSearch, visible, model.NewPageable(0, 2, model.Sort{Property: "name", Direction: "DESC"}))
	require.NoError(t, err)
	require.Equal(t, "book-01101", explicitBookSort.Content[0].ID)
	require.Equal(t, "book-01102", explicitBookSort.Content[1].ID)
	explicitSeriesSort, err := series.FindAllWithSearch(ctx, seriesSearch, visible, model.NewPageable(0, 2, model.Sort{Property: "name", Direction: "DESC"}))
	require.NoError(t, err)
	require.Equal(t, "series-01101", explicitSeriesSort.Content[0].ID)
	require.Equal(t, "series-01102", explicitSeriesSort.Content[1].ID)

	seedDuplicateSearchMemberships(t, db)
	readListSearch := model.BookSearch{
		FullTextSearch: "needle",
		BookCondition: &model.ReadListIdCondition{Operator: model.EqualityOp[string]{
			Operator: model.OpIs, Value: "search-list",
		}},
	}
	for page, want := range []string{"book-01101", "book-01102"} {
		result, queryErr := books.FindAllWithSearch(ctx, readListSearch, visible, model.NewPageable(page, 1, model.Sort{Property: "readList.number", Direction: "ASC"}))
		require.NoError(t, queryErr)
		require.Equal(t, int64(2), result.TotalElements)
		require.Len(t, result.Content, 1)
		require.Equal(t, want, result.Content[0].ID)
	}
	collectionSearch := model.SeriesSearch{
		FullTextSearch: "needle",
		Condition: &model.CollectionIdCondition{Operator: model.EqualityOp[string]{
			Operator: model.OpIs, Value: "search-collection",
		}},
	}
	for page, want := range []string{"series-01102", "series-01101"} {
		result, queryErr := series.FindAllWithSearch(ctx, collectionSearch, visible, model.NewPageable(page, 1, model.Sort{Property: "collection.number", Direction: "ASC"}))
		require.NoError(t, queryErr)
		require.Equal(t, int64(2), result.TotalElements)
		require.Len(t, result.Content, 1)
		require.Equal(t, want, result.Content[0].ID)
	}
	collectionGroups, err := series.CountByFirstCharacter(ctx, collectionSearch, visible)
	require.NoError(t, err)
	require.Equal(t, []model.GroupCountDTO{{Group: "N", Count: 2}}, collectionGroups)
	next, err := books.FindFollowingBySearchOrNull(ctx, "book-01101", readListSearch, visible, []model.Sort{{Property: "readList.number", Direction: "ASC"}}, false)
	require.NoError(t, err)
	require.NotNil(t, next)
	require.Equal(t, "book-01102", next.ID)

	for _, statement := range []string{
		`UPDATE book SET name = 'Needle needle needle' WHERE id = 'book-01205'`,
		`UPDATE series SET name = 'Needle needle needle' WHERE id = 'series-01205'`,
	} {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err)
	}
	for _, direction := range []string{"ASC", "DESC"} {
		want := "01205"
		if direction == "DESC" {
			want = "01201"
		}
		bookRanked, queryErr := books.FindAllWithSearch(ctx, bookSearch, visible, model.NewPageable(0, 1, model.Sort{Property: "relevance", Direction: direction}))
		require.NoError(t, queryErr)
		require.Equal(t, "book-"+want, bookRanked.Content[0].ID)
		seriesRanked, queryErr := series.FindAllWithSearch(ctx, seriesSearch, visible, model.NewPageable(0, 1, model.Sort{Property: "relevance", Direction: direction}))
		require.NoError(t, queryErr)
		require.Equal(t, "series-"+want, seriesRanked.Content[0].ID)
	}
}

func seedSearchQueryFixture(t *testing.T, db *database.DB) {
	t.Helper()
	truncateTables(t, db, "library", "collection", "readlist", `"user"`)
	statements := []string{
		`INSERT INTO "user" (id, email, password, created_at, updated_at)
		 VALUES ('search-user', 'search@example.test', '', NOW(), NOW())`,
		`INSERT INTO library (id, name, root, created_at, updated_at)
		 VALUES ('lib-hidden', 'Hidden', '/hidden', NOW(), NOW()),
		        ('lib-visible', 'Visible', '/visible', NOW(), NOW())`,
		`INSERT INTO series (id, library_id, name, url, book_count, one_shot, file_last_modified, created_at, updated_at)
		 SELECT 'series-' || lpad(gs::text, 5, '0'),
		        CASE WHEN gs <= 1100 THEN 'lib-hidden' ELSE 'lib-visible' END,
		        'Needle', '/series/' || gs, 1, false, NOW(), NOW(), NOW()
		 FROM generate_series(1, 1205) gs`,
		`INSERT INTO series_metadata (series_id, title, title_sort, age_rating, sharing_labels, created_at, updated_at)
		 SELECT id, 'Needle', 'Needle',
		        CASE WHEN substring(id from 8)::int BETWEEN 1151 AND 1200 THEN 12 ELSE 18 END,
		        CASE WHEN substring(id from 8)::int BETWEEN 1151 AND 1200
		             THEN convert_to('["safe"]', 'UTF8') ELSE convert_to('["adult"]', 'UTF8') END,
		        NOW(), NOW()
		 FROM series WHERE id <> ALL(ARRAY['series-01201','series-01202','series-01203','series-01204','series-01205'])`,
		`INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, one_shot, file_last_modified, created_at, updated_at)
		 SELECT 'book-' || lpad(gs::text, 5, '0'),
		        'series-' || lpad(gs::text, 5, '0'),
		        CASE WHEN gs <= 1100 THEN 'lib-hidden' ELSE 'lib-visible' END,
		        'Needle', '/book/' || gs, gs, 1, '', false, NOW(), NOW(), NOW()
		 FROM generate_series(1, 1205) gs`,
		`INSERT INTO book_metadata (book_id, title, number_sort, created_at, updated_at)
		 SELECT id, 'Needle', number, NOW(), NOW()
		 FROM book WHERE id <> ALL(ARRAY['book-01201','book-01202','book-01203','book-01204','book-01205'])`,
		`INSERT INTO media (book_id, status, media_type, page_count, created_at, updated_at)
		 SELECT id,
		        CASE WHEN substring(id from 6)::int BETWEEN 1181 AND 1205 THEN 'ERROR' ELSE 'READY' END,
		        'application/zip', 1, NOW(), NOW()
		 FROM book`,
	}
	for _, statement := range statements {
		_, err := db.ExecContext(context.Background(), statement)
		require.NoError(t, err, statement)
	}
}

func seedDuplicateSearchMemberships(t *testing.T, db *database.DB) {
	t.Helper()
	statements := []string{
		`INSERT INTO readlist (id, name, created_at, updated_at)
		 VALUES ('search-list', 'Search list', NOW(), NOW())`,
		`INSERT INTO readlist_book (read_list_id, book_id, number)
		 VALUES ('search-list', 'book-01101', 2), ('search-list', 'book-01101', 7),
		        ('search-list', 'book-01102', 3), ('search-list', 'book-01102', 5)`,
		`INSERT INTO collection (id, name, series_ids, created_at, updated_at)
		 VALUES ('search-collection', 'Search collection', convert_to('["series-01102","series-01101","series-01101","series-01102"]', 'UTF8'), NOW(), NOW())`,
	}
	for _, statement := range statements {
		_, err := db.ExecContext(context.Background(), statement)
		require.NoError(t, err, statement)
	}
}

func TestSearchDocuments_IntegrationNaturalGINPlan(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedSearchQueryFixture(t, db)
	seedSearchPlanPadding(t, db)
	ctx := context.Background()
	for _, statement := range []string{
		`UPDATE book SET name = 'Needle rarelexeme' WHERE id = 'book-01205'`,
		`UPDATE series SET name = 'Needle rarelexeme' WHERE id = 'series-01205'`,
		`ANALYZE book`, `ANALYZE series`, `ANALYZE book_search_document`, `ANALYZE series_search_document`,
	} {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err)
	}
	bookRepo := &BookDtoRepository{db: db}
	seriesRepo := &SeriesDtoRepository{db: db}
	scope := model.SearchContext{LibraryIDs: []string{"lib-hidden", "lib-visible"}}
	bookSearch := model.BookSearch{FullTextSearch: "rarelexeme"}
	seriesSearch := model.SeriesSearch{FullTextSearch: "rarelexeme"}
	bookWhere, bookWhereArgs := bookRepo.buildSearchWhere(bookSearch, scope)
	seriesWhere, seriesWhereArgs, _ := seriesRepo.buildSearchWhere(seriesSearch, scope)
	bookBase, bookBaseArgs := bookRepo.buildBaseQuery("")
	seriesBase, seriesBaseArgs := seriesRepo.buildBaseQuery(ctx, "")
	bookOrder, bookOrderArgs := bookRepo.buildOrderByWithContext(nil, "rarelexeme", nil)
	seriesOrder, seriesOrderArgs := seriesRepo.buildOrderByWithContext(nil, "rarelexeme", nil, false)
	bookDataArgs := append(append(append([]interface{}{}, bookBaseArgs...), bookWhereArgs...), bookOrderArgs...)
	seriesDataArgs := append(append(append([]interface{}{}, seriesBaseArgs...), seriesWhereArgs...), seriesOrderArgs...)
	nextCandidate := bookRepo.buildNextBookCandidateQuery(bookSearch, scope, nextBookCandidateOptions{})
	nextSQL, nextArgs := bookRepo.buildFollowingBookCandidateQuery(nextCandidate, "", bookSearch, nil, "book-01204")
	queries := []struct {
		name      string
		indexName string
		sql       string
		args      []interface{}
	}{
		{"book count", "idx_book_search_document_gin", `SELECT count(*) FROM book b LEFT JOIN series_metadata sm ON sm.series_id=b.series_id` + bookSearchDocumentJoin + ` WHERE ` + strings.Join(bookWhere, " AND "), bookWhereArgs},
		{"book data", "idx_book_search_document_gin", bookBase + bookSearchDocumentJoin + ` WHERE ` + strings.Join(bookWhere, " AND ") + bookOrder + ` LIMIT 20`, bookDataArgs},
		{"series count", "idx_series_search_document_gin", `SELECT count(*) FROM series s LEFT JOIN series_metadata sm ON sm.series_id=s.id` + seriesSearchDocumentJoin + ` WHERE ` + strings.Join(seriesWhere, " AND "), seriesWhereArgs},
		{"series data", "idx_series_search_document_gin", seriesBase + seriesSearchDocumentJoin + ` WHERE ` + strings.Join(seriesWhere, " AND ") + seriesOrder + ` LIMIT 20`, seriesDataArgs},
		{"next-book candidate", "idx_book_search_document_gin", nextSQL, nextArgs},
	}
	for _, query := range queries {
		t.Run(query.name, func(t *testing.T) {
			var raw string
			err := db.GetContext(ctx, &raw, db.Rebind(`EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) `+query.sql), query.args...)
			require.NoError(t, err)
			var plans []map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(raw), &plans))
			require.Len(t, plans, 1)
			plan, ok := plans[0]["Plan"].(map[string]interface{})
			require.True(t, ok)
			require.True(t, searchPlanUsesIndex(plan, query.indexName), "natural plan did not use %s: %s", query.indexName, raw)
			t.Logf("%s: shared hit=%v read=%v rows=%v", query.name, plan["Shared Hit Blocks"], plan["Shared Read Blocks"], plan["Actual Rows"])
		})
	}
}

func seedSearchPlanPadding(t *testing.T, db *database.DB) {
	t.Helper()
	statements := []string{
		`INSERT INTO series (id, library_id, name, url, book_count, one_shot, file_last_modified, created_at, updated_at)
		 SELECT 'series-' || lpad(gs::text, 5, '0'), 'lib-hidden',
		        'Common', '/series/' || gs, 1, false, NOW(), NOW(), NOW()
		 FROM generate_series(1206, 20205) gs`,
		`INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, one_shot, file_last_modified, created_at, updated_at)
		 SELECT 'book-' || lpad(gs::text, 5, '0'),
		        'series-' || lpad(gs::text, 5, '0'), 'lib-hidden',
		        'Common', '/book/' || gs, gs, 1, '', false, NOW(), NOW(), NOW()
		 FROM generate_series(1206, 20205) gs`,
	}
	for _, statement := range statements {
		_, err := db.ExecContext(context.Background(), statement)
		require.NoError(t, err, statement)
	}
}

func searchPlanUsesIndex(plan map[string]interface{}, indexName string) bool {
	if plan["Index Name"] == indexName {
		return true
	}
	for _, raw := range []string{"Plans", "InitPlan", "Subplans"} {
		children, ok := plan[raw].([]interface{})
		if !ok {
			continue
		}
		for _, child := range children {
			childPlan, ok := child.(map[string]interface{})
			if ok && searchPlanUsesIndex(childPlan, indexName) {
				return true
			}
		}
	}
	return false
}
