package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type coverageLibraryRepo struct {
	findByIDFn   func(ctx context.Context, id string) (*model.Library, error)
	findAllFn    func(ctx context.Context) ([]*model.Library, error)
	existsByName func(ctx context.Context, name string) (bool, error)
	upsertFn     func(ctx context.Context, library *model.Library) error
	deleteFn     func(ctx context.Context, id string) error
}

func (r *coverageLibraryRepo) Upsert(ctx context.Context, library *model.Library) error {
	if r.upsertFn != nil {
		return r.upsertFn(ctx, library)
	}
	return nil
}

func (r *coverageLibraryRepo) Delete(ctx context.Context, id string) error {
	if r.deleteFn != nil {
		return r.deleteFn(ctx, id)
	}
	return nil
}

func (r *coverageLibraryRepo) FindByID(ctx context.Context, id string) (*model.Library, error) {
	if r.findByIDFn != nil {
		return r.findByIDFn(ctx, id)
	}
	return nil, model.ErrLibraryNotFound
}

func (r *coverageLibraryRepo) FindByName(ctx context.Context, name string) (*model.Library, error) {
	return nil, nil
}

func (r *coverageLibraryRepo) FindAll(ctx context.Context) ([]*model.Library, error) {
	if r.findAllFn != nil {
		return r.findAllFn(ctx)
	}
	return []*model.Library{}, nil
}

func (r *coverageLibraryRepo) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Library, error) {
	return []*model.Library{}, nil
}

func (r *coverageLibraryRepo) ExistsByName(ctx context.Context, name string) (bool, error) {
	if r.existsByName != nil {
		return r.existsByName(ctx, name)
	}
	return false, nil
}

func (r *coverageLibraryRepo) Count(ctx context.Context) (int64, error) {
	return 0, nil
}

func (r *coverageLibraryRepo) DeleteAll(ctx context.Context) error {
	return nil
}

type recordingTaskRepo struct {
	created        []*model.Task
	createBatches  [][]*model.Task
	createFn       func(task *model.Task) error
	createBatchFn  func(tasks []*model.Task) error
	findByStatusFn func(status model.TaskStatus) ([]*model.Task, error)
}

func (r *recordingTaskRepo) Create(ctx context.Context, task *model.Task) error {
	r.created = append(r.created, task)
	if r.createFn != nil {
		return r.createFn(task)
	}
	return nil
}

func (r *recordingTaskRepo) CreateBatch(ctx context.Context, tasks []*model.Task) error {
	copied := append([]*model.Task(nil), tasks...)
	r.createBatches = append(r.createBatches, copied)
	if r.createBatchFn != nil {
		return r.createBatchFn(tasks)
	}
	return nil
}

func (r *recordingTaskRepo) Update(ctx context.Context, task *model.Task) error {
	return nil
}

func (r *recordingTaskRepo) Delete(ctx context.Context, id string) error {
	return nil
}

func (r *recordingTaskRepo) FindByID(ctx context.Context, id string) (*model.Task, error) {
	return nil, nil
}

func (r *recordingTaskRepo) FindPending(ctx context.Context, limit int) ([]*model.Task, error) {
	return nil, nil
}

func (r *recordingTaskRepo) FindByStatus(ctx context.Context, status model.TaskStatus) ([]*model.Task, error) {
	if r.findByStatusFn != nil {
		return r.findByStatusFn(status)
	}
	return nil, nil
}

func (r *recordingTaskRepo) FindByGroupID(ctx context.Context, groupID string) ([]*model.Task, error) {
	return nil, nil
}

func (r *recordingTaskRepo) CountByStatus(ctx context.Context) (map[model.TaskStatus]int64, error) {
	return map[model.TaskStatus]int64{}, nil
}

func (r *recordingTaskRepo) CountByType(ctx context.Context) (map[string]int64, error) {
	return map[string]int64{}, nil
}

func (r *recordingTaskRepo) DeleteCompleted(ctx context.Context) (int64, error) {
	return 0, nil
}

func (r *recordingTaskRepo) DeleteAllWithoutOwner(ctx context.Context) (int64, error) {
	return 0, nil
}

func (r *recordingTaskRepo) ClaimPending(ctx context.Context, ownerID string, limit int) ([]*model.Task, error) {
	return nil, nil
}

