package service

import (
	"context"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type scopedReadListTestRepository struct {
	*MockReadListRepository
	projection *model.ReadList
	scope      model.SearchContext
}

func (r *scopedReadListTestRepository) FindVisibleByID(_ context.Context, _ string, scope model.SearchContext) (*model.ReadList, error) {
	r.scope = scope
	return r.projection, nil
}

func (r *scopedReadListTestRepository) FindAllVisible(_ context.Context, _ string, _, _ int, scope model.SearchContext, _ []string) ([]*model.ReadList, int64, error) {
	r.scope = scope
	return []*model.ReadList{r.projection}, 1, nil
}

func (r *scopedReadListTestRepository) FindVisibleByBookID(_ context.Context, _ string, scope model.SearchContext) ([]*model.ReadList, error) {
	r.scope = scope
	return []*model.ReadList{r.projection}, nil
}

func TestReadListVisibilityService_OnlyLoadsVisibleIDsInOriginalOrder(t *testing.T) {
	ctx := context.Background()
	scope := model.NewSearchContext("user", model.ContentRestrictions{}, []string{"allowed"})
	repo := &scopedReadListTestRepository{
		MockReadListRepository: new(MockReadListRepository),
		projection: &model.ReadList{
			ID: "list", BookIDs: model.StringSlice{"c", "a"}, BookNumbers: []int{5, 12}, Filtered: true,
		},
	}
	books := new(MockBookRepository)
	books.On("FindAllByIDs", ctx, []string{"c", "a"}).Return([]*model.Book{{ID: "a"}, {ID: "c"}}, nil).Once()
	s := NewReadListService(repo, books, nil, nil).(ReadListVisibilityService)
	got, total, err := s.GetVisibleBooks(ctx, "list", 0, 0, scope)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, "c", got[0].ID)
	require.Equal(t, "a", got[1].ID)
	require.Equal(t, scope, repo.scope)
	require.Equal(t, []int{5, 12}, repo.projection.BookNumbers)
	repo.AssertNotCalled(t, "FindByID", mock.Anything, mock.Anything)
	books.AssertExpectations(t)
}

func TestReadListVisibilityService_EnrichesBooksWithMetadataAndMedia(t *testing.T) {
	ctx := context.Background()
	scope := model.NewSearchContext("user", model.ContentRestrictions{}, []string{"allowed"})
	repo := &scopedReadListTestRepository{
		MockReadListRepository: new(MockReadListRepository),
		projection: &model.ReadList{
			ID: "list", BookIDs: model.StringSlice{"c", "a"}, BookNumbers: []int{5, 12}, Filtered: true,
		},
	}
	books := new(MockBookRepository)
	books.On("FindAllByIDs", ctx, []string{"c", "a"}).Return([]*model.Book{{ID: "a"}, {ID: "c"}}, nil).Once()
	metadataRepo := new(MockBookMetadataRepository)
	metadataRepo.On("FindAllByBookIDs", ctx, []string{"c", "a"}).Return([]*model.BookMetadata{
		{BookID: "a", Title: "title-a", Number: "3"},
		{BookID: "c", Title: "title-c", Number: "7"},
	}, nil).Once()
	mediaRepo := new(MockMediaRepository)
	mediaRepo.On("FindAllByBookIDs", ctx, []string{"c", "a"}).Return([]*model.Media{
		{BookID: "a", Status: model.MediaStatusReady, PageCount: 10},
		{BookID: "c", Status: model.MediaStatusReady, PageCount: 20},
	}, nil).Once()
	s := NewReadListService(repo, books, nil, nil,
		WithReadListBookMetadataRepository(metadataRepo),
		WithReadListMediaRepository(mediaRepo),
	).(ReadListVisibilityService)

	got, total, err := s.GetVisibleBooks(ctx, "list", 0, 0, scope)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	// Order still follows the read list, and every book carries its metadata/media so
	// the API DTOs expose real titles, numbers and media status instead of fallbacks.
	require.Equal(t, "c", got[0].ID)
	require.Equal(t, "title-c", got[0].Metadata.Title)
	require.Equal(t, "7", got[0].Metadata.Number)
	require.Equal(t, 20, got[0].Media.PageCount)
	require.Equal(t, "a", got[1].ID)
	require.Equal(t, "title-a", got[1].Metadata.Title)
	require.Equal(t, model.MediaStatusReady, got[1].Media.Status)
	metadataRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
	books.AssertExpectations(t)
}

