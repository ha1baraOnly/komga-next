package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Mock mocks
type MockUserService struct {
	mock.Mock
}

func (m *MockUserService) Create(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
	args := m.Called(ctx, email, password, roles)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.KomgaUser), args.Error(1)
}

// Add other MockUserService methods as needed...
func (m *MockUserService) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.KomgaUser), args.Error(1)
}

// ... implement other methods if needed, or use a partial mock ...
// For this test we only need FindByID.
func (m *MockUserService) Update(ctx context.Context, user *model.KomgaUser) error { return nil }
func (m *MockUserService) Delete(ctx context.Context, id string) error             { return nil }
func (m *MockUserService) FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error) {
	return nil, nil
}
func (m *MockUserService) FindAll(ctx context.Context) ([]*model.KomgaUser, error) { return nil, nil }
func (m *MockUserService) Authenticate(ctx context.Context, email, password string) (*model.KomgaUser, error) {
	return nil, nil
}
func (m *MockUserService) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	return nil
}
func (m *MockUserService) SetPassword(ctx context.Context, userID, newPassword string) error {
	return nil
}
func (m *MockUserService) Count(ctx context.Context) (int64, error) { return 0, nil }
func (m *MockUserService) CreateApiKey(ctx context.Context, userID, comment string) (*model.ApiKey, error) {
	return nil, nil
}
func (m *MockUserService) DeleteApiKey(ctx context.Context, apiKeyID string) error { return nil }
func (m *MockUserService) GetApiKeys(ctx context.Context, userID string) ([]*model.ApiKey, error) {
	return nil, nil
}
func (m *MockUserService) AuthenticateByApiKey(ctx context.Context, apiKey string) (*model.KomgaUser, error) {
	return nil, nil
}

type MockAuthActivityRepo struct {
	mock.Mock
}

func (m *MockAuthActivityRepo) Create(ctx context.Context, activity *model.AuthenticationActivity) error {
	args := m.Called(ctx, activity)
	return args.Error(0)
}
func (m *MockAuthActivityRepo) FindByUserID(ctx context.Context, userID string, page, size int) ([]*model.AuthenticationActivity, int64, error) {
	return nil, 0, nil
}
func (m *MockAuthActivityRepo) FindRecent(ctx context.Context, limit int) ([]*model.AuthenticationActivity, error) {
	return nil, nil
}
func (m *MockAuthActivityRepo) FindLatestByUserID(ctx context.Context, userID string) (*model.AuthenticationActivity, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.AuthenticationActivity), args.Error(1)
}
func (m *MockAuthActivityRepo) FindAll(ctx context.Context, page, size int) ([]*model.AuthenticationActivity, int64, error) {
	return nil, 0, nil
}
func (m *MockAuthActivityRepo) DeleteOlderThan(ctx context.Context, days int) (int64, error) {
	return 0, nil
}

func TestGetLatestAuthenticationActivity(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("Success", func(t *testing.T) {
		mockUserService := new(MockUserService)
		mockRepo := new(MockAuthActivityRepo)

		userID := "user1"
		mockUserService.On("FindByID", mock.Anything, userID).Return(&model.KomgaUser{ID: userID}, nil)

		now := time.Now()
		activity := &model.AuthenticationActivity{
			ID:       "act1",
			UserID:   &userID,
			DateTime: now,
			Success:  true,
		}
		mockRepo.On("FindLatestByUserID", mock.Anything, userID).Return(activity, nil)

		h := NewUserHandler(mockUserService, nil, nil, mockRepo)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		c.Request, _ = http.NewRequest("GET", "/api/v2/users/"+userID+"/authentication-activity/latest", nil)
		c.Params = gin.Params{{Key: "id", Value: userID}}
		c.Set("user_id", userID) // Simulate logged in as same user
		c.Set("user_roles", []string{"USER"})

		h.GetLatestAuthenticationActivity(c)

		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("Panic Reproduction?", func(t *testing.T) {
		mockUserService := new(MockUserService)
		mockRepo := new(MockAuthActivityRepo)

		userID := "user2"
		mockUserService.On("FindByID", mock.Anything, userID).Return(&model.KomgaUser{ID: userID}, nil)

		// TEST CASE: What if FindLatestByUserID returns a nil activity but NO error?
		// The repo implementation seems to do this if sql.ErrNoRows happens?
		// Wait, repo returns (nil, nil) if error.
		// If it returns (nil, nil), handler handles it:
		// if activity == nil { ... 404 }

		// TEST CASE: What if it returns a struct with nil pointers?
		mockRepo.On("FindLatestByUserID", mock.Anything, userID).Return(&model.AuthenticationActivity{
			UserID: nil, // Should be fine as DTO handles *string
		}, nil)

		h := NewUserHandler(mockUserService, nil, nil, mockRepo)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		c.Request, _ = http.NewRequest("GET", "/api/v2/users/"+userID+"/authentication-activity/latest", nil)
		c.Params = gin.Params{{Key: "id", Value: userID}}
		c.Set("user_id", userID)
		c.Set("user_roles", []string{"USER"})

		// We need recovery middleware to catch panic if any
		defer func() {
			if r := recover(); r != nil {
				t.Logf("Recovered panic: %v", r)
				w.Code = 500
			}
		}()

		h.GetLatestAuthenticationActivity(c)

		assert.Equal(t, http.StatusOK, w.Code)
	})
}
