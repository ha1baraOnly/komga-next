package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type scannerBookStore struct {
	repository.BookRepository
	rows            map[string]*model.Book
	upserts         int
	seenCalls       int
	deletedIDs      []string
	libraryLookups  int
	findURLsError   error
	findSeriesError error
	upsertError     error
	seenError       error
	deleteError     error
}

func (r *scannerBookStore) UpsertBatch(ctx context.Context, books []*model.Book) error {
	if r.upsertError != nil {
		return r.upsertError
	}
	for _, book := range books {
		copyBook := *book
		r.rows[book.ID] = &copyBook
		r.upserts++
	}
	return nil
}

func (r *scannerBookStore) UpdateScanNumberingBatch(ctx context.Context, books []*model.Book) error {
	if r.upsertError != nil {
		return r.upsertError
	}
	for _, update := range books {
		book := r.rows[update.ID]
		if book == nil || book.DeletedDate != nil || book.FileDeleteStatus == model.BookFileDeleteStatusPending || book.FileDeleteStatus == model.BookFileDeleteStatusFailed {
			continue
		}
		if book.Name == update.Name && book.Number == update.Number {
			continue
		}
		copyBook := *book
		copyBook.Name, copyBook.Number = update.Name, update.Number
		r.rows[book.ID] = &copyBook
		r.upserts++
	}
	return nil
}

func (r *scannerBookStore) FindAllByURLs(ctx context.Context, urls []string) ([]*model.Book, error) {
	if r.findURLsError != nil {
		return nil, r.findURLsError
	}
	wanted := make(map[string]bool, len(urls))
	for _, url := range urls {
		wanted[url] = true
	}
	var books []*model.Book
	for _, book := range r.rows {
		if wanted[book.URL] {
			books = append(books, book)
		}
	}
	return books, nil
}

func (r *scannerBookStore) FindAllBySeriesID(ctx context.Context, id string) ([]*model.Book, error) {
	if r.findSeriesError != nil {
		return nil, r.findSeriesError
	}
	var books []*model.Book
	for _, book := range r.rows {
		if book.SeriesID == id {
			books = append(books, book)
		}
	}
	return books, nil
}

func (r *scannerBookStore) MarkSeenByScanID(ctx context.Context, ids []string, scanID string) error {
	r.seenCalls++
	if r.seenError != nil {
		return r.seenError
	}
	for _, id := range ids {
		value := scanID
		r.rows[id].LastSeenScanID = &value
	}
	return nil
}

func (r *scannerBookStore) FindActiveByLibraryIDNotSeenInScan(ctx context.Context, libraryID, scanID string) ([]*model.Book, error) {
	r.libraryLookups++
	var books []*model.Book
	for _, book := range r.rows {
		if book.LibraryID == libraryID && book.DeletedDate == nil && (book.LastSeenScanID == nil || *book.LastSeenScanID != scanID) {
			books = append(books, book)
		}
	}
	return books, nil
}

func (r *scannerBookStore) SoftDeleteByIDs(ctx context.Context, ids []string) error {
	if r.deleteError != nil {
		return r.deleteError
	}
	for _, id := range ids {
		now := time.Now().UTC()
		r.rows[id].DeletedDate = &now
	}
	r.deletedIDs = append(r.deletedIDs, ids...)
	return nil
}

type scannerSeriesStore struct {
	repository.SeriesRepository
	rows          map[string]*model.Series
	books         *scannerBookStore
	contentWrites int
	countWrites   int
	findURLError  error
}

func (r *scannerSeriesStore) FindByID(ctx context.Context, id string) (*model.Series, error) {
	if series := r.rows[id]; series != nil {
		copySeries := *series
		return &copySeries, nil
	}
	return nil, model.ErrSeriesNotFound
}

func (r *scannerSeriesStore) FindByURL(ctx context.Context, url string) (*model.Series, error) {
	if r.findURLError != nil {
		return nil, r.findURLError
	}
	for _, series := range r.rows {
		if series.URL == url {
			copySeries := *series
			return &copySeries, nil
		}
	}
	return nil, model.ErrSeriesNotFound
}

