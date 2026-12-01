package postgres

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/storage"
	"github.com/stretchr/testify/require"
)

func TestThumbnailSidecar_ManagedCacheIsolationAndCleanup_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	for index, kind := range []string{"books", "series"} {
		for _, scenario := range []string{"owned cache", "other ID", "other kind", "cross-kind shared", "empty ID cache", "original source"} {
			t.Run(kind+"/"+scenario, func(t *testing.T) {
				truncateTables(t, db, "thumbnail_book", "thumbnail_series", "thumbnail_collection", "thumbnail_readlist")
				seedThumbnailOwnerRows(t, db, "book", "sidecar-A", "sidecar-B")
				seedThumbnailOwnerRows(t, db, "series", "sidecar-A", "sidecar-B")
				root := t.TempDir()
				st := storage.NewFilesystemThumbnailStorage(root)
				adapters := thumbnailIntegrationAdapters(db, root)
				adapter, peer := adapters[index], adapters[1-index]
				bookRepo := NewThumbnailBookRepository(db, st)
				seriesRepo := NewThumbnailSeriesRepository(db, st)
				svc := service.NewThumbnailServiceWithStorage(nil, nil, nil, bookRepo, seriesRepo, nil, nil, nil, nil, nil, nil, st)
				record := &thumbnailRecord{ID: "record", OwnerID: "sidecar-A", Type: "SIDECAR", MediaType: "image/jpeg", Selected: true}
				expected := []byte("private cache")
				switch scenario {
				case "owned cache", "cross-kind shared":
					record.Thumbnail = expected
				case "other ID", "other kind":
					foreign := &thumbnailRecord{ID: "foreign", OwnerID: "sidecar-B", Type: "SIDECAR", MediaType: "image/jpeg", Selected: true, Thumbnail: expected}
					cacheAdapter := adapter
					if scenario == "other kind" {
						cacheAdapter = peer
						foreign.ID = record.ID
					}
					require.NoError(t, cacheAdapter.create(ctx, foreign))
					record.URL = foreign.URL
				case "empty ID cache":
					path := filepath.Join(root, kind, ".jpg")
					require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
					require.NoError(t, os.WriteFile(path, expected, 0644))
					record.URL = &path
				case "original source":
					path := filepath.Join(t.TempDir(), "cover.jpg")
					expected = []byte("original source")
					require.NoError(t, os.WriteFile(path, expected, 0644))
					record.URL = &path
				}
				require.NoError(t, adapter.create(ctx, record))
				if scenario == "cross-kind shared" {
					require.NoError(t, peer.create(ctx, &thumbnailRecord{ID: "peer-reference", OwnerID: "sidecar-B", Type: "SIDECAR", MediaType: "image/jpeg", URL: record.URL, Selected: true}))
				}
				before := thumbnailSnapshot(t, adapter.p, "sidecar-A", "sidecar-B")
				var data []byte
				var err error
				if kind == "books" {
					data, _, err = svc.GetBookThumbnailByID(ctx, "sidecar-A", record.ID)
				} else {
					data, _, err = svc.GetSeriesThumbnailByID(ctx, "sidecar-A", record.ID)
				}
				if scenario == "owned cache" || scenario == "original source" {
					require.NoError(t, err)
					require.Equal(t, expected, data)
				} else {
					require.ErrorIs(t, err, model.ErrThumbnailNotFound)
					require.Empty(t, data)
				}
				require.Equal(t, before, thumbnailSnapshot(t, adapter.p, "sidecar-A", "sidecar-B"))
				if kind == "books" {
					err = svc.DeleteBookThumbnail(ctx, "sidecar-A", record.ID)
				} else {
					err = svc.DeleteSeriesThumbnail(ctx, "sidecar-A", record.ID)
				}
				require.NoError(t, err)
				if scenario == "owned cache" {
					require.NoFileExists(t, *record.URL)
				} else {
					content, err := os.ReadFile(*record.URL)
					require.NoError(t, err)
					require.Equal(t, expected, content)
				}
			})
		}
	}
}

