package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
)

// UserService 用户服务接口
type UserService interface {
	// Create 创建用户
	Create(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error)

	// Update 更新用户
	Update(ctx context.Context, user *model.KomgaUser) error

	// Delete 删除用户
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找用户
	FindByID(ctx context.Context, id string) (*model.KomgaUser, error)

	// FindByEmail 根据邮箱查找用户
	FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error)

	// FindAll 查找所有用户
	FindAll(ctx context.Context) ([]*model.KomgaUser, error)

	// Authenticate 验证用户
	Authenticate(ctx context.Context, email, password string) (*model.KomgaUser, error)

	// ChangePassword 修改密码
	ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error

	// SetPassword 设置密码（管理员用，不需要旧密码）
	SetPassword(ctx context.Context, userID, newPassword string) error

	// Count 统计用户数量
	Count(ctx context.Context) (int64, error)

	// API Key 相关方法
	CreateApiKey(ctx context.Context, userID, comment string) (*model.ApiKey, error)
	DeleteApiKey(ctx context.Context, apiKeyID string) error
	GetApiKeys(ctx context.Context, userID string) ([]*model.ApiKey, error)
	AuthenticateByApiKey(ctx context.Context, apiKey string) (*model.KomgaUser, error)
}

// UserServiceImpl 用户服务实现
type UserServiceImpl struct {
	userRepo        repository.UserRepository
	apiKeyRepo      repository.ApiKeyRepository
	passwordEncoder *security.BcryptPasswordEncoder
}

// NewUserService 创建用户服务实例
func NewUserService(userRepo repository.UserRepository, apiKeyRepo repository.ApiKeyRepository) UserService {
	return &UserServiceImpl{
		userRepo:        userRepo,
		apiKeyRepo:      apiKeyRepo,
		passwordEncoder: security.NewBcryptPasswordEncoder(),
	}
}

func (s *UserServiceImpl) CreateApiKey(ctx context.Context, userID, comment string) (*model.ApiKey, error) {
	key, err := security.GenerateApiKey()
	if err != nil {
		return nil, err
	}

	now := time.Now()
	apiKey := &model.ApiKey{
		ID:               uuid.New().String(),
		UserID:           userID,
		Key:              key,
		Comment:          comment,
		CreatedAt:        now,
		LastModifiedDate: now,
	}

	if err := s.apiKeyRepo.Create(ctx, apiKey); err != nil {
		return nil, err
	}

	return apiKey, nil
}

func (s *UserServiceImpl) DeleteApiKey(ctx context.Context, apiKeyID string) error {
	return s.apiKeyRepo.Delete(ctx, apiKeyID)
}

func (s *UserServiceImpl) GetApiKeys(ctx context.Context, userID string) ([]*model.ApiKey, error) {
	return s.apiKeyRepo.FindByUserID(ctx, userID)
}

func (s *UserServiceImpl) Create(ctx context.Context, email, password string, roles []model.UserRole) (*model.KomgaUser, error) {
	// 检查邮箱是否已存在
	exists, err := s.userRepo.ExistsByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, model.ErrUserEmailExists
	}

	// 加密密码
	hashedPassword, err := s.passwordEncoder.Encode(password)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	user := &model.KomgaUser{
		ID:               uuid.New().String(),
		Email:            email,
		Password:         hashedPassword,
		Roles:            roles,
		LabelsAllow:      model.StringSlice{},
		LabelsExclude:    model.StringSlice{},
		SharedLibraryIDs: model.StringSlice{},
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	if err := s.userRepo.Upsert(ctx, user); err != nil {
		return nil, err
	}

	return user, nil
}

func (s *UserServiceImpl) Update(ctx context.Context, user *model.KomgaUser) error {
	if err := user.Validate(); err != nil {
		return err
	}

	existing, err := s.userRepo.FindByID(ctx, user.ID)
	if err != nil {
		return err
	}

	// 保留密码与认证版本，普通资料更新不得复活已撤销的旧 token。
	user.Password = existing.Password
	user.AuthVersion = existing.AuthVersion

	return s.userRepo.Upsert(ctx, user)
}

