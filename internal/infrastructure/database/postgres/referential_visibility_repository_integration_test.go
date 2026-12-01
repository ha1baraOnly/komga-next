package postgres

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

type referentialVisibilityFixture struct {
	id          string
	library     string
	rating      *int
	labels      []string
	metadata    bool
	nullArrays  bool
	releaseDate time.Time
}

func seedReferentialVisibility(t *testing.T) (*dbinfra.DB, []referentialVisibilityFixture) {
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
	_, err := db.ExecContext(ctx, "INSERT INTO library(id, name, created_at, updated_at) VALUES ('lib-a', 'Allowed', $1, $1), ('lib-b', 'Other', $1, $1)", now)
	require.NoError(t, err)
	young, mature := 12, 22
	fixtures := []referentialVisibilityFixture{
		{id: "young", library: "lib-a", rating: &young, labels: []string{"young"}, metadata: true},
		{id: "label", library: "lib-a", rating: &mature, labels: []string{" SAFE "}, metadata: true},
		{id: "adult", library: "lib-a", rating: &mature, labels: []string{"adult"}, metadata: true},
		{id: "blocked", library: "lib-a", rating: &young, labels: []string{"safe", "deny"}, metadata: true},
		{id: "other", library: "lib-b", rating: &young, labels: []string{"safe"}, metadata: true},
		{id: "unrated", library: "lib-a", metadata: true, nullArrays: true},
		{id: "missing-metadata", library: "lib-a"},
	}
	ids := make([]string, 0, len(fixtures))
	for i := range fixtures {
		fixture := &fixtures[i]
		fixture.releaseDate = now.AddDate(-i-1, 0, 0)
		ids = append(ids, fixture.id)
		_, err = db.ExecContext(ctx, "INSERT INTO series(id, library_id, name, created_at, updated_at) VALUES ($1, $2, $1, $3, $3)", fixture.id, fixture.library, now)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, "INSERT INTO book(id, series_id, library_id, name, created_at, updated_at) VALUES ($1, $2, $3, $1, $4, $4)", "book-"+fixture.id, fixture.id, fixture.library, now)
		require.NoError(t, err)
		if fixture.metadata {
			genres := []string{"genre-" + fixture.id}
			tags := []string{"series-tag-" + fixture.id}
			if fixture.nullArrays {
				genres, tags = nil, nil
			}
			_, err = db.ExecContext(ctx, `
				INSERT INTO series_metadata(series_id, title, title_sort, age_rating, language, publisher, genres, tags, sharing_labels, created_at, updated_at)
				VALUES ($1, $1, $1, $2, $3, $4, $5, $6, $7, $8, $8)
			`, fixture.id, fixture.rating, "language-"+fixture.id, "publisher-"+fixture.id,
				mustJSONBytes(t, genres), mustJSONBytes(t, tags), mustJSONBytes(t, fixture.labels), now)
			require.NoError(t, err)
		}
		_, err = db.ExecContext(ctx, "INSERT INTO book_metadata_aggregation_author(series_id, name, role) VALUES ($1, $2, $3)",
			fixture.id, "author-"+fixture.id, "role-"+fixture.id)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, "INSERT INTO book_metadata_aggregation_tag(series_id, tag) VALUES ($1, $2)", fixture.id, "book-tag-"+fixture.id)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `
			INSERT INTO book_metadata_aggregation(series_id, release_date, created_at, updated_at)
			VALUES ($1, $2, $3, $3)
		`, fixture.id, fixture.releaseDate, now)
		require.NoError(t, err)
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO collection(id, name, series_ids, created_at, updated_at)
		VALUES ('mixed', 'Mixed', $1, $3, $3), ('hidden', 'Hidden', $2, $3, $3)
	`, mustJSONBytes(t, ids), mustJSONBytes(t, []string{"adult", "blocked", "other"}), now)
	require.NoError(t, err)
	return db, fixtures
}

func selectedReferentialFixtures(fixtures []referentialVisibilityFixture, ids []string) []referentialVisibilityFixture {
	selected := make([]referentialVisibilityFixture, 0, len(ids))
	for _, id := range ids {
		for _, fixture := range fixtures {
			if fixture.id == id {
				selected = append(selected, fixture)
				break
			}
		}
	}
	return selected
}

func expectedReferentialStrings(fixtures []referentialVisibilityFixture, field string) []string {
	set := make(map[string]struct{})
	for _, fixture := range fixtures {
		switch field {
		case "genres":
			if fixture.metadata && !fixture.nullArrays {
				set["genre-"+fixture.id] = struct{}{}
			}
		case "series tags":
			if fixture.metadata && !fixture.nullArrays {
				set["series-tag-"+fixture.id] = struct{}{}
			}
		case "book tags":
			set["book-tag-"+fixture.id] = struct{}{}
		case "tags":
			if fixture.metadata && !fixture.nullArrays {
				set["series-tag-"+fixture.id] = struct{}{}
			}
			set["book-tag-"+fixture.id] = struct{}{}
		case "languages":
			if fixture.metadata {
				set["language-"+fixture.id] = struct{}{}
			}
		case "publishers":
			if fixture.metadata {
				set["publisher-"+fixture.id] = struct{}{}
			}
		case "labels":
			for _, label := range fixture.labels {
				set[label] = struct{}{}
			}
		case "names":
			set["author-"+fixture.id] = struct{}{}
		case "roles":
			set["role-"+fixture.id] = struct{}{}
		}
	}
	values := make([]string, 0, len(set))
	for value := range set {
		values = append(values, value)
	}
	sort.Strings(values)
	return values
}

func assertReferentialDatesEqual(t *testing.T, expected, actual []time.Time) {
	t.Helper()
	require.Len(t, actual, len(expected))
	for i, expectedDate := range expected {
		require.True(t, expectedDate.Equal(actual[i]), "release date at index %d: got %s, want %s",
			i, actual[i].Format(time.RFC3339Nano), expectedDate.Format(time.RFC3339Nano))
	}
}

func assertScopedReferentialValues(t *testing.T, repo repository.ScopedReferentialRepository, sc model.SearchContext, fixtures []referentialVisibilityFixture) {
	t.Helper()
	ctx := context.Background()
	lookups := []struct {
		name string
		call func(context.Context, model.SearchContext) ([]string, error)
	}{
		{"genres", repo.FindAllGenresWithContext},
		{"series tags", repo.FindAllSeriesTagsWithContext},
		{"book tags", repo.FindAllBookTagsWithContext},
		{"tags", repo.FindAllSeriesAndBookTagsWithContext},
		{"languages", repo.FindAllLanguagesWithContext},
		{"publishers", repo.FindAllPublishersWithContext},
		{"labels", repo.FindAllSharingLabelsWithContext},
		{"roles", repo.FindAllAuthorRolesWithContext},
		{"names", func(ctx context.Context, sc model.SearchContext) ([]string, error) {
			return repo.FindAllAuthorNamesWithContext(ctx, "", sc)
		}},
	}
	for _, lookup := range lookups {
		t.Run(lookup.name, func(t *testing.T) {
			values, err := lookup.call(ctx, sc)
			require.NoError(t, err)
			if lookup.name == "tags" {
				sort.Strings(values)
			}
			require.Equal(t, expectedReferentialStrings(fixtures, lookup.name), values)
		})
	}
	authors, total, err := repo.FindAllAuthorsWithContext(ctx, "", "", sc, 0, 20)
	require.NoError(t, err)
	expectedAuthors := make([]model.Author, 0, len(fixtures))
	for _, fixture := range fixtures {
		expectedAuthors = append(expectedAuthors, model.Author{Name: "author-" + fixture.id, Role: "role-" + fixture.id})
	}
	require.Equal(t, sortedAuthors(expectedAuthors), authors)
	require.Equal(t, int64(len(expectedAuthors)), total)
	ratings, err := repo.FindAllAgeRatingsWithContext(ctx, sc)
	require.NoError(t, err)
	ratingSet := make(map[int]bool)
	hasNil := false
	for _, fixture := range fixtures {
		if fixture.rating == nil {
			hasNil = true
		} else {
			ratingSet[*fixture.rating] = true
		}
	}
	actualRatings := make([]int, 0)
	actualNil := false
	for _, rating := range ratings {
		if rating == nil {
			actualNil = true
		} else {
			actualRatings = append(actualRatings, *rating)
		}
	}
	expectedRatings := make([]int, 0, len(ratingSet))
	for rating := range ratingSet {
		expectedRatings = append(expectedRatings, rating)
	}
	sort.Ints(expectedRatings)
	require.Equal(t, expectedRatings, actualRatings)
	require.Equal(t, hasNil, actualNil)
	dates, err := repo.FindAllSeriesReleaseDatesWithContext(ctx, sc)
	require.NoError(t, err)
	expectedDates := make([]time.Time, 0, len(fixtures))
	for _, fixture := range fixtures {
		expectedDates = append(expectedDates, fixture.releaseDate)
	}
	sort.Slice(expectedDates, func(i, j int) bool { return expectedDates[i].After(expectedDates[j]) })
	assertReferentialDatesEqual(t, expectedDates, dates)
}

func TestReferentialRepository_VisibilityIntegration(t *testing.T) {
	db, fixtures := seedReferentialVisibility(t)
	repo := NewReferentialRepository(db)
	allIDs := []string{"young", "label", "adult", "blocked", "other", "unrated", "missing-metadata"}
	for _, tc := range []struct {
		name string
		sc   model.SearchContext
		ids  []string
	}{
		{"unrestricted", model.SearchContext{}, allIDs},
		{"authorized library", model.SearchContext{LibraryIDs: []string{"lib-a"}}, []string{"young", "label", "adult", "blocked", "unrated", "missing-metadata"}},
		{"empty libraries", model.SearchContext{LibraryIDs: []string{}}, nil},
		{"nonexistent library", model.SearchContext{LibraryIDs: []string{"missing"}}, nil},
		{"age or allowed label with exclusion", model.SearchContext{
			LibraryIDs: []string{"lib-a"}, Restrictions: model.NewContentRestrictions(&model.AgeRestriction{Age: 16, Restriction: model.AllowExcludeAllowOnly}, []string{"safe"}, []string{"deny"}),
		}, []string{"young", "label"}},
		{"age allow only", model.SearchContext{
			Restrictions: model.NewContentRestrictions(&model.AgeRestriction{Age: 16, Restriction: model.AllowExcludeAllowOnly}, nil, []string{"deny"}),
		}, []string{"young", "other"}},
		{"labels allow only", model.SearchContext{
			LibraryIDs: []string{"lib-a"}, Restrictions: model.NewContentRestrictions(nil, []string{"safe"}, []string{"deny"}),
		}, []string{"label"}},
		{"negative age and labels permit null metadata", model.SearchContext{
			LibraryIDs: []string{"lib-a"}, Restrictions: model.NewContentRestrictions(&model.AgeRestriction{Age: 22, Restriction: model.AllowExcludeExclude}, nil, []string{"deny"}),
		}, []string{"young", "unrated", "missing-metadata"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertScopedReferentialValues(t, repo, tc.sc, selectedReferentialFixtures(fixtures, tc.ids))
		})
	}
}

func TestReferentialRepository_VisibleCollectionAndAuthorCountIntegration(t *testing.T) {
	db, fixtures := seedReferentialVisibility(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()
	sc := model.SearchContext{
		LibraryIDs: []string{"lib-a"}, Restrictions: model.NewContentRestrictions(&model.AgeRestriction{Age: 16, Restriction: model.AllowExcludeAllowOnly}, []string{"safe"}, []string{"deny"}),
	}
	authors, total, err := repo.FindAllAuthorsWithContext(ctx, "", "", sc, 1, 1)
	require.NoError(t, err)
	require.Equal(t, []model.Author{{Name: "author-young", Role: "role-young"}}, authors)
	require.Equal(t, int64(2), total)
	authors, total, err = repo.FindAllAuthorsWithContext(ctx, "AUTHOR-YOUNG", "role-young", sc, 0, 10)
	require.NoError(t, err)
	require.Equal(t, []model.Author{{Name: "author-young", Role: "role-young"}}, authors)
	require.Equal(t, int64(1), total)
	authors, total, err = repo.FindAllAuthorsWithContext(ctx, "adult", "", sc, 1, 10)
	require.NoError(t, err)
	require.Empty(t, authors)
	require.Zero(t, total)
	names, err := repo.FindAllAuthorNamesWithContext(ctx, "ADULT", sc)
	require.NoError(t, err)
	require.Empty(t, names)
	ratings, err := repo.FindAllAgeRatingsByCollectionWithContext(ctx, "mixed", sc)
	require.NoError(t, err)
	require.Len(t, ratings, 2)
	require.NotNil(t, ratings[0])
	require.NotNil(t, ratings[1])
	require.Equal(t, 12, *ratings[0])
	require.Equal(t, 22, *ratings[1])
	dates, err := repo.FindAllSeriesReleaseDatesByCollectionWithContext(ctx, "mixed", sc)
	require.NoError(t, err)
	assertReferentialDatesEqual(t, []time.Time{fixtures[0].releaseDate, fixtures[1].releaseDate}, dates)
	for _, collectionID := range []string{"hidden", "missing"} {
		ratings, err = repo.FindAllAgeRatingsByCollectionWithContext(ctx, collectionID, sc)
		require.NoError(t, err)
		require.NotNil(t, ratings)
		require.Empty(t, ratings)
		dates, err = repo.FindAllSeriesReleaseDatesByCollectionWithContext(ctx, collectionID, sc)
		require.NoError(t, err)
		require.NotNil(t, dates)
		require.Empty(t, dates)
	}
	for _, libraries := range [][]string{{}, {"lib-b"}, {"missing"}} {
		dates, err = repo.FindAllSeriesReleaseDatesByLibrariesWithContext(ctx, libraries, sc)
		require.NoError(t, err)
		require.NotNil(t, dates)
		require.Empty(t, dates)
	}
	dates, err = repo.FindAllSeriesReleaseDatesByLibrariesWithContext(ctx, []string{"lib-a", "lib-b"}, sc)
	require.NoError(t, err)
	assertReferentialDatesEqual(t, []time.Time{fixtures[0].releaseDate, fixtures[1].releaseDate}, dates)
}

func TestReferentialRepository_AuthorsPaginationAndDistinctPairsIntegration(t *testing.T) {
	db, _ := seedReferentialVisibility(t)
	truncateTables(t, db, dbinfra.TableBookMetadataAggregationAuthor)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation_author(series_id, name, role) VALUES
			('young', 'A', 'B:C'),
			('label', 'A:B', 'C'),
			('young', 'D', 'writer'),
			('label', 'D', 'writer'),
			('young', 'Z', 'writer'),
			('adult', '0-hidden-old', 'writer'),
			('adult', 'A', 'B:C'),
			('blocked', '0-hidden-deny', 'writer'),
			('other', '0-hidden-library', 'writer')
	`)
	require.NoError(t, err)
	repo := NewReferentialRepository(db)
	sc := model.SearchContext{
		LibraryIDs: []string{"lib-a"},
		Restrictions: model.NewContentRestrictions(
			&model.AgeRestriction{Age: 16, Restriction: model.AllowExcludeAllowOnly}, []string{"safe"}, []string{"deny"}),
	}
	expected := []model.Author{
		{Name: "A", Role: "B:C"}, {Name: "A:B", Role: "C"},
		{Name: "D", Role: "writer"}, {Name: "Z", Role: "writer"},
	}
	for page := 0; page < 3; page++ {
		authors, total, err := repo.FindAllAuthorsWithContext(ctx, "", "", sc, page, 2)
		require.NoError(t, err)
		require.Equal(t, int64(4), total)
		if page < 2 {
			require.Equal(t, expected[page*2:(page+1)*2], authors)
		} else {
			require.NotNil(t, authors)
			require.Empty(t, authors)
		}
	}
	authors, total, err := repo.FindAllAuthorsWithContext(ctx, "", "", sc, 0, 0)
	require.NoError(t, err)
	require.Equal(t, expected, authors)
	require.Equal(t, int64(4), total)
	for page := 0; page < 2; page++ {
		authors, total, err = repo.FindAllAuthorsWithContext(ctx, "", "writer", sc, page, 1)
		require.NoError(t, err)
		require.Equal(t, expected[2+page:3+page], authors)
		require.Equal(t, int64(2), total)

		authors, total, err = repo.FindAllAuthorsWithContext(ctx, "a", "", sc, page, 1)
		require.NoError(t, err)
		require.Equal(t, expected[page:page+1], authors)
		require.Equal(t, int64(2), total)

		authors, total, err = repo.FindAllAuthors(ctx, "a", "", []string{"lib-a"}, page, 1)
		require.NoError(t, err)
		require.Equal(t, expected[page:page+1], authors)
		require.Equal(t, int64(2), total)
	}
}