func TestThumbnailSidecar_KnownRollbackCleansManagedUpload_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	for _, adapter := range thumbnailIntegrationAdapters(db, t.TempDir())[:2] {
		t.Run(adapter.p.kind, func(t *testing.T) {
			p := adapter.p
			truncateTables(t, db, p.table)
			seedThumbnailOwnerRows(t, db, p.ownerTable, "sidecar-rollback-owner")
			old := &thumbnailRecord{OwnerID: "sidecar-rollback-owner", Type: "SIDECAR", Thumbnail: []byte("old bytes"), MediaType: "image/jpeg", Selected: true}
			require.NoError(t, adapter.create(ctx, old))
			before := thumbnailSnapshot(t, p, old.OwnerID)
			_, err := db.ExecContext(ctx, "ALTER TABLE "+p.table+" ADD CONSTRAINT sidecar_test_insert_failure CHECK (media_type <> 'fail')")
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := db.ExecContext(ctx, "ALTER TABLE "+p.table+" DROP CONSTRAINT sidecar_test_insert_failure")
				require.NoError(t, err)
			})
			failed := &thumbnailRecord{OwnerID: old.OwnerID, Type: "SIDECAR", Thumbnail: []byte("new bytes"), MediaType: "fail", Selected: true}
			require.Error(t, adapter.create(ctx, failed))
			require.NoFileExists(t, *failed.URL)
			require.Equal(t, before, thumbnailSnapshot(t, p, old.OwnerID))
			content, err := os.ReadFile(*old.URL)
			require.NoError(t, err)
			require.Equal(t, []byte("old bytes"), content)
		})
	}
}

func TestThumbnailSeries_DeleteSelectedUsesOwnerTransaction_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "thumbnail_series")
	ctx := context.Background()
	seedThumbnailOwnerRows(t, db, "series", "thumbnail-selected-A", "thumbnail-selected-B")
	st := storage.NewFilesystemThumbnailStorage(t.TempDir())
	repo := NewThumbnailSeriesRepository(db, st).(*ThumbnailSeriesRepositoryImpl)
	remaining := &model.ThumbnailSeries{SeriesID: "thumbnail-selected-A", Thumbnail: []byte("remaining"), Type: model.ThumbnailSeriesTypeUserUploaded, MediaType: "image/jpeg"}
	require.NoError(t, repo.Create(ctx, remaining))
	source := filepath.Join(t.TempDir(), "cover.jpg")
	require.NoError(t, os.WriteFile(source, []byte("sidecar source"), 0644))
	selected := &model.ThumbnailSeries{SeriesID: "thumbnail-selected-A", URL: &source, Type: model.ThumbnailSeriesTypeSidecar, MediaType: "image/jpeg", Selected: true}
	require.NoError(t, repo.Create(ctx, selected))
	other := &model.ThumbnailSeries{SeriesID: "thumbnail-selected-B", Thumbnail: []byte("other owner"), Type: model.ThumbnailSeriesTypeUserUploaded, MediaType: "image/jpeg", Selected: true}
	require.NoError(t, repo.Create(ctx, other))
	deleted, err := repo.DeleteSelectedBySeriesID(ctx, selected.SeriesID)
	require.NoError(t, err)
	require.Equal(t, selected.ID, deleted.ID)
	require.FileExists(t, source)
	got, err := repo.FindSelectedBySeriesID(ctx, selected.SeriesID)
	require.NoError(t, err)
	require.Equal(t, remaining.ID, got.ID)
	peer, err := repo.FindSelectedBySeriesID(ctx, other.SeriesID)
	require.NoError(t, err)
	require.Equal(t, other.ID, peer.ID)
	_, err = repo.DeleteSelectedBySeriesID(ctx, selected.SeriesID)
	require.NoError(t, err)
	require.NoFileExists(t, *remaining.URL)
	_, err = repo.DeleteSelectedBySeriesID(ctx, selected.SeriesID)
	require.ErrorIs(t, err, model.ErrThumbnailNotFound)
	peer, err = repo.FindSelectedBySeriesID(ctx, other.SeriesID)
	require.NoError(t, err)
	require.Equal(t, other.ID, peer.ID)
	require.FileExists(t, *other.URL)
}

