package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type seriesBookServiceStub struct {
	BookService
	deleteFilesBySeriesIDs []string
	deleteFilesBySeriesErr error
}

func (s *seriesBookServiceStub) DeleteFilesBySeriesID(ctx context.Context, seriesID string) error {
	s.deleteFilesBySeriesIDs = append(s.deleteFilesBySeriesIDs, seriesID)
	return s.deleteFilesBySeriesErr
}

type thumbnailSeriesRepoStub struct {
	repository.ThumbnailSeriesRepository
	findFn func(ctx context.Context, seriesID string) ([]*model.ThumbnailSeries, error)
}

func (s *thumbnailSeriesRepoStub) FindBySeriesID(ctx context.Context, seriesID string) ([]*model.ThumbnailSeries, error) {
	if s.findFn != nil {
		return s.findFn(ctx, seriesID)
	}
	return nil, nil
}

func TestBookService_DeleteBookFiles_FileOps(t *testing.T) {
	ctx := context.Background()

	t.Run("book missing is treated as no-op", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		bookRepo.On("FindByID", ctx, "missing").Return(nil, nil).Once()

		svc := &BookServiceImpl{bookRepo: bookRepo}
		require.NoError(t, svc.DeleteBookFiles(ctx, "missing"))
		bookRepo.AssertExpectations(t)
	})

	t.Run("unsafe path returns error", func(t *testing.T) {
		root := t.TempDir()
		outsideDir := t.TempDir()
		outsideFile := filepath.Join(outsideDir, "book.cbz")
		require.NoError(t, os.WriteFile(outsideFile, []byte("x"), 0o644))

		bookRepo := new(MockBookRepository)
		bookRepo.On("FindByID", ctx, "book-unsafe").Return(&model.Book{
			ID:        "book-unsafe",
			LibraryID: "lib-1",
			URL:       outsideFile,
		}, nil).Once()

		svc := &BookServiceImpl{
			bookRepo: bookRepo,
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
		}

		err := svc.DeleteBookFiles(ctx, "book-unsafe")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "validate delete path")
		bookRepo.AssertExpectations(t)
	})

	t.Run("deletes existing file and tolerates not-exist", func(t *testing.T) {
		root := t.TempDir()
		existingFile := filepath.Join(root, "series", "book.cbz")
		require.NoError(t, os.MkdirAll(filepath.Dir(existingFile), 0o755))
		require.NoError(t, os.WriteFile(existingFile, []byte("x"), 0o644))

		missingFile := filepath.Join(root, "series", "missing.cbz")
		bookRepo := new(MockBookRepository)
		bookRepo.On("FindByID", ctx, "book-ok").Return(&model.Book{
			ID:        "book-ok",
			LibraryID: "lib-1",
			URL:       existingFile,
		}, nil).Once()
		bookRepo.On("FindByID", ctx, "book-missing-file").Return(&model.Book{
			ID:        "book-missing-file",
			LibraryID: "lib-1",
			URL:       missingFile,
		}, nil).Once()

		svc := &BookServiceImpl{
			bookRepo: bookRepo,
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
		}

		require.NoError(t, svc.DeleteBookFiles(ctx, "book-ok"))
		_, statErr := os.Stat(existingFile)
		assert.True(t, os.IsNotExist(statErr))

		require.NoError(t, svc.DeleteBookFiles(ctx, "book-missing-file"))
		bookRepo.AssertExpectations(t)
	})

	t.Run("cancellation during path resolution preserves file", func(t *testing.T) {
		root := t.TempDir()
		path := filepath.Join(root, "book.cbz")
		require.NoError(t, os.WriteFile(path, []byte("keep"), 0o644))
		cancelCtx, cancel := context.WithCancel(context.Background())
		defer cancel()
		bookRepo := new(MockBookRepository)
		bookRepo.On("FindByID", cancelCtx, "book-cancel").Return(&model.Book{ID: "book-cancel", LibraryID: "lib-1", URL: path}, nil).Once()
		svc := &BookServiceImpl{bookRepo: bookRepo, libraryRepo: &coverageLibraryRepo{findByIDFn: func(context.Context, string) (*model.Library, error) {
			cancel()
			return &model.Library{ID: "lib-1", Root: root}, nil
		}}}
		require.ErrorIs(t, svc.DeleteBookFiles(cancelCtx, "book-cancel"), context.Canceled)
		bytes, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, []byte("keep"), bytes)
	})
}

func TestBookService_RequestFileDeletion_PersistsStateAndCreatesTask(t *testing.T) {
	ctx := context.Background()

	bookRepo := new(MockBookRepository)
	bookRepo.On("FindByID", ctx, "book-1").Return(&model.Book{
		ID:        "book-1",
		SeriesID:  "series-1",
		LibraryID: "lib-1",
		Name:      "Book 1",
	}, nil).Once()
	bookRepo.On("MarkFileDeletionRequested", ctx, "book-1", mock.MatchedBy(func(v time.Time) bool {
		return !v.IsZero()
	})).Return(nil).Once()

	taskRepo := &recordingTaskRepo{}
	svc := &BookServiceImpl{bookRepo: bookRepo, taskRepo: taskRepo}

	require.NoError(t, svc.RequestFileDeletion(ctx, "book-1"))
	require.Len(t, taskRepo.created, 1)

	task := taskRepo.created[0]
	assert.Equal(t, model.TaskTypeDeleteBook, task.Type)
	assert.Equal(t, model.TaskStatusPending, task.Status)
	assert.Equal(t, model.TaskPriorityHighValue, task.Priority)
	assert.Equal(t, deleteBookTaskUniqueID("book-1"), task.UniqueID)
	assert.Equal(t, "book-1", task.Data["bookId"])
	bookRepo.AssertExpectations(t)
}

