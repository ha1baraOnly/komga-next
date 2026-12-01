package koreader

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeBookRepo 仅实现 KOReader 所需方法，其余经由嵌入接口 panic（测试中不应触及）
type fakeBookRepo struct {
	repository.BookRepository
	booksByHash map[string][]*model.Book
	err         error
}

func (f *fakeBookRepo) FindAllByHashKoreader(ctx context.Context, hash string) ([]*model.Book, error) {
	return f.booksByHash[hash], f.err
}

func (f *fakeBookRepo) FindAllVisibleByHashKoreader(ctx context.Context, hash string, _ model.SearchContext) ([]*model.Book, error) {
	return f.FindAllByHashKoreader(ctx, hash)
}

func newTestKoreaderSyncController(books repository.BookRepository, media repository.MediaRepository, progress service.ReadProgressService) *KoreaderSyncController {
	return NewKoreaderSyncController(books, media, progress, &koreaderUsers{user: &model.KomgaUser{ID: "u1", Roles: model.UserRoles{model.UserRoleAdmin}}})
}

type fakeMediaRepo struct {
	repository.MediaRepository
	mediaByBook map[string]*model.Media
	err         error
}

func (f *fakeMediaRepo) FindByBookID(ctx context.Context, bookID string) (*model.Media, error) {
	return f.mediaByBook[bookID], f.err
}

// fakeProgressService 同时实现 ReadProgressService 与 ReaderProgressService
type fakeProgressService struct {
	progress   *model.ReadProgress
	err        error
	lastUpdate *model.ReadProgressUpdate
}

func (f *fakeProgressService) MarkProgress(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator) error {
	return nil
}
func (f *fakeProgressService) MarkProgressAt(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator, modified time.Time) (bool, error) {
	return true, nil
}
func (f *fakeProgressService) GetProgress(ctx context.Context, bookID, userID string) (*model.ReadProgress, error) {
	return f.progress, f.err
}
func (f *fakeProgressService) GetProgressByUser(ctx context.Context, userID string, page, size int) ([]*model.ReadProgress, int64, error) {
	return nil, 0, nil
}
func (f *fakeProgressService) DeleteProgress(ctx context.Context, bookID, userID string) error {
	return nil
}
func (f *fakeProgressService) DeleteProgressByUser(ctx context.Context, userID string) error {
	return nil
}
func (f *fakeProgressService) GetProgressState(ctx context.Context, bookID, userID string) (*model.ReadProgressState, error) {
	return nil, nil
}
func (f *fakeProgressService) MarkReaderProgress(ctx context.Context, bookID, userID string, update model.ReadProgressUpdate) (*model.ReadProgressWriteResult, error) {
	f.lastUpdate = &update
	return &model.ReadProgressWriteResult{Applied: true, Revision: 1}, nil
}
func (f *fakeProgressService) InvalidateProgress(ctx context.Context, bookID, userID string) error {
	return nil
}
func (f *fakeProgressService) MarkSeriesAsRead(ctx context.Context, seriesID, userID string) error {
	return nil
}
func (f *fakeProgressService) MarkSeriesAsUnread(ctx context.Context, seriesID, userID string) error {
	return nil
}

func setupKoreaderTestRouter(controller *KoreaderSyncController, userID string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Next()
	})
	group := router.Group("/koreader")
	controller.RegisterProtectedRoutes(group)
	return router
}

func epubPositionsFixture() model.R2Locators {
	mk := func(href string, progression float64, position int, total float64) model.R2Locator {
		koboSpan := ""
		if progression == 0 {
			koboSpan = "kobo.1.1"
		}
		return model.R2Locator{
			Href:     href,
			Type:     "application/xhtml+xml",
			KoboSpan: koboSpan,
			Locations: &model.R2LocatorLocations{
				Progression:      &progression,
				Position:         &position,
				TotalProgression: &total,
			},
		}
	}
	// 两个资源：ch1 2 个位置、ch2 1 个位置
	return model.R2Locators{
		mk("text/ch1.xhtml", 0, 1, 1.0/3.0),
		mk("text/ch1.xhtml", 0.5, 2, 2.0/3.0),
		mk("text/ch2.xhtml", 0, 3, 1.0),
	}
}

func TestParseEpubResourceIndex(t *testing.T) {
	// DocFragment[N] 为 1-based，需减 1
	idx, err := parseEpubResourceIndex("/body/DocFragment[10]/body/div/p[1]/text().0")
	require.NoError(t, err)
	assert.Equal(t, 9, idx)

	// #_doc_fragment_N_ 为 0-based，直接使用
	idx, err = parseEpubResourceIndex("#_doc_fragment_44_ c37")
	require.NoError(t, err)
	assert.Equal(t, 44, idx)

	// 无法解析返回错误
	_, err = parseEpubResourceIndex("garbage")
	require.Error(t, err)
}

