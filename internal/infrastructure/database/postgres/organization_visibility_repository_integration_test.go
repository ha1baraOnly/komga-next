package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func organizationVisibilityScope() model.SearchContext {
	return model.NewSearchContext("reader", model.NewContentRestrictions(
		&model.AgeRestriction{Age: 12, Restriction: model.AllowExcludeAllowOnly},
		[]string{"public"}, []string{"blocked"},
	), []string{"lib-1", "lib-2"})
}

func setupOrganizationVisibilityFixture(t *testing.T) (*dbinfra.DB, *ReadListRepositoryImpl, *CollectionRepositoryImpl) {
	t.Helper()
	database := setupPostgresTestDB(t)
	truncateTables(t, database, "read_progress", "readlist_book", "readlist", "collection", "book", "series_metadata", "series", "library", `"user"`)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	_, err := database.ExecContext(ctx, `INSERT INTO library (id, name, created_at, updated_at)
		VALUES ('lib-1', 'One', $1, $1), ('lib-2', 'Two', $1, $1), ('lib-hidden', 'Hidden', $1, $1)`, now)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `INSERT INTO "user" (id, email, created_at, updated_at)
		VALUES ('reader', 'reader@example.test', $1, $1), ('other', 'other@example.test', $1, $1)`, now)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `INSERT INTO series (id, library_id, name, url, file_last_modified, book_count, one_shot, created_at, updated_at)
		VALUES
		('s-1', 'lib-1', 'One', '', $1, 2, false, $1, $1),
		('s-2', 'lib-2', 'Two', '', $1, 1, false, $1, $1),
		('s-hidden', 'lib-hidden', 'Hidden', '', $1, 1, false, $1, $1),
		('s-blocked', 'lib-1', 'Blocked', '', $1, 1, false, $1, $1),
		('s-null', 'lib-1', 'Missing Metadata', '', $1, 1, false, $1, $1),
		('s-mature', 'lib-1', 'Mature', '', $1, 1, false, $1, $1)`, now)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `INSERT INTO series_metadata (series_id, age_rating, sharing_labels, created_at, updated_at)
		VALUES ('s-1', 8, $1, $4, $4), ('s-2', 18, $2, $4, $4),
		('s-hidden', 8, $2, $4, $4), ('s-blocked', 8, $3, $4, $4), ('s-mature', 18, $1, $4, $4)`,
		model.StringSlice{}, model.StringSlice{"  PUBLIC  "}, model.StringSlice{"public", "blocked"}, now)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `INSERT INTO book (id, series_id, library_id, name, url, number, file_last_modified,
		file_size, file_hash, file_hash_koreader, one_shot, created_at, updated_at)
		VALUES
		('b-1', 's-1', 'lib-1', 'One', '', 1, $1, 1, '', '', false, $1, $1),
		('b-1-second', 's-1', 'lib-1', 'One Second', '', 2, $1, 1, '', '', false, $1, $1),
		('b-2', 's-2', 'lib-2', 'Two', '', 1, $1, 1, '', '', false, $1, $1),
		('b-hidden', 's-hidden', 'lib-hidden', 'Hidden', '', 1, $1, 1, '', '', false, $1, $1),
		('b-blocked', 's-blocked', 'lib-1', 'Blocked', '', 1, $1, 1, '', '', false, $1, $1),
		('b-null', 's-null', 'lib-1', 'Null', '', 1, $1, 1, '', '', false, $1, $1),
		('b-mature', 's-mature', 'lib-1', 'Mature', '', 1, $1, 1, '', '', false, $1, $1)`, now)
	require.NoError(t, err)
	readLists := NewReadListRepository(database.DB).(*ReadListRepositoryImpl)
	for _, list := range []*model.ReadList{
		{ID: "rl-hidden", Name: "A Hidden", BookIDs: model.StringSlice{"b-hidden"}},
		{ID: "rl-mixed", Name: "C Mixed", BookIDs: model.StringSlice{"b-1", "b-hidden", "b-blocked", "b-2", "b-1-second", "b-null", "b-mature"}, BookNumbers: []int{2, 7, 11, 16, 31, 40, 50}},
		{ID: "rl-visible", Name: "D Visible", BookIDs: model.StringSlice{"b-1"}},
		{ID: "rl-empty", Name: "E Empty", BookIDs: model.StringSlice{}},
		{ID: "rl-dangling", Name: "F Dangling", BookIDs: model.StringSlice{"missing"}},
		{ID: "rl-canonical", Name: "G Canonical", BookIDs: model.StringSlice{"b-hidden"}, BookNumbers: []int{9}},
	} {
		list.CreatedAt, list.UpdatedAt = now, now
		require.NoError(t, readLists.Upsert(ctx, list))
	}
	_, err = database.ExecContext(ctx, `INSERT INTO readlist (id, name, summary, ordered, filtered, book_ids, created_at, updated_at)
		VALUES ('rl-legacy', 'B Legacy', '', true, false, $1, $2, $2)`, model.StringSlice{"b-hidden", "b-2", "b-1"}, now)
	require.NoError(t, err)
	// Stale legacy JSON must never override existing canonical relation rows.
	_, err = database.ExecContext(ctx, `UPDATE readlist SET book_ids = $1 WHERE id = 'rl-canonical'`, model.StringSlice{"b-2"})
	require.NoError(t, err)
	collections := NewCollectionRepository(database.DB).(*CollectionRepositoryImpl)
	for _, collection := range []*model.SeriesCollection{
		{ID: "c-hidden", Name: "A Hidden", SeriesIDs: model.StringSlice{"s-hidden"}},
		{ID: "c-mixed", Name: "B Mixed", Ordered: true, SeriesIDs: model.StringSlice{"s-2", "s-hidden", "s-1", "s-blocked", "s-null", "s-mature"}},
		{ID: "c-visible", Name: "C Visible", SeriesIDs: model.StringSlice{"s-1"}},
		{ID: "c-empty", Name: "D Empty", SeriesIDs: model.StringSlice{}},
		{ID: "c-dangling", Name: "E Dangling", SeriesIDs: model.StringSlice{"missing"}},
		{ID: "c-blocked", Name: "F Blocked", SeriesIDs: model.StringSlice{"s-blocked"}},
	} {
		collection.CreatedAt, collection.UpdatedAt = now, now
		require.NoError(t, collections.Upsert(ctx, collection))
	}
	return database, readLists, collections
}

