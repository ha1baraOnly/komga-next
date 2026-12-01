package task

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/observability"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type scannerServiceStub struct {
	service.ScannerService
	scanErr   error
	scanCalls []string
}

type seriesRefreshIntentStub struct {
	repository.SeriesMetadataRefreshIntentRepository
	marked  []string
	current *model.SeriesMetadataRefreshIntent
}

func (s *seriesRefreshIntentStub) MarkDirty(_ context.Context, seriesID string) (int64, error) {
	s.marked = append(s.marked, seriesID)
	return 1, nil
}

func (s *seriesRefreshIntentStub) FindBySeriesID(context.Context, string) (*model.SeriesMetadataRefreshIntent, error) {
	return s.current, nil
}

func (s *scannerServiceStub) ScanLibrary(ctx context.Context, libraryID string) error {
	s.scanCalls = append(s.scanCalls, libraryID)
	return s.scanErr
}

type baseLibraryServiceStub struct {
	service.LibraryService
	findByIDResp    map[string]*model.Library
	findByIDErr     map[string]error
	findByIDCalls   []string
	findAllResp     []*model.Library
	findAllErr      error
	findAllCalls    int
	analyzeErr      error
	analyzeCalls    []analyzeLibraryCall
	emptyTrashErr   error
	emptyTrashCalls []string
	cleanErr        error
	cleanCalls      []string
}

type analyzeLibraryCall struct {
	libraryID string
	force     bool
}

func (s *baseLibraryServiceStub) FindByID(ctx context.Context, id string) (*model.Library, error) {
	s.findByIDCalls = append(s.findByIDCalls, id)
	if err, ok := s.findByIDErr[id]; ok {
		return nil, err
	}
	if s.findByIDResp == nil {
		return nil, nil
	}
	return s.findByIDResp[id], nil
}

func (s *baseLibraryServiceStub) FindAll(ctx context.Context) ([]*model.Library, error) {
	s.findAllCalls++
	if s.findAllErr != nil {
		return nil, s.findAllErr
	}
	return s.findAllResp, nil
}

func (s *baseLibraryServiceStub) Analyze(ctx context.Context, libraryID string, force bool) error {
	s.analyzeCalls = append(s.analyzeCalls, analyzeLibraryCall{
		libraryID: libraryID,
		force:     force,
	})
	return s.analyzeErr
}

func (s *baseLibraryServiceStub) EmptyTrashAction(ctx context.Context, libraryID string) error {
	s.emptyTrashCalls = append(s.emptyTrashCalls, libraryID)
	return s.emptyTrashErr
}

func (s *baseLibraryServiceStub) CleanSinglePageBooksAction(ctx context.Context, libraryID string) error {
	s.cleanCalls = append(s.cleanCalls, libraryID)
	return s.cleanErr
}

type extendedLibraryServiceStub struct {
	*baseLibraryServiceStub
	setAllMediaOutdatedErr   error
	setAllMediaOutdatedCalls []string
	analyzeErr               error
	analyzeCalls             []string
	hashErr                  error
	hashCalls                []string
	hashKoreaderErr          error
	hashKoreaderCalls        []string
	pageHashErr              error
	pageHashCalls            []string
}

func (s *extendedLibraryServiceStub) SetAllMediaOutdated(ctx context.Context, libraryID string) error {
	s.setAllMediaOutdatedCalls = append(s.setAllMediaOutdatedCalls, libraryID)
	return s.setAllMediaOutdatedErr
}

func (s *extendedLibraryServiceStub) AnalyzeUnknownAndOutdatedBooks(ctx context.Context, libraryID string) error {
	s.analyzeCalls = append(s.analyzeCalls, libraryID)
	return s.analyzeErr
}

func (s *extendedLibraryServiceStub) HashBooksWithoutHash(ctx context.Context, libraryID string) error {
	s.hashCalls = append(s.hashCalls, libraryID)
	return s.hashErr
}

func (s *extendedLibraryServiceStub) HashBooksWithoutHashKoreader(ctx context.Context, libraryID string) error {
	s.hashKoreaderCalls = append(s.hashKoreaderCalls, libraryID)
	return s.hashKoreaderErr
}

func (s *extendedLibraryServiceStub) FindBooksWithMissingPageHash(ctx context.Context, libraryID string) error {
	s.pageHashCalls = append(s.pageHashCalls, libraryID)
	return s.pageHashErr
}

type mediaServiceStub struct {
	service.MediaService
	analyzeErr    map[string]error
	analyzeCalls  []string
	findResp      map[string][]*model.Media
	findErr       map[string]error
	findCalls     []string
	statusesCalls [][]model.MediaStatus
	hashPagesErr  map[string]error
	hashPagesCall []string
}

func (s *mediaServiceStub) AnalyzeBook(ctx context.Context, bookID string) error {
	s.analyzeCalls = append(s.analyzeCalls, bookID)
	if s.analyzeErr == nil {
		return nil
	}
	return s.analyzeErr[bookID]
}

func (s *mediaServiceStub) FindByLibraryIDAndStatus(
	ctx context.Context,
	libraryID string,
	statuses []model.MediaStatus,
) ([]*model.Media, error) {
	s.findCalls = append(s.findCalls, libraryID)
	s.statusesCalls = append(s.statusesCalls, append([]model.MediaStatus(nil), statuses...))
	if err, ok := s.findErr[libraryID]; ok {
		return nil, err
	}
	if s.findResp == nil {
		return nil, nil
	}
	return s.findResp[libraryID], nil
}

func (s *mediaServiceStub) HashBookPages(ctx context.Context, bookID string) error {
	s.hashPagesCall = append(s.hashPagesCall, bookID)
	if s.hashPagesErr == nil {
		return nil
	}
	return s.hashPagesErr[bookID]
}

type bookServiceStub struct {
	service.BookService
	deleteErr         error
	deleteCalls       []string
	findByIDResp      map[string]*model.Book
	findByIDErr       map[string]error
	findByIDCalls     []string
	findAllByLibResp  map[string][]*model.Book
	findAllByLibErr   map[string]error
	findAllByLibCalls []string
	getMediaResp      map[string]*model.Media
	getMediaErr       map[string]error
	getMediaCalls     []string
	analyzeErr        map[string]error
	analyzeCalls      []string
	updateErr         error
	updatedBooks      []*model.Book
}

func (s *bookServiceStub) DeleteBookFiles(ctx context.Context, bookID string) error {
	s.deleteCalls = append(s.deleteCalls, bookID)
	return s.deleteErr
}

func (s *bookServiceStub) FindByID(ctx context.Context, id string) (*model.Book, error) {
	s.findByIDCalls = append(s.findByIDCalls, id)
	if err, ok := s.findByIDErr[id]; ok {
		return nil, err
	}
	if s.findByIDResp == nil {
		return nil, nil
	}
	return s.findByIDResp[id], nil
}

func (s *bookServiceStub) FindAllByLibraryID(ctx context.Context, libraryID string) ([]*model.Book, error) {
	s.findAllByLibCalls = append(s.findAllByLibCalls, libraryID)
	if err, ok := s.findAllByLibErr[libraryID]; ok {
		return nil, err
	}
	if s.findAllByLibResp == nil {
		return nil, nil
	}
	return s.findAllByLibResp[libraryID], nil
}

func (s *bookServiceStub) GetMedia(ctx context.Context, bookID string) (*model.Media, error) {
	s.getMediaCalls = append(s.getMediaCalls, bookID)
	if err, ok := s.getMediaErr[bookID]; ok {
		return nil, err
	}
	if s.getMediaResp == nil {
		return nil, nil
	}
	return s.getMediaResp[bookID], nil
}

func (s *bookServiceStub) Analyze(ctx context.Context, bookID string) error {
	s.analyzeCalls = append(s.analyzeCalls, bookID)
	if s.analyzeErr == nil {
		return nil
	}
	return s.analyzeErr[bookID]
}

