package service

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestReadListService_AddBookToReadList(t *testing.T) {
	ctx := context.Background()

	t.Run("creates read list when missing", func(t *testing.T) {
		readListRepo := new(MockReadListRepository)
		book := &model.Book{ID: "book-1", Name: "Book One"}

		readListRepo.On("FindByName", ctx, "Event").Return((*model.ReadList)(nil), model.ErrReadListNotFound).Once()
		readListRepo.On("Upsert", ctx, mock.MatchedBy(func(readList *model.ReadList) bool {
			return readList.ID != "" &&
				readList.Name == "Event" &&
				readList.Ordered &&
				assert.ObjectsAreEqual(model.StringSlice{"book-1"}, readList.BookIDs) &&
				assert.ObjectsAreEqual([]int{2}, readList.BookNumbers) &&
				!readList.CreatedAt.IsZero() &&
				!readList.UpdatedAt.IsZero()
		})).Return(nil).Once()

		service := NewReadListService(readListRepo, nil, nil, nil)
		err := service.AddBookToReadList(ctx, " Event ", book, intPtr(2))
		require.NoError(t, err)
		readListRepo.AssertExpectations(t)
	})

	t.Run("inserts book at requested position for existing read list", func(t *testing.T) {
		readListRepo := new(MockReadListRepository)
		createdAt := time.Now().Add(-time.Hour)
		existing := &model.ReadList{
			ID:          "readlist-1",
			Name:        "Event",
			BookIDs:     model.StringSlice{"book-a", "book-c"},
			BookNumbers: []int{1, 3},
			CreatedAt:   createdAt,
			UpdatedAt:   createdAt,
		}

		readListRepo.On("FindByName", ctx, "Event").Return(existing, nil).Once()
		readListRepo.On("Upsert", ctx, mock.MatchedBy(func(readList *model.ReadList) bool {
			return readList.ID == "readlist-1" &&
				assert.ObjectsAreEqual(model.StringSlice{"book-a", "book-b", "book-c"}, readList.BookIDs) &&
				assert.ObjectsAreEqual([]int{1, 2, 3}, readList.BookNumbers) &&
				readList.UpdatedAt.After(createdAt)
		})).Return(nil).Once()

		service := NewReadListService(readListRepo, nil, nil, nil)
		err := service.AddBookToReadList(ctx, "Event", &model.Book{ID: "book-b"}, intPtr(2))
		require.NoError(t, err)
		readListRepo.AssertExpectations(t)
	})

	t.Run("appends when requested position is occupied", func(t *testing.T) {
		readListRepo := new(MockReadListRepository)
		createdAt := time.Now().Add(-time.Hour)
		existing := &model.ReadList{
			ID:          "readlist-1",
			Name:        "Event",
			BookIDs:     model.StringSlice{"book-a", "book-c"},
			BookNumbers: []int{1, 2},
			CreatedAt:   createdAt,
			UpdatedAt:   createdAt,
		}

		readListRepo.On("FindByName", ctx, "Event").Return(existing, nil).Once()
		readListRepo.On("Upsert", ctx, mock.MatchedBy(func(readList *model.ReadList) bool {
			return readList.ID == "readlist-1" &&
				assert.ObjectsAreEqual(model.StringSlice{"book-a", "book-c", "book-b"}, readList.BookIDs) &&
				assert.ObjectsAreEqual([]int{1, 2, 3}, readList.BookNumbers) &&
				readList.UpdatedAt.After(createdAt)
		})).Return(nil).Once()

		service := NewReadListService(readListRepo, nil, nil, nil)
		err := service.AddBookToReadList(ctx, "Event", &model.Book{ID: "book-b"}, intPtr(2))
		require.NoError(t, err)
		readListRepo.AssertExpectations(t)
	})

	t.Run("skips duplicate book", func(t *testing.T) {
		readListRepo := new(MockReadListRepository)
		existing := &model.ReadList{ID: "readlist-1", Name: "Event", BookIDs: model.StringSlice{"book-1"}}

		readListRepo.On("FindByName", ctx, "Event").Return(existing, nil).Once()

		service := NewReadListService(readListRepo, nil, nil, nil)
		err := service.AddBookToReadList(ctx, "Event", &model.Book{ID: "book-1"}, nil)
		require.NoError(t, err)
		readListRepo.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
		readListRepo.AssertExpectations(t)
	})
}

