package postgres

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/storage"
)

func TestThumbnailBookRepository_TypeAndStorageCleanup_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableThumbnailBook)

	ctx := context.Background()
	seedThumbnailOwnerRows(t, db, "book", "book-1", "book-2")
	baseDir := t.TempDir()
	st := storage.NewFilesystemThumbnailStorage(baseDir)

	repoAny := NewThumbnailBookRepository(db, st)
	repo, ok := repoAny.(*ThumbnailBookRepositoryImpl)
	if !ok {
		t.Fatalf("unexpected thumbnail book repo type: %T", repoAny)
	}

	userThumb := &model.ThumbnailBook{
		ID:        "tb-user-1",
		BookID:    "book-1",
		Thumbnail: []byte("hello"),
		Type:      model.ThumbnailBookTypeUserUploaded,
		Selected:  true,
		MediaType: "image/jpeg",
	}
	if err := repo.Create(ctx, userThumb); err != nil {
		t.Fatalf("create user thumbnail failed: %v", err)
	}
	if userThumb.URL == nil || *userThumb.URL == "" {
		t.Fatalf("expected URL to be set by storage save")
	}
	if _, err := os.Stat(*userThumb.URL); err != nil {
		t.Fatalf("expected thumbnail file to exist, stat err: %v", err)
	}

	gotUser, err := repo.FindByID(ctx, userThumb.ID)
	if err != nil {
		t.Fatalf("find user thumbnail failed: %v", err)
	}
	if gotUser == nil {
		t.Fatalf("expected user thumbnail to be found")
	}
	if gotUser.Type != model.ThumbnailBookTypeUserUploaded {
		t.Fatalf("expected type %s, got %s", model.ThumbnailBookTypeUserUploaded, gotUser.Type)
	}

	if err := repo.DeleteByBookIDs(ctx, []string{userThumb.BookID}); err != nil {
		t.Fatalf("delete by book ids failed: %v", err)
	}
	if _, err := os.Stat(*userThumb.URL); !os.IsNotExist(err) {
		t.Fatalf("expected cached thumbnail file to be deleted, stat err: %v", err)
	}

	sidecarPath := filepath.Join(t.TempDir(), "cover.jpg")
	if err := os.WriteFile(sidecarPath, []byte("sidecar"), 0o644); err != nil {
		t.Fatalf("write sidecar file: %v", err)
	}

	sidecarThumb := &model.ThumbnailBook{
		ID:        "tb-sidecar-1",
		BookID:    "book-2",
		URL:       &sidecarPath,
		Type:      model.ThumbnailBookTypeSidecar,
		Selected:  true,
		MediaType: "image/jpeg",
	}
	if err := repo.Create(ctx, sidecarThumb); err != nil {
		t.Fatalf("create sidecar thumbnail failed: %v", err)
	}

	gotSidecar, err := repo.FindByID(ctx, sidecarThumb.ID)
	if err != nil {
		t.Fatalf("find sidecar thumbnail failed: %v", err)
	}
	if gotSidecar == nil {
		t.Fatalf("expected sidecar thumbnail to be found")
	}
	if gotSidecar.Type != model.ThumbnailBookTypeSidecar {
		t.Fatalf("expected type %s, got %s", model.ThumbnailBookTypeSidecar, gotSidecar.Type)
	}

	if err := repo.DeleteByBookIDs(ctx, []string{sidecarThumb.BookID}); err != nil {
		t.Fatalf("delete sidecar thumbnail failed: %v", err)
	}
	if _, err := os.Stat(sidecarPath); err != nil {
		t.Fatalf("expected sidecar file to remain, stat err: %v", err)
	}
}

func TestThumbnailSeriesRepository_TypeAndStorageCleanup_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableThumbnailSeries)

	ctx := context.Background()
	seedThumbnailOwnerRows(t, db, "series", "series-1", "series-2")
	baseDir := t.TempDir()
	st := storage.NewFilesystemThumbnailStorage(baseDir)

	repoAny := NewThumbnailSeriesRepository(db, st)
	repo, ok := repoAny.(*ThumbnailSeriesRepositoryImpl)
	if !ok {
		t.Fatalf("unexpected thumbnail series repo type: %T", repoAny)
	}

	userThumb := &model.ThumbnailSeries{
		ID:        "ts-user-1",
		SeriesID:  "series-1",
		Thumbnail: []byte("hello"),
		Type:      model.ThumbnailSeriesTypeUserUploaded,
		Selected:  true,
		MediaType: "image/jpeg",
	}
	if err := repo.Create(ctx, userThumb); err != nil {
		t.Fatalf("create user series thumbnail failed: %v", err)
	}
	if userThumb.URL == nil || *userThumb.URL == "" {
		t.Fatalf("expected URL to be set by storage save")
	}
	if _, err := os.Stat(*userThumb.URL); err != nil {
		t.Fatalf("expected thumbnail file to exist, stat err: %v", err)
	}

	gotUser, err := repo.FindByID(ctx, userThumb.ID)
	if err != nil {
		t.Fatalf("find user series thumbnail failed: %v", err)
	}
	if gotUser == nil {
		t.Fatalf("expected user series thumbnail to be found")
	}
	if gotUser.Type != model.ThumbnailSeriesTypeUserUploaded {
		t.Fatalf("expected type %s, got %s", model.ThumbnailSeriesTypeUserUploaded, gotUser.Type)
	}

	if err := repo.DeleteBySeriesID(ctx, userThumb.SeriesID); err != nil {
		t.Fatalf("delete by series id failed: %v", err)
	}
	if _, err := os.Stat(*userThumb.URL); !os.IsNotExist(err) {
		t.Fatalf("expected cached series thumbnail file to be deleted, stat err: %v", err)
	}

	sidecarPath := filepath.Join(t.TempDir(), "cover.jpg")
	if err := os.WriteFile(sidecarPath, []byte("sidecar"), 0o644); err != nil {
		t.Fatalf("write sidecar file: %v", err)
	}

	sidecarThumb := &model.ThumbnailSeries{
		ID:        "ts-sidecar-1",
		SeriesID:  "series-2",
		URL:       &sidecarPath,
		Type:      model.ThumbnailSeriesTypeSidecar,
		Selected:  true,
		MediaType: "image/jpeg",
	}
	if err := repo.Create(ctx, sidecarThumb); err != nil {
		t.Fatalf("create sidecar series thumbnail failed: %v", err)
	}

	gotSidecar, err := repo.FindByID(ctx, sidecarThumb.ID)
	if err != nil {
		t.Fatalf("find sidecar series thumbnail failed: %v", err)
	}
	if gotSidecar == nil {
		t.Fatalf("expected sidecar series thumbnail to be found")
	}
	if gotSidecar.Type != model.ThumbnailSeriesTypeSidecar {
		t.Fatalf("expected type %s, got %s", model.ThumbnailSeriesTypeSidecar, gotSidecar.Type)
	}

	if err := repo.DeleteBySeriesID(ctx, sidecarThumb.SeriesID); err != nil {
		t.Fatalf("delete sidecar series thumbnail failed: %v", err)
	}
	if _, err := os.Stat(sidecarPath); err != nil {
		t.Fatalf("expected sidecar file to remain, stat err: %v", err)
	}
}
