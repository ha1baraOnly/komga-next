package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	archiveinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/scanner"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// ScannerService 扫描服务接口
type ScannerService interface {
	// ScanLibrary 扫描图书馆
	ScanLibrary(ctx context.Context, libraryID string) error

	// ScanSeries 扫描系列
	ScanSeries(ctx context.Context, seriesID string) error
}

// ScannerServiceImpl 扫描服务实现
type ScannerServiceImpl struct {
	libraryRepo           repository.LibraryRepository
	scanSessionRepo       repository.ScanSessionRepository
	seriesRepo            repository.SeriesRepository
	bookRepo              repository.BookRepository
	metadataRepo          repository.SeriesMetadataRepository
	bookMetadataRepo      repository.BookMetadataRepository
	mediaRepo             repository.MediaRepository
	localArtworkLifecycle *LocalArtworkLifecycle
	thumbnailService      ThumbnailService
	bookConverter         *BookConverter
	taskService           TaskService
	eventBus              *events.EventBus
	pageListProbe         func(context.Context, string) (model.MediaPages, error)
}

type seriesProcessBatch struct {
	scanID             string
	toCreate           []*model.Book
	toUpdate           []*model.Book
	metadatas          []*model.BookMetadata
	medias             []*model.Media
	seenBookIDs        []string
	createdCount       int64
	updatedCount       int64
	unchangedCount     int64
	booksForThumbnails []*model.Book
}

type scanSessionProgress struct {
	session        *model.ScanSession
	directories    map[string]*scanner.DirectorySnapshot
	series         map[string]*model.Series
	seenBookIDs    map[string]struct{}
	seriesBooks    map[string][]*model.Book
	activeCounts   map[string]int
	prepared       bool
	artworkLookups map[string]*metadata.ArtworkLookup
}

// NewScannerService 创建扫描服务
func NewScannerService(
	libraryRepo repository.LibraryRepository,
	scanSessionRepo repository.ScanSessionRepository,
	seriesRepo repository.SeriesRepository,
	bookRepo repository.BookRepository,
	metadataRepo repository.SeriesMetadataRepository,
	bookMetadataRepo repository.BookMetadataRepository,
	mediaRepo repository.MediaRepository,
	localArtworkLifecycle *LocalArtworkLifecycle,
	thumbnailService ThumbnailService,
	bookConverter *BookConverter,
	taskService TaskService,
	eventBus ...*events.EventBus,
) ScannerService {
	s := &ScannerServiceImpl{
		libraryRepo:           libraryRepo,
		scanSessionRepo:       scanSessionRepo,
		seriesRepo:            seriesRepo,
		bookRepo:              bookRepo,
		metadataRepo:          metadataRepo,
		bookMetadataRepo:      bookMetadataRepo,
		mediaRepo:             mediaRepo,
		localArtworkLifecycle: localArtworkLifecycle,
		thumbnailService:      thumbnailService,
		bookConverter:         bookConverter,
		taskService:           taskService,
	}
	if len(eventBus) > 0 {
		s.eventBus = eventBus[0]
	}
	return s
}

func (s *ScannerServiceImpl) ScanLibrary(ctx context.Context, libraryID string) error {
	library, err := s.libraryRepo.FindByID(ctx, libraryID)
	if err != nil {
		return err
	}
	library, err = normalizedScanLibrary(library)
	if err != nil {
		return err
	}
	progress, err := s.beginScanSession(ctx, library)
	if err != nil {
		return err
	}
	failSession := func(scanErr error) error { return s.failScan(ctx, progress, scanErr) }

	booksByParent, err := s.scanLibraryBookGroups(ctx, library, progress)
	if err != nil {
		return failSession(err)
	}
	if err := s.processLibraryBookGroups(ctx, library, booksByParent, progress); err != nil {
		return failSession(err)
	}
	if err := s.prepareScanSessionForReconcile(ctx, progress); err != nil {
		return failSession(err)
	}
	if err := s.reconcileMissingBooksForScanSession(ctx, library, progress); err != nil {
		return failSession(err)
	}
	if err := s.finalizeScannedSeries(ctx, progress); err != nil {
		return failSession(err)
	}
	if err := s.finishScanSession(ctx, progress); err != nil {
		return failSession(err)
	}
	log.Printf("Finished processing %d series candidates", len(booksByParent))

	return nil
}

func (s *ScannerServiceImpl) scanLibraryBookGroups(
	ctx context.Context,
	library *model.Library,
	progress *scanSessionProgress,
) (map[string][]scanner.FileInfo, error) {
	log.Printf("Scanning library: %s, Root: %s", library.Name, library.Root)
	result, err := scannerForLibrary(library).ScanWithSnapshots(ctx, library.Root)
	if err != nil {
		log.Printf("ScanForBooks failed: %v", err)
		return nil, err
	}
	allBooks := result.Books
	progress.directories = result.Directories
	log.Printf("Found %d books in library %s", len(allBooks), library.Root)

	if progress.session != nil {
		progress.session.VisitedFiles = result.VisitedFiles
		progress.session.VisitedDirs = int64(len(result.Directories))
		progress.session.AcceptedBooks = int64(len(allBooks))
		progress.session.Phase = model.ScanSessionPhaseProcessing
	}

	booksByParent := make(map[string][]scanner.FileInfo)
	for _, book := range allBooks {
		parent := filepath.Dir(book.Path)
		booksByParent[parent] = append(booksByParent[parent], book)
	}
	return booksByParent, nil
}