func TestBookService_RequeuePendingFileDeletions_SkipsActiveTasks(t *testing.T) {
	ctx := context.Background()

	bookRepo := new(MockBookRepository)
	bookRepo.On("FindIDsForPendingFileDeletion", ctx).Return([]string{"book-1", "book-2"}, nil).Once()
	taskRepo := &recordingTaskRepo{
		findByStatusFn: func(status model.TaskStatus) ([]*model.Task, error) {
			if status == model.TaskStatusPending {
				return []*model.Task{{
					Type:     model.TaskTypeDeleteBook,
					UniqueID: deleteBookTaskUniqueID("book-1"),
					Status:   model.TaskStatusPending,
				}}, nil
			}
			return nil, nil
		},
	}
	svc := &BookServiceImpl{bookRepo: bookRepo, taskRepo: taskRepo}

	created, err := svc.RequeuePendingFileDeletions(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, created)
	require.Len(t, taskRepo.created, 1)
	assert.Equal(t, "book-2", taskRepo.created[0].Data["bookId"])
	assert.Equal(t, deleteBookTaskUniqueID("book-2"), taskRepo.created[0].UniqueID)
	bookRepo.AssertExpectations(t)
}

func TestBookService_DeleteBookFiles_UpdatesPhysicalDeleteState(t *testing.T) {
	ctx := context.Background()

	t.Run("success marks completed", func(t *testing.T) {
		root := t.TempDir()
		existingFile := filepath.Join(root, "series", "book.cbz")
		require.NoError(t, os.MkdirAll(filepath.Dir(existingFile), 0o755))
		require.NoError(t, os.WriteFile(existingFile, []byte("x"), 0o644))

		deletedAt := time.Now().UTC()
		bookRepo := new(MockBookRepository)
		bookRepo.On("FindByID", ctx, "book-ok").Return(&model.Book{
			ID:               "book-ok",
			LibraryID:        "lib-1",
			URL:              existingFile,
			DeletedDate:      &deletedAt,
			FileDeleteStatus: model.BookFileDeleteStatusPending,
		}, nil).Once()
		bookRepo.On("MarkFileDeletionCompleted", ctx, "book-ok", mock.MatchedBy(func(v time.Time) bool {
			return !v.IsZero()
		})).Return(nil).Once()

		svc := &BookServiceImpl{
			bookRepo: bookRepo,
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
		}

		require.NoError(t, svc.DeleteBookFiles(ctx, "book-ok"))
		_, err := os.Stat(existingFile)
		assert.True(t, os.IsNotExist(err))
		bookRepo.AssertExpectations(t)
	})

	t.Run("remove failure marks failed and returns error", func(t *testing.T) {
		root := t.TempDir()
		bookDir := filepath.Join(root, "series", "book-dir")
		require.NoError(t, os.MkdirAll(bookDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(bookDir, "child.txt"), []byte("x"), 0o644))

		deletedAt := time.Now().UTC()
		bookRepo := new(MockBookRepository)
		bookRepo.On("FindByID", ctx, "book-fail").Return(&model.Book{
			ID:               "book-fail",
			LibraryID:        "lib-1",
			URL:              bookDir,
			DeletedDate:      &deletedAt,
			FileDeleteStatus: model.BookFileDeleteStatusPending,
		}, nil).Once()
		bookRepo.On("MarkFileDeletionFailed", ctx, "book-fail", mock.MatchedBy(func(message string) bool {
			return strings.Contains(message, "book-dir")
		})).Return(nil).Once()

		svc := &BookServiceImpl{
			bookRepo: bookRepo,
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
		}

		err := svc.DeleteBookFiles(ctx, "book-fail")
		require.Error(t, err)
		bookRepo.AssertExpectations(t)
	})
}