func TestReferentialRepository_VisibilityErrorsAndCancellationIntegration(t *testing.T) {
	db, _ := seedReferentialVisibility(t)
	repo := NewReferentialRepository(db)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sc := model.SearchContext{}
	for _, lookup := range []func(context.Context, model.SearchContext) ([]string, error){
		repo.FindAllGenresWithContext, repo.FindAllSeriesTagsWithContext, repo.FindAllBookTagsWithContext,
		repo.FindAllSeriesAndBookTagsWithContext, repo.FindAllLanguagesWithContext,
		repo.FindAllPublishersWithContext, repo.FindAllSharingLabelsWithContext, repo.FindAllAuthorRolesWithContext,
	} {
		_, err := lookup(ctx, sc)
		require.ErrorIs(t, err, context.Canceled)
	}
	_, _, err := repo.FindAllAuthorsWithContext(ctx, "", "", sc, 0, 20)
	require.ErrorIs(t, err, context.Canceled)
	_, err = repo.FindAllAuthorNamesWithContext(ctx, "", sc)
	require.ErrorIs(t, err, context.Canceled)
	_, err = repo.FindAllAgeRatingsWithContext(ctx, sc)
	require.ErrorIs(t, err, context.Canceled)
	_, err = repo.FindAllAgeRatingsByCollectionWithContext(ctx, "mixed", sc)
	require.ErrorIs(t, err, context.Canceled)
	_, err = repo.FindAllSeriesReleaseDatesWithContext(ctx, sc)
	require.ErrorIs(t, err, context.Canceled)
	_, err = repo.FindAllSeriesReleaseDatesByLibrariesWithContext(ctx, []string{"lib-a"}, sc)
	require.ErrorIs(t, err, context.Canceled)
	_, err = repo.FindAllSeriesReleaseDatesByCollectionWithContext(ctx, "mixed", sc)
	require.ErrorIs(t, err, context.Canceled)

	ctx = context.Background()
	_, err = db.ExecContext(ctx, "UPDATE series_metadata SET genres = $1, tags = $1, sharing_labels = $1 WHERE series_id = 'young'", []byte("invalid JSON"))
	require.NoError(t, err)
	for _, lookup := range []func(context.Context, model.SearchContext) ([]string, error){
		repo.FindAllGenresWithContext, repo.FindAllSeriesTagsWithContext, repo.FindAllSeriesAndBookTagsWithContext, repo.FindAllSharingLabelsWithContext,
	} {
		values, err := lookup(ctx, sc)
		require.Error(t, err)
		require.Nil(t, values)
	}
}

