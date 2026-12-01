package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	imageprocessor "github.com/ha1baraOnly/komga-next/internal/infrastructure/image"
	mediaanalyzer "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
	"github.com/stretchr/testify/require"
)

type generationBookRepo struct {
	repository.BookRepository
	path  string
	reads atomic.Int32
}

func (r *generationBookRepo) FindByID(_ context.Context, id string) (*model.Book, error) {
	r.reads.Add(1)
	return &model.Book{ID: id, URL: r.path}, nil
}

type generationMediaRepo struct{ repository.MediaRepository }

func (r *generationMediaRepo) FindByBookID(_ context.Context, id string) (*model.Media, error) {
	return &model.Media{BookID: id, MediaType: string(model.MediaTypeEPUB), Pages: model.MediaPages{{FileName: "cover.png", MediaType: "image/png"}}}, nil
}

type generationProcessor struct {
	calls  atomic.Int32
	before func(context.Context) error
}

func (p *generationProcessor) GenerateThumbnailMaxEdge(ctx context.Context, data []byte, mediaType string, edge int) ([]byte, string, error) {
	p.calls.Add(1)
	if p.before != nil {
		if err := p.before(ctx); err != nil {
			return nil, "", err
		}
	}
	return imageprocessor.NewImageService().GenerateThumbnailMaxEdge(ctx, data, mediaType, edge)
}

type generationThumbnailRepo struct {
	repository.ThumbnailBookOwnershipRepository
	mu            sync.Mutex
	selected      map[string]*model.ThumbnailBook
	replaces      atomic.Int32
	beforeReplace func(context.Context, *model.ThumbnailBook) error
	beforeFind    func(context.Context, string) error
}

func (r *generationThumbnailRepo) FindSelectedByBookID(ctx context.Context, id string) (*model.ThumbnailBook, error) {
	if r.beforeFind != nil {
		if err := r.beforeFind(ctx, id); err != nil {
			return nil, err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.selected[id], nil
}

func (r *generationThumbnailRepo) ReplaceGenerated(ctx context.Context, thumbnail *model.ThumbnailBook) error {
	r.replaces.Add(1)
	if r.beforeReplace != nil {
		if err := r.beforeReplace(ctx, thumbnail); err != nil {
			return err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if old := r.selected[thumbnail.BookID]; old == nil || old.Type == model.ThumbnailBookTypeGenerated {
		copy := *thumbnail
		copy.ID = "generated-" + thumbnail.BookID
		r.selected[thumbnail.BookID] = &copy
	}
	return nil
}

func generationFixture(t *testing.T) (*ThumbnailServiceImpl, *generationBookRepo, *generationThumbnailRepo) {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 400, 800))))
	books := &generationBookRepo{path: createTestEpubFixture(t, map[string]string{"cover.png": buf.String()})}
	thumbs := &generationThumbnailRepo{selected: make(map[string]*model.ThumbnailBook)}
	svc := &ThumbnailServiceImpl{bookRepo: books, mediaRepo: &generationMediaRepo{}, thumbnailRepo: thumbs, analyzer: mediaanalyzer.NewBookAnalyzer(), imageProcessor: &generationProcessor{}}
	return svc, books, thumbs
}

func TestThumbnailGenerationBoundsRealArchiveImage(t *testing.T) {
	svc, _, _ := generationFixture(t)
	data, mediaType, dimension, err := svc.generateBookThumbnailContent(context.Background(), "A")
	require.NoError(t, err)
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, 300, config.Height)
	require.Equal(t, 150, config.Width)
	require.Equal(t, "jpeg", format)
	require.Equal(t, "image/jpeg", mediaType)
	require.Equal(t, 150, dimension.Width)
	require.Equal(t, 300, dimension.Height)
}

