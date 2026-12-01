package service

import (
	"context"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockApiKeyRepository
type MockApiKeyRepository struct {
	mock.Mock
}

func (m *MockApiKeyRepository) Create(ctx context.Context, apiKey *model.ApiKey) error {
	return m.Called(ctx, apiKey).Error(0)
}

func (m *MockApiKeyRepository) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockApiKeyRepository) FindByID(ctx context.Context, id string) (*model.ApiKey, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ApiKey), args.Error(1)
}

func (m *MockApiKeyRepository) FindByUserID(ctx context.Context, userID string) ([]*model.ApiKey, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.ApiKey), args.Error(1)
}

func (m *MockApiKeyRepository) FindByKey(ctx context.Context, key string) (*model.ApiKey, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ApiKey), args.Error(1)
}

// MockUserRepository
type MockUserRepository struct {
	mock.Mock
}

func (m *MockUserRepository) Upsert(ctx context.Context, user *model.KomgaUser) error {
	return m.Called(ctx, user).Error(0)
}

func (m *MockUserRepository) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockUserRepository) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.KomgaUser), args.Error(1)
}

func (m *MockUserRepository) FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error) {
	args := m.Called(ctx, email)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.KomgaUser), args.Error(1)
}

func (m *MockUserRepository) FindAll(ctx context.Context) ([]*model.KomgaUser, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.KomgaUser), args.Error(1)
}

func (m *MockUserRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	args := m.Called(ctx, email)
	return args.Bool(0), args.Error(1)
}

func (m *MockUserRepository) Count(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func TestUserService_AuthenticateByApiKey_PanicFix(t *testing.T) {
	// Setup
	mockApiKeyRepo := new(MockApiKeyRepository)
	mockUserRepo := new(MockUserRepository)
	userService := NewUserService(mockUserRepo, mockApiKeyRepo)

	// Test Case: FindByKey returns nil (not found), nil (no error)
	// Expectation: Should NOT panic, return ErrInvalidApiKey
	mockApiKeyRepo.On("FindByKey", mock.Anything, "invalid-key").Return(nil, nil)

	user, err := userService.AuthenticateByApiKey(context.Background(), "invalid-key")

	assert.Error(t, err)
	assert.Nil(t, user)
	assert.Equal(t, model.ErrInvalidApiKey, err)

	// Verify mock was called
	mockApiKeyRepo.AssertExpectations(t)
}

func TestUserService_AuthenticateByApiKey_Success(t *testing.T) {
	// Setup
	mockApiKeyRepo := new(MockApiKeyRepository)
	mockUserRepo := new(MockUserRepository)
	userService := NewUserService(mockUserRepo, mockApiKeyRepo)

	apiKey := &model.ApiKey{UserID: "user123", Key: "valid-key"}
	expectedUser := &model.KomgaUser{ID: "user123", Email: "test@example.com"}

	mockApiKeyRepo.On("FindByKey", mock.Anything, "valid-key").Return(apiKey, nil)
	mockUserRepo.On("FindByID", mock.Anything, "user123").Return(expectedUser, nil)

	user, err := userService.AuthenticateByApiKey(context.Background(), "valid-key")

	assert.NoError(t, err)
	assert.Equal(t, expectedUser, user)

	mockApiKeyRepo.AssertExpectations(t)
	mockUserRepo.AssertExpectations(t)
}