func (r *scannerSeriesStore) Upsert(ctx context.Context, series *model.Series) error {
	copySeries := *series
	r.rows[series.ID] = &copySeries
	r.contentWrites++
	return nil
}

func (r *scannerSeriesStore) SyncBookCount(ctx context.Context, id string) error {
	count := 0
	for _, book := range r.books.rows {
		if book.SeriesID == id && book.DeletedDate == nil {
			count++
		}
	}
	if r.rows[id].BookCount != count {
		r.rows[id].BookCount = count
		r.countWrites++
	}
	return nil
}

type scannerMetadataRecorder struct {
	repository.BookMetadataRepository
	defaults       []*model.BookMetadata
	numbering      []*model.BookMetadata
	numberingError error
}

func (r *scannerMetadataRecorder) EnsureDefaultsBatch(ctx context.Context, metadatas []*model.BookMetadata) error {
	r.defaults = append(r.defaults, metadatas...)
	return nil
}

func (r *scannerMetadataRecorder) UpdateAutoNumberingBatch(ctx context.Context, metadatas []*model.BookMetadata) error {
	if r.numberingError != nil {
		return r.numberingError
	}
	r.numbering = append([]*model.BookMetadata(nil), metadatas...)
	return nil
}

type scannerFixture struct {
	service  *ScannerServiceImpl
	library  *model.Library
	series   *scannerSeriesStore
	books    *scannerBookStore
	metadata *scannerMetadataRecorder
	sessions *recordingScanSessionRepo
}

func newScannerFixture(t *testing.T) *scannerFixture {
	t.Helper()
	books := &scannerBookStore{rows: make(map[string]*model.Book)}
	series := &scannerSeriesStore{rows: make(map[string]*model.Series), books: books}
	metadata := &scannerMetadataRecorder{}
	sessions := &recordingScanSessionRepo{}
	library := &model.Library{ID: "library", Name: "Library", Root: t.TempDir()}
	seriesMetadata := new(MockSeriesMetadataRepository)
	seriesMetadata.On("Upsert", mock.Anything, mock.Anything).Return(nil).Maybe()
	media := new(MockMediaRepository)
	media.On("UpsertBatch", mock.Anything, mock.Anything).Return(nil).Maybe()
	media.On("FindByBookID", mock.Anything, mock.Anything).Return(nil, model.ErrMediaNotFound).Maybe()
	return &scannerFixture{
		service: &ScannerServiceImpl{
			libraryRepo: &scannerLibraryRepoStub{library: library}, scanSessionRepo: sessions,
			seriesRepo: series, bookRepo: books, metadataRepo: seriesMetadata, bookMetadataRepo: metadata, mediaRepo: media,
		},
		library: library, series: series, books: books, metadata: metadata, sessions: sessions,
	}
}

func (f *scannerFixture) addSeries(t *testing.T, id, relative string, oneShot bool) *model.Series {
	t.Helper()
	path := filepath.Join(f.library.Root, relative)
	dir := path
	if oneShot {
		dir = filepath.Dir(path)
	}
	require.NoError(t, os.MkdirAll(dir, 0o755))
	series := &model.Series{ID: id, LibraryID: f.library.ID, URL: path, Name: filepath.Base(path), OneShot: oneShot}
	f.series.rows[id] = series
	return series
}

func (f *scannerFixture) addBook(t *testing.T, series *model.Series, id, name string, number float64, present bool) *model.Book {
	t.Helper()
	path := filepath.Join(series.URL, name)
	if series.OneShot {
		path = series.URL
	}
	book := &model.Book{ID: id, LibraryID: f.library.ID, SeriesID: series.ID, URL: path, Name: utils.RemoveExtension(filepath.Base(path)), Number: number, OneShot: series.OneShot}
	if present {
		require.NoError(t, os.WriteFile(path, []byte("unchanged archive"), 0o644))
		info, err := os.Stat(path)
		require.NoError(t, err)
		book.FileSize, book.FileLastModified = info.Size(), info.ModTime().UTC().Truncate(time.Second)
	}
	f.books.rows[id] = book
	series.BookCount++
	return book
}