func (s *ScannerServiceImpl) processLibraryBookGroups(
	ctx context.Context,
	library *model.Library,
	booksByParent map[string][]scanner.FileInfo,
	progress *scanSessionProgress,
) error {
	parents := make([]string, 0, len(booksByParent))
	for parent := range booksByParent {
		parents = append(parents, parent)
	}
	sort.Strings(parents)
	for _, parentDir := range parents {
		if err := ctx.Err(); err != nil {
			return err
		}
		if progress.session != nil {
			progress.session.CurrentPath = parentDir
		}
		if err := s.processLibraryBookGroup(ctx, library, parentDir, booksByParent[parentDir], progress); err != nil {
			return fmt.Errorf("process scan group %s: %w", parentDir, err)
		}
	}
	return nil
}

func (s *ScannerServiceImpl) processLibraryBookGroup(
	ctx context.Context,
	library *model.Library,
	parentDir string,
	books []scanner.FileInfo,
	progress *scanSessionProgress,
) error {
	if library.OneshotsDirectory != nil && *library.OneshotsDirectory != "" {
		oneshotPath := filepath.Join(library.Root, *library.OneshotsDirectory)
		if parentDir == oneshotPath {
			return s.processOneshots(ctx, library, books, progress)
		}
	}
	return s.processSeries(ctx, library, parentDir, books, progress)
}

func (s *ScannerServiceImpl) processSeries(ctx context.Context, library *model.Library, seriesPath string, books []scanner.FileInfo, progress *scanSessionProgress) error {
	seriesName := filepath.Base(seriesPath)

	existingSeries, err := s.ensureSeriesForProcess(ctx, library, seriesPath, seriesName, books)
	if err != nil {
		return err
	}

	return s.processScannedSeries(ctx, library, existingSeries, books, progress)
}

func (s *ScannerServiceImpl) processOneshots(ctx context.Context, library *model.Library, books []scanner.FileInfo, progress *scanSessionProgress) error {
	for _, bookFile := range books {
		series, err := s.ensureScannedSeries(ctx, library, bookFile.Path, utils.RemoveExtension(bookFile.Name), []scanner.FileInfo{bookFile}, true)
		if err != nil {
			return err
		}
		if err := s.processScannedSeries(ctx, library, series, []scanner.FileInfo{bookFile}, progress); err != nil {
			return err
		}
	}
	return nil
}

func (s *ScannerServiceImpl) processScannedSeries(
	ctx context.Context,
	library *model.Library,
	series *model.Series,
	books []scanner.FileInfo,
	progress *scanSessionProgress,
) error {
	existingMap, err := s.loadExistingBookMap(ctx, books)
	if err != nil {
		return err
	}
	batch, err := s.buildSeriesProcessBatch(ctx, library, series, books, existingMap, scanIDFromProgress(progress))
	if err != nil {
		return err
	}
	if err := s.persistSeriesProcessBatch(ctx, batch); err != nil {
		return err
	}
	progress.series[series.ID] = series
	for _, id := range batch.seenBookIDs {
		progress.seenBookIDs[id] = struct{}{}
	}
	recordProcessBatch(progress, batch)
	s.refreshScannedSidecars(ctx, library, series, batch.booksForThumbnails, progress)
	return nil
}

func (s *ScannerServiceImpl) scanSeriesBooks(ctx context.Context, series *model.Series, library *model.Library) error {
	progress, err := s.beginScanSessionForRoot(ctx, library, series.URL)
	if err != nil {
		return err
	}
	result, err := scannerForLibrary(library).ScanScope(ctx, library.Root, series.URL, series.OneShot)
	if err != nil {
		return s.failScan(ctx, progress, err)
	}
	progress.directories = result.Directories
	if progress.session != nil {
		progress.session.VisitedDirs = int64(len(result.Directories))
		progress.session.VisitedFiles = result.VisitedFiles
		progress.session.AcceptedBooks = int64(len(result.Books))
		progress.session.Phase = model.ScanSessionPhaseProcessing
	}
	if err := s.processScannedSeries(ctx, library, series, result.Books, progress); err != nil {
		return s.failScan(ctx, progress, err)
	}
	if err := s.prepareScanSessionForReconcile(ctx, progress); err != nil {
		return s.failScan(ctx, progress, err)
	}
	books, err := s.bookRepo.FindAllBySeriesID(ctx, series.ID)
	if err != nil {
		return s.failScan(ctx, progress, fmt.Errorf("load series books for reconciliation: %w", err))
	}
	progress.seriesBooks[series.ID] = books
	missing, err := missingScannedBooks(ctx, series, library, books, progress.seenBookIDs)
	if err != nil {
		return s.failScan(ctx, progress, err)
	}
	if err := s.softDeleteMissingScannedBooks(ctx, library, progress, missing); err != nil {
		return s.failScan(ctx, progress, err)
	}
	if err := s.finalizeScannedSeries(ctx, progress); err != nil {
		return s.failScan(ctx, progress, err)
	}
	if err := s.finishScanSession(ctx, progress); err != nil {
		return s.failScan(ctx, progress, err)
	}
	return nil
}

