package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	mediaanalyzer "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/storage"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// epubCoverJPEG encodes a real small JPEG cover: the write-side dimension
// validation decodes generated output, so fixtures cannot use marker-only bytes.
func epubCoverJPEG(t *testing.T) []byte {
	t.Helper()
	var encoded bytes.Buffer
	require.NoError(t, jpeg.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 100, 150)), nil))
	return encoded.Bytes()
}

type thumbnailStorageWithoutClassification struct {
	repository.ThumbnailStorage
}

// Source-selection tests use an explicit identity processor; pixel resizing is
// covered with real images in thumbnail_generation_test.go and the image package.
type thumbnailSourceTestProcessor struct{}

func (thumbnailSourceTestProcessor) GenerateThumbnailMaxEdge(ctx context.Context, data []byte, mediaType string, _ int) ([]byte, string, error) {
	return data, mediaType, ctx.Err()
}

func (s *thumbnailStorageWithoutClassification) Owns(string, string, string, string) bool {
	return true
}

func TestThumbnailService_SidecarRequiresClassificationDependency(t *testing.T) {
	source := filepath.Join(t.TempDir(), "cover.jpg")
	require.NoError(t, os.WriteFile(source, []byte("source"), 0644))
	repo := newStubThumbnailBookRepository()
	require.NoError(t, repo.Create(context.Background(), &model.ThumbnailBook{ID: "record", BookID: "A", URL: &source, Type: model.ThumbnailBookTypeSidecar, MediaType: "image/jpeg"}))
	svc := &ThumbnailServiceImpl{thumbnailRepo: repo, storage: &thumbnailStorageWithoutClassification{ThumbnailStorage: storage.NewFilesystemThumbnailStorage(t.TempDir())}}
	data, _, err := svc.GetBookThumbnailByID(context.Background(), "A", "record")
	require.ErrorIs(t, err, model.ErrServiceNotAvailable)
	require.Empty(t, data)
	svc.storage = storage.NewFilesystemThumbnailStorage("")
	data, _, err = svc.GetBookThumbnailByID(context.Background(), "A", "record")
	require.Error(t, err)
	require.Empty(t, data)
}

func TestThumbnailService_OwnedManagedSidecarIsReadable(t *testing.T) {
	ctx := context.Background()
	st := storage.NewFilesystemThumbnailStorage(t.TempDir())
	for _, kind := range []string{"books", "series"} {
		path, err := st.Save(kind, "record", []byte("owned sidecar cache"), "image/jpeg")
		require.NoError(t, err)
		var data []byte
		if kind == "books" {
			repo := newStubThumbnailBookRepository()
			require.NoError(t, repo.Create(ctx, &model.ThumbnailBook{ID: "record", BookID: "A", URL: &path, Type: model.ThumbnailBookTypeSidecar, MediaType: "image/jpeg"}))
			svc := &ThumbnailServiceImpl{thumbnailRepo: repo, storage: st}
			data, _, err = svc.GetBookThumbnailByID(ctx, "A", "record")
		} else {
			repo := &thumbnailSeriesOwnershipStub{item: &model.ThumbnailSeries{ID: "record", SeriesID: "A", URL: &path, Type: model.ThumbnailSeriesTypeSidecar, MediaType: "image/jpeg"}}
			svc := &ThumbnailServiceImpl{thumbnailSeriesRepo: repo, storage: st}
			data, _, err = svc.GetSeriesThumbnailByID(ctx, "A", "record")
		}
		require.NoError(t, err)
		require.Equal(t, []byte("owned sidecar cache"), data)
	}
}

func TestThumbnailService_GetBookMissingImageHidesMediaSentinel(t *testing.T) {
	for _, media := range []*model.Media{nil, {BookID: "A", MediaType: "application/zip"}} {
		t.Run(fmt.Sprintf("%v", media), func(t *testing.T) {
			bookRepo := new(MockBookRepository)
			mediaRepo := new(MockMediaRepository)
			bookRepo.On("FindByID", mock.Anything, "A").Return(&model.Book{ID: "A"}, nil).Twice()
			mediaRepo.On("FindByBookID", mock.Anything, "A").Return(media, nil).Twice()
			repo := newStubThumbnailBookRepository()
			svc := &ThumbnailServiceImpl{bookRepo: bookRepo, mediaRepo: mediaRepo, thumbnailRepo: repo, analyzer: mediaanalyzer.NewBookAnalyzer(), imageProcessor: thumbnailSourceTestProcessor{}}
			data, _, err := svc.GetBookThumbnail(context.Background(), "A")
			require.ErrorIs(t, err, model.ErrThumbnailNotFound)
			require.Empty(t, data)
			require.ErrorIs(t, svc.GenerateBookThumbnail(context.Background(), "A"), model.ErrMediaNotFound)
			require.Zero(t, repo.replaceCalls)
			bookRepo.AssertExpectations(t)
			mediaRepo.AssertExpectations(t)
		})
	}
}

func TestThumbnailService_GetBookPreservesTechnicalFailure(t *testing.T) {
	for _, failure := range []error{errors.New("media database unavailable"), context.Canceled} {
		t.Run(failure.Error(), func(t *testing.T) {
			bookRepo := new(MockBookRepository)
			mediaRepo := new(MockMediaRepository)
			bookRepo.On("FindByID", mock.Anything, "A").Return(&model.Book{ID: "A"}, nil).Once()
			mediaRepo.On("FindByBookID", mock.Anything, "A").Return((*model.Media)(nil), failure).Once()
			svc := &ThumbnailServiceImpl{bookRepo: bookRepo, mediaRepo: mediaRepo, thumbnailRepo: newStubThumbnailBookRepository(), analyzer: mediaanalyzer.NewBookAnalyzer(), imageProcessor: thumbnailSourceTestProcessor{}}
			data, _, err := svc.GetBookThumbnail(context.Background(), "A")
			require.ErrorIs(t, err, failure)
			require.NotErrorIs(t, err, model.ErrThumbnailNotFound)
			require.Empty(t, data)
		})
	}
	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	bookRepo.On("FindByID", mock.Anything, "A").Return(&model.Book{ID: "A", URL: filepath.Join(t.TempDir(), "missing.epub")}, nil).Once()
	mediaRepo.On("FindByBookID", mock.Anything, "A").Return(&model.Media{BookID: "A", MediaType: string(model.MediaTypeEPUB), Files: model.MediaFiles{{FileName: "cover.jpg", MediaType: "image/jpeg"}}}, nil).Once()
	svc := &ThumbnailServiceImpl{bookRepo: bookRepo, mediaRepo: mediaRepo, thumbnailRepo: newStubThumbnailBookRepository(), analyzer: mediaanalyzer.NewBookAnalyzer(), imageProcessor: thumbnailSourceTestProcessor{}}
	data, _, err := svc.GetBookThumbnail(context.Background(), "A")
	require.Error(t, err)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.NotErrorIs(t, err, model.ErrThumbnailNotFound)
	require.NotErrorIs(t, err, model.ErrMediaNotFound)
	require.Empty(t, data)
}