func (r *recordingTaskRepo) UpdateHeartbeatBatch(ctx context.Context, taskIDs []string) error {
	return nil
}

func (r *recordingTaskRepo) RecoverStale(ctx context.Context, timeout time.Duration) (int64, error) {
	return 0, nil
}

func (r *recordingTaskRepo) ReleaseByOwner(ctx context.Context, ownerID string) (int64, error) {
	return 0, nil
}
func (r *recordingTaskRepo) HeartbeatLeases(context.Context, []model.TaskLease) ([]model.TaskLease, error) {
	return nil, nil
}
func (r *recordingTaskRepo) FinishLeased(context.Context, model.TaskLease, model.TaskStatus, string) (bool, error) {
	return false, nil
}
func (r *recordingTaskRepo) ReleaseLeased(context.Context, model.TaskLease) (bool, error) {
	return false, nil
}
func (r *recordingTaskRepo) CancelPending(context.Context, string) (bool, error) { return false, nil }

func TestLibraryService_ConstructorsAndSimpleFinders(t *testing.T) {
	repo := &coverageLibraryRepo{
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: id, Name: "A", Root: "/tmp"}, nil
		},
		findAllFn: func(ctx context.Context) ([]*model.Library, error) {
			return []*model.Library{{ID: "l1", Name: "A", Root: "/tmp"}}, nil
		},
	}
	taskRepo := &recordingTaskRepo{}

	svc := NewLibraryService(repo, nil, nil, nil, nil, nil, nil, nil, taskRepo, events.NewEventBus(nil), true)
	require.NotNil(t, svc)

	impl, ok := svc.(*LibraryServiceImpl)
	require.True(t, ok)

	impl.SetSeriesMetadataRefresher(&stubSeriesMetadataRefresher{})
	assert.NotNil(t, impl.seriesRefresher)

	legacy := NewLibraryServiceWithBookRepo(repo, nil, taskRepo, nil)
	assert.NotNil(t, legacy)

	library, err := svc.FindByID(context.Background(), "l1")
	require.NoError(t, err)
	assert.Equal(t, "l1", library.ID)

	all, err := svc.FindAll(context.Background())
	require.NoError(t, err)
	assert.Len(t, all, 1)
}

func TestLibraryService_CreateAndUpdate(t *testing.T) {
	t.Run("create success normalizes path and timestamps", func(t *testing.T) {
		tempDir := t.TempDir()
		var upserted *model.Library
		repo := &coverageLibraryRepo{
			existsByName: func(ctx context.Context, name string) (bool, error) { return false, nil },
			upsertFn: func(ctx context.Context, library *model.Library) error {
				upserted = library
				return nil
			},
		}
		svc := &LibraryServiceImpl{libraryRepo: repo}

		library := &model.Library{Name: "Main", Root: tempDir}
		err := svc.Create(context.Background(), library)
		require.NoError(t, err)
		require.NotNil(t, upserted)
		assert.NotEmpty(t, library.ID)
		assert.True(t, filepath.IsAbs(library.Root))
		assert.False(t, library.CreatedAt.IsZero())
		assert.False(t, library.UpdatedAt.IsZero())
	})

	t.Run("create returns specific errors", func(t *testing.T) {
		svc := &LibraryServiceImpl{
			libraryRepo: &coverageLibraryRepo{
				existsByName: func(ctx context.Context, name string) (bool, error) { return true, nil },
			},
		}
		err := svc.Create(context.Background(), &model.Library{Name: "Dup", Root: t.TempDir()})
		require.Error(t, err)
		assert.ErrorIs(t, err, model.ErrLibraryNameExists)

		svc = &LibraryServiceImpl{
			libraryRepo: &coverageLibraryRepo{
				existsByName: func(ctx context.Context, name string) (bool, error) { return false, nil },
			},
		}
		err = svc.Create(context.Background(), &model.Library{Name: "MissingRoot", Root: filepath.Join(t.TempDir(), "does-not-exist")})
		require.Error(t, err)
		assert.ErrorIs(t, err, model.ErrDirectoryNotFound)
	})

	t.Run("update returns expected errors and success", func(t *testing.T) {
		now := time.Now().Add(-time.Hour)
		base := &model.Library{ID: "lib-1", Name: "Old", Root: t.TempDir(), UpdatedAt: now}
		var upserted *model.Library

		repo := &coverageLibraryRepo{
			findByIDFn: func(ctx context.Context, id string) (*model.Library, error) { return nil, nil },
		}
		svc := &LibraryServiceImpl{libraryRepo: repo}
		err := svc.Update(context.Background(), &model.Library{ID: "lib-1", Name: "X", Root: t.TempDir()})
		require.Error(t, err)
		assert.ErrorIs(t, err, model.ErrLibraryNotFound)

		repo = &coverageLibraryRepo{
			findByIDFn: func(ctx context.Context, id string) (*model.Library, error) { return base, nil },
			existsByName: func(ctx context.Context, name string) (bool, error) {
				return true, nil
			},
		}
		svc = &LibraryServiceImpl{libraryRepo: repo}
		err = svc.Update(context.Background(), &model.Library{ID: "lib-1", Name: "Renamed", Root: t.TempDir()})
		require.Error(t, err)
		assert.ErrorIs(t, err, model.ErrLibraryNameExists)

		repo = &coverageLibraryRepo{
			findByIDFn: func(ctx context.Context, id string) (*model.Library, error) { return base, nil },
			existsByName: func(ctx context.Context, name string) (bool, error) {
				return false, nil
			},
			upsertFn: func(ctx context.Context, library *model.Library) error {
				upserted = library
				return nil
			},
		}
		svc = &LibraryServiceImpl{libraryRepo: repo}
		err = svc.Update(context.Background(), &model.Library{ID: "lib-1", Name: "Renamed", Root: t.TempDir()})
		require.NoError(t, err)
		require.NotNil(t, upserted)
		assert.True(t, upserted.UpdatedAt.After(now))
	})
}