func missingScannedBooks(
	ctx context.Context,
	series *model.Series,
	library *model.Library,
	books []*model.Book,
	seenBookIDs map[string]struct{},
) ([]*model.Book, error) {
	missing := make([]*model.Book, 0)
	for _, book := range books {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if book == nil || book.DeletedDate != nil || book.LibraryID != library.ID || !bookBelongsToScanScope(series, book.URL) {
			continue
		}
		if _, seen := seenBookIDs[book.ID]; !seen {
			missing = append(missing, book)
		}
	}
	return missing, nil
}

func (s *ScannerServiceImpl) ensureSeriesForProcess(
	ctx context.Context,
	library *model.Library,
	seriesPath string,
	seriesName string,
	books []scanner.FileInfo,
) (*model.Series, error) {
	return s.ensureScannedSeries(ctx, library, seriesPath, seriesName, books, false)
}

func (s *ScannerServiceImpl) ensureScannedSeries(ctx context.Context, library *model.Library, seriesPath, seriesName string, books []scanner.FileInfo, oneShot bool) (*model.Series, error) {
	existingSeries, err := s.seriesRepo.FindByURL(ctx, seriesPath)
	if err != nil && !errors.Is(err, model.ErrSeriesNotFound) {
		return nil, fmt.Errorf("find scanned series: %w", err)
	}
	if existingSeries != nil {
		if existingSeries.LibraryID != library.ID || existingSeries.OneShot != oneShot {
			return nil, fmt.Errorf("scanned series ownership conflicts with library scope: %s", existingSeries.ID)
		}
		return existingSeries, nil
	}

	series := &model.Series{
		ID:               utils.GenerateTSID().String(),
		LibraryID:        library.ID,
		Name:             seriesName,
		URL:              seriesPath,
		FileLastModified: latestModTime(books),
		BookCount:        len(books),
		OneShot:          oneShot,
	}
	if err := s.seriesRepo.Upsert(ctx, series); err != nil {
		return nil, err
	}

	status := model.SeriesStatusOngoing
	if oneShot {
		status = model.SeriesStatusEnded
	}
	if err := s.metadataRepo.Upsert(ctx, &model.SeriesMetadata{
		SeriesID:  series.ID,
		Title:     seriesName,
		TitleSort: seriesName,
		Status:    status,
	}); err != nil {
		return nil, fmt.Errorf("initialize scanned series metadata: %w", err)
	}
	return series, nil
}

func latestModTime(books []scanner.FileInfo) time.Time {
	var lastMod time.Time
	for _, book := range books {
		if book.ModTime.After(lastMod) {
			lastMod = book.ModTime
		}
	}
	return lastMod
}

func (s *ScannerServiceImpl) loadExistingBookMap(ctx context.Context, books []scanner.FileInfo) (map[string]*model.Book, error) {
	urls := make([]string, len(books))
	for i, book := range books {
		urls[i] = book.Path
	}

	if len(urls) == 0 {
		return make(map[string]*model.Book), nil
	}
	existingBooks, err := s.bookRepo.FindAllByURLs(ctx, urls)
	if err != nil {
		return nil, fmt.Errorf("find scanned books by URL: %w", err)
	}
	existingMap := make(map[string]*model.Book, len(existingBooks))
	for _, book := range existingBooks {
		if book != nil {
			existingMap[book.URL] = book
		}
	}
	return existingMap, nil
}

func (s *ScannerServiceImpl) buildSeriesProcessBatch(
	ctx context.Context,
	library *model.Library,
	series *model.Series,
	books []scanner.FileInfo,
	existingMap map[string]*model.Book,
	scanID string,
) (*seriesProcessBatch, error) {
	batch := &seriesProcessBatch{scanID: scanID}
	for i, bookFile := range books {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		existingBook, ok := existingMap[bookFile.Path]
		if !ok {
			s.collectNewSeriesBookForProcess(batch, library, series.ID, bookFile, i)
			batch.toCreate[len(batch.toCreate)-1].OneShot = series.OneShot
			continue
		}
		if existingBook.LibraryID != library.ID || existingBook.SeriesID != series.ID {
			return nil, fmt.Errorf("scanned book ownership conflicts with series scope: %s", existingBook.ID)
		}
		if err := s.collectExistingSeriesBookForProcess(ctx, batch, library, existingBook, bookFile); err != nil {
			return nil, err
		}
	}
	return batch, nil
}

func (s *ScannerServiceImpl) collectNewSeriesBookForProcess(
	batch *seriesProcessBatch,
	library *model.Library,
	seriesID string,
	bookFile scanner.FileInfo,
	index int,
) {
	book := &model.Book{
		ID:               utils.GenerateTSID().String(),
		SeriesID:         seriesID,
		LibraryID:        library.ID,
		Name:             utils.RemoveExtension(bookFile.Name),
		URL:              bookFile.Path,
		Number:           float64(index + 1),
		FileSize:         bookFile.Size,
		FileLastModified: bookFile.ModTime,
	}
	batch.toCreate = append(batch.toCreate, book)
	batch.booksForThumbnails = append(batch.booksForThumbnails, book)
	batch.seenBookIDs = append(batch.seenBookIDs, book.ID)
	batch.createdCount++
	batch.metadatas = append(batch.metadatas, &model.BookMetadata{
		BookID:     book.ID,
		Title:      book.Name,
		Number:     fmt.Sprintf("%.0f", book.Number),
		NumberSort: book.Number,
	})
	batch.medias = append(batch.medias, &model.Media{
		BookID: book.ID,
		Status: model.MediaStatusUnknown,
	})
}

