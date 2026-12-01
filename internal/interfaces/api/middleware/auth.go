package middleware

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security/session"
	interfaceopds "github.com/ha1baraOnly/komga-next/internal/interfaces/opds"
)

// AuthConfig 认证配置
type AuthConfig struct {
	JWTService       *security.JWTService
	UserService      service.UserService
	SessionConfig    *session.Config
	SkipPaths        []string
	SkipPrefixes     []string
	AuthActivityRepo repository.AuthenticationActivityRepository
}

// authenticateBasic 解析 Basic Auth 并验证用户
// 返回 userID 和 roles，如果认证失败则返回 nil
func authenticateBasic(c *gin.Context, config AuthConfig, encoded string) (string, string, []string, int) {
	if config.UserService == nil {
		return "", "", nil, 0
	}

	// 解码 Base64
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", "", nil, 0
	}

	// 分割 email:password
	credentials := strings.SplitN(string(decoded), ":", 2)
	if len(credentials) != 2 {
		return "", "", nil, 0
	}

	email := credentials[0]
	password := credentials[1]

	// 验证用户
	user, err := config.UserService.Authenticate(c.Request.Context(), email, password)
	if err != nil {
		return "", "", nil, 0
	}

	// 转换角色
	roles := make([]string, len(user.Roles))
	for i, role := range user.Roles {
		roles[i] = string(role)
	}

	return user.ID, user.Email, roles, user.AuthVersion
}

// AuthMiddleware JWT 和 API Key 认证中间件
func AuthMiddleware(config AuthConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		if shouldSkipAuthentication(c.Request.URL.Path, config) {
			c.Next()
			return
		}

		// API key auth only via X-API-Key header (query ?apikey= is not accepted).
		if authenticateByAPIKey(c, config, c.GetHeader("X-API-Key")) {
			return
		}

		tokenString := c.GetHeader("X-Auth-Token")
		handled, token := handleAuthorizationHeader(c, config, tokenString)
		if handled {
			return
		}
		tokenString = token

		tokenString = firstNonEmpty(
			tokenString,
			readCookieToken(c, "KOMGA-SESSION"),
			readCookieToken(c, "komga-remember-me"),
		)

		// 都没有则报错
		if tokenString == "" {
			AbortWithError(c, http.StatusUnauthorized, "Missing authentication token")
			return
		}

		if !authenticateToken(c, config, tokenString) {
			AbortWithError(c, http.StatusUnauthorized, "Invalid or expired token")
			return
		}

		c.Next()
	}
}

// OPDSAuthMiddleware OPDS 专用认证中间件
// 在 AuthMiddleware 基础上，预先在响应头中注入 WWW-Authenticate: Basic，
// 使 OPDS 客户端（如 KyBook 3、Panels）在收到 401 时自动弹出登录框。
//
// 注意：header 必须在 inner(c) 之前设置。gin 在第一次 Write 时才真正发送 header，
// 若在 inner(c)（即 AuthMiddleware）写出 401 响应之后再设置，已经无效。
func OPDSAuthMiddleware(config AuthConfig) gin.HandlerFunc {
	inner := AuthMiddleware(config)
	return func(c *gin.Context) {
		// 预先写入 WWW-Authenticate，在响应体写出时随 header 一起发送。
		// 对 200 响应附带此头无害（HTTP 规范允许）。
		c.Header("WWW-Authenticate", `Basic realm="Komga"`)
		c.Header("Link", "<"+opdsAuthDocumentURL(c)+`>; rel="http://opds-spec.org/auth/document"; type="`+interfaceopds.MimeTypeOPDSAuthenticationJSON+`"`)
		inner(c)
	}
}

func opdsAuthDocumentURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host + "/opds/v2/auth"
}

