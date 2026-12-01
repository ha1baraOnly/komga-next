package handler

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security/session"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// UserHandler 用户处理器
type UserHandler struct {
	userService      service.UserService
	jwtService       *security.JWTService
	sessionConfig    *session.Config
	authActivityRepo repository.AuthenticationActivityRepository
}

// NewUserHandler 创建用户处理器
func NewUserHandler(userService service.UserService, jwtService *security.JWTService, sessionConfig *session.Config, authActivityRepo repository.AuthenticationActivityRepository) *UserHandler {
	if sessionConfig == nil {
		sessionConfig = session.NewDefaultConfig()
	}
	return &UserHandler{
		userService:      userService,
		jwtService:       jwtService,
		sessionConfig:    sessionConfig,
		authActivityRepo: authActivityRepo,
	}
}

// RegisterRoutes 注册路由 (v1 兼容)
func (h *UserHandler) RegisterRoutes(r *gin.RouterGroup, publicGroup *gin.RouterGroup) {
	// 公开路由
	publicGroup.POST("/login", h.Login)

	// 需要认证的路由 - v1 (保持兼容)
	users := r.Group("/users")
	{
		users.GET("", middleware.RequireRole("ADMIN"), h.GetAll)
		users.GET("/me", h.GetMe)
		users.GET("/:id", middleware.RequireRole("ADMIN"), h.GetByID)
		users.POST("", middleware.RequireRole("ADMIN"), h.Create)
		users.DELETE("/:id", middleware.RequireRole("ADMIN"), h.Delete)
		users.PATCH("/me/password", h.ChangePassword)
	}
}

// RegisterRoutesV2 注册 v2 API 路由
func (h *UserHandler) RegisterRoutesV2(r *gin.RouterGroup) {
	users := r.Group("/users")
	{
		users.GET("", middleware.RequireRole("ADMIN"), h.GetAll)
		users.POST("", middleware.RequireRole("ADMIN"), h.Create)
		users.GET("/me", h.GetMe)
		users.PATCH("/me", h.UpdateMe)
		users.PATCH("/me/password", h.ChangePassword)
		users.GET("/me/api-keys", h.GetApiKeys)
		users.POST("/me/api-keys", h.CreateApiKey)
		users.DELETE("/me/api-keys/:keyId", h.DeleteApiKey)
		users.GET("/me/authentication-activity", h.GetMyAuthenticationActivity)
		users.GET("/authentication-activity", middleware.RequireRole("ADMIN"), h.GetAllAuthenticationActivity)
		users.GET("/:id", middleware.RequireRole("ADMIN"), h.GetByID)
		users.PATCH("/:id", middleware.RequireRole("ADMIN"), h.UpdateByID)
		users.DELETE("/:id", middleware.RequireRole("ADMIN"), h.Delete)
		users.PATCH("/:id/password", h.ChangePasswordByID)
		users.GET("/:id/authentication-activity/latest", h.GetLatestAuthenticationActivity)
	}
}

