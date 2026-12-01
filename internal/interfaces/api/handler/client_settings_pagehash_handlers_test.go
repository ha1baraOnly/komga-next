package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
)

type stubClientSettingsRepoForHandlerTests struct {
	findAllGlobalFn      func(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error)
	findAllUserFn        func(ctx context.Context, userID string) (map[string]model.ClientSettingDto, error)
	saveGlobalFn         func(ctx context.Context, key, value string, allowUnauthorized bool) error
	saveForUserFn        func(ctx context.Context, userID, key, value string) error
	deleteAllFn          func(ctx context.Context) error
	deleteByUserIDFn     func(ctx context.Context, userID string) error
	deleteGlobalByKeysFn func(ctx context.Context, keys []string) error
	deleteUserKeysFn     func(ctx context.Context, userID string, keys []string) error
}

func (r *stubClientSettingsRepoForHandlerTests) FindAllGlobal(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error) {
	if r.findAllGlobalFn != nil {
		return r.findAllGlobalFn(ctx, onlyUnauthorized)
	}
	return map[string]model.ClientSettingDto{}, nil
}
func (r *stubClientSettingsRepoForHandlerTests) FindAllUser(ctx context.Context, userID string) (map[string]model.ClientSettingDto, error) {
	if r.findAllUserFn != nil {
		return r.findAllUserFn(ctx, userID)
	}
	return map[string]model.ClientSettingDto{}, nil
}
func (r *stubClientSettingsRepoForHandlerTests) SaveGlobal(ctx context.Context, key, value string, allowUnauthorized bool) error {
	if r.saveGlobalFn != nil {
		return r.saveGlobalFn(ctx, key, value, allowUnauthorized)
	}
	return nil
}
func (r *stubClientSettingsRepoForHandlerTests) SaveForUser(ctx context.Context, userID, key, value string) error {
	if r.saveForUserFn != nil {
		return r.saveForUserFn(ctx, userID, key, value)
	}
	return nil
}
func (r *stubClientSettingsRepoForHandlerTests) DeleteAll(ctx context.Context) error {
	if r.deleteAllFn != nil {
		return r.deleteAllFn(ctx)
	}
	return nil
}
func (r *stubClientSettingsRepoForHandlerTests) DeleteGlobalByKeys(ctx context.Context, keys []string) error {
	if r.deleteGlobalByKeysFn != nil {
		return r.deleteGlobalByKeysFn(ctx, keys)
	}
	return nil
}
func (r *stubClientSettingsRepoForHandlerTests) DeleteByUserIDAndKeys(ctx context.Context, userID string, keys []string) error {
	if r.deleteUserKeysFn != nil {
		return r.deleteUserKeysFn(ctx, userID, keys)
	}
	return nil
}
func (r *stubClientSettingsRepoForHandlerTests) DeleteByUserID(ctx context.Context, userID string) error {
	if r.deleteByUserIDFn != nil {
		return r.deleteByUserIDFn(ctx, userID)
	}
	return nil
}

type stubPageHashRepoForHandlerTests struct {
	findKnownByHashFn func(ctx context.Context, hash string) (*model.PageHashKnown, error)
	createKnownFn     func(ctx context.Context, hash *model.PageHashKnown) error
	updateKnownFn     func(ctx context.Context, hash *model.PageHashKnown) error
}

func (r *stubPageHashRepoForHandlerTests) CreateKnown(ctx context.Context, hash *model.PageHashKnown) error {
	if r.createKnownFn != nil {
		return r.createKnownFn(ctx, hash)
	}
	return nil
}
func (r *stubPageHashRepoForHandlerTests) UpdateKnown(ctx context.Context, hash *model.PageHashKnown) error {
	if r.updateKnownFn != nil {
		return r.updateKnownFn(ctx, hash)
	}
	return nil
}
func (r *stubPageHashRepoForHandlerTests) DeleteKnown(ctx context.Context, hash string) error {
	return nil
}
func (r *stubPageHashRepoForHandlerTests) FindKnownByHash(ctx context.Context, hash string) (*model.PageHashKnown, error) {
	if r.findKnownByHashFn != nil {
		return r.findKnownByHashFn(ctx, hash)
	}
	return nil, nil
}
func (r *stubPageHashRepoForHandlerTests) FindAllKnown(ctx context.Context, actions []model.PageHashAction, sorts []repository.PageHashSort, page, size int) ([]*model.PageHashKnown, int64, error) {
	return []*model.PageHashKnown{}, 0, nil
}
func (r *stubPageHashRepoForHandlerTests) FindAllUnknown(ctx context.Context, sorts []repository.PageHashSort, page, size int) ([]*model.PageHashUnknown, int64, error) {
	return []*model.PageHashUnknown{}, 0, nil
}
func (r *stubPageHashRepoForHandlerTests) FindMatchesByHash(ctx context.Context, hash string, sorts []repository.PageHashSort, page, size int) ([]*model.PageHashMatch, int64, error) {
	return []*model.PageHashMatch{}, 0, nil
}
func (r *stubPageHashRepoForHandlerTests) GetKnownThumbnail(ctx context.Context, hash string) ([]byte, error) {
	return nil, nil
}
func (r *stubPageHashRepoForHandlerTests) UpsertKnownThumbnail(ctx context.Context, hash string, thumbnail []byte) error {
	return nil
}
func (r *stubPageHashRepoForHandlerTests) IncrementDeleteCount(ctx context.Context, hash string, count int) error {
	return nil
}