func TestMatchEpubPosition(t *testing.T) {
	positions := epubPositionsFixture()

	// 精确匹配 progression=0 → 资源首位置
	matched := matchEpubPosition(positions, "text/ch1.xhtml", 0, false)
	require.NotNil(t, matched)
	assert.Equal(t, 1, *matched.Locations.Position)

	// 不存在的 href → nil
	assert.Nil(t, matchEpubPosition(positions, "text/missing.xhtml", 0, false))
}

func TestOrderedPositionHrefs(t *testing.T) {
	hrefs := orderedPositionHrefs(epubPositionsFixture())
	assert.Equal(t, []string{"text/ch1.xhtml", "text/ch2.xhtml"}, hrefs)
}

func TestGetProgress_DivinaMapping(t *testing.T) {
	book := &model.Book{ID: "b1"}
	total := 0.5
	progress := &model.ReadProgress{
		Page: 7, DeviceID: "dev-1", DeviceName: "kindle",
		Locator: &model.R2Locator{Locations: &model.R2LocatorLocations{TotalProgression: &total}},
	}
	controller := newTestKoreaderSyncController(
		&fakeBookRepo{booksByHash: map[string][]*model.Book{"hash1": {book}}},
		&fakeMediaRepo{mediaByBook: map[string]*model.Media{"b1": {BookID: "b1", MediaType: "application/zip", PageCount: 10}}},
		&fakeProgressService{progress: progress},
	)
	router := setupKoreaderTestRouter(controller, "u1")

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/koreader/syncs/progress/hash1", nil)
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, `"progress":"7"`)
	assert.Contains(t, body, `"percentage":0.5`)
	assert.Contains(t, body, `"device":"kindle"`)
	assert.Contains(t, body, `"device_id":"dev-1"`)
}

func TestGetProgress_NoProgressReturnsEmptyOK(t *testing.T) {
	book := &model.Book{ID: "b1"}
	controller := newTestKoreaderSyncController(
		&fakeBookRepo{booksByHash: map[string][]*model.Book{"hash1": {book}}},
		&fakeMediaRepo{mediaByBook: map[string]*model.Media{"b1": {BookID: "b1", MediaType: "application/pdf", PageCount: 10}}},
		&fakeProgressService{progress: nil},
	)
	router := setupKoreaderTestRouter(controller, "u1")

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/koreader/syncs/progress/hash1", nil)
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, strings.TrimSpace(w.Body.String()), "无进度应返回 200 空体")
}

func TestGetProgress_EpubDocFragmentMapping(t *testing.T) {
	book := &model.Book{ID: "b1"}
	total := 2.0 / 3.0
	progress := &model.ReadProgress{
		Page: 2,
		Locator: &model.R2Locator{
			Href:      "text/ch2.xhtml",
			Locations: &model.R2LocatorLocations{TotalProgression: &total},
		},
	}
	controller := newTestKoreaderSyncController(
		&fakeBookRepo{booksByHash: map[string][]*model.Book{"hash1": {book}}},
		&fakeMediaRepo{mediaByBook: map[string]*model.Media{"b1": {
			BookID: "b1", MediaType: "application/epub+zip", PageCount: 3,
			Extension: &model.MediaExtensionEpub{Positions: epubPositionsFixture()},
		}}},
		&fakeProgressService{progress: progress},
	)
	router := setupKoreaderTestRouter(controller, "u1")

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/koreader/syncs/progress/hash1", nil)
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	// ch2.xhtml 是第 2 个资源（0-based index 1）→ DocFragment[2]
	assert.Contains(t, w.Body.String(), `"progress":"/body/DocFragment[2].0"`)
}

