package handler

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security/session"
)

type stubUserServiceForHandlerCoverage struct {
	createFn             func(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error)
	updateFn             func(ctx context.Context, user *model.KomgaUser) error
	deleteFn             func(ctx context.Context, id string) error
	findByIDFn           func(ctx context.Context, id string) (*model.KomgaUser, error)
	findByEmailFn        func(ctx context.Context, email string) (*model.KomgaUser, error)
	findAllFn            func(ctx context.Context) ([]*model.KomgaUser, error)
	authenticateFn       func(ctx context.Context, email, password string) (*model.KomgaUser, error)
	changePasswordFn     func(ctx context.Context, userID, oldPassword, newPassword string) error
	setPasswordFn        func(ctx context.Context, userID, newPassword string) error
	countFn              func(ctx context.Context) (int64, error)
	createApiKeyFn       func(ctx context.Context, userID, comment string) (*model.ApiKey, error)
	deleteApiKeyFn       func(ctx context.Context, apiKeyID string) error
	getApiKeysFn         func(ctx context.Context, userID string) ([]*model.ApiKey, error)
	authenticateByApiKey func(ctx context.Context, apiKey string) (*model.KomgaUser, error)
}

func (s *stubUserServiceForHandlerCoverage) Create(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
	if s.createFn != nil {
		return s.createFn(ctx, email, password, roles)
	}
	return nil, nil
}

func (s *stubUserServiceForHandlerCoverage) Update(ctx context.Context, user *model.KomgaUser) error {
	if s.updateFn != nil {
		return s.updateFn(ctx, user)
	}
	return nil
}

func (s *stubUserServiceForHandlerCoverage) Delete(ctx context.Context, id string) error {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, id)
	}
	return nil
}

func (s *stubUserServiceForHandlerCoverage) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	if s.findByIDFn != nil {
		return s.findByIDFn(ctx, id)
	}
	return nil, model.ErrUserNotFound
}

func (s *stubUserServiceForHandlerCoverage) FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error) {
	if s.findByEmailFn != nil {
		return s.findByEmailFn(ctx, email)
	}
	return nil, nil
}

func (s *stubUserServiceForHandlerCoverage) FindAll(ctx context.Context) ([]*model.KomgaUser, error) {
	if s.findAllFn != nil {
		return s.findAllFn(ctx)
	}
	return []*model.KomgaUser{}, nil
}

func (s *stubUserServiceForHandlerCoverage) Authenticate(ctx context.Context, email, password string) (*model.KomgaUser, error) {
	if s.authenticateFn != nil {
		return s.authenticateFn(ctx, email, password)
	}
	return nil, model.ErrInvalidPassword
}

func (s *stubUserServiceForHandlerCoverage) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	if s.changePasswordFn != nil {
		return s.changePasswordFn(ctx, userID, oldPassword, newPassword)
	}
	return nil
}

func (s *stubUserServiceForHandlerCoverage) SetPassword(ctx context.Context, userID, newPassword string) error {
	if s.setPasswordFn != nil {
		return s.setPasswordFn(ctx, userID, newPassword)
	}
	return nil
}

func (s *stubUserServiceForHandlerCoverage) Count(ctx context.Context) (int64, error) {
	if s.countFn != nil {
		return s.countFn(ctx)
	}
	return 0, nil
}

func (s *stubUserServiceForHandlerCoverage) CreateApiKey(ctx context.Context, userID, comment string) (*model.ApiKey, error) {
	if s.createApiKeyFn != nil {
		return s.createApiKeyFn(ctx, userID, comment)
	}
	return nil, nil
}

func (s *stubUserServiceForHandlerCoverage) DeleteApiKey(ctx context.Context, apiKeyID string) error {
	if s.deleteApiKeyFn != nil {
		return s.deleteApiKeyFn(ctx, apiKeyID)
	}
	return nil
}

func (s *stubUserServiceForHandlerCoverage) GetApiKeys(ctx context.Context, userID string) ([]*model.ApiKey, error) {
	if s.getApiKeysFn != nil {
		return s.getApiKeysFn(ctx, userID)
	}
	return []*model.ApiKey{}, nil
}