func TestReadListVisibilityRepository_ProjectsBeforePaginationAndUsesCanonicalMembership(t *testing.T) {
	database, repo, _ := setupOrganizationVisibilityFixture(t)
	ctx := context.Background()
	scope := organizationVisibilityScope()
	first, total, err := repo.FindAllVisible(ctx, "", 0, 1, scope, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, first, 1)
	require.Equal(t, "rl-legacy", first[0].ID)
	require.Equal(t, model.StringSlice{"b-2", "b-1"}, first[0].BookIDs)
	require.Equal(t, []int{1, 2}, first[0].BookNumbers)
	require.True(t, first[0].Filtered)
	second, total, err := repo.FindAllVisible(ctx, "", 1, 1, scope, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, second, 1)
	require.Equal(t, "rl-mixed", second[0].ID)
	require.Equal(t, model.StringSlice{"b-1", "b-2", "b-1-second"}, second[0].BookIDs)
	require.Equal(t, []int{2, 16, 31}, second[0].BookNumbers)
	require.True(t, second[0].Filtered)
	for _, id := range []string{"rl-hidden", "rl-canonical", "rl-empty", "rl-dangling"} {
		_, err := repo.FindVisibleByID(ctx, id, scope)
		require.ErrorIs(t, err, model.ErrReadListNotFound, id)
	}
	search, total, err := repo.FindAllVisible(ctx, "Mixed", 0, 10, scope, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, search, 1)
	raw, err := repo.FindByID(ctx, "rl-mixed")
	require.NoError(t, err)
	require.Len(t, raw.BookIDs, 7)
	require.False(t, raw.Filtered)
	var persistedFiltered bool
	require.NoError(t, database.GetContext(ctx, &persistedFiltered, `SELECT filtered FROM readlist WHERE id = 'rl-mixed'`))
	require.False(t, persistedFiltered)
	byBook, err := repo.FindVisibleByBookID(ctx, "b-2", scope)
	require.NoError(t, err)
	require.Len(t, byBook, 2)
	require.Equal(t, "rl-legacy", byBook[0].ID)
	require.Equal(t, "rl-mixed", byBook[1].ID)
	_, err = repo.FindVisibleByBookID(ctx, "b-hidden", scope)
	require.ErrorIs(t, err, model.ErrBookNotFound)
	_, err = repo.FindVisibleByBookID(ctx, "b-blocked", scope)
	require.ErrorIs(t, err, model.ErrBookNotFound)
	_, err = repo.FindVisibleByID(ctx, "rl-mixed", model.EmptySearchContext())
	require.ErrorIs(t, err, model.ErrAuthorizationUnavailable)
}