func TestBookService_DeleteBookFiles_ErrorBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("find by id error is returned", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		bookRepo.On("FindByID", ctx, "book-err").Return(nil, errors.New("db down")).Once()
		svc := &BookServiceImpl{bookRepo: bookRepo}

		err := svc.DeleteBookFiles(ctx, "book-err")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db down")
		bookRepo.AssertExpectations(t)
	})

	t.Run("remove non-empty directory returns error", func(t *testing.T) {
		root := t.TempDir()
		bookDir := filepath.Join(root, "series", "book-dir")
		require.NoError(t, os.MkdirAll(bookDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(bookDir, "child.txt"), []byte("x"), 0o644))

		bookRepo := new(MockBookRepository)
		bookRepo.On("FindByID", ctx, "book-dir").Return(&model.Book{
			ID:        "book-dir",
			LibraryID: "lib-1",
			URL:       bookDir,
		}, nil).Once()

		svc := &BookServiceImpl{
			bookRepo: bookRepo,
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
		}

		err := svc.DeleteBookFiles(ctx, "book-dir")
		require.Error(t, err)
		_, err = os.Stat(bookDir)
		require.NoError(t, err)
		bookRepo.AssertExpectations(t)
	})

	t.Run("resolve safe delete path validation branches", func(t *testing.T) {
		svc := &BookServiceImpl{}

		_, err := svc.resolveSafeDeletePathForBook(ctx, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "book is nil")

		_, err = svc.resolveSafeDeletePathForBook(ctx, &model.Book{ID: "b1"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "library repository not available")

		svc.libraryRepo = &coverageLibraryRepo{}
		_, err = svc.resolveSafeDeletePathForBook(ctx, &model.Book{ID: "b1", LibraryID: ""})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "empty library ID")

		svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return nil, errors.New("lookup failed")
		}}
		_, err = svc.resolveSafeDeletePathForBook(ctx, &model.Book{ID: "b1", LibraryID: "lib-1"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "load library")

		svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return nil, nil
		}}
		_, err = svc.resolveSafeDeletePathForBook(ctx, &model.Book{ID: "b1", LibraryID: "lib-1"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")

		svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: id, Root: "file://bad-root"}, nil
		}}
		_, err = svc.resolveSafeDeletePathForBook(ctx, &model.Book{ID: "b1", LibraryID: "lib-1"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "normalize library root")

		svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: id, Root: "   "}, nil
		}}
		_, err = svc.resolveSafeDeletePathForBook(ctx, &model.Book{ID: "b1", LibraryID: "lib-1"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "root is empty")
	})
}

func TestSeriesService_DeleteFiles_FileOps(t *testing.T) {
	ctx := context.Background()

	t.Run("delete files removes sidecar and empty series folder", func(t *testing.T) {
		root := t.TempDir()
		seriesDir := filepath.Join(root, "Series-1")
		require.NoError(t, os.MkdirAll(seriesDir, 0o755))
		sidecar := filepath.Join(seriesDir, "cover.jpg")
		require.NoError(t, os.WriteFile(sidecar, []byte("img"), 0o644))

		seriesRepo := new(MockSeriesRepository)
		series := &model.Series{ID: "series-1", LibraryID: "lib-1", URL: seriesDir}
		seriesRepo.On("FindByID", ctx, "series-1").Return(series, nil).Once()
		seriesRepo.On("SoftDelete", ctx, "series-1").Return(nil).Once()

		bookSvc := &seriesBookServiceStub{}
		svc := &SeriesServiceImpl{
			seriesRepo: seriesRepo,
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
			thumbnailSeriesRepo: &thumbnailSeriesRepoStub{findFn: func(ctx context.Context, seriesID string) ([]*model.ThumbnailSeries, error) {
				return []*model.ThumbnailSeries{{
					SeriesID: seriesID,
					Type:     model.ThumbnailSeriesTypeSidecar,
					URL:      ptrString(sidecar),
				}}, nil
			}},
			bookService: bookSvc,
		}

		require.NoError(t, svc.DeleteFiles(ctx, "series-1"))
		assert.Equal(t, []string{"series-1"}, bookSvc.deleteFilesBySeriesIDs)

		_, sidecarErr := os.Stat(sidecar)
		assert.True(t, os.IsNotExist(sidecarErr))
		_, dirErr := os.Stat(seriesDir)
		assert.True(t, os.IsNotExist(dirErr))

		seriesRepo.AssertExpectations(t)
	})

	t.Run("book file deletion failure does not stop soft delete", func(t *testing.T) {
		root := t.TempDir()
		seriesDir := filepath.Join(root, "Series-2")
		require.NoError(t, os.MkdirAll(seriesDir, 0o755))

		seriesRepo := new(MockSeriesRepository)
		series := &model.Series{ID: "series-2", LibraryID: "lib-1", URL: seriesDir}
		seriesRepo.On("FindByID", ctx, "series-2").Return(series, nil).Once()
		seriesRepo.On("SoftDelete", ctx, "series-2").Return(nil).Once()

		svc := &SeriesServiceImpl{
			seriesRepo: seriesRepo,
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
			bookService: &seriesBookServiceStub{deleteFilesBySeriesErr: errors.New("delete failed")},
		}

		require.NoError(t, svc.DeleteFiles(ctx, "series-2"))
		seriesRepo.AssertExpectations(t)
	})

	t.Run("unsafe sidecar path blocks delete", func(t *testing.T) {
		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), "cover.jpg")
		require.NoError(t, os.WriteFile(outside, []byte("img"), 0o644))
		seriesDir := filepath.Join(root, "Series-3")
		require.NoError(t, os.MkdirAll(seriesDir, 0o755))

		seriesRepo := new(MockSeriesRepository)
		series := &model.Series{ID: "series-3", LibraryID: "lib-1", URL: seriesDir}
		seriesRepo.On("FindByID", ctx, "series-3").Return(series, nil).Once()

		svc := &SeriesServiceImpl{
			seriesRepo: seriesRepo,
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
			thumbnailSeriesRepo: &thumbnailSeriesRepoStub{findFn: func(ctx context.Context, seriesID string) ([]*model.ThumbnailSeries, error) {
				return []*model.ThumbnailSeries{{
					SeriesID: seriesID,
					Type:     model.ThumbnailSeriesTypeSidecar,
					URL:      ptrString(outside),
				}}, nil
			}},
			bookService: &seriesBookServiceStub{},
		}

		err := svc.DeleteFiles(ctx, "series-3")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsafe sidecar delete path")
		seriesRepo.AssertExpectations(t)
	})
}

