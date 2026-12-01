package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	archiveinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/scanner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestScannerService_ProcessBatchSkipMetadataUpsertWhenBookUnchanged(t *testing.T) {
	ctx := context.Background()

	bookRepo := new(MockBookRepository)
	bookMetadataRepo := new(MockBookMetadataRepository)
	svc := &ScannerServiceImpl{
		bookRepo:         bookRepo,
		bookMetadataRepo: bookMetadataRepo,
	}

	batch := &seriesProcessBatch{}
	library := &model.Library{}
	modTime := time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC)
	existingBook := &model.Book{
		ID:               "book-1",
		Name:             "Book 1",
		Number:           1,
		FileSize:         100,
		FileLastModified: modTime,
	}
	bookFile := scanner.FileInfo{
		Path:    "/tmp/book-1.cbz",
		Name:    "book-1.cbz",
		Size:    100,
		ModTime: modTime,
	}

	svc.collectExistingSeriesBookForProcess(ctx, batch, library, existingBook, bookFile)
	assert.Empty(t, batch.metadatas)

	err := svc.persistSeriesProcessBatch(ctx, batch)
	assert.NoError(t, err)
	bookRepo.AssertNotCalled(t, "UpsertBatch", mock.Anything, mock.Anything)
	bookMetadataRepo.AssertNotCalled(t, "UpsertBatch", mock.Anything, mock.Anything)
}

func TestScannerService_ProcessBatchUpsertMetadataWhenBookChanged(t *testing.T) {
	ctx := context.Background()

	bookRepo := new(MockBookRepository)
	bookMetadataRepo := new(MockBookMetadataRepository)
	svc := &ScannerServiceImpl{
		bookRepo:         bookRepo,
		bookMetadataRepo: bookMetadataRepo,
	}

	batch := &seriesProcessBatch{}
	library := &model.Library{}
	oldModTime := time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC)
	newModTime := oldModTime.Add(time.Minute)
	existingBook := &model.Book{
		ID:               "book-1",
		Name:             "Book 1",
		Number:           1,
		FileSize:         100,
		FileLastModified: oldModTime,
	}
	bookFile := scanner.FileInfo{
		Path:    "/tmp/book-1.cbz",
		Name:    "book-1.cbz",
		Size:    100,
		ModTime: newModTime,
	}

	svc.collectExistingSeriesBookForProcess(ctx, batch, library, existingBook, bookFile)
	assert.Len(t, batch.metadatas, 1)
	assert.Empty(t, batch.medias)

	bookRepo.On("UpsertBatch", ctx, mock.MatchedBy(func(books []*model.Book) bool {
		return len(books) == 1 &&
			books[0].ID == "book-1" &&
			books[0].FileLastModified.Equal(newModTime)
	})).Return(nil).Once()
	bookMetadataRepo.On("EnsureDefaultsBatch", ctx, mock.MatchedBy(func(metadatas []*model.BookMetadata) bool {
		return len(metadatas) == 1 &&
			metadatas[0].BookID == "book-1"
	})).Return(nil).Once()

	err := svc.persistSeriesProcessBatch(ctx, batch)
	assert.NoError(t, err)
	bookRepo.AssertExpectations(t)
	bookMetadataRepo.AssertExpectations(t)
}

func TestScannerService_ProcessBatchSizeChangeWithSamePageListUpdatesMetadataOnly(t *testing.T) {
	ctx := context.Background()
	bookPath := createScannerServiceArchive(t, map[string][]byte{
		"001.jpg":   []byte("image"),
		"notes.txt": []byte("changed sidecar"),
	})
	info, err := os.Stat(bookPath)
	require.NoError(t, err)

	mediaRepo := new(MockMediaRepository)
	svc := &ScannerServiceImpl{mediaRepo: mediaRepo}
	oldModTime := time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC)
	newModTime := oldModTime.Add(time.Minute)
	existingBook := &model.Book{
		ID:               "book-1",
		Name:             "Book 1",
		Number:           1,
		FileSize:         info.Size() - 1,
		FileLastModified: oldModTime,
		FileHash:         "stale-file-hash",
		FileHashKoreader: "stale-koreader-hash",
	}
	bookFile := scanner.FileInfo{
		Path:    bookPath,
		Name:    filepath.Base(bookPath),
		Size:    info.Size(),
		ModTime: newModTime,
	}
	mediaRepo.On("FindByBookID", ctx, "book-1").Return(&model.Media{
		BookID:    "book-1",
		Status:    model.MediaStatusReady,
		PageCount: 1,
		Pages: model.MediaPages{{
			FileName:  "001.jpg",
			MediaType: string(model.MediaTypeJPEG),
			FileSize:  5,
		}},
	}, nil).Once()

	batch := &seriesProcessBatch{}
	svc.collectExistingSeriesBookForProcess(ctx, batch, &model.Library{}, existingBook, bookFile)

	require.Len(t, batch.toUpdate, 1)
	assert.Equal(t, info.Size(), batch.toUpdate[0].FileSize)
	assert.True(t, batch.toUpdate[0].FileLastModified.Equal(newModTime))
	assert.Empty(t, batch.toUpdate[0].FileHash)
	assert.Empty(t, batch.toUpdate[0].FileHashKoreader)
	assert.Empty(t, batch.medias)
	mediaRepo.AssertExpectations(t)
}

