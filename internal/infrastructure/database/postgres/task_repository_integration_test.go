package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func TestTaskRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableTask)

	ctx := context.Background()
	repoAny := NewTaskRepository(db)
	repo, ok := repoAny.(*TaskRepositoryImpl)
	if !ok {
		t.Fatalf("unexpected task repository type: %T", repoAny)
	}

	now := time.Now().UTC().Truncate(time.Second)

	autoTask := &model.Task{
		Type:     model.TaskTypeScanLibrary,
		UniqueID: "auto-unique",
		Priority: model.TaskPriorityDefaultValue,
		Status:   model.TaskStatusPending,
		Data:     model.JsonMap{"libraryId": "lib-auto"},
		Message:  "auto task",
	}
	if err := repo.Create(ctx, autoTask); err != nil {
		t.Fatalf("create auto task failed: %v", err)
	}
	if autoTask.ID == "" || autoTask.CreatedAt.IsZero() {
		t.Fatalf("expected create to auto-fill id/created_at, got %+v", autoTask)
	}

	if err := repo.CreateBatch(ctx, []*model.Task{}); err != nil {
		t.Fatalf("create empty batch should not fail: %v", err)
	}

	groupID := "group-a"
	staleHeartbeat := now.Add(-2 * time.Hour)
	staleStartedAt := now.Add(-3 * time.Hour)
	batchTasks := []*model.Task{
		{
			ID:        "pending-high",
			Type:      model.TaskTypeAnalyzeBook,
			UniqueID:  "p-high",
			Priority:  model.TaskPriorityHighestValue,
			GroupID:   &groupID,
			Status:    model.TaskStatusPending,
			Data:      model.JsonMap{"bookId": "book-high"},
			Message:   "high priority pending",
			CreatedAt: now.Add(-5 * time.Minute),
		},
		{
			ID:        "pending-low",
			Type:      model.TaskTypeAnalyzeBook,
			UniqueID:  "p-low",
			Priority:  model.TaskPriorityLowValue,
			GroupID:   &groupID,
			Status:    model.TaskStatusPending,
			Data:      model.JsonMap{"bookId": "book-low"},
			Message:   "low priority pending",
			CreatedAt: now.Add(-4 * time.Minute),
		},
		{
			ID:            "running-stale",
			Type:          model.TaskTypeRefreshBookMetadata,
			UniqueID:      "running-stale",
			Priority:      model.TaskPriorityHighValue,
			Status:        model.TaskStatusRunning,
			Data:          model.JsonMap{"bookId": "book-stale"},
			Message:       "stale running",
			CreatedAt:     now.Add(-3 * time.Minute),
			StartedAt:     &staleStartedAt,
			OwnerID:       "stale-owner",
			LastHeartbeat: &staleHeartbeat,
		},
		{
			ID:        "completed-task",
			Type:      model.TaskTypeDeleteBook,
			UniqueID:  "completed",
			Priority:  model.TaskPriorityDefaultValue,
			Status:    model.TaskStatusCompleted,
			Data:      model.JsonMap{"bookId": "book-completed"},
			Message:   "completed",
			CreatedAt: now.Add(-2 * time.Minute),
		},
		{
			ID:        "failed-task",
			Type:      model.TaskTypeDeleteSeries,
			UniqueID:  "failed",
			Priority:  model.TaskPriorityDefaultValue,
			Status:    model.TaskStatusFailed,
			Data:      model.JsonMap{"seriesId": "series-failed"},
			Message:   "failed",
			CreatedAt: now.Add(-1 * time.Minute),
		},
		{
			ID:        "cancelled-task",
			Type:      model.TaskTypeUpgradeIndex,
			UniqueID:  "cancelled",
			Priority:  model.TaskPriorityDefaultValue,
			Status:    model.TaskStatusCancelled,
			Data:      model.JsonMap{"index": "cancelled"},
			Message:   "cancelled",
			CreatedAt: now,
		},
	}
	if err := repo.CreateBatch(ctx, batchTasks); err != nil {
		t.Fatalf("create batch failed: %v", err)
	}

	pendingTopTwo, err := repo.FindPending(ctx, 2)
	if err != nil {
		t.Fatalf("find pending failed: %v", err)
	}
	if len(pendingTopTwo) != 2 || pendingTopTwo[0].ID != "pending-high" || pendingTopTwo[1].ID != autoTask.ID {
		t.Fatalf("unexpected pending ordering: %+v", pendingTopTwo)
	}

	allPending, err := repo.FindByStatus(ctx, model.TaskStatusPending)
	if err != nil {
		t.Fatalf("find by status pending failed: %v", err)
	}
	if len(allPending) != 3 {
		t.Fatalf("unexpected pending tasks count: got %d, want 3", len(allPending))
	}

	groupTasks, err := repo.FindByGroupID(ctx, groupID)
	if err != nil {
		t.Fatalf("find by group id failed: %v", err)
	}
	if len(groupTasks) != 2 {
		t.Fatalf("unexpected group task count: got %d, want 2", len(groupTasks))
	}

	statusCounts, err := repo.CountByStatus(ctx)
	if err != nil {
		t.Fatalf("count by status failed: %v", err)
	}
	if statusCounts[model.TaskStatusPending] != 3 || statusCounts[model.TaskStatusRunning] != 1 || statusCounts[model.TaskStatusCompleted] != 1 || statusCounts[model.TaskStatusFailed] != 1 || statusCounts[model.TaskStatusCancelled] != 1 {
		t.Fatalf("unexpected status counts: %+v", statusCounts)
	}

	typeCounts, err := repo.CountByType(ctx)
	if err != nil {
		t.Fatalf("count by type failed: %v", err)
	}
	if typeCounts[string(model.TaskTypeAnalyzeBook)] != 2 || typeCounts[string(model.TaskTypeScanLibrary)] != 1 {
		t.Fatalf("unexpected type counts: %+v", typeCounts)
	}

	autoTask.Status = model.TaskStatusPending
	autoTask.Priority = model.TaskPriorityHighValue
	autoTask.Message = "updated while pending"
	if err := repo.Update(ctx, autoTask); err != nil {
		t.Fatalf("update auto task failed: %v", err)
	}

	updatedAutoTask, err := repo.FindByID(ctx, autoTask.ID)
	if err != nil {
		t.Fatalf("find updated auto task failed: %v", err)
	}
	if updatedAutoTask == nil || updatedAutoTask.Status != model.TaskStatusPending || updatedAutoTask.Priority != model.TaskPriorityHighValue {
		t.Fatalf("unexpected updated auto task: %+v", updatedAutoTask)
	}

	claimed, err := repo.ClaimPending(ctx, "claimer-owner", 1)
	if err != nil {
		t.Fatalf("claim pending failed: %v", err)
	}
	if len(claimed) != 1 || claimed[0].ID != "pending-high" || claimed[0].Status != model.TaskStatusRunning || claimed[0].OwnerID != "claimer-owner" {
		t.Fatalf("unexpected claimed tasks: %+v", claimed)
	}

	if matched, err := repo.HeartbeatLeases(ctx, nil); err != nil || len(matched) != 0 {
		t.Fatalf("empty heartbeat failed: %v, %+v", err, matched)
	}
	if matched, err := repo.HeartbeatLeases(ctx, []model.TaskLease{claimed[0].Lease()}); err != nil || len(matched) != 1 {
		t.Fatalf("heartbeat failed: %v, %+v", err, matched)
	}

	claimedTaskAfterHeartbeat, err := repo.FindByID(ctx, "pending-high")
	if err != nil {
		t.Fatalf("find claimed task after heartbeat failed: %v", err)
	}
	if claimedTaskAfterHeartbeat == nil || claimedTaskAfterHeartbeat.LastHeartbeat == nil {
		t.Fatalf("expected heartbeat to be set, got %+v", claimedTaskAfterHeartbeat)
	}

	recoveredCount, err := repo.RecoverStale(ctx, 30*time.Minute)
	if err != nil {
		t.Fatalf("recover stale failed: %v", err)
	}
	if recoveredCount != 1 {
		t.Fatalf("unexpected recovered stale count: got %d, want 1", recoveredCount)
	}

	recoveredTask, err := repo.FindByID(ctx, "running-stale")
	if err != nil {
		t.Fatalf("find recovered stale task failed: %v", err)
	}
	if recoveredTask == nil || recoveredTask.Status != model.TaskStatusPending || recoveredTask.OwnerID != "" || recoveredTask.LastHeartbeat != nil || recoveredTask.StartedAt != nil {
		t.Fatalf("unexpected recovered task state: %+v", recoveredTask)
	}

	releasedClaimed, err := repo.ReleaseLeased(ctx, claimed[0].Lease())
	if err != nil {
		t.Fatalf("release claimed task failed: %v", err)
	}
	if !releasedClaimed {
		t.Fatal("claimed task was not released")
	}

	deletedCompleted, err := repo.DeleteCompleted(ctx)
	if err != nil {
		t.Fatalf("delete completed tasks failed: %v", err)
	}
	if deletedCompleted != 3 {
		t.Fatalf("unexpected deleted completed count: got %d, want 3", deletedCompleted)
	}

	deletedPending, err := repo.DeleteAllWithoutOwner(ctx)
	if err != nil {
		t.Fatalf("delete all pending without owner failed: %v", err)
	}
	if deletedPending != 4 {
		t.Fatalf("unexpected deleted pending count: got %d, want 4", deletedPending)
	}

	if err := repo.Create(ctx, &model.Task{
		ID:        "delete-target",
		Type:      model.TaskTypeHashBook,
		UniqueID:  "delete-target",
		Priority:  model.TaskPriorityDefaultValue,
		Status:    model.TaskStatusPending,
		Data:      model.JsonMap{"bookId": "delete"},
		Message:   "to be deleted",
		CreatedAt: now.Add(1 * time.Minute),
	}); err != nil {
		t.Fatalf("create delete target task failed: %v", err)
	}

	if err := repo.Delete(ctx, "delete-target"); err != nil {
		t.Fatalf("delete task by id failed: %v", err)
	}

	missingTask, err := repo.FindByID(ctx, "delete-target")
	if err != nil {
		t.Fatalf("find deleted task failed: %v", err)
	}
	if missingTask != nil {
		t.Fatalf("expected nil for deleted task, got %+v", missingTask)
	}
}