func (s *ScannerServiceImpl) collectExistingSeriesBookForProcess(
	ctx context.Context,
	batch *seriesProcessBatch,
	library *model.Library,
	existingBook *model.Book,
	bookFile scanner.FileInfo,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if existingBook.FileDeleteStatus == model.BookFileDeleteStatusPending || existingBook.FileDeleteStatus == model.BookFileDeleteStatusFailed {
		return nil
	}
	copyBook := *existingBook
	existingBook = &copyBook
	change := classifyScannedBookChange(library, existingBook, bookFile)
	batch.seenBookIDs = append(batch.seenBookIDs, existingBook.ID)
	batch.booksForThumbnails = append(batch.booksForThumbnails, existingBook)

	if change.needsBookUpdate {
		applyScannedBookMetadata(existingBook, bookFile, change.fileMetadataChanged)
		batch.toUpdate = append(batch.toUpdate, existingBook)
		batch.updatedCount++
		batch.metadatas = append(batch.metadatas, &model.BookMetadata{
			BookID:     existingBook.ID,
			Title:      existingBook.Name,
			Number:     fmt.Sprintf("%.0f", existingBook.Number),
			NumberSort: existingBook.Number,
		})
	}
	if change.sizeChanged {
		media, err := s.buildSizeChangedMedia(ctx, existingBook.ID, bookFile.Path)
		if err != nil {
			return err
		}
		if media != nil {
			batch.medias = append(batch.medias, media)
		}
	}
	if !change.needsBookUpdate {
		batch.unchangedCount++
	}
	return nil
}

type scannedBookChange struct {
	needsBookUpdate     bool
	fileMetadataChanged bool
	sizeChanged         bool
}

func classifyScannedBookChange(
	library *model.Library,
	existingBook *model.Book,
	bookFile scanner.FileInfo,
) scannedBookChange {
	sizeChanged := existingBook.FileSize != bookFile.Size
	mtimeChanged := existingBook.FileLastModified.Before(bookFile.ModTime)
	forceModifiedTime := library.ScanForceModifiedTime != nil && *library.ScanForceModifiedTime
	restoreDeleted := existingBook.DeletedDate != nil
	fileMetadataChanged := sizeChanged || mtimeChanged || forceModifiedTime

	return scannedBookChange{
		needsBookUpdate:     fileMetadataChanged || restoreDeleted,
		fileMetadataChanged: fileMetadataChanged,
		sizeChanged:         sizeChanged,
	}
}

func applyScannedBookMetadata(book *model.Book, bookFile scanner.FileInfo, fileMetadataChanged bool) {
	if fileMetadataChanged {
		book.FileSize = bookFile.Size
		book.FileLastModified = bookFile.ModTime
		book.FileHash = ""
		book.FileHashKoreader = ""
	}
	book.DeletedDate = nil
}

func (s *ScannerServiceImpl) buildSizeChangedMedia(ctx context.Context, bookID string, bookPath string) (*model.Media, error) {
	media, err := s.mediaRepo.FindByBookID(ctx, bookID)
	if err != nil && !errors.Is(err, model.ErrMediaNotFound) {
		return nil, fmt.Errorf("find scanned book media: %w", err)
	}
	probe := s.pageListProbe
	if probe == nil {
		probe = probeArchivePageList
	}
	pages, err := probe(ctx, bookPath)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Printf("Shallow page-list probe failed for book %s (%s): %v", bookID, bookPath, err)
		return s.buildReanalysisMediaFromExisting(media, bookID), nil
	}

	if mediaPagesMatch(media, pages) {
		return nil, nil
	}

	if media == nil {
		media = &model.Media{BookID: bookID}
	}
	media.Status = model.MediaStatusOutdated
	media.PageCount = len(pages)
	media.Pages = pages
	return media, nil
}

func (s *ScannerServiceImpl) buildReanalysisMediaFromExisting(media *model.Media, bookID string) *model.Media {
	if media != nil {
		media.Status = model.MediaStatusOutdated
		return media
	}
	return &model.Media{
		BookID: bookID,
		Status: model.MediaStatusUnknown,
	}
}

func probeArchivePageList(ctx context.Context, bookPath string) (model.MediaPages, error) {
	archiver, err := archiveinfra.NewArchiver(bookPath)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := archiver.Close(); closeErr != nil {
			log.Printf("Failed to close archive after shallow page-list probe %s: %v", bookPath, closeErr)
		}
	}()

	pages, err := archiver.ListImages(ctx)
	if err != nil {
		return nil, err
	}
	return model.MediaPages(pages), nil
}