func TestReadListService_AddAndRemoveBookPreserveReadListNumbers(t *testing.T) {
	ctx := context.Background()

	t.Run("add appends after sparse last number", func(t *testing.T) {
		readListRepo := new(MockReadListRepository)
		bookRepo := new(MockBookRepository)
		existing := &model.ReadList{
			ID:          "readlist-1",
			Name:        "Event",
			BookIDs:     model.StringSlice{"book-a", "book-c"},
			BookNumbers: []int{2, 5},
		}

		readListRepo.On("FindByID", ctx, "readlist-1").Return(existing, nil).Once()
		bookRepo.On("FindByID", ctx, "book-b").Return(&model.Book{ID: "book-b"}, nil).Once()
		readListRepo.On("Upsert", ctx, mock.MatchedBy(func(readList *model.ReadList) bool {
			return assert.ObjectsAreEqual(model.StringSlice{"book-a", "book-c", "book-b"}, readList.BookIDs) &&
				assert.ObjectsAreEqual([]int{2, 5, 6}, readList.BookNumbers)
		})).Return(nil).Once()

		service := NewReadListService(readListRepo, bookRepo, nil, nil)
		require.NoError(t, service.AddBook(ctx, "readlist-1", "book-b"))
		readListRepo.AssertExpectations(t)
		bookRepo.AssertExpectations(t)
	})

	t.Run("remove keeps remaining sparse numbers aligned", func(t *testing.T) {
		readListRepo := new(MockReadListRepository)
		existing := &model.ReadList{
			ID:          "readlist-1",
			Name:        "Event",
			BookIDs:     model.StringSlice{"book-a", "book-b", "book-c"},
			BookNumbers: []int{1, 2, 4},
		}

		readListRepo.On("FindByID", ctx, "readlist-1").Return(existing, nil).Once()
		readListRepo.On("Upsert", ctx, mock.MatchedBy(func(readList *model.ReadList) bool {
			return assert.ObjectsAreEqual(model.StringSlice{"book-a", "book-c"}, readList.BookIDs) &&
				assert.ObjectsAreEqual([]int{1, 4}, readList.BookNumbers)
		})).Return(nil).Once()

		service := NewReadListService(readListRepo, nil, nil, nil)
		require.NoError(t, service.RemoveBook(ctx, "readlist-1", "book-b"))
		readListRepo.AssertExpectations(t)
	})
}

func TestReadListService_GetBooksPreservesReadListOrder(t *testing.T) {
	ctx := context.Background()
	readListRepo := new(MockReadListRepository)
	bookRepo := new(MockBookRepository)
	readList := &model.ReadList{
		ID:      "readlist-1",
		Name:    "Event",
		BookIDs: model.StringSlice{"book-a", "book-b", "book-c"},
	}

	readListRepo.On("FindByID", ctx, "readlist-1").Return(readList, nil).Once()
	bookRepo.On("FindAllByIDs", ctx, []string{"book-a", "book-b", "book-c"}).Return([]*model.Book{
		{ID: "book-c"},
		{ID: "book-a"},
		{ID: "book-b"},
	}, nil).Once()

	service := NewReadListService(readListRepo, bookRepo, nil, nil)
	books, total, err := service.GetBooks(ctx, "readlist-1", 0, 3)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Len(t, books, 3)
	assert.Equal(t, []string{"book-a", "book-b", "book-c"}, []string{books[0].ID, books[1].ID, books[2].ID})
	readListRepo.AssertExpectations(t)
	bookRepo.AssertExpectations(t)
}