func TestLibraryService_DeleteCascades(t *testing.T) {
	ctx := context.Background()
	repo := &coverageLibraryRepo{
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: id, Name: "Main", Root: "/tmp"}, nil
		},
	}
	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	bookMetadataRepo := new(MockBookMetadataRepository)
	seriesRepo := new(MockSeriesRepository)
	seriesMetadataRepo := new(MockSeriesMetadataRepository)

	bookRepo.On("FindAllIDsByLibraryID", ctx, "lib-1").Return([]string{"b1", "b2"}, nil).Once()
	mediaRepo.On("DeleteByBookIDs", ctx, []string{"b1", "b2"}).Return(nil).Once()
	bookMetadataRepo.On("DeleteByBookIDs", ctx, []string{"b1", "b2"}).Return(nil).Once()
	bookRepo.On("DeleteByIDs", ctx, []string{"b1", "b2"}).Return(nil).Once()
	seriesRepo.On("FindAllIDsByLibraryID", ctx, "lib-1").Return([]string{"s1"}, nil).Once()
	seriesMetadataRepo.On("DeleteBySeriesIDs", ctx, []string{"s1"}).Return(nil).Once()
	seriesRepo.On("DeleteByIDs", ctx, []string{"s1"}).Return(nil).Once()

	var deleted string
	repo.deleteFn = func(ctx context.Context, id string) error {
		deleted = id
		return nil
	}

	svc := &LibraryServiceImpl{
		libraryRepo:        repo,
		bookRepo:           bookRepo,
		mediaRepo:          mediaRepo,
		bookMetadataRepo:   bookMetadataRepo,
		seriesRepo:         seriesRepo,
		seriesMetadataRepo: seriesMetadataRepo,
	}

	require.NoError(t, svc.Delete(ctx, "lib-1"))
	assert.Equal(t, "lib-1", deleted)
	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
	bookMetadataRepo.AssertExpectations(t)
	seriesRepo.AssertExpectations(t)
	seriesMetadataRepo.AssertExpectations(t)
}