func TestReadListVisibilityService_EnrichmentDegradesWhenReposMissing(t *testing.T) {
	ctx := context.Background()
	scope := model.NewSearchContext("user", model.ContentRestrictions{}, nil)
	repo := &scopedReadListTestRepository{
		MockReadListRepository: new(MockReadListRepository),
		projection:             &model.ReadList{ID: "list", BookIDs: model.StringSlice{"a"}},
	}
	books := new(MockBookRepository)
	books.On("FindAllByIDs", ctx, []string{"a"}).Return([]*model.Book{{ID: "a"}}, nil).Once()
	// No metadata/media repositories wired: the endpoint must still answer.
	s := NewReadListService(repo, books, nil, nil).(ReadListVisibilityService)
	got, _, err := s.GetVisibleBooks(ctx, "list", 0, 0, scope)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Nil(t, got[0].Metadata)
	books.AssertExpectations(t)
}

func TestReadListVisibilityService_NavigationAndProgressUseDenseVisibleSequence(t *testing.T) {
	ctx := context.Background()
	scope := model.NewSearchContext("user", model.ContentRestrictions{}, nil)
	repo := &scopedReadListTestRepository{
		MockReadListRepository: new(MockReadListRepository),
		projection:             &model.ReadList{ID: "list", BookIDs: model.StringSlice{"a", "c", "d"}, BookNumbers: []int{2, 10, 19}},
	}
	books := new(MockBookRepository)
	books.On("FindAllByIDs", ctx, []string{"c"}).Return([]*model.Book{{ID: "c"}}, nil).Once()
	books.On("FindAllByIDs", ctx, []string{"a"}).Return([]*model.Book{{ID: "a"}}, nil).Once()
	books.On("FindAllByIDs", ctx, []string{"a", "c"}).Return([]*model.Book{{ID: "c"}, {ID: "a"}}, nil).Once()
	s := NewReadListService(repo, books, nil, nil).(ReadListVisibilityService)
	next, err := s.GetVisibleNextBook(ctx, "list", "a", scope)
	require.NoError(t, err)
	require.Equal(t, "c", next.ID)
	previous, err := s.GetVisiblePreviousBook(ctx, "list", "c", scope)
	require.NoError(t, err)
	require.Equal(t, "a", previous.ID)
	_, err = s.GetVisibleNextBook(ctx, "list", "hidden", scope)
	require.ErrorIs(t, err, model.ErrBookNotFound)
	_, err = s.GetVisiblePreviousBook(ctx, "list", "a", scope)
	require.ErrorIs(t, err, model.ErrBookNotFound)
	toMark, err := s.GetVisibleBooksToMark(ctx, "list", 2, scope)
	require.NoError(t, err)
	require.Equal(t, "a", toMark[0].ID)
	require.Equal(t, "c", toMark[1].ID)
	toMark, err = s.GetVisibleBooksToMark(ctx, "list", 0, scope)
	require.NoError(t, err)
	require.Empty(t, toMark)
	repo.AssertNotCalled(t, "FindByID", mock.Anything, mock.Anything)
	books.AssertExpectations(t)
}

func TestOrganizationVisibilityService_RejectsMissingScopeOrImplementation(t *testing.T) {
	ctx := context.Background()
	scope := model.NewSearchContext("user", model.ContentRestrictions{}, nil)
	rawReadList := new(MockReadListRepository)
	s := NewReadListService(rawReadList, nil, nil, nil).(ReadListVisibilityService)
	_, err := s.FindVisibleByID(ctx, "list", scope)
	require.ErrorIs(t, err, model.ErrAuthorizationUnavailable)
	_, _, err = s.GetVisibleBooks(ctx, "list", 0, 10, scope)
	require.ErrorIs(t, err, model.ErrAuthorizationUnavailable)
	rawReadList.AssertNotCalled(t, "FindByID", mock.Anything, mock.Anything)
	rawCollection := new(MockCollectionRepository)
	c := NewCollectionService(rawCollection, nil, nil).(CollectionVisibilityService)
	_, err = c.FindVisibleByID(ctx, "collection", scope)
	require.ErrorIs(t, err, model.ErrAuthorizationUnavailable)
	rawCollection.AssertNotCalled(t, "FindByID", mock.Anything, mock.Anything)
	scoped := &scopedReadListTestRepository{MockReadListRepository: new(MockReadListRepository)}
	s = NewReadListService(scoped, nil, nil, nil).(ReadListVisibilityService)
	_, err = s.FindVisibleByID(ctx, "list", model.EmptySearchContext())
	require.ErrorIs(t, err, model.ErrAuthorizationUnavailable)
}