func seedThumbnailOwnerRows(t *testing.T, db *database.DB, table string, ids ...string) {
	t.Helper()
	for _, id := range ids {
		result, err := db.ExecContext(context.Background(), "INSERT INTO "+table+" (id) VALUES ($1) ON CONFLICT (id) DO NOTHING", id)
		require.NoError(t, err)
		inserted, err := result.RowsAffected()
		require.NoError(t, err)
		if inserted == 1 {
			t.Cleanup(func() {
				_, err := db.ExecContext(context.Background(), "DELETE FROM "+table+" WHERE id = $1", id)
				require.NoError(t, err)
			})
		}
	}
}

type thumbnailIntegrationAdapter struct {
	p      thumbnailPersistence
	create func(context.Context, *thumbnailRecord) error
	find   func(context.Context, string, string) (*thumbnailRecord, error)
	remove func(context.Context, string, string) (*thumbnailRecord, error)
}

func thumbnailIntegrationAdapters(db *database.DB, dir string) []thumbnailIntegrationAdapter {
	st := storage.NewFilesystemThumbnailStorage(dir)
	book := NewThumbnailBookRepository(db, st).(*ThumbnailBookRepositoryImpl)
	series := NewThumbnailSeriesRepository(db, st).(*ThumbnailSeriesRepositoryImpl)
	collection := NewThumbnailCollectionRepository(db, st).(*ThumbnailCollectionRepositoryImpl)
	readlist := NewThumbnailReadListRepository(db, st).(*ThumbnailReadListRepositoryImpl)
	return []thumbnailIntegrationAdapter{
		{p: book.persistence(), create: func(ctx context.Context, row *thumbnailRecord) error {
			thumbnail := bookThumbnail(row)
			err := book.Create(ctx, thumbnail)
			*row = *bookThumbnailRecord(thumbnail)
			return err
		}, find: func(ctx context.Context, owner, id string) (*thumbnailRecord, error) {
			thumbnail, err := book.FindByIDAndBookID(ctx, owner, id)
			if thumbnail == nil {
				return nil, err
			}
			return bookThumbnailRecord(thumbnail), err
		}, remove: func(ctx context.Context, owner, id string) (*thumbnailRecord, error) {
			thumbnail, err := book.DeleteByIDAndBookID(ctx, owner, id)
			if thumbnail == nil {
				return nil, err
			}
			return bookThumbnailRecord(thumbnail), err
		}},
		{p: series.persistence(), create: func(ctx context.Context, row *thumbnailRecord) error {
			thumbnail := seriesThumbnail(row)
			err := series.Create(ctx, thumbnail)
			*row = *seriesThumbnailRecord(thumbnail)
			return err
		}, find: func(ctx context.Context, owner, id string) (*thumbnailRecord, error) {
			thumbnail, err := series.FindByIDAndSeriesID(ctx, owner, id)
			if thumbnail == nil {
				return nil, err
			}
			return seriesThumbnailRecord(thumbnail), err
		}, remove: func(ctx context.Context, owner, id string) (*thumbnailRecord, error) {
			thumbnail, err := series.DeleteByIDAndSeriesID(ctx, owner, id)
			if thumbnail == nil {
				return nil, err
			}
			return seriesThumbnailRecord(thumbnail), err
		}},
		{p: collection.persistence(), create: func(ctx context.Context, row *thumbnailRecord) error {
			thumbnail := collectionThumbnail(row)
			err := collection.Create(ctx, thumbnail)
			*row = *collectionThumbnailRecord(thumbnail)
			return err
		}, find: func(ctx context.Context, owner, id string) (*thumbnailRecord, error) {
			thumbnail, err := collection.FindByIDAndCollectionID(ctx, owner, id)
			if thumbnail == nil {
				return nil, err
			}
			return collectionThumbnailRecord(thumbnail), err
		}, remove: func(ctx context.Context, owner, id string) (*thumbnailRecord, error) {
			thumbnail, err := collection.DeleteByIDAndCollectionID(ctx, owner, id)
			if thumbnail == nil {
				return nil, err
			}
			return collectionThumbnailRecord(thumbnail), err
		}},
		{p: readlist.persistence(), create: func(ctx context.Context, row *thumbnailRecord) error {
			thumbnail := readListThumbnail(row)
			err := readlist.Create(ctx, thumbnail)
			*row = *readListThumbnailRecord(thumbnail)
			return err
		}, find: func(ctx context.Context, owner, id string) (*thumbnailRecord, error) {
			thumbnail, err := readlist.FindByIDAndReadListID(ctx, owner, id)
			if thumbnail == nil {
				return nil, err
			}
			return readListThumbnailRecord(thumbnail), err
		}, remove: func(ctx context.Context, owner, id string) (*thumbnailRecord, error) {
			thumbnail, err := readlist.DeleteByIDAndReadListID(ctx, owner, id)
			if thumbnail == nil {
				return nil, err
			}
			return readListThumbnailRecord(thumbnail), err
		}},
	}
}