type thumbnailGeneratedCaptureRepo struct {
	*stubThumbnailBookRepository
	replacement chan *model.ThumbnailBook
}

func (s *thumbnailGeneratedCaptureRepo) ReplaceGenerated(ctx context.Context, thumbnail *model.ThumbnailBook) error {
	s.replacement <- thumbnail
	return s.stubThumbnailBookRepository.ReplaceGenerated(ctx, thumbnail)
}

func TestThumbnailService_GetBookUsesSuccessfulFallbackAfterStrategyFailure(t *testing.T) {
	coverBytes := epubCoverJPEG(t)
	path := createTestEpubFixture(t, map[string]string{"mimetype": "application/epub+zip", "cover.jpg": string(coverBytes)})
	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	bookRepo.On("FindByID", mock.Anything, "A").Return(&model.Book{ID: "A", URL: path}, nil).Once()
	mediaRepo.On("FindByBookID", mock.Anything, "A").Return(&model.Media{
		BookID: "A", MediaType: string(model.MediaTypeEPUB),
		Pages: model.MediaPages{{FileName: "missing.jpg", MediaType: "image/jpeg"}},
		Files: model.MediaFiles{{FileName: "cover.jpg", MediaType: "image/jpeg"}},
	}, nil).Once()
	repo := &thumbnailGeneratedCaptureRepo{stubThumbnailBookRepository: newStubThumbnailBookRepository(), replacement: make(chan *model.ThumbnailBook, 1)}
	svc := &ThumbnailServiceImpl{bookRepo: bookRepo, mediaRepo: mediaRepo, thumbnailRepo: repo, analyzer: mediaanalyzer.NewBookAnalyzer(), imageProcessor: thumbnailSourceTestProcessor{}}
	data, _, err := svc.GetBookThumbnail(context.Background(), "A")
	require.NoError(t, err)
	require.Equal(t, coverBytes, data)
	saved := <-repo.replacement
	require.Equal(t, coverBytes, saved.Thumbnail)
	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestThumbnailService_SidecarManagedCacheCannotBypassOwnership(t *testing.T) {
	for _, kind := range []string{"books", "series"} {
		for _, scenario := range []string{"other ID", "other kind", "shared", "legacy empty ID", "outside symlink"} {
			t.Run(kind+"/"+scenario, func(t *testing.T) {
				ctx := context.Background()
				root := t.TempDir()
				st := storage.NewFilesystemThumbnailStorage(root)
				cacheKind, cacheID := kind, "record"
				if scenario == "other ID" {
					cacheID = "foreign"
				}
				if scenario == "other kind" {
					if kind == "books" {
						cacheKind = "series"
					} else {
						cacheKind = "books"
					}
				}
				path, err := st.Save(cacheKind, cacheID, []byte("private cache"), "image/jpeg")
				require.NoError(t, err)
				if scenario == "legacy empty ID" {
					path = filepath.Join(root, kind, ".jpg")
					require.NoError(t, os.WriteFile(path, []byte("private cache"), 0644))
				}
				url := path
				if scenario == "outside symlink" {
					url = filepath.Join(t.TempDir(), "cover.jpg")
					require.NoError(t, os.Symlink(path, url))
				}
				var data []byte
				if kind == "books" {
					repo := newStubThumbnailBookRepository()
					repo.otherURLReference = scenario == "shared"
					require.NoError(t, repo.Create(ctx, &model.ThumbnailBook{ID: "record", BookID: "A", URL: &url, Type: model.ThumbnailBookTypeSidecar, MediaType: "image/jpeg"}))
					svc := &ThumbnailServiceImpl{thumbnailRepo: repo, storage: st}
					data, _, err = svc.GetBookThumbnailByID(ctx, "A", "record")
				} else {
					repo := &thumbnailSeriesOwnershipStub{
						item:              &model.ThumbnailSeries{ID: "record", SeriesID: "A", URL: &url, Type: model.ThumbnailSeriesTypeSidecar, MediaType: "image/jpeg"},
						otherURLReference: scenario == "shared",
					}
					svc := &ThumbnailServiceImpl{thumbnailSeriesRepo: repo, storage: st}
					data, _, err = svc.GetSeriesThumbnailByID(ctx, "A", "record")
				}
				require.ErrorIs(t, err, model.ErrThumbnailNotFound)
				require.Empty(t, data)
				content, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Equal(t, []byte("private cache"), content)
			})
		}
	}
}

type thumbnailSeriesOwnershipStub struct {
	repository.ThumbnailSeriesRepository
	item                                  *model.ThumbnailSeries
	createErr                             error
	createCalls, selectCalls, deleteCalls int
	otherURLReference                     bool
}

func (s *thumbnailSeriesOwnershipStub) FindByIDAndSeriesID(_ context.Context, ownerID, id string) (*model.ThumbnailSeries, error) {
	if s.item == nil || s.item.ID != id || s.item.SeriesID != ownerID {
		return nil, model.ErrThumbnailNotFound
	}
	return s.item, nil
}
func (s *thumbnailSeriesOwnershipStub) DeleteByIDAndSeriesID(ctx context.Context, ownerID, id string) (*model.ThumbnailSeries, error) {
	item, err := s.FindByIDAndSeriesID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	s.deleteCalls++
	s.item = nil
	return item, nil
}
func (s *thumbnailSeriesOwnershipStub) HasOtherURLReference(context.Context, string, string) (bool, error) {
	return s.otherURLReference, nil
}
func (s *thumbnailSeriesOwnershipStub) FindSelectedBySeriesID(_ context.Context, ownerID string) (*model.ThumbnailSeries, error) {
	if s.item != nil && s.item.SeriesID == ownerID && s.item.Selected {
		return s.item, nil
	}
	return nil, nil
}
func (s *thumbnailSeriesOwnershipStub) FindBySeriesID(_ context.Context, ownerID string) ([]*model.ThumbnailSeries, error) {
	if s.item != nil && s.item.SeriesID == ownerID {
		return []*model.ThumbnailSeries{s.item}, nil
	}
	return nil, nil
}
func (s *thumbnailSeriesOwnershipStub) SetSelected(ctx context.Context, ownerID, id string) error {
	item, err := s.FindByIDAndSeriesID(ctx, ownerID, id)
	if err != nil {
		return err
	}
	s.selectCalls++
	item.Selected = true
	return nil
}
func (s *thumbnailSeriesOwnershipStub) Create(_ context.Context, item *model.ThumbnailSeries) error {
	s.createCalls++
	if s.createErr != nil {
		return s.createErr
	}
	if item.ID == "" {
		item.ID = "created"
	}
	s.item = item
	return nil
}

func (s *thumbnailSeriesOwnershipStub) DeleteSelectedBySeriesID(ctx context.Context, ownerID string) (*model.ThumbnailSeries, error) {
	item, err := s.FindSelectedBySeriesID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, model.ErrThumbnailNotFound
	}
	return s.DeleteByIDAndSeriesID(ctx, ownerID, item.ID)
}

