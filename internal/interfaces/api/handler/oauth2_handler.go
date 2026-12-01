package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security/session"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
)

const (
	oauth2SuccessRedirect = "/?server_redirect=Y"
	oauth2ErrorRedirect   = "/login?server_redirect=Y&error="
	oauth2AuthSource      = "OpenID Connect"
)

// OAuth2Handler 处理 OAuth2/OIDC provider 列表和登录回调。
type OAuth2Handler struct {
	userService            service.UserService
	jwtService             *security.JWTService
	oidcAuthenticator      security.OIDCAuthenticator
	sessionConfig          *session.Config
	oauth2AccountCreation  bool
	oidcEmailVerification  bool
	authenticationActivity repository.AuthenticationActivityRepository
}

// NewOAuth2Handler 创建零依赖 handler，适合测试空 provider 列表等场景。
func NewOAuth2Handler() *OAuth2Handler {
	return &OAuth2Handler{sessionConfig: session.NewDefaultConfig()}
}

// NewOAuth2HandlerWithDependencies 创建完整依赖的 OAuth2 handler。
func NewOAuth2HandlerWithDependencies(
	userService service.UserService,
	jwtService *security.JWTService,
	oidcAuthenticator security.OIDCAuthenticator,
	sessionConfig *session.Config,
	oauth2AccountCreation bool,
	oidcEmailVerification bool,
	authActivityRepo repository.AuthenticationActivityRepository,
) *OAuth2Handler {
	if sessionConfig == nil {
		sessionConfig = session.NewDefaultConfig()
	}
	return &OAuth2Handler{
		userService:            userService,
		jwtService:             jwtService,
		oidcAuthenticator:      oidcAuthenticator,
		sessionConfig:          sessionConfig,
		oauth2AccountCreation:  oauth2AccountCreation,
		oidcEmailVerification:  oidcEmailVerification,
		authenticationActivity: authActivityRepo,
	}
}

// RegisterRoutes 注册公开 provider 列表和浏览器登录流。
func (h *OAuth2Handler) RegisterRoutes(api *gin.RouterGroup, root gin.IRoutes) {
	api.GET("/oauth2/providers", h.GetProviders)
	if root != nil {
		root.GET("/oauth2/authorization/:registrationId", h.StartLogin)
		root.GET("/login/oauth2/code/:registrationId", h.HandleCallback)
	}
}

// GetProviders 获取 OAuth2 提供商列表。
// @Summary 获取 OAuth2 提供商列表
// @Tags OAuth2
// @Produce json
// @Success 200 {array} dto.OAuth2ProviderDTO
// @Router /api/v1/oauth2/providers [get]
func (h *OAuth2Handler) GetProviders(c *gin.Context) {
	providers := []dto.OAuth2ProviderDTO{}
	if h.oidcAuthenticator != nil {
		list := h.oidcAuthenticator.ListProviders()
		providers = make([]dto.OAuth2ProviderDTO, 0, len(list))
		for _, p := range list {
			providers = append(providers, dto.OAuth2ProviderDTO{
				Name:           p.Name,
				RegistrationID: p.RegistrationID,
			})
		}
	}
	c.JSON(http.StatusOK, providers)
}

// StartLogin 发起 OAuth2/OIDC 登录。
func (h *OAuth2Handler) StartLogin(c *gin.Context) {
	if h.oidcAuthenticator == nil {
		h.redirectLoginError(c, "provider_not_configured")
		return
	}
	registrationID := c.Param("registrationId")
	callbackURL := h.callbackURL(c, registrationID)
	url, err := h.oidcAuthenticator.AuthorizationURL(c.Request.Context(), registrationID, callbackURL)
	if err != nil {
		h.redirectLoginError(c, oauth2ErrorCode(err))
		return
	}
	c.Redirect(http.StatusFound, url)
}

// HandleCallback 处理 provider 回调并签发本地 KOMGA-SESSION。
func (h *OAuth2Handler) HandleCallback(c *gin.Context) {
	if errCode := c.Query("error"); errCode != "" {
		h.recordAuthenticationActivity(c, nil, nil, false, errCode)
		h.redirectLoginError(c, errCode)
		return
	}
	if h.oidcAuthenticator == nil || h.userService == nil || h.jwtService == nil {
		h.redirectLoginError(c, "provider_not_configured")
		return
	}

	identity, err := h.oidcAuthenticator.Authenticate(
		c.Request.Context(),
		c.Param("registrationId"),
		c.Query("state"),
		c.Query("code"),
		h.callbackURL(c, c.Param("registrationId")),
	)
	if err != nil {
		h.recordAuthenticationActivity(c, nil, nil, false, oauth2ErrorCode(err))
		h.redirectLoginError(c, oauth2ErrorCode(err))
		return
	}

	if err := h.validateIdentity(identity); err != nil {
		h.recordAuthenticationActivity(c, nil, &identity.Email, false, oauth2ErrorCode(err))
		h.redirectLoginError(c, oauth2ErrorCode(err))
		return
	}

	user, err := h.findOrCreateUser(c, identity.Email)
	if err != nil {
		h.recordAuthenticationActivity(c, nil, &identity.Email, false, oauth2ErrorCode(err))
		h.redirectLoginError(c, oauth2ErrorCode(err))
		return
	}

	token, err := h.generateSessionToken(user)
	if err != nil {
		h.recordAuthenticationActivity(c, &user.ID, &user.Email, false, "oidc_session_issue_failed")
		h.redirectLoginError(c, "oidc_session_issue_failed")
		return
	}

	h.setSessionCookie(c, token)
	h.recordAuthenticationActivity(c, &user.ID, &user.Email, true, "")
	c.Redirect(http.StatusFound, oauth2SuccessRedirect)
}