// OptionalAuthMiddleware 尝试认证请求，但允许匿名访问继续执行。
func OptionalAuthMiddleware(config AuthConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		if shouldSkipAuthentication(c.Request.URL.Path, config) {
			c.Next()
			return
		}

		// API key auth only via X-API-Key header (query ?apikey= is not accepted).
		if authenticateByAPIKeyOptional(c, config, c.GetHeader("X-API-Key")) {
			c.Next()
			return
		}

		tokenString := c.GetHeader("X-Auth-Token")
		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 {
				switch strings.ToLower(parts[0]) {
				case "bearer":
					tokenString = parts[1]
				case "basic":
					userID, email, roles, _ := authenticateBasic(c, config, parts[1])
					if userID != "" {
						setAuthContext(c, userID, email, roles)
						c.Next()
						return
					}
				}
			}
		}

		tokenString = firstNonEmpty(
			tokenString,
			readCookieToken(c, "KOMGA-SESSION"),
			readCookieToken(c, "komga-remember-me"),
		)
		_ = authenticateToken(c, config, tokenString)

		c.Next()
	}
}

func shouldSkipAuthentication(path string, config AuthConfig) bool {
	for _, skipPath := range config.SkipPaths {
		if path == skipPath {
			return true
		}
	}
	for _, prefix := range config.SkipPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func isLocalSessionCookieRoute(fullPath string) bool {
	// Cookie issue/clear endpoints must remain usable for a validly signed but
	// revoked token, otherwise users cannot clear stale browser credentials.
	return fullPath == "/api/v1/login/set-cookie" || fullPath == "/api/v1/logout"
}

func authenticateToken(c *gin.Context, config AuthConfig, tokenString string) bool {
	if tokenString == "" || config.JWTService == nil {
		return false
	}

	claims, err := config.JWTService.ValidateToken(tokenString)
	if err != nil {
		return false
	}
	// A persisted auth version makes password resets revoke access/remember-me JWTs immediately.
	// API keys use their separate authentication path and are intentionally unaffected.
	if config.UserService != nil && !isLocalSessionCookieRoute(c.FullPath()) {
		var currentVersion int
		var versionErr error
		if provider, ok := config.UserService.(interface {
			GetAuthVersion(context.Context, string) (int, error)
		}); ok {
			currentVersion, versionErr = provider.GetAuthVersion(c.Request.Context(), claims.UserID)
		} else {
			var user *model.KomgaUser
			user, versionErr = config.UserService.FindByID(c.Request.Context(), claims.UserID)
			if user != nil {
				currentVersion = user.AuthVersion
			}
		}
		if versionErr != nil || currentVersion != claims.AuthVersion {
			return false
		}
	}

	setAuthContext(c, claims.UserID, claims.Email, claims.Roles)
	c.Set("claims", claims)
	return true
}

func authenticateByAPIKeyOptional(c *gin.Context, config AuthConfig, apiKey string) bool {
	if apiKey == "" || config.UserService == nil {
		return false
	}

	user, err := config.UserService.AuthenticateByApiKey(c.Request.Context(), apiKey)
	if err != nil {
		return false
	}

	setAuthContext(c, user.ID, user.Email, toStringRoles(user.Roles))
	return true
}

func authenticateByAPIKey(c *gin.Context, config AuthConfig, apiKey string) bool {
	if apiKey == "" || config.UserService == nil {
		return false
	}

	user, err := config.UserService.AuthenticateByApiKey(c.Request.Context(), apiKey)
	if err != nil {
		AbortWithError(c, http.StatusUnauthorized, "Invalid API Key")
		return true
	}

	setAuthContext(c, user.ID, user.Email, toStringRoles(user.Roles))
	c.Next()
	return true
}

func handleAuthorizationHeader(c *gin.Context, config AuthConfig, tokenString string) (bool, string) {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		return false, tokenString
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 {
		return false, tokenString
	}

	switch strings.ToLower(parts[0]) {
	case "bearer":
		return false, parts[1]
	case "basic":
		if completeBasicAuthentication(c, config, parts[1]) {
			return true, tokenString
		}
		return false, tokenString
	default:
		return false, tokenString
	}
}

func completeBasicAuthentication(c *gin.Context, config AuthConfig, encoded string) bool {
	userID, email, roles, authVersion := authenticateBasic(c, config, encoded)
	if userID == "" {
		return false
	}

	recordSuccessfulPasswordAuth(c, config, userID, email)

	token, err := config.JWTService.GenerateTokenWithVersion(userID, email, roles, authVersion)
	if err != nil {
		AbortWithError(c, http.StatusInternalServerError, "Failed to generate token")
		return true
	}

	sessionConfig := effectiveSessionConfig(config.SessionConfig)
	setSessionCookie(c, sessionConfig, token)
	setRememberMeCookieIfNeeded(c, config, sessionConfig, userID, email, roles, authVersion)

	// 如果请求包含 X-Auth-Token header (即使为空)，则在响应中返回 token
	if _, exists := c.Request.Header[sessionConfig.HeaderName]; exists {
		c.Header(sessionConfig.HeaderName, token)
	}

	setAuthContext(c, userID, email, roles)
	c.Next()
	return true
}

func recordSuccessfulPasswordAuth(c *gin.Context, config AuthConfig, userID, email string) {
	if config.AuthActivityRepo == nil {
		return
	}

	ip := c.ClientIP()
	userAgent := c.GetHeader("User-Agent")
	source := "Password"
	activity := &model.AuthenticationActivity{
		UserID:    &userID,
		Email:     &email,
		IP:        &ip,
		UserAgent: &userAgent,
		Success:   true,
		Source:    &source,
	}
	_ = config.AuthActivityRepo.Create(c.Request.Context(), activity)
}

func effectiveSessionConfig(cfg *session.Config) *session.Config {
	if cfg != nil {
		return cfg
	}
	return session.NewDefaultConfig()
}

func setSessionCookie(c *gin.Context, cfg *session.Config, token string) {
	c.SetSameSite(cfg.SameSite)
	c.SetCookie(
		cfg.CookieName,
		token,
		int(cfg.MaxAge.Seconds()),
		cfg.Path,
		cfg.Domain,
		cfg.Secure,
		cfg.HttpOnly,
	)
}

func setRememberMeCookieIfNeeded(c *gin.Context, config AuthConfig, cfg *session.Config, userID, email string, roles []string, authVersion int) {
	if c.Query("remember-me") != "true" {
		return
	}

	rememberMeToken, err := config.JWTService.GenerateRememberMeTokenWithVersion(userID, email, roles, authVersion)
	if err != nil {
		return
	}

	c.SetCookie(
		"komga-remember-me",
		rememberMeToken,
		int((365 * 24 * time.Hour).Seconds()),
		cfg.Path,
		cfg.Domain,
		cfg.Secure,
		cfg.HttpOnly,
	)
}

func readCookieToken(c *gin.Context, cookieName string) string {
	cookie, err := c.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return cookie
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func setAuthContext(c *gin.Context, userID, email string, roles []string) {
	c.Set("user_id", userID)
	c.Set("user_email", email)
	c.Set("user_roles", roles)
}

func toStringRoles(roles []model.UserRole) []string {
	result := make([]string, len(roles))
	for i, role := range roles {
		result[i] = string(role)
	}
	return result
}

// GetUserID 从上下文获取用户ID
func GetUserID(c *gin.Context) string {
	if userID, exists := c.Get("user_id"); exists {
		return userID.(string)
	}
	return ""
}

// GetUserEmail 从上下文获取用户邮箱
func GetUserEmail(c *gin.Context) string {
	if email, exists := c.Get("user_email"); exists {
		return email.(string)
	}
	return ""
}

// GetUserRoles 从上下文获取用户角色
func GetUserRoles(c *gin.Context) []string {
	if roles, exists := c.Get("user_roles"); exists {
		return roles.([]string)
	}
	return nil
}

// HasRole 检查用户是否有指定角色
func HasRole(c *gin.Context, role string) bool {
	roles := GetUserRoles(c)
	for _, r := range roles {
		if r == role {
			return true
		}
	}
	return false
}

// IsAdmin 检查用户是否为管理员
func IsAdmin(c *gin.Context) bool {
	return HasRole(c, "ADMIN")
}

// RequireRole 要求指定角色的中间件
func RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRoles := GetUserRoles(c)

		for _, required := range roles {
			found := false
			for _, userRole := range userRoles {
				if userRole == required {
					found = true
					break
				}
			}
			if !found {
				AbortWithError(c, http.StatusForbidden, "Insufficient permissions")
				return
			}
		}

		c.Next()
	}
}

// RequireAnyRole 要求任意一个指定角色的中间件
func RequireAnyRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRoles := GetUserRoles(c)

		for _, required := range roles {
			for _, userRole := range userRoles {
				if userRole == required {
					c.Next()
					return
				}
			}
		}

		AbortWithError(c, http.StatusForbidden, "Insufficient permissions")
	}
}