type thumbnailCollectionOwnershipStub struct {
	repository.ThumbnailCollectionRepository
	item                                  *model.ThumbnailCollection
	createErr                             error
	createCalls, selectCalls, deleteCalls int
}

func (s *thumbnailCollectionOwnershipStub) FindByIDAndCollectionID(_ context.Context, ownerID, id string) (*model.ThumbnailCollection, error) {
	if s.item == nil || s.item.ID != id || s.item.CollectionID != ownerID {
		return nil, model.ErrThumbnailNotFound
	}
	return s.item, nil
}
func (s *thumbnailCollectionOwnershipStub) DeleteByIDAndCollectionID(ctx context.Context, ownerID, id string) (*model.ThumbnailCollection, error) {
	item, err := s.FindByIDAndCollectionID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	s.deleteCalls++
	s.item = nil
	return item, nil
}

func (s *thumbnailCollectionOwnershipStub) DeleteSelectedByCollectionID(ctx context.Context, ownerID string) (*model.ThumbnailCollection, error) {
	item, err := s.FindSelectedByCollectionID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, model.ErrThumbnailNotFound
	}
	return s.DeleteByIDAndCollectionID(ctx, ownerID, item.ID)
}
func (s *thumbnailCollectionOwnershipStub) HasOtherURLReference(context.Context, string, string) (bool, error) {
	return false, nil
}
func (s *thumbnailCollectionOwnershipStub) FindSelectedByCollectionID(_ context.Context, ownerID string) (*model.ThumbnailCollection, error) {
	if s.item != nil && s.item.CollectionID == ownerID && s.item.Selected {
		return s.item, nil
	}
	return nil, nil
}
func (s *thumbnailCollectionOwnershipStub) FindByCollectionID(_ context.Context, ownerID string) ([]*model.ThumbnailCollection, error) {
	if s.item != nil && s.item.CollectionID == ownerID {
		return []*model.ThumbnailCollection{s.item}, nil
	}
	return nil, nil
}
func (s *thumbnailCollectionOwnershipStub) SetSelected(ctx context.Context, ownerID, id string) error {
	item, err := s.FindByIDAndCollectionID(ctx, ownerID, id)
	if err != nil {
		return err
	}
	s.selectCalls++
	item.Selected = true
	return nil
}
func (s *thumbnailCollectionOwnershipStub) Create(_ context.Context, item *model.ThumbnailCollection) error {
	s.createCalls++
	if s.createErr != nil {
		return s.createErr
	}
	if item.ID == "" {
		item.ID = "created"
	}
	s.item = item
	return nil
}

type thumbnailReadListOwnershipStub struct {
	repository.ThumbnailReadListRepository
	item                                  *model.ThumbnailReadList
	createErr                             error
	createCalls, selectCalls, deleteCalls int
}

func (s *thumbnailReadListOwnershipStub) FindByIDAndReadListID(_ context.Context, ownerID, id string) (*model.ThumbnailReadList, error) {
	if s.item == nil || s.item.ID != id || s.item.ReadListID != ownerID {
		return nil, model.ErrThumbnailNotFound
	}
	return s.item, nil
}
func (s *thumbnailReadListOwnershipStub) DeleteByIDAndReadListID(ctx context.Context, ownerID, id string) (*model.ThumbnailReadList, error) {
	item, err := s.FindByIDAndReadListID(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	s.deleteCalls++
	s.item = nil
	return item, nil
}

func (s *thumbnailReadListOwnershipStub) DeleteSelectedByReadListID(ctx context.Context, ownerID string) (*model.ThumbnailReadList, error) {
	item, err := s.FindSelectedByReadListID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, model.ErrThumbnailNotFound
	}
	return s.DeleteByIDAndReadListID(ctx, ownerID, item.ID)
}
func (s *thumbnailReadListOwnershipStub) HasOtherURLReference(context.Context, string, string) (bool, error) {
	return false, nil
}
func (s *thumbnailReadListOwnershipStub) FindSelectedByReadListID(_ context.Context, ownerID string) (*model.ThumbnailReadList, error) {
	if s.item != nil && s.item.ReadListID == ownerID && s.item.Selected {
		return s.item, nil
	}
	return nil, nil
}
func (s *thumbnailReadListOwnershipStub) FindByReadListID(_ context.Context, ownerID string) ([]*model.ThumbnailReadList, error) {
	if s.item != nil && s.item.ReadListID == ownerID {
		return []*model.ThumbnailReadList{s.item}, nil
	}
	return nil, nil
}
func (s *thumbnailReadListOwnershipStub) SetSelected(ctx context.Context, ownerID, id string) error {
	item, err := s.FindByIDAndReadListID(ctx, ownerID, id)
	if err != nil {
		return err
	}
	s.selectCalls++
	item.Selected = true
	return nil
}
func (s *thumbnailReadListOwnershipStub) Create(_ context.Context, item *model.ThumbnailReadList) error {
	s.createCalls++
	if s.createErr != nil {
		return s.createErr
	}
	if item.ID == "" {
		item.ID = "created"
	}
	s.item = item
	return nil
}