// Login 用户登录
// @Summary 用户登录
// @Tags Auth
// @Accept json
// @Produce json
// @Param body body dto.LoginRequest true "Login data"
// @Success 200 {object} dto.LoginResponse
// @Router /api/v1/login [post]
func (h *UserHandler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 获取客户端信息
	ip := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")
	source := "WEB"

	log.Printf("Login attempt: email=%s, ip=%s, authActivityRepo=%v", req.Email, ip, h.authActivityRepo != nil)

	user, err := h.userService.Authenticate(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		// 记录失败的认证活动
		if h.authActivityRepo != nil {
			errMsg := "Invalid email or password"
			activity := &model.AuthenticationActivity{
				Email:     &req.Email,
				IP:        &ip,
				UserAgent: &userAgent,
				Success:   false,
				Source:    &source,
				Error:     &errMsg,
			}
			_ = h.authActivityRepo.Create(c.Request.Context(), activity)
		}
		middleware.AbortWithError(c, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	// 记录成功的认证活动
	if h.authActivityRepo != nil {
		activity := &model.AuthenticationActivity{
			UserID:    &user.ID,
			Email:     &user.Email,
			IP:        &ip,
			UserAgent: &userAgent,
			Success:   true,
			Source:    &source,
		}
		if err := h.authActivityRepo.Create(c.Request.Context(), activity); err != nil {
			log.Printf("Failed to create authentication activity: %v", err)
		}
	}

	// 转换角色
	roles := make([]string, len(user.Roles))
	for i, role := range user.Roles {
		roles[i] = string(role)
	}

	// 生成 JWT
	token, err := h.jwtService.GenerateTokenWithVersion(user.ID, user.Email, roles, user.AuthVersion)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to generate token")
		return
	}

	// 设置 Token 到 Cookie
	c.SetSameSite(h.sessionConfig.SameSite)
	c.SetCookie(
		h.sessionConfig.CookieName,
		token,
		int(h.sessionConfig.MaxAge.Seconds()),
		h.sessionConfig.Path,
		h.sessionConfig.Domain,
		h.sessionConfig.Secure,
		h.sessionConfig.HttpOnly,
	)

	c.JSON(http.StatusOK, dto.LoginResponse{
		Token:     token,
		User:      dto.ToUserDTO(user),
		ExpiresIn: int64(time.Hour.Seconds()),
	})
}

// GetMe 获取当前用户信息
// @Summary 获取当前用户信息
// @Tags Users
// @Produce json
// @Success 200 {object} dto.UserDTO
// @Router /api/v2/users/me [get]
func (h *UserHandler) GetMe(c *gin.Context) {
	userID := middleware.GetUserID(c)

	user, err := h.userService.FindByID(c.Request.Context(), userID)
	if err != nil {
		middleware.AbortWithError(c, http.StatusNotFound, "User not found")
		return
	}

	c.JSON(http.StatusOK, dto.ToUserDTO(user))
}

// UpdateMe 更新当前用户信息
// @Summary 更新当前用户信息
// @Tags Users
// @Accept json
// @Produce json
// @Param body body dto.UpdateUserRequest true "User data"
// @Success 200 {object} dto.UserDTO
// @Router /api/v2/users/me [patch]
func (h *UserHandler) UpdateMe(c *gin.Context) {
	userID := middleware.GetUserID(c)

	var req dto.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	user, err := h.userService.FindByID(c.Request.Context(), userID)
	if err != nil {
		middleware.AbortWithError(c, http.StatusNotFound, "User not found")
		return
	}

	// 应用更新（普通用户只能更新部分字段）
	if req.LabelsAllow != nil {
		user.LabelsAllow = req.LabelsAllow
	}
	if req.LabelsExclude != nil {
		user.LabelsExclude = req.LabelsExclude
	}
	if req.AgeRestriction != nil {
		user.AgeRestriction = req.AgeRestriction
	}

	if err := h.userService.Update(c.Request.Context(), user); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToUserDTO(user))
}

// GetAll 获取所有用户
// @Summary 获取所有用户
// @Tags Users
// @Produce json
// @Success 200 {array} dto.UserDTO
// @Router /api/v2/users [get]
func (h *UserHandler) GetAll(c *gin.Context) {
	users, err := h.userService.FindAll(c.Request.Context())
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToUserDTOList(users))
}

// GetByID 根据 ID 获取用户
// @Summary 根据 ID 获取用户
// @Tags Users
// @Produce json
// @Param id path string true "User ID"
// @Success 200 {object} dto.UserDTO
// @Router /api/v2/users/{id} [get]
func (h *UserHandler) GetByID(c *gin.Context) {
	id := c.Param("id")

	user, err := h.userService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrUserNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "User not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToUserDTO(user))
}

// UpdateByID 更新指定用户信息
// @Summary 更新指定用户信息
// @Tags Users
// @Accept json
// @Produce json
// @Param id path string true "User ID"
// @Param body body dto.UpdateUserRequest true "User data"
// @Success 200 {object} dto.UserDTO
// @Router /api/v2/users/{id} [patch]
func (h *UserHandler) UpdateByID(c *gin.Context) {
	id := c.Param("id")

	// 对齐上游：管理员不能通过该端点修改自己（防止自我降权/锁死），本人可更新字段走 /me
	if middleware.GetUserID(c) == id {
		middleware.AbortWithError(c, http.StatusForbidden, "Cannot update yourself through this endpoint")
		return
	}

	var req dto.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	user, err := h.userService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrUserNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "User not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 应用更新（管理员可更新所有字段）
	if req.Roles != nil {
		roles := make([]model.UserRole, len(req.Roles))
		for i, r := range req.Roles {
			roles[i] = model.UserRole(r)
		}
		user.Roles = roles
	}
	if req.SharedAllLibraries != nil {
		user.SharedAllLibraries = req.SharedAllLibraries
	}
	if req.SharedLibrariesIds != nil {
		user.SharedLibraryIDs = req.SharedLibrariesIds
	}
	if req.LabelsAllow != nil {
		user.LabelsAllow = req.LabelsAllow
	}
	if req.LabelsExclude != nil {
		user.LabelsExclude = req.LabelsExclude
	}
	if req.AgeRestriction != nil {
		user.AgeRestriction = req.AgeRestriction
	}

	if err := h.userService.Update(c.Request.Context(), user); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToUserDTO(user))
}