func (f *scannerFixture) lastSession(t *testing.T) *model.ScanSession {
	t.Helper()
	require.NotEmpty(t, f.sessions.updated)
	return f.sessions.updated[len(f.sessions.updated)-1]
}

func TestScannerService_ScanSeriesReconcilesOnlyDirectMembersAndPreservesDeletionRequests(t *testing.T) {
	f := newScannerFixture(t)
	series := f.addSeries(t, "target", "target", false)
	child := f.addSeries(t, "child", "target/child", false)
	neighbor := f.addSeries(t, "neighbor", "neighbor", false)
	nestedBook := f.addBook(t, child, "nested", "nested.cbz", 1, true)
	neighborBook := f.addBook(t, neighbor, "neighbor-book", "neighbor.cbz", 1, true)
	stable := f.addBook(t, series, "stable", "03-stable.cbz", 1, true)
	stable.FileHash = "saved-hash"
	missing := f.addBook(t, series, "missing", "missing.cbz", 2, false)
	restored := f.addBook(t, series, "restored", "02-restored.cbz", 3, true)
	now := time.Now().UTC()
	restored.DeletedDate = &now
	for _, state := range []model.BookFileDeleteStatus{model.BookFileDeleteStatusPending, model.BookFileDeleteStatusFailed} {
		book := f.addBook(t, series, string(state), string(state)+".cbz", 4, true)
		book.DeletedDate, book.FileDeleteStatus = &now, state
	}
	require.NoError(t, os.WriteFile(filepath.Join(series.URL, "00-new.cbz"), []byte("new archive"), 0o644))

	require.NoError(t, f.service.ScanSeries(context.Background(), series.ID))
	assert.NotNil(t, f.books.rows[missing.ID].DeletedDate)
	assert.Nil(t, f.books.rows[restored.ID].DeletedDate)
	assert.Equal(t, 3, f.series.rows[series.ID].BookCount)
	assert.Equal(t, float64(2), f.books.rows[restored.ID].Number)
	assert.Equal(t, float64(3), f.books.rows[stable.ID].Number)
	assert.Equal(t, "saved-hash", f.books.rows[stable.ID].FileHash)
	assert.Same(t, nestedBook, f.books.rows[nestedBook.ID])
	assert.Same(t, neighborBook, f.books.rows[neighborBook.ID])
	assert.Equal(t, 1, f.series.rows[child.ID].BookCount)
	assert.Equal(t, 1, f.series.rows[neighbor.ID].BookCount)
	for _, id := range []string{"PENDING", "FAILED"} {
		assert.NotNil(t, f.books.rows[id].DeletedDate)
		assert.Nil(t, f.books.rows[id].LastSeenScanID)
	}
	assert.Equal(t, 0, f.books.libraryLookups)
	assert.Equal(t, series.URL, f.sessions.created[0].Root)
	assert.Equal(t, model.ScanSessionStatusCompleted, f.lastSession(t).Status)
}

func TestScannerService_ScanSeriesOneshotDoesNotImportAdjacentFilesAndRestoresSameIdentity(t *testing.T) {
	f := newScannerFixture(t)
	ones := "oneshots"
	f.library.OneshotsDirectory = &ones
	target := f.addSeries(t, "target", "oneshots/target.cbz", true)
	neighbor := f.addSeries(t, "neighbor", "oneshots/neighbor.cbz", true)
	neighborBook := f.addBook(t, neighbor, "neighbor-book", "", 1, true)
	require.NoError(t, os.WriteFile(target.URL, []byte("target archive"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(target.URL), "unimported.cbz"), []byte("unimported"), 0o644))

	require.NoError(t, f.service.ScanSeries(context.Background(), target.ID))
	require.Len(t, f.books.rows, 2)
	var targetBook *model.Book
	for _, book := range f.books.rows {
		if book.SeriesID == target.ID {
			targetBook = book
		}
	}
	require.NotNil(t, targetBook)
	assert.True(t, targetBook.OneShot)
	assert.Equal(t, "target", targetBook.Name)
	require.NoError(t, os.Remove(target.URL))
	require.NoError(t, f.service.ScanSeries(context.Background(), target.ID))
	assert.NotNil(t, f.books.rows[targetBook.ID].DeletedDate)
	assert.Equal(t, 0, f.series.rows[target.ID].BookCount)
	require.NoError(t, os.WriteFile(target.URL, []byte("target archive"), 0o644))
	require.NoError(t, f.service.ScanSeries(context.Background(), target.ID))
	assert.Nil(t, f.books.rows[targetBook.ID].DeletedDate)
	assert.Equal(t, 1, f.series.rows[target.ID].BookCount)
	assert.Same(t, neighborBook, f.books.rows[neighborBook.ID])
}