func TestScannerService_ProcessBatchSizeChangeWithPageListChangeMarksOutdated(t *testing.T) {
	ctx := context.Background()
	bookPath := createScannerServiceArchive(t, map[string][]byte{
		"001.jpg": []byte("image"),
		"002.jpg": []byte("image-2"),
	})
	info, err := os.Stat(bookPath)
	require.NoError(t, err)

	mediaRepo := new(MockMediaRepository)
	svc := &ScannerServiceImpl{mediaRepo: mediaRepo}
	oldModTime := time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC)
	existingBook := &model.Book{
		ID:               "book-1",
		Name:             "Book 1",
		Number:           1,
		FileSize:         info.Size() - 1,
		FileLastModified: oldModTime,
		FileHash:         "stale-file-hash",
		FileHashKoreader: "stale-koreader-hash",
	}
	bookFile := scanner.FileInfo{
		Path:    bookPath,
		Name:    filepath.Base(bookPath),
		Size:    info.Size(),
		ModTime: oldModTime.Add(time.Minute),
	}
	mediaRepo.On("FindByBookID", ctx, "book-1").Return(&model.Media{
		BookID:    "book-1",
		Status:    model.MediaStatusReady,
		PageCount: 1,
		Pages: model.MediaPages{{
			FileName:  "001.jpg",
			MediaType: string(model.MediaTypeJPEG),
			FileSize:  5,
		}},
	}, nil).Once()

	batch := &seriesProcessBatch{}
	svc.collectExistingSeriesBookForProcess(ctx, batch, &model.Library{}, existingBook, bookFile)

	require.Len(t, batch.medias, 1)
	assert.Equal(t, model.MediaStatusOutdated, batch.medias[0].Status)
	assert.Equal(t, 2, batch.medias[0].PageCount)
	require.Len(t, batch.medias[0].Pages, 2)
	assert.Equal(t, "002.jpg", batch.medias[0].Pages[1].FileName)
	assert.Empty(t, batch.toUpdate[0].FileHash)
	assert.Empty(t, batch.toUpdate[0].FileHashKoreader)
	mediaRepo.AssertExpectations(t)
}

func TestScannerService_ProcessBatchRestoresDeletedBookWithoutReanalysis(t *testing.T) {
	ctx := context.Background()
	deletedAt := time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC)
	modTime := deletedAt.Add(time.Hour)
	existingBook := &model.Book{
		ID:               "book-1",
		Name:             "Book 1",
		Number:           1,
		FileSize:         100,
		FileLastModified: modTime,
		FileHash:         "existing-file-hash",
		FileHashKoreader: "existing-koreader-hash",
		DeletedDate:      &deletedAt,
	}
	bookFile := scanner.FileInfo{
		Path:    "/tmp/book-1.cbz",
		Name:    "book-1.cbz",
		Size:    100,
		ModTime: modTime,
	}

	svc := &ScannerServiceImpl{}
	batch := &seriesProcessBatch{}
	svc.collectExistingSeriesBookForProcess(ctx, batch, &model.Library{}, existingBook, bookFile)

	require.Len(t, batch.toUpdate, 1)
	assert.Nil(t, batch.toUpdate[0].DeletedDate)
	assert.Equal(t, "existing-file-hash", batch.toUpdate[0].FileHash)
	assert.Equal(t, "existing-koreader-hash", batch.toUpdate[0].FileHashKoreader)
	assert.Empty(t, batch.medias)
}

type scannerLibraryRepoStub struct {
	library *model.Library
}

func (r *scannerLibraryRepoStub) Upsert(ctx context.Context, library *model.Library) error {
	return nil
}

func (r *scannerLibraryRepoStub) Delete(ctx context.Context, id string) error {
	return nil
}

func (r *scannerLibraryRepoStub) FindByID(ctx context.Context, id string) (*model.Library, error) {
	return r.library, nil
}

func (r *scannerLibraryRepoStub) FindByName(ctx context.Context, name string) (*model.Library, error) {
	return nil, model.ErrLibraryNotFound
}

func (r *scannerLibraryRepoStub) FindAll(ctx context.Context) ([]*model.Library, error) {
	return nil, nil
}

func (r *scannerLibraryRepoStub) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Library, error) {
	return nil, nil
}

func (r *scannerLibraryRepoStub) ExistsByName(ctx context.Context, name string) (bool, error) {
	return false, nil
}

func (r *scannerLibraryRepoStub) Count(ctx context.Context) (int64, error) {
	return 0, nil
}

func createScannerServiceArchive(t *testing.T, files map[string][]byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book.cbz")
	require.NoError(t, archiveinfra.CreateZip(path, files))
	return path
}

type recordingScanSessionRepo struct {
	created []*model.ScanSession
	updated []*model.ScanSession
}

func (r *recordingScanSessionRepo) Create(ctx context.Context, session *model.ScanSession) error {
	if session.ID == "" {
		session.ID = "scan-session-1"
	}
	r.created = append(r.created, cloneScanSession(session))
	return nil
}

func (r *recordingScanSessionRepo) Update(ctx context.Context, session *model.ScanSession) error {
	r.updated = append(r.updated, cloneScanSession(session))
	return nil
}

func (r *recordingScanSessionRepo) FindByID(ctx context.Context, id string) (*model.ScanSession, error) {
	for _, session := range r.updated {
		if session.ID == id {
			return cloneScanSession(session), nil
		}
	}
	for _, session := range r.created {
		if session.ID == id {
			return cloneScanSession(session), nil
		}
	}
	return nil, nil
}

func cloneScanSession(session *model.ScanSession) *model.ScanSession {
	if session == nil {
		return nil
	}
	cloned := *session
	return &cloned
}

func (r *scannerLibraryRepoStub) DeleteAll(ctx context.Context) error {
	return nil
}