func (h *OAuth2Handler) validateIdentity(identity *security.OIDCIdentity) error {
	if identity == nil {
		return model.NewCodedException("missing OIDC identity", "oidc_identity_missing")
	}
	if identity.Email == "" {
		return model.NewCodedException("OpenID Connect login error: no email attribute", "ERR_1028")
	}
	if !h.oidcEmailVerification {
		return nil
	}
	if identity.EmailVerified == nil {
		return model.NewCodedException("OpenID Connect login error: no email_verified attribute", "ERR_1027")
	}
	if !*identity.EmailVerified {
		return model.NewCodedException("OpenID Connect login error: email not verified", "ERR_1026")
	}
	return nil
}

func (h *OAuth2Handler) findOrCreateUser(c *gin.Context, email string) (*model.KomgaUser, error) {
	ctx := c.Request.Context()
	user, err := h.findUserByEmailIgnoreCase(ctx, email)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, model.ErrUserNotFound) {
		return nil, model.NewCodedExceptionWithCause(err, "oidc_user_lookup_failed")
	}
	if !h.oauth2AccountCreation {
		return nil, model.NewCodedException("OAuth2 login error: no local user exist with that email", "ERR_1025")
	}

	randomPassword, genErr := security.GenerateApiKey()
	if genErr != nil {
		return nil, model.NewCodedExceptionWithCause(genErr, "oidc_user_autocreate_failed")
	}
	user, err = h.userService.Create(ctx, email, randomPassword, []model.UserRole{
		model.UserRoleFileDownload,
		model.UserRolePageStreaming,
	})
	if err != nil {
		return nil, model.NewCodedExceptionWithCause(err, "oidc_user_autocreate_failed")
	}
	return user, nil
}

func (h *OAuth2Handler) findUserByEmailIgnoreCase(ctx context.Context, email string) (*model.KomgaUser, error) {
	user, err := h.userService.FindByEmail(ctx, email)
	if err == nil || !errors.Is(err, model.ErrUserNotFound) {
		return user, err
	}
	users, listErr := h.userService.FindAll(ctx)
	if listErr != nil {
		return nil, listErr
	}
	for _, candidate := range users {
		if strings.EqualFold(candidate.Email, email) {
			return candidate, nil
		}
	}
	return nil, model.ErrUserNotFound
}

func (h *OAuth2Handler) generateSessionToken(user *model.KomgaUser) (string, error) {
	roles := make([]string, len(user.Roles))
	for i, role := range user.Roles {
		roles[i] = string(role)
	}
	token, err := h.jwtService.GenerateTokenWithVersion(user.ID, user.Email, roles, user.AuthVersion)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (h *OAuth2Handler) setSessionCookie(c *gin.Context, token string) {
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
}

func (h *OAuth2Handler) redirectLoginError(c *gin.Context, code string) {
	if code == "" {
		code = "oidc_authentication_error"
	}
	c.Redirect(http.StatusFound, oauth2ErrorRedirect+code)
}

func oauth2ErrorCode(err error) string {
	var codedErr *model.CodedException
	if errors.As(err, &codedErr) && codedErr.Code != "" {
		return codedErr.Code
	}
	return "oidc_authentication_error"
}

func (h *OAuth2Handler) callbackURL(c *gin.Context, registrationID string) string {
	host := requestHost(c)
	if host == "" {
		return ""
	}
	return fmt.Sprintf("%s://%s/login/oauth2/code/%s", requestScheme(c), host, url.PathEscape(registrationID))
}

func requestScheme(c *gin.Context) string {
	if forwardedProto := headerFirstValue(c.GetHeader("X-Forwarded-Proto")); forwardedProto != "" {
		return forwardedProto
	}
	if c.Request.TLS != nil {
		return "https"
	}
	return "http"
}

func requestHost(c *gin.Context) string {
	if forwardedHost := headerFirstValue(c.GetHeader("X-Forwarded-Host")); forwardedHost != "" {
		return forwardedHost
	}
	return c.Request.Host
}

func headerFirstValue(value string) string {
	if value == "" {
		return ""
	}
	first, _, _ := strings.Cut(value, ",")
	return strings.TrimSpace(first)
}

func (h *OAuth2Handler) recordAuthenticationActivity(c *gin.Context, userID, email *string, success bool, errCode string) {
	if h.authenticationActivity == nil {
		return
	}
	ip := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")
	source := oauth2AuthSource
	activity := &model.AuthenticationActivity{
		UserID:    userID,
		Email:     email,
		IP:        &ip,
		UserAgent: &userAgent,
		Success:   success,
		Source:    &source,
	}
	if errCode != "" {
		activity.Error = &errCode
	}
	_ = h.authenticationActivity.Create(c.Request.Context(), activity)
}