func TestReferentialRepository_CollectionScopedIntegration(t *testing.T) {
	db, fixtures := seedReferentialVisibility(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()

	sc := model.SearchContext{
		LibraryIDs: []string{"lib-a"}, Restrictions: model.NewContentRestrictions(&model.AgeRestriction{Age: 16, Restriction: model.AllowExcludeAllowOnly}, []string{"safe"}, []string{"deny"}),
	}
	// Visible under sc: young + label. The mixed collection spans all series but
	// visibility still applies inside the collection scope.
	collectionFixtures := selectedReferentialFixtures(fixtures, []string{"young", "label"})

	lookups := []struct {
		name string
		call func() ([]string, error)
	}{
		{"genres", func() ([]string, error) { return repo.FindAllGenresByCollectionWithContext(ctx, "mixed", sc) }},
		{"tags", func() ([]string, error) {
			return repo.FindAllSeriesAndBookTagsByCollectionWithContext(ctx, "mixed", sc)
		}},
		{"languages", func() ([]string, error) { return repo.FindAllLanguagesByCollectionWithContext(ctx, "mixed", sc) }},
		{"publishers", func() ([]string, error) { return repo.FindAllPublishersByCollectionWithContext(ctx, "mixed", sc) }},
		{"labels", func() ([]string, error) { return repo.FindAllSharingLabelsByCollectionWithContext(ctx, "mixed", sc) }},
		{"book tags", func() ([]string, error) { return repo.FindAllBookTagsByCollectionWithContext(ctx, "mixed", sc) }},
	}
	for _, lookup := range lookups {
		t.Run(lookup.name, func(t *testing.T) {
			values, err := lookup.call()
			require.NoError(t, err)
			if lookup.name == "tags" {
				sort.Strings(values)
			}
			require.Equal(t, expectedReferentialStrings(collectionFixtures, lookup.name), values)
		})
	}

	authors, total, err := repo.FindAllAuthorsByCollectionWithContext(ctx, "", "", "mixed", sc, 0, 20)
	require.NoError(t, err)
	require.Equal(t, sortedAuthors([]model.Author{
		{Name: "author-young", Role: "role-young"},
		{Name: "author-label", Role: "role-label"},
	}), authors)
	require.Equal(t, int64(2), total)

	// Search and role narrowing compose with the scope.
	authors, total, err = repo.FindAllAuthorsByCollectionWithContext(ctx, "AUTHOR-YOUNG", "role-young", "mixed", sc, 0, 20)
	require.NoError(t, err)
	require.Equal(t, []model.Author{{Name: "author-young", Role: "role-young"}}, authors)
	require.Equal(t, int64(1), total)

	// Unrestricted context: the hidden collection yields its members' metadata.
	values, err := repo.FindAllLanguagesByCollectionWithContext(ctx, "hidden", model.SearchContext{})
	require.NoError(t, err)
	require.Equal(t, []string{"language-adult", "language-blocked", "language-other"}, values)

	// Hidden members stay invisible under restriction even though the collection is in scope.
	values, err = repo.FindAllLanguagesByCollectionWithContext(ctx, "hidden", sc)
	require.NoError(t, err)
	require.Empty(t, values)

	// Unknown collection scopes to nothing.
	values, err = repo.FindAllLanguagesByCollectionWithContext(ctx, "missing", model.SearchContext{})
	require.NoError(t, err)
	require.Empty(t, values)
}

func TestReferentialRepository_SeriesScopedIntegration(t *testing.T) {
	db, _ := seedReferentialVisibility(t)
	repo := NewReferentialRepository(db)
	ctx := context.Background()

	tags, err := repo.FindAllBookTagsBySeriesWithContext(ctx, "young", model.SearchContext{})
	require.NoError(t, err)
	require.Equal(t, []string{"book-tag-young"}, tags)

	authors, total, err := repo.FindAllAuthorsBySeriesWithContext(ctx, "", "", "young", model.SearchContext{}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, []model.Author{{Name: "author-young", Role: "role-young"}}, authors)
	require.Equal(t, int64(1), total)

	// A series invisible under the restriction scopes to nothing.
	sc := model.SearchContext{
		LibraryIDs: []string{"lib-a"}, Restrictions: model.NewContentRestrictions(&model.AgeRestriction{Age: 16, Restriction: model.AllowExcludeAllowOnly}, []string{"safe"}, []string{"deny"}),
	}
	tags, err = repo.FindAllBookTagsBySeriesWithContext(ctx, "adult", sc)
	require.NoError(t, err)
	require.Empty(t, tags)
	authors, total, err = repo.FindAllAuthorsBySeriesWithContext(ctx, "", "", "adult", sc, 0, 20)
	require.NoError(t, err)
	require.Empty(t, authors)
	require.Zero(t, total)

	// Visible series still resolves under restriction.
	tags, err = repo.FindAllBookTagsBySeriesWithContext(ctx, "young", sc)
	require.NoError(t, err)
	require.Equal(t, []string{"book-tag-young"}, tags)
}

func TestReferentialRepository_ReadListScopedIntegration(t *testing.T) {
	db, _ := seedReferentialVisibility(t)
	truncateTables(t, db, dbinfra.TableReadListBook, dbinfra.TableReadList, dbinfra.TableBookMetadata)
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

	// Book-level metadata distinct from the series-level aggregation rows:
	// only book-young and book-adult carry these tags/authors.
	_, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata(book_id, title, authors, tags, created_at, updated_at) VALUES
		('book-young', 'Y', $1, $2, $5, $5),
		('book-adult', 'A', $3, $4, $5, $5)
	`,
		mustJSONBytes(t, []map[string]string{{"name": "rl-author-young", "role": "writer"}, {"name": "rl-author-shared", "role": "colorist"}}),
		mustJSONBytes(t, []string{"rl-tag-young", "rl-tag-shared"}),
		mustJSONBytes(t, []map[string]string{{"name": "rl-author-adult", "role": "writer"}, {"name": "rl-author-shared", "role": "colorist"}}),
		mustJSONBytes(t, []string{"rl-tag-adult", "rl-tag-shared"}),
		now,
	)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, "INSERT INTO readlist(id, name, book_ids, created_at, updated_at) VALUES ('rl', 'RL', $1, $2, $2)", mustJSONBytes(t, []string{}), now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO readlist_book(read_list_id, book_id, number) VALUES ('rl', 'book-young', 1), ('rl', 'book-adult', 2)")
	require.NoError(t, err)

	repo := NewReferentialRepository(db)

	// Unrestricted: exact book-level values for the two member books.
	tags, err := repo.FindAllBookTagsByReadListWithContext(ctx, "rl", model.SearchContext{})
	require.NoError(t, err)
	require.Equal(t, []string{"rl-tag-adult", "rl-tag-shared", "rl-tag-young"}, tags)

	authors, total, err := repo.FindAllAuthorsByReadListWithContext(ctx, "", "", "rl", model.SearchContext{}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, sortedAuthors([]model.Author{
		{Name: "rl-author-adult", Role: "writer"},
		{Name: "rl-author-shared", Role: "colorist"},
		{Name: "rl-author-young", Role: "writer"},
	}), authors)
	require.Equal(t, int64(3), total)

	// Role and search narrowing compose.
	authors, total, err = repo.FindAllAuthorsByReadListWithContext(ctx, "", "colorist", "rl", model.SearchContext{}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, []model.Author{{Name: "rl-author-shared", Role: "colorist"}}, authors)
	require.Equal(t, int64(1), total)
	authors, total, err = repo.FindAllAuthorsByReadListWithContext(ctx, "YOUNG", "", "rl", model.SearchContext{}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, []model.Author{{Name: "rl-author-young", Role: "writer"}}, authors)
	require.Equal(t, int64(1), total)

	// Visibility restriction: the adult series (mature 22 > 16) disappears with its books.
	sc := model.SearchContext{
		LibraryIDs: []string{"lib-a"}, Restrictions: model.NewContentRestrictions(&model.AgeRestriction{Age: 16, Restriction: model.AllowExcludeAllowOnly}, []string{"safe"}, []string{"deny"}),
	}
	tags, err = repo.FindAllBookTagsByReadListWithContext(ctx, "rl", sc)
	require.NoError(t, err)
	require.Equal(t, []string{"rl-tag-shared", "rl-tag-young"}, tags)
	authors, total, err = repo.FindAllAuthorsByReadListWithContext(ctx, "", "", "rl", sc, 0, 20)
	require.NoError(t, err)
	require.Equal(t, sortedAuthors([]model.Author{
		{Name: "rl-author-shared", Role: "colorist"},
		{Name: "rl-author-young", Role: "writer"},
	}), authors)
	require.Equal(t, int64(2), total)

	// Unknown read list scopes to nothing.
	tags, err = repo.FindAllBookTagsByReadListWithContext(ctx, "missing", model.SearchContext{})
	require.NoError(t, err)
	require.Empty(t, tags)
}