func TestThumbnailService_SeriesCrossOwnerAndAtomicUpload(t *testing.T) {
	ctx := context.Background()
	repo := &thumbnailSeriesOwnershipStub{item: &model.ThumbnailSeries{ID: "foreign", SeriesID: "B", Selected: true, Thumbnail: []byte("private")}}
	st := &thumbnailStorageSpy{}
	svc := &ThumbnailServiceImpl{thumbnailSeriesRepo: repo, storage: st}
	data, _, err := svc.GetSeriesThumbnailByID(ctx, "A", "foreign")
	require.ErrorIs(t, err, model.ErrThumbnailNotFound)
	require.Empty(t, data)
	require.ErrorIs(t, svc.SetSeriesThumbnailSelected(ctx, "A", "foreign"), model.ErrThumbnailNotFound)
	require.ErrorIs(t, svc.DeleteSeriesThumbnail(ctx, "A", "foreign"), model.ErrThumbnailNotFound)
	require.Zero(t, repo.deleteCalls)
	require.Zero(t, repo.selectCalls)
	require.True(t, repo.item.Selected)
	payload := []byte("new owner bytes")
	got, err := svc.AddSeriesThumbnail(ctx, &model.ThumbnailSeries{SeriesID: "A", Thumbnail: payload}, true)
	require.NoError(t, err)
	require.True(t, got.Selected)
	require.Equal(t, payload, repo.item.Thumbnail)
	require.Equal(t, 1, repo.createCalls)
	require.Zero(t, repo.selectCalls)
	require.Zero(t, st.saves)
}

func TestThumbnailService_CollectionCrossOwnerAndAtomicUpload(t *testing.T) {
	ctx := context.Background()
	repo := &thumbnailCollectionOwnershipStub{item: &model.ThumbnailCollection{ID: "foreign", CollectionID: "B", Selected: true, Thumbnail: []byte("private")}}
	st := &thumbnailStorageSpy{}
	svc := &ThumbnailServiceImpl{thumbnailCollectionRepo: repo, storage: st}
	data, _, err := svc.GetCollectionThumbnailByID(ctx, "A", "foreign")
	require.ErrorIs(t, err, model.ErrThumbnailNotFound)
	require.Empty(t, data)
	require.ErrorIs(t, svc.SetCollectionThumbnailSelected(ctx, "A", "foreign"), model.ErrThumbnailNotFound)
	require.ErrorIs(t, svc.DeleteCollectionThumbnail(ctx, "A", "foreign"), model.ErrThumbnailNotFound)
	require.Zero(t, repo.deleteCalls)
	require.Zero(t, repo.selectCalls)
	require.True(t, repo.item.Selected)
	payload := []byte("new owner bytes")
	got, err := svc.AddCollectionThumbnail(ctx, &model.ThumbnailCollection{CollectionID: "A", Thumbnail: payload}, true)
	require.NoError(t, err)
	require.True(t, got.Selected)
	require.Equal(t, payload, repo.item.Thumbnail)
	require.Equal(t, 1, repo.createCalls)
	require.Zero(t, repo.selectCalls)
	require.Zero(t, st.saves)
}

func TestThumbnailService_ReadListCrossOwnerAndAtomicUpload(t *testing.T) {
	ctx := context.Background()
	repo := &thumbnailReadListOwnershipStub{item: &model.ThumbnailReadList{ID: "foreign", ReadListID: "B", Selected: true, Thumbnail: []byte("private")}}
	st := &thumbnailStorageSpy{}
	svc := &ThumbnailServiceImpl{thumbnailReadListRepo: repo, storage: st}
	data, _, err := svc.GetReadListThumbnailByID(ctx, "A", "foreign")
	require.ErrorIs(t, err, model.ErrThumbnailNotFound)
	require.Empty(t, data)
	require.ErrorIs(t, svc.SetReadListThumbnailSelected(ctx, "A", "foreign"), model.ErrThumbnailNotFound)
	require.ErrorIs(t, svc.DeleteReadListThumbnail(ctx, "A", "foreign"), model.ErrThumbnailNotFound)
	require.Zero(t, repo.deleteCalls)
	require.Zero(t, repo.selectCalls)
	require.True(t, repo.item.Selected)
	payload := []byte("new owner bytes")
	got, err := svc.AddReadListThumbnail(ctx, &model.ThumbnailReadList{ReadListID: "A", Thumbnail: payload}, true)
	require.NoError(t, err)
	require.True(t, got.Selected)
	require.Equal(t, payload, repo.item.Thumbnail)
	require.Equal(t, 1, repo.createCalls)
	require.Zero(t, repo.selectCalls)
	require.Zero(t, st.saves)
}

func TestThumbnailService_SidecarFailurePreservesSelectionWithoutSeparateWrites(t *testing.T) {
	ctx := context.Background()
	source := filepath.Join(t.TempDir(), "cover.jpg")
	require.NoError(t, os.WriteFile(source, []byte("source"), 0644))
	series := &thumbnailSeriesOwnershipStub{
		item:      &model.ThumbnailSeries{ID: "old-series", SeriesID: "A", Selected: true, Type: model.ThumbnailSeriesTypeUserUploaded},
		createErr: errors.New("sidecar insert failed"),
	}
	svc := &ThumbnailServiceImpl{thumbnailSeriesRepo: series}
	require.Error(t, svc.AddSeriesThumbnailSidecar(ctx, &model.ThumbnailSeries{SeriesID: "A", URL: &source}))
	require.True(t, series.item.Selected)
	require.Equal(t, "old-series", series.item.ID)
	require.Equal(t, 1, series.createCalls)
	require.Zero(t, series.selectCalls)
	require.FileExists(t, source)

	book := newStubThumbnailBookRepository()
	require.NoError(t, book.Create(ctx, &model.ThumbnailBook{ID: "old-book", BookID: "A", Selected: true, Type: model.ThumbnailBookTypeUserUploaded}))
	book.createErr = errors.New("sidecar insert failed")
	selects := book.selectCalls
	svc = &ThumbnailServiceImpl{thumbnailRepo: book}
	require.Error(t, svc.AddBookThumbnailSidecar(ctx, &model.ThumbnailBook{BookID: "A", URL: &source}))
	require.Equal(t, "old-book", book.selectedID["A"])
	require.Equal(t, selects, book.selectCalls)
	require.FileExists(t, source)
}