func thumbnailSnapshot(t *testing.T, p thumbnailPersistence, owners ...string) []*thumbnailRecord {
	t.Helper()
	ctx := context.Background()
	var rows []*thumbnailRecord
	for _, owner := range owners {
		owned, err := p.findAll(ctx, owner)
		require.NoError(t, err)
		rows = append(rows, owned...)
	}
	return rows
}

func TestThumbnailOwnership_AtomicMutationsAndStorage_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	for _, adapter := range thumbnailIntegrationAdapters(db, t.TempDir()) {
		t.Run(adapter.p.kind, func(t *testing.T) {
			p := adapter.p
			truncateTables(t, db, p.table)
			seedThumbnailOwnerRows(t, db, p.ownerTable, "thumbnail-owner-A", "thumbnail-owner-B")
			var rows []*thumbnailRecord
			for _, owner := range []string{"thumbnail-owner-A", "thumbnail-owner-B"} {
				for i := 0; i < 2; i++ {
					row := &thumbnailRecord{OwnerID: owner, Thumbnail: []byte(fmt.Sprintf("%s-%d", owner, i)), Selected: i == 0, Type: "USER_UPLOADED", MediaType: "image/jpeg"}
					require.NoError(t, adapter.create(ctx, row))
					require.NotEmpty(t, row.ID)
					require.NotNil(t, row.URL)
					rows = append(rows, row)
					loaded, err := adapter.find(ctx, owner, row.ID)
					require.NoError(t, err)
					require.Equal(t, row.Type, loaded.Type)
					require.Equal(t, owner, loaded.OwnerID)
					data, err := os.ReadFile(*loaded.URL)
					require.NoError(t, err)
					require.Equal(t, []byte(fmt.Sprintf("%s-%d", owner, i)), data)
				}
			}
			require.NotEqual(t, *rows[0].URL, *rows[2].URL)
			before := thumbnailSnapshot(t, p, "thumbnail-owner-A", "thumbnail-owner-B")
			for _, target := range []string{rows[3].ID, "missing", ""} {
				_, err := adapter.find(ctx, "thumbnail-owner-A", target)
				require.ErrorIs(t, err, model.ErrThumbnailNotFound)
				require.ErrorIs(t, p.setSelected(ctx, "thumbnail-owner-A", target), model.ErrThumbnailNotFound)
				_, err = adapter.remove(ctx, "thumbnail-owner-A", target)
				require.ErrorIs(t, err, model.ErrThumbnailNotFound)
				require.True(t, reflect.DeepEqual(before, thumbnailSnapshot(t, p, "thumbnail-owner-A", "thumbnail-owner-B")))
			}
			for index, row := range rows {
				require.FileExists(t, *row.URL)
				data, err := os.ReadFile(*row.URL)
				require.NoError(t, err)
				require.Equal(t, []byte(fmt.Sprintf("%s-%d", row.OwnerID, index%2)), data)
			}

			_, err := db.ExecContext(ctx, "ALTER TABLE "+p.table+" ADD CONSTRAINT thumbnail_test_insert_failure CHECK (media_type <> 'fail')")
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := db.ExecContext(ctx, "ALTER TABLE "+p.table+" DROP CONSTRAINT thumbnail_test_insert_failure")
				require.NoError(t, err)
			})
			failed := &thumbnailRecord{OwnerID: "thumbnail-owner-A", Thumbnail: []byte("failed new upload"), Selected: true, Type: "USER_UPLOADED", MediaType: "fail"}
			require.Error(t, adapter.create(ctx, failed))
			require.NoFileExists(t, *failed.URL)
			require.Equal(t, before, thumbnailSnapshot(t, p, "thumbnail-owner-A", "thumbnail-owner-B"))
			source := filepath.Join(t.TempDir(), "sidecar.jpg")
			require.NoError(t, os.WriteFile(source, []byte("source"), 0644))
			failedSidecar := &thumbnailRecord{OwnerID: "thumbnail-owner-A", URL: &source, Selected: true, Type: "SIDECAR", MediaType: "fail"}
			require.Error(t, adapter.create(ctx, failedSidecar))
			require.FileExists(t, source)
			require.Equal(t, before, thumbnailSnapshot(t, p, "thumbnail-owner-A", "thumbnail-owner-B"))

			require.NoError(t, p.setSelected(ctx, "thumbnail-owner-A", rows[1].ID))
			deleted, err := adapter.remove(ctx, "thumbnail-owner-A", rows[1].ID)
			require.NoError(t, err)
			require.True(t, deleted.Selected)
			require.NoFileExists(t, *rows[1].URL)
			remaining, err := adapter.find(ctx, "thumbnail-owner-A", rows[0].ID)
			require.NoError(t, err)
			require.True(t, remaining.Selected)
			other, err := adapter.find(ctx, "thumbnail-owner-B", rows[2].ID)
			require.NoError(t, err)
			require.True(t, other.Selected)
		})
	}
}

