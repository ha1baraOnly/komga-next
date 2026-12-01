package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security/session"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// AuthHandler 认证处理器
type AuthHandler struct {
	userService     service.UserService
	jwtService      *security.JWTService
	sessionResolver *session.SmartSessionIdResolver
	sessionConfig   *session.Config
}

// NewAuthHandler 创建认证处理器
func NewAuthHandler(
	userService service.UserService,
	jwtService *security.JWTService,
	sessionResolver *session.SmartSessionIdResolver,
	sessionConfig *session.Config,
) *AuthHandler {
	if sessionConfig == nil {
		sessionConfig = session.NewDefaultConfig()
	}
	if sessionResolver == nil {
		sessionResolver = session.NewSmartSessionIdResolver(sessionConfig)
	}
	return &AuthHandler{
		userService:     userService,
		jwtService:      jwtService,
		sessionResolver: sessionResolver,
		sessionConfig:   sessionConfig,
	}
}

// RegisterRoutes 注册路由
func (h *AuthHandler) RegisterRoutes(r *gin.RouterGroup, publicGroup *gin.RouterGroup) {
	// 公开路由 - 无需认证
	publicGroup.GET("/logout", h.Logout)
	publicGroup.POST("/logout", h.Logout)
	publicGroup.GET("/claim", h.GetClaimStatus)
	publicGroup.POST("/claim", h.ClaimServer)

	// 需要认证的路由
	r.GET("/login/set-cookie", h.SetCookie)
}

// Logout 登出
// @Summary 登出
// @Description 清除 Session 和 Remember-me Cookie
// @Tags User session
// @Success 204 "No Content"
// @Router /api/v1/logout [get]
// @Router /api/v1/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	// 清除 Session
	h.sessionResolver.ExpireSession(c)

	// 清除 Remember-me Cookie
	c.SetSameSite(h.sessionConfig.SameSite)
	c.SetCookie(
		"komga-remember-me",
		"",
		-1, // 立即过期
		h.sessionConfig.Path,
		h.sessionConfig.Domain,
		h.sessionConfig.Secure,
		h.sessionConfig.HttpOnly,
	)

	c.Status(http.StatusNoContent)
}

// SetCookie 设置 Session Cookie
// @Summary 设置 Session Cookie
// @Description 从 X-Auth-Token 设置 Session Cookie
// @Tags User session
// @Success 204 "No Content"
// @Router /api/v1/login/set-cookie [get]
func (h *AuthHandler) SetCookie(c *gin.Context) {
	// 从 X-Auth-Token header 获取 session ID
	sessionID := c.GetHeader(h.sessionConfig.HeaderName)
	if sessionID == "" {
		middleware.AbortWithError(c, http.StatusBadRequest, "X-Auth-Token header is required")
		return
	}

	// 设置 Cookie
	c.SetSameSite(h.sessionConfig.SameSite)
	c.SetCookie(
		h.sessionConfig.CookieName,
		sessionID,
		int(h.sessionConfig.MaxAge.Seconds()),
		h.sessionConfig.Path,
		h.sessionConfig.Domain,
		h.sessionConfig.Secure,
		h.sessionConfig.HttpOnly,
	)

	c.Status(http.StatusNoContent)
}

// ClaimStatusResponse Claim 状态响应
type ClaimStatusResponse struct {
	IsClaimed bool `json:"isClaimed"`
}

// GetClaimStatus 获取服务器 Claim 状态
// @Summary 检查服务器是否已被领取
// @Tags Claim
// @Produce json
// @Success 200 {object} ClaimStatusResponse
// @Router /api/v1/claim [get]
func (h *AuthHandler) GetClaimStatus(c *gin.Context) {
	count, err := h.userService.Count(c.Request.Context())
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, ClaimStatusResponse{
		IsClaimed: count > 0,
	})
}

// ClaimRequest Claim 请求
type ClaimRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
}

// ClaimServer 领取服务器
// @Summary 领取服务器（创建管理员账户）
// @Tags Claim
// @Accept json
// @Produce json
// @Param body body ClaimRequest true "Claim data"
// @Success 200 {object} dto.UserDTO
// @Failure 400 {object} middleware.ErrorResponse "Server already claimed"
// @Router /api/v1/claim [post]
func (h *AuthHandler) ClaimServer(c *gin.Context) {
	// 检查是否已被领取
	count, err := h.userService.Count(c.Request.Context())
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if count > 0 {
		middleware.AbortWithError(c, http.StatusBadRequest, "Server has already been claimed")
		return
	}

	var req ClaimRequest

	// 首先尝试从 Header 获取
	email := c.GetHeader("X-Komga-Email")
	password := c.GetHeader("X-Komga-Password")

	if email != "" && password != "" {
		req.Email = email
		req.Password = password
	} else {
		// 如果 Header 为空，尝试从 Body 获取
		if err := c.ShouldBindJSON(&req); err != nil {
			middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
			return
		}
	}

	// 创建管理员用户
	user, err := h.userService.Create(
		c.Request.Context(),
		req.Email,
		req.Password,
		[]model.UserRole{
			model.UserRoleAdmin,
			model.UserRoleFileDownload,
			model.UserRolePageStreaming,
			model.UserRoleKoboSync,
			model.UserRoleKoreaderSync,
		},
	)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 自动登录: 生成 Token 并设置 Cookie
	roles := make([]string, len(user.Roles))
	for i, role := range user.Roles {
		roles[i] = string(role)
	}

	token, err := h.jwtService.GenerateTokenWithVersion(user.ID, user.Email, roles, user.AuthVersion)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to generate token")
		return
	}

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

	c.JSON(http.StatusOK, dto.ToUserDTO(user))
}