func TestThumbnailService_ReadListFallbackUsesVisibleModel(t *testing.T) {
	ctx := context.Background()
	book := newStubThumbnailBookRepository()
	require.NoError(t, book.Create(ctx, &model.ThumbnailBook{ID: "hidden-thumbnail", BookID: "hidden-book", Selected: true, Thumbnail: []byte("hidden")}))
	require.NoError(t, book.Create(ctx, &model.ThumbnailBook{ID: "visible-thumbnail", BookID: "visible-book", Selected: true, Thumbnail: []byte("visible"), MediaType: "image/jpeg"}))
	svc := &ThumbnailServiceImpl{thumbnailReadListRepo: &thumbnailReadListOwnershipStub{}, thumbnailRepo: book}
	data, mediaType, err := svc.GetReadListThumbnail(ctx, &model.ReadList{ID: "list", BookIDs: model.StringSlice{"visible-book"}})
	require.NoError(t, err)
	require.Equal(t, []byte("visible"), data)
	require.Equal(t, "image/jpeg", mediaType)
}

type thumbnailLibraryRepositoryStub struct {
	repository.LibraryRepository
	library *model.Library
}

func (s *thumbnailLibraryRepositoryStub) FindByID(_ context.Context, id string) (*model.Library, error) {
	if s.library == nil || s.library.ID != id {
		return nil, model.ErrLibraryNotFound
	}
	return s.library, nil
}

func TestThumbnailService_CollectionFallbackUsesVisibleSeriesAndCurrentUser(t *testing.T) {
	ctx := context.Background()
	book := newStubThumbnailBookRepository()
	require.NoError(t, book.Create(ctx, &model.ThumbnailBook{ID: "visible-thumbnail", BookID: "visible-book", Selected: true, Thumbnail: []byte("visible"), MediaType: "image/jpeg"}))
	bookRepo := new(MockBookRepository)
	bookRepo.On("FindFirstUnreadIDInSeries", mock.Anything, "visible-series", "current-user").Return("visible-book", nil).Once()
	seriesRepo := new(MockSeriesRepository)
	seriesRepo.On("FindByID", mock.Anything, "visible-series").Return(&model.Series{ID: "visible-series", LibraryID: "library"}, nil).Once()
	policy := model.SeriesCoverFirstUnreadFirst
	libraryRepo := &thumbnailLibraryRepositoryStub{library: &model.Library{ID: "library", SeriesCover: &policy}}
	svc := NewThumbnailServiceWithStorage(bookRepo, seriesRepo, nil, book, &thumbnailSeriesOwnershipStub{}, &thumbnailCollectionOwnershipStub{}, nil, nil, nil, nil, nil, nil, WithThumbnailLibraryRepository(libraryRepo))
	data, _, err := svc.GetCollectionThumbnail(ctx, &model.SeriesCollection{ID: "collection", SeriesIDs: model.StringSlice{"visible-series"}}, "current-user")
	require.NoError(t, err)
	require.Equal(t, []byte("visible"), data)
	bookRepo.AssertExpectations(t)
	seriesRepo.AssertExpectations(t)
}

type thumbnailStorageSpy struct {
	repository.ThumbnailStorage
	saves int
}

func (s *thumbnailStorageSpy) Save(_, _ string, _ []byte, _ string) (string, error) {
	s.saves++
	return "", errors.New("unexpected service-level save")
}

type unknownThumbnailCommit struct{}

func (unknownThumbnailCommit) Error() string                   { return "commit acknowledgement lost" }
func (unknownThumbnailCommit) TransactionOutcomeUnknown() bool { return true }

func TestThumbnailService_UploadDelegatesBytesAndAtomicSelection(t *testing.T) {
	for _, selected := range []bool{false, true} {
		t.Run(fmt.Sprint(selected), func(t *testing.T) {
			repo := newStubThumbnailBookRepository()
			st := &thumbnailStorageSpy{}
			svc := &ThumbnailServiceImpl{thumbnailRepo: repo, storage: st}
			payload := []byte("independent upload")
			got, err := svc.AddBookThumbnail(context.Background(), &model.ThumbnailBook{BookID: "owner", Thumbnail: payload, MediaType: "image/jpeg"}, selected)
			require.NoError(t, err)
			require.NotEmpty(t, got.ID)
			require.Equal(t, selected, got.Selected)
			require.Equal(t, payload, repo.items[0].Thumbnail)
			require.Equal(t, 1, repo.createCalls)
			require.Zero(t, st.saves)
			if selected {
				require.Equal(t, 1, repo.selectCalls) // Only the stub's atomic Create selects.
			} else {
				require.Zero(t, repo.selectCalls)
			}
		})
	}
}