func TestSeriesService_DeleteFiles_ErrorBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("delete files returns error when load series fails", func(t *testing.T) {
		seriesRepo := new(MockSeriesRepository)
		seriesRepo.On("FindByID", ctx, "series-err").Return(nil, errors.New("repo failed")).Once()
		svc := &SeriesServiceImpl{seriesRepo: seriesRepo, bookService: &seriesBookServiceStub{}}

		err := svc.DeleteFiles(ctx, "series-err")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "repo failed")
		seriesRepo.AssertExpectations(t)
	})

	t.Run("delete files returns error when library id is empty", func(t *testing.T) {
		seriesRepo := new(MockSeriesRepository)
		seriesRepo.On("FindByID", ctx, "series-empty-lib").Return(&model.Series{ID: "series-empty-lib"}, nil).Once()
		svc := &SeriesServiceImpl{
			seriesRepo:          seriesRepo,
			libraryRepo:         &coverageLibraryRepo{},
			bookService:         &seriesBookServiceStub{},
			thumbnailSeriesRepo: &thumbnailSeriesRepoStub{},
		}

		err := svc.DeleteFiles(ctx, "series-empty-lib")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "library ID is empty")
		seriesRepo.AssertExpectations(t)
	})

	t.Run("delete files returns error when series path is unsafe", func(t *testing.T) {
		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), "outside-series")
		require.NoError(t, os.MkdirAll(outside, 0o755))

		seriesRepo := new(MockSeriesRepository)
		seriesRepo.On("FindByID", ctx, "series-unsafe").Return(&model.Series{
			ID:        "series-unsafe",
			LibraryID: "lib-1",
			URL:       outside,
		}, nil).Once()

		svc := &SeriesServiceImpl{
			seriesRepo:  seriesRepo,
			bookService: &seriesBookServiceStub{},
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
		}

		err := svc.DeleteFiles(ctx, "series-unsafe")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsafe series delete path")
		seriesRepo.AssertExpectations(t)
	})

	t.Run("delete files returns soft-delete error", func(t *testing.T) {
		root := t.TempDir()
		seriesDir := filepath.Join(root, "Series-soft-fail")
		require.NoError(t, os.MkdirAll(seriesDir, 0o755))

		seriesRepo := new(MockSeriesRepository)
		seriesRepo.On("FindByID", ctx, "series-soft-fail").Return(&model.Series{
			ID:        "series-soft-fail",
			LibraryID: "lib-1",
			URL:       seriesDir,
		}, nil).Once()
		seriesRepo.On("SoftDelete", ctx, "series-soft-fail").Return(errors.New("soft delete failed")).Once()

		svc := &SeriesServiceImpl{
			seriesRepo:  seriesRepo,
			bookService: &seriesBookServiceStub{},
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
		}

		err := svc.DeleteFiles(ctx, "series-soft-fail")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "soft delete failed")
		seriesRepo.AssertExpectations(t)
	})

	t.Run("helper branches for load/delete/publish/resolve", func(t *testing.T) {
		seriesRepo := new(MockSeriesRepository)
		seriesRepo.On("FindByID", ctx, "x").Return(nil, errors.New("find failed")).Once()
		svc := &SeriesServiceImpl{seriesRepo: seriesRepo}
		_, err := svc.loadSeriesForDeleteFiles(ctx, "x")
		require.Error(t, err)
		seriesRepo.AssertExpectations(t)

		seriesRepo = new(MockSeriesRepository)
		seriesRepo.On("FindByID", ctx, "x").Return(nil, nil).Once()
		svc = &SeriesServiceImpl{seriesRepo: seriesRepo}
		_, err = svc.loadSeriesForDeleteFiles(ctx, "x")
		require.ErrorIs(t, err, model.ErrSeriesNotFound)
		seriesRepo.AssertExpectations(t)

		svc = &SeriesServiceImpl{
			thumbnailSeriesRepo: &thumbnailSeriesRepoStub{findFn: func(ctx context.Context, seriesID string) ([]*model.ThumbnailSeries, error) {
				return nil, errors.New("ignore me")
			}},
		}
		require.NoError(t, svc.deleteSeriesSidecarThumbnails(ctx, "s1", t.TempDir()))

		svc = &SeriesServiceImpl{
			thumbnailSeriesRepo: &thumbnailSeriesRepoStub{findFn: func(ctx context.Context, seriesID string) ([]*model.ThumbnailSeries, error) {
				return []*model.ThumbnailSeries{
					{SeriesID: seriesID, Type: model.ThumbnailSeriesTypeUserUploaded, URL: ptrString("/tmp/a")},
					{SeriesID: seriesID, Type: model.ThumbnailSeriesTypeSidecar, URL: nil},
				}, nil
			}},
		}
		require.NoError(t, svc.deleteSeriesSidecarThumbnails(ctx, "s1", t.TempDir()))

		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), "outside")
		require.NoError(t, os.MkdirAll(outside, 0o755))
		err = deleteSeriesDirectoryIfEmpty(context.Background(), &model.Series{ID: "s1", URL: outside}, root, "s1")
		require.Error(t, err)

		// stat error branch (path missing) returns nil
		require.NoError(t, deleteSeriesDirectoryIfEmpty(context.Background(), &model.Series{ID: "s2", URL: filepath.Join(root, "missing")}, root, "s2"))

		// os.Remove error branch: make parent readonly so remove fails
		parent := filepath.Join(root, "readonly-parent")
		readonlyDir := filepath.Join(parent, "series")
		require.NoError(t, os.MkdirAll(readonlyDir, 0o755))
		require.NoError(t, os.Chmod(parent, 0o500))
		defer os.Chmod(parent, 0o755)
		require.NoError(t, deleteSeriesDirectoryIfEmpty(context.Background(), &model.Series{ID: "s3", URL: readonlyDir}, root, "s3"))

		svc = &SeriesServiceImpl{eventBus: events.NewEventBus(nil)}
		svc.publishSeriesUpdatedEvent(ctx, &model.Series{ID: "s-event"})

		svc = &SeriesServiceImpl{libraryRepo: &coverageLibraryRepo{}}
		_, err = svc.resolveLibraryRootForDelete(ctx, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "library ID is empty")

		svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return nil, errors.New("lookup error")
		}}
		_, err = svc.resolveLibraryRootForDelete(ctx, "lib-1")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "load library")

		svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: id, Root: "file://invalid"}, nil
		}}
		_, err = svc.resolveLibraryRootForDelete(ctx, "lib-1")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "normalize library root")
	})
}