func mediaPagesMatch(media *model.Media, pages model.MediaPages) bool {
	if media == nil {
		return false
	}
	if media.PageCount != len(pages) {
		return false
	}
	if len(media.Pages) == 0 {
		return true
	}
	if len(media.Pages) != len(pages) {
		return false
	}
	for i := range pages {
		if media.Pages[i].FileName != pages[i].FileName ||
			media.Pages[i].MediaType != pages[i].MediaType ||
			media.Pages[i].FileSize != pages[i].FileSize {
			return false
		}
	}
	return true
}

func scanIDFromProgress(progress *scanSessionProgress) string {
	if progress == nil || progress.session == nil {
		return ""
	}
	return progress.session.ID
}

func recordProcessBatch(progress *scanSessionProgress, batch *seriesProcessBatch) {
	if progress == nil || progress.session == nil || batch == nil {
		return
	}
	progress.session.CreatedBooks += batch.createdCount
	progress.session.UpdatedBooks += batch.updatedCount
	progress.session.UnchangedBooks += batch.unchangedCount
}

func (s *ScannerServiceImpl) beginScanSession(ctx context.Context, library *model.Library) (*scanSessionProgress, error) {
	return s.beginScanSessionForRoot(ctx, library, library.Root)
}

func (s *ScannerServiceImpl) beginScanSessionForRoot(ctx context.Context, library *model.Library, root string) (*scanSessionProgress, error) {
	progress := &scanSessionProgress{
		directories: make(map[string]*scanner.DirectorySnapshot),
		series:      make(map[string]*model.Series), seenBookIDs: make(map[string]struct{}),
		seriesBooks: make(map[string][]*model.Book), activeCounts: make(map[string]int),
		artworkLookups: make(map[string]*metadata.ArtworkLookup),
	}
	if s.scanSessionRepo == nil {
		return progress, nil
	}
	session := &model.ScanSession{
		LibraryID: library.ID,
		Root:      root,
		Status:    model.ScanSessionStatusRunning,
		Phase:     model.ScanSessionPhaseWalking,
		StartedAt: time.Now().UTC(),
	}
	if err := s.scanSessionRepo.Create(ctx, session); err != nil {
		return nil, fmt.Errorf("create scan session: %w", err)
	}
	progress.session = session
	return progress, nil
}

func (s *ScannerServiceImpl) failScan(ctx context.Context, progress *scanSessionProgress, scanErr error) error {
	if progress != nil && progress.session != nil {
		failureCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.failScanSession(failureCtx, progress.session, scanErr); err != nil {
			return fmt.Errorf("%w; additionally failed to update scan session: %v", scanErr, err)
		}
	}
	return scanErr
}

func (s *ScannerServiceImpl) failScanSession(ctx context.Context, session *model.ScanSession, scanErr error) error {
	if s.scanSessionRepo == nil || session == nil {
		return nil
	}
	now := time.Now().UTC()
	session.Status = model.ScanSessionStatusFailed
	session.Phase = model.ScanSessionPhaseFailed
	session.CompletedAt = &now
	session.Successful = false
	if scanErr != nil {
		session.ErrorMessage = scanErr.Error()
	}
	return s.scanSessionRepo.Update(ctx, session)
}

func (s *ScannerServiceImpl) prepareScanSessionForReconcile(ctx context.Context, progress *scanSessionProgress) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.scanSessionRepo == nil || progress == nil || progress.session == nil {
		return nil
	}
	now := time.Now().UTC()
	session := progress.session
	session.Status = model.ScanSessionStatusCompleted
	session.Phase = model.ScanSessionPhaseReconciling
	session.CompletedAt = &now
	session.Successful = true
	return s.scanSessionRepo.Update(ctx, session)
}

func (s *ScannerServiceImpl) finishScanSession(ctx context.Context, progress *scanSessionProgress) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.scanSessionRepo == nil || progress == nil || progress.session == nil {
		return nil
	}
	progress.session.Phase = model.ScanSessionPhaseCompleted
	progress.session.Successful = true
	return s.scanSessionRepo.Update(ctx, progress.session)
}

func (s *ScannerServiceImpl) markBooksSeenByScanID(ctx context.Context, scanID string, bookIDs []string) error {
	if scanID == "" || len(bookIDs) == 0 || s.bookRepo == nil {
		return nil
	}
	if err := s.bookRepo.MarkSeenByScanID(ctx, bookIDs, scanID); err != nil {
		return fmt.Errorf("mark books seen by scan %s: %w", scanID, err)
	}
	return nil
}

func (s *ScannerServiceImpl) reconcileMissingBooksForScanSession(
	ctx context.Context,
	library *model.Library,
	progress *scanSessionProgress,
) error {
	if progress == nil || progress.session == nil || s.bookRepo == nil {
		return nil
	}
	progress.session.Phase = model.ScanSessionPhaseReconciling
	missingBooks, err := s.bookRepo.FindActiveByLibraryIDNotSeenInScan(ctx, library.ID, progress.session.ID)
	if err != nil {
		return fmt.Errorf("find books not seen in scan %s: %w", progress.session.ID, err)
	}
	return s.softDeleteMissingScannedBooks(ctx, library, progress, missingBooks)
}