func TestThumbnailService_CrossOwnerRequestsHaveNoSideEffects(t *testing.T) {
	bus := events.NewEventBus(&events.EventBusConfig{WorkerPoolSize: 1, QueueSize: 20})
	defer bus.Stop()
	emitted := make(chan model.DomainEvent, 20)
	bus.SubscribeAll(func(_ context.Context, event model.DomainEvent) { emitted <- event })
	repo := newStubThumbnailBookRepository()
	for _, owner := range []string{"A", "B"} {
		for i := 0; i < 2; i++ {
			require.NoError(t, repo.Create(context.Background(), &model.ThumbnailBook{
				ID: fmt.Sprintf("%s-%d", owner, i), BookID: owner, Thumbnail: []byte(owner),
				Selected: i == 0, Type: model.ThumbnailBookTypeUserUploaded,
			}))
		}
	}
	beforeSelect, beforeDelete := repo.selectCalls, repo.deleteCalls
	svc := &ThumbnailServiceImpl{thumbnailRepo: repo, eventBus: bus}
	for _, target := range []string{"B-1", "missing"} {
		data, _, err := svc.GetBookThumbnailByID(context.Background(), "A", target)
		require.ErrorIs(t, err, model.ErrThumbnailNotFound)
		require.Empty(t, data)
		require.ErrorIs(t, svc.SetBookThumbnailSelected(context.Background(), "A", target), model.ErrThumbnailNotFound)
		require.ErrorIs(t, svc.DeleteBookThumbnail(context.Background(), "A", target), model.ErrThumbnailNotFound)
	}
	require.Len(t, repo.items, 4)
	require.Equal(t, map[string]string{"A": "A-0", "B": "B-0"}, repo.selectedID)
	require.Equal(t, beforeSelect, repo.selectCalls)
	require.Equal(t, beforeDelete, repo.deleteCalls)
	bus.Publish(context.Background(), model.DomainEvent{Type: model.DomainEventBookAdded})
	require.Equal(t, model.DomainEventBookAdded, (<-emitted).Type)
}

func TestThumbnailService_CacheURLMustBelongToRecordAndBeUnshared(t *testing.T) {
	ctx := context.Background()
	st := storage.NewFilesystemThumbnailStorage(t.TempDir())
	path, err := st.Save("books", "original", []byte("private"), "image/jpeg")
	require.NoError(t, err)
	for _, tt := range []struct {
		name, id string
		shared   bool
	}{
		{name: "mismatched ID", id: "wrong"},
		{name: "shared URL", id: "original", shared: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := newStubThumbnailBookRepository()
			repo.otherURLReference = tt.shared
			require.NoError(t, repo.Create(ctx, &model.ThumbnailBook{ID: tt.id, BookID: "A", URL: &path, MediaType: "image/jpeg", Type: model.ThumbnailBookTypeUserUploaded}))
			svc := &ThumbnailServiceImpl{thumbnailRepo: repo, storage: st}
			data, _, err := svc.GetBookThumbnailByID(ctx, "A", tt.id)
			require.ErrorIs(t, err, model.ErrThumbnailNotFound)
			require.Empty(t, data)
			content, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, []byte("private"), content)
		})
	}
	repo := newStubThumbnailBookRepository()
	require.NoError(t, repo.Create(ctx, &model.ThumbnailBook{ID: "inline", BookID: "A", URL: &path, Thumbnail: []byte("row bytes"), MediaType: "image/jpeg"}))
	svc := &ThumbnailServiceImpl{thumbnailRepo: repo, storage: st}
	data, _, err := svc.GetBookThumbnailByID(ctx, "A", "inline")
	require.NoError(t, err)
	require.Equal(t, []byte("row bytes"), data)
}

func TestThumbnailService_SidecarReadPreservesSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.jpg")
	require.NoError(t, os.WriteFile(path, []byte("sidecar"), 0644))
	repo := newStubThumbnailBookRepository()
	require.NoError(t, repo.Create(context.Background(), &model.ThumbnailBook{ID: "sidecar", BookID: "A", URL: &path, Type: model.ThumbnailBookTypeSidecar, MediaType: "image/jpeg"}))
	svc := &ThumbnailServiceImpl{thumbnailRepo: repo, storage: storage.NewFilesystemThumbnailStorage(t.TempDir())}
	data, _, err := svc.GetBookThumbnailByID(context.Background(), "A", "sidecar")
	require.NoError(t, err)
	require.Equal(t, []byte("sidecar"), data)
	require.NoError(t, svc.DeleteBookThumbnail(context.Background(), "A", "sidecar"))
	require.FileExists(t, path)
}

func TestThumbnailService_FailedOrUnknownCreateDoesNotPublishSuccess(t *testing.T) {
	for _, failure := range []error{errors.New("insert failed"), unknownThumbnailCommit{}} {
		t.Run(failure.Error(), func(t *testing.T) {
			bus := events.NewEventBus(&events.EventBusConfig{WorkerPoolSize: 1, QueueSize: 20})
			defer bus.Stop()
			emitted := make(chan model.DomainEvent, 20)
			bus.SubscribeAll(func(_ context.Context, event model.DomainEvent) { emitted <- event })
			repo := newStubThumbnailBookRepository()
			repo.createErr = failure
			st := &thumbnailStorageSpy{}
			svc := &ThumbnailServiceImpl{thumbnailRepo: repo, eventBus: bus, storage: st}
			_, err := svc.AddBookThumbnail(context.Background(), &model.ThumbnailBook{BookID: "A", Thumbnail: []byte("new")}, true)
			require.ErrorIs(t, err, failure)
			require.Empty(t, repo.items)
			require.Zero(t, st.saves)
			bus.Publish(context.Background(), model.DomainEvent{Type: model.DomainEventBookAdded})
			require.Equal(t, model.DomainEventBookAdded, (<-emitted).Type)
		})
	}
}

type rawOnlyThumbnailBookRepo struct {
	repository.ThumbnailBookRepository
}

func TestThumbnailService_MissingOwnershipExtensionFailsClosed(t *testing.T) {
	svc := &ThumbnailServiceImpl{thumbnailRepo: &rawOnlyThumbnailBookRepo{}}
	_, _, err := svc.GetBookThumbnailByID(context.Background(), "A", "target")
	require.ErrorIs(t, err, model.ErrServiceNotAvailable)
	require.ErrorIs(t, svc.SetBookThumbnailSelected(context.Background(), "A", "target"), model.ErrServiceNotAvailable)
	require.ErrorIs(t, svc.DeleteBookThumbnail(context.Background(), "A", "target"), model.ErrServiceNotAvailable)
	_, err = svc.AddBookThumbnail(context.Background(), &model.ThumbnailBook{BookID: "A"}, true)
	require.ErrorIs(t, err, model.ErrServiceNotAvailable)
	_, err = svc.GetBookThumbnails(context.Background(), "A")
	require.ErrorIs(t, err, model.ErrServiceNotAvailable)
}