func (s *UserServiceImpl) Delete(ctx context.Context, id string) error {
	return s.userRepo.Delete(ctx, id)
}

// GetAuthVersion reads the small persisted JWT revocation counter.
func (s *UserServiceImpl) GetAuthVersion(ctx context.Context, id string) (int, error) {
	if repo, ok := s.userRepo.(interface {
		FindAuthVersion(context.Context, string) (int, error)
	}); ok {
		return repo.FindAuthVersion(ctx, id)
	}
	user, err := s.userRepo.FindByID(ctx, id)
	if err != nil {
		return 0, err
	}
	return user.AuthVersion, nil
}

func (s *UserServiceImpl) hydrateAuthVersion(ctx context.Context, user *model.KomgaUser) error {
	if user == nil {
		return nil
	}
	if repo, ok := s.userRepo.(interface {
		FindAuthVersion(context.Context, string) (int, error)
	}); ok {
		version, err := repo.FindAuthVersion(ctx, user.ID)
		if err != nil {
			return err
		}
		user.AuthVersion = version
	}
	return nil
}

func (s *UserServiceImpl) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	user, err := s.userRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.hydrateAuthVersion(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

func (s *UserServiceImpl) FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error) {
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if err := s.hydrateAuthVersion(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

func (s *UserServiceImpl) FindAll(ctx context.Context) ([]*model.KomgaUser, error) {
	return s.userRepo.FindAll(ctx)
}

func (s *UserServiceImpl) Authenticate(ctx context.Context, email, password string) (*model.KomgaUser, error) {
	user, err := s.FindByEmail(ctx, email)
	if err != nil {
		return nil, model.ErrInvalidPassword
	}

	if !s.passwordEncoder.Matches(password, user.Password) {
		return nil, model.ErrInvalidPassword
	}

	return user, nil
}

func (s *UserServiceImpl) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	// 验证旧密码
	if !s.passwordEncoder.Matches(oldPassword, user.Password) {
		return model.ErrInvalidPassword
	}

	// 加密新密码
	hashedPassword, err := s.passwordEncoder.Encode(newPassword)
	if err != nil {
		return err
	}

	user.Password = hashedPassword
	return s.userRepo.Upsert(ctx, user)
}

func (s *UserServiceImpl) Count(ctx context.Context) (int64, error) {
	return s.userRepo.Count(ctx)
}

func (s *UserServiceImpl) SetPassword(ctx context.Context, userID, newPassword string) error {
	return s.setPassword(ctx, userID, newPassword, false)
}

// SetPasswordAndInvalidateSessions resets a password and increments the persisted auth version.
func (s *UserServiceImpl) SetPasswordAndInvalidateSessions(ctx context.Context, userID, newPassword string) error {
	return s.setPassword(ctx, userID, newPassword, true)
}

func (s *UserServiceImpl) setPassword(ctx context.Context, userID, newPassword string, invalidateSessions bool) error {
	hashedPassword, err := s.passwordEncoder.Encode(newPassword)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if invalidateSessions {
		if repo, ok := s.userRepo.(interface {
			UpdatePasswordAndIncrementAuthVersion(context.Context, string, string, time.Time) error
		}); ok {
			return repo.UpdatePasswordAndIncrementAuthVersion(ctx, userID, hashedPassword, now)
		}
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	user.Password = hashedPassword
	if invalidateSessions {
		user.AuthVersion++
	}
	user.UpdatedAt = now
	return s.userRepo.Upsert(ctx, user)
}

func (s *UserServiceImpl) AuthenticateByApiKey(ctx context.Context, key string) (*model.KomgaUser, error) {
	apiKey, err := s.apiKeyRepo.FindByKey(ctx, key)
	if err != nil {
		return nil, err
	}
	if apiKey == nil {
		return nil, model.ErrInvalidApiKey
	}

	return s.userRepo.FindByID(ctx, apiKey.UserID)
}
