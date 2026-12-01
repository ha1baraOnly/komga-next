package postgres

import (
	"strings"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
)

func TestBookDtoRepositoryBuildOrderByWithContext_RelevanceSort(t *testing.T) {
	repo := &BookDtoRepository{}

	orderBy, args := repo.buildOrderByWithContext(
		[]model.Sort{{Property: "relevance", Direction: "ASC"}},
		"manga hero",
		nil,
	)

	assert.Equal(t, " ORDER BY ts_rank(bsd.document, websearch_to_tsquery('simple', ?)) DESC, b.id ASC", orderBy)
	assert.Equal(t, []interface{}{"manga hero"}, args)
}

func TestBookDtoRepositoryBuildOrderByWithContext_ReadListSort(t *testing.T) {
	repo := &BookDtoRepository{}
	joins := []JoinClause{{Alias: "rlb_readlist_1"}}

	orderBy, args := repo.buildOrderByWithContext(
		[]model.Sort{{Property: "readList.number", Direction: "DESC"}},
		"",
		joins,
	)

	assert.Equal(t, " ORDER BY rlb_readlist_1.number DESC, b.id ASC", orderBy)
	assert.Empty(t, args)
}

func TestBookDtoRepositoryBuildSearchWhere_LibraryIDsEmptyMeansFalse(t *testing.T) {
	repo := &BookDtoRepository{}

	whereClauses, _ := repo.buildSearchWhere(
		model.BookSearch{},
		model.SearchContext{LibraryIDs: []string{}},
	)

	assert.Contains(t, whereClauses, "1 = 0")
}

func TestBookDtoRepositoryBuildSearchWhere_FullTextUsesPersistedDocument(t *testing.T) {
	repo := &BookDtoRepository{}

	whereClauses, args := repo.buildSearchWhere(
		model.BookSearch{FullTextSearch: "manga"},
		model.EmptySearchContext(),
	)

	assert.NotEmpty(t, whereClauses)
	joined := strings.Join(whereClauses, " AND ")
	assert.Contains(t, joined, "bsd.document @@ websearch_to_tsquery('simple', ?)")
	assert.NotContains(t, joined, "LIKE")
	assert.Equal(t, []interface{}{"manga"}, args)
}

func TestBookDtoRepositoryBuildSearchWhere_AgeRestrictionAllowOnlyRequiresNonNull(t *testing.T) {
	repo := &BookDtoRepository{}

	whereClauses, args := repo.buildSearchWhere(
		model.BookSearch{},
		model.SearchContext{
			Restrictions: model.ContentRestrictions{
				AgeRestriction: &model.AgeRestriction{
					Age:         16,
					Restriction: model.AllowExcludeAllowOnly,
				},
			},
		},
	)

	assert.Contains(t, strings.Join(whereClauses, " AND "), "(sm.age_rating IS NOT NULL AND sm.age_rating <= ?)")
	assert.Equal(t, []interface{}{16}, args)
}

func TestSeriesDtoRepositoryBuildOrderByWithContext_RelevanceSort(t *testing.T) {
	repo := &SeriesDtoRepository{}

	orderBy, args := repo.buildOrderByWithContext(
		[]model.Sort{{Property: "relevance", Direction: "ASC"}},
		"manga hero",
		nil,
		true,
	)

	assert.Equal(t, " ORDER BY ts_rank(ssd.document, websearch_to_tsquery('simple', ?)) DESC, s.id ASC", orderBy)
	assert.Equal(t, []interface{}{"manga hero"}, args)
}

func TestSeriesDtoRepositoryBuildOrderByWithContext_CollectionSort(t *testing.T) {
	repo := &SeriesDtoRepository{}
	joins := []JoinClause{{Alias: "cs_collection_1"}}

	orderBy, args := repo.buildOrderByWithContext(
		[]model.Sort{{Property: "collection.number", Direction: "ASC"}},
		"",
		joins,
		true,
	)

	assert.Equal(t, " ORDER BY cs_collection_1.number ASC, s.id ASC", orderBy)
	assert.Empty(t, args)
}

func TestSeriesDtoRepositoryBuildSearchWhere_LibraryIDsEmptyMeansFalse(t *testing.T) {
	repo := &SeriesDtoRepository{}

	whereClauses, _, _ := repo.buildSearchWhere(
		model.SeriesSearch{},
		model.SearchContext{LibraryIDs: []string{}},
	)

	assert.Contains(t, whereClauses, "1 = 0")
}

func TestSeriesDtoRepositoryBuildSearchWhere_FullTextUsesPersistedDocument(t *testing.T) {
	repo := &SeriesDtoRepository{}

	whereClauses, args, _ := repo.buildSearchWhere(
		model.SeriesSearch{FullTextSearch: "manga"},
		model.EmptySearchContext(),
	)

	assert.NotEmpty(t, whereClauses)
	joined := strings.Join(whereClauses, " AND ")
	assert.Contains(t, joined, "ssd.document @@ websearch_to_tsquery('simple', ?)")
	assert.NotContains(t, joined, "LIKE")
	assert.Equal(t, []interface{}{"manga"}, args)
}

func TestSeriesDtoRepositoryBuildOrderByWithContext_ReadDateUsesReadProgress(t *testing.T) {
	repo := &SeriesDtoRepository{}

	orderBy, _ := repo.buildOrderByWithContext(
		[]model.Sort{{Property: "readDate", Direction: "DESC"}},
		"",
		nil,
		true,
	)
	assert.Equal(t, " ORDER BY rps.most_recent_read_date DESC, s.id ASC", orderBy)
}

func TestSeriesDtoRepositoryBuildSearchWhere_AgeRestrictionExcludeMatchesKomgaSemantics(t *testing.T) {
	repo := &SeriesDtoRepository{}

	whereClauses, args, _ := repo.buildSearchWhere(
		model.SeriesSearch{},
		model.SearchContext{
			Restrictions: model.ContentRestrictions{
				AgeRestriction: &model.AgeRestriction{
					Age:         18,
					Restriction: model.AllowExcludeExclude,
				},
			},
		},
	)

	assert.Contains(t, strings.Join(whereClauses, " AND "), "(sm.age_rating IS NULL OR sm.age_rating < ?)")
	assert.Equal(t, []interface{}{18}, args)
}