func TestScannerService_ScanSeriesSuccessfulEmptyScopeClearsCount(t *testing.T) {
	for _, oneShot := range []bool{false, true} {
		t.Run(fmt.Sprintf("oneshot=%v", oneShot), func(t *testing.T) {
			f := newScannerFixture(t)
			path := "empty"
			if oneShot {
				path = "oneshots/missing.cbz"
			}
			series := f.addSeries(t, "target", path, oneShot)
			book := f.addBook(t, series, "missing", "missing.cbz", 1, false)
			require.NoError(t, f.service.ScanSeries(context.Background(), series.ID))
			assert.NotNil(t, f.books.rows[book.ID].DeletedDate)
			assert.Equal(t, 0, f.series.rows[series.ID].BookCount)
			assert.Equal(t, int64(1), f.lastSession(t).SoftDeletedBooks)
		})
	}
}

func TestScannerService_FailedSeriesScanDoesNotCleanup(t *testing.T) {
	for _, failure := range []string{"missing-directory", "not-directory", "cancelled", "lookup", "upsert", "numbering-upsert", "numbering-metadata", "mark-seen", "series-books", "ownership"} {
		t.Run(failure, func(t *testing.T) {
			f := newScannerFixture(t)
			series := f.addSeries(t, "target", "target", false)
			missing := f.addBook(t, series, "missing", "missing.cbz", 1, false)
			seen := f.addBook(t, series, "seen", "seen.cbz", 2, true)
			ctx := context.Background()
			switch failure {
			case "missing-directory":
				require.NoError(t, os.RemoveAll(series.URL))
			case "not-directory":
				require.NoError(t, os.RemoveAll(series.URL))
				require.NoError(t, os.WriteFile(series.URL, []byte("file"), 0o644))
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "lookup":
				f.books.findURLsError = errors.New("lookup failed")
			case "upsert":
				seen.FileSize--
				f.books.upsertError = errors.New("upsert failed")
			case "numbering-upsert":
				f.books.upsertError = errors.New("numbering upsert failed")
			case "numbering-metadata":
				f.metadata.numberingError = errors.New("metadata numbering failed")
			case "mark-seen":
				f.books.seenError = errors.New("mark seen failed")
			case "series-books":
				f.books.findSeriesError = errors.New("series books lookup failed")
			case "ownership":
				seen.SeriesID = "another-series"
			}
			require.Error(t, f.service.ScanSeries(ctx, series.ID))
			assert.Nil(t, f.books.rows[missing.ID].DeletedDate)
			assert.Empty(t, f.books.deletedIDs)
			assert.Equal(t, 2, f.series.rows[series.ID].BookCount)
			assert.Equal(t, model.ScanSessionStatusFailed, f.lastSession(t).Status)
			assert.False(t, f.lastSession(t).Successful)
		})
	}
}