func (s *stubUserServiceForHandlerCoverage) AuthenticateByApiKey(ctx context.Context, apiKey string) (*model.KomgaUser, error) {
	if s.authenticateByApiKey != nil {
		return s.authenticateByApiKey(ctx, apiKey)
	}
	return nil, nil
}

type stubAuthActivityRepoForCoverage struct {
	createFn           func(ctx context.Context, activity *model.AuthenticationActivity) error
	findByUserIDFn     func(ctx context.Context, userID string, page, size int) ([]*model.AuthenticationActivity, int64, error)
	findLatestByUserID func(ctx context.Context, userID string) (*model.AuthenticationActivity, error)
	findAllFn          func(ctx context.Context, page, size int) ([]*model.AuthenticationActivity, int64, error)
}

func (s *stubAuthActivityRepoForCoverage) Create(ctx context.Context, activity *model.AuthenticationActivity) error {
	if s.createFn != nil {
		return s.createFn(ctx, activity)
	}
	return nil
}

func (s *stubAuthActivityRepoForCoverage) FindByUserID(ctx context.Context, userID string, page, size int) ([]*model.AuthenticationActivity, int64, error) {
	if s.findByUserIDFn != nil {
		return s.findByUserIDFn(ctx, userID, page, size)
	}
	return []*model.AuthenticationActivity{}, 0, nil
}

func (s *stubAuthActivityRepoForCoverage) FindLatestByUserID(ctx context.Context, userID string) (*model.AuthenticationActivity, error) {
	if s.findLatestByUserID != nil {
		return s.findLatestByUserID(ctx, userID)
	}
	return nil, nil
}

func (s *stubAuthActivityRepoForCoverage) FindAll(ctx context.Context, page, size int) ([]*model.AuthenticationActivity, int64, error) {
	if s.findAllFn != nil {
		return s.findAllFn(ctx, page, size)
	}
	return []*model.AuthenticationActivity{}, 0, nil
}

func (s *stubAuthActivityRepoForCoverage) FindRecent(ctx context.Context, limit int) ([]*model.AuthenticationActivity, error) {
	return []*model.AuthenticationActivity{}, nil
}

func (s *stubAuthActivityRepoForCoverage) DeleteOlderThan(ctx context.Context, days int) (int64, error) {
	return 0, nil
}