func newMiscHandlerTestContext(method, target, body string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if body == "" {
		c.Request = httptest.NewRequest(method, target, nil)
	} else {
		c.Request = httptest.NewRequest(method, target, bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")
	}
	return c, w
}

func TestMiscAPIHandlers_CoverageScenarios(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("client settings", func(t *testing.T) {
		repo := &stubClientSettingsRepoForHandlerTests{}
		h := NewClientSettingsHandler(repo)

		repo.findAllGlobalFn = func(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error) {
			allow := true
			return map[string]model.ClientSettingDto{"k": {Value: "v", AllowUnauthorized: &allow}}, nil
		}
		c, w := newMiscHandlerTestContext(http.MethodGet, "/client-settings/global", "")
		h.GetGlobalSettings(c)
		if w.Code != http.StatusOK {
			t.Fatalf("GetGlobalSettings code=%d", w.Code)
		}

		repo.findAllGlobalFn = func(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error) {
			return nil, errors.New("global err")
		}
		c, w = newMiscHandlerTestContext(http.MethodGet, "/client-settings/global", "")
		h.GetGlobalSettings(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("GetGlobalSettings err code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodPatch, "/client-settings/global", "{")
		h.UpdateGlobalSettings(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("UpdateGlobalSettings bad json code=%d", w.Code)
		}

		repo.saveGlobalFn = func(ctx context.Context, key, value string, allowUnauthorized bool) error {
			if key == "bad" {
				return errors.New("save global err")
			}
			return nil
		}
		repo.findAllGlobalFn = func(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error) {
			allow := true
			return map[string]model.ClientSettingDto{"k": {Value: "v", AllowUnauthorized: &allow}}, nil
		}

		c, w = newMiscHandlerTestContext(http.MethodPatch, "/client-settings/global", `{"bad":{"value":"x","allowUnauthorized":true}}`)
		h.UpdateGlobalSettings(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("UpdateGlobalSettings save err code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodPatch, "/client-settings/global", `{"k1":"v1","k2":{"value":123,"allowUnauthorized":true}}`)
		h.UpdateGlobalSettings(c)
		if w.Code != http.StatusOK {
			t.Fatalf("UpdateGlobalSettings code=%d body=%s", w.Code, w.Body.String())
		}

		repo.deleteGlobalByKeysFn = func(ctx context.Context, keys []string) error { return errors.New("delete global keys err") }
		c, w = newMiscHandlerTestContext(http.MethodDelete, "/client-settings/global", `["k"]`)
		h.DeleteGlobalSettings(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("DeleteGlobalSettings err code=%d", w.Code)
		}
		repo.deleteGlobalByKeysFn = nil
		c, w = newMiscHandlerTestContext(http.MethodDelete, "/client-settings/global", `["k"]`)
		h.DeleteGlobalSettings(c)
		if got := c.Writer.Status(); got != http.StatusNoContent {
			t.Fatalf("DeleteGlobalSettings code=%d", got)
		}

		repo.findAllGlobalFn = func(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error) {
			if !onlyUnauthorized {
				t.Fatalf("expected anonymous global/list to request only unauthorized settings")
			}
			return map[string]model.ClientSettingDto{}, nil
		}
		c, w = newMiscHandlerTestContext(http.MethodGet, "/client-settings/global/list", "")
		h.GetGlobalSettingsList(c)
		if w.Code != http.StatusOK {
			t.Fatalf("GetGlobalSettingsList code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodGet, "/client-settings/user", "")
		h.GetUserSettings(c)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("GetUserSettings unauthorized code=%d", w.Code)
		}

		repo.findAllUserFn = func(ctx context.Context, userID string) (map[string]model.ClientSettingDto, error) {
			if userID == "err" {
				return nil, errors.New("user err")
			}
			return map[string]model.ClientSettingDto{"u": {Value: "v"}}, nil
		}
		c, w = newMiscHandlerTestContext(http.MethodGet, "/client-settings/user", "")
		c.Set("user_id", "err")
		h.GetUserSettings(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("GetUserSettings error code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodGet, "/client-settings/user", "")
		c.Set("user_id", "u1")
		h.GetUserSettings(c)
		if w.Code != http.StatusOK {
			t.Fatalf("GetUserSettings code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodPatch, "/client-settings/user", "")
		h.UpdateUserSettings(c)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("UpdateUserSettings unauthorized code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodPatch, "/client-settings/user", "{")
		c.Set("user_id", "u1")
		h.UpdateUserSettings(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("UpdateUserSettings bad json code=%d", w.Code)
		}

		repo.saveForUserFn = func(ctx context.Context, userID, key, value string) error {
			if key == "bad" {
				return errors.New("save user err")
			}
			return nil
		}
		c, w = newMiscHandlerTestContext(http.MethodPatch, "/client-settings/user", `{"bad":{"value":1}}`)
		c.Set("user_id", "u1")
		h.UpdateUserSettings(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("UpdateUserSettings save err code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodPatch, "/client-settings/user", `{"ok":"v"}`)
		c.Set("user_id", "u1")
		h.UpdateUserSettings(c)
		if w.Code != http.StatusOK {
			t.Fatalf("UpdateUserSettings code=%d body=%s", w.Code, w.Body.String())
		}

		c, w = newMiscHandlerTestContext(http.MethodDelete, "/client-settings/user", "")
		h.DeleteUserSettings(c)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("DeleteUserSettings unauthorized code=%d", w.Code)
		}

		repo.deleteUserKeysFn = func(ctx context.Context, userID string, keys []string) error {
			return errors.New("delete user keys err")
		}
		c, w = newMiscHandlerTestContext(http.MethodDelete, "/client-settings/user", `["k"]`)
		c.Set("user_id", "u1")
		h.DeleteUserSettings(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("DeleteUserSettings err code=%d", w.Code)
		}

		repo.deleteUserKeysFn = nil
		c, w = newMiscHandlerTestContext(http.MethodDelete, "/client-settings/user", `["k"]`)
		c.Set("user_id", "u1")
		h.DeleteUserSettings(c)
		if got := c.Writer.Status(); got != http.StatusNoContent {
			t.Fatalf("DeleteUserSettings code=%d", got)
		}

		c, w = newMiscHandlerTestContext(http.MethodGet, "/client-settings/user/list", "")
		h.GetUserSettingsList(c)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("GetUserSettingsList unauthorized code=%d", w.Code)
		}
		c, w = newMiscHandlerTestContext(http.MethodGet, "/client-settings/user/list", "")
		c.Set("user_id", "u1")
		h.GetUserSettingsList(c)
		if w.Code != http.StatusOK {
			t.Fatalf("GetUserSettingsList code=%d", w.Code)
		}
	})

	t.Run("page hash and simple handlers", func(t *testing.T) {
		repo := &stubPageHashRepoForHandlerTests{}
		h := NewPageHashHandler(repo, nil, nil, nil)

		c, w := newMiscHandlerTestContext(http.MethodGet, "/page-hashes?page=1&size=20", "")
		h.GetPageHashes(c)
		if w.Code != http.StatusOK {
			t.Fatalf("GetPageHashes code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodPost, "/page-hashes", `{"hash":"post-new","action":"IGNORE"}`)
		h.CreateOrUpdatePageHash(c)
		if got := c.Writer.Status(); got != http.StatusAccepted {
			t.Fatalf("CreateOrUpdatePageHash POST code=%d", got)
		}

		c, w = newMiscHandlerTestContext(http.MethodPut, "/page-hashes", "{")
		h.CreateOrUpdatePageHash(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("CreateOrUpdatePageHash bad json code=%d", w.Code)
		}

		repo.findKnownByHashFn = func(ctx context.Context, hash string) (*model.PageHashKnown, error) {
			if hash == "err" {
				return nil, errors.New("find err")
			}
			if hash == "exists" || hash == "exists-fail" {
				return &model.PageHashKnown{Hash: hash, Action: model.PageHashActionIgnore}, nil
			}
			return nil, nil
		}
		repo.createKnownFn = func(ctx context.Context, hash *model.PageHashKnown) error {
			if hash.Hash == "create-fail" {
				return errors.New("create err")
			}
			return nil
		}
		repo.updateKnownFn = func(ctx context.Context, hash *model.PageHashKnown) error {
			if hash.Hash == "exists-fail" {
				return errors.New("update err")
			}
			return nil
		}

		c, w = newMiscHandlerTestContext(http.MethodPut, "/page-hashes", `{"hash":"err","action":"IGNORE"}`)
		h.CreateOrUpdatePageHash(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("CreateOrUpdatePageHash find err code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodPut, "/page-hashes", `{"hash":"create-fail","action":"IGNORE"}`)
		h.CreateOrUpdatePageHash(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("CreateOrUpdatePageHash create err code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodPut, "/page-hashes", `{"hash":"new","action":"IGNORE"}`)
		h.CreateOrUpdatePageHash(c)
		if got := c.Writer.Status(); got != http.StatusAccepted {
			t.Fatalf("CreateOrUpdatePageHash create code=%d", got)
		}

		c, w = newMiscHandlerTestContext(http.MethodPut, "/page-hashes", `{"hash":"exists-fail","action":"IGNORE"}`)
		h.CreateOrUpdatePageHash(c)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("CreateOrUpdatePageHash update err code=%d", w.Code)
		}

		c, w = newMiscHandlerTestContext(http.MethodPut, "/page-hashes", `{"hash":"exists","action":"DELETE_MANUAL"}`)
		h.CreateOrUpdatePageHash(c)
		if got := c.Writer.Status(); got != http.StatusAccepted {
			t.Fatalf("CreateOrUpdatePageHash update code=%d", got)
		}

		calls := []func(*gin.Context){
			h.GetPageHashMatches,
			h.UpdatePageHashAction,
			h.GetPageHashThumbnail,
			h.DeleteAllMatchingPages,
			h.DeleteMatchingPage,
			h.GetUnknownHashes,
			h.GetUnknownHashThumbnail,
		}
		for i, fn := range calls {
			c, w := newMiscHandlerTestContext(http.MethodGet, "/x", "")
			fn(c)
			if w.Code == 0 {
				t.Fatalf("call %d has empty status", i)
			}
		}

		history := NewHistoricalEventHandler()
		c, w = newMiscHandlerTestContext(http.MethodGet, "/history", "")
		history.GetEvents(c)
		if w.Code != http.StatusOK {
			t.Fatalf("history events code=%d", w.Code)
		}

		ann := NewAnnouncementHandler()
		c, w = newMiscHandlerTestContext(http.MethodGet, "/announcements", "")
		ann.GetAnnouncements(c)
		if w.Code != http.StatusOK {
			t.Fatalf("announcements code=%d", w.Code)
		}
		c, w = newMiscHandlerTestContext(http.MethodPut, "/announcements", "{")
		ann.MarkAnnouncementsRead(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("mark announcements bad json code=%d", w.Code)
		}
		c, w = newMiscHandlerTestContext(http.MethodPut, "/announcements", `["a1","a2"]`)
		ann.MarkAnnouncementsRead(c)
		if w.Code != http.StatusOK {
			t.Fatalf("mark announcements code=%d", w.Code)
		}

		rel := NewReleaseHandler()
		c, w = newMiscHandlerTestContext(http.MethodGet, "/releases", "")
		rel.GetReleases(c)
		if w.Code != http.StatusOK {
			t.Fatalf("releases code=%d", w.Code)
		}

		oauth := NewOAuth2Handler()
		c, w = newMiscHandlerTestContext(http.MethodGet, "/oauth2/providers", "")
		oauth.GetProviders(c)
		if w.Code != http.StatusOK {
			t.Fatalf("providers code=%d", w.Code)
		}

		sync := NewSyncPointHandler()
		c, w = newMiscHandlerTestContext(http.MethodGet, "/syncpoints/me", "")
		sync.GetMySyncPoints(c)
		if w.Code != http.StatusOK {
			t.Fatalf("syncpoints get code=%d", w.Code)
		}
		c, w = newMiscHandlerTestContext(http.MethodDelete, "/syncpoints/me", "")
		sync.DeleteMySyncPoints(c)
		if got := c.Writer.Status(); got != http.StatusNoContent {
			t.Fatalf("syncpoints delete code=%d", got)
		}
	})

	t.Run("register routes smoke", func(t *testing.T) {
		r := gin.New()
		api := r.Group("/api/v1")
		authMW := func(c *gin.Context) {
			c.Set("user_id", "u1")
			c.Next()
		}
		NewClientSettingsHandler(&stubClientSettingsRepoForHandlerTests{}).RegisterRoutes(api, api, authMW, func(c *gin.Context) { c.Next() })
		NewPageHashHandler(&stubPageHashRepoForHandlerTests{}, nil, nil, nil).RegisterRoutes(api)
		NewHistoricalEventHandler().RegisterRoutes(api)
		NewAnnouncementHandler().RegisterRoutes(api)
		NewReleaseHandler().RegisterRoutes(api)
		NewOAuth2Handler().RegisterRoutes(api, r)
		NewSyncPointHandler().RegisterRoutes(api)

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/announcements", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("route smoke code=%d", w.Code)
		}
	})
}

func TestClientSettingsHandler_ErrorAndSerializationBranches(t *testing.T) {
	gin.SetMode(gin.TestMode)

	type globalSave struct {
		value             string
		allowUnauthorized bool
	}

	repo := &stubClientSettingsRepoForHandlerTests{}
	h := NewClientSettingsHandler(repo)

	savedGlobal := map[string]globalSave{}
	globalFetchErr := false
	repo.saveGlobalFn = func(ctx context.Context, key, value string, allowUnauthorized bool) error {
		savedGlobal[key] = globalSave{value: value, allowUnauthorized: allowUnauthorized}
		return nil
	}
	repo.findAllGlobalFn = func(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error) {
		if globalFetchErr {
			return nil, errors.New("global list err")
		}
		allow := true
		return map[string]model.ClientSettingDto{"ok": {Value: "v", AllowUnauthorized: &allow}}, nil
	}

	c, w := newMiscHandlerTestContext(http.MethodPatch, "/client-settings/global", `{"plain":"v1","num":{"value":123},"obj":{"foo":"bar"},"au":{"value":"x","allowUnauthorized":"invalid"}}`)
	h.UpdateGlobalSettings(c)
	if c.Writer.Status() != http.StatusNoContent {
		t.Fatalf("UpdateGlobalSettings serialization code=%d body=%s", c.Writer.Status(), w.Body.String())
	}
	if savedGlobal["plain"].value != "v1" {
		t.Fatalf("savedGlobal plain=%+v", savedGlobal["plain"])
	}
	if savedGlobal["num"].value != "123" {
		t.Fatalf("savedGlobal num=%+v", savedGlobal["num"])
	}
	if savedGlobal["obj"].value != `{"foo":"bar"}` {
		t.Fatalf("savedGlobal obj=%+v", savedGlobal["obj"])
	}
	if savedGlobal["au"].value != "x" || savedGlobal["au"].allowUnauthorized {
		t.Fatalf("savedGlobal au=%+v", savedGlobal["au"])
	}

	globalFetchErr = true
	c, w = newMiscHandlerTestContext(http.MethodGet, "/client-settings/global/list", "")
	h.GetGlobalSettingsList(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("GetGlobalSettingsList err code=%d", w.Code)
	}

	savedUser := map[string]string{}
	userFetchErr := false
	repo.saveForUserFn = func(ctx context.Context, userID, key, value string) error {
		savedUser[key] = value
		return nil
	}
	repo.findAllUserFn = func(ctx context.Context, userID string) (map[string]model.ClientSettingDto, error) {
		if userFetchErr {
			return nil, errors.New("user list err")
		}
		return map[string]model.ClientSettingDto{"ok": {Value: "v"}}, nil
	}

	c, w = newMiscHandlerTestContext(http.MethodPatch, "/client-settings/user", `{"plain":"v2","num":{"value":1},"obj":{"foo":"bar"}}`)
	c.Set("user_id", "u1")
	h.UpdateUserSettings(c)
	if c.Writer.Status() != http.StatusNoContent {
		t.Fatalf("UpdateUserSettings serialization code=%d body=%s", c.Writer.Status(), w.Body.String())
	}
	if savedUser["plain"] != "v2" || savedUser["num"] != "1" || savedUser["obj"] != `{"foo":"bar"}` {
		t.Fatalf("savedUser=%+v", savedUser)
	}

	userFetchErr = true
	c, w = newMiscHandlerTestContext(http.MethodGet, "/client-settings/user/list", "")
	c.Set("user_id", "u1")
	h.GetUserSettingsList(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("GetUserSettingsList err code=%d", w.Code)
	}
}

func TestPageHashHandler_PageResponseShape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewPageHashHandler(&stubPageHashRepoForHandlerTests{}, nil, nil, nil)

	type pageResp struct {
		Content    []any `json:"content"`
		Number     int   `json:"number"`
		Size       int   `json:"size"`
		TotalPages int   `json:"totalPages"`
		Last       bool  `json:"last"`
		Pageable   struct {
			Offset     int64 `json:"offset"`
			PageNumber int   `json:"pageNumber"`
			PageSize   int   `json:"pageSize"`
		} `json:"pageable"`
	}

	c, w := newMiscHandlerTestContext(http.MethodGet, "/page-hashes?page=2&size=5", "")
	h.GetPageHashes(c)
	if w.Code != http.StatusOK {
		t.Fatalf("GetPageHashes code=%d", w.Code)
	}
	var knownResp pageResp
	if err := json.Unmarshal(w.Body.Bytes(), &knownResp); err != nil {
		t.Fatalf("unmarshal known hashes: %v", err)
	}
	if knownResp.Number != 2 || knownResp.Size != 5 || knownResp.Pageable.Offset != 10 || knownResp.Pageable.PageSize != 5 {
		t.Fatalf("known page resp=%+v", knownResp)
	}

	c, w = newMiscHandlerTestContext(http.MethodGet, "/page-hashes/unknown?page=-1&size=9999", "")
	h.GetUnknownHashes(c)
	if w.Code != http.StatusOK {
		t.Fatalf("GetUnknownHashes code=%d", w.Code)
	}
	var unknownResp pageResp
	if err := json.Unmarshal(w.Body.Bytes(), &unknownResp); err != nil {
		t.Fatalf("unmarshal unknown hashes: %v", err)
	}
	if unknownResp.Number != 0 || unknownResp.Size != 1000 || unknownResp.Pageable.PageNumber != 0 || unknownResp.Pageable.PageSize != 1000 {
		t.Fatalf("unknown page resp=%+v", unknownResp)
	}
	if len(unknownResp.Content) != 0 || !unknownResp.Last || unknownResp.TotalPages != 0 {
		t.Fatalf("unknown page content/meta=%+v", unknownResp)
	}
}

func TestPageHashHandler_UpdateJSONShape(t *testing.T) {
	body := `{"hash":"abc","action":"IGNORE","size":12}`
	var req dto.PageHashCreationDTO
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	if req.Hash != "abc" || req.Size == nil || *req.Size != 12 {
		t.Fatalf("request=%+v", req)
	}
}

var _ repository.ClientSettingsRepository = (*stubClientSettingsRepoForHandlerTests)(nil)
var _ repository.PageHashRepository = (*stubPageHashRepoForHandlerTests)(nil)

func TestClientSettingsHandler_GetGlobalSettingsListUsesOptionalAuthContext(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repo := &stubClientSettingsRepoForHandlerTests{}
	h := NewClientSettingsHandler(repo)

	t.Run("anonymous", func(t *testing.T) {
		repo.findAllGlobalFn = func(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error) {
			if !onlyUnauthorized {
				t.Fatalf("expected onlyUnauthorized=true for anonymous request")
			}
			return map[string]model.ClientSettingDto{}, nil
		}

		c, w := newMiscHandlerTestContext(http.MethodGet, "/client-settings/global/list", "")
		h.GetGlobalSettingsList(c)
		if w.Code != http.StatusOK {
			t.Fatalf("anonymous GetGlobalSettingsList code=%d", w.Code)
		}
	})

	t.Run("authenticated", func(t *testing.T) {
		repo.findAllGlobalFn = func(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error) {
			if onlyUnauthorized {
				t.Fatalf("expected onlyUnauthorized=false for authenticated request")
			}
			allow := false
			return map[string]model.ClientSettingDto{"webui.series_groups": {Value: "v", AllowUnauthorized: &allow}}, nil
		}

		c, w := newMiscHandlerTestContext(http.MethodGet, "/client-settings/global/list", "")
		c.Set("user_id", "u1")
		h.GetGlobalSettingsList(c)
		if w.Code != http.StatusOK {
			t.Fatalf("authenticated GetGlobalSettingsList code=%d", w.Code)
		}
	})
}