type scopedCollectionTestRepository struct {
	*MockCollectionRepository
	projection *model.SeriesCollection
	scope      model.SearchContext
}

func (r *scopedCollectionTestRepository) FindVisibleByID(_ context.Context, _ string, scope model.SearchContext) (*model.SeriesCollection, error) {
	r.scope = scope
	return r.projection, nil
}

func (r *scopedCollectionTestRepository) FindAllVisible(_ context.Context, _ string, _, _ int, scope model.SearchContext, _ []string) ([]*model.SeriesCollection, int64, error) {
	r.scope = scope
	return []*model.SeriesCollection{r.projection}, 1, nil
}

func (r *scopedCollectionTestRepository) FindVisibleBySeriesID(_ context.Context, _ string, scope model.SearchContext) ([]*model.SeriesCollection, error) {
	r.scope = scope
	return []*model.SeriesCollection{r.projection}, nil
}

func TestCollectionVisibilityService_OnlyLoadsProjectedIDsInOriginalOrder(t *testing.T) {
	ctx := context.Background()
	scope := model.NewSearchContext("user", model.ContentRestrictions{}, []string{"allowed"})
	repo := &scopedCollectionTestRepository{
		MockCollectionRepository: new(MockCollectionRepository),
		projection:               &model.SeriesCollection{ID: "collection", SeriesIDs: model.StringSlice{"s-c", "s-a"}, Filtered: true},
	}
	seriesRepo := new(MockSeriesRepository)
	seriesRepo.On("FindAllByIDs", ctx, []string{"s-c", "s-a"}).Return([]*model.Series{{ID: "s-a"}, {ID: "s-c"}}, nil).Once()
	s := NewCollectionService(repo, seriesRepo, nil).(CollectionVisibilityService)
	series, total, err := s.GetVisibleSeries(ctx, "collection", 0, 0, scope)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, "s-c", series[0].ID)
	require.Equal(t, "s-a", series[1].ID)
	require.Equal(t, scope, repo.scope)
	series, total, err = s.GetVisibleSeries(ctx, "collection", 5, 10, scope)
	require.NoError(t, err)
	require.Empty(t, series)
	require.EqualValues(t, 2, total)
	repo.AssertNotCalled(t, "FindByID", mock.Anything, mock.Anything)
	seriesRepo.AssertExpectations(t)
}

func TestOrganizationVisibilityService_EmptyVisibleContainersDoNotLoadRawMembers(t *testing.T) {
	ctx := context.Background()
	scope := model.NewSearchContext("user", model.ContentRestrictions{}, nil)
	readListRepo := &scopedReadListTestRepository{MockReadListRepository: new(MockReadListRepository), projection: &model.ReadList{ID: "empty"}}
	readList := NewReadListService(readListRepo, nil, nil, nil).(ReadListVisibilityService)
	books, total, err := readList.GetVisibleBooks(ctx, "empty", 0, 0, scope)
	require.NoError(t, err)
	require.Empty(t, books)
	require.Zero(t, total)
	collectionRepo := &scopedCollectionTestRepository{MockCollectionRepository: new(MockCollectionRepository), projection: &model.SeriesCollection{ID: "empty"}}
	collection := NewCollectionService(collectionRepo, nil, nil).(CollectionVisibilityService)
	series, total, err := collection.GetVisibleSeries(ctx, "empty", 0, 0, scope)
	require.NoError(t, err)
	require.Empty(t, series)
	require.Zero(t, total)
}
