package postgres

import (
	"archive/zip"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	mediainfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
	"github.com/stretchr/testify/require"
)

func TestScannerAndMedia_PreserveManualMetadataThroughFileLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name       string
		seriesScan bool
		titleLock  bool
		oneshot    bool
	}{
		{name: "library-locked", titleLock: true},
		{name: "library-unlocked-title"},
		{name: "series-locked", seriesScan: true, titleLock: true},
		{name: "series-unlocked-title", seriesScan: true},
		{name: "oneshot-library-unlocked-title", oneshot: true},
		{name: "oneshot-series-unlocked-title", seriesScan: true, oneshot: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := setupPostgresTestDB(t)
			truncateTables(t, db, dbinfra.TableScanSession, dbinfra.TableBookMetadata, dbinfra.TableMedia, dbinfra.TableBook, dbinfra.TableSeries, dbinfra.TableLibrary)
			ctx := context.Background()
			root := t.TempDir()
			bookPath := filepath.Join(root, "Series", "Book.cbz")
			mtime := time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)
			writeMetadataTestCBZ(t, bookPath, 1, "", mtime)

			libraryRepo := NewLibraryRepository(db.DB)
			seriesRepo := NewSeriesRepository(db)
			bookRepo := NewBookRepository(db)
			metadataRepo := NewBookMetadataRepository(db)
			mediaRepo := NewMediaRepository(db)
			seriesMetadataRepo := NewSeriesMetadataRepository(db)
			importArtwork := false
			library := &model.Library{ID: "lib-1", Name: "Library", Root: root, ImportLocalArtwork: &importArtwork, CreatedAt: mtime, UpdatedAt: mtime}
			if tc.oneshot {
				oneshotsDirectory := "Series"
				library.OneshotsDirectory = &oneshotsDirectory
			}
			require.NoError(t, libraryRepo.Upsert(ctx, library))
			scanner := service.NewScannerService(libraryRepo, NewScanSessionRepository(db), seriesRepo, bookRepo, seriesMetadataRepo, metadataRepo, mediaRepo, nil, nil, nil, nil)
			require.NoError(t, scanner.ScanLibrary(ctx, library.ID))
			book, err := bookRepo.FindByURL(ctx, bookPath)
			require.NoError(t, err)
			require.NotNil(t, book)
			defaults := loadBookMetadata(t, metadataRepo, book.ID)
			require.Equal(t, "Book", defaults.Title)
			require.Equal(t, "1", defaults.Number)
			require.Equal(t, float64(1), defaults.NumberSort)
			require.Empty(t, defaults.Authors)
			require.Empty(t, defaults.Tags)
			require.Empty(t, defaults.Links)

			manual := manualBookMetadata(book.ID, true)
			manual.TitleLock = tc.titleLock
			require.NoError(t, metadataRepo.Upsert(ctx, manual))
			before := loadBookMetadata(t, metadataRepo, book.ID)
			assertPreserved := func() {
				t.Helper()
				assertBookMetadataEqual(t, before, loadBookMetadata(t, metadataRepo, book.ID))
			}
			scan := func() {
				t.Helper()
				if tc.seriesScan {
					require.NoError(t, scanner.ScanSeries(ctx, book.SeriesID))
				} else {
					require.NoError(t, scanner.ScanLibrary(ctx, library.ID))
				}
				assertPreserved()
			}

			mediaService := service.NewMediaService(bookRepo, mediaRepo, metadataRepo, mediainfra.NewBookAnalyzer(), nil)
			tasks := &metadataAnalysisTaskRecorder{}
			libraryService := service.NewLibraryService(libraryRepo, seriesRepo, bookRepo, mediaRepo, metadataRepo, seriesMetadataRepo, nil, nil, tasks, nil, true)
			analyze := func(force bool, expectedTasks, expectedPages int) {
				t.Helper()
				tasks.tasks = nil
				require.NoError(t, libraryService.Analyze(ctx, library.ID, force))
				require.Len(t, tasks.tasks, expectedTasks)
				for _, task := range tasks.tasks {
					require.Equal(t, model.TaskTypeAnalyzeBook, task.Type)
					require.Equal(t, book.ID, task.Data["bookId"])
					require.NoError(t, mediaService.AnalyzeBook(ctx, book.ID))
				}
				media, err := mediaRepo.FindByBookID(ctx, book.ID)
				require.NoError(t, err)
				require.NotNil(t, media)
				require.Equal(t, model.MediaStatusReady, media.Status)
				require.Equal(t, expectedPages, media.PageCount)
				assertPreserved()
			}

			analyze(false, 1, 1)
			analyze(false, 0, 1)
			analyze(true, 1, 1)

			mtime = mtime.Add(time.Minute)
			require.NoError(t, os.Chtimes(bookPath, mtime, mtime))
			scan()
			updated, err := bookRepo.FindByID(ctx, book.ID)
			require.NoError(t, err)
			require.True(t, updated.FileLastModified.Equal(mtime))
			previousSize := updated.FileSize

			mtime = mtime.Add(time.Minute)
			writeMetadataTestCBZ(t, bookPath, 1, strings.Repeat("changed sidecar\n", 20), mtime)
			info, err := os.Stat(bookPath)
			require.NoError(t, err)
			require.NotEqual(t, previousSize, info.Size())
			scan()
			updated, err = bookRepo.FindByID(ctx, book.ID)
			require.NoError(t, err)
			require.Equal(t, info.Size(), updated.FileSize)
			media, err := mediaRepo.FindByBookID(ctx, book.ID)
			require.NoError(t, err)
			require.Equal(t, model.MediaStatusReady, media.Status)

			mtime = mtime.Add(time.Minute)
			writeMetadataTestCBZ(t, bookPath, 2, "", mtime)
			scan()
			media, err = mediaRepo.FindByBookID(ctx, book.ID)
			require.NoError(t, err)
			require.Equal(t, model.MediaStatusOutdated, media.Status)
			analyze(false, 1, 2)

			backup := filepath.Join(t.TempDir(), "saved.cbz")
			require.NoError(t, os.Rename(bookPath, backup))
			scan()
			deleted, err := bookRepo.FindByID(ctx, book.ID)
			require.NoError(t, err)
			require.NotNil(t, deleted.DeletedDate)
			require.NoError(t, os.Rename(backup, bookPath))
			scan()
			restored, err := bookRepo.FindByURL(ctx, bookPath)
			require.NoError(t, err)
			require.Equal(t, book.ID, restored.ID)
			require.Nil(t, restored.DeletedDate)
			analyze(true, 1, 2)
		})
	}
}