// Create 创建用户
// @Summary 创建用户
// @Tags Users
// @Accept json
// @Produce json
// @Param body body dto.CreateUserRequest true "User data"
// @Success 201 {object} dto.UserDTO
// @Router /api/v2/users [post]
func (h *UserHandler) Create(c *gin.Context) {
	var req dto.CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	user, err := h.userService.Create(c.Request.Context(), req.Email, req.Password, req.GetRoles())
	if err != nil {
		if err == model.ErrUserEmailExists {
			middleware.AbortWithError(c, http.StatusConflict, "Email already exists")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusCreated, dto.ToUserDTO(user))
}

// Delete 删除用户
// @Summary 删除用户
// @Tags Users
// @Param id path string true "User ID"
// @Success 204
// @Router /api/v2/users/{id} [delete]
func (h *UserHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	currentUserID := middleware.GetUserID(c)

	// 不能删除自己
	if id == currentUserID {
		middleware.AbortWithError(c, http.StatusForbidden, "Cannot delete yourself")
		return
	}

	if err := h.userService.Delete(c.Request.Context(), id); err != nil {
		if err == model.ErrUserNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "User not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusNoContent)
}

// ChangePassword 修改当前用户密码
// @Summary 修改当前用户密码
// @Tags Users
// @Accept json
// @Param body body dto.ChangePasswordRequest true "Password data"
// @Success 204
// @Router /api/v2/users/me/password [patch]
func (h *UserHandler) ChangePassword(c *gin.Context) {
	var req dto.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	userID := middleware.GetUserID(c)

	if err := h.userService.ChangePassword(c.Request.Context(), userID, req.OldPassword, req.NewPassword); err != nil {
		if err == model.ErrInvalidPassword {
			middleware.AbortWithError(c, http.StatusBadRequest, "Invalid old password")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusNoContent)
}

// ChangePasswordByID 修改指定用户密码（管理员）
// @Summary 修改指定用户密码
// @Tags Users
// @Accept json
// @Param id path string true "User ID"
// @Param body body dto.AdminChangePasswordRequest true "Password data"
// @Success 204
// @Router /api/v2/users/{id}/password [patch]
func (h *UserHandler) ChangePasswordByID(c *gin.Context) {
	id := c.Param("id")

	// 对齐上游：仅 ADMIN 或本人可修改该用户密码
	if !middleware.IsAdmin(c) && middleware.GetUserID(c) != id {
		middleware.AbortWithError(c, http.StatusForbidden, "Access denied")
		return
	}

	var req dto.AdminChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 查找用户确认存在
	_, err := h.userService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrUserNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "User not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 管理员重置其他用户密码时撤销该用户所有旧 JWT/remember-me 会话；本人改密不强制退出。
	var passwordErr error
	if middleware.IsAdmin(c) && middleware.GetUserID(c) != id {
		if invalidator, ok := h.userService.(interface {
			SetPasswordAndInvalidateSessions(context.Context, string, string) error
		}); ok {
			passwordErr = invalidator.SetPasswordAndInvalidateSessions(c.Request.Context(), id, req.Password)
		} else {
			passwordErr = h.userService.SetPassword(c.Request.Context(), id, req.Password)
		}
	} else {
		passwordErr = h.userService.SetPassword(c.Request.Context(), id, req.Password)
	}
	if passwordErr != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, passwordErr.Error())
		return
	}

	c.Status(http.StatusNoContent)
}

// GetApiKeys 获取当前用户的 API Keys
// @Summary 获取当前用户的 API Keys
// @Tags API Keys
// @Produce json
// @Success 200 {array} dto.ApiKeyDTO
// @Router /api/v2/users/me/api-keys [get]
func (h *UserHandler) GetApiKeys(c *gin.Context) {
	userID := middleware.GetUserID(c)
	apiKeys, err := h.userService.GetApiKeys(c.Request.Context(), userID)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	apiKeysStr := make([]dto.ApiKeyDTO, len(apiKeys))
	for i, apiKey := range apiKeys {
		apiKeysStr[i] = dto.ToApiKeyDTO(apiKey).Redacted()
	}

	c.JSON(http.StatusOK, apiKeysStr)
}

// CreateApiKey 创建新的 API Key
// @Summary 创建新的 API Key
// @Tags API Keys
// @Accept json
// @Produce json
// @Param body body dto.ApiKeyRequest true "API Key request"
// @Success 200 {object} dto.ApiKeyDTO
// @Router /api/v2/users/me/api-keys [post]
func (h *UserHandler) CreateApiKey(c *gin.Context) {
	var req dto.ApiKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	userID := middleware.GetUserID(c)

	apiKey, err := h.userService.CreateApiKey(c.Request.Context(), userID, req.Comment)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToApiKeyDTO(apiKey))
}