func TestThumbnailGenerationWaitsForPersistence(t *testing.T) {
	svc, books, repo := generationFixture(t)
	started := make(chan struct{}, 16)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	repo.beforeReplace = func(context.Context, *model.ThumbnailBook) error {
		started <- struct{}{}
		<-release
		return nil
	}
	done := make(chan error, 1)
	go func() { _, _, err := svc.GetBookThumbnail(context.Background(), "A"); done <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("persistence did not start")
	}
	select {
	case err := <-done:
		t.Fatalf("returned before persistence: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	require.EqualValues(t, 1, books.reads.Load())
	require.EqualValues(t, 1, repo.replaces.Load())
	unblock()
	require.NoError(t, <-done)
}

func TestThumbnailGenerationPersistsRealDimension(t *testing.T) {
	svc, _, repo := generationFixture(t)
	_, _, err := svc.GetBookThumbnail(context.Background(), "A")
	require.NoError(t, err)
	repo.mu.Lock()
	defer repo.mu.Unlock()
	persisted := repo.selected["A"]
	require.NotNil(t, persisted)
	require.Equal(t, 150, persisted.Dimension.Width)
	require.Equal(t, 300, persisted.Dimension.Height)
	require.NotZero(t, persisted.FileSize)
}

type thumbnailGenerationResult struct {
	data      []byte
	mediaType string
	err       error
}

func startThumbnailGet(s *ThumbnailServiceImpl, ctx context.Context, id string) <-chan thumbnailGenerationResult {
	done := make(chan thumbnailGenerationResult, 1)
	go func() {
		data, mediaType, err := s.GetBookThumbnail(ctx, id)
		done <- thumbnailGenerationResult{data, mediaType, err}
	}()
	return done
}

func startThumbnailForce(s *ThumbnailServiceImpl, ctx context.Context, id string) <-chan thumbnailGenerationResult {
	done := make(chan thumbnailGenerationResult, 1)
	go func() { done <- thumbnailGenerationResult{err: s.GenerateBookThumbnail(ctx, id)} }()
	return done
}

func awaitThumbnailResult(t *testing.T, done <-chan thumbnailGenerationResult) thumbnailGenerationResult {
	t.Helper()
	select {
	case result := <-done:
		return result
	case <-time.After(3 * time.Second):
		t.Fatal("thumbnail request did not finish")
		return thumbnailGenerationResult{}
	}
}

func awaitThumbnailSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(3 * time.Second):
		t.Fatal("thumbnail operation did not reach barrier")
	}
}

type generationWaitingContext struct {
	context.Context
	waiting chan struct{}
	once    sync.Once
}

func (c *generationWaitingContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}

func waitingThumbnailContext(ctx context.Context) *generationWaitingContext {
	return &generationWaitingContext{Context: ctx, waiting: make(chan struct{})}
}

func thumbnailBarrier(t *testing.T) (chan struct{}, func()) {
	t.Helper()
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	return release, unblock
}

func TestThumbnailGenerationConcurrentMissesShareReadAndPersistence(t *testing.T) {
	svc, books, repo := generationFixture(t)
	started := make(chan struct{})
	release, unblock := thumbnailBarrier(t)
	repo.beforeReplace = func(context.Context, *model.ThumbnailBook) error { close(started); <-release; return nil }
	results := []<-chan thumbnailGenerationResult{startThumbnailGet(svc, context.Background(), "A")}
	awaitThumbnailSignal(t, started)
	for i := 0; i < 12; i++ {
		ctx := waitingThumbnailContext(context.Background())
		results = append(results, startThumbnailGet(svc, ctx, "A"))
		awaitThumbnailSignal(t, ctx.waiting)
	}
	forceContext := waitingThumbnailContext(context.Background())
	forced := startThumbnailForce(svc, forceContext, "A")
	awaitThumbnailSignal(t, forceContext.waiting)
	require.EqualValues(t, 1, books.reads.Load())
	require.EqualValues(t, 1, svc.imageProcessor.(*generationProcessor).calls.Load())
	require.EqualValues(t, 1, repo.replaces.Load())
	unblock()
	first := awaitThumbnailResult(t, results[0])
	require.NoError(t, first.err)
	for _, done := range results[1:] {
		result := awaitThumbnailResult(t, done)
		require.NoError(t, result.err)
		require.Equal(t, first.data, result.data)
		require.Equal(t, first.mediaType, result.mediaType)
	}
	require.NoError(t, awaitThumbnailResult(t, forced).err)
	_, _, err := svc.GetBookThumbnail(context.Background(), "A")
	require.NoError(t, err)
	require.EqualValues(t, 1, books.reads.Load())
	require.EqualValues(t, 1, repo.replaces.Load())
}

