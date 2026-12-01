package service

import (
	"context"
	"errors"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/require"
)

type scopedReferentialRepositoryStub struct {
	repository.ReferentialRepository
	repository.ScopedReferentialRepository
	method       string
	ctx          context.Context
	sc           model.SearchContext
	collectionID string
	search       string
	role         string
	page, size   int
	strings      []string
	ratings      []*int
	authors      []model.Author
	total        int64
	err          error
}

func (r *scopedReferentialRepositoryStub) record(method string, ctx context.Context, sc model.SearchContext) {
	r.method, r.ctx, r.sc = method, ctx, sc
}

func (r *scopedReferentialRepositoryStub) FindAllAgeRatingsWithContext(ctx context.Context, sc model.SearchContext) ([]*int, error) {
	r.record("ratings", ctx, sc)
	return r.ratings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllAgeRatingsByCollectionWithContext(ctx context.Context, collectionID string, sc model.SearchContext) ([]*int, error) {
	r.collectionID = collectionID
	r.record("collection ratings", ctx, sc)
	return r.ratings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllGenresWithContext(ctx context.Context, sc model.SearchContext) ([]string, error) {
	r.record("genres", ctx, sc)
	return r.strings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllSeriesAndBookTagsWithContext(ctx context.Context, sc model.SearchContext) ([]string, error) {
	r.record("tags", ctx, sc)
	return r.strings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllBookTagsWithContext(ctx context.Context, sc model.SearchContext) ([]string, error) {
	r.record("book tags", ctx, sc)
	return r.strings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllSeriesTagsWithContext(ctx context.Context, sc model.SearchContext) ([]string, error) {
	r.record("series tags", ctx, sc)
	return r.strings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllLanguagesWithContext(ctx context.Context, sc model.SearchContext) ([]string, error) {
	r.record("languages", ctx, sc)
	return r.strings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllPublishersWithContext(ctx context.Context, sc model.SearchContext) ([]string, error) {
	r.record("publishers", ctx, sc)
	return r.strings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllSharingLabelsWithContext(ctx context.Context, sc model.SearchContext) ([]string, error) {
	r.record("sharing labels", ctx, sc)
	return r.strings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllAuthorNamesWithContext(ctx context.Context, search string, sc model.SearchContext) ([]string, error) {
	r.search = search
	r.record("author names", ctx, sc)
	return r.strings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllAuthorRolesWithContext(ctx context.Context, sc model.SearchContext) ([]string, error) {
	r.record("author roles", ctx, sc)
	return r.strings, r.err
}

func (r *scopedReferentialRepositoryStub) FindAllAuthorsWithContext(ctx context.Context, search, role string, sc model.SearchContext, page, size int) ([]model.Author, int64, error) {
	r.search, r.role, r.page, r.size = search, role, page, size
	r.record("authors", ctx, sc)
	return r.authors, r.total, r.err
}

func TestReferentialService_PreservesRequestContextAndScope(t *testing.T) {
	type key struct{}
	ctx := context.WithValue(context.Background(), key{}, "request")
	sc := model.NewSearchContext("user-1", model.NewContentRestrictions(
		&model.AgeRestriction{Age: 16, Restriction: model.AllowExcludeAllowOnly}, []string{"safe"}, []string{"adult"},
	), []string{"lib-1"})
	lookups := []struct {
		name string
		call func(*ReferentialService) ([]string, error)
	}{
		{"genres", func(s *ReferentialService) ([]string, error) { return s.GetAllGenres(ctx, sc, ReferentialScope{}) }},
		{"tags", func(s *ReferentialService) ([]string, error) { return s.GetAllTags(ctx, sc, ReferentialScope{}) }},
		{"book tags", func(s *ReferentialService) ([]string, error) { return s.GetAllBookTags(ctx, sc, ReferentialScope{}) }},
		{"series tags", func(s *ReferentialService) ([]string, error) { return s.GetAllSeriesTags(ctx, sc) }},
		{"languages", func(s *ReferentialService) ([]string, error) { return s.GetAllLanguages(ctx, sc, ReferentialScope{}) }},
		{"publishers", func(s *ReferentialService) ([]string, error) { return s.GetAllPublishers(ctx, sc, ReferentialScope{}) }},
		{"sharing labels", func(s *ReferentialService) ([]string, error) {
			return s.GetAllSharingLabels(ctx, sc, ReferentialScope{})
		}},
		{"author names", func(s *ReferentialService) ([]string, error) { return s.GetAuthorNames(ctx, sc, "ali") }},
		{"author roles", func(s *ReferentialService) ([]string, error) { return s.GetAuthorRoles(ctx, sc) }},
	}
	for _, lookup := range lookups {
		t.Run(lookup.name, func(t *testing.T) {
			repo := &scopedReferentialRepositoryStub{strings: []string{"visible"}}
			got, err := lookup.call(NewReferentialService(repo))
			require.NoError(t, err)
			require.Equal(t, []string{"visible"}, got)
			require.Equal(t, lookup.name, repo.method)
			require.Same(t, ctx, repo.ctx)
			require.Equal(t, sc, repo.sc)
			if lookup.name == "author names" {
				require.Equal(t, "ali", repo.search)
			}
		})
	}
	for _, collectionID := range []string{"", "collection-1"} {
		t.Run("ratings/"+collectionID, func(t *testing.T) {
			age := 12
			repo := &scopedReferentialRepositoryStub{ratings: []*int{nil, &age}}
			got, err := NewReferentialService(repo).GetAllAgeRatings(ctx, sc, ReferentialScope{CollectionID: collectionID})
			require.NoError(t, err)
			require.Equal(t, []string{"12"}, got)
			require.Same(t, ctx, repo.ctx)
			require.Equal(t, sc, repo.sc)
			require.Equal(t, collectionID, repo.collectionID)
		})
	}
	repo := &scopedReferentialRepositoryStub{authors: []model.Author{{Name: "Alice", Role: "writer"}}, total: 1}
	authors, total, err := NewReferentialService(repo).GetAuthors(ctx, sc, "ali", "writer", ReferentialScope{}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, repo.authors, authors)
	require.Equal(t, int64(1), total)
	require.Same(t, ctx, repo.ctx)
	require.Equal(t, sc, repo.sc)
	require.Equal(t, "ali", repo.search)
	require.Equal(t, "writer", repo.role)
	require.Equal(t, 1, repo.page)
	require.Equal(t, 10, repo.size)
}

func TestReferentialService_PropagatesCancellationAndRepositoryError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, err := range []error{context.Canceled, errors.New("query failed")} {
		repo := &scopedReferentialRepositoryStub{err: err}
		svc := NewReferentialService(repo)
		_, gotErr := svc.GetAllTags(ctx, model.SearchContext{LibraryIDs: []string{}}, ReferentialScope{})
		require.ErrorIs(t, gotErr, err)
		require.Same(t, ctx, repo.ctx)
		_, gotErr = svc.GetAllAgeRatings(ctx, model.SearchContext{}, ReferentialScope{CollectionID: "collection"})
		require.ErrorIs(t, gotErr, err)
		_, _, gotErr = svc.GetAuthors(ctx, model.SearchContext{}, "", "", ReferentialScope{}, 0, 20)
		require.ErrorIs(t, gotErr, err)
	}
}

func TestReferentialService_RequiresScopedRepository(t *testing.T) {
	for _, repo := range []repository.ReferentialRepository{nil, new(MockReferentialRepository)} {
		svc := NewReferentialService(repo)
		_, err := svc.GetAllTags(context.Background(), model.SearchContext{}, ReferentialScope{})
		require.ErrorIs(t, err, model.ErrAuthorizationUnavailable)
		_, err = svc.GetAllAgeRatings(context.Background(), model.SearchContext{}, ReferentialScope{CollectionID: "collection"})
		require.ErrorIs(t, err, model.ErrAuthorizationUnavailable)
		_, _, err = svc.GetAuthors(context.Background(), model.SearchContext{}, "", "", ReferentialScope{}, 0, 20)
		require.ErrorIs(t, err, model.ErrAuthorizationUnavailable)
	}
}