func TestCollectionVisibilityRepository_ProjectsJSONMembersBeforePagination(t *testing.T) {
	_, _, repo := setupOrganizationVisibilityFixture(t)
	ctx := context.Background()
	scope := organizationVisibilityScope()
	first, total, err := repo.FindAllVisible(ctx, "", 0, 1, scope, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, first, 1)
	require.Equal(t, "c-mixed", first[0].ID)
	require.Equal(t, model.StringSlice{"s-2", "s-1"}, first[0].SeriesIDs)
	require.True(t, first[0].Filtered)
	second, total, err := repo.FindAllVisible(ctx, "", 1, 1, scope, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, second, 1)
	require.Equal(t, "c-visible", second[0].ID)
	require.False(t, second[0].Filtered)
	for _, id := range []string{"c-hidden", "c-blocked", "c-empty", "c-dangling"} {
		_, err := repo.FindVisibleByID(ctx, id, scope)
		require.ErrorIs(t, err, model.ErrCollectionNotFound, id)
	}
	bySeries, err := repo.FindVisibleBySeriesID(ctx, "s-2", scope)
	require.NoError(t, err)
	require.Len(t, bySeries, 1)
	require.Equal(t, model.StringSlice{"s-2", "s-1"}, bySeries[0].SeriesIDs)
	_, err = repo.FindVisibleBySeriesID(ctx, "s-hidden", scope)
	require.ErrorIs(t, err, model.ErrSeriesNotFound)
	_, err = repo.FindVisibleBySeriesID(ctx, "s-blocked", scope)
	require.ErrorIs(t, err, model.ErrSeriesNotFound)
	raw, err := repo.FindByID(ctx, "c-mixed")
	require.NoError(t, err)
	require.Len(t, raw.SeriesIDs, 6)
	require.False(t, raw.Filtered)
	// Existing background reverse lookup also uses the actual JSON representation.
	rawBySeries, err := repo.FindBySeriesID(ctx, "s-2")
	require.NoError(t, err)
	require.Len(t, rawBySeries, 1)
}

func TestReadListCollectionVisibility_SameMemberBelongsAndExplicitEmptyLibraries(t *testing.T) {
	_, readLists, collections := setupOrganizationVisibilityFixture(t)
	ctx := context.Background()
	scope := organizationVisibilityScope()
	rl, total, err := readLists.FindAllVisible(ctx, "", 0, 10, scope, []string{"lib-hidden"})
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, rl)
	cs, total, err := collections.FindAllVisible(ctx, "", 0, 10, scope, []string{"lib-hidden"})
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, cs)
	rl, total, err = readLists.FindAllVisible(ctx, "Mixed", 0, 10, scope, []string{"lib-1"})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, model.StringSlice{"b-1", "b-2", "b-1-second"}, rl[0].BookIDs)
	cs, total, err = collections.FindAllVisible(ctx, "Mixed", 0, 10, scope, []string{"lib-1"})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, model.StringSlice{"s-2", "s-1"}, cs[0].SeriesIDs)
	emptyScope := model.NewSearchContext("reader", model.ContentRestrictions{}, []string{})
	rl, total, err = readLists.FindAllVisible(ctx, "", 0, 10, emptyScope, nil)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, rl)
	cs, total, err = collections.FindAllVisible(ctx, "", 0, 10, emptyScope, nil)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, cs)
	_, err = readLists.FindVisibleByID(ctx, "rl-mixed", emptyScope)
	require.ErrorIs(t, err, model.ErrReadListNotFound)
	_, err = collections.FindVisibleByID(ctx, "c-mixed", emptyScope)
	require.ErrorIs(t, err, model.ErrCollectionNotFound)
}