func TestKepubProgressRoundTrip_UsesNativePositions(t *testing.T) {
	book := &model.Book{ID: "b1"}
	total := 1.0
	progress := &model.ReadProgress{Page: 3, Locator: &model.R2Locator{Href: "text/ch2.xhtml", Locations: &model.R2LocatorLocations{TotalProgression: &total}}}
	progressSvc := &fakeProgressService{progress: progress}
	positions := epubPositionsFixture()
	positions[1].KoboSpan = "kobo.1.2"
	controller := newTestKoreaderSyncController(
		&fakeBookRepo{booksByHash: map[string][]*model.Book{"hash1": {book}}},
		&fakeMediaRepo{mediaByBook: map[string]*model.Media{"b1": {BookID: "b1", MediaType: "application/epub+zip", PageCount: 3, Extension: &model.MediaExtensionEpub{Positions: positions}}}},
		progressSvc,
	)
	router := setupKoreaderTestRouter(controller, "u1")

	getRecorder := httptest.NewRecorder()
	getRequest := httptest.NewRequest(http.MethodGet, "/koreader/syncs/progress/hash1", nil)
	router.ServeHTTP(getRecorder, getRequest)
	require.Equal(t, http.StatusOK, getRecorder.Code)
	assert.Contains(t, getRecorder.Body.String(), `"progress":"/body/DocFragment[2].0"`)

	payload := `{"document":"hash1","percentage":1.0,"progress":"/body/DocFragment[2].0","device":"kobo","device_id":"kepub-device"}`
	putRecorder := httptest.NewRecorder()
	putRequest := httptest.NewRequest(http.MethodPut, "/koreader/syncs/progress", strings.NewReader(payload))
	putRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(putRecorder, putRequest)
	require.Equal(t, http.StatusOK, putRecorder.Code)
	require.NotNil(t, progressSvc.lastUpdate)
	require.NotNil(t, progressSvc.lastUpdate.Locator)
	assert.Equal(t, "text/ch2.xhtml", progressSvc.lastUpdate.Locator.Href)
	assert.Equal(t, "kobo.1.1", progressSvc.lastUpdate.Locator.KoboSpan)
	assert.Equal(t, "kepub-device", progressSvc.lastUpdate.Device.ID)
}

func TestGetProgress_NotFoundAndConflict(t *testing.T) {
	book := &model.Book{ID: "b1"}
	controller := newTestKoreaderSyncController(
		&fakeBookRepo{booksByHash: map[string][]*model.Book{
			"dup": {book, {ID: "b2"}},
		}},
		&fakeMediaRepo{mediaByBook: map[string]*model.Media{}},
		&fakeProgressService{},
	)
	router := setupKoreaderTestRouter(controller, "u1")

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/koreader/syncs/progress/unknown", nil)
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/koreader/syncs/progress/dup", nil)
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusConflict, w.Code)
}

