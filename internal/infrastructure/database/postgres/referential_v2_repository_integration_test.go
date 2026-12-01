package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

// seedReferentialV2 seeds a coherent dataset: aggregation rows match the union
// of per-book metadata, so series-level sources and book-level exact sources
// only diverge for read list scopes.
func seedReferentialV2(t *testing.T) *dbinfra.DB {
	t.Helper()
	db := setupPostgresTestDB(t)
	truncateTables(t, db,
		dbinfra.TableReadListBook, dbinfra.TableReadList,
		dbinfra.TableBookMetadataAggregationAuthor, dbinfra.TableBookMetadataAggregationTag,
		dbinfra.TableBookMetadataAggregation, dbinfra.TableBookMetadata,
		dbinfra.TableSeriesMetadata, dbinfra.TableCollection, dbinfra.TableBook,
		dbinfra.TableSeries, dbinfra.TableLibrary,
	)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	_, err := db.ExecContext(ctx, "INSERT INTO library(id, name, created_at, updated_at) VALUES ('lib-1', 'L1', $1, $1), ('lib-2', 'L2', $1, $1)", now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO series(id, library_id, name, created_at, updated_at) VALUES
		('s-1', 'lib-1', 's-1', $1, $1), ('s-2', 'lib-1', 's-2', $1, $1), ('s-3', 'lib-2', 's-3', $1, $1)`, now)
	require.NoError(t, err)

	twelve, twenty := 12, 20
	_, err = db.ExecContext(ctx, `
		INSERT INTO series_metadata(series_id, title, title_sort, publisher, age_rating, language, genres, tags, sharing_labels, created_at, updated_at)
		VALUES
		('s-1', 's-1', 's-1', 'pub-a', $2, 'en', $3, $4, $5, $1, $1),
		('s-2', 's-2', 's-2', 'pub-b', $6, 'ja', $7, $8, $9, $1, $1),
		('s-3', 's-3', 's-3', 'pub-a', NULL, 'en', $10, $11, $12, $1, $1)`,
		now, twelve,
		mustJSONBytes(t, []string{"Action", "Fantasy"}), mustJSONBytes(t, []string{"series-tag-a", "series-tag-common"}), mustJSONBytes(t, []string{"label-a"}),
		twenty,
		mustJSONBytes(t, []string{"Drama"}), mustJSONBytes(t, []string{"series-tag-b", "series-tag-common"}), mustJSONBytes(t, []string{"label-b"}),
		mustJSONBytes(t, []string{"Action"}), mustJSONBytes(t, []string{"series-tag-c"}), mustJSONBytes(t, []string{"label-c"}),
	)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO book(id, series_id, library_id, name, created_at, updated_at) VALUES
		('b-1', 's-1', 'lib-1', 'b-1', $1, $1), ('b-1x', 's-1', 'lib-1', 'b-1x', $1, $1),
		('b-2', 's-2', 'lib-1', 'b-2', $1, $1), ('b-3', 's-3', 'lib-2', 'b-3', $1, $1)`, now)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO book_metadata(book_id, authors, tags, created_at, updated_at) VALUES
		('b-1', $1, $2, $3, $3), ('b-1x', $4, $5, $3, $3), ('b-2', $6, $7, $3, $3), ('b-3', $8, $9, $3, $3)`,
		mustJSONBytes(t, []map[string]string{{"name": "Alice", "role": "WRITER"}, {"name": "Bob", "role": "ARTIST"}}),
		mustJSONBytes(t, []string{"rl-tag-1", "rl-tag-common"}),
		now,
		mustJSONBytes(t, []map[string]string{{"name": "Dave", "role": "WRITER"}}),
		mustJSONBytes(t, []string{"rl-tag-x"}),
		mustJSONBytes(t, []map[string]string{{"name": "Carol", "role": "WRITER"}}),
		mustJSONBytes(t, []string{"rl-tag-2"}),
		mustJSONBytes(t, []map[string]string{{"name": "Eve", "role": "WRITER"}}),
		mustJSONBytes(t, []string{"rl-tag-3"}),
	)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation_author(series_id, name, role) VALUES
		('s-1', 'Alice', 'WRITER'), ('s-1', 'Bob', 'ARTIST'), ('s-1', 'Dave', 'WRITER'),
		('s-2', 'Carol', 'WRITER'), ('s-3', 'Eve', 'WRITER')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation_tag(series_id, tag) VALUES
		('s-1', 'rl-tag-1'), ('s-1', 'rl-tag-common'), ('s-1', 'rl-tag-x'),
		('s-2', 'rl-tag-2'), ('s-3', 'rl-tag-3')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation(series_id, release_date, created_at, updated_at) VALUES
		('s-1', $2, $1, $1), ('s-2', $3, $1, $1), ('s-3', $4, $1, $1)`,
		now,
		time.Date(2020, 5, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2023, 3, 15, 0, 0, 0, 0, time.UTC),
		time.Date(2023, 8, 20, 0, 0, 0, 0, time.UTC),
	)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `
		INSERT INTO collection(id, name, series_ids, created_at, updated_at) VALUES
		('col-1', 'c1', $1, $2, $2), ('col-2', 'c2', $3, $2, $2)`,
		mustJSONBytes(t, []string{"s-1", "s-2"}), now, mustJSONBytes(t, []string{"s-3"}))
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, "INSERT INTO readlist(id, name, created_at, updated_at) VALUES ('rl-1', 'rl1', $1, $1), ('rl-2', 'rl2', $1, $1)", now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO readlist_book(read_list_id, book_id, number) VALUES
		('rl-1', 'b-1', 1), ('rl-2', 'b-2', 1), ('rl-2', 'b-3', 2)`)
	require.NoError(t, err)
	return db
}

func filterBy(entity model.FilterByEntity, ids ...string) *model.FilterBy {
	return &model.FilterBy{Type: entity, IDs: ids}
}

func TestReferentialV2Repository_UnscopedValuesIntegration(t *testing.T) {
	db := seedReferentialV2(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()
	sc := model.SearchContext{}

	genres, total, err := repo.FindGenresPagedWithContext(ctx, "", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Action", "Drama", "Fantasy"}, genres)
	require.Equal(t, int64(3), total)

	labels, total, err := repo.FindSharingLabelsPagedWithContext(ctx, "", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"label-a", "label-b", "label-c"}, labels)
	require.Equal(t, int64(3), total)

	languages, total, err := repo.FindLanguagesPagedWithContext(ctx, "", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"en", "ja"}, languages)
	require.Equal(t, int64(2), total)

	publishers, total, err := repo.FindPublishersPagedWithContext(ctx, "", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"pub-a", "pub-b"}, publishers)
	require.Equal(t, int64(2), total)

	roles, total, err := repo.FindAuthorRolesPagedWithContext(ctx, nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"ARTIST", "WRITER"}, roles)
	require.Equal(t, int64(2), total)

	names, total, err := repo.FindAuthorNamesPagedWithContext(ctx, "", "", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Alice", "Bob", "Carol", "Dave", "Eve"}, names)
	require.Equal(t, int64(5), total)

	authors, total, err := repo.FindAuthorsPagedWithContext(ctx, "", "", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []model.Author{
		{Name: "Alice", Role: "WRITER"}, {Name: "Bob", Role: "ARTIST"}, {Name: "Carol", Role: "WRITER"},
		{Name: "Dave", Role: "WRITER"}, {Name: "Eve", Role: "WRITER"},
	}, authors)
	require.Equal(t, int64(5), total)

	ratings, total, err := repo.FindAgeRatingsPagedWithContext(ctx, nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []int{12, 20}, ratings)
	require.Equal(t, int64(3), total, "upstream counts the distinct NULL age-rating row")
	firstRatingPage, firstRatingTotal, err := repo.FindAgeRatingsPagedWithContext(ctx, nil, sc, 0, 2)
	require.NoError(t, err)
	require.Equal(t, []int{12, 20}, firstRatingPage)
	require.Equal(t, int64(3), firstRatingTotal)
	secondRatingPage, secondRatingTotal, err := repo.FindAgeRatingsPagedWithContext(ctx, nil, sc, 1, 2)
	require.NoError(t, err)
	require.Empty(t, secondRatingPage, "NULL item is filtered after the SQL page is selected")
	require.Equal(t, int64(3), secondRatingTotal)

	years, total, err := repo.FindSeriesReleaseYearsPagedWithContext(ctx, nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"2023", "2020"}, years)
	require.Equal(t, int64(2), total)
}

func TestReferentialV2Repository_TagsIncludeIntegration(t *testing.T) {
	db := seedReferentialV2(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()
	sc := model.SearchContext{}

	seriesTags, total, err := repo.FindTagsPagedWithContext(ctx, "", nil, model.FilterTagsSeries, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"series-tag-a", "series-tag-b", "series-tag-c", "series-tag-common"}, seriesTags)
	require.Equal(t, int64(4), total)

	bookTags, total, err := repo.FindTagsPagedWithContext(ctx, "", nil, model.FilterTagsBook, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"rl-tag-1", "rl-tag-2", "rl-tag-3", "rl-tag-common", "rl-tag-x"}, bookTags)
	require.Equal(t, int64(5), total)

	bothTags, total, err := repo.FindTagsPagedWithContext(ctx, "", nil, model.FilterTagsBoth, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{
		"rl-tag-1", "rl-tag-2", "rl-tag-3", "rl-tag-common", "rl-tag-x",
		"series-tag-a", "series-tag-b", "series-tag-c", "series-tag-common",
	}, bothTags)
	require.Equal(t, int64(9), total)
}

func TestReferentialV2Repository_PagingIntegration(t *testing.T) {
	db := seedReferentialV2(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()
	sc := model.SearchContext{}

	names, total, err := repo.FindAuthorNamesPagedWithContext(ctx, "", "", nil, sc, 1, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"Carol", "Dave"}, names)
	require.Equal(t, int64(5), total)

	// Both-tags paging must slice the SQL union, not a merged in-memory list.
	tags, total, err := repo.FindTagsPagedWithContext(ctx, "", nil, model.FilterTagsBoth, sc, 1, 4)
	require.NoError(t, err)
	require.Equal(t, []string{"rl-tag-x", "series-tag-a", "series-tag-b", "series-tag-c"}, tags)
	require.Equal(t, int64(9), total)

	years, total, err := repo.FindSeriesReleaseYearsPagedWithContext(ctx, nil, sc, 0, 1)
	require.NoError(t, err)
	require.Equal(t, []string{"2023"}, years)
	require.Equal(t, int64(2), total)
}

func TestReferentialV2Repository_SearchIntegration(t *testing.T) {
	db := seedReferentialV2(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()
	sc := model.SearchContext{}

	genres, total, err := repo.FindGenresPagedWithContext(ctx, "action", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Action"}, genres)
	require.Equal(t, int64(1), total)

	publishers, _, err := repo.FindPublishersPagedWithContext(ctx, "PUB-A", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"pub-a"}, publishers)

	names, _, err := repo.FindAuthorNamesPagedWithContext(ctx, "ali", "", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Alice"}, names)

	tags, _, err := repo.FindTagsPagedWithContext(ctx, "series", nil, model.FilterTagsBoth, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"series-tag-a", "series-tag-b", "series-tag-c", "series-tag-common"}, tags)

	// The role filter narrows names on the series-level source.
	names, _, err = repo.FindAuthorNamesPagedWithContext(ctx, "", "ARTIST", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Bob"}, names)
}

func TestReferentialV2Repository_EntityFiltersIntegration(t *testing.T) {
	db := seedReferentialV2(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()
	sc := model.SearchContext{}

	// Multi-value library filter.
	genres, _, err := repo.FindGenresPagedWithContext(ctx, "", filterBy(model.FilterByLibrary, "lib-1"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Action", "Drama", "Fantasy"}, genres)

	// Multi-value collection filter.
	publishers, _, err := repo.FindPublishersPagedWithContext(ctx, "", filterBy(model.FilterByCollection, "col-1", "col-2"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"pub-a", "pub-b"}, publishers)
	publishers, _, err = repo.FindPublishersPagedWithContext(ctx, "", filterBy(model.FilterByCollection, "col-2"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"pub-a"}, publishers)

	// Multi-value series filter on tags and authors.
	tags, _, err := repo.FindTagsPagedWithContext(ctx, "", filterBy(model.FilterBySeries, "s-1", "s-3"), model.FilterTagsSeries, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"series-tag-a", "series-tag-c", "series-tag-common"}, tags)
	authors, total, err := repo.FindAuthorsPagedWithContext(ctx, "", "", filterBy(model.FilterBySeries, "s-1"), sc, -1, -1)
	require.NoError(t, err)
	require.Len(t, authors, 3)
	require.Equal(t, int64(3), total)

	// Collection-scoped release years and age ratings.
	years, _, err := repo.FindSeriesReleaseYearsPagedWithContext(ctx, filterBy(model.FilterByCollection, "col-1"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"2023", "2020"}, years)
	years, _, err = repo.FindSeriesReleaseYearsPagedWithContext(ctx, filterBy(model.FilterByCollection, "col-2"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"2023"}, years)

	ratings, _, err := repo.FindAgeRatingsPagedWithContext(ctx, filterBy(model.FilterByLibrary, "lib-2"), sc, -1, -1)
	require.NoError(t, err)
	require.Empty(t, ratings)
}

func TestReferentialV2Repository_ReadListExactnessIntegration(t *testing.T) {
	db := seedReferentialV2(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()
	sc := model.SearchContext{}

	// rl-1 contains only b-1: book-level exact authors exclude Dave (b-1x).
	authors, total, err := repo.FindAuthorsPagedWithContext(ctx, "", "", filterBy(model.FilterByReadList, "rl-1"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []model.Author{{Name: "Alice", Role: "WRITER"}, {Name: "Bob", Role: "ARTIST"}}, authors)
	require.Equal(t, int64(2), total)

	names, _, err := repo.FindAuthorNamesPagedWithContext(ctx, "", "", filterBy(model.FilterByReadList, "rl-1"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Alice", "Bob"}, names)

	roles, _, err := repo.FindAuthorRolesPagedWithContext(ctx, filterBy(model.FilterByReadList, "rl-1"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"ARTIST", "WRITER"}, roles)

	// include=BOOK is book-level exact: rl-tag-x (b-1x) is excluded.
	bookTags, total, err := repo.FindTagsPagedWithContext(ctx, "", filterBy(model.FilterByReadList, "rl-1"), model.FilterTagsBook, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"rl-tag-1", "rl-tag-common"}, bookTags)
	require.Equal(t, int64(2), total)

	// include=SERIES stays series-level (same approximation as upstream): the
	// series tags of s-1 surface because b-1 is in the read list.
	seriesTags, _, err := repo.FindTagsPagedWithContext(ctx, "", filterBy(model.FilterByReadList, "rl-1"), model.FilterTagsSeries, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"series-tag-a", "series-tag-common"}, seriesTags)

	// include=BOTH is the series-level union of series tags and aggregated book
	// tags: rl-tag-x surfaces through the s-1 aggregation, as upstream does.
	bothTags, _, err := repo.FindTagsPagedWithContext(ctx, "", filterBy(model.FilterByReadList, "rl-1"), model.FilterTagsBoth, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"rl-tag-1", "rl-tag-common", "rl-tag-x", "series-tag-a", "series-tag-common"}, bothTags)

	// Multi-value read list filter: books from either list contribute.
	names, _, err = repo.FindAuthorNamesPagedWithContext(ctx, "", "", filterBy(model.FilterByReadList, "rl-1", "rl-2"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Alice", "Bob", "Carol", "Eve"}, names)

	// Search and role filters apply on the book-level source too.
	names, _, err = repo.FindAuthorNamesPagedWithContext(ctx, "", "WRITER", filterBy(model.FilterByReadList, "rl-1"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Alice"}, names)
}

func TestReferentialV2Repository_VisibilityIntegration(t *testing.T) {
	db := seedReferentialV2(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()

	// lib-1 only visibility: lib-2 values vanish everywhere.
	sc := model.SearchContext{LibraryIDs: []string{"lib-1"}}
	names, total, err := repo.FindAuthorNamesPagedWithContext(ctx, "", "", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Alice", "Bob", "Carol", "Dave"}, names)
	require.Equal(t, int64(4), total)

	publishers, _, err := repo.FindPublishersPagedWithContext(ctx, "", nil, sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"pub-a", "pub-b"}, publishers)

	// rl-2 spans lib-1 (b-2) and lib-2 (b-3): only visible books contribute.
	names, _, err = repo.FindAuthorNamesPagedWithContext(ctx, "", "", filterBy(model.FilterByReadList, "rl-2"), sc, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Carol"}, names)

	// Content restrictions apply before counting: the age-restricted s-2 drops out.
	restricted := model.SearchContext{
		LibraryIDs:   []string{"lib-1"},
		Restrictions: model.NewContentRestrictions(&model.AgeRestriction{Age: 16, Restriction: model.AllowExcludeAllowOnly}, nil, nil),
	}
	genres, total, err := repo.FindGenresPagedWithContext(ctx, "", nil, restricted, -1, -1)
	require.NoError(t, err)
	require.Equal(t, []string{"Action", "Fantasy"}, genres)
	require.Equal(t, int64(2), total)
}
