package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestLibraryService_AnalyzeUnknownAndOutdatedBooksInSeriesIsolated(t *testing.T) {
	ctx := context.Background()
	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	taskRepo := &recordingTaskRepo{}
	path := filepath.Join(t.TempDir(), "book.cbz")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
	deleted := time.Now()
	books := []*model.Book{
		{ID: "unknown", SeriesID: "target", URL: path},
		{ID: "outdated", SeriesID: "target", URL: path},
		{ID: "no-type", SeriesID: "target", URL: path},
		{ID: "no-pages", SeriesID: "target", URL: path},
		{ID: "ready", SeriesID: "target", URL: path},
		{ID: "error", SeriesID: "target", URL: path},
		{ID: "unsupported", SeriesID: "target", URL: path},
		{ID: "missing", SeriesID: "target", URL: path + ".missing"},
		{ID: "deleted", SeriesID: "target", DeletedDate: &deleted, URL: path},
		{ID: "pending", SeriesID: "target", FileDeleteStatus: model.BookFileDeleteStatusPending, URL: path},
		{ID: "failed", SeriesID: "target", FileDeleteStatus: model.BookFileDeleteStatusFailed, URL: path},
		{ID: "neighbor", SeriesID: "other", URL: path},
		nil,
		{SeriesID: "target"},
	}
	bookRepo.On("FindAllBySeriesID", ctx, "target").Return(books, nil).Once()
	eligibleIDs := []string{"unknown", "outdated", "no-type", "no-pages", "ready", "error", "unsupported", "missing"}
	medias := []*model.Media{
		{BookID: "unknown", Status: model.MediaStatusUnknown},
		{BookID: "outdated", Status: model.MediaStatusOutdated},
		{BookID: "no-type", Status: model.MediaStatusReady, PageCount: 5},
		{BookID: "no-pages", Status: model.MediaStatusReady, MediaType: "application/zip"},
		{BookID: "ready", Status: model.MediaStatusReady, MediaType: "application/zip", PageCount: 5},
		{BookID: "error", Status: model.MediaStatusError},
		{BookID: "unsupported", Status: model.MediaStatusUnsupported},
		{BookID: "missing", Status: model.MediaStatusUnknown},
		{BookID: "neighbor", Status: model.MediaStatusReady},
		{BookID: "deleted", Status: model.MediaStatusReady},
		{BookID: "pending", Status: model.MediaStatusReady},
		{BookID: "failed", Status: model.MediaStatusReady},
		nil,
	}
	mediaRepo.On("FindAllByBookIDs", ctx, eligibleIDs).Return(medias, nil).Once()
	mediaRepo.On("UpsertBatch", ctx, mock.MatchedBy(func(items []*model.Media) bool {
		return len(items) == 2 && items[0].BookID == "no-type" && items[1].BookID == "no-pages" &&
			items[0].Status == model.MediaStatusOutdated && items[1].Status == model.MediaStatusOutdated
	})).Return(nil).Once()
	for _, book := range books[:4] {
		bookRepo.On("FindByID", ctx, book.ID).Return(book, nil).Once()
	}
	bookRepo.On("FindByID", ctx, "missing").Return(books[7], nil).Once()
	svc := &LibraryServiceImpl{bookRepo: bookRepo, mediaRepo: mediaRepo, taskRepo: taskRepo}

	require.NoError(t, svc.AnalyzeUnknownAndOutdatedBooksInSeries(ctx, "target"))
	require.Len(t, taskRepo.createBatches, 1)
	ids := make([]string, 0, len(taskRepo.createBatches[0]))
	for _, task := range taskRepo.createBatches[0] {
		assert.Equal(t, model.TaskTypeAnalyzeBook, task.Type)
		assert.Equal(t, model.TaskStatusPending, task.Status)
		assert.Equal(t, model.TaskPriorityDefaultValue, task.Priority)
		ids = append(ids, task.Data["bookId"].(string))
	}
	assert.ElementsMatch(t, []string{"unknown", "outdated", "no-type", "no-pages"}, ids)
	for _, media := range medias[8:12] {
		assert.Equal(t, model.MediaStatusReady, media.Status)
	}
	bookRepo.AssertNotCalled(t, "FindBySeriesID", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	mediaRepo.AssertNotCalled(t, "FindByLibraryIDAndStatus", mock.Anything, mock.Anything, mock.Anything)
	mediaRepo.AssertNotCalled(t, "FindSuspiciousReadyByLibraryID", mock.Anything, mock.Anything)
	mediaRepo.AssertNotCalled(t, "UpdateStatusByLibraryID", mock.Anything, mock.Anything, mock.Anything)
	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestLibraryService_AnalyzeUnknownAndOutdatedBooksInSeriesErrors(t *testing.T) {
	ctx := context.Background()
	failure := errors.New("repository failure")
	path := filepath.Join(t.TempDir(), "book.cbz")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
	for _, stage := range []string{"books", "media", "repair", "queue"} {
		t.Run(stage, func(t *testing.T) {
			bookRepo := new(MockBookRepository)
			mediaRepo := new(MockMediaRepository)
			taskRepo := &recordingTaskRepo{}
			books := []*model.Book{{ID: "book", SeriesID: "target", URL: path}}
			if stage == "books" {
				bookRepo.On("FindAllBySeriesID", ctx, "target").Return([]*model.Book(nil), failure).Once()
			} else {
				bookRepo.On("FindAllBySeriesID", ctx, "target").Return(books, nil).Once()
				if stage == "media" {
					mediaRepo.On("FindAllByBookIDs", ctx, []string{"book"}).Return([]*model.Media(nil), failure).Once()
				} else {
					status := model.MediaStatusUnknown
					if stage == "repair" {
						status = model.MediaStatusReady
						mediaRepo.On("UpsertBatch", ctx, mock.Anything).Return(failure).Once()
					}
					mediaRepo.On("FindAllByBookIDs", ctx, []string{"book"}).Return([]*model.Media{{BookID: "book", Status: status}}, nil).Once()
					if stage == "queue" {
						bookRepo.On("FindByID", ctx, "book").Return(books[0], nil).Once()
						taskRepo.createBatchFn = func([]*model.Task) error { return failure }
					}
				}
			}
			svc := &LibraryServiceImpl{bookRepo: bookRepo, mediaRepo: mediaRepo, taskRepo: taskRepo}
			require.ErrorIs(t, svc.AnalyzeUnknownAndOutdatedBooksInSeries(ctx, "target"), failure)
			bookRepo.AssertExpectations(t)
			mediaRepo.AssertExpectations(t)
		})
	}
}

func TestLibraryService_AnalyzeUnknownAndOutdatedBooksInSeriesEmpty(t *testing.T) {
	ctx := context.Background()
	deleted := time.Now()
	for _, books := range [][]*model.Book{
		nil,
		{{ID: "deleted", SeriesID: "target", DeletedDate: &deleted}, {ID: "pending", SeriesID: "target", FileDeleteStatus: model.BookFileDeleteStatusPending}},
	} {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		taskRepo := &recordingTaskRepo{}
		bookRepo.On("FindAllBySeriesID", ctx, "target").Return(books, nil).Once()
		svc := &LibraryServiceImpl{bookRepo: bookRepo, mediaRepo: mediaRepo, taskRepo: taskRepo}
		require.NoError(t, svc.AnalyzeUnknownAndOutdatedBooksInSeries(ctx, "target"))
		assert.Empty(t, taskRepo.createBatches)
		mediaRepo.AssertNotCalled(t, "FindAllByBookIDs", mock.Anything, mock.Anything)
		bookRepo.AssertExpectations(t)
	}
}