func (s *ScannerServiceImpl) softDeleteMissingScannedBooks(ctx context.Context, library *model.Library, progress *scanSessionProgress, candidates []*model.Book) error {
	missingBooks := make([]*model.Book, 0, len(candidates))
	missingBookIDs := make([]string, 0, len(candidates))
	for _, book := range candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		if book == nil || book.ID == "" || book.DeletedDate != nil || book.LibraryID != library.ID || !shouldSoftDeleteAfterScan(library, book) {
			continue
		}
		missingBookIDs = append(missingBookIDs, book.ID)
		missingBooks = append(missingBooks, book)
		if _, ok := progress.series[book.SeriesID]; !ok {
			progress.series[book.SeriesID] = nil
		}
	}
	if err := s.prepareScannedSeries(ctx, progress, missingBookIDs); err != nil {
		return err
	}
	if len(missingBookIDs) == 0 {
		return nil
	}
	if progress.session != nil {
		progress.session.MissingBooks += int64(len(missingBookIDs))
	}
	if err := s.bookRepo.SoftDeleteByIDs(ctx, missingBookIDs); err != nil {
		return fmt.Errorf("soft-delete %d missing books after scan %s: %w", len(missingBookIDs), scanIDFromProgress(progress), err)
	}
	if progress.session != nil {
		progress.session.SoftDeletedBooks += int64(len(missingBookIDs))
	}
	for _, book := range missingBooks {
		s.publishScanEvent(ctx, model.BookDeletedEvent(book))
	}
	return nil
}

func shouldSoftDeleteAfterScan(library *model.Library, book *model.Book) bool {
	if book.FileDeleteStatus == model.BookFileDeleteStatusPending || book.FileDeleteStatus == model.BookFileDeleteStatusFailed {
		return false
	}
	if !bookPathIncludedInLibraryScan(library, book.URL) {
		return false
	}
	bookPath, err := utils.NormalizeLocalPath(book.URL)
	if err != nil || bookPath == "" {
		return false
	}
	if _, err := os.Stat(bookPath); err == nil {
		return false
	} else if !os.IsNotExist(err) {
		log.Printf("SafeScanCleanup: skip soft-delete for %s because stat failed: %v", book.ID, err)
		return false
	}
	return true
}

func bookPathIncludedInLibraryScan(library *model.Library, path string) bool {
	if !scannerForLibrary(library).IncludesPath(library.Root, path) {
		return false
	}
	mediaType := model.MediaTypeFromExtension(path)
	switch {
	case mediaType == model.MediaTypePDF:
		return enabledByDefault(library.ScanPdf)
	case mediaType == model.MediaTypeEPUB:
		return enabledByDefault(library.ScanEpub)
	case mediaType.IsArchive():
		return enabledByDefault(library.ScanCbx)
	default:
		return false
	}
}

func (s *ScannerServiceImpl) persistSeriesProcessBatch(ctx context.Context, batch *seriesProcessBatch) error {
	if len(batch.toCreate) > 0 {
		if err := s.bookRepo.UpsertBatch(ctx, batch.toCreate); err != nil {
			return err
		}
	}
	if len(batch.toUpdate) > 0 {
		if err := s.bookRepo.UpsertBatch(ctx, batch.toUpdate); err != nil {
			return err
		}
	}
	if len(batch.metadatas) > 0 {
		if err := s.bookMetadataRepo.EnsureDefaultsBatch(ctx, batch.metadatas); err != nil {
			return err
		}
	}
	if err := s.persistSeriesProcessMedia(ctx, "", batch.medias); err != nil {
		return err
	}
	if err := s.markBooksSeenByScanID(ctx, batch.scanID, batch.seenBookIDs); err != nil {
		return err
	}
	for _, book := range batch.toCreate {
		s.publishScanEvent(ctx, model.BookAddedEvent(book))
	}
	for _, book := range batch.toUpdate {
		s.publishScanEvent(ctx, model.BookUpdatedEvent(book))
	}
	return nil
}

func (s *ScannerServiceImpl) persistSeriesProcessMedia(ctx context.Context, seriesID string, medias []*model.Media) error {
	if len(medias) == 0 {
		return nil
	}
	if err := s.mediaRepo.UpsertBatch(ctx, medias); err != nil {
		log.Printf("Failed to upsert media for series %s: %v", seriesID, err)
		return err
	}
	log.Printf("Created/Updated %d media records for series %s", len(medias), seriesID)
	return nil
}

func bookBelongsToScanScope(series *model.Series, bookURL string) bool {
	path, err := utils.NormalizeLocalPath(bookURL)
	target, targetErr := utils.NormalizeLocalPath(series.URL)
	if err != nil || targetErr != nil || path == "" || target == "" {
		return false
	}
	if series.OneShot {
		return path == target
	}
	return filepath.Dir(path) == target
}

func normalizedScanLibrary(library *model.Library) (*model.Library, error) {
	if library == nil {
		return nil, model.ErrLibraryNotFound
	}
	root, err := utils.NormalizeLocalPath(library.Root)
	if err != nil {
		return nil, fmt.Errorf("normalize library scan root: %w", err)
	}
	if root == "" {
		return nil, fmt.Errorf("normalize library scan root: %w", utils.ErrEmptyPath)
	}
	copyLibrary := *library
	copyLibrary.Root = root
	return &copyLibrary, nil
}