func TestLibraryService_TaskCreationFlows(t *testing.T) {
	ctx := context.Background()
	repo := &coverageLibraryRepo{
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			return &model.Library{ID: id, Name: "Main", Root: t.TempDir()}, nil
		},
		findAllFn: func(ctx context.Context) ([]*model.Library, error) {
			return []*model.Library{{ID: "l1"}, {ID: "l2"}}, nil
		},
	}

	taskRepo := &recordingTaskRepo{}
	svc := &LibraryServiceImpl{libraryRepo: repo, taskRepo: taskRepo}

	require.NoError(t, svc.Scan(ctx, "l1", true, true))
	require.Len(t, taskRepo.created, 1)
	assert.Equal(t, model.TaskTypeScanLibrary, taskRepo.created[0].Type)
	assert.Equal(t, "l1", taskRepo.created[0].Data["libraryId"])
	assert.Equal(t, true, taskRepo.created[0].Data["deep"])

	taskRepo.created = nil
	require.NoError(t, svc.RefreshMetadata(ctx, "l1"))
	require.Len(t, taskRepo.created, 3)
	assert.Equal(t, model.TaskTypeRefreshBookMetadata, taskRepo.created[0].Type)
	assert.Equal(t, model.TaskTypeRefreshBookLocalArtwork, taskRepo.created[1].Type)
	assert.Equal(t, model.TaskTypeRefreshSeriesMetadata, taskRepo.created[2].Type)

	taskRepo.created = nil
	require.NoError(t, svc.EmptyTrash(ctx, "l1"))
	require.NoError(t, svc.CleanSinglePageBooks(ctx, "l1"))
	assert.Equal(t, model.TaskTypeEmptyTrash, taskRepo.created[0].Type)
	assert.Equal(t, model.TaskTypeCleanSinglePageBooks, taskRepo.created[1].Type)

	taskRepo.created = nil
	taskRepo.createFn = func(task *model.Task) error {
		if task.Data["libraryId"] == "l2" {
			return errors.New("transient failure")
		}
		return nil
	}
	require.NoError(t, svc.CleanAllLibrariesSinglePageBooks(ctx))
	require.Len(t, taskRepo.created, 2)

	brokenTaskRepo := &recordingTaskRepo{createFn: func(task *model.Task) error { return errors.New("boom") }}
	svc = &LibraryServiceImpl{libraryRepo: repo, taskRepo: brokenTaskRepo}
	require.Error(t, svc.Scan(ctx, "l1", false, false))
}

func TestLibraryService_AnalyzeFlows(t *testing.T) {
	ctx := context.Background()

	t.Run("fallback path without book repository creates one task", func(t *testing.T) {
		taskRepo := &recordingTaskRepo{}
		svc := &LibraryServiceImpl{
			libraryRepo: &coverageLibraryRepo{
				findByIDFn: func(ctx context.Context, id string) (*model.Library, error) { return &model.Library{ID: id}, nil },
			},
			taskRepo: taskRepo,
		}
		require.NoError(t, svc.Analyze(ctx, "l1", false))
		require.Len(t, taskRepo.created, 1)
		assert.Equal(t, model.TaskTypeAnalyzeBook, taskRepo.created[0].Type)
		assert.Equal(t, "l1", taskRepo.created[0].Data["libraryId"])
	})

	t.Run("book repository path batches tasks and skips unchanged", func(t *testing.T) {
		taskRepo := &recordingTaskRepo{}
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)

		now := time.Now()
		books := []*model.Book{
			{ID: "b1", FileLastModified: now.Add(-time.Hour)},
			{ID: "b2", FileLastModified: now.Add(-time.Hour)},
		}
		bookRepo.On("FindAllByLibraryIDNoPaging", ctx, "l1").Return(books, nil).Once()
		mediaRepo.On("FindAllByBookIDs", ctx, []string{"b1", "b2"}).Return([]*model.Media{
			{BookID: "b1", Status: model.MediaStatusReady, UpdatedAt: now},
			{BookID: "b2", Status: model.MediaStatusOutdated, UpdatedAt: now.Add(-2 * time.Hour)},
		}, nil).Once()

		svc := &LibraryServiceImpl{
			libraryRepo: &coverageLibraryRepo{
				findByIDFn: func(ctx context.Context, id string) (*model.Library, error) { return &model.Library{ID: id}, nil },
			},
			bookRepo:          bookRepo,
			mediaRepo:         mediaRepo,
			taskRepo:          taskRepo,
			scanSkipUnchanged: true,
		}

		require.NoError(t, svc.Analyze(ctx, "l1", false))
		require.Len(t, taskRepo.createBatches, 1)
		require.Len(t, taskRepo.createBatches[0], 1)
		assert.Equal(t, "b2", taskRepo.createBatches[0][0].Data["bookId"])
		bookRepo.AssertExpectations(t)
		mediaRepo.AssertExpectations(t)
	})
}