func TestSeriesService_ResolveLibraryRootForDelete(t *testing.T) {
	ctx := context.Background()
	svc := &SeriesServiceImpl{}

	_, err := svc.resolveLibraryRootForDelete(ctx, "lib-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "library repository not available")

	svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
		return nil, nil
	}}
	_, err = svc.resolveLibraryRootForDelete(ctx, "lib-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
		return &model.Library{ID: id, Root: ""}, nil
	}}
	_, err = svc.resolveLibraryRootForDelete(ctx, "lib-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "root is empty")

	tmpRoot := t.TempDir()
	svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
		return &model.Library{ID: id, Root: tmpRoot}, nil
	}}
	root, err := svc.resolveLibraryRootForDelete(ctx, "lib-1")
	require.NoError(t, err)
	assert.Equal(t, filepath.Clean(tmpRoot), root)
}

func TestLibraryService_FileOpsHelpers(t *testing.T) {
	ctx := context.Background()

	t.Run("find empty series IDs", func(t *testing.T) {
		seriesRepo := new(MockSeriesRepository)
		bookRepo := new(MockBookRepository)

		seriesRepo.On("FindAllByLibraryIDNoPaging", ctx, "lib-1").Return([]*model.Series{
			{ID: "s1"}, {ID: "s2"},
		}, nil).Once()
		bookRepo.On("GetSeriesBookCounts", ctx, []string{"s1", "s2"}).Return(map[string]int{
			"s1": 0,
			"s2": 2,
		}, nil).Once()

		svc := &LibraryServiceImpl{seriesRepo: seriesRepo, bookRepo: bookRepo}
		emptyIDs, err := svc.findEmptySeriesIDs(ctx, "lib-1")
		require.NoError(t, err)
		assert.Equal(t, []string{"s1"}, emptyIDs)
		seriesRepo.AssertExpectations(t)
		bookRepo.AssertExpectations(t)
	})

	t.Run("delete empty series and folders", func(t *testing.T) {
		root := t.TempDir()
		dir1 := filepath.Join(root, "S1")
		dir2 := filepath.Join(root, "S2")
		require.NoError(t, os.MkdirAll(dir1, 0o755))
		require.NoError(t, os.MkdirAll(dir2, 0o755))

		seriesRepo := new(MockSeriesRepository)
		seriesList := []*model.Series{{ID: "s1", URL: dir1}, {ID: "s2", URL: dir2}}
		seriesRepo.On("FindAllByIDs", ctx, []string{"s1", "s2"}).Return(seriesList, nil).Twice()
		seriesRepo.On("DeleteByIDs", ctx, []string{"s1", "s2"}).Return(nil).Once()

		svc := &LibraryServiceImpl{seriesRepo: seriesRepo}
		require.NoError(t, svc.deleteEmptySeriesAndFolders(ctx, []string{"s1", "s2"}, root, "unsafe path"))

		_, err1 := os.Stat(dir1)
		_, err2 := os.Stat(dir2)
		assert.True(t, os.IsNotExist(err1))
		assert.True(t, os.IsNotExist(err2))
		seriesRepo.AssertExpectations(t)
	})

	t.Run("purge books hard deletes files and returns sorted unique series IDs", func(t *testing.T) {
		root := t.TempDir()
		bookPath1 := filepath.Join(root, "a.cbz")
		bookPath2 := filepath.Join(root, "b.cbz")
		require.NoError(t, os.WriteFile(bookPath1, []byte("a"), 0o644))
		require.NoError(t, os.WriteFile(bookPath2, []byte("b"), 0o644))

		books := []*model.Book{
			{ID: "b1", LibraryID: "lib-1", SeriesID: "s2", URL: bookPath1},
			{ID: "b2", LibraryID: "lib-1", SeriesID: "s1", URL: bookPath2},
			{ID: "b3", LibraryID: "lib-1", SeriesID: "s2", URL: ""},
		}
		bookIDs := []string{"b1", "b2", "b3"}

		bookRepo := new(MockBookRepository)
		seriesRepo := new(MockSeriesRepository)
		bookRepo.On("FindAllByIDs", ctx, bookIDs).Return(books, nil).Once()
		bookRepo.On("DeleteByIDs", ctx, bookIDs).Return(nil).Once()
		seriesRepo.On("SyncBookCount", ctx, "s1").Return(nil).Once()
		seriesRepo.On("SyncBookCount", ctx, "s2").Return(nil).Once()

		svc := &LibraryServiceImpl{
			bookRepo: bookRepo,
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
			seriesRepo: seriesRepo,
		}

		seriesIDs, err := svc.PurgeBooksHard(ctx, bookIDs, true)
		require.NoError(t, err)
		assert.Equal(t, []string{"s1", "s2"}, seriesIDs)

		_, err1 := os.Stat(bookPath1)
		_, err2 := os.Stat(bookPath2)
		assert.True(t, os.IsNotExist(err1))
		assert.True(t, os.IsNotExist(err2))

		bookRepo.AssertExpectations(t)
		seriesRepo.AssertExpectations(t)
	})

	t.Run("build safe delete paths rejects unsafe path", func(t *testing.T) {
		root := t.TempDir()
		seriesList := []*model.Series{{ID: "s1", URL: filepath.Join(t.TempDir(), "outside")}}

		_, err := buildSeriesSafeDeletePaths(seriesList, root, "unsafe empty-series cleanup path")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsafe empty-series cleanup path")
	})

	t.Run("deleteBookFileForPurge handles error branches", func(t *testing.T) {
		root := t.TempDir()
		book := &model.Book{ID: "b1", LibraryID: "lib-1", URL: filepath.Join(root, "missing.cbz")}

		err := deleteBookFileForPurge(book, map[string]string{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing library root")

		err = deleteBookFileForPurge(book, map[string]string{"lib-1": filepath.Join(t.TempDir(), "other-root")})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsafe purge delete path")

		// not-exist file is ignored
		err = deleteBookFileForPurge(book, map[string]string{"lib-1": root})
		require.NoError(t, err)
	})

	t.Run("load library roots fails on missing library", func(t *testing.T) {
		svc := &LibraryServiceImpl{libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return nil, nil
		}}}

		_, err := svc.loadLibraryRootsByBook(ctx, []*model.Book{{ID: "b1", LibraryID: "lib-x"}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})
}

func TestLibraryService_FileOps_ErrorBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("cleanup empty series after single-page deletion short-circuits", func(t *testing.T) {
		svc := &LibraryServiceImpl{}
		require.NoError(t, svc.cleanupEmptySeriesAfterSinglePageDeletion(ctx, "lib-1", t.TempDir()))

		seriesRepo := new(MockSeriesRepository)
		bookRepo := new(MockBookRepository)
		seriesRepo.On("FindAllByLibraryIDNoPaging", ctx, "lib-1").Return([]*model.Series(nil), errors.New("series query failed")).Once()
		svc = &LibraryServiceImpl{seriesRepo: seriesRepo, bookRepo: bookRepo}
		err := svc.cleanupEmptySeriesAfterSinglePageDeletion(ctx, "lib-1", t.TempDir())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "series query failed")
		seriesRepo.AssertExpectations(t)

		seriesRepo = new(MockSeriesRepository)
		bookRepo = new(MockBookRepository)
		seriesRepo.On("FindAllByLibraryIDNoPaging", ctx, "lib-1").Return([]*model.Series{}, nil).Once()
		svc = &LibraryServiceImpl{seriesRepo: seriesRepo, bookRepo: bookRepo}
		require.NoError(t, svc.cleanupEmptySeriesAfterSinglePageDeletion(ctx, "lib-1", t.TempDir()))
		seriesRepo.AssertExpectations(t)
	})

	t.Run("find empty series IDs helper errors", func(t *testing.T) {
		seriesRepo := new(MockSeriesRepository)
		bookRepo := new(MockBookRepository)
		seriesRepo.On("FindAllByLibraryIDNoPaging", ctx, "lib-2").Return([]*model.Series(nil), errors.New("find all failed")).Once()
		svc := &LibraryServiceImpl{seriesRepo: seriesRepo, bookRepo: bookRepo}
		_, err := svc.findEmptySeriesIDs(ctx, "lib-2")
		require.Error(t, err)
		seriesRepo.AssertExpectations(t)

		seriesRepo = new(MockSeriesRepository)
		bookRepo = new(MockBookRepository)
		seriesRepo.On("FindAllByLibraryIDNoPaging", ctx, "lib-2").Return([]*model.Series{{ID: "s1"}}, nil).Once()
		bookRepo.On("GetSeriesBookCounts", ctx, []string{"s1"}).Return(nil, errors.New("count failed")).Once()
		svc = &LibraryServiceImpl{seriesRepo: seriesRepo, bookRepo: bookRepo}
		_, err = svc.findEmptySeriesIDs(ctx, "lib-2")
		require.Error(t, err)
		seriesRepo.AssertExpectations(t)
		bookRepo.AssertExpectations(t)
	})

	t.Run("delete empty series and folders error branches", func(t *testing.T) {
		root := t.TempDir()
		seriesRepo := new(MockSeriesRepository)
		svc := &LibraryServiceImpl{seriesRepo: seriesRepo}

		seriesRepo.On("FindAllByIDs", ctx, []string{"s1"}).Return([]*model.Series(nil), errors.New("load series failed")).Once()
		err := svc.deleteEmptySeriesAndFolders(ctx, []string{"s1"}, root, "unsafe")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "load series failed")
		seriesRepo.AssertExpectations(t)

		seriesRepo = new(MockSeriesRepository)
		svc = &LibraryServiceImpl{seriesRepo: seriesRepo}
		seriesRepo.On("FindAllByIDs", ctx, []string{"s1"}).Return([]*model.Series{{ID: "s1", URL: filepath.Join(t.TempDir(), "outside")}}, nil).Once()
		err = svc.deleteEmptySeriesAndFolders(ctx, []string{"s1"}, root, "unsafe")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsafe")
		seriesRepo.AssertExpectations(t)

		seriesRepo = new(MockSeriesRepository)
		svc = &LibraryServiceImpl{seriesRepo: seriesRepo}
		dir := filepath.Join(root, "s1")
		require.NoError(t, os.MkdirAll(dir, 0o755))
		seriesRepo.On("FindAllByIDs", ctx, []string{"s1"}).Return([]*model.Series{{ID: "s1", URL: dir}}, nil).Once()
		seriesRepo.On("FindAllByIDs", ctx, []string{"s1"}).Return([]*model.Series(nil), errors.New("delete-series load failed")).Once()
		err = svc.deleteEmptySeriesAndFolders(ctx, []string{"s1"}, root, "unsafe")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete-series load failed")
		seriesRepo.AssertExpectations(t)
	})

	t.Run("build paths and folder deletion helper branches", func(t *testing.T) {
		root := t.TempDir()
		paths, err := buildSeriesSafeDeletePaths([]*model.Series{{ID: "s1", URL: ""}}, root, "unsafe")
		require.NoError(t, err)
		assert.Equal(t, []string{""}, paths)

		deleteSeriesFolders([]string{""})

		// RemoveAll error branch: make parent read-only
		parent := filepath.Join(root, "readonly-parent")
		child := filepath.Join(parent, "s1")
		require.NoError(t, os.MkdirAll(child, 0o755))
		require.NoError(t, os.Chmod(parent, 0o500))
		defer os.Chmod(parent, 0o755)
		deleteSeriesFolders([]string{child})
	})

	t.Run("purge books hard error branches", func(t *testing.T) {
		seriesIDs, err := (&LibraryServiceImpl{}).PurgeBooksHard(ctx, nil, true)
		require.NoError(t, err)
		assert.Nil(t, seriesIDs)

		bookRepo := new(MockBookRepository)
		bookRepo.On("FindAllByIDs", ctx, []string{"b1"}).Return([]*model.Book(nil), errors.New("load books failed")).Once()
		svc := &LibraryServiceImpl{bookRepo: bookRepo}
		_, err = svc.PurgeBooksHard(ctx, []string{"b1"}, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "load books failed")
		bookRepo.AssertExpectations(t)

		bookRepo = new(MockBookRepository)
		bookRepo.On("FindAllByIDs", ctx, []string{"b2"}).Return([]*model.Book{{ID: "b2", LibraryID: "lib-1", URL: "/tmp/x.cbz"}}, nil).Once()
		svc = &LibraryServiceImpl{bookRepo: bookRepo} // no libraryRepo -> deleteBookFilesForPurge fails
		_, err = svc.PurgeBooksHard(ctx, []string{"b2"}, true)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "library repository is required")
		bookRepo.AssertExpectations(t)

		bookRepo = new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookRepo.On("FindAllByIDs", ctx, []string{"b3"}).Return([]*model.Book{{ID: "b3", SeriesID: "s1"}}, nil).Once()
		mediaRepo.On("DeleteByBookIDs", ctx, []string{"b3"}).Return(errors.New("media delete failed")).Once()
		svc = &LibraryServiceImpl{bookRepo: bookRepo, mediaRepo: mediaRepo}
		_, err = svc.PurgeBooksHard(ctx, []string{"b3"}, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "media delete failed")
		bookRepo.AssertExpectations(t)
		mediaRepo.AssertExpectations(t)

		bookRepo = new(MockBookRepository)
		bookRepo.On("FindAllByIDs", ctx, []string{"b4"}).Return([]*model.Book{{ID: "b4", SeriesID: "s1"}}, nil).Once()
		bookRepo.On("DeleteByIDs", ctx, []string{"b4"}).Return(errors.New("delete entities failed")).Once()
		svc = &LibraryServiceImpl{bookRepo: bookRepo}
		_, err = svc.PurgeBooksHard(ctx, []string{"b4"}, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "delete entities failed")
		bookRepo.AssertExpectations(t)
	})

	t.Run("delete book files for purge helper error branch", func(t *testing.T) {
		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), "outside.cbz")
		require.NoError(t, os.WriteFile(outside, []byte("x"), 0o644))
		svc := &LibraryServiceImpl{
			libraryRepo: &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{ID: id, Root: root}, nil
			}},
		}

		err := svc.deleteBookFilesForPurge(ctx, []*model.Book{{ID: "b1", LibraryID: "lib-1", URL: outside}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsafe purge delete path")
	})

	t.Run("deleteBookFileForPurge remove error + sorted IDs + load roots branches", func(t *testing.T) {
		root := t.TempDir()
		dir := filepath.Join(root, "non-empty-dir")
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "child"), []byte("x"), 0o644))
		require.NoError(t, deleteBookFileForPurge(
			&model.Book{ID: "b1", LibraryID: "lib-1", URL: dir},
			map[string]string{"lib-1": root},
		))

		assert.Equal(t, []string{"s1"}, sortedSeriesIDsForSync(map[string]bool{"": true, "s1": true}))

		svc := &LibraryServiceImpl{}
		roots, err := svc.loadLibraryRootsByBook(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, roots)

		_, err = svc.loadLibraryRootsByBook(ctx, []*model.Book{{ID: "b1", LibraryID: "lib-1"}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "library repository is required")

		svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return nil, errors.New("lookup failed")
		}}
		_, err = svc.loadLibraryRootsByBook(ctx, []*model.Book{{ID: "b1", LibraryID: "lib-1"}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "load library")

		svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: id, Root: "file://bad-root"}, nil
		}}
		_, err = svc.loadLibraryRootsByBook(ctx, []*model.Book{{ID: "b1", LibraryID: "lib-1"}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "normalize library root")

		svc.libraryRepo = &coverageLibraryRepo{findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: id, Root: "   "}, nil
		}}
		_, err = svc.loadLibraryRootsByBook(ctx, []*model.Book{{ID: "b1", LibraryID: "lib-1"}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "library root is empty")

		// nil/empty-library books are skipped
		svc.libraryRepo = &coverageLibraryRepo{}
		roots, err = svc.loadLibraryRootsByBook(ctx, []*model.Book{{ID: "b2"}, nil})
		require.NoError(t, err)
		assert.Empty(t, roots)
	})
}