func affectedSeriesIDs(progress *scanSessionProgress) []string {
	ids := make([]string, 0, len(progress.series))
	for id := range progress.series {
		if id != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func (s *ScannerServiceImpl) prepareScannedSeries(ctx context.Context, progress *scanSessionProgress, missingBookIDs []string) error {
	missing := make(map[string]bool, len(missingBookIDs))
	for _, id := range missingBookIDs {
		missing[id] = true
	}
	ids := affectedSeriesIDs(progress)
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		series := progress.series[id]
		if series == nil {
			var err error
			series, err = s.seriesRepo.FindByID(ctx, id)
			if err != nil {
				return fmt.Errorf("find affected series %s: %w", id, err)
			}
			progress.series[id] = series
		}
		if _, loaded := progress.seriesBooks[id]; !loaded {
			books, err := s.bookRepo.FindAllBySeriesID(ctx, id)
			if err != nil {
				return fmt.Errorf("find active series books for numbering: %w", err)
			}
			progress.seriesBooks[id] = books
		}
	}
	// Complete all lookups and numbering writes before any missing-file soft delete.
	for _, id := range ids {
		count, err := s.updateSeriesNumbering(ctx, progress.seriesBooks[id], missing)
		if err != nil {
			return err
		}
		progress.activeCounts[id] = count
	}
	progress.prepared = true
	return nil
}

func (s *ScannerServiceImpl) finalizeScannedSeries(ctx context.Context, progress *scanSessionProgress) error {
	if !progress.prepared {
		if err := s.prepareScannedSeries(ctx, progress, nil); err != nil {
			return err
		}
	}
	for _, id := range affectedSeriesIDs(progress) {
		if err := ctx.Err(); err != nil {
			return err
		}
		series := progress.series[id]
		if err := s.seriesRepo.SyncBookCount(ctx, id); err != nil {
			return fmt.Errorf("synchronize series book count: %w", err)
		}
		series.BookCount = progress.activeCounts[id]
		s.publishScanEvent(ctx, model.SeriesUpdatedEvent(series))
	}
	return nil
}

func (s *ScannerServiceImpl) updateSeriesNumbering(ctx context.Context, books []*model.Book, missing map[string]bool) (int, error) {
	active := activeBooksForNumbering(books, missing)
	updates, numbering, err := buildSeriesNumberingUpdates(ctx, active)
	if err != nil {
		return 0, err
	}
	if err := s.persistSeriesNumbering(ctx, updates, numbering); err != nil {
		return 0, err
	}
	return len(active), nil
}

func activeBooksForNumbering(books []*model.Book, missing map[string]bool) []*model.Book {
	active := make([]*model.Book, 0, len(books))
	for _, book := range books {
		if book != nil && book.DeletedDate == nil && !missing[book.ID] {
			active = append(active, book)
		}
	}
	sort.Slice(active, func(i, j int) bool {
		left, right := active[i], active[j]
		if filepath.Base(left.URL) != filepath.Base(right.URL) {
			return filepath.Base(left.URL) < filepath.Base(right.URL)
		}
		if left.URL != right.URL {
			return left.URL < right.URL
		}
		return left.ID < right.ID
	})
	return active
}

func buildSeriesNumberingUpdates(ctx context.Context, active []*model.Book) ([]*model.Book, []*model.BookMetadata, error) {
	updates := make([]*model.Book, 0)
	numbering := make([]*model.BookMetadata, 0, len(active))
	for i, book := range active {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		number := float64(i + 1)
		name := utils.RemoveExtension(filepath.Base(book.URL))
		numbering = append(numbering, &model.BookMetadata{BookID: book.ID, Number: fmt.Sprintf("%.0f", number), NumberSort: number})
		if book.Number == number && book.Name == name {
			continue
		}
		copyBook := *book
		copyBook.Name, copyBook.Number = name, number
		updates = append(updates, &copyBook)
	}
	return updates, numbering, nil
}

func (s *ScannerServiceImpl) persistSeriesNumbering(ctx context.Context, updates []*model.Book, numbering []*model.BookMetadata) error {
	if len(updates) > 0 {
		if err := s.bookRepo.UpdateScanNumberingBatch(ctx, updates); err != nil {
			return fmt.Errorf("update series book numbering: %w", err)
		}
	}
	if len(numbering) > 0 {
		if err := s.bookMetadataRepo.UpdateAutoNumberingBatch(ctx, numbering); err != nil {
			return fmt.Errorf("update automatic metadata numbering: %w", err)
		}
	}
	for _, book := range updates {
		s.publishScanEvent(ctx, model.BookUpdatedEvent(book))
	}
	return nil
}

func (s *ScannerServiceImpl) publishScanEvent(ctx context.Context, event model.DomainEvent) {
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, event)
	}
}

func scannerForLibrary(library *model.Library) *scanner.Scanner {
	return scanner.NewScannerWithOptions(scanner.ScanOptions{
		ScanCbx:  enabledByDefault(library.ScanCbx),
		ScanPdf:  enabledByDefault(library.ScanPdf),
		ScanEpub: enabledByDefault(library.ScanEpub),
	}).WithExclusions(library.ScanDirectoryExclusions)
}

func enabledByDefault(value *bool) bool {
	return value == nil || *value
}