func TestThumbnailOwnership_ParentLockAndConcurrentWrites_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	for _, adapter := range thumbnailIntegrationAdapters(db, t.TempDir()) {
		t.Run(adapter.p.kind, func(t *testing.T) {
			p := adapter.p
			truncateTables(t, db, p.table)
			owner := "thumbnail-concurrent-owner"
			seedThumbnailOwnerRows(t, db, p.ownerTable, owner)
			initial := &thumbnailRecord{OwnerID: owner, Thumbnail: []byte("initial"), Type: "USER_UPLOADED", MediaType: "image/jpeg", Selected: true}
			blocker, err := db.BeginTxx(ctx, nil)
			require.NoError(t, err)
			defer blocker.Rollback()
			var locked string
			require.NoError(t, blocker.GetContext(ctx, &locked, "SELECT id FROM "+p.ownerTable+" WHERE id = $1 FOR UPDATE", owner))
			finished := make(chan error, 1)
			go func() {
				finished <- adapter.create(ctx, initial)
			}()
			select {
			case err := <-finished:
				t.Fatalf("create did not wait for the parent lock: %v", err)
			case <-time.After(50 * time.Millisecond):
			}
			require.NoError(t, blocker.Commit())
			require.NoError(t, <-finished)
			require.NoError(t, adapter.create(ctx, &thumbnailRecord{OwnerID: owner, Thumbnail: []byte("waiting"), Type: "USER_UPLOADED", MediaType: "image/jpeg", Selected: true}))

			var wg sync.WaitGroup
			failures := make(chan error, 10)
			for i := 0; i < 8; i++ {
				wg.Add(1)
				go func(index int) {
					defer wg.Done()
					failures <- adapter.create(ctx, &thumbnailRecord{OwnerID: owner, Thumbnail: []byte(fmt.Sprintf("concurrent-%d", index)), Type: "USER_UPLOADED", MediaType: "image/jpeg", Selected: true})
				}(i)
			}
			wg.Add(2)
			go func() { defer wg.Done(); failures <- p.setSelected(ctx, owner, initial.ID) }()
			go func() {
				defer wg.Done()
				_, err := adapter.remove(ctx, owner, initial.ID)
				failures <- err
			}()
			wg.Wait()
			close(failures)
			for err := range failures {
				// A select which linearizes after the competing delete has no target.
				if err != nil {
					require.ErrorIs(t, err, model.ErrThumbnailNotFound)
				}
			}
			snapshot := thumbnailSnapshot(t, p, owner)
			require.Len(t, snapshot, 9)
			selected := 0
			for _, row := range snapshot {
				if row.Selected {
					selected++
				}
				require.FileExists(t, *row.URL)
			}
			require.Equal(t, 1, selected)
		})
	}
}