func TestLibraryService_CleanSinglePageBooksActionAndHashingFlows(t *testing.T) {
	ctx := context.Background()

	t.Run("clean single page books action deletes matched books", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		svc := &LibraryServiceImpl{
			libraryRepo: &coverageLibraryRepo{
				findByIDFn: func(ctx context.Context, id string) (*model.Library, error) { return &model.Library{ID: id}, nil },
			},
			bookRepo:  bookRepo,
			mediaRepo: mediaRepo,
		}

		pageBooks := []*model.Book{{ID: "b1"}, {ID: "b2"}}
		bookRepo.On("FindByLibraryID", ctx, "l1", 0, 100).Return(pageBooks, int64(2), nil).Once()
		mediaRepo.On("FindAllByBookIDs", ctx, []string{"b1", "b2"}).Return([]*model.Media{
			{BookID: "b1", PageCount: 1},
			{BookID: "b2", PageCount: 2},
		}, nil).Once()
		bookRepo.On("FindAllByIDs", ctx, []string{"b1"}).Return([]*model.Book{{ID: "b1"}}, nil).Once()
		mediaRepo.On("DeleteByBookIDs", ctx, []string{"b1"}).Return(nil).Once()
		bookRepo.On("DeleteByIDs", ctx, []string{"b1"}).Return(nil).Once()
		bookRepo.On("FindByLibraryID", ctx, "l1", 0, 100).Return([]*model.Book{}, int64(0), nil).Once()

		require.NoError(t, svc.CleanSinglePageBooksAction(ctx, "l1"))
		bookRepo.AssertExpectations(t)
		mediaRepo.AssertExpectations(t)
	})

	t.Run("hashing and media-outdated flows", func(t *testing.T) {
		taskRepo := &recordingTaskRepo{}
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)

		hashFiles := true
		hashPages := true
		hashKoreader := true
		repo := &coverageLibraryRepo{
			findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
				return &model.Library{
					ID:           id,
					HashFiles:    &hashFiles,
					HashPages:    &hashPages,
					HashKoreader: &hashKoreader,
				}, nil
			},
		}

		bookRepo.On("FindAllByLibraryIDNoPaging", ctx, "l1").Return([]*model.Book{
			{ID: "b1", FileHash: "", FileHashKoreader: ""},
			{ID: "b2", FileHash: "already", FileHashKoreader: "already"},
		}, nil).Twice()

		mediaRepo.On("FindByLibraryIDAndStatus", ctx, "l1", []model.MediaStatus{model.MediaStatusReady}).Return([]*model.Media{
			{BookID: "b1", Pages: model.MediaPages{{FileHash: ""}}},
			{BookID: "b2", Pages: model.MediaPages{{FileHash: "ok"}}},
		}, nil).Once()
		mediaRepo.On("UpdateStatusByLibraryID", ctx, "l1", model.MediaStatusOutdated).Return(nil).Once()

		svc := &LibraryServiceImpl{
			libraryRepo: repo,
			bookRepo:    bookRepo,
			mediaRepo:   mediaRepo,
			taskRepo:    taskRepo,
		}

		require.NoError(t, svc.SetAllMediaOutdated(ctx, "l1"))
		require.NoError(t, svc.HashBooksWithoutHash(ctx, "l1"))
		require.NoError(t, svc.HashBooksWithoutHashKoreader(ctx, "l1"))
		require.NoError(t, svc.FindBooksWithMissingPageHash(ctx, "l1"))

		require.GreaterOrEqual(t, len(taskRepo.created), 3)
		assert.Equal(t, model.TaskTypeHashBook, taskRepo.created[0].Type)
		assert.Equal(t, model.TaskTypeHashBookKoreader, taskRepo.created[1].Type)
		assert.Equal(t, model.TaskTypeHashBookPages, taskRepo.created[2].Type)

		bookRepo.AssertExpectations(t)
		mediaRepo.AssertExpectations(t)
	})

	t.Run("find books with missing page hash skips when disabled", func(t *testing.T) {
		hashPages := false
		svc := &LibraryServiceImpl{
			libraryRepo: &coverageLibraryRepo{
				findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
					return &model.Library{ID: id, HashPages: &hashPages}, nil
				},
			},
			taskRepo: &recordingTaskRepo{},
		}
		require.NoError(t, svc.FindBooksWithMissingPageHash(ctx, "l2"))
	})
}

