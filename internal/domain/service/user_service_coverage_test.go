package service

import (
	"context"
	"errors"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestUserService_Create(t *testing.T) {
	t.Run("returns conflict when email already exists", func(t *testing.T) {
		userRepo := new(MockUserRepository)
		apiKeyRepo := new(MockApiKeyRepository)
		svc := NewUserService(userRepo, apiKeyRepo)

		userRepo.On("ExistsByEmail", mock.Anything, "existing@example.com").Return(true, nil).Once()

		user, err := svc.Create(context.Background(), "existing@example.com", "Password123", []model.UserRole{model.UserRoleAdmin})
		require.Error(t, err)
		assert.ErrorIs(t, err, model.ErrUserEmailExists)
		assert.Nil(t, user)
		userRepo.AssertExpectations(t)
	})

	t.Run("creates user with hashed password", func(t *testing.T) {
		userRepo := new(MockUserRepository)
		apiKeyRepo := new(MockApiKeyRepository)
		svc := NewUserService(userRepo, apiKeyRepo)

		userRepo.On("ExistsByEmail", mock.Anything, "new@example.com").Return(false, nil).Once()
		userRepo.On("Upsert", mock.Anything, mock.MatchedBy(func(u *model.KomgaUser) bool {
			return u.Email == "new@example.com" &&
				u.Password != "Password123" &&
				len(u.Roles) == 1 &&
				u.Roles[0] == model.UserRoleAdmin
		})).Return(nil).Once()

		user, err := svc.Create(context.Background(), "new@example.com", "Password123", []model.UserRole{model.UserRoleAdmin})
		require.NoError(t, err)
		require.NotNil(t, user)
		assert.NotEqual(t, "Password123", user.Password)
		assert.Equal(t, "new@example.com", user.Email)
		userRepo.AssertExpectations(t)
	})
}

func TestUserService_UpdateDeleteFindersAndCount(t *testing.T) {
	userRepo := new(MockUserRepository)
	apiKeyRepo := new(MockApiKeyRepository)
	svc := NewUserService(userRepo, apiKeyRepo)
	ctx := context.Background()

	t.Run("update validates user payload", func(t *testing.T) {
		err := svc.Update(ctx, &model.KomgaUser{ID: "u1"})
		require.Error(t, err)
		assert.ErrorIs(t, err, model.ErrUserEmailRequired)
	})

	t.Run("update keeps existing password", func(t *testing.T) {
		existing := &model.KomgaUser{ID: "u1", Email: "old@example.com", Password: "stored-hash"}
		userRepo.On("FindByID", mock.Anything, "u1").Return(existing, nil).Once()
		userRepo.On("Upsert", mock.Anything, mock.MatchedBy(func(u *model.KomgaUser) bool {
			return u.ID == "u1" && u.Email == "new@example.com" && u.Password == "stored-hash"
		})).Return(nil).Once()

		err := svc.Update(ctx, &model.KomgaUser{ID: "u1", Email: "new@example.com"})
		require.NoError(t, err)
		userRepo.AssertExpectations(t)
	})

	t.Run("delete finders and count pass through repositories", func(t *testing.T) {
		expected := &model.KomgaUser{ID: "u2", Email: "u2@example.com"}
		userRepo.On("Delete", mock.Anything, "u2").Return(nil).Once()
		userRepo.On("FindByID", mock.Anything, "u2").Return(expected, nil).Once()
		userRepo.On("FindByEmail", mock.Anything, "u2@example.com").Return(expected, nil).Once()
		userRepo.On("FindAll", mock.Anything).Return([]*model.KomgaUser{expected}, nil).Once()
		userRepo.On("Count", mock.Anything).Return(int64(1), nil).Once()

		require.NoError(t, svc.Delete(ctx, "u2"))
		userByID, err := svc.FindByID(ctx, "u2")
		require.NoError(t, err)
		assert.Equal(t, expected, userByID)

		userByEmail, err := svc.FindByEmail(ctx, "u2@example.com")
		require.NoError(t, err)
		assert.Equal(t, expected, userByEmail)

		allUsers, err := svc.FindAll(ctx)
		require.NoError(t, err)
		assert.Len(t, allUsers, 1)

		count, err := svc.Count(ctx)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		userRepo.AssertExpectations(t)
	})
}

func TestUserService_AuthenticateAndPasswordFlows(t *testing.T) {
	userRepo := new(MockUserRepository)
	apiKeyRepo := new(MockApiKeyRepository)
	svc := NewUserService(userRepo, apiKeyRepo)
	ctx := context.Background()
	encoder := security.NewBcryptPasswordEncoder()

	correctHash, err := encoder.Encode("old-password")
	require.NoError(t, err)

	t.Run("authenticate fails as invalid password on repository error", func(t *testing.T) {
		userRepo.On("FindByEmail", mock.Anything, "missing@example.com").Return(nil, errors.New("db down")).Once()

		user, authErr := svc.Authenticate(ctx, "missing@example.com", "whatever")
		require.Error(t, authErr)
		assert.ErrorIs(t, authErr, model.ErrInvalidPassword)
		assert.Nil(t, user)
	})

	t.Run("authenticate fails as invalid password on mismatch", func(t *testing.T) {
		userRepo.On("FindByEmail", mock.Anything, "reader@example.com").Return(&model.KomgaUser{
			ID:       "u3",
			Email:    "reader@example.com",
			Password: correctHash,
		}, nil).Once()

		user, authErr := svc.Authenticate(ctx, "reader@example.com", "wrong-password")
		require.Error(t, authErr)
		assert.ErrorIs(t, authErr, model.ErrInvalidPassword)
		assert.Nil(t, user)
	})

	t.Run("authenticate succeeds with matching password", func(t *testing.T) {
		expected := &model.KomgaUser{ID: "u4", Email: "ok@example.com", Password: correctHash}
		userRepo.On("FindByEmail", mock.Anything, "ok@example.com").Return(expected, nil).Once()

		user, authErr := svc.Authenticate(ctx, "ok@example.com", "old-password")
		require.NoError(t, authErr)
		assert.Equal(t, expected, user)
	})

	t.Run("change password validates old password then persists new hash", func(t *testing.T) {
		userRepo.On("FindByID", mock.Anything, "u5").Return(&model.KomgaUser{
			ID:       "u5",
			Email:    "u5@example.com",
			Password: correctHash,
		}, nil).Once()

		userRepo.On("Upsert", mock.Anything, mock.MatchedBy(func(u *model.KomgaUser) bool {
			return u.ID == "u5" && encoder.Matches("new-password", u.Password)
		})).Return(nil).Once()

		require.NoError(t, svc.ChangePassword(ctx, "u5", "old-password", "new-password"))
	})

	t.Run("change password rejects invalid old password", func(t *testing.T) {
		userRepo.On("FindByID", mock.Anything, "u6").Return(&model.KomgaUser{
			ID:       "u6",
			Email:    "u6@example.com",
			Password: correctHash,
		}, nil).Once()

		err := svc.ChangePassword(ctx, "u6", "bad-old", "new-password")
		require.Error(t, err)
		assert.ErrorIs(t, err, model.ErrInvalidPassword)
	})

	t.Run("set password updates hash directly", func(t *testing.T) {
		userRepo.On("FindByID", mock.Anything, "u7").Return(&model.KomgaUser{
			ID:       "u7",
			Email:    "u7@example.com",
			Password: correctHash,
		}, nil).Once()
		userRepo.On("Upsert", mock.Anything, mock.MatchedBy(func(u *model.KomgaUser) bool {
			return u.ID == "u7" && encoder.Matches("admin-reset", u.Password)
		})).Return(nil).Once()

		require.NoError(t, svc.SetPassword(ctx, "u7", "admin-reset"))

		userRepo.On("FindByID", mock.Anything, "u8").Return(&model.KomgaUser{ID: "u8", AuthVersion: 4, Password: correctHash}, nil).Once()
		userRepo.On("Upsert", mock.Anything, mock.MatchedBy(func(u *model.KomgaUser) bool {
			return u.AuthVersion == 5 && encoder.Matches("admin-reset", u.Password)
		})).Return(nil).Once()
		require.NoError(t, svc.(*UserServiceImpl).SetPasswordAndInvalidateSessions(ctx, "u8", "admin-reset"))
	})

	userRepo.AssertExpectations(t)
}

func TestUserService_ApiKeyFlows(t *testing.T) {
	userRepo := new(MockUserRepository)
	apiKeyRepo := new(MockApiKeyRepository)
	svc := NewUserService(userRepo, apiKeyRepo)
	ctx := context.Background()

	t.Run("create get delete api keys delegate to repository", func(t *testing.T) {
		apiKeyRepo.On("Create", mock.Anything, mock.MatchedBy(func(k *model.ApiKey) bool {
			return k.UserID == "u1" && k.Key != "" && k.ID != "" && k.Comment == "my-key"
		})).Return(nil).Once()
		apiKeyRepo.On("FindByUserID", mock.Anything, "u1").Return([]*model.ApiKey{{ID: "k1", UserID: "u1"}}, nil).Once()
		apiKeyRepo.On("Delete", mock.Anything, "k1").Return(nil).Once()

		created, err := svc.CreateApiKey(ctx, "u1", "my-key")
		require.NoError(t, err)
		require.NotNil(t, created)
		assert.Equal(t, "u1", created.UserID)

		keys, err := svc.GetApiKeys(ctx, "u1")
		require.NoError(t, err)
		assert.Len(t, keys, 1)

		require.NoError(t, svc.DeleteApiKey(ctx, "k1"))
	})

	t.Run("authenticate by api key handles error nil and success paths", func(t *testing.T) {
		apiKeyRepo.On("FindByKey", mock.Anything, "repo-error").Return(nil, errors.New("lookup failed")).Once()
		user, err := svc.AuthenticateByApiKey(ctx, "repo-error")
		require.Error(t, err)
		assert.Nil(t, user)

		apiKeyRepo.On("FindByKey", mock.Anything, "missing").Return(nil, nil).Once()
		user, err = svc.AuthenticateByApiKey(ctx, "missing")
		require.Error(t, err)
		assert.ErrorIs(t, err, model.ErrInvalidApiKey)
		assert.Nil(t, user)

		apiKeyRepo.On("FindByKey", mock.Anything, "ok").Return(&model.ApiKey{UserID: "u2", Key: "ok"}, nil).Once()
		userRepo.On("FindByID", mock.Anything, "u2").Return(&model.KomgaUser{ID: "u2", Email: "u2@example.com"}, nil).Once()
		user, err = svc.AuthenticateByApiKey(ctx, "ok")
		require.NoError(t, err)
		require.NotNil(t, user)
		assert.Equal(t, "u2", user.ID)
	})

	apiKeyRepo.AssertExpectations(t)
	userRepo.AssertExpectations(t)
}