func TestLibraryService_CleanupEmptySeriesAndSinglePagePath(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	seriesDir := filepath.Join(root, "series-empty")
	require.NoError(t, os.MkdirAll(seriesDir, 0o755))

	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	seriesList := []*model.Series{{ID: "s-empty", URL: seriesDir}}
	seriesRepo.On("FindAllByLibraryIDNoPaging", ctx, "lib-1").Return(seriesList, nil).Once()
	bookRepo.On("GetSeriesBookCounts", ctx, []string{"s-empty"}).Return(map[string]int{"s-empty": 0}, nil).Once()
	bookRepo.On("FindAllIDsBySeriesID", ctx, "s-empty").Return([]string{}, nil).Once()
	seriesRepo.On("FindAllByIDs", ctx, []string{"s-empty"}).Return(seriesList, nil).Twice()
	seriesRepo.On("DeleteByIDs", ctx, []string{"s-empty"}).Return(nil).Once()

	svc := &LibraryServiceImpl{seriesRepo: seriesRepo, bookRepo: bookRepo}
	require.NoError(t, svc.cleanupEmptySeriesAfterSinglePageDeletion(ctx, "lib-1", root))
	seriesRepo.AssertExpectations(t)
	bookRepo.AssertExpectations(t)
}

func TestSeriesService_DeleteSeriesDirectoryIfEmpty(t *testing.T) {
	root := t.TempDir()
	seriesDir := filepath.Join(root, "series")
	require.NoError(t, os.MkdirAll(seriesDir, 0o755))

	require.NoError(t, deleteSeriesDirectoryIfEmpty(context.Background(), &model.Series{ID: "s1", URL: seriesDir}, root, "s1"))
	_, err := os.Stat(seriesDir)
	assert.True(t, os.IsNotExist(err))

	nonEmptyDir := filepath.Join(root, "series2")
	require.NoError(t, os.MkdirAll(nonEmptyDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(nonEmptyDir, "book.cbz"), []byte("x"), 0o644))
	require.NoError(t, deleteSeriesDirectoryIfEmpty(context.Background(), &model.Series{ID: "s2", URL: nonEmptyDir}, root, "s2"))
	_, err = os.Stat(nonEmptyDir)
	require.NoError(t, err)

	cancelledDir := filepath.Join(root, "cancelled")
	require.NoError(t, os.MkdirAll(cancelledDir, 0o755))
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, deleteSeriesDirectoryIfEmpty(cancelCtx, &model.Series{ID: "s3", URL: cancelledDir}, root, "s3"), context.Canceled)
	_, err = os.Stat(cancelledDir)
	require.NoError(t, err)
}

func ptrString(v string) *string { return &v }

var _ = mock.Anything
