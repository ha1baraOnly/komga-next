package service

import (
	"context"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/mock"
)

// MockLibraryRepository
type MockLibraryRepository struct {
	mock.Mock
}

func (m *MockLibraryRepository) Upsert(ctx context.Context, library *model.Library) error {
	return m.Called(ctx, library).Error(0)
}

func (m *MockLibraryRepository) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockLibraryRepository) FindByID(ctx context.Context, id string) (*model.Library, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Library), args.Error(1)
}

func (m *MockLibraryRepository) FindByName(ctx context.Context, name string) (*model.Library, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Library), args.Error(1)
}

func (m *MockLibraryRepository) FindAll(ctx context.Context) ([]*model.Library, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*model.Library), args.Error(1)
}

func (m *MockLibraryRepository) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Library, error) {
	args := m.Called(ctx, ids)
	return args.Get(0).([]*model.Library), args.Error(1)
}

func (m *MockLibraryRepository) ExistsByName(ctx context.Context, name string) (bool, error) {
	args := m.Called(ctx, name)
	return args.Bool(0), args.Error(1)
}

func (m *MockLibraryRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockLibraryRepository) DeleteAll(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

// MockBookRepository
type MockBookRepository struct {
	mock.Mock
}

func (m *MockBookRepository) Upsert(ctx context.Context, book *model.Book) error {
	args := m.Called(ctx, book)
	return args.Error(0)
}

func (m *MockBookRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockBookRepository) CountByLibraryID(ctx context.Context, libraryID string) (int64, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockBookRepository) CountBySeriesID(ctx context.Context, seriesID string) (int64, error) {
	args := m.Called(ctx, seriesID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockBookRepository) CountGroupedByLibraryID(ctx context.Context) (map[string]int, error) {
	args := m.Called(ctx)
	return args.Get(0).(map[string]int), args.Error(1)
}

func (m *MockBookRepository) CountGroupedBySeriesID(ctx context.Context) (map[string]int, error) {
	args := m.Called(ctx)
	return args.Get(0).(map[string]int), args.Error(1)
}

func (m *MockBookRepository) Delete(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockBookRepository) DeleteAll(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockBookRepository) DeleteByIDs(ctx context.Context, ids []string) error {
	args := m.Called(ctx, ids)
	return args.Error(0)
}

func (m *MockBookRepository) FindAll(ctx context.Context) ([]*model.Book, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindAllByFileHash(ctx context.Context, fileHash string) ([]*model.Book, error) {
	args := m.Called(ctx, fileHash)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindAllByHashKoreader(ctx context.Context, hashKoreader string) ([]*model.Book, error) {
	args := m.Called(ctx, hashKoreader)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Book, error) {
	args := m.Called(ctx, ids)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindAllByLibraryIDNoPaging(ctx context.Context, libraryID string) ([]*model.Book, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindActiveByLibraryIDNotSeenInScan(ctx context.Context, libraryID string, scanID string) ([]*model.Book, error) {
	args := m.Called(ctx, libraryID, scanID)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindAllBySeriesID(ctx context.Context, seriesID string) ([]*model.Book, error) {
	args := m.Called(ctx, seriesID)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindAllByURLs(ctx context.Context, urls []string) ([]*model.Book, error) {
	args := m.Called(ctx, urls)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindAllIDsByLibraryID(ctx context.Context, libraryID string) ([]string, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockBookRepository) FindAllIDsBySeriesID(ctx context.Context, seriesID string) ([]string, error) {
	args := m.Called(ctx, seriesID)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockBookRepository) GetSeriesBookCounts(ctx context.Context, seriesIDs []string) (map[string]int, error) {
	args := m.Called(ctx, seriesIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]int), args.Error(1)
}

func (m *MockBookRepository) FindAllNotDeletedByLibraryIDAndURLNotIn(ctx context.Context, libraryID string, urls []string) ([]*model.Book, error) {
	args := m.Called(ctx, libraryID, urls)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindAllSoftDeletedByLibraryID(ctx context.Context, libraryID string) ([]*model.Book, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookRepository) HasInFlightFileDeletionBySeriesID(ctx context.Context, seriesID string) (bool, error) {
	args := m.Called(ctx, seriesID)
	return args.Bool(0), args.Error(1)
}

func (m *MockBookRepository) FindIDsForPendingFileDeletion(ctx context.Context) ([]string, error) {
	args := m.Called(ctx)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockBookRepository) FindByFileHash(ctx context.Context, fileHash string) (*model.Book, error) {
	args := m.Called(ctx, fileHash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindByID(ctx context.Context, id string) (*model.Book, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindByLibraryID(ctx context.Context, libraryID string, page, size int) ([]*model.Book, int64, error) {
	args := m.Called(ctx, libraryID, page, size)
	return args.Get(0).([]*model.Book), args.Get(1).(int64), args.Error(2)
}

func (m *MockBookRepository) FindBySeriesID(ctx context.Context, seriesID string, page, size int) ([]*model.Book, int64, error) {
	args := m.Called(ctx, seriesID, page, size)
	return args.Get(0).([]*model.Book), args.Get(1).(int64), args.Error(2)
}

func (m *MockBookRepository) FindByURL(ctx context.Context, url string) (*model.Book, error) {
	args := m.Called(ctx, url)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Book), args.Error(1)
}

func (m *MockBookRepository) FindFirstIDInSeries(ctx context.Context, seriesID string) (string, error) {
	args := m.Called(ctx, seriesID)
	return args.String(0), args.Error(1)
}

func (m *MockBookRepository) FindFirstUnreadIDInSeries(ctx context.Context, seriesID, userID string) (string, error) {
	args := m.Called(ctx, seriesID, userID)
	return args.String(0), args.Error(1)
}

func (m *MockBookRepository) FindLastIDInSeries(ctx context.Context, seriesID string) (string, error) {
	args := m.Called(ctx, seriesID)
	return args.String(0), args.Error(1)
}

func (m *MockBookRepository) GetLibraryID(ctx context.Context, bookID string) (string, error) {
	args := m.Called(ctx, bookID)
	return args.String(0), args.Error(1)
}

func (m *MockBookRepository) GetSeriesID(ctx context.Context, bookID string) (string, error) {
	args := m.Called(ctx, bookID)
	return args.String(0), args.Error(1)
}

func (m *MockBookRepository) Restore(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockBookRepository) Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Book, int64, error) {
	args := m.Called(ctx, query, pageable)
	return args.Get(0).([]*model.Book), args.Get(1).(int64), args.Error(2)
}

func (m *MockBookRepository) SoftDelete(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockBookRepository) SoftDeleteByIDs(ctx context.Context, ids []string) error {
	args := m.Called(ctx, ids)
	return args.Error(0)
}

func (m *MockBookRepository) SoftDeleteBySeriesID(ctx context.Context, seriesID string) error {
	args := m.Called(ctx, seriesID)
	return args.Error(0)
}

func (m *MockBookRepository) MarkFileDeletionRequested(ctx context.Context, id string, requestedAt time.Time) error {
	args := m.Called(ctx, id, requestedAt)
	return args.Error(0)
}

func (m *MockBookRepository) MarkFileDeletionCompleted(ctx context.Context, id string, completedAt time.Time) error {
	args := m.Called(ctx, id, completedAt)
	return args.Error(0)
}

func (m *MockBookRepository) MarkFileDeletionFailed(ctx context.Context, id string, message string) error {
	args := m.Called(ctx, id, message)
	return args.Error(0)
}

func (m *MockBookRepository) SumFileSize(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockBookRepository) UpsertBatch(ctx context.Context, books []*model.Book) error {
	args := m.Called(ctx, books)
	return args.Error(0)
}

func (m *MockBookRepository) UpdateScanNumberingBatch(ctx context.Context, books []*model.Book) error {
	args := m.Called(ctx, books)
	return args.Error(0)
}

func (m *MockBookRepository) MarkSeenByScanID(ctx context.Context, ids []string, scanID string) error {
	args := m.Called(ctx, ids, scanID)
	return args.Error(0)
}

func (m *MockBookRepository) UpsertWithModifiedTime(ctx context.Context, book *model.Book, updateModifiedTime bool) error {
	args := m.Called(ctx, book, updateModifiedTime)
	return args.Error(0)
}

// MockReadListRepository
type MockReadListRepository struct {
	mock.Mock
}

func (m *MockReadListRepository) Upsert(ctx context.Context, readList *model.ReadList) error {
	return m.Called(ctx, readList).Error(0)
}

func (m *MockReadListRepository) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockReadListRepository) FindByID(ctx context.Context, id string) (*model.ReadList, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ReadList), args.Error(1)
}

func (m *MockReadListRepository) FindByName(ctx context.Context, name string) (*model.ReadList, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ReadList), args.Error(1)
}

func (m *MockReadListRepository) FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	args := m.Called(ctx, page, size, libraryIDs)
	return args.Get(0).([]*model.ReadList), args.Get(1).(int64), args.Error(2)
}

func (m *MockReadListRepository) FindByBookID(ctx context.Context, bookID string) ([]*model.ReadList, error) {
	args := m.Called(ctx, bookID)
	return args.Get(0).([]*model.ReadList), args.Error(1)
}

func (m *MockReadListRepository) Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	args := m.Called(ctx, query, page, size, libraryIDs)
	return args.Get(0).([]*model.ReadList), args.Get(1).(int64), args.Error(2)
}

func (m *MockReadListRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

// MockReadProgressRepository
type MockReadProgressRepository struct {
	mock.Mock
}

func (m *MockReadProgressRepository) Upsert(ctx context.Context, progress *model.ReadProgress) error {
	args := m.Called(ctx, progress)
	return args.Error(0)
}

func (m *MockReadProgressRepository) UpsertIfNewer(ctx context.Context, progress *model.ReadProgress) (bool, error) {
	args := m.Called(ctx, progress)
	return args.Bool(0), args.Error(1)
}

func (m *MockReadProgressRepository) Delete(ctx context.Context, bookID, userID string) error {
	args := m.Called(ctx, bookID, userID)
	return args.Error(0)
}

func (m *MockReadProgressRepository) FindByBookIDAndUserID(ctx context.Context, bookID, userID string) (*model.ReadProgress, error) {
	args := m.Called(ctx, bookID, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ReadProgress), args.Error(1)
}

func (m *MockReadProgressRepository) FindByBookIDsAndUserID(ctx context.Context, bookIDs []string, userID string) ([]*model.ReadProgress, error) {
	args := m.Called(ctx, bookIDs, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.ReadProgress), args.Error(1)
}

func (m *MockReadProgressRepository) FindByUserID(ctx context.Context, userID string, page, size int) ([]*model.ReadProgress, int64, error) {
	args := m.Called(ctx, userID, page, size)
	return args.Get(0).([]*model.ReadProgress), args.Get(1).(int64), args.Error(2)
}

func (m *MockReadProgressRepository) FindBySeriesIDAndUserID(ctx context.Context, seriesID, userID string) ([]*model.ReadProgress, error) {
	args := m.Called(ctx, seriesID, userID)
	return args.Get(0).([]*model.ReadProgress), args.Error(1)
}

func (m *MockReadProgressRepository) DeleteByBookID(ctx context.Context, bookID string) error {
	args := m.Called(ctx, bookID)
	return args.Error(0)
}

func (m *MockReadProgressRepository) DeleteByBookIDs(ctx context.Context, bookIDs []string) error {
	args := m.Called(ctx, bookIDs)
	return args.Error(0)
}

func (m *MockReadProgressRepository) DeleteByUserID(ctx context.Context, userID string) error {
	args := m.Called(ctx, userID)
	return args.Error(0)
}

// MockMediaRepository
type MockMediaRepository struct {
	mock.Mock
}

func (m *MockMediaRepository) Upsert(ctx context.Context, media *model.Media) error {
	args := m.Called(ctx, media)
	return args.Error(0)
}

func (m *MockMediaRepository) FindByBookID(ctx context.Context, bookID string) (*model.Media, error) {
	args := m.Called(ctx, bookID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Media), args.Error(1)
}

func (m *MockMediaRepository) Delete(ctx context.Context, bookID string) error {
	args := m.Called(ctx, bookID)
	return args.Error(0)
}

func (m *MockMediaRepository) FindByStatus(ctx context.Context, status model.MediaStatus) ([]*model.Media, error) {
	args := m.Called(ctx, status)
	return args.Get(0).([]*model.Media), args.Error(1)
}

func (m *MockMediaRepository) FindAllByBookIDs(ctx context.Context, bookIDs []string) ([]*model.Media, error) {
	args := m.Called(ctx, bookIDs)
	return args.Get(0).([]*model.Media), args.Error(1)
}

func (m *MockMediaRepository) FindMediaTypesByBookIDs(ctx context.Context, bookIDs []string) (map[string]string, error) {
	args := m.Called(ctx, bookIDs)
	return args.Get(0).(map[string]string), args.Error(1)
}

func (m *MockMediaRepository) DeleteByBookIDs(ctx context.Context, bookIDs []string) error {
	args := m.Called(ctx, bookIDs)
	return args.Error(0)
}

func (m *MockMediaRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockMediaRepository) FindByLibraryIDAndStatus(ctx context.Context, libraryID string, statuses []model.MediaStatus) ([]*model.Media, error) {
	args := m.Called(ctx, libraryID, statuses)
	return args.Get(0).([]*model.Media), args.Error(1)
}

func (m *MockMediaRepository) FindSuspiciousReadyByLibraryID(ctx context.Context, libraryID string) ([]*model.Media, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).([]*model.Media), args.Error(1)
}

func (m *MockMediaRepository) UpdateStatusByLibraryID(ctx context.Context, libraryID string, status model.MediaStatus) error {
	args := m.Called(ctx, libraryID, status)
	return args.Error(0)
}

func (m *MockMediaRepository) UpsertBatch(ctx context.Context, medias []*model.Media) error {
	args := m.Called(ctx, medias)
	return args.Error(0)
}

// MockSeriesRepository
type MockSeriesRepository struct {
	mock.Mock
}

func (m *MockSeriesRepository) FindByID(ctx context.Context, id string) (*model.Series, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) Upsert(ctx context.Context, series *model.Series) error {
	return m.Called(ctx, series).Error(0)
}

func (m *MockSeriesRepository) UpdateWithModifiedTime(ctx context.Context, series *model.Series, updateModifiedTime bool) error {
	return m.Called(ctx, series, updateModifiedTime).Error(0)
}

func (m *MockSeriesRepository) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockSeriesRepository) DeleteByIDs(ctx context.Context, ids []string) error {
	return m.Called(ctx, ids).Error(0)
}

func (m *MockSeriesRepository) DeleteAll(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockSeriesRepository) FindByLibraryID(ctx context.Context, libraryID string, page, size int) ([]*model.Series, int64, error) {
	args := m.Called(ctx, libraryID, page, size)
	return args.Get(0).([]*model.Series), args.Get(1).(int64), args.Error(2)
}

func (m *MockSeriesRepository) FindByURL(ctx context.Context, url string) (*model.Series, error) {
	args := m.Called(ctx, url)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) FindAllByURLs(ctx context.Context, urls []string) ([]*model.Series, error) {
	args := m.Called(ctx, urls)
	return args.Get(0).([]*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) UpdateBatch(ctx context.Context, series []*model.Series) error {
	return m.Called(ctx, series).Error(0)
}

func (m *MockSeriesRepository) FindNotDeletedByLibraryIDAndURL(ctx context.Context, libraryID string, url string) (*model.Series, error) {
	args := m.Called(ctx, libraryID, url)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Series, error) {
	args := m.Called(ctx, ids)
	return args.Get(0).([]*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) FindAll(ctx context.Context) ([]*model.Series, error) {
	args := m.Called(ctx)
	return args.Get(0).([]*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) FindAllByLibraryIDNoPaging(ctx context.Context, libraryID string) ([]*model.Series, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).([]*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) FindAllNotDeletedByLibraryIDAndURLNotIn(ctx context.Context, libraryID string, urls []string) ([]*model.Series, error) {
	args := m.Called(ctx, libraryID, urls)
	return args.Get(0).([]*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) FindAllByTitleContaining(ctx context.Context, title string) ([]*model.Series, error) {
	args := m.Called(ctx, title)
	return args.Get(0).([]*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) GetLibraryID(ctx context.Context, seriesID string) (string, error) {
	args := m.Called(ctx, seriesID)
	return args.String(0), args.Error(1)
}

func (m *MockSeriesRepository) FindAllIDsByLibraryID(ctx context.Context, libraryID string) ([]string, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockSeriesRepository) Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Series, int64, error) {
	args := m.Called(ctx, query, pageable)
	return args.Get(0).([]*model.Series), args.Get(1).(int64), args.Error(2)
}

func (m *MockSeriesRepository) CountByLibraryID(ctx context.Context, libraryID string) (int64, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockSeriesRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockSeriesRepository) CountGroupedByLibraryID(ctx context.Context) (map[string]int, error) {
	args := m.Called(ctx)
	return args.Get(0).(map[string]int), args.Error(1)
}

func (m *MockSeriesRepository) SoftDelete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockSeriesRepository) Restore(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockSeriesRepository) FindAllSoftDeletedByLibraryID(ctx context.Context, libraryID string) ([]*model.Series, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).([]*model.Series), args.Error(1)
}

func (m *MockSeriesRepository) SyncBookCount(ctx context.Context, seriesID string) error {
	return m.Called(ctx, seriesID).Error(0)
}

// MockSeriesMetadataRepository
type MockSeriesMetadataRepository struct {
	mock.Mock
}

func (m *MockSeriesMetadataRepository) Upsert(ctx context.Context, metadata *model.SeriesMetadata) error {
	return m.Called(ctx, metadata).Error(0)
}

func (m *MockSeriesMetadataRepository) FindBySeriesID(ctx context.Context, seriesID string) (*model.SeriesMetadata, error) {
	args := m.Called(ctx, seriesID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.SeriesMetadata), args.Error(1)
}

func (m *MockSeriesMetadataRepository) FindBySeriesIDs(ctx context.Context, seriesIDs []string) ([]*model.SeriesMetadata, error) {
	args := m.Called(ctx, seriesIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.SeriesMetadata), args.Error(1)
}

func (m *MockSeriesMetadataRepository) Delete(ctx context.Context, seriesID string) error {
	return m.Called(ctx, seriesID).Error(0)
}

func (m *MockSeriesMetadataRepository) DeleteBySeriesIDs(ctx context.Context, seriesIDs []string) error {
	return m.Called(ctx, seriesIDs).Error(0)
}

func (m *MockSeriesMetadataRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

// MockBookMetadataRepository
type MockBookMetadataRepository struct {
	mock.Mock
}

func (m *MockBookMetadataRepository) FindAllByBookIDs(ctx context.Context, bookIDs []string) ([]*model.BookMetadata, error) {
	args := m.Called(ctx, bookIDs)
	return args.Get(0).([]*model.BookMetadata), args.Error(1)
}
func (m *MockBookMetadataRepository) Upsert(ctx context.Context, metadata *model.BookMetadata) error {
	return m.Called(ctx, metadata).Error(0)
}
func (m *MockBookMetadataRepository) UpsertBatch(ctx context.Context, metadatas []*model.BookMetadata) error {
	return m.Called(ctx, metadatas).Error(0)
}

func (m *MockBookMetadataRepository) EnsureDefaults(ctx context.Context, metadata *model.BookMetadata) error {
	return m.Called(ctx, metadata).Error(0)
}

func (m *MockBookMetadataRepository) EnsureDefaultsBatch(ctx context.Context, metadatas []*model.BookMetadata) error {
	return m.Called(ctx, metadatas).Error(0)
}

func (m *MockBookMetadataRepository) UpdateAutoNumberingBatch(ctx context.Context, metadatas []*model.BookMetadata) error {
	return m.Called(ctx, metadatas).Error(0)
}

func (m *MockBookMetadataRepository) FindByBookID(ctx context.Context, bookID string) (*model.BookMetadata, error) {
	args := m.Called(ctx, bookID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.BookMetadata), args.Error(1)
}

func (m *MockBookMetadataRepository) Delete(ctx context.Context, bookID string) error {
	return m.Called(ctx, bookID).Error(0)
}
func (m *MockBookMetadataRepository) DeleteByBookIDs(ctx context.Context, bookIDs []string) error {
	return m.Called(ctx, bookIDs).Error(0)
}
func (m *MockBookMetadataRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

// MockBookMetadataAggregationRepository
type MockBookMetadataAggregationRepository struct {
	mock.Mock
}

func (m *MockBookMetadataAggregationRepository) Upsert(ctx context.Context, aggregation *model.BookMetadataAggregation) error {
	return m.Called(ctx, aggregation).Error(0)
}
func (m *MockBookMetadataAggregationRepository) FindBySeriesID(ctx context.Context, seriesID string) (*model.BookMetadataAggregation, error) {
	args := m.Called(ctx, seriesID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.BookMetadataAggregation), args.Error(1)
}
func (m *MockBookMetadataAggregationRepository) FindBySeriesIDs(ctx context.Context, seriesIDs []string) ([]*model.BookMetadataAggregation, error) {
	args := m.Called(ctx, seriesIDs)
	return args.Get(0).([]*model.BookMetadataAggregation), args.Error(1)
}
func (m *MockBookMetadataAggregationRepository) Delete(ctx context.Context, seriesID string) error {
	return m.Called(ctx, seriesID).Error(0)
}
func (m *MockBookMetadataAggregationRepository) DeleteBySeriesIDs(ctx context.Context, seriesIDs []string) error {
	return m.Called(ctx, seriesIDs).Error(0)
}
func (m *MockBookMetadataAggregationRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

// MockReferentialRepository
type MockReferentialRepository struct {
	mock.Mock
}

func (m *MockReferentialRepository) FindAllAuthors(ctx context.Context, search string, role string, libraryIDs []string, page, size int) ([]model.Author, int64, error) {
	args := m.Called(ctx, search, role, libraryIDs, page, size)
	return args.Get(0).([]model.Author), args.Get(1).(int64), args.Error(2)
}

func (m *MockReferentialRepository) FindAllAuthorsByLibrary(ctx context.Context, search string, libraryID string, libraryIDs []string) ([]model.Author, error) {
	args := m.Called(ctx, search, libraryID, libraryIDs)
	return args.Get(0).([]model.Author), args.Error(1)
}

func (m *MockReferentialRepository) FindAllAuthorsByCollection(ctx context.Context, search string, collectionID string, libraryIDs []string) ([]model.Author, error) {
	args := m.Called(ctx, search, collectionID, libraryIDs)
	return args.Get(0).([]model.Author), args.Error(1)
}

func (m *MockReferentialRepository) FindAllAuthorsBySeries(ctx context.Context, search string, seriesID string, libraryIDs []string) ([]model.Author, error) {
	args := m.Called(ctx, search, seriesID, libraryIDs)
	return args.Get(0).([]model.Author), args.Error(1)
}

func (m *MockReferentialRepository) FindAllAuthorsByReadList(ctx context.Context, search string, role string, readListID string, libraryIDs []string, page, size int) ([]model.Author, int64, error) {
	args := m.Called(ctx, search, role, readListID, libraryIDs, page, size)
	return args.Get(0).([]model.Author), args.Get(1).(int64), args.Error(2)
}

func (m *MockReferentialRepository) FindAllAuthorNames(ctx context.Context, search string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, search, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllAuthorRoles(ctx context.Context, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllGenres(ctx context.Context, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllGenresByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, targetLibraryIDs, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllGenresByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, collectionID, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSeriesAndBookTags(ctx context.Context, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSeriesAndBookTagsByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, targetLibraryIDs, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSeriesAndBookTagsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, collectionID, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSeriesTags(ctx context.Context, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSeriesTagsByLibrary(ctx context.Context, libraryID string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, libraryID, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSeriesTagsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, collectionID, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllBookTags(ctx context.Context, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllBookTagsBySeries(ctx context.Context, seriesID string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, seriesID, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllBookTagsByReadList(ctx context.Context, readListID string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, readListID, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllLanguages(ctx context.Context, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllLanguagesByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, targetLibraryIDs, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllLanguagesByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, collectionID, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllPublishers(ctx context.Context, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllPublishersPaged(ctx context.Context, libraryIDs []string, page, size int) ([]string, int64, error) {
	args := m.Called(ctx, libraryIDs, page, size)
	return args.Get(0).([]string), args.Get(1).(int64), args.Error(2)
}

func (m *MockReferentialRepository) FindAllPublishersByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, targetLibraryIDs, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllPublishersByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, collectionID, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllAgeRatings(ctx context.Context, libraryIDs []string) ([]*int, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]*int), args.Error(1)
}

func (m *MockReferentialRepository) FindAllAgeRatingsByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]*int, error) {
	args := m.Called(ctx, targetLibraryIDs, libraryIDs)
	return args.Get(0).([]*int), args.Error(1)
}

func (m *MockReferentialRepository) FindAllAgeRatingsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]*int, error) {
	args := m.Called(ctx, collectionID, libraryIDs)
	return args.Get(0).([]*int), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSharingLabels(ctx context.Context, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSharingLabelsByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, targetLibraryIDs, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSharingLabelsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	args := m.Called(ctx, collectionID, libraryIDs)
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSeriesReleaseDates(ctx context.Context, libraryIDs []string) ([]time.Time, error) {
	args := m.Called(ctx, libraryIDs)
	return args.Get(0).([]time.Time), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSeriesReleaseDatesByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]time.Time, error) {
	args := m.Called(ctx, targetLibraryIDs, libraryIDs)
	return args.Get(0).([]time.Time), args.Error(1)
}

func (m *MockReferentialRepository) FindAllSeriesReleaseDatesByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]time.Time, error) {
	args := m.Called(ctx, collectionID, libraryIDs)
	return args.Get(0).([]time.Time), args.Error(1)
}