func (s *ScannerServiceImpl) refreshScannedSidecars(ctx context.Context, library *model.Library, series *model.Series, books []*model.Book, progress *scanSessionProgress) {
	if library.ImportLocalArtwork == nil || !*library.ImportLocalArtwork || s.localArtworkLifecycle == nil || s.thumbnailService == nil {
		return
	}
	lookup := s.scannedSidecarLookup(series, progress)
	if lookup == nil {
		return
	}
	s.refreshScannedSeriesSidecar(ctx, series, lookup)
	s.refreshScannedBookSidecars(ctx, books, lookup)
}

func (s *ScannerServiceImpl) scannedSidecarLookup(series *model.Series, progress *scanSessionProgress) *metadata.ArtworkLookup {
	dir := series.URL
	if series.OneShot {
		dir = filepath.Dir(dir)
	}
	snapshot := progress.directories[dir]
	if snapshot == nil {
		return nil
	}
	lookup := progress.artworkLookups[dir]
	if lookup == nil {
		lookup = metadata.NewLocalArtworkProvider().FromEntries(dir, snapshot.Entries)
		progress.artworkLookups[dir] = lookup
	}
	return lookup
}

func (s *ScannerServiceImpl) refreshScannedSeriesSidecar(ctx context.Context, series *model.Series, lookup *metadata.ArtworkLookup) {
	if !series.OneShot {
		result := s.localArtworkLifecycle.RefreshSeriesArtworkFromLookup(*series, lookup)
		if result.Found {
			thumbnail, err := s.localArtworkLifecycle.CreateSeriesThumbnail(*series, result.ArtworkPath, result.MediaType)
			if err == nil {
				err = s.thumbnailService.AddSeriesThumbnailSidecar(ctx, thumbnail)
			}
			if err != nil {
				log.Printf("Failed to persist series sidecar thumbnail for %s: %v", series.ID, err)
			}
		}
	}
}

func (s *ScannerServiceImpl) refreshScannedBookSidecars(ctx context.Context, books []*model.Book, lookup *metadata.ArtworkLookup) {
	for _, book := range books {
		if ctx.Err() != nil {
			return
		}
		refreshResult := s.localArtworkLifecycle.RefreshBookArtworkFromLookup(*book, lookup)
		if !refreshResult.Found {
			continue
		}
		thumbnail, err := s.localArtworkLifecycle.CreateBookThumbnail(*book, refreshResult.ArtworkPath, refreshResult.MediaType)
		if err == nil {
			err = s.thumbnailService.AddBookThumbnailSidecar(ctx, thumbnail)
		}
		if err != nil {
			log.Printf("Failed to persist book sidecar thumbnail for %s: %v", book.ID, err)
		}
	}
}

func (s *ScannerServiceImpl) ScanSeries(ctx context.Context, seriesID string) error {
	series, err := s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return err
	}
	if series == nil {
		return model.ErrSeriesNotFound
	}

	library, err := s.libraryRepo.FindByID(ctx, series.LibraryID)
	if err != nil {
		return err
	}
	library, err = normalizedScanLibrary(library)
	if err != nil {
		return err
	}
	seriesPath, err := utils.NormalizeLocalPath(series.URL)
	if err != nil || seriesPath == "" {
		return fmt.Errorf("invalid series scan path")
	}
	copySeries := *series
	copySeries.URL = seriesPath

	return s.scanSeriesBooks(ctx, &copySeries, library)
}

// TaskService 任务服务接口
type TaskService interface {
	// CreateTask 创建任务
	CreateTask(ctx context.Context, taskType model.TaskType, data map[string]interface{}) (*model.Task, error)

	// GetPendingTasks 获取待处理任务
	GetPendingTasks(ctx context.Context, limit int) ([]*model.Task, error)

	// GetTaskStatus 获取任务状态统计
	GetTaskStatus(ctx context.Context) (map[model.TaskStatus]int64, error)

	// CancelTask 取消任务
	CancelTask(ctx context.Context, taskID string) error
}

// TaskServiceImpl 任务服务实现
type TaskServiceImpl struct {
	taskRepo repository.TaskRepository
}

// NewTaskService 创建任务服务
func NewTaskService(taskRepo repository.TaskRepository) TaskService {
	return &TaskServiceImpl{taskRepo: taskRepo}
}

func (s *TaskServiceImpl) CreateTask(ctx context.Context, taskType model.TaskType, data map[string]interface{}) (*model.Task, error) {
	task := &model.Task{
		Type:     taskType,
		Priority: model.TaskPriorityDefaultValue,
		Status:   model.TaskStatusPending,
		Data:     data,
	}

	if err := s.taskRepo.Create(ctx, task); err != nil {
		return nil, err
	}

	return task, nil
}

func (s *TaskServiceImpl) GetPendingTasks(ctx context.Context, limit int) ([]*model.Task, error) {
	return s.taskRepo.FindPending(ctx, limit)
}

func (s *TaskServiceImpl) GetTaskStatus(ctx context.Context) (map[model.TaskStatus]int64, error) {
	return s.taskRepo.CountByStatus(ctx)
}

func (s *TaskServiceImpl) CancelTask(ctx context.Context, taskID string) error {
	cancelled, err := s.taskRepo.CancelPending(ctx, taskID)
	if err != nil {
		return err
	}
	if !cancelled {
		return model.ErrValidationFailed
	}
	return nil
}