type stubThumbnailBookRepository struct {
	items                                               []*model.ThumbnailBook
	selectedID                                          map[string]string
	createErr                                           error
	createCalls, selectCalls, deleteCalls, replaceCalls int
	otherURLReference                                   bool
}

func newStubThumbnailBookRepository() *stubThumbnailBookRepository {
	return &stubThumbnailBookRepository{
		items:      make([]*model.ThumbnailBook, 0),
		selectedID: make(map[string]string),
	}
}

func (s *stubThumbnailBookRepository) Create(_ context.Context, thumbnail *model.ThumbnailBook) error {
	s.createCalls++
	if s.createErr != nil {
		return s.createErr
	}
	if thumbnail == nil {
		return nil
	}

	cloned := *thumbnail
	cloned.Thumbnail = append([]byte(nil), thumbnail.Thumbnail...)
	if thumbnail.URL != nil {
		urlValue := *thumbnail.URL
		cloned.URL = &urlValue
	}
	if cloned.ID == "" {
		cloned.ID = fmt.Sprintf("thumb-%d", len(s.items)+1)
		thumbnail.ID = cloned.ID
	}
	s.items = append(s.items, &cloned)
	if thumbnail.Selected {
		return s.SetSelected(context.Background(), thumbnail.BookID, thumbnail.ID)
	}
	return nil
}

func (s *stubThumbnailBookRepository) Delete(_ context.Context, id string) error {
	next := make([]*model.ThumbnailBook, 0, len(s.items))
	for _, item := range s.items {
		if item.ID == id {
			continue
		}
		next = append(next, item)
	}
	s.items = next
	return nil
}

func (s *stubThumbnailBookRepository) FindByID(_ context.Context, id string) (*model.ThumbnailBook, error) {
	for _, item := range s.items {
		if item.ID == id {
			cloned := *item
			cloned.Thumbnail = append([]byte(nil), item.Thumbnail...)
			return &cloned, nil
		}
	}
	return nil, nil
}

func (s *stubThumbnailBookRepository) FindByBookID(_ context.Context, bookID string) ([]*model.ThumbnailBook, error) {
	result := make([]*model.ThumbnailBook, 0)
	for _, item := range s.items {
		if item.BookID != bookID {
			continue
		}
		cloned := *item
		cloned.Thumbnail = append([]byte(nil), item.Thumbnail...)
		result = append(result, &cloned)
	}
	return result, nil
}

func (s *stubThumbnailBookRepository) FindSelectedByBookID(_ context.Context, bookID string) (*model.ThumbnailBook, error) {
	selected := s.selectedID[bookID]
	if selected == "" {
		return nil, nil
	}
	return s.FindByID(context.Background(), selected)
}

func (s *stubThumbnailBookRepository) SetSelected(_ context.Context, bookID, thumbnailID string) error {
	target, err := s.FindByIDAndBookID(context.Background(), bookID, thumbnailID)
	if err != nil {
		return err
	}
	s.selectCalls++
	for _, item := range s.items {
		if item.BookID == bookID {
			item.Selected = item.ID == target.ID
		}
	}
	s.selectedID[bookID] = thumbnailID
	return nil
}

func (s *stubThumbnailBookRepository) FindByIDAndBookID(ctx context.Context, bookID, id string) (*model.ThumbnailBook, error) {
	thumbnail, err := s.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if thumbnail == nil || thumbnail.BookID != bookID {
		return nil, model.ErrThumbnailNotFound
	}
	return thumbnail, nil
}

func (s *stubThumbnailBookRepository) DeleteByIDAndBookID(ctx context.Context, bookID, id string) (*model.ThumbnailBook, error) {
	thumbnail, err := s.FindByIDAndBookID(ctx, bookID, id)
	if err != nil {
		return nil, err
	}
	s.deleteCalls++
	if err := s.Delete(ctx, id); err != nil {
		return nil, err
	}
	return thumbnail, nil
}