func TestUpdateProgress_DivinaMapping(t *testing.T) {
	book := &model.Book{ID: "b1"}
	progressSvc := &fakeProgressService{}
	controller := newTestKoreaderSyncController(
		&fakeBookRepo{booksByHash: map[string][]*model.Book{"hash1": {book}}},
		&fakeMediaRepo{mediaByBook: map[string]*model.Media{"b1": {BookID: "b1", MediaType: "application/pdf", PageCount: 10}}},
		progressSvc,
	)
	router := setupKoreaderTestRouter(controller, "u1")

	payload := `{"document":"hash1","percentage":1.0,"progress":"10","device":"kindle","device_id":"dev-1"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/koreader/syncs/progress", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.NotNil(t, progressSvc.lastUpdate)
	assert.Equal(t, 10, progressSvc.lastUpdate.Page)
	assert.True(t, progressSvc.lastUpdate.Completed, "末页应推导为已完成")
	require.NotNil(t, progressSvc.lastUpdate.Device)
	assert.Equal(t, "kindle", progressSvc.lastUpdate.Device.Name)
	assert.Equal(t, "dev-1", progressSvc.lastUpdate.Device.ID)
	require.NotNil(t, progressSvc.lastUpdate.Locator.Locations.Position)
	assert.Equal(t, 10, *progressSvc.lastUpdate.Locator.Locations.Position)
}

func TestUpdateProgress_EpubMapping(t *testing.T) {
	book := &model.Book{ID: "b1"}
	progressSvc := &fakeProgressService{}
	controller := newTestKoreaderSyncController(
		&fakeBookRepo{booksByHash: map[string][]*model.Book{"hash1": {book}}},
		&fakeMediaRepo{mediaByBook: map[string]*model.Media{"b1": {
			BookID: "b1", MediaType: "application/epub+zip", PageCount: 3,
			Extension: &model.MediaExtensionEpub{Positions: epubPositionsFixture()},
		}}},
		progressSvc,
	)
	router := setupKoreaderTestRouter(controller, "u1")

	// DocFragment[2] → 0-based index 1 → text/ch2.xhtml
	payload := `{"document":"hash1","percentage":0.95,"progress":"/body/DocFragment[2].0","device":"kobo","device_id":"dev-2"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/koreader/syncs/progress", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.NotNil(t, progressSvc.lastUpdate)
	locator := progressSvc.lastUpdate.Locator
	require.NotNil(t, locator)
	assert.Equal(t, "text/ch2.xhtml", locator.Href)
	assert.Equal(t, "application/xhtml+xml", locator.Type, "type 应被 positions 表覆盖")
	assert.Equal(t, "kobo.1.1", locator.KoboSpan, "koboSpan 应沿用上匹配的位置")
	// totalProgression 应被服务器位置表覆盖（ch2 首位置 total=1.0），而非客户端的 0.95
	require.NotNil(t, locator.Locations.TotalProgression)
	assert.Equal(t, 1.0, *locator.Locations.TotalProgression)
	assert.True(t, progressSvc.lastUpdate.Completed, "totalProgression>=0.99 应推导为已完成")
	assert.Equal(t, 3, progressSvc.lastUpdate.Page, "page=round(3*1.0)")
}

func TestUpdateProgress_InvalidInputs(t *testing.T) {
	pdfBook := &model.Book{ID: "b1"}
	epubBook := &model.Book{ID: "b2"}
	controller := newTestKoreaderSyncController(
		&fakeBookRepo{booksByHash: map[string][]*model.Book{
			"hashPDF":  {pdfBook},
			"hashEPUB": {epubBook},
		}},
		&fakeMediaRepo{mediaByBook: map[string]*model.Media{
			"b1": {BookID: "b1", MediaType: "application/pdf", PageCount: 10},
			"b2": {BookID: "b2", MediaType: "application/epub+zip", PageCount: 3,
				Extension: &model.MediaExtensionEpub{Positions: epubPositionsFixture()}},
		}},
		&fakeProgressService{},
	)
	router := setupKoreaderTestRouter(controller, "u1")

	put := func(payload string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/koreader/syncs/progress", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		return w.Code
	}

	// 非数字页码 → 400
	assert.Equal(t, http.StatusBadRequest, put(`{"document":"hashPDF","percentage":0.5,"progress":"abc"}`))
	// 页码越界 → 400
	assert.Equal(t, http.StatusBadRequest, put(`{"document":"hashPDF","percentage":0.5,"progress":"99"}`))
	// EPUB 无法解析的进度字符串 → 400
	assert.Equal(t, http.StatusBadRequest, put(`{"document":"hashEPUB","percentage":0.5,"progress":"garbage"}`))
	// EPUB 资源索引越界 → 400
	assert.Equal(t, http.StatusBadRequest, put(`{"document":"hashEPUB","percentage":0.5,"progress":"/body/DocFragment[99].0"}`))
}

func TestUpdateProgress_ZeroPageCountRejectsDivinaPosition(t *testing.T) {
	book := &model.Book{ID: "b1"}
	controller := newTestKoreaderSyncController(
		&fakeBookRepo{booksByHash: map[string][]*model.Book{"hash1": {book}}},
		&fakeMediaRepo{mediaByBook: map[string]*model.Media{"b1": {BookID: "b1", MediaType: "application/pdf", PageCount: 0}}},
		&fakeProgressService{},
	)
	router := setupKoreaderTestRouter(controller, "u1")

	payload := `{"document":"hash1","percentage":0.5,"progress":"1"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/koreader/syncs/progress", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestKoreaderRepositoryAndMediaErrorsDoNotBecomeNotFound(t *testing.T) {
	book := &model.Book{ID: "b1"}

	t.Run("book repository error is 500", func(t *testing.T) {
		controller := newTestKoreaderSyncController(
			&fakeBookRepo{err: errors.New("database unavailable")},
			&fakeMediaRepo{},
			&fakeProgressService{},
		)
		router := setupKoreaderTestRouter(controller, "u1")
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/koreader/syncs/progress/hash1", nil)
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("media repository error is 500", func(t *testing.T) {
		controller := newTestKoreaderSyncController(
			&fakeBookRepo{booksByHash: map[string][]*model.Book{"hash1": {book}}},
			&fakeMediaRepo{err: errors.New("media query failed")},
			&fakeProgressService{},
		)
		router := setupKoreaderTestRouter(controller, "u1")
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/koreader/syncs/progress/hash1", nil)
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("progress repository error is 500", func(t *testing.T) {
		controller := newTestKoreaderSyncController(
			&fakeBookRepo{booksByHash: map[string][]*model.Book{"hash1": {book}}},
			&fakeMediaRepo{mediaByBook: map[string]*model.Media{"b1": {BookID: "b1", MediaType: "application/pdf", PageCount: 10}}},
			&fakeProgressService{err: errors.New("progress query failed")},
		)
		router := setupKoreaderTestRouter(controller, "u1")
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/koreader/syncs/progress/hash1", nil)
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}