func TestScannerService_ScanSeriesRespectsLibraryBoundaryAndAncestorExclusions(t *testing.T) {
	for _, path := range []string{"excluded/target", ".hidden/target", "outside"} {
		t.Run(path, func(t *testing.T) {
			f := newScannerFixture(t)
			f.library.ScanDirectoryExclusions = []string{"excluded"}
			series := f.addSeries(t, "target", path, false)
			book := f.addBook(t, series, "missing", "missing.cbz", 1, false)
			if path == "outside" {
				series.URL = t.TempDir()
			}
			err := f.service.ScanSeries(context.Background(), series.ID)
			if path == "outside" {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Nil(t, f.books.rows[book.ID].DeletedDate)
			assert.Empty(t, f.books.deletedIDs)
			assert.Equal(t, 1, f.series.rows[series.ID].BookCount)
		})
	}
}

func TestScannerService_LibraryAndSeriesUseSameNumberingIncludingSkippedActiveBooks(t *testing.T) {
	for _, scope := range []string{"library", "series"} {
		t.Run(scope, func(t *testing.T) {
			f := newScannerFixture(t)
			f.library.ScanDirectoryExclusions = []string{"skip*"}
			disabled := false
			f.library.ScanPdf = &disabled
			series := f.addSeries(t, "target", "target", false)
			pdf := f.addBook(t, series, "pdf", "b.pdf", 1, false)
			skipped := f.addBook(t, series, "excluded", "skip.cbz", 1, false)
			missing := f.addBook(t, series, "missing", "missing.cbz", 1, false)
			require.NoError(t, os.WriteFile(filepath.Join(series.URL, "a.cbz"), []byte("archive"), 0o644))
			var err error
			if scope == "library" {
				err = f.service.ScanLibrary(context.Background(), f.library.ID)
			} else {
				err = f.service.ScanSeries(context.Background(), series.ID)
			}
			require.NoError(t, err)
			assert.Nil(t, f.books.rows[pdf.ID].DeletedDate)
			assert.Nil(t, f.books.rows[skipped.ID].DeletedDate)
			assert.NotNil(t, f.books.rows[missing.ID].DeletedDate)
			assert.Equal(t, float64(2), f.books.rows[pdf.ID].Number)
			assert.Equal(t, float64(3), f.books.rows[skipped.ID].Number)
			assert.Equal(t, 3, f.series.rows[series.ID].BookCount)
			require.Len(t, f.metadata.numbering, 3)
			assert.Equal(t, "2", f.metadata.numbering[1].Number)
			assert.Equal(t, pdf.ID, f.metadata.numbering[1].BookID)
			for _, book := range f.books.rows {
				assert.NotEqual(t, filepath.Base(book.URL), book.Name)
			}
		})
	}
}

func TestScannerService_ScanLibraryLastMissingBookMakesSeriesEmpty(t *testing.T) {
	f := newScannerFixture(t)
	series := f.addSeries(t, "target", "target", false)
	book := f.addBook(t, series, "missing", "missing.cbz", 1, false)
	require.NoError(t, f.service.ScanLibrary(context.Background(), f.library.ID))
	assert.NotNil(t, f.books.rows[book.ID].DeletedDate)
	assert.Equal(t, 0, f.series.rows[series.ID].BookCount)
	assert.Equal(t, 1, f.series.countWrites)
	assert.Equal(t, 0, f.series.contentWrites)
}

func TestScannerService_UnchangedScansOnlyMarkSeenWithoutOpeningArchive(t *testing.T) {
	for _, scope := range []string{"library", "series"} {
		t.Run(scope, func(t *testing.T) {
			f := newScannerFixture(t)
			series := f.addSeries(t, "target", "target", false)
			f.addBook(t, series, "stable", "stable.cbz", 1, true)
			probes := 0
			f.service.pageListProbe = func(ctx context.Context, path string) (model.MediaPages, error) {
				probes++
				return probeArchivePageList(ctx, path)
			}
			for i := 0; i < 2; i++ {
				var err error
				if scope == "library" {
					err = f.service.ScanLibrary(context.Background(), f.library.ID)
				} else {
					err = f.service.ScanSeries(context.Background(), series.ID)
				}
				require.NoError(t, err)
			}
			assert.Equal(t, 0, probes)
			assert.Equal(t, 0, f.books.upserts)
			assert.Equal(t, 0, f.series.contentWrites)
			assert.Equal(t, 0, f.series.countWrites)
			assert.Equal(t, 2, f.books.seenCalls)
			assert.Empty(t, f.metadata.defaults)
			assert.Equal(t, int64(1), f.lastSession(t).UnchangedBooks)
		})
	}
}

func TestScannerService_ScanEventsReflectActualChangesAndCompletion(t *testing.T) {
	f := newScannerFixture(t)
	series := f.addSeries(t, "target", "target", false)
	f.addBook(t, series, "missing", "missing.cbz", 1, false)
	stable := f.addBook(t, series, "stable", "02-stable.cbz", 1, true)
	stable.FileLastModified = stable.FileLastModified.Add(-time.Minute)
	require.NoError(t, os.WriteFile(filepath.Join(series.URL, "01-new.cbz"), []byte("new archive"), 0o644))
	bus := events.NewEventBus(&events.EventBusConfig{WorkerPoolSize: 1, QueueSize: 100})
	defer bus.Stop()
	f.service.eventBus = bus
	observed := make(chan model.DomainEventType, 10)
	bus.SubscribeAll(func(ctx context.Context, event model.DomainEvent) { observed <- event.Type })
	require.NoError(t, f.service.ScanSeries(context.Background(), series.ID))
	var types []model.DomainEventType
	for {
		select {
		case eventType := <-observed:
			types = append(types, eventType)
			if eventType == model.DomainEventSeriesUpdated {
				assert.Contains(t, types, model.DomainEventBookAdded)
				assert.Contains(t, types, model.DomainEventBookUpdated)
				assert.Contains(t, types, model.DomainEventBookDeleted)
				return
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("missing scan events: %v", types)
		}
	}
}

func TestScannerService_NumberingTieBreaksUseURLThenID(t *testing.T) {
	f := newScannerFixture(t)
	series := f.addSeries(t, "target", "target", false)
	for _, id := range []string{"c", "a", "b"} {
		f.books.rows[id] = &model.Book{ID: id, LibraryID: f.library.ID, SeriesID: series.ID, URL: filepath.Join(series.URL, "same.cbz"), Name: "same"}
	}
	books, err := f.books.FindAllBySeriesID(context.Background(), series.ID)
	require.NoError(t, err)
	_, err = f.service.updateSeriesNumbering(context.Background(), books, nil)
	require.NoError(t, err)
	ids := []string{}
	for _, metadata := range f.metadata.numbering {
		ids = append(ids, metadata.BookID)
	}
	assert.Equal(t, []string{"a", "b", "c"}, ids)
	var numbers []float64
	for _, book := range f.books.rows {
		numbers = append(numbers, book.Number)
	}
	sort.Float64s(numbers)
	assert.Equal(t, []float64{1, 2, 3}, numbers)
}

func TestScannerService_FailedLibraryScanDoesNotCleanup(t *testing.T) {
	for _, failure := range []string{"series-lookup", "book-lookup", "upsert", "mark-seen", "numbering-lookup", "numbering-upsert", "numbering-metadata"} {
		t.Run(failure, func(t *testing.T) {
			f := newScannerFixture(t)
			series := f.addSeries(t, "target", "target", false)
			missing := f.addBook(t, series, "missing", "missing.cbz", 1, false)
			seen := f.addBook(t, series, "seen", "seen.cbz", 2, true)
			failureErr := errors.New("injected database failure")
			switch failure {
			case "series-lookup":
				f.series.findURLError = failureErr
			case "book-lookup":
				f.books.findURLsError = failureErr
			case "upsert":
				seen.FileSize--
				f.books.upsertError = failureErr
			case "mark-seen":
				f.books.seenError = failureErr
			case "numbering-lookup":
				f.books.findSeriesError = failureErr
			case "numbering-upsert":
				f.books.upsertError = failureErr
			case "numbering-metadata":
				f.metadata.numberingError = failureErr
			}
			require.ErrorIs(t, f.service.ScanLibrary(context.Background(), f.library.ID), failureErr)
			assert.Nil(t, f.books.rows[missing.ID].DeletedDate)
			assert.Empty(t, f.books.deletedIDs)
			assert.Equal(t, model.ScanSessionStatusFailed, f.lastSession(t).Status)
		})
	}
}

func TestScannerService_FailedMissingDeleteKeepsFailedSession(t *testing.T) {
	for _, scope := range []string{"library", "series"} {
		t.Run(scope, func(t *testing.T) {
			f := newScannerFixture(t)
			series := f.addSeries(t, "target", "target", false)
			book := f.addBook(t, series, "missing", "missing.cbz", 1, false)
			failure := errors.New("soft delete failed")
			f.books.deleteError = failure
			var err error
			if scope == "library" {
				err = f.service.ScanLibrary(context.Background(), f.library.ID)
			} else {
				err = f.service.ScanSeries(context.Background(), series.ID)
			}
			require.ErrorIs(t, err, failure)
			assert.Nil(t, f.books.rows[book.ID].DeletedDate)
			assert.Equal(t, int64(1), f.lastSession(t).MissingBooks)
			assert.Zero(t, f.lastSession(t).SoftDeletedBooks)
			assert.False(t, f.lastSession(t).Successful)
			assert.Equal(t, model.ScanSessionStatusFailed, f.lastSession(t).Status)
		})
	}
}

type scannerArtworkSpy struct {
	bookCalls   int
	seriesCalls int
}

func (s *scannerArtworkSpy) FindBookArtwork(string) (*model.LocalArtwork, error) {
	s.bookCalls++
	return nil, errors.New("unexpected provider lookup")
}
func (s *scannerArtworkSpy) FindSeriesArtwork(string) (*model.LocalArtwork, error) {
	s.seriesCalls++
	return nil, errors.New("unexpected provider lookup")
}

type scannerThumbnailRecorder struct {
	ThumbnailService
	books  []*model.ThumbnailBook
	series []*model.ThumbnailSeries
}

func (s *scannerThumbnailRecorder) AddBookThumbnailSidecar(ctx context.Context, thumbnail *model.ThumbnailBook) error {
	s.books = append(s.books, thumbnail)
	return nil
}
func (s *scannerThumbnailRecorder) AddSeriesThumbnailSidecar(ctx context.Context, thumbnail *model.ThumbnailSeries) error {
	s.series = append(s.series, thumbnail)
	return nil
}

func TestScannerService_ArtworkUsesSnapshotAndSelectedMIMEOnlyWhenEnabled(t *testing.T) {
	for _, scope := range []string{"library", "series", "oneshot"} {
		for _, setting := range []string{"unset", "false", "true"} {
			t.Run(scope+"/"+setting, func(t *testing.T) {
				f := newScannerFixture(t)
				if setting != "unset" {
					enabled := setting == "true"
					f.library.ImportLocalArtwork = &enabled
				}
				path := "target"
				if scope == "oneshot" {
					path = "oneshots/book.cbz"
				}
				series := f.addSeries(t, "target", path, scope == "oneshot")
				f.addBook(t, series, "book", "book.cbz", 1, true)
				dir := series.URL
				if series.OneShot {
					dir = filepath.Dir(dir)
				}
				require.NoError(t, os.WriteFile(filepath.Join(dir, "cover.webp"), []byte("series artwork"), 0o644))
				require.NoError(t, os.WriteFile(filepath.Join(dir, "book.png"), []byte("book artwork"), 0o644))
				spy := &scannerArtworkSpy{}
				thumbnails := &scannerThumbnailRecorder{}
				f.service.localArtworkLifecycle = NewLocalArtworkLifecycle(spy)
				f.service.thumbnailService = thumbnails
				var err error
				if scope == "library" {
					err = f.service.ScanLibrary(context.Background(), f.library.ID)
				} else {
					err = f.service.ScanSeries(context.Background(), series.ID)
				}
				require.NoError(t, err)
				assert.Zero(t, spy.bookCalls)
				assert.Zero(t, spy.seriesCalls)
				if setting != "true" {
					assert.Empty(t, thumbnails.books)
					assert.Empty(t, thumbnails.series)
					return
				}
				require.Len(t, thumbnails.books, 1)
				assert.Equal(t, "image/png", thumbnails.books[0].MediaType)
				assert.Equal(t, filepath.Join(dir, "book.png"), *thumbnails.books[0].URL)
				if scope == "oneshot" {
					assert.Empty(t, thumbnails.series)
				} else {
					require.Len(t, thumbnails.series, 1)
					assert.Equal(t, "image/webp", thumbnails.series[0].MediaType)
				}
			})
		}
	}
}
