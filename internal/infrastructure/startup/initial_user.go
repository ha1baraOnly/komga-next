package startup

import (
	"context"
	"log"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
)

// InitialUserController 初始用户控制器
// 在首次启动时创建管理员用户
type InitialUserController struct {
	userRepo        repository.UserRepository
	passwordEncoder security.PasswordEncoder
}

// NewInitialUserController 创建初始用户控制器
func NewInitialUserController(
	userRepo repository.UserRepository,
	passwordEncoder security.PasswordEncoder,
) *InitialUserController {
	return &InitialUserController{
		userRepo:        userRepo,
		passwordEncoder: passwordEncoder,
	}
}

// EnsureInitialUser 确保初始管理员用户存在
func (c *InitialUserController) EnsureInitialUser(ctx context.Context) error {
	// 检查是否已有用户
	users, err := c.userRepo.FindAll(ctx)
	if err != nil {
		return err
	}

	if len(users) > 0 {
		log.Println("Users already exist, skipping initial user creation")
		return nil
	}

	// 创建初始管理员用户
	return c.createInitialAdmin(ctx)
}

// createInitialAdmin 创建初始管理员
func (c *InitialUserController) createInitialAdmin(ctx context.Context) error {
	// 生成默认密码
	defaultPassword := "admin123"
	hashedPassword, err := c.passwordEncoder.Encode(defaultPassword)
	if err != nil {
		return err
	}

	admin := &model.KomgaUser{
		Email:    "admin@komga.local",
		Password: hashedPassword,
		Roles:    []model.UserRole{model.UserRoleAdmin, model.UserRoleFileDownload, model.UserRolePageStreaming, model.UserRoleKoboSync, model.UserRoleKoreaderSync},
	}

	if err := c.userRepo.Upsert(ctx, admin); err != nil {
		return err
	}

	log.Printf("Created initial admin user: %s (password: %s)", admin.Email, defaultPassword)
	log.Println("IMPORTANT: Please change the default password after first login!")

	return nil
}

// IsClaimed 检查系统是否已被声明（是否有管理员用户）
func (c *InitialUserController) IsClaimed(ctx context.Context) (bool, error) {
	users, err := c.userRepo.FindAll(ctx)
	if err != nil {
		return false, err
	}
	return len(users) > 0, nil
}

// ClaimAdmin 声明管理员（首次设置）
func (c *InitialUserController) ClaimAdmin(ctx context.Context, email, password string) (*model.KomgaUser, error) {
	// 检查是否已有用户
	claimed, err := c.IsClaimed(ctx)
	if err != nil {
		return nil, err
	}
	if claimed {
		return nil, model.ErrUserEmailExists
	}

	// 创建管理员
	hashedPassword, err := c.passwordEncoder.Encode(password)
	if err != nil {
		return nil, err
	}

	admin := &model.KomgaUser{
		Email:    email,
		Password: hashedPassword,
		Roles:    []model.UserRole{model.UserRoleAdmin, model.UserRoleFileDownload, model.UserRolePageStreaming, model.UserRoleKoboSync, model.UserRoleKoreaderSync},
	}

	if err := c.userRepo.Upsert(ctx, admin); err != nil {
		return nil, err
	}

	log.Printf("Admin user claimed: %s", admin.Email)
	return admin, nil
}