func TestReadListService_MatchComicRackRequest(t *testing.T) {
	ctx := context.Background()

	t.Run("returns repository-backed matched candidates", func(t *testing.T) {
		readListRepo := new(MockReadListRepository)
		requestRepo := new(MockReadListRequestRepository)
		request := &model.ComicRackReadListRequest{
			Name: "Events",
			Books: []model.ReadListRequestBook{{
				Series: []string{"Alpha (2)", "Alpha"},
				Number: "001",
			}},
		}
		repositoryMatches := []model.ReadListRequestBookMatches{{
			Request: request.Books[0],
			Matches: []model.ReadListRequestBookMatch{{
				Series: model.ReadListRequestBookMatchSeries{ID: "series-1", Title: "Alpha (2)"},
				Books: []model.ReadListRequestBookMatchBook{{
					ID:     "book-1",
					Number: "1",
					Title:  "Alpha 1",
				}},
			}},
		}}

		readListRepo.On("FindByName", ctx, "Events").Return((*model.ReadList)(nil), model.ErrReadListNotFound).Once()
		requestRepo.On("MatchBookRequests", ctx, request.Books).Return(repositoryMatches, nil).Once()

		service := NewReadListService(readListRepo, nil, nil, nil, WithReadListRequestRepository(requestRepo))
		result, err := service.MatchComicRackRequest(ctx, request)
		require.NoError(t, err)

		require.NotNil(t, result)
		assert.Equal(t, "Events", result.ReadListMatch.Name)
		assert.Empty(t, result.ReadListMatch.ErrorCode)
		require.Len(t, result.Requests, 1)
		assert.Equal(t, []string{"Alpha (2)", "Alpha"}, result.Requests[0].Request.Series)
		assert.Equal(t, "001", result.Requests[0].Request.Number)
		require.Len(t, result.Requests[0].Matches, 1)
		assert.Equal(t, "series-1", result.Requests[0].Matches[0].Series.ID)
		assert.Equal(t, "Alpha (2)", result.Requests[0].Matches[0].Series.Title)
		require.Len(t, result.Requests[0].Matches[0].Books, 1)
		assert.Equal(t, "book-1", result.Requests[0].Matches[0].Books[0].ID)
		assert.Equal(t, "1", result.Requests[0].Matches[0].Books[0].Number)

		readListRepo.AssertExpectations(t)
		requestRepo.AssertExpectations(t)
	})

	t.Run("reports duplicate read list name", func(t *testing.T) {
		readListRepo := new(MockReadListRepository)
		request := &model.ComicRackReadListRequest{
			Name: "Events",
			Books: []model.ReadListRequestBook{{
				Series: []string{"Alpha"},
				Number: "1",
			}},
		}

		readListRepo.On("FindByName", ctx, "Events").Return(&model.ReadList{ID: "readlist-1", Name: "Events"}, nil).Once()

		service := NewReadListService(readListRepo, nil, nil, nil)
		result, err := service.MatchComicRackRequest(ctx, request)
		require.NoError(t, err)

		require.NotNil(t, result)
		assert.Equal(t, "ERR_1009", result.ReadListMatch.ErrorCode)
		require.Len(t, result.Requests, 1)
		assert.Empty(t, result.Requests[0].Matches)

		readListRepo.AssertExpectations(t)
	})
}

func intPtr(v int) *int {
	return &v
}

type MockReadListRequestRepository struct {
	mock.Mock
}

func (m *MockReadListRequestRepository) Upsert(ctx context.Context, request *model.ReadListRequest) error {
	return m.Called(ctx, request).Error(0)
}

func (m *MockReadListRequestRepository) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockReadListRequestRepository) FindByID(ctx context.Context, id string) (*model.ReadListRequest, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ReadListRequest), args.Error(1)
}

func (m *MockReadListRequestRepository) FindAll(ctx context.Context, page, size int) ([]*model.ReadListRequest, int64, error) {
	args := m.Called(ctx, page, size)
	return args.Get(0).([]*model.ReadListRequest), args.Get(1).(int64), args.Error(2)
}

func (m *MockReadListRequestRepository) FindByReadListID(ctx context.Context, readListID string) ([]*model.ReadListRequest, error) {
	args := m.Called(ctx, readListID)
	return args.Get(0).([]*model.ReadListRequest), args.Error(1)
}

func (m *MockReadListRequestRepository) DeleteByReadListID(ctx context.Context, readListID string) error {
	return m.Called(ctx, readListID).Error(0)
}

func (m *MockReadListRequestRepository) MatchBookRequests(ctx context.Context, requests []model.ReadListRequestBook) ([]model.ReadListRequestBookMatches, error) {
	args := m.Called(ctx, requests)
	return args.Get(0).([]model.ReadListRequestBookMatches), args.Error(1)
}

type MockCollectionRepository struct {
	mock.Mock
}

func (m *MockCollectionRepository) Upsert(ctx context.Context, collection *model.SeriesCollection) error {
	return m.Called(ctx, collection).Error(0)
}

func (m *MockCollectionRepository) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockCollectionRepository) FindByID(ctx context.Context, id string) (*model.SeriesCollection, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.SeriesCollection), args.Error(1)
}

func (m *MockCollectionRepository) FindByName(ctx context.Context, name string) (*model.SeriesCollection, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.SeriesCollection), args.Error(1)
}

func (m *MockCollectionRepository) FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	args := m.Called(ctx, page, size, libraryIDs)
	return args.Get(0).([]*model.SeriesCollection), args.Get(1).(int64), args.Error(2)
}

func (m *MockCollectionRepository) FindBySeriesID(ctx context.Context, seriesID string) ([]*model.SeriesCollection, error) {
	args := m.Called(ctx, seriesID)
	return args.Get(0).([]*model.SeriesCollection), args.Error(1)
}

func (m *MockCollectionRepository) Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	args := m.Called(ctx, query, page, size, libraryIDs)
	return args.Get(0).([]*model.SeriesCollection), args.Get(1).(int64), args.Error(2)
}

func (m *MockCollectionRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}