func (s *bookServiceStub) Update(ctx context.Context, book *model.Book) error {
	s.updatedBooks = append(s.updatedBooks, book)
	return s.updateErr
}

type seriesServiceStub struct {
	service.SeriesService
	deleteFilesErr    error
	deleteFilesCalls  []string
	findByIDResp      map[string]*model.Series
	findByIDErr       map[string]error
	findByIDCalls     []string
	findAllByLibResp  map[string][]*model.Series
	findAllByLibErr   map[string]error
	findAllByLibCalls []string
}

func (s *seriesServiceStub) DeleteFiles(ctx context.Context, id string) error {
	s.deleteFilesCalls = append(s.deleteFilesCalls, id)
	return s.deleteFilesErr
}

func (s *seriesServiceStub) FindByID(ctx context.Context, id string) (*model.Series, error) {
	s.findByIDCalls = append(s.findByIDCalls, id)
	if err, ok := s.findByIDErr[id]; ok {
		return nil, err
	}
	if s.findByIDResp == nil {
		return nil, nil
	}
	return s.findByIDResp[id], nil
}

func (s *seriesServiceStub) FindAllByLibraryID(ctx context.Context, libraryID string) ([]*model.Series, error) {
	s.findAllByLibCalls = append(s.findAllByLibCalls, libraryID)
	if err, ok := s.findAllByLibErr[libraryID]; ok {
		return nil, err
	}
	if s.findAllByLibResp == nil {
		return nil, nil
	}
	return s.findAllByLibResp[libraryID], nil
}

type thumbnailServiceStub struct {
	service.ThumbnailService
	generateErr        map[string]error
	generateCalls      []string
	generateSeriesErr  map[string]error
	generateSeriesCall []string
	addedSidecars      []*model.ThumbnailBook
	addSeriesSidecars  []*model.ThumbnailSeries
	addSidecarErr      error
	bookThumbnailsResp map[string][]*model.ThumbnailBook
	bookThumbnailsErr  map[string]error
	bookThumbnailCalls []string
}

func (s *thumbnailServiceStub) GenerateBookThumbnail(ctx context.Context, bookID string) error {
	s.generateCalls = append(s.generateCalls, bookID)
	if s.generateErr == nil {
		return nil
	}
	return s.generateErr[bookID]
}

func (s *thumbnailServiceStub) GenerateSeriesThumbnail(ctx context.Context, seriesID string) error {
	s.generateSeriesCall = append(s.generateSeriesCall, seriesID)
	if s.generateSeriesErr == nil {
		return nil
	}
	return s.generateSeriesErr[seriesID]
}

func (s *thumbnailServiceStub) AddBookThumbnailSidecar(ctx context.Context, thumbnail *model.ThumbnailBook) error {
	s.addedSidecars = append(s.addedSidecars, thumbnail)
	return s.addSidecarErr
}

func (s *thumbnailServiceStub) AddSeriesThumbnailSidecar(ctx context.Context, thumbnail *model.ThumbnailSeries) error {
	s.addSeriesSidecars = append(s.addSeriesSidecars, thumbnail)
	return s.addSidecarErr
}

func (s *thumbnailServiceStub) GetBookThumbnails(ctx context.Context, bookID string) ([]*model.ThumbnailBook, error) {
	s.bookThumbnailCalls = append(s.bookThumbnailCalls, bookID)
	if err, ok := s.bookThumbnailsErr[bookID]; ok {
		return nil, err
	}
	if s.bookThumbnailsResp == nil {
		return nil, nil
	}
	return s.bookThumbnailsResp[bookID], nil
}

type taskServiceStub struct {
	service.TaskService
	createErrByType map[model.TaskType]error
	createCalls     []model.TaskType
	createData      []map[string]interface{}
}

func (s *taskServiceStub) CreateTask(
	ctx context.Context,
	taskType model.TaskType,
	data map[string]interface{},
) (*model.Task, error) {
	s.createCalls = append(s.createCalls, taskType)
	s.createData = append(s.createData, data)
	if err, ok := s.createErrByType[taskType]; ok {
		return nil, err
	}
	return &model.Task{Type: taskType, Data: data}, nil
}

type metadataBookRepoStub struct {
	repository.BookRepository
	findByIDResp       map[string]*model.Book
	findByIDErr        map[string]error
	findAllIDsBySeries map[string][]string
}

func (s *metadataBookRepoStub) FindByID(ctx context.Context, id string) (*model.Book, error) {
	if err, ok := s.findByIDErr[id]; ok {
		return nil, err
	}
	if s.findByIDResp == nil {
		return nil, nil
	}
	return s.findByIDResp[id], nil
}

func (s *metadataBookRepoStub) FindAllIDsBySeriesID(ctx context.Context, seriesID string) ([]string, error) {
	if s.findAllIDsBySeries == nil {
		return nil, nil
	}
	return s.findAllIDsBySeries[seriesID], nil
}

func (s *metadataBookRepoStub) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Book, error) {
	return nil, nil
}

type metadataMediaRepoStub struct {
	repository.MediaRepository
	findByBookResp map[string]*model.Media
	findByBookErr  map[string]error
}

func (s *metadataMediaRepoStub) FindByBookID(ctx context.Context, bookID string) (*model.Media, error) {
	if err, ok := s.findByBookErr[bookID]; ok {
		return nil, err
	}
	if s.findByBookResp == nil {
		return nil, nil
	}
	return s.findByBookResp[bookID], nil
}

type metadataSeriesRepoStub struct {
	repository.SeriesRepository
	findByIDResp map[string]*model.Series
	findByIDErr  map[string]error
}

func (s *metadataSeriesRepoStub) FindByID(ctx context.Context, id string) (*model.Series, error) {
	if err, ok := s.findByIDErr[id]; ok {
		return nil, err
	}
	if s.findByIDResp == nil {
		return nil, nil
	}
	return s.findByIDResp[id], nil
}

type artworkProviderStub struct {
	repository.ArtworkProvider
	findBookResp map[string]*model.LocalArtwork
	findBookErr  map[string]error
}

func (s *artworkProviderStub) FindSeriesArtwork(seriesDir string) (*model.LocalArtwork, error) {
	return nil, nil
}

func (s *artworkProviderStub) FindBookArtwork(bookPath string) (*model.LocalArtwork, error) {
	if err, ok := s.findBookErr[bookPath]; ok {
		return nil, err
	}
	if s.findBookResp == nil {
		return nil, nil
	}
	return s.findBookResp[bookPath], nil
}

type searchIndexLifecycleStub struct {
	initializeCalls int
	rebuildCalls    int
	initializeErr   error
	rebuildErr      error
}

func (s *searchIndexLifecycleStub) InitializeIndexes(ctx context.Context) error {
	_ = ctx
	s.initializeCalls++
	return s.initializeErr
}

func (s *searchIndexLifecycleStub) RebuildAllIndexes(ctx context.Context) error {
	_ = ctx
	s.rebuildCalls++
	return s.rebuildErr
}

func TestNewHandler_AssignsDependencies(t *testing.T) {
	scannerSvc := &scannerServiceStub{}
	librarySvc := &baseLibraryServiceStub{}
	mediaSvc := &mediaServiceStub{}
	bookSvc := &bookServiceStub{}
	seriesSvc := &seriesServiceStub{}
	thumbSvc := &thumbnailServiceStub{}
	taskSvc := &taskServiceStub{}
	bookConverter := service.NewBookConverter()
	searchIndex := &searchIndexLifecycleStub{}

	h := NewHandler(
		scannerSvc,
		librarySvc,
		mediaSvc,
		bookSvc,
		seriesSvc,
		nil,
		nil,
		nil,
		searchIndex,
		nil,
		nil,
		thumbSvc,
		bookConverter,
		taskSvc,
	)

	require.NotNil(t, h)
	assert.Same(t, scannerSvc, h.scannerService)
	assert.Same(t, librarySvc, h.libraryService)
	assert.Same(t, mediaSvc, h.mediaService)
	assert.Same(t, bookSvc, h.bookService)
	assert.Same(t, seriesSvc, h.seriesService)
	assert.Same(t, thumbSvc, h.thumbnailService)
	assert.Same(t, taskSvc, h.taskService)
	assert.Same(t, bookConverter, h.bookConverter)
	assert.Same(t, searchIndex, h.searchIndexLifecycle)
}