func TestThumbnailGenerationFollowerCancellationKeepsFlight(t *testing.T) {
	svc, books, repo := generationFixture(t)
	started := make(chan struct{})
	release, unblock := thumbnailBarrier(t)
	repo.beforeReplace = func(context.Context, *model.ThumbnailBook) error { close(started); <-release; return nil }
	leader := startThumbnailGet(svc, context.Background(), "A")
	awaitThumbnailSignal(t, started)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	followerCtx := waitingThumbnailContext(ctx)
	follower := startThumbnailGet(svc, followerCtx, "A")
	awaitThumbnailSignal(t, followerCtx.waiting)
	cancel()
	require.ErrorIs(t, awaitThumbnailResult(t, follower).err, context.Canceled)
	nextCtx := waitingThumbnailContext(context.Background())
	next := startThumbnailGet(svc, nextCtx, "A")
	awaitThumbnailSignal(t, nextCtx.waiting)
	require.EqualValues(t, 1, books.reads.Load())
	require.EqualValues(t, 1, repo.replaces.Load())
	unblock()
	require.NoError(t, awaitThumbnailResult(t, leader).err)
	require.NoError(t, awaitThumbnailResult(t, next).err)
}

func TestThumbnailGenerationLeaderCancellationWaitsForActualExit(t *testing.T) {
	svc, books, repo := generationFixture(t)
	started := make(chan struct{})
	release, unblock := thumbnailBarrier(t)
	repo.beforeReplace = func(ctx context.Context, _ *model.ThumbnailBook) error {
		if repo.replaces.Load() == 1 {
			close(started)
			<-release
		}
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	leader := startThumbnailGet(svc, ctx, "A")
	awaitThumbnailSignal(t, started)
	cancel()
	followerCtx := waitingThumbnailContext(context.Background())
	follower := startThumbnailGet(svc, followerCtx, "A")
	awaitThumbnailSignal(t, followerCtx.waiting)
	require.EqualValues(t, 1, books.reads.Load())
	select {
	case <-leader:
		t.Fatal("leader returned before storage operation exited")
	default:
	}
	unblock()
	require.ErrorIs(t, awaitThumbnailResult(t, leader).err, context.Canceled)
	require.ErrorIs(t, awaitThumbnailResult(t, follower).err, context.Canceled)
	_, _, err := svc.GetBookThumbnail(context.Background(), "A")
	require.NoError(t, err)
	require.EqualValues(t, 2, books.reads.Load())
	require.EqualValues(t, 2, repo.replaces.Load())
}

func TestThumbnailGenerationDistinctBooksBoundedAndQueueCancelable(t *testing.T) {
	svc, books, repo := generationFixture(t)
	started := make(chan struct{}, 8)
	release, unblock := thumbnailBarrier(t)
	processor := svc.imageProcessor.(*generationProcessor)
	processor.before = func(context.Context) error { started <- struct{}{}; <-release; return nil }
	a := startThumbnailGet(svc, context.Background(), "A")
	b := startThumbnailGet(svc, context.Background(), "B")
	awaitThumbnailSignal(t, started)
	awaitThumbnailSignal(t, started)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	queuedCtx := waitingThumbnailContext(ctx)
	queued := startThumbnailGet(svc, queuedCtx, "C")
	awaitThumbnailSignal(t, queuedCtx.waiting)
	require.EqualValues(t, 2, books.reads.Load())
	require.EqualValues(t, 2, processor.calls.Load())
	cancel()
	require.ErrorIs(t, awaitThumbnailResult(t, queued).err, context.Canceled)
	require.Zero(t, repo.replaces.Load())
	unblock()
	require.NoError(t, awaitThumbnailResult(t, a).err)
	require.NoError(t, awaitThumbnailResult(t, b).err)
	_, _, err := svc.GetBookThumbnail(context.Background(), "C")
	require.NoError(t, err)
	require.EqualValues(t, 3, books.reads.Load())
	require.EqualValues(t, 3, repo.replaces.Load())
}

func TestThumbnailGenerationCanceledLeaderRetainsSlotUntilStorageExits(t *testing.T) {
	svc, books, repo := generationFixture(t)
	started := make(chan struct{}, 3)
	releaseA, unblockA := thumbnailBarrier(t)
	releaseB, unblockB := thumbnailBarrier(t)
	repo.beforeReplace = func(ctx context.Context, thumbnail *model.ThumbnailBook) error {
		started <- struct{}{}
		switch thumbnail.BookID {
		case "A":
			<-releaseA
		case "B":
			<-releaseB
		}
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := startThumbnailGet(svc, ctx, "A")
	b := startThumbnailGet(svc, context.Background(), "B")
	awaitThumbnailSignal(t, started)
	awaitThumbnailSignal(t, started)
	cancel()
	queuedCtx := waitingThumbnailContext(context.Background())
	c := startThumbnailGet(svc, queuedCtx, "C")
	awaitThumbnailSignal(t, queuedCtx.waiting)
	require.EqualValues(t, 2, books.reads.Load())
	require.EqualValues(t, 2, repo.replaces.Load())
	select {
	case <-a:
		t.Fatal("canceled request returned while storage is still active")
	default:
	}
	unblockA()
	require.ErrorIs(t, awaitThumbnailResult(t, a).err, context.Canceled)
	require.NoError(t, awaitThumbnailResult(t, c).err)
	require.EqualValues(t, 3, repo.replaces.Load())
	unblockB()
	require.NoError(t, awaitThumbnailResult(t, b).err)
}

func TestThumbnailGenerationPersistenceFailureRetries(t *testing.T) {
	for _, failure := range []error{errors.New("replace failed"), unknownThumbnailCommit{}, fmt.Errorf("unknown missing: %w", errors.Join(unknownThumbnailCommit{}, model.ErrThumbnailNotFound)), fmt.Errorf("unknown media: %w", errors.Join(unknownThumbnailCommit{}, model.ErrMediaNotFound))} {
		t.Run(failure.Error(), func(t *testing.T) {
			svc, books, repo := generationFixture(t)
			repo.beforeReplace = func(context.Context, *model.ThumbnailBook) error {
				if repo.replaces.Load() == 1 {
					return failure
				}
				return nil
			}
			data, _, err := svc.GetBookThumbnail(context.Background(), "A")
			require.ErrorIs(t, err, failure)
			require.Empty(t, data)
			data, _, err = svc.GetBookThumbnail(context.Background(), "A")
			require.NoError(t, err)
			require.NotEmpty(t, data)
			require.EqualValues(t, 2, books.reads.Load())
			require.EqualValues(t, 2, repo.replaces.Load())
		})
	}
}

func TestThumbnailGenerationPreservesSelectedUploadAndHoldsFlightThroughReload(t *testing.T) {
	for _, selectedType := range []model.ThumbnailBookType{model.ThumbnailBookTypeUserUploaded, model.ThumbnailBookTypeSidecar} {
		t.Run(string(selectedType), func(t *testing.T) {
			svc, books, repo := generationFixture(t)
			selected := &model.ThumbnailBook{ID: "selected", BookID: "A", Type: selectedType, Thumbnail: []byte("selected original bytes"), MediaType: "image/png"}
			repo.beforeReplace = func(context.Context, *model.ThumbnailBook) error {
				repo.mu.Lock()
				repo.selected["A"] = selected
				repo.mu.Unlock()
				return nil
			}
			reading := make(chan struct{})
			release, unblock := thumbnailBarrier(t)
			var reload atomic.Bool
			repo.beforeFind = func(context.Context, string) error {
				if repo.replaces.Load() > 0 && reload.CompareAndSwap(false, true) {
					close(reading)
					<-release
				}
				return nil
			}
			leader := startThumbnailGet(svc, context.Background(), "A")
			awaitThumbnailSignal(t, reading)
			forceCtx := waitingThumbnailContext(context.Background())
			force := startThumbnailForce(svc, forceCtx, "A")
			awaitThumbnailSignal(t, forceCtx.waiting)
			require.EqualValues(t, 1, repo.replaces.Load())
			unblock()
			result := awaitThumbnailResult(t, leader)
			require.NoError(t, result.err)
			require.Equal(t, selected.Thumbnail, result.data)
			require.Equal(t, selected.MediaType, result.mediaType)
			require.NoError(t, awaitThumbnailResult(t, force).err)
			require.EqualValues(t, 1, books.reads.Load())
		})
	}
}

func TestThumbnailGenerationForceDoesNotUseGetCacheRecheck(t *testing.T) {
	svc, books, repo := generationFixture(t)
	rechecking := make(chan struct{})
	release, unblock := thumbnailBarrier(t)
	var finds atomic.Int32
	repo.beforeFind = func(context.Context, string) error {
		if finds.Add(1) == 2 {
			repo.mu.Lock()
			repo.selected["A"] = &model.ThumbnailBook{ID: "old", BookID: "A", Type: model.ThumbnailBookTypeGenerated, Thumbnail: []byte("old cached bytes"), MediaType: "image/png"}
			repo.mu.Unlock()
			close(rechecking)
			<-release
		}
		return nil
	}
	get := startThumbnailGet(svc, context.Background(), "A")
	awaitThumbnailSignal(t, rechecking)
	forceCtx := waitingThumbnailContext(context.Background())
	force := startThumbnailForce(svc, forceCtx, "A")
	awaitThumbnailSignal(t, forceCtx.waiting)
	unblock()
	getResult := awaitThumbnailResult(t, get)
	require.NoError(t, getResult.err)
	require.Equal(t, []byte("old cached bytes"), getResult.data)
	require.NoError(t, awaitThumbnailResult(t, force).err)
	require.EqualValues(t, 1, books.reads.Load())
	require.EqualValues(t, 1, repo.replaces.Load())
	require.NoError(t, svc.GenerateBookThumbnail(context.Background(), "A"))
	require.EqualValues(t, 2, repo.replaces.Load())
}

func TestThumbnailGenerationMissingProcessorAndOldCache(t *testing.T) {
	svc, books, repo := generationFixture(t)
	svc.imageProcessor = nil
	_, _, err := svc.GetBookThumbnail(context.Background(), "A")
	require.ErrorIs(t, err, model.ErrServiceNotAvailable)
	require.Zero(t, books.reads.Load())
	require.Zero(t, repo.replaces.Load())
	repo.selected["A"] = &model.ThumbnailBook{ID: "old", BookID: "A", Thumbnail: []byte("old full-sized cache"), MediaType: "image/png"}
	data, mediaType, err := svc.GetBookThumbnail(context.Background(), "A")
	require.NoError(t, err)
	require.Equal(t, []byte("old full-sized cache"), data)
	require.Equal(t, "image/png", mediaType)
	require.Zero(t, books.reads.Load())
	require.ErrorIs(t, svc.GenerateBookThumbnail(context.Background(), "A"), model.ErrServiceNotAvailable)
}

func TestThumbnailGenerationUsesCurrentConfiguredSize(t *testing.T) {
	svc, _, _ := generationFixture(t)
	size := 120
	WithThumbnailSizeProvider(func(context.Context) int { return size })(svc)
	for _, edge := range []int{120, 240} {
		size = edge
		require.NoError(t, svc.GenerateBookThumbnail(context.Background(), "A"))
		data, mediaType, err := svc.GetBookThumbnail(context.Background(), "A")
		require.NoError(t, err)
		require.Equal(t, "image/jpeg", mediaType)
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		require.NoError(t, err)
		require.Equal(t, edge, config.Height)
		require.Equal(t, edge/2, config.Width)
	}
}

func TestThumbnailGenerationCorruptSourceFailsBeforePersistenceAndRetries(t *testing.T) {
	svc, books, repo := generationFixture(t)
	goodPath := books.path
	books.path = createTestEpubFixture(t, map[string]string{"cover.png": "corrupt PNG"})
	_, _, err := svc.GetBookThumbnail(context.Background(), "A")
	require.ErrorContains(t, err, "decode thumbnail image")
	require.Zero(t, repo.replaces.Load())
	books.path = goodPath
	data, mediaType, err := svc.GetBookThumbnail(context.Background(), "A")
	require.NoError(t, err)
	require.Equal(t, "image/jpeg", mediaType)
	require.EqualValues(t, len(data), repo.selected["A"].FileSize)
	require.EqualValues(t, 2, books.reads.Load())
	require.EqualValues(t, 1, repo.replaces.Load())
}

func TestThumbnailGenerationUnknownCacheErrorDoesNotRegenerate(t *testing.T) {
	for _, failOn := range []int32{1, 2} {
		t.Run(fmt.Sprint(failOn), func(t *testing.T) {
			svc, books, repo := generationFixture(t)
			failure := errors.Join(unknownThumbnailCommit{}, model.ErrThumbnailNotFound)
			var finds atomic.Int32
			repo.beforeFind = func(context.Context, string) error {
				if finds.Add(1) == failOn {
					return failure
				}
				return nil
			}
			_, _, err := svc.GetBookThumbnail(context.Background(), "A")
			require.ErrorIs(t, err, failure)
			require.Zero(t, books.reads.Load())
			require.Zero(t, repo.replaces.Load())
			_, _, err = svc.GetBookThumbnail(context.Background(), "A")
			require.NoError(t, err)
			require.EqualValues(t, 1, books.reads.Load())
		})
	}
}

type generationContentReader struct {
	pdfReads, pageReads, fileReads int
	readPDF                        func() ([]byte, string, error)
	readPage                       func() ([]byte, string, error)
	readFile                       func() ([]byte, string, error)
}

func (r *generationContentReader) GetPDFPageImageContent(context.Context, string, int, string) ([]byte, string, error) {
	r.pdfReads++
	return r.readPDF()
}

func (r *generationContentReader) GetPageContent(context.Context, string, int, []model.MediaPage) ([]byte, string, error) {
	r.pageReads++
	return r.readPage()
}

func (r *generationContentReader) GetFileContent(string, string) ([]byte, string, error) {
	r.fileReads++
	return r.readFile()
}

type generationSourceMediaRepo struct {
	repository.MediaRepository
	media *model.Media
}

func (r *generationSourceMediaRepo) FindByBookID(context.Context, string) (*model.Media, error) {
	return r.media, nil
}

func TestThumbnailGenerationCancellationStopsSourceFallback(t *testing.T) {
	for _, stage := range []string{"before source", "PDF", "page", "page canceled error"} {
		t.Run(stage, func(t *testing.T) {
			svc, books, _ := generationFixture(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reader := &generationContentReader{
				readPDF:  func() ([]byte, string, error) { return nil, "", nil },
				readPage: func() ([]byte, string, error) { return nil, "", nil },
				readFile: func() ([]byte, string, error) { return []byte("fallback"), "image/png", nil },
			}
			media := &model.Media{MediaType: string(model.MediaTypeEPUB), Pages: model.MediaPages{{FileName: "cover.png", MediaType: "image/png"}}, Files: model.MediaFiles{{FileName: "cover.png", MediaType: "image/png"}}}
			svc.mediaRepo = &generationSourceMediaRepo{media: media}
			svc.analyzer = reader
			switch stage {
			case "before source":
				cancel()
			case "PDF":
				media.MediaType = string(model.MediaTypePDF)
				reader.readPDF = func() ([]byte, string, error) { cancel(); return nil, "", context.Canceled }
			case "page":
				reader.readPage = func() ([]byte, string, error) { cancel(); return nil, "", context.Canceled }
			case "page canceled error":
				reader.readPage = func() ([]byte, string, error) { return nil, "", fmt.Errorf("read canceled: %w", context.Canceled) }
			}
			data, _, err := svc.readBookThumbnailContent(ctx, "A")
			require.ErrorIs(t, err, context.Canceled)
			require.Empty(t, data)
			require.Zero(t, reader.fileReads)
			if stage == "before source" {
				require.Zero(t, books.reads.Load())
				require.Zero(t, reader.pdfReads)
			}
			if stage == "before source" || stage == "PDF" {
				require.Zero(t, reader.pageReads)
			}
		})
	}
}

func TestThumbnailGenerationEPUBReadChecksCancellationBeforeAndAfter(t *testing.T) {
	for _, cancelBefore := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelBefore), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reader := &generationContentReader{readFile: func() ([]byte, string, error) { cancel(); return []byte("cover"), "image/png", nil }}
			svc := &ThumbnailServiceImpl{analyzer: reader}
			if cancelBefore {
				cancel()
			}
			data, _, ok, err := svc.tryGenerateEPUBThumbnail(ctx, "A", &model.Book{ID: "A"}, &model.Media{MediaType: string(model.MediaTypeEPUB), Files: model.MediaFiles{{FileName: "cover.png", MediaType: "image/png"}}})
			require.ErrorIs(t, err, context.Canceled)
			require.Empty(t, data)
			require.False(t, ok)
			if cancelBefore {
				require.Zero(t, reader.fileReads)
			} else {
				require.Equal(t, 1, reader.fileReads)
			}
		})
	}
}