func TestMediaService_DefaultsAndRefreshPreserveManualMetadata(t *testing.T) {
	db, metadataRepo := setupBookMetadataIntegration(t, "book-1")
	ctx := context.Background()
	bookRepo := NewBookRepository(db)
	mediaRepo := NewMediaRepository(db)
	bookPath := filepath.Join(t.TempDir(), "Book.cbz")
	writeMetadataTestCBZ(t, bookPath, 1, "", time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC))
	book, err := bookRepo.FindByID(ctx, "book-1")
	require.NoError(t, err)
	book.URL = bookPath
	book.Name = "Book"
	require.NoError(t, bookRepo.Upsert(ctx, book))
	mediaService := service.NewMediaService(bookRepo, mediaRepo, metadataRepo, mediainfra.NewBookAnalyzer(), nil)
	require.NoError(t, mediaService.AnalyzeBook(ctx, book.ID))
	defaults := loadBookMetadata(t, metadataRepo, book.ID)
	require.Equal(t, book.Name, defaults.Title)
	require.Equal(t, "1", defaults.Number)
	require.Equal(t, book.Number, defaults.NumberSort)
	require.NotNil(t, defaults.Authors)
	require.NotNil(t, defaults.Tags)
	require.NotNil(t, defaults.Links)

	manual := manualBookMetadata(book.ID, true)
	manual.TitleLock = false
	manual.AuthorsLock = false
	manual.SummaryLock = false
	require.NoError(t, metadataRepo.Upsert(ctx, manual))
	before := loadBookMetadata(t, metadataRepo, book.ID)
	require.NoError(t, mediaService.RefreshMedia(ctx, book.ID))
	assertBookMetadataEqual(t, before, loadBookMetadata(t, metadataRepo, book.ID))
	require.NoError(t, mediaService.AnalyzeBook(ctx, book.ID))
	assertBookMetadataEqual(t, before, loadBookMetadata(t, metadataRepo, book.ID))
	media, err := mediaRepo.FindByBookID(ctx, book.ID)
	require.NoError(t, err)
	require.Equal(t, model.MediaStatusReady, media.Status)
	require.Equal(t, 1, media.PageCount)
}

type metadataAnalysisTaskRecorder struct {
	repository.TaskRepository
	tasks []*model.Task
}

func (r *metadataAnalysisTaskRecorder) CreateBatch(_ context.Context, tasks []*model.Task) error {
	r.tasks = append(r.tasks, tasks...)
	return nil
}

func writeMetadataTestCBZ(t *testing.T, path string, pages int, sidecar string, modifiedAt time.Time) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	file, err := os.Create(path)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	archive := zip.NewWriter(file)
	defer func() { _ = archive.Close() }()
	for i := 0; i < pages; i++ {
		entry, err := archive.Create(fmt.Sprintf("%03d.png", i+1))
		require.NoError(t, err)
		page := image.NewRGBA(image.Rect(0, 0, 2, 2))
		page.Set(0, 0, color.RGBA{R: uint8(i + 1), A: 255})
		require.NoError(t, png.Encode(entry, page))
	}
	if sidecar != "" {
		entry, err := archive.Create("notes.txt")
		require.NoError(t, err)
		_, err = entry.Write([]byte(sidecar))
		require.NoError(t, err)
	}
	require.NoError(t, archive.Close())
	require.NoError(t, file.Close())
	require.NoError(t, os.Chtimes(path, modifiedAt, modifiedAt))
}
