package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func TestSyncPointRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableSyncPoint)

	ctx := context.Background()
	repoAny := NewSyncPointRepository(db)
	repo, ok := repoAny.(*SyncPointRepositoryImpl)
	if !ok {
		t.Fatalf("unexpected sync point repository type: %T", repoAny)
	}

	now := time.Now().UTC().Truncate(time.Second)
	sp1 := &model.SyncPoint{
		ID:          "sp-1",
		UserID:      "user-1",
		ApiKeyID:    ptr("api-key-1"),
		CreatedDate: now.Add(-2 * time.Hour),
	}
	sp2 := &model.SyncPoint{
		ID:          "sp-2",
		UserID:      "user-1",
		ApiKeyID:    nil,
		CreatedDate: now.Add(-1 * time.Hour),
	}
	sp3 := &model.SyncPoint{
		ID:          "sp-3",
		UserID:      "user-2",
		ApiKeyID:    ptr("api-key-2"),
		CreatedDate: now,
	}

	if err := repo.Create(ctx, sp1); err != nil {
		t.Fatalf("create sync point sp-1 failed: %v", err)
	}
	if err := repo.Create(ctx, sp2); err != nil {
		t.Fatalf("create sync point sp-2 failed: %v", err)
	}
	if err := repo.Create(ctx, sp3); err != nil {
		t.Fatalf("create sync point sp-3 failed: %v", err)
	}

	found, err := repo.FindByID(ctx, "sp-1")
	if err != nil {
		t.Fatalf("find by id failed: %v", err)
	}
	if found == nil || found.UserID != "user-1" || found.ApiKeyID == nil || *found.ApiKeyID != "api-key-1" {
		t.Fatalf("unexpected sync point by id: %+v", found)
	}

	missing, err := repo.FindByID(ctx, "missing")
	if err != nil {
		t.Fatalf("find missing by id failed: %v", err)
	}
	if missing != nil {
		t.Fatalf("expected nil for missing sync point, got %+v", missing)
	}

	userOnePoints, err := repo.FindByUserID(ctx, "user-1")
	if err != nil {
		t.Fatalf("find by user id failed: %v", err)
	}
	if len(userOnePoints) != 2 {
		t.Fatalf("unexpected sync points for user-1: %+v", userOnePoints)
	}

	latest, err := repo.FindLatestByUserID(ctx, "user-1")
	if err != nil {
		t.Fatalf("find latest by user id failed: %v", err)
	}
	if latest == nil || latest.ID != "sp-2" {
		t.Fatalf("unexpected latest sync point for user-1: %+v", latest)
	}

	missingLatest, err := repo.FindLatestByUserID(ctx, "missing-user")
	if err != nil {
		t.Fatalf("find latest for missing user failed: %v", err)
	}
	if missingLatest != nil {
		t.Fatalf("expected nil latest for missing user, got %+v", missingLatest)
	}

	if err := repo.Delete(ctx, "sp-1"); err != nil {
		t.Fatalf("delete sync point by id failed: %v", err)
	}
	afterDeleteByID, err := repo.FindByUserID(ctx, "user-1")
	if err != nil {
		t.Fatalf("find by user id after delete by id failed: %v", err)
	}
	if len(afterDeleteByID) != 1 || afterDeleteByID[0].ID != "sp-2" {
		t.Fatalf("unexpected user-1 sync points after delete by id: %+v", afterDeleteByID)
	}

	if err := repo.DeleteByUserID(ctx, "user-1"); err != nil {
		t.Fatalf("delete by user id failed: %v", err)
	}
	afterDeleteByUser, err := repo.FindByUserID(ctx, "user-1")
	if err != nil {
		t.Fatalf("find by user id after delete by user failed: %v", err)
	}
	if len(afterDeleteByUser) != 0 {
		t.Fatalf("expected no sync points for user-1 after delete by user, got %+v", afterDeleteByUser)
	}
}
