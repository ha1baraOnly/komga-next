package postgres

import (
	"context"
	"sync"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func queuedScan(libraryID, seriesID string) *model.Task {
	task := &model.Task{
		Type:     model.TaskTypeScanLibrary,
		Status:   model.TaskStatusPending,
		Priority: model.TaskPriorityDefaultValue,
		Data:     model.JsonMap{"libraryId": libraryID},
	}
	if seriesID != "" {
		task.Type = model.TaskTypeScanSeries
		task.Data["seriesId"] = seriesID
	}
	return task
}

func TestTaskScanQueue_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	repo := NewTaskRepository(db)

	t.Run("concurrent duplicate requests reuse pending and running tasks", func(t *testing.T) {
		truncateTables(t, db, dbinfra.TableTask)
		const requests = 8
		tasks := make([]*model.Task, requests)
		errors := make([]error, requests)
		start := make(chan struct{})
		var workers sync.WaitGroup
		for i := range tasks {
			tasks[i] = queuedScan("library-a", "series-a")
			workers.Add(1)
			go func(i int) {
				defer workers.Done()
				<-start
				errors[i] = NewTaskRepository(db).Create(ctx, tasks[i])
			}(i)
		}
		close(start)
		workers.Wait()
		for i := range tasks {
			require.NoError(t, errors[i])
			require.Equal(t, tasks[0].ID, tasks[i].ID)
		}
		pending, err := repo.FindByStatus(ctx, model.TaskStatusPending)
		require.NoError(t, err)
		require.Len(t, pending, 1)

		claimed, err := repo.ClaimPending(ctx, "owner-a", 10)
		require.NoError(t, err)
		require.Len(t, claimed, 1)
		duplicate := queuedScan("library-a", "series-a")
		require.NoError(t, repo.Create(ctx, duplicate))
		require.Equal(t, claimed[0].ID, duplicate.ID)
		require.Equal(t, model.TaskStatusRunning, duplicate.Status)

		finished, err := repo.FinishLeased(ctx, claimed[0].Lease(), model.TaskStatusCompleted, "")
		require.NoError(t, err)
		require.True(t, finished)
		next := queuedScan("library-a", "series-a")
		require.NoError(t, repo.Create(ctx, next))
		require.NotEqual(t, claimed[0].ID, next.ID)
	})

	t.Run("batch creation deduplicates without merging stronger requests", func(t *testing.T) {
		truncateTables(t, db, dbinfra.TableTask)
		normal := queuedScan("library-a", "")
		duplicate := queuedScan("library-a", "")
		deep := queuedScan("library-a", "")
		deep.Data["deep"] = true
		force := queuedScan("library-a", "")
		force.Data["forceAnalyze"] = true
		require.NoError(t, repo.CreateBatch(ctx, []*model.Task{normal, duplicate, deep, force}))
		require.Equal(t, normal.ID, duplicate.ID)
		require.NotEqual(t, normal.ID, deep.ID)
		require.NotEqual(t, normal.ID, force.ID)
		pending, err := repo.FindByStatus(ctx, model.TaskStatusPending)
		require.NoError(t, err)
		require.Len(t, pending, 3)
	})

	t.Run("one claim batch allows only one scan per library", func(t *testing.T) {
		truncateTables(t, db, dbinfra.TableTask)
		libraryScan := queuedScan("library-a", "")
		target := queuedScan("library-a", "series-a")
		neighbor := queuedScan("library-a", "series-b")
		otherLibrary := queuedScan("library-b", "series-c")
		ordinary := &model.Task{
			Type:     model.TaskTypeAnalyzeBook,
			Status:   model.TaskStatusPending,
			Priority: model.TaskPriorityDefaultValue,
			Data:     model.JsonMap{"bookId": "book-a", "libraryId": "library-a"},
		}
		require.NoError(t, repo.CreateBatch(ctx, []*model.Task{libraryScan, target, neighbor, otherLibrary, ordinary}))
		claimed, err := repo.ClaimPending(ctx, "owner-a", 10)
		require.NoError(t, err)
		require.Len(t, claimed, 3)
		seen := make(map[string]bool)
		ordinaryClaimed := false
		for _, task := range claimed {
			if libraryID := scanTaskLibraryID(task); libraryID != "" {
				require.False(t, seen[libraryID])
				seen[libraryID] = true
			} else {
				ordinaryClaimed = task.ID == ordinary.ID
			}
		}
		require.True(t, ordinaryClaimed)
		require.True(t, seen["library-a"])
		require.True(t, seen["library-b"])

		blocked, err := repo.ClaimPending(ctx, "owner-b", 10)
		require.NoError(t, err)
		require.Empty(t, blocked)
		for _, task := range claimed {
			finished, err := repo.FinishLeased(ctx, task.Lease(), model.TaskStatusCompleted, "")
			require.NoError(t, err)
			require.True(t, finished)
		}
		next, err := repo.ClaimPending(ctx, "owner-b", 10)
		require.NoError(t, err)
		require.Len(t, next, 1)
		require.Equal(t, "library-a", scanTaskLibraryID(next[0]))
	})

	t.Run("independent claimers cannot overlap a library", func(t *testing.T) {
		truncateTables(t, db, dbinfra.TableTask)
		require.NoError(t, repo.CreateBatch(ctx, []*model.Task{
			queuedScan("library-a", ""), queuedScan("library-a", "series-a"),
			queuedScan("library-b", ""), queuedScan("library-b", "series-b"),
		}))
		start := make(chan struct{})
		var workers sync.WaitGroup
		claimed := make([][]*model.Task, 2)
		errors := make([]error, 2)
		for i, owner := range []string{"owner-a", "owner-b"} {
			workers.Add(1)
			go func(i int, owner string) {
				defer workers.Done()
				<-start
				claimed[i], errors[i] = NewTaskRepository(db).ClaimPending(ctx, owner, 10)
			}(i, owner)
		}
		close(start)
		workers.Wait()
		seen := make(map[string]bool)
		for i, tasks := range claimed {
			require.NoError(t, errors[i])
			for _, task := range tasks {
				libraryID := scanTaskLibraryID(task)
				require.False(t, seen[libraryID])
				seen[libraryID] = true
			}
		}
		require.Len(t, seen, 2)
	})
}