func TestReadListCollectionVisibility_GenuineEmptyContainers(t *testing.T) {
	_, readLists, collections := setupOrganizationVisibilityFixture(t)
	ctx := context.Background()
	negative := model.NewContentRestrictions(&model.AgeRestriction{Age: 18, Restriction: model.AllowExcludeExclude}, nil, []string{"blocked"})
	for _, test := range []struct {
		name         string
		scope        model.SearchContext
		belongs      []string
		emptyVisible bool
	}{
		{"unrestricted", model.NewSearchContext("reader", model.ContentRestrictions{}, nil), nil, true},
		{"negative only", model.NewSearchContext("reader", negative, nil), nil, true},
		{"positive rules", model.NewSearchContext("reader", organizationVisibilityScope().Restrictions, nil), nil, false},
		{"finite libraries", model.NewSearchContext("reader", model.ContentRestrictions{}, []string{"lib-1"}), nil, false},
		{"empty libraries", model.NewSearchContext("reader", model.ContentRestrictions{}, []string{}), nil, false},
		{"belongs filter", model.NewSearchContext("reader", model.ContentRestrictions{}, nil), []string{"lib-1"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			rl, total, err := readLists.FindAllVisible(ctx, "Empty", 0, 10, test.scope, test.belongs)
			require.NoError(t, err)
			cs, collectionTotal, err := collections.FindAllVisible(ctx, "Empty", 0, 10, test.scope, test.belongs)
			require.NoError(t, err)
			if test.emptyVisible {
				require.EqualValues(t, 1, total)
				require.Len(t, rl, 1)
				require.Empty(t, rl[0].BookIDs)
				require.False(t, rl[0].Filtered)
				require.EqualValues(t, 1, collectionTotal)
				require.Len(t, cs, 1)
				require.Empty(t, cs[0].SeriesIDs)
				require.False(t, cs[0].Filtered)
			} else {
				require.Zero(t, total)
				require.Empty(t, rl)
				require.Zero(t, collectionTotal)
				require.Empty(t, cs)
			}
		})
	}
	unrestricted := model.NewSearchContext("reader", model.ContentRestrictions{}, nil)
	_, err := readLists.FindVisibleByID(ctx, "rl-dangling", unrestricted)
	require.ErrorIs(t, err, model.ErrReadListNotFound)
	_, err = collections.FindVisibleByID(ctx, "c-dangling", unrestricted)
	require.ErrorIs(t, err, model.ErrCollectionNotFound)
}

func TestReadListCollectionVisibility_ServiceMembersAndNavigationMatchProjection(t *testing.T) {
	database, readLists, collections := setupOrganizationVisibilityFixture(t)
	ctx := context.Background()
	scope := organizationVisibilityScope()
	bookRepo := NewBookRepository(database)
	seriesRepo := NewSeriesRepository(database)
	r := service.NewReadListService(readLists, bookRepo, seriesRepo, nil).(service.ReadListVisibilityService)
	books, total, err := r.GetVisibleBooks(ctx, "rl-mixed", 0, 0, scope)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Equal(t, []string{"b-1", "b-2", "b-1-second"}, organizationBookIDs(books))
	next, err := r.GetVisibleNextBook(ctx, "rl-mixed", "b-1", scope)
	require.NoError(t, err)
	require.Equal(t, "b-2", next.ID)
	previous, err := r.GetVisiblePreviousBook(ctx, "rl-mixed", "b-2", scope)
	require.NoError(t, err)
	require.Equal(t, "b-1", previous.ID)
	_, err = r.GetVisibleNextBook(ctx, "rl-mixed", "b-hidden", scope)
	require.ErrorIs(t, err, model.ErrBookNotFound)
	toMark, err := r.GetVisibleBooksToMark(ctx, "rl-mixed", 2, scope)
	require.NoError(t, err)
	require.Equal(t, []string{"b-1", "b-2"}, organizationBookIDs(toMark))
	c := service.NewCollectionService(collections, seriesRepo, nil).(service.CollectionVisibilityService)
	series, total, err := c.GetVisibleSeries(ctx, "c-mixed", 0, 0, scope)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, series, 2)
	require.Equal(t, "s-2", series[0].ID)
	require.Equal(t, "s-1", series[1].ID)
}

func organizationBookIDs(books []*model.Book) []string {
	ids := make([]string, 0, len(books))
	for _, book := range books {
		ids = append(ids, book.ID)
	}
	return ids
}