func TestThumbnailGenerationConstructorWithoutAnalyzerFailsClosed(t *testing.T) {
	_, books, repo := generationFixture(t)
	svc := NewThumbnailService(books, nil, &generationMediaRepo{}, repo, nil, WithThumbnailImageProcessor(imageprocessor.NewImageService()))
	_, _, err := svc.GetBookThumbnail(context.Background(), "A")
	require.ErrorIs(t, err, model.ErrServiceNotAvailable)
	require.Zero(t, books.reads.Load())
	require.Zero(t, repo.replaces.Load())
}

type oversizedProcessor struct{}

func (p *oversizedProcessor) GenerateThumbnailMaxEdge(_ context.Context, data []byte, mediaType string, _ int) ([]byte, string, error) {
	// A processor violating its contract: returns content beyond the max edge.
	return data, "image/jpeg", nil
}

func TestThumbnailGenerationRejectsOversizedProcessorOutput(t *testing.T) {
	svc, _, repo := generationFixture(t)
	svc.imageProcessor = &oversizedProcessor{}

	err := svc.GenerateBookThumbnail(context.Background(), "A")
	require.Error(t, err, "oversized processor output must fail generation")
	require.Contains(t, err.Error(), "exceeds max edge")
	require.Zero(t, repo.replaces.Load(), "oversized output must never be persisted")
}