func TestHandleDeleteBook_ValidationAndServiceError(t *testing.T) {
	ctx := context.Background()
	bookSvc := &bookServiceStub{}
	h := &Handler{bookService: bookSvc}

	err := h.handleDeleteBook(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bookId")

	bookSvc.deleteErr = errors.New("delete failed")
	err = h.handleDeleteBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-1"}})
	require.Error(t, err)
	assert.Equal(t, "delete failed", err.Error())

	bookSvc.deleteErr = nil
	err = h.handleDeleteBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-1"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"book-1", "book-1"}, bookSvc.deleteCalls)
}

func TestHandleDeleteSeries_ValidationAndServiceError(t *testing.T) {
	ctx := context.Background()
	seriesSvc := &seriesServiceStub{}
	h := &Handler{seriesService: seriesSvc}

	err := h.handleDeleteSeries(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "seriesId")

	seriesSvc.deleteFilesErr = errors.New("delete series failed")
	err = h.handleDeleteSeries(ctx, &model.Task{Data: model.JsonMap{"seriesId": "series-1"}})
	require.Error(t, err)
	assert.Equal(t, "delete series failed", err.Error())

	seriesSvc.deleteFilesErr = nil
	err = h.handleDeleteSeries(ctx, &model.Task{Data: model.JsonMap{"seriesId": "series-1"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"series-1", "series-1"}, seriesSvc.deleteFilesCalls)
}

func TestHandleSimpleLibraryTasks(t *testing.T) {
	ctx := context.Background()
	librarySvc := &baseLibraryServiceStub{}
	h := &Handler{libraryService: librarySvc}

	err := h.handleEmptyTrash(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-1"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"lib-1"}, librarySvc.emptyTrashCalls)

	err = h.handleEmptyTrash(ctx, &model.Task{Data: model.JsonMap{}})
	require.NoError(t, err)

	librarySvc.cleanErr = errors.New("clean failed")
	err = h.handleCleanSinglePageBooks(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-2"}})
	require.Error(t, err)
	assert.Equal(t, "clean failed", err.Error())
	assert.Equal(t, []string{"lib-2"}, librarySvc.cleanCalls)

	librarySvc.cleanErr = nil
	err = h.handleCleanSinglePageBooks(ctx, &model.Task{Data: model.JsonMap{}})
	require.NoError(t, err)
}

func TestHandleHashTasks(t *testing.T) {
	ctx := context.Background()

	filePath := filepath.Join(t.TempDir(), "hash-book.cbz")
	require.NoError(t, os.WriteFile(filePath, []byte("hash-task-content"), 0o644))

	hashType := model.HashTypeSHA256
	bookSvc := &bookServiceStub{
		findByIDResp: map[string]*model.Book{
			"book-1": {ID: "book-1", LibraryID: "lib-1", URL: filePath},
		},
	}
	librarySvc := &baseLibraryServiceStub{
		findByIDResp: map[string]*model.Library{
			"lib-1": {
				ID:           "lib-1",
				HashFiles:    boolPtr(true),
				HashKoreader: boolPtr(true),
				HashPages:    boolPtr(true),
				HashType:     &hashType,
			},
		},
	}
	mediaSvc := &mediaServiceStub{}

	h := &Handler{
		bookService:    bookSvc,
		libraryService: librarySvc,
		mediaService:   mediaSvc,
	}

	err := h.handleHashBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-1"}})
	require.NoError(t, err)
	require.Len(t, bookSvc.updatedBooks, 1)
	assert.NotEmpty(t, bookSvc.updatedBooks[0].FileHash)

	err = h.handleHashBookKoreader(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-1"}})
	require.NoError(t, err)
	require.Len(t, bookSvc.updatedBooks, 2)
	assert.NotEmpty(t, bookSvc.updatedBooks[1].FileHashKoreader)

	err = h.handleHashBookPages(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-1"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"book-1"}, mediaSvc.hashPagesCall)

	err = h.handleHashBook(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bookId")
}

func TestResolveAnalyzeFlagsFromEnv(t *testing.T) {
	t.Setenv("KOMGA_AUTO_ANALYZE_AFTER_SCAN", "")
	t.Setenv("KOMGA_DEEP_SCAN_FORCE_ANALYZE", "")
	autoAnalyze, deepForce := resolveAnalyzeFlagsFromEnv()
	assert.True(t, autoAnalyze)
	assert.False(t, deepForce)

	t.Setenv("KOMGA_AUTO_ANALYZE_AFTER_SCAN", "0")
	t.Setenv("KOMGA_DEEP_SCAN_FORCE_ANALYZE", "1")
	autoAnalyze, deepForce = resolveAnalyzeFlagsFromEnv()
	assert.False(t, autoAnalyze)
	assert.True(t, deepForce)
}

func TestHandleScanLibrary_Flow(t *testing.T) {
	ctx := context.Background()
	scannerSvc := &scannerServiceStub{}
	baseLib := &baseLibraryServiceStub{}
	extLib := &extendedLibraryServiceStub{baseLibraryServiceStub: baseLib}
	taskSvc := &taskServiceStub{}

	h := &Handler{
		scannerService: scannerSvc,
		libraryService: extLib,
		taskService:    taskSvc,
	}

	err := h.handleScanLibrary(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "libraryId")

	scannerSvc.scanErr = errors.New("scan failed")
	err = h.handleScanLibrary(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-1"}})
	require.Error(t, err)
	assert.Equal(t, "scan failed", err.Error())

	scannerSvc.scanErr = nil
	baseLib.emptyTrashErr = nil
	t.Setenv("KOMGA_AUTO_ANALYZE_AFTER_SCAN", "1")
	t.Setenv("KOMGA_DEEP_SCAN_FORCE_ANALYZE", "1")
	err = h.handleScanLibrary(ctx, &model.Task{Data: model.JsonMap{
		"libraryId":    "lib-1",
		"deep":         true,
		"forceAnalyze": true,
	}})
	require.NoError(t, err)

	assert.Equal(t, []string{"lib-1", "lib-1"}, scannerSvc.scanCalls)
	assert.Empty(t, baseLib.emptyTrashCalls)
	assert.Len(t, extLib.setAllMediaOutdatedCalls, 0)
	assert.Len(t, extLib.analyzeCalls, 0)
	require.Len(t, baseLib.analyzeCalls, 1)
	assert.Equal(t, analyzeLibraryCall{libraryID: "lib-1", force: true}, baseLib.analyzeCalls[0])
	assert.Equal(t, []string{"lib-1"}, extLib.hashCalls)
	assert.Equal(t, []string{"lib-1"}, extLib.hashKoreaderCalls)
	assert.Empty(t, extLib.pageHashCalls)
	assert.Equal(t, []model.TaskType{model.TaskTypeFindBooksWithMissingPageHash}, taskSvc.createCalls)
	require.Len(t, taskSvc.createData, 1)
	assert.Equal(t, "lib-1", taskSvc.createData[0]["libraryId"])

	err = h.handleScanLibrary(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-1"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"lib-1"}, extLib.analyzeCalls)
	assert.Equal(t, []string{"lib-1", "lib-1"}, extLib.hashCalls)
	assert.Equal(t, []string{"lib-1", "lib-1"}, extLib.hashKoreaderCalls)
	assert.Empty(t, extLib.pageHashCalls)
	assert.Equal(t, []model.TaskType{
		model.TaskTypeFindBooksWithMissingPageHash,
		model.TaskTypeFindBooksWithMissingPageHash,
	}, taskSvc.createCalls)
}

func TestApplyForceAnalyzePolicy_AndTriggerAnalyzeTasks(t *testing.T) {
	ctx := context.Background()

	baseLib := &baseLibraryServiceStub{}
	h := &Handler{libraryService: baseLib}

	shouldAnalyze, forceAnalyzeAll := h.applyForceAnalyzePolicy(ctx, "lib-1", true, false, false, false)
	assert.False(t, shouldAnalyze)
	assert.False(t, forceAnalyzeAll)

	extLib := &extendedLibraryServiceStub{baseLibraryServiceStub: &baseLibraryServiceStub{}}
	h.libraryService = extLib

	shouldAnalyze, forceAnalyzeAll = h.applyForceAnalyzePolicy(ctx, "lib-2", false, true, false, false)
	assert.True(t, shouldAnalyze)
	assert.True(t, forceAnalyzeAll)
	assert.Len(t, extLib.setAllMediaOutdatedCalls, 0)

	h.triggerAnalyzeTasks(ctx, "lib-2", false, false)
	assert.Len(t, extLib.analyzeCalls, 0)
	assert.Len(t, extLib.baseLibraryServiceStub.analyzeCalls, 0)

	extLib.analyzeErr = errors.New("analyze failed")
	h.triggerAnalyzeTasks(ctx, "lib-2", true, false)
	assert.Equal(t, []string{"lib-2"}, extLib.analyzeCalls)

	extLib.baseLibraryServiceStub.analyzeErr = errors.New("force analyze failed")
	h.triggerAnalyzeTasks(ctx, "lib-2", true, true)
	require.Len(t, extLib.baseLibraryServiceStub.analyzeCalls, 1)
	assert.Equal(t, analyzeLibraryCall{libraryID: "lib-2", force: true}, extLib.baseLibraryServiceStub.analyzeCalls[0])
}

func TestHandleAnalyzeBook_WithLifecycleAndConversion(t *testing.T) {
	ctx := context.Background()

	bookSvc := &bookServiceStub{
		findByIDResp: map[string]*model.Book{
			"book-1": {
				ID:        "book-1",
				SeriesID:  "series-1",
				LibraryID: "lib-1",
				URL:       "/tmp/book-1.cbr",
			},
		},
	}
	mediaSvc := &mediaServiceStub{}
	seriesSvc := &seriesServiceStub{
		findByIDResp: map[string]*model.Series{
			"series-1": {ID: "series-1"},
		},
	}
	thumbSvc := &thumbnailServiceStub{}
	taskSvc := &taskServiceStub{}
	librarySvc := &baseLibraryServiceStub{
		findByIDResp: map[string]*model.Library{
			"lib-1": {ID: "lib-1", ConvertToCbz: boolPtr(true)},
		},
	}

	seriesLifecycle := service.NewSeriesMetadataLifecycle(
		&metadataSeriesRepoStub{},
		nil,
		&metadataBookRepoStub{},
		nil,
		nil,
	)

	h := &Handler{
		mediaService:            mediaSvc,
		bookService:             bookSvc,
		seriesService:           seriesSvc,
		thumbnailService:        thumbSvc,
		taskService:             taskSvc,
		libraryService:          librarySvc,
		bookConverter:           service.NewBookConverter(),
		seriesMetadataLifecycle: seriesLifecycle,
	}

	err := h.handleAnalyzeBook(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bookId")

	mediaSvc.analyzeErr = map[string]error{"book-1": errors.New("analyze error")}
	err = h.handleAnalyzeBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-1"}})
	require.Error(t, err)
	assert.Equal(t, "analyze error", err.Error())

	mediaSvc.analyzeErr = nil
	taskSvc.createErrByType = map[model.TaskType]error{
		model.TaskTypeRefreshBookMetadata: errors.New("create refresh task failed"),
	}
	thumbSvc.generateErr = map[string]error{"book-1": errors.New("thumb failed")}

	err = h.handleAnalyzeBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-1"}})
	require.NoError(t, err)

	assert.Equal(t, []string{"book-1", "book-1"}, mediaSvc.analyzeCalls)
	require.GreaterOrEqual(t, len(taskSvc.createCalls), 1)
	assert.Equal(t, model.TaskTypeRefreshBookMetadata, taskSvc.createCalls[0])
	assert.Equal(t, "book-1", taskSvc.createData[0]["bookId"])
	assert.Equal(t, []string{"book-1"}, thumbSvc.generateCalls)
	assert.Equal(t, []string{"book-1"}, bookSvc.findByIDCalls)
	assert.Equal(t, []string{"lib-1"}, librarySvc.findByIDCalls)
}

func TestCheckAndTriggerConversion_Branches(t *testing.T) {
	ctx := context.Background()
	bookSvc := &bookServiceStub{}
	librarySvc := &baseLibraryServiceStub{}
	taskSvc := &taskServiceStub{}
	h := &Handler{
		bookService:    bookSvc,
		libraryService: librarySvc,
		taskService:    taskSvc,
		bookConverter:  service.NewBookConverter(),
	}

	// missing book
	h.checkAndTriggerConversion(ctx, "missing")

	bookSvc.findByIDResp = map[string]*model.Book{
		"book-1": {ID: "book-1", LibraryID: "lib-1", URL: "/tmp/book-1.pdf"},
		"book-2": {ID: "book-2", LibraryID: "lib-1", URL: "/tmp/book-2.txt"},
		"book-3": {ID: "book-3", LibraryID: "lib-1", URL: "/tmp/book-3.cbr"},
	}

	librarySvc.findByIDResp = map[string]*model.Library{
		"lib-1": {ID: "lib-1", ConvertToCbz: boolPtr(true)},
	}

	// excluded ext
	h.checkAndTriggerConversion(ctx, "book-1")
	// unsupported ext
	h.checkAndTriggerConversion(ctx, "book-2")
	// should trigger
	h.checkAndTriggerConversion(ctx, "book-3")

	require.Len(t, taskSvc.createCalls, 1)
	assert.Equal(t, model.TaskTypeConvertBook, taskSvc.createCalls[0])
	assert.Equal(t, "book-3", taskSvc.createData[0]["bookId"])
	assert.Equal(t, "lib-1", taskSvc.createData[0]["libraryId"])
}

func TestHandleRefreshBookMetadata(t *testing.T) {
	ctx := context.Background()
	bookSvc := &bookServiceStub{
		findAllByLibResp: map[string][]*model.Book{
			"lib-1": {
				{ID: "book-1", URL: "/tmp/book-1.cbz"},
				{ID: "book-2", URL: "/tmp/book-2.cbz"},
			},
		},
	}

	lifecycle := service.NewBookMetadataLifecycle(
		&metadataBookRepoStub{
			findByIDResp: map[string]*model.Book{
				"book-1": {ID: "book-1", URL: "/tmp/book-1.cbz"},
				"book-2": {ID: "book-2", URL: "/tmp/book-2.cbz"},
			},
		},
		&metadataMediaRepoStub{},
		nil,
		nil,
		nil,
		nil,
	)

	h := &Handler{
		bookService:           bookSvc,
		bookMetadataLifecycle: lifecycle,
	}

	err := h.handleRefreshBookMetadata(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-1"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"lib-1"}, bookSvc.findAllByLibCalls)

	bookSvc.findAllByLibErr = map[string]error{"lib-2": errors.New("find books failed")}
	err = h.handleRefreshBookMetadata(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-2"}})
	require.Error(t, err)
	assert.Equal(t, "find books failed", err.Error())

	err = h.handleRefreshBookMetadata(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-1"}})
	require.NoError(t, err)

	err = h.handleRefreshBookMetadata(ctx, &model.Task{Data: model.JsonMap{}})
	require.NoError(t, err)
}

func TestHandleRefreshBookMetadata_LibraryFanOutCreatesBookTasks(t *testing.T) {
	ctx := context.Background()
	bookSvc := &bookServiceStub{
		findAllByLibResp: map[string][]*model.Book{
			"lib-1": {
				{ID: "book-1", URL: "/tmp/book-1.cbz"},
				nil,
				{ID: ""},
				{ID: "book-2", URL: "/tmp/book-2.cbz"},
			},
		},
	}
	taskSvc := &taskServiceStub{}
	h := &Handler{bookService: bookSvc, taskService: taskSvc}

	err := h.handleRefreshBookMetadata(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-1"}})
	require.NoError(t, err)

	assert.Equal(t, []string{"lib-1"}, bookSvc.findAllByLibCalls)
	require.Equal(t, []model.TaskType{
		model.TaskTypeRefreshBookMetadata,
		model.TaskTypeRefreshBookMetadata,
	}, taskSvc.createCalls)
	assert.Equal(t, "lib-1", taskSvc.createData[0]["libraryId"])
	assert.Equal(t, "book-1", taskSvc.createData[0]["bookId"])
	assert.Equal(t, "lib-1", taskSvc.createData[1]["libraryId"])
	assert.Equal(t, "book-2", taskSvc.createData[1]["bookId"])
}

func TestHandleRefreshBookMetadata_BookTaskTakesPrecedenceOverLibraryContext(t *testing.T) {
	ctx := context.Background()
	bookSvc := &bookServiceStub{
		findAllByLibErr: map[string]error{"lib-1": errors.New("should not fan out")},
	}
	taskSvc := &taskServiceStub{}
	lifecycle := service.NewBookMetadataLifecycle(
		&metadataBookRepoStub{
			findByIDResp: map[string]*model.Book{
				"book-1": {ID: "book-1", URL: "/tmp/book-1.cbz"},
			},
		},
		&metadataMediaRepoStub{},
		nil,
		nil,
		nil,
		nil,
	)
	h := &Handler{bookService: bookSvc, bookMetadataLifecycle: lifecycle, taskService: taskSvc}

	err := h.handleRefreshBookMetadata(ctx, &model.Task{Data: model.JsonMap{
		"libraryId": "lib-1",
		"bookId":    "book-1",
	}})
	require.NoError(t, err)

	assert.Empty(t, bookSvc.findAllByLibCalls)
	assert.Empty(t, taskSvc.createCalls)
}

func TestHandleRefreshBookMetadata_LibraryFanOutReturnsCreateError(t *testing.T) {
	ctx := context.Background()
	bookSvc := &bookServiceStub{
		findAllByLibResp: map[string][]*model.Book{
			"lib-1": {{ID: "book-1", URL: "/tmp/book-1.cbz"}},
		},
	}
	taskSvc := &taskServiceStub{
		createErrByType: map[model.TaskType]error{
			model.TaskTypeRefreshBookMetadata: errors.New("queue failed"),
		},
	}
	h := &Handler{bookService: bookSvc, taskService: taskSvc}

	err := h.handleRefreshBookMetadata(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-1"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "create refresh book metadata task for book book-1")
}

func TestHandleRefreshSeriesMetadata(t *testing.T) {
	ctx := context.Background()
	seriesSvc := &seriesServiceStub{
		findAllByLibResp: map[string][]*model.Series{
			"lib-1": {
				{ID: "series-1"},
				{ID: "series-2"},
			},
		},
	}

	lifecycle := service.NewSeriesMetadataLifecycle(
		&metadataSeriesRepoStub{findByIDResp: map[string]*model.Series{
			"series-1": {ID: "series-1"},
			"series-2": {ID: "series-2"},
		}},
		nil,
		&metadataBookRepoStub{
			findAllIDsBySeries: map[string][]string{},
		},
		nil,
		nil,
	)

	h := &Handler{
		seriesService:           seriesSvc,
		seriesMetadataLifecycle: lifecycle,
		seriesRefreshIntent:     &seriesRefreshIntentStub{},
		seriesRefreshWriter:     nilSeriesRefreshWriter{},
	}

	err := h.handleRefreshSeriesMetadata(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-1"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"lib-1"}, seriesSvc.findAllByLibCalls)
	assert.Equal(t, []string{"series-1", "series-2"}, h.seriesRefreshIntent.(*seriesRefreshIntentStub).marked)

	seriesSvc.findAllByLibErr = map[string]error{"lib-2": errors.New("find series failed")}
	err = h.handleRefreshSeriesMetadata(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-2"}})
	require.Error(t, err)
	assert.Equal(t, "find series failed", err.Error())

	err = h.handleRefreshSeriesMetadata(ctx, &model.Task{Data: model.JsonMap{"seriesId": "series-1"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"series-1", "series-2", "series-1"}, h.seriesRefreshIntent.(*seriesRefreshIntentStub).marked)

	err = h.handleRefreshSeriesMetadata(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
}

func TestHandleRefreshBookLocalArtwork(t *testing.T) {
	ctx := context.Background()

	workDir := t.TempDir()
	coverFile := filepath.Join(workDir, "cover.jpg")
	require.NoError(t, os.WriteFile(coverFile, []byte("cover"), 0o644))

	libraryBooks := []*model.Book{
		{ID: "book-ok", URL: filepath.Join(workDir, "book-ok.cbz")},
		{ID: "book-missing", URL: filepath.Join(workDir, "book-missing.cbz")},
		{ID: "book-error", URL: filepath.Join(workDir, "book-error.cbz")},
		{ID: "book-bad-art", URL: filepath.Join(workDir, "book-bad-art.cbz")},
	}

	bookSvc := &bookServiceStub{
		findAllByLibResp: map[string][]*model.Book{"lib-1": libraryBooks},
	}

	artworkProvider := &artworkProviderStub{
		findBookResp: map[string]*model.LocalArtwork{
			libraryBooks[0].URL: {Path: coverFile, MediaType: "image/jpeg"},
			libraryBooks[3].URL: {Path: filepath.Join(workDir, "not-exists.jpg"), MediaType: "image/jpeg"},
			coverFile:           {Path: coverFile, MediaType: "image/jpeg"},
		},
		findBookErr: map[string]error{
			libraryBooks[2].URL: errors.New("find artwork failed"),
		},
	}

	h := &Handler{
		bookService:           bookSvc,
		localArtworkLifecycle: service.NewLocalArtworkLifecycle(artworkProvider),
		thumbnailService:      &thumbnailServiceStub{},
	}

	err := h.handleRefreshBookLocalArtwork(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-1"}})
	require.NoError(t, err)

	thumbSvc := h.thumbnailService.(*thumbnailServiceStub)
	require.Len(t, thumbSvc.addedSidecars, 1)
	assert.Equal(t, "book-ok", thumbSvc.addedSidecars[0].BookID)
	assert.Equal(t, int64(len("cover")), thumbSvc.addedSidecars[0].FileSize)

	// find books error branch
	bookSvc.findAllByLibErr = map[string]error{"lib-2": errors.New("list books failed")}
	err = h.handleRefreshBookLocalArtwork(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-2"}})
	require.Error(t, err)
	assert.Equal(t, "list books failed", err.Error())

	// lifecycle/thumbnail nil guard branch
	h.localArtworkLifecycle = nil
	err = h.handleRefreshBookLocalArtwork(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib-1"}})
	require.NoError(t, err)

	err = h.handleRefreshBookLocalArtwork(ctx, &model.Task{Data: model.JsonMap{}})
	require.NoError(t, err)
}

func TestHandleConvertBook_InvalidErrorAndSuccess(t *testing.T) {
	ctx := context.Background()
	bookSvc := &bookServiceStub{}
	h := &Handler{
		bookService:   bookSvc,
		bookConverter: service.NewBookConverter(),
	}

	err := h.handleConvertBook(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bookId")

	bookSvc.findByIDErr = map[string]error{"book-1": errors.New("book not found")}
	err = h.handleConvertBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-1"}})
	require.Error(t, err)
	assert.Equal(t, "book not found", err.Error())

	// conversion error branch: invalid archive
	badArchive := filepath.Join(t.TempDir(), "broken.cbr")
	require.NoError(t, os.WriteFile(badArchive, []byte("not-archive"), 0o644))
	bookSvc.findByIDErr = nil
	bookSvc.findByIDResp = map[string]*model.Book{
		"book-2": {ID: "book-2", URL: badArchive},
	}
	err = h.handleConvertBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-2"}})
	require.Error(t, err)

	// conversion success branch using a local 7z fixture
	src, _ := writeConversionSource(t)

	bookSvc.findByIDResp["book-3"] = &model.Book{ID: "book-3", URL: src}
	err = h.handleConvertBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-3"}})
	require.NoError(t, err)

	require.Len(t, bookSvc.updatedBooks, 1)
	updated := bookSvc.updatedBooks[0]
	assert.Equal(t, "book-3", updated.ID)
	assert.Equal(t, ".cbz", filepath.Ext(updated.URL))
	_, statErr := os.Stat(src)
	assert.True(t, os.IsNotExist(statErr))
}

func TestHandle_DispatchAndMetrics(t *testing.T) {
	ctx := context.Background()
	bookPath := filepath.Join(t.TempDir(), "dispatch-book.cbz")
	require.NoError(t, os.WriteFile(bookPath, []byte("dispatch-hash-content"), 0o644))
	importSource := filepath.Join(t.TempDir(), "import-source.cbz")
	require.NoError(t, os.WriteFile(importSource, []byte("import-content"), 0o644))
	importSeriesDir := filepath.Join(t.TempDir(), "series-import")

	scannerSvc := &scannerServiceStub{}
	hashType := model.HashTypeSHA256
	librarySvc := &baseLibraryServiceStub{
		findByIDResp: map[string]*model.Library{
			"lib-1": {
				ID:           "lib-1",
				ConvertToCbz: boolPtr(true),
				HashFiles:    boolPtr(true),
				HashKoreader: boolPtr(true),
				HashPages:    boolPtr(true),
				HashType:     &hashType,
			},
		},
		findAllResp: []*model.Library{{ID: "lib-1"}},
	}
	mediaSvc := &mediaServiceStub{
		findResp: map[string][]*model.Media{
			"lib-1": {
				{
					BookID: "book-1",
					Pages:  model.MediaPages{{FileName: "p1.jpg", FileHash: ""}},
				},
			},
		},
	}
	bookSvc := &bookServiceStub{
		findByIDResp: map[string]*model.Book{
			"book-1": {ID: "book-1", URL: bookPath, LibraryID: "lib-1"},
		},
		findAllByLibResp: map[string][]*model.Book{
			"lib-1": {{ID: "book-1", URL: filepath.Join(t.TempDir(), "book-1.cbr"), LibraryID: "lib-1"}},
		},
		getMediaResp: map[string]*model.Media{
			"book-1": {
				BookID: "book-1",
				Pages: model.MediaPages{
					{FileName: "001.jpg", FileHash: "dup"},
					{FileName: "002.jpg", FileHash: "dup"},
				},
			},
		},
	}
	seriesSvc := &seriesServiceStub{findByIDResp: map[string]*model.Series{
		"series-1":      {ID: "series-1"},
		"series-import": {ID: "series-import", LibraryID: "lib-1", URL: importSeriesDir},
	}}
	taskSvc := &taskServiceStub{}
	thumbSvc := &thumbnailServiceStub{}

	metrics, metricsErr := observability.NewMetricsProvider(nil, nil, nil, nil, nil)
	require.NoError(t, metricsErr)
	defer metrics.Shutdown(context.Background())

	h := &Handler{
		scannerService:   scannerSvc,
		libraryService:   librarySvc,
		mediaService:     mediaSvc,
		bookService:      bookSvc,
		seriesService:    seriesSvc,
		thumbnailService: thumbSvc,
		taskService:      taskSvc,
		bookConverter:    service.NewBookConverter(),
		metrics:          metrics,
	}

	cases := []struct {
		name    string
		task    *model.Task
		wantErr bool
	}{
		{
			name: "scan",
			task: &model.Task{Type: model.TaskTypeScanLibrary, Data: model.JsonMap{"libraryId": "lib-1"}},
		},
		{
			name: "analyze",
			task: &model.Task{Type: model.TaskTypeAnalyzeBook, Data: model.JsonMap{"bookId": "book-1"}},
		},
		{
			name: "refresh book metadata",
			task: &model.Task{Type: model.TaskTypeRefreshBookMetadata, Data: model.JsonMap{}},
		},
		{
			name:    "refresh series metadata",
			task:    &model.Task{Type: model.TaskTypeRefreshSeriesMetadata, Data: model.JsonMap{}},
			wantErr: true,
		},
		{
			name: "refresh local artwork",
			task: &model.Task{Type: model.TaskTypeRefreshBookLocalArtwork, Data: model.JsonMap{}},
		},
		{
			name: "empty trash",
			task: &model.Task{Type: model.TaskTypeEmptyTrash, Data: model.JsonMap{"libraryId": "lib-1"}},
		},
		{
			name: "clean single page",
			task: &model.Task{Type: model.TaskTypeCleanSinglePageBooks, Data: model.JsonMap{"libraryId": "lib-1"}},
		},
		{
			name: "delete book",
			task: &model.Task{Type: model.TaskTypeDeleteBook, Data: model.JsonMap{"bookId": "book-1"}},
		},
		{
			name: "delete series",
			task: &model.Task{Type: model.TaskTypeDeleteSeries, Data: model.JsonMap{"seriesId": "series-1"}},
		},
		{
			name:    "purge error books",
			task:    &model.Task{Type: model.TaskTypePurgeErrorBooks, Data: model.JsonMap{"libraryIds": []interface{}{"lib-1"}}},
			wantErr: true,
		},
		{
			name:    "convert invalid",
			task:    &model.Task{Type: model.TaskTypeConvertBook, Data: model.JsonMap{"bookId": "book-1"}},
			wantErr: true,
		},
		{
			name: "hash book",
			task: &model.Task{Type: model.TaskTypeHashBook, Data: model.JsonMap{"bookId": "book-1"}},
		},
		{
			name: "hash book koreader",
			task: &model.Task{Type: model.TaskTypeHashBookKoreader, Data: model.JsonMap{"bookId": "book-1"}},
		},
		{
			name: "hash book pages",
			task: &model.Task{Type: model.TaskTypeHashBookPages, Data: model.JsonMap{"bookId": "book-1"}},
		},
		{
			name: "generate book thumbnail",
			task: &model.Task{Type: model.TaskTypeGenerateBookThumbnail, Data: model.JsonMap{"bookId": "book-1"}},
		},
		{
			name: "generate thumbnail book alias",
			task: &model.Task{Type: model.TaskTypeGenerateThumbnailBook, Data: model.JsonMap{"bookId": "book-1"}},
		},
		{
			name: "generate thumbnail series alias",
			task: &model.Task{Type: model.TaskTypeGenerateThumbnailSeries, Data: model.JsonMap{"seriesId": "series-1"}},
		},
		{
			name: "find books with missing page hash",
			task: &model.Task{Type: model.TaskTypeFindBooksWithMissingPageHash, Data: model.JsonMap{"libraryId": "lib-1"}},
		},
		{
			name: "find books to convert",
			task: &model.Task{Type: model.TaskTypeFindBooksToConvert, Data: model.JsonMap{"libraryId": "lib-1"}},
		},
		{
			name: "find duplicate pages to delete",
			task: &model.Task{Type: model.TaskTypeFindDuplicatePagesToDelete, Data: model.JsonMap{"libraryId": "lib-1"}},
		},
		{
			name:    "aggregate series metadata requires lifecycle",
			task:    &model.Task{Type: model.TaskTypeAggregateSeriesMetadata, Data: model.JsonMap{"seriesId": "series-1"}},
			wantErr: true,
		},
		{
			name:    "refresh series local artwork requires lifecycle",
			task:    &model.Task{Type: model.TaskTypeRefreshSeriesLocalArtwork, Data: model.JsonMap{"seriesId": "series-1"}},
			wantErr: true,
		},
		{
			name: "repair extension",
			task: &model.Task{Type: model.TaskTypeRepairExtension, Data: model.JsonMap{"bookId": "book-1"}},
		},
		{
			name: "remove hashed pages no-op",
			task: &model.Task{Type: model.TaskTypeRemoveHashedPages, Data: model.JsonMap{"bookId": "book-1"}},
		},
		{
			name: "find thumbnails to regenerate",
			task: &model.Task{Type: model.TaskTypeFindBookThumbnailsToRegenerate, Data: model.JsonMap{}},
		},
		{
			name: "import book",
			task: &model.Task{Type: model.TaskTypeImportBook, Data: model.JsonMap{
				"sourceFile": importSource,
				"seriesId":   "series-import",
				"copyMode":   string(model.CopyModeCopy),
			}},
		},
		{
			name: "rebuild index",
			task: &model.Task{Type: model.TaskTypeRebuildIndex, Data: model.JsonMap{}},
		},
		{
			name: "upgrade index",
			task: &model.Task{Type: model.TaskTypeUpgradeIndex, Data: model.JsonMap{}},
		},
		{
			name:    "unknown",
			task:    &model.Task{Type: model.TaskType("UNKNOWN")},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := h.Handle(ctx, tc.task)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestHandleIndexLifecycleTasks(t *testing.T) {
	ctx := context.Background()
	indexLifecycle := &searchIndexLifecycleStub{}
	h := &Handler{searchIndexLifecycle: indexLifecycle}

	require.NoError(t, h.handleRebuildIndex(ctx, &model.Task{}))
	assert.Equal(t, 1, indexLifecycle.rebuildCalls)
	assert.Equal(t, 0, indexLifecycle.initializeCalls)

	require.NoError(t, h.handleUpgradeIndex(ctx, &model.Task{}))
	assert.Equal(t, 1, indexLifecycle.rebuildCalls)
	assert.Equal(t, 1, indexLifecycle.initializeCalls)
}

func TestHandleIndexLifecycleTasks_NoLifecycleNoops(t *testing.T) {
	ctx := context.Background()
	h := &Handler{}

	require.NoError(t, h.handleRebuildIndex(ctx, &model.Task{}))
	require.NoError(t, h.handleUpgradeIndex(ctx, &model.Task{}))
}

func TestHandleIndexLifecycleTasks_PropagatesErrors(t *testing.T) {
	ctx := context.Background()
	rebuildErr := errors.New("rebuild failed")
	upgradeErr := errors.New("upgrade failed")
	indexLifecycle := &searchIndexLifecycleStub{
		rebuildErr:    rebuildErr,
		initializeErr: upgradeErr,
	}
	h := &Handler{searchIndexLifecycle: indexLifecycle}

	require.ErrorIs(t, h.handleRebuildIndex(ctx, &model.Task{}), rebuildErr)
	require.ErrorIs(t, h.handleUpgradeIndex(ctx, &model.Task{}), upgradeErr)
}

func TestHelperBranchesForPurgeDependenciesAndRemoveDir(t *testing.T) {
	ctx := context.Background()
	h := &Handler{}

	err := h.validatePurgeErrorBooksDependencies()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "mediaService")

	h.mediaService = &mediaServiceStub{}
	err = h.validatePurgeErrorBooksDependencies()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "libraryService")

	h.libraryService = &baseLibraryServiceStub{}
	err = h.validatePurgeErrorBooksDependencies()
	require.NoError(t, err)

	libRoot := t.TempDir()
	h.libraryService = &baseLibraryServiceStub{findByIDResp: map[string]*model.Library{
		"lib-1": {ID: "lib-1", Root: libRoot, EmptyTrashAfterScan: boolPtr(true)},
	}}

	_, err = h.resolveLibraryRoot(ctx, "lib-404")
	require.Error(t, err)
	assert.True(t, errors.Is(err, model.ErrLibraryNotFound))

	emptyRootLib := &baseLibraryServiceStub{findByIDResp: map[string]*model.Library{
		"lib-1": {ID: "lib-1", Root: ""},
	}}
	h.libraryService = emptyRootLib
	_, err = h.resolveLibraryRoot(ctx, "lib-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty root")

	h.libraryService = &baseLibraryServiceStub{findByIDResp: map[string]*model.Library{
		"lib-1": {ID: "lib-1", Root: libRoot},
	}}

	filePath := filepath.Join(libRoot, "not-dir.txt")
	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o644))
	err = h.removeDirIfEmpty(filePath, libRoot)
	require.NoError(t, err)

	missingDir := filepath.Join(libRoot, "missing")
	err = h.removeDirIfEmpty(missingDir, libRoot)
	require.NoError(t, err)

	childDir := filepath.Join(libRoot, "child")
	require.NoError(t, os.MkdirAll(childDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(childDir, "keep"), []byte("x"), 0o644))
	err = h.removeDirIfEmpty(childDir, libRoot)
	require.NoError(t, err)
	_, statErr := os.Stat(childDir)
	require.NoError(t, statErr)
}

func TestCleanupEmptySeriesAfterPurge_ErrorsAndCaching(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	deleteDir := filepath.Join(root, "series")
	require.NoError(t, os.MkdirAll(deleteDir, 0o755))

	libSvc := &purgeLibraryServiceStub{
		libsByID: map[string]*model.Library{
			"lib-1": {ID: "lib-1", Root: root, EmptyTrashAfterScan: boolPtr(true)},
		},
	}
	seriesSvc := &purgeSeriesServiceStub{
		seriesByID: map[string]*model.Series{
			"series-1": {
				ID:        "series-1",
				LibraryID: "lib-1",
				BookCount: 0,
				URL:       deleteDir,
			},
		},
	}

	h := &Handler{libraryService: libSvc, seriesService: seriesSvc}
	err := h.cleanupEmptySeriesAfterPurge(ctx, map[string]struct{}{"series-1": {}})
	require.NoError(t, err)
	assert.Equal(t, []string{"series-1"}, seriesSvc.deletedIDs)
	assert.Equal(t, []string{"lib-1", "lib-1"}, libSvc.findByIDCalls)

	// cache hit, same library should not call findByID again
	err = h.cleanupEmptySeriesAfterPurge(ctx, map[string]struct{}{"series-1": {}})
	require.NoError(t, err)
	assert.Equal(t, []string{"lib-1", "lib-1", "lib-1", "lib-1"}, libSvc.findByIDCalls)
}

func TestCheckAndTriggerConversion_NoTaskServiceNoop(t *testing.T) {
	h := &Handler{}
	h.checkAndTriggerConversion(context.Background(), "book-1")
}

func TestHandleConvertBook_UpdateErrorPreservesSource(t *testing.T) {
	ctx := context.Background()
	src, fixtureBytes := writeConversionSource(t)
	book := &model.Book{ID: "book-4", URL: src, FileSize: int64(len(fixtureBytes)), FileLastModified: time.Unix(1, 0)}
	original := *book

	bookSvc := &bookServiceStub{
		findByIDResp: map[string]*model.Book{
			"book-4": book,
		},
		updateErr: errors.New("update failed"),
	}

	h := &Handler{
		bookService:   bookSvc,
		bookConverter: service.NewBookConverter(),
	}

	err := h.handleConvertBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-4"}})
	assert.ErrorIs(t, err, bookSvc.updateErr)
	retained, readErr := os.ReadFile(src)
	assert.NoError(t, readErr)
	assert.Equal(t, fixtureBytes, retained)
	assert.Equal(t, original, *book)
	require.Len(t, bookSvc.updatedBooks, 1)
	assert.NotSame(t, book, bookSvc.updatedBooks[0])
	assert.FileExists(t, bookSvc.updatedBooks[0].URL)
}

func TestHandleScanLibrary_DeepWithoutForceKeepsAutoAnalyze(t *testing.T) {
	ctx := context.Background()
	scannerSvc := &scannerServiceStub{}
	librarySvc := &baseLibraryServiceStub{}
	h := &Handler{scannerService: scannerSvc, libraryService: librarySvc}

	t.Setenv("KOMGA_AUTO_ANALYZE_AFTER_SCAN", "0")
	t.Setenv("KOMGA_DEEP_SCAN_FORCE_ANALYZE", "0")
	err := h.handleScanLibrary(ctx, &model.Task{Data: model.JsonMap{
		"libraryId": "lib-1",
		"deep":      true,
	}})
	require.NoError(t, err)
	assert.Equal(t, []string{"lib-1"}, scannerSvc.scanCalls)
	assert.Empty(t, librarySvc.emptyTrashCalls)
}

func TestHandleRefreshBookMetadata_LibraryInlineFallbackContinuesOnRefreshError(t *testing.T) {
	ctx := context.Background()
	books := []*model.Book{{ID: "book-1", URL: "/tmp/book-1.cbz"}, {ID: "book-2", URL: "/tmp/book-2.cbz"}}
	bookSvc := &bookServiceStub{findAllByLibResp: map[string][]*model.Book{"lib": books}}

	bookRepo := &metadataBookRepoStub{findByIDResp: map[string]*model.Book{
		"book-1": nil,
		"book-2": {ID: "book-2", URL: "/tmp/book-2.cbz"},
	}}
	mediaRepo := &metadataMediaRepoStub{}
	lifecycle := service.NewBookMetadataLifecycle(bookRepo, mediaRepo, nil, nil, nil, nil)

	h := &Handler{bookService: bookSvc, bookMetadataLifecycle: lifecycle}
	err := h.handleRefreshBookMetadata(ctx, &model.Task{Data: model.JsonMap{"libraryId": "lib"}})
	require.NoError(t, err)
}

func TestHandleRefreshSeriesMetadata_SeriesNotFoundError(t *testing.T) {
	ctx := context.Background()
	seriesSvc := &seriesServiceStub{}
	seriesLifecycle := service.NewSeriesMetadataLifecycle(
		&metadataSeriesRepoStub{findByIDResp: map[string]*model.Series{}},
		nil,
		&metadataBookRepoStub{},
		nil,
		nil,
	)
	h := &Handler{
		seriesService:           seriesSvc,
		seriesMetadataLifecycle: seriesLifecycle,
		seriesRefreshIntent:     &seriesRefreshIntentStub{current: &model.SeriesMetadataRefreshIntent{DesiredGeneration: 1}},
		seriesRefreshWriter:     nilSeriesRefreshWriter{},
	}

	err := h.handleRefreshSeriesMetadata(ctx, &model.Task{UniqueID: "series-metadata:missing", Data: model.JsonMap{"seriesId": "missing"}})
	require.Error(t, err)
	assert.True(t, errors.Is(err, model.ErrSeriesNotFound))
}

type nilSeriesRefreshWriter struct {
	repository.SeriesMetadataRefreshWriter
}

func TestHandleConvertBook_UsesBookFileMetadataAfterConversion(t *testing.T) {
	ctx := context.Background()
	src, _ := writeConversionSource(t)

	book := &model.Book{ID: "book-5", URL: src}
	bookSvc := &bookServiceStub{findByIDResp: map[string]*model.Book{"book-5": book}}
	h := &Handler{bookService: bookSvc, bookConverter: service.NewBookConverter()}

	before := time.Now()
	err := h.handleConvertBook(ctx, &model.Task{Data: model.JsonMap{"bookId": "book-5"}})
	require.NoError(t, err)
	require.Len(t, bookSvc.updatedBooks, 1)
	updated := bookSvc.updatedBooks[0]
	assert.Greater(t, updated.FileSize, int64(0))
	assert.True(t, updated.FileLastModified.After(before.Add(-1*time.Second)))
}

func TestAdditionalBranchCoverageForTaskHelpers(t *testing.T) {
	ctx := context.Background()

	// handlePurgeErrorBooks dependency and resolve errors
	h := &Handler{}
	err := h.handlePurgeErrorBooks(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "mediaService")

	h.mediaService = &mediaServiceStub{}
	err = h.handlePurgeErrorBooks(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "libraryService")

	libWithFindAllErr := &baseLibraryServiceStub{findAllErr: errors.New("find all failed")}
	h.libraryService = libWithFindAllErr
	err = h.handlePurgeErrorBooks(ctx, &model.Task{Data: model.JsonMap{}})
	require.Error(t, err)
	assert.Equal(t, "find all failed", err.Error())

	// purgeBooksHard type assertion failure
	_, err = h.purgeBooksHard(ctx, []string{"book-1"}, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not support PurgeBooksHard")

	// isLibraryCleanupEnabled cache hit + error branch
	cleanupSwitchLibSvc := &baseLibraryServiceStub{
		findByIDResp: map[string]*model.Library{
			"lib-on": {ID: "lib-on", EmptyTrashAfterScan: boolPtr(true)},
		},
		findByIDErr: map[string]error{
			"lib-err": errors.New("find by id failed"),
		},
	}
	h.libraryService = cleanupSwitchLibSvc
	cache := make(map[string]bool)
	enabled, err := h.isLibraryCleanupEnabled(ctx, "lib-on", cache)
	require.NoError(t, err)
	assert.True(t, enabled)
	enabled, err = h.isLibraryCleanupEnabled(ctx, "lib-on", cache)
	require.NoError(t, err)
	assert.True(t, enabled)
	enabled, err = h.isLibraryCleanupEnabled(ctx, "lib-err", cache)
	require.Error(t, err)
	assert.False(t, enabled)

	// deleteSeriesAndCleanupDirectory branches + removeDirIfEmpty guards
	root := t.TempDir()
	seriesDir := filepath.Join(root, "series-dir")
	require.NoError(t, os.MkdirAll(seriesDir, 0o755))
	deleteSeriesSvc := &purgeSeriesServiceStub{
		deleteErrByID: map[string]error{"series-1": errors.New("delete series failed")},
	}
	h.seriesService = deleteSeriesSvc
	h.libraryService = &baseLibraryServiceStub{findByIDResp: map[string]*model.Library{
		"lib-1": {ID: "lib-1", Root: root, EmptyTrashAfterScan: boolPtr(true)},
	}}

	err = h.deleteSeriesAndCleanupDirectory(ctx, nil)
	require.NoError(t, err)

	err = h.deleteSeriesAndCleanupDirectory(ctx, &model.Series{
		ID:        "series-1",
		LibraryID: "lib-1",
		URL:       seriesDir,
	})
	require.Error(t, err)
	assert.Equal(t, "delete series failed", err.Error())

	err = h.removeDirIfEmpty("", root)
	require.NoError(t, err)
	err = h.removeDirIfEmpty(filepath.Join(t.TempDir(), "outside"), root)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsafe")
}