func TestThumbnailBook_ReplaceGeneratedRollbackAndPriority_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "thumbnail_book")
	ctx := context.Background()
	owner := "thumbnail-generated-owner"
	seedThumbnailOwnerRows(t, db, "book", owner)
	st := storage.NewFilesystemThumbnailStorage(t.TempDir())
	repo := NewThumbnailBookRepository(db, st).(*ThumbnailBookRepositoryImpl)
	old := &model.ThumbnailBook{BookID: owner, Thumbnail: []byte("old generated"), MediaType: "image/jpeg"}
	require.NoError(t, repo.ReplaceGenerated(ctx, old))
	require.True(t, old.Selected)
	_, err := db.ExecContext(ctx, "ALTER TABLE thumbnail_book ADD CONSTRAINT thumbnail_generated_failure CHECK (media_type <> 'fail')")
	require.NoError(t, err)
	defer db.ExecContext(ctx, "ALTER TABLE thumbnail_book DROP CONSTRAINT thumbnail_generated_failure")
	before := thumbnailSnapshot(t, repo.persistence(), owner)
	failed := &model.ThumbnailBook{BookID: owner, Thumbnail: []byte("new generated"), MediaType: "fail"}
	require.Error(t, repo.ReplaceGenerated(ctx, failed))
	require.Equal(t, before, thumbnailSnapshot(t, repo.persistence(), owner))
	require.FileExists(t, *old.URL)
	require.NoFileExists(t, *failed.URL)

	uploaded := &model.ThumbnailBook{BookID: owner, Thumbnail: []byte("user selected"), Type: model.ThumbnailBookTypeUserUploaded, MediaType: "image/jpeg", Selected: true}
	require.NoError(t, repo.Create(ctx, uploaded))
	replacement := &model.ThumbnailBook{BookID: owner, Thumbnail: []byte("new generated"), MediaType: "image/jpeg"}
	require.NoError(t, repo.ReplaceGenerated(ctx, replacement))
	require.False(t, replacement.Selected)
	selected, err := repo.FindSelectedByBookID(ctx, owner)
	require.NoError(t, err)
	require.Equal(t, uploaded.ID, selected.ID)
	require.NoFileExists(t, *old.URL)
	require.FileExists(t, *uploaded.URL)
	require.FileExists(t, *replacement.URL)
}