// DeleteApiKey 删除 API Key
// @Summary 删除指定 API Key
// @Tags API Keys
// @Param keyId path string true "API Key ID"
// @Success 204
// @Router /api/v2/users/me/api-keys/{keyId} [delete]
func (h *UserHandler) DeleteApiKey(c *gin.Context) {
	keyID := c.Param("keyId")
	userID := middleware.GetUserID(c)

	// 验证该 key 属于当前用户
	// 这里比较简单粗暴，直接尝试删除，如果 Service 层没有校验所有权，可能需要先查再删
	// 为了安全起见，我们先查一下，确保属于当前用户
	// 但 ApiKeyRepository.FindByID 可能不包含 UserID 校验
	// 最好的方式是 ApiKeyRepository 提供 DeleteByIdAndUserId 或者我们在 Service 层校验
	// 简单起见，我们在 Service.GetApiKeys 里获取列表，检查 ID 是否在其中
	// 或者，更高效的做法是 Service.DeleteApiKey(ctx, keyId, userId)
	// 现在的 UserService.DeleteApiKey(ctx, keyId) 只接受 keyId
	// 让我们检查一下 Key 的归属

	// 获取用户的所有 keys
	apiKeys, err := h.userService.GetApiKeys(c.Request.Context(), userID)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	found := false
	for _, k := range apiKeys {
		if k.ID == keyID {
			found = true
			break
		}
	}

	if !found {
		middleware.AbortWithError(c, http.StatusNotFound, "API Key not found")
		return
	}

	if err := h.userService.DeleteApiKey(c.Request.Context(), keyID); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusNoContent)
}

// GetMyAuthenticationActivity 获取当前用户认证活动
// @Summary 获取当前用户认证活动
// @Tags Users
// @Produce json
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.AuthenticationActivityDTO]
// @Router /api/v2/users/me/authentication-activity [get]
func (h *UserHandler) GetMyAuthenticationActivity(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	userID := middleware.GetUserID(c)

	if h.authActivityRepo == nil {
		c.JSON(http.StatusOK, dto.NewPageResponse([]dto.AuthenticationActivityDTO{}, 0, page, size))
		return
	}

	activities, total, err := h.authActivityRepo.FindByUserID(c.Request.Context(), userID, page, size)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToAuthenticationActivityDTOList(activities), total, page, size))
}

// GetAllAuthenticationActivity 获取所有用户认证活动
// @Summary 获取所有用户认证活动
// @Tags Users
// @Produce json
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.AuthenticationActivityDTO]
// @Router /api/v2/users/authentication-activity [get]
func (h *UserHandler) GetAllAuthenticationActivity(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)

	if h.authActivityRepo == nil {
		c.JSON(http.StatusOK, dto.NewPageResponse([]dto.AuthenticationActivityDTO{}, 0, page, size))
		return
	}

	activities, total, err := h.authActivityRepo.FindAll(c.Request.Context(), page, size)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToAuthenticationActivityDTOList(activities), total, page, size))
}

// GetLatestAuthenticationActivity 获取指定用户最近认证活动
// @Summary 获取指定用户最近认证活动
// @Tags Users
// @Produce json
// @Param id path string true "User ID"
// @Success 200 {object} dto.AuthenticationActivityDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v2/users/{id}/authentication-activity/latest [get]
func (h *UserHandler) GetLatestAuthenticationActivity(c *gin.Context) {
	id := c.Param("id")
	currentUserID := middleware.GetUserID(c)
	currentUserRoles := middleware.GetUserRoles(c)

	// 权限检查：只允许管理员或用户本人访问
	isAdmin := false
	for _, role := range currentUserRoles {
		if role == "ADMIN" {
			isAdmin = true
			break
		}
	}
	if !isAdmin && currentUserID != id {
		middleware.AbortWithError(c, http.StatusForbidden, "Access denied")
		return
	}

	// 检查用户是否存在
	_, err := h.userService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrUserNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "User not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	if h.authActivityRepo == nil {
		middleware.AbortWithError(c, http.StatusNotFound, "No authentication activity found")
		return
	}

	activity, err := h.authActivityRepo.FindLatestByUserID(c.Request.Context(), id)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	if activity == nil {
		middleware.AbortWithError(c, http.StatusNotFound, "No authentication activity found")
		return
	}

	c.JSON(http.StatusOK, dto.ToAuthenticationActivityDTO(activity))
}