func TestThumbnailGenerationValidationMatrix(t *testing.T) {
	valid := encodePNG(t, 150, 300)
	oversized := encodePNG(t, 1200, 2400)

	t.Run("decodable within limit passes with dimension", func(t *testing.T) {
		dimension, err := validateGeneratedThumbnailDimension(valid, "image/jpeg", 300)
		require.NoError(t, err)
		require.Equal(t, model.Dimension{Width: 150, Height: 300}, dimension)
	})
	t.Run("decodable beyond limit fails", func(t *testing.T) {
		_, err := validateGeneratedThumbnailDimension(oversized, "image/jpeg", 300)
		require.Error(t, err)
	})
	t.Run("corrupt output fails", func(t *testing.T) {
		_, err := validateGeneratedThumbnailDimension([]byte("garbage"), "image/jpeg", 300)
		require.Error(t, err)
	})
	t.Run("deferred formats pass without dimension claim", func(t *testing.T) {
		for _, mediaType := range []string{"image/avif", "image/heif", "image/heic", "image/jxl", "image/svg+xml"} {
			dimension, err := validateGeneratedThumbnailDimension(oversized, mediaType, 300)
			require.NoError(t, err)
			require.Zero(t, dimension.Width, "deferred formats must not claim compliance: %s", mediaType)
		}
	})
}