func TestThumbnailOwnership_HistoricalURLCleanupIsConservative_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "thumbnail_book", "thumbnail_series", "thumbnail_collection", "thumbnail_readlist")
	ctx := context.Background()
	adapters := thumbnailIntegrationAdapters(db, t.TempDir())
	for _, adapter := range adapters {
		t.Run(adapter.p.kind, func(t *testing.T) {
			p := adapter.p
			seedThumbnailOwnerRows(t, db, p.ownerTable, "thumbnail-legacy-A", "thumbnail-legacy-B")
			a := &thumbnailRecord{OwnerID: "thumbnail-legacy-A", Thumbnail: []byte("shared"), MediaType: "image/jpeg", Type: "USER_UPLOADED", Selected: true}
			require.NoError(t, adapter.create(ctx, a))
			b := &thumbnailRecord{OwnerID: "thumbnail-legacy-B", URL: a.URL, MediaType: "image/jpeg", Type: "USER_UPLOADED", Selected: true}
			require.NoError(t, adapter.create(ctx, b))
			shared, err := p.hasOtherURLReference(ctx, *a.URL, a.ID)
			require.NoError(t, err)
			require.True(t, shared)
			_, err = adapter.remove(ctx, a.OwnerID, a.ID)
			require.NoError(t, err)
			require.FileExists(t, *a.URL)
			_, err = adapter.remove(ctx, b.OwnerID, b.ID)
			require.NoError(t, err)
			require.FileExists(t, *a.URL) // B cannot claim A's ID path.

			source := filepath.Join(t.TempDir(), "cover.jpg")
			require.NoError(t, os.WriteFile(source, []byte("original sidecar"), 0644))
			sidecar := &thumbnailRecord{OwnerID: "thumbnail-legacy-A", URL: &source, MediaType: "image/jpeg", Type: "SIDECAR", Selected: true}
			require.NoError(t, adapter.create(ctx, sidecar))
			_, err = adapter.remove(ctx, sidecar.OwnerID, sidecar.ID)
			require.NoError(t, err)
			require.FileExists(t, source)
		})
	}
}