func (s *stubThumbnailBookRepository) DeleteSelectedByBookID(ctx context.Context, bookID string) (*model.ThumbnailBook, error) {
	thumbnail, err := s.FindSelectedByBookID(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if thumbnail == nil {
		return nil, model.ErrThumbnailNotFound
	}
	return s.DeleteByIDAndBookID(ctx, bookID, thumbnail.ID)
}

func (s *stubThumbnailBookRepository) HasOtherURLReference(_ context.Context, url, id string) (bool, error) {
	if s.otherURLReference {
		return true, nil
	}
	for _, item := range s.items {
		if item.ID != id && item.URL != nil && *item.URL == url {
			return true, nil
		}
	}
	return false, nil
}

func (s *stubThumbnailBookRepository) ReplaceGenerated(ctx context.Context, thumbnail *model.ThumbnailBook) error {
	s.replaceCalls++
	if s.createErr != nil {
		return s.createErr
	}
	thumbnail.Selected = true
	next := make([]*model.ThumbnailBook, 0, len(s.items))
	for _, item := range s.items {
		if item.BookID == thumbnail.BookID {
			if item.Type == model.ThumbnailBookTypeGenerated {
				continue
			}
			if item.Selected {
				thumbnail.Selected = false
			}
		}
		next = append(next, item)
	}
	s.items = next
	return s.Create(ctx, thumbnail)
}

func (s *stubThumbnailBookRepository) DeleteByBookID(_ context.Context, bookID string) error {
	next := make([]*model.ThumbnailBook, 0, len(s.items))
	for _, item := range s.items {
		if item.BookID == bookID {
			continue
		}
		next = append(next, item)
	}
	s.items = next
	delete(s.selectedID, bookID)
	return nil
}

func (s *stubThumbnailBookRepository) DeleteByBookIDs(ctx context.Context, bookIDs []string) error {
	for _, id := range bookIDs {
		if err := s.DeleteByBookID(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func TestThumbnailService_generateBookThumbnailContent_EpubUsesImageResourceWhenPagesEmpty(t *testing.T) {
	ctx := context.Background()
	bookID := "book-epub-thumb"
	coverBytes := epubCoverJPEG(t)

	epubPath := createTestEpubFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"OPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <manifest>
    <item id="cover" href="Images/cover.jpg" media-type="image/jpeg"/>
    <item id="chap1" href="Text/01.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="chap1"/>
  </spine>
</package>`,
		"OPS/Images/cover.jpg": string(coverBytes),
		"OPS/Text/01.xhtml":    "<html><body>chapter 1</body></html>",
	})

	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	service := &ThumbnailServiceImpl{
		bookRepo:       bookRepo,
		mediaRepo:      mediaRepo,
		analyzer:       mediaanalyzer.NewBookAnalyzer(),
		imageProcessor: thumbnailSourceTestProcessor{},
	}

	bookRepo.On("FindByID", mock.Anything, bookID).Return(&model.Book{
		ID:  bookID,
		URL: epubPath,
	}, nil).Once()

	mediaRepo.On("FindByBookID", mock.Anything, bookID).Return(&model.Media{
		BookID:    bookID,
		MediaType: string(model.MediaTypeEPUB),
		Files: model.MediaFiles{
			{
				FileName:  "OPS/Images/cover.jpg",
				MediaType: "image/jpeg",
				SubType:   model.MediaFileSubTypeEpubAsset,
			},
			{
				FileName:  "OPS/Text/01.xhtml",
				MediaType: "application/xhtml+xml",
				SubType:   model.MediaFileSubTypeEpubPage,
			},
		},
		Pages: model.MediaPages{},
	}, nil).Once()

	content, mediaType, _, err := service.generateBookThumbnailContent(ctx, bookID)
	require.NoError(t, err)
	require.Equal(t, "image/jpeg", mediaType)
	require.Equal(t, coverBytes, content)

	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestThumbnailService_generateBookThumbnailContent_EpubSkipsNonImagePageAndUsesCover(t *testing.T) {
	ctx := context.Background()
	bookID := "book-epub-non-image-page"
	coverBytes := epubCoverJPEG(t)

	epubPath := createTestEpubFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"OPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <manifest>
    <item id="cover" href="Images/cover.jpg" media-type="image/jpeg"/>
    <item id="chap1" href="Text/01.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="chap1"/>
  </spine>
</package>`,
		"OPS/Images/cover.jpg": string(coverBytes),
		"OPS/Text/01.xhtml":    "<html><body>chapter 1</body></html>",
	})

	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	service := &ThumbnailServiceImpl{
		bookRepo:       bookRepo,
		mediaRepo:      mediaRepo,
		analyzer:       mediaanalyzer.NewBookAnalyzer(),
		imageProcessor: thumbnailSourceTestProcessor{},
	}

	bookRepo.On("FindByID", mock.Anything, bookID).Return(&model.Book{
		ID:  bookID,
		URL: epubPath,
	}, nil).Once()

	mediaRepo.On("FindByBookID", mock.Anything, bookID).Return(&model.Media{
		BookID:    bookID,
		MediaType: string(model.MediaTypeEPUB),
		Files: model.MediaFiles{
			{
				FileName:  "OPS/Images/cover.jpg",
				MediaType: "image/jpeg",
				SubType:   model.MediaFileSubTypeEpubAsset,
			},
			{
				FileName:  "OPS/Text/01.xhtml",
				MediaType: "application/xhtml+xml",
				SubType:   model.MediaFileSubTypeEpubPage,
			},
		},
		Pages: model.MediaPages{
			{
				FileName:  "OPS/Text/01.xhtml",
				MediaType: "application/xhtml+xml",
			},
		},
	}, nil).Once()

	content, mediaType, _, err := service.generateBookThumbnailContent(ctx, bookID)
	require.NoError(t, err)
	require.Equal(t, "image/jpeg", mediaType)
	require.Equal(t, coverBytes, content)

	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestThumbnailService_GenerateBookThumbnail_StoresImageForEpubTextBook(t *testing.T) {
	ctx := context.Background()
	bookID := "book-epub-store-image"
	var coverEncode bytes.Buffer
	require.NoError(t, jpeg.Encode(&coverEncode, image.NewRGBA(image.Rect(0, 0, 100, 150)), nil))
	coverBytes := coverEncode.Bytes()

	epubPath := createTestEpubFixture(t, map[string]string{
		"mimetype": "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`,
		"OPS/content.opf": `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <manifest>
    <item id="cover" href="Images/cover.jpg" media-type="image/jpeg"/>
    <item id="chap1" href="Text/01.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="chap1"/>
  </spine>
</package>`,
		"OPS/Images/cover.jpg": string(coverBytes),
		"OPS/Text/01.xhtml":    "<html><body>chapter 1</body></html>",
	})

	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	thumbnailRepo := newStubThumbnailBookRepository()
	service := &ThumbnailServiceImpl{
		bookRepo:       bookRepo,
		mediaRepo:      mediaRepo,
		thumbnailRepo:  thumbnailRepo,
		analyzer:       mediaanalyzer.NewBookAnalyzer(),
		imageProcessor: thumbnailSourceTestProcessor{},
	}

	bookRepo.On("FindByID", mock.Anything, bookID).Return(&model.Book{
		ID:  bookID,
		URL: epubPath,
	}, nil).Once()

	mediaRepo.On("FindByBookID", mock.Anything, bookID).Return(&model.Media{
		BookID:    bookID,
		MediaType: string(model.MediaTypeEPUB),
		Files: model.MediaFiles{
			{
				FileName:  "OPS/Images/cover.jpg",
				MediaType: "image/jpeg",
				SubType:   model.MediaFileSubTypeEpubAsset,
			},
			{
				FileName:  "OPS/Text/01.xhtml",
				MediaType: "application/xhtml+xml",
				SubType:   model.MediaFileSubTypeEpubPage,
			},
		},
		Pages: model.MediaPages{
			{
				FileName:  "OPS/Text/01.xhtml",
				MediaType: "application/xhtml+xml",
			},
		},
	}, nil).Once()

	err := service.GenerateBookThumbnail(ctx, bookID)
	require.NoError(t, err)
	require.Len(t, thumbnailRepo.items, 1)
	require.Equal(t, "image/jpeg", thumbnailRepo.items[0].MediaType)
	require.Equal(t, coverBytes, thumbnailRepo.items[0].Thumbnail)
	require.Equal(t, thumbnailRepo.items[0].ID, thumbnailRepo.selectedID[bookID])

	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}