func TestLibraryService_UpdateTriggersHashPipelinesWhenFlagsTurnOn(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	off := false
	on := true
	existing := &model.Library{
		ID: "l1", Name: "Library", Root: root,
		HashFiles: &off, HashKoreader: &off, HashPages: &off,
	}
	updated := &model.Library{
		ID: "l1", Name: "Library", Root: root,
		HashFiles: &on, HashKoreader: &on, HashPages: &on,
	}

	findCalls := 0
	libraryRepo := &coverageLibraryRepo{
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			findCalls++
			if findCalls == 1 {
				return existing, nil
			}
			return updated, nil
		},
	}
	taskRepo := &recordingTaskRepo{}
	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	books := []*model.Book{{ID: "b1"}}
	bookRepo.On("FindAllByLibraryIDNoPaging", ctx, "l1").Return(books, nil).Twice()
	mediaRepo.On("FindByLibraryIDAndStatus", ctx, "l1", []model.MediaStatus{model.MediaStatusReady}).Return([]*model.Media{
		{BookID: "b1", Pages: model.MediaPages{{FileHash: ""}}},
	}, nil).Once()

	svc := &LibraryServiceImpl{
		libraryRepo: libraryRepo,
		bookRepo:    bookRepo,
		mediaRepo:   mediaRepo,
		taskRepo:    taskRepo,
	}
	require.NoError(t, svc.Update(ctx, updated))

	require.Len(t, taskRepo.created, 3)
	assert.Equal(t, model.TaskTypeHashBook, taskRepo.created[0].Type)
	assert.Equal(t, model.TaskTypeHashBookKoreader, taskRepo.created[1].Type)
	assert.Equal(t, model.TaskTypeHashBookPages, taskRepo.created[2].Type)
	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestLibraryService_UpdateDoesNotTriggerHashPipelinesWhenFlagsRemainOn(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	on := true
	existing := &model.Library{ID: "l1", Name: "Library", Root: root, HashFiles: &on, HashKoreader: &on, HashPages: &on}
	updated := &model.Library{ID: "l1", Name: "Library", Root: root, HashFiles: &on, HashKoreader: &on, HashPages: &on}

	findCalls := 0
	libraryRepo := &coverageLibraryRepo{
		findByIDFn: func(ctx context.Context, id string) (*model.Library, error) {
			findCalls++
			return existing, nil
		},
	}
	taskRepo := &recordingTaskRepo{}
	svc := &LibraryServiceImpl{libraryRepo: libraryRepo, taskRepo: taskRepo}
	require.NoError(t, svc.Update(ctx, updated))

	assert.Equal(t, 1, findCalls, "开关未发生 off→on 时不应再次加载/扫描哈希管线")
	assert.Empty(t, taskRepo.created)
}

func TestLibraryService_AnalyzeUnknownAndOutdatedBooks(t *testing.T) {
	ctx := context.Background()
	taskRepo := &recordingTaskRepo{}
	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)

	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, "book.cbz")
	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o644))

	mediaRepo.On("FindByLibraryIDAndStatus", ctx, "l1", []model.MediaStatus{model.MediaStatusUnknown, model.MediaStatusOutdated}).Return([]*model.Media{
		{BookID: "b1"},
	}, nil).Once()
	mediaRepo.On("FindSuspiciousReadyByLibraryID", ctx, "l1").Return([]*model.Media{
		{BookID: "b2", Status: model.MediaStatusReady},
	}, nil).Once()
	mediaRepo.On("UpsertBatch", ctx, mock.Anything).Return(nil).Once()
	bookRepo.On("FindByID", ctx, "b1").Return(&model.Book{ID: "b1", URL: filePath}, nil).Once()
	bookRepo.On("FindByID", ctx, "b2").Return(&model.Book{ID: "b2", URL: filepath.Join(tempDir, "missing.cbz")}, nil).Once()

	svc := &LibraryServiceImpl{
		bookRepo:  bookRepo,
		mediaRepo: mediaRepo,
		taskRepo:  taskRepo,
	}

	require.NoError(t, svc.AnalyzeUnknownAndOutdatedBooks(ctx, "l1"))
	require.Len(t, taskRepo.createBatches, 1)
	require.Len(t, taskRepo.createBatches[0], 1)
	assert.Equal(t, "b1", taskRepo.createBatches[0][0].Data["bookId"])
	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}