func TestThumbnailOwnership_DeleteSelectedBookCollectionReadList_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()

	t.Run("book", func(t *testing.T) {
		truncateTables(t, db, "thumbnail_book")
		seedThumbnailOwnerRows(t, db, "book", "book-owner-A", "book-owner-B")
		st := storage.NewFilesystemThumbnailStorage(t.TempDir())
		repo := NewThumbnailBookRepository(db, st).(*ThumbnailBookRepositoryImpl)
		remaining := &model.ThumbnailBook{BookID: "book-owner-A", Thumbnail: []byte("remaining"), Type: model.ThumbnailBookTypeUserUploaded, MediaType: "image/jpeg"}
		require.NoError(t, repo.Create(ctx, remaining))
		selected := &model.ThumbnailBook{BookID: "book-owner-A", Thumbnail: []byte("selected"), Type: model.ThumbnailBookTypeUserUploaded, MediaType: "image/jpeg", Selected: true}
		require.NoError(t, repo.Create(ctx, selected))
		other := &model.ThumbnailBook{BookID: "book-owner-B", Thumbnail: []byte("other owner"), Type: model.ThumbnailBookTypeUserUploaded, MediaType: "image/jpeg", Selected: true}
		require.NoError(t, repo.Create(ctx, other))

		deleted, err := repo.DeleteSelectedByBookID(ctx, "book-owner-A")
		require.NoError(t, err)
		require.Equal(t, selected.ID, deleted.ID)
		// Reselection falls back to the remaining thumbnail; the other owner is untouched.
		got, err := repo.FindSelectedByBookID(ctx, "book-owner-A")
		require.NoError(t, err)
		require.Equal(t, remaining.ID, got.ID)
		peer, err := repo.FindSelectedByBookID(ctx, "book-owner-B")
		require.NoError(t, err)
		require.Equal(t, other.ID, peer.ID)

		_, err = repo.DeleteSelectedByBookID(ctx, "book-owner-A")
		require.NoError(t, err)
		_, err = repo.DeleteSelectedByBookID(ctx, "book-owner-A")
		require.ErrorIs(t, err, model.ErrThumbnailNotFound)
	})

	t.Run("collection", func(t *testing.T) {
		truncateTables(t, db, "thumbnail_collection")
		seedThumbnailOwnerRows(t, db, "collection", "collection-owner-A", "collection-owner-B")
		st := storage.NewFilesystemThumbnailStorage(t.TempDir())
		repo := NewThumbnailCollectionRepository(db, st).(*ThumbnailCollectionRepositoryImpl)
		remaining := &model.ThumbnailCollection{CollectionID: "collection-owner-A", Thumbnail: []byte("remaining"), Type: model.ThumbnailCollectionTypeUserUploaded, MediaType: "image/jpeg"}
		require.NoError(t, repo.Create(ctx, remaining))
		selected := &model.ThumbnailCollection{CollectionID: "collection-owner-A", Thumbnail: []byte("selected"), Type: model.ThumbnailCollectionTypeUserUploaded, MediaType: "image/jpeg", Selected: true}
		require.NoError(t, repo.Create(ctx, selected))
		other := &model.ThumbnailCollection{CollectionID: "collection-owner-B", Thumbnail: []byte("other owner"), Type: model.ThumbnailCollectionTypeUserUploaded, MediaType: "image/jpeg", Selected: true}
		require.NoError(t, repo.Create(ctx, other))

		deleted, err := repo.DeleteSelectedByCollectionID(ctx, "collection-owner-A")
		require.NoError(t, err)
		require.Equal(t, selected.ID, deleted.ID)
		got, err := repo.FindSelectedByCollectionID(ctx, "collection-owner-A")
		require.NoError(t, err)
		require.Equal(t, remaining.ID, got.ID)
		peer, err := repo.FindSelectedByCollectionID(ctx, "collection-owner-B")
		require.NoError(t, err)
		require.Equal(t, other.ID, peer.ID)

		_, err = repo.DeleteSelectedByCollectionID(ctx, "collection-owner-A")
		require.NoError(t, err)
		_, err = repo.DeleteSelectedByCollectionID(ctx, "collection-owner-A")
		require.ErrorIs(t, err, model.ErrThumbnailNotFound)
	})

	t.Run("readlist", func(t *testing.T) {
		truncateTables(t, db, "thumbnail_readlist")
		seedThumbnailOwnerRows(t, db, "readlist", "readlist-owner-A", "readlist-owner-B")
		st := storage.NewFilesystemThumbnailStorage(t.TempDir())
		repo := NewThumbnailReadListRepository(db, st).(*ThumbnailReadListRepositoryImpl)
		remaining := &model.ThumbnailReadList{ReadListID: "readlist-owner-A", Thumbnail: []byte("remaining"), Type: model.ThumbnailReadListTypeUserUploaded, MediaType: "image/jpeg"}
		require.NoError(t, repo.Create(ctx, remaining))
		selected := &model.ThumbnailReadList{ReadListID: "readlist-owner-A", Thumbnail: []byte("selected"), Type: model.ThumbnailReadListTypeUserUploaded, MediaType: "image/jpeg", Selected: true}
		require.NoError(t, repo.Create(ctx, selected))
		other := &model.ThumbnailReadList{ReadListID: "readlist-owner-B", Thumbnail: []byte("other owner"), Type: model.ThumbnailReadListTypeUserUploaded, MediaType: "image/jpeg", Selected: true}
		require.NoError(t, repo.Create(ctx, other))

		deleted, err := repo.DeleteSelectedByReadListID(ctx, "readlist-owner-A")
		require.NoError(t, err)
		require.Equal(t, selected.ID, deleted.ID)
		got, err := repo.FindSelectedByReadListID(ctx, "readlist-owner-A")
		require.NoError(t, err)
		require.Equal(t, remaining.ID, got.ID)
		peer, err := repo.FindSelectedByReadListID(ctx, "readlist-owner-B")
		require.NoError(t, err)
		require.Equal(t, other.ID, peer.ID)

		_, err = repo.DeleteSelectedByReadListID(ctx, "readlist-owner-A")
		require.NoError(t, err)
		_, err = repo.DeleteSelectedByReadListID(ctx, "readlist-owner-A")
		require.ErrorIs(t, err, model.ErrThumbnailNotFound)
	})
}