func newUserHandlerTestContext(method, target, body string) (*gin.Context, *httptest.ResponseRecorder) {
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

func TestUserHandler_LoginAndSelfRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	activityCalls := 0
	userSvc := &stubUserServiceForHandlerCoverage{
		authenticateFn: func(ctx context.Context, email, password string) (*model.KomgaUser, error) {
			if email == "fail@example.com" {
				return nil, model.ErrInvalidPassword
			}
			return &model.KomgaUser{
				ID:    "u1",
				Email: "ok@example.com",
				Roles: []model.UserRole{model.UserRoleAdmin},
			}, nil
		},
		findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
			if id == "missing" {
				return nil, model.ErrUserNotFound
			}
			return &model.KomgaUser{
				ID:          id,
				Email:       "ok@example.com",
				LabelsAllow: []string{"a"},
			}, nil
		},
		updateFn: func(ctx context.Context, user *model.KomgaUser) error {
			if user.ID == "u-err" {
				return errors.New("update failed")
			}
			return nil
		},
	}

	jwtSvc := security.NewJWTService(security.JWTConfig{
		Secret:     "test-secret",
		Expiration: time.Hour,
		Issuer:     "test",
	})
	authRepo := &stubAuthActivityRepoForCoverage{
		createFn: func(ctx context.Context, activity *model.AuthenticationActivity) error {
			activityCalls++
			return nil
		},
	}
	h := NewUserHandler(userSvc, jwtSvc, session.NewDefaultConfig(), authRepo)

	c, w := newUserHandlerTestContext(http.MethodPost, "/api/v1/login", "{")
	h.Login(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPost, "/api/v1/login", `{"email":"fail@example.com","password":"badpass"}`)
	h.Login(c)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPost, "/api/v1/login", `{"email":"ok@example.com","password":"goodpass"}`)
	h.Login(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if activityCalls < 2 {
		t.Fatalf("expected auth activity to be recorded for both failure and success")
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/me", "")
	c.Set("user_id", "missing")
	h.GetMe(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/me", "")
	c.Set("user_id", "u1")
	h.GetMe(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/me", "{")
	c.Set("user_id", "u1")
	h.UpdateMe(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/me", `{"labelsAllow":["x"]}`)
	c.Set("user_id", "missing")
	h.UpdateMe(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/me", `{"labelsAllow":["x"]}`)
	c.Set("user_id", "u-err")
	h.UpdateMe(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/me", `{"labelsAllow":["x"]}`)
	c.Set("user_id", "u1")
	h.UpdateMe(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}

func TestUserHandler_AdminAndApiKeyRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	deleteApiKeyCalls := 0
	userSvc := &stubUserServiceForHandlerCoverage{
		findAllFn: func(ctx context.Context) ([]*model.KomgaUser, error) {
			return []*model.KomgaUser{{ID: "u1", Email: "a@example.com"}}, nil
		},
		findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
			switch id {
			case "missing":
				return nil, model.ErrUserNotFound
			case "boom":
				return nil, errors.New("db boom")
			default:
				return &model.KomgaUser{ID: id, Email: "ok@example.com", Password: "hash"}, nil
			}
		},
		updateFn: func(ctx context.Context, user *model.KomgaUser) error {
			if user.ID == "update-fail" {
				return errors.New("update fail")
			}
			return nil
		},
		createFn: func(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
			if email == "dup@example.com" {
				return nil, model.ErrUserEmailExists
			}
			return &model.KomgaUser{ID: "new", Email: email, Roles: roles}, nil
		},
		deleteFn: func(ctx context.Context, id string) error {
			if id == "missing" {
				return model.ErrUserNotFound
			}
			if id == "delete-fail" {
				return errors.New("delete failed")
			}
			return nil
		},
		changePasswordFn: func(ctx context.Context, userID, oldPassword, newPassword string) error {
			if userID == "invalid-old" {
				return model.ErrInvalidPassword
			}
			if userID == "change-fail" {
				return errors.New("change failed")
			}
			return nil
		},
		setPasswordFn: func(ctx context.Context, userID, newPassword string) error {
			if userID == "set-fail" {
				return errors.New("set failed")
			}
			return nil
		},
		getApiKeysFn: func(ctx context.Context, userID string) ([]*model.ApiKey, error) {
			switch userID {
			case "keys-fail":
				return nil, errors.New("keys failed")
			default:
				return []*model.ApiKey{
					{ID: "k1", UserID: userID, Key: "secret", CreatedAt: time.Now(), LastModifiedDate: time.Now()},
				}, nil
			}
		},
		createApiKeyFn: func(ctx context.Context, userID, comment string) (*model.ApiKey, error) {
			if comment == "fail" {
				return nil, errors.New("create key failed")
			}
			return &model.ApiKey{ID: "k2", UserID: userID, Key: "new-secret", Comment: comment, CreatedAt: time.Now(), LastModifiedDate: time.Now()}, nil
		},
		deleteApiKeyFn: func(ctx context.Context, apiKeyID string) error {
			deleteApiKeyCalls++
			if apiKeyID == "k1" && deleteApiKeyCalls == 1 {
				return errors.New("delete key failed")
			}
			return nil
		},
	}
	h := NewUserHandler(userSvc, security.NewJWTService(security.JWTConfig{
		Secret:     "test-secret",
		Expiration: time.Hour,
	}), session.NewDefaultConfig(), nil)

	c, w := newUserHandlerTestContext(http.MethodGet, "/api/v2/users", "")
	h.GetAll(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/missing", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.GetByID(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/boom", "")
	c.Params = gin.Params{{Key: "id", Value: "boom"}}
	h.GetByID(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/u1", "")
	c.Params = gin.Params{{Key: "id", Value: "u1"}}
	h.GetByID(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/u1", "{")
	c.Params = gin.Params{{Key: "id", Value: "u1"}}
	h.UpdateByID(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/missing", `{"labelsAllow":["x"]}`)
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	h.UpdateByID(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/update-fail", `{"labelsAllow":["x"]}`)
	c.Params = gin.Params{{Key: "id", Value: "update-fail"}}
	h.UpdateByID(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/u1", `{"roles":["ADMIN"],"labelsAllow":["x"]}`)
	c.Params = gin.Params{{Key: "id", Value: "u1"}}
	h.UpdateByID(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPost, "/api/v2/users", "{")
	h.Create(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPost, "/api/v2/users", `{"email":"dup@example.com","password":"secret123"}`)
	h.Create(c)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPost, "/api/v2/users", `{"email":"new@example.com","password":"secret123"}`)
	h.Create(c)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodDelete, "/api/v2/users/self", "")
	c.Params = gin.Params{{Key: "id", Value: "self"}}
	c.Set("user_id", "self")
	h.Delete(c)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodDelete, "/api/v2/users/missing", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	c.Set("user_id", "admin")
	h.Delete(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodDelete, "/api/v2/users/u1", "")
	c.Params = gin.Params{{Key: "id", Value: "u1"}}
	c.Set("user_id", "admin")
	h.Delete(c)
	if c.Writer.Status() != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", c.Writer.Status())
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/me/password", "{")
	c.Set("user_id", "u1")
	h.ChangePassword(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/me/password", `{"oldPassword":"a","newPassword":"secret123"}`)
	c.Set("user_id", "invalid-old")
	h.ChangePassword(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/me/password", `{"oldPassword":"a","newPassword":"secret123"}`)
	c.Set("user_id", "change-fail")
	h.ChangePassword(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/me/password", `{"oldPassword":"a","newPassword":"secret123"}`)
	c.Set("user_id", "u1")
	h.ChangePassword(c)
	if c.Writer.Status() != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", c.Writer.Status())
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/u1/password", "{")
	c.Params = gin.Params{{Key: "id", Value: "u1"}}
	c.Set("user_id", "u1")
	h.ChangePasswordByID(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/missing/password", `{"password":"secret123"}`)
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	c.Set("user_id", "admin-user")
	c.Set("user_roles", []string{"ADMIN"})
	h.ChangePasswordByID(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/set-fail/password", `{"password":"secret123"}`)
	c.Params = gin.Params{{Key: "id", Value: "set-fail"}}
	c.Set("user_id", "admin-user")
	c.Set("user_roles", []string{"ADMIN"})
	h.ChangePasswordByID(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPatch, "/api/v2/users/u1/password", `{"password":"secret123"}`)
	c.Params = gin.Params{{Key: "id", Value: "u1"}}
	c.Set("user_id", "admin-user")
	c.Set("user_roles", []string{"ADMIN"})
	h.ChangePasswordByID(c)
	if c.Writer.Status() != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", c.Writer.Status())
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/me/api-keys", "")
	c.Set("user_id", "keys-fail")
	h.GetApiKeys(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/me/api-keys", "")
	c.Set("user_id", "u1")
	h.GetApiKeys(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPost, "/api/v2/users/me/api-keys", "{")
	c.Set("user_id", "u1")
	h.CreateApiKey(c)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPost, "/api/v2/users/me/api-keys", `{"comment":"fail"}`)
	c.Set("user_id", "u1")
	h.CreateApiKey(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodPost, "/api/v2/users/me/api-keys", `{"comment":"ok"}`)
	c.Set("user_id", "u1")
	h.CreateApiKey(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodDelete, "/api/v2/users/me/api-keys/missing", "")
	c.Params = gin.Params{{Key: "keyId", Value: "missing"}}
	c.Set("user_id", "u1")
	h.DeleteApiKey(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodDelete, "/api/v2/users/me/api-keys/k1", "")
	c.Params = gin.Params{{Key: "keyId", Value: "k1"}}
	c.Set("user_id", "u1")
	h.DeleteApiKey(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodDelete, "/api/v2/users/me/api-keys/k1", "")
	c.Params = gin.Params{{Key: "keyId", Value: "k1"}}
	c.Set("user_id", "u1")
	h.DeleteApiKey(c)
	if c.Writer.Status() != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", c.Writer.Status())
	}
}

func TestUserHandler_AuthenticationActivityRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	now := time.Now()
	userSvc := &stubUserServiceForHandlerCoverage{
		findByIDFn: func(ctx context.Context, id string) (*model.KomgaUser, error) {
			if id == "missing" {
				return nil, model.ErrUserNotFound
			}
			return &model.KomgaUser{ID: id, Email: "ok@example.com"}, nil
		},
	}

	nilRepoHandler := NewUserHandler(userSvc, nil, nil, nil)
	c, w := newUserHandlerTestContext(http.MethodGet, "/api/v2/users/me/authentication-activity", "")
	c.Set("user_id", "u1")
	nilRepoHandler.GetMyAuthenticationActivity(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/authentication-activity", "")
	nilRepoHandler.GetAllAuthenticationActivity(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	repo := &stubAuthActivityRepoForCoverage{
		findByUserIDFn: func(ctx context.Context, userID string, page, size int) ([]*model.AuthenticationActivity, int64, error) {
			if userID == "err" {
				return nil, 0, errors.New("query failed")
			}
			return []*model.AuthenticationActivity{{Success: true, DateTime: now}}, 1, nil
		},
		findAllFn: func(ctx context.Context, page, size int) ([]*model.AuthenticationActivity, int64, error) {
			if page == 1 {
				return nil, 0, errors.New("query failed")
			}
			return []*model.AuthenticationActivity{{Success: true, DateTime: now}}, 1, nil
		},
		findLatestByUserID: func(ctx context.Context, userID string) (*model.AuthenticationActivity, error) {
			switch userID {
			case "repo-error":
				return nil, errors.New("repo failed")
			case "none":
				return nil, nil
			default:
				return &model.AuthenticationActivity{Success: true, DateTime: now, UserID: &userID}, nil
			}
		},
	}
	h := NewUserHandler(userSvc, nil, nil, repo)

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/me/authentication-activity", "")
	c.Set("user_id", "err")
	h.GetMyAuthenticationActivity(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/me/authentication-activity", "")
	c.Set("user_id", "u1")
	h.GetMyAuthenticationActivity(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/authentication-activity?page=1", "")
	h.GetAllAuthenticationActivity(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/authentication-activity", "")
	h.GetAllAuthenticationActivity(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/u2/authentication-activity/latest", "")
	c.Params = gin.Params{{Key: "id", Value: "u2"}}
	c.Set("user_id", "u1")
	c.Set("user_roles", []string{"USER"})
	h.GetLatestAuthenticationActivity(c)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/missing/authentication-activity/latest", "")
	c.Params = gin.Params{{Key: "id", Value: "missing"}}
	c.Set("user_id", "admin")
	c.Set("user_roles", []string{"ADMIN"})
	h.GetLatestAuthenticationActivity(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	noRepo := NewUserHandler(userSvc, nil, nil, nil)
	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/u1/authentication-activity/latest", "")
	c.Params = gin.Params{{Key: "id", Value: "u1"}}
	c.Set("user_id", "u1")
	c.Set("user_roles", []string{"USER"})
	noRepo.GetLatestAuthenticationActivity(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/repo-error/authentication-activity/latest", "")
	c.Params = gin.Params{{Key: "id", Value: "repo-error"}}
	c.Set("user_id", "repo-error")
	c.Set("user_roles", []string{"USER"})
	h.GetLatestAuthenticationActivity(c)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/none/authentication-activity/latest", "")
	c.Params = gin.Params{{Key: "id", Value: "none"}}
	c.Set("user_id", "none")
	c.Set("user_roles", []string{"USER"})
	h.GetLatestAuthenticationActivity(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	c, w = newUserHandlerTestContext(http.MethodGet, "/api/v2/users/u1/authentication-activity/latest", "")
	c.Params = gin.Params{{Key: "id", Value: "u1"}}
	c.Set("user_id", "u1")
	c.Set("user_roles", []string{"USER"})
	h.GetLatestAuthenticationActivity(c)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
}
