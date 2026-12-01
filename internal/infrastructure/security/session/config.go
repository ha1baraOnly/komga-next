// Package session 提供会话配置和管理功能
package session

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// DefaultCookieName 默认会话 Cookie 名称
	DefaultCookieName = "KOMGA-SESSION"
	// DefaultHeaderName 默认会话头名称
	DefaultHeaderName = "X-Auth-Token"
	// DefaultMaxAge 默认会话过期时间（7天）
	DefaultMaxAge = 7 * 24 * time.Hour
)

// Config 会话配置
type Config struct {
	// CookieName 会话 Cookie 名称
	CookieName string
	// HeaderName 会话头名称（用于 API 认证）
	HeaderName string
	// MaxAge 会话最大存活时间
	MaxAge time.Duration
	// Secure 是否仅通过 HTTPS 发送 Cookie
	Secure bool
	// HttpOnly 是否禁止 JavaScript 访问 Cookie
	HttpOnly bool
	// SameSite Cookie 的 SameSite 属性
	SameSite http.SameSite
	// Domain Cookie 域名
	Domain string
	// Path Cookie 路径
	Path string
}

// NewDefaultConfig 创建默认配置
func NewDefaultConfig() *Config {
	return &Config{
		CookieName: DefaultCookieName,
		HeaderName: DefaultHeaderName,
		MaxAge:     DefaultMaxAge,
		Secure:     false,
		HttpOnly:   true,
		SameSite:   http.SameSiteLaxMode,
		Domain:     "",
		Path:       "/",
	}
}

// SessionIdResolver 会话 ID 解析器接口
type SessionIdResolver interface {
	// ResolveSessionId 从请求中解析会话 ID
	ResolveSessionId(c *gin.Context) string
	// SetSessionId 设置会话 ID 到响应
	SetSessionId(c *gin.Context, sessionId string)
	// ExpireSession 使会话 ID 过期
	ExpireSession(c *gin.Context)
}

// SmartSessionIdResolver 智能会话 ID 解析器
// 优先从 Header 读取，如果不存在则从 Cookie 读取
type SmartSessionIdResolver struct {
	config *Config
}

// NewSmartSessionIdResolver 创建智能会话 ID 解析器
func NewSmartSessionIdResolver(config *Config) *SmartSessionIdResolver {
	if config == nil {
		config = NewDefaultConfig()
	}
	return &SmartSessionIdResolver{
		config: config,
	}
}

// ResolveSessionId 从请求中解析会话 ID
// 优先检查 Header，如果不存在则检查 Cookie
func (r *SmartSessionIdResolver) ResolveSessionId(c *gin.Context) string {
	// 优先从 Header 获取
	if sessionId := c.GetHeader(r.config.HeaderName); sessionId != "" {
		return sessionId
	}

	// 从 Cookie 获取
	if sessionId, err := c.Cookie(r.config.CookieName); err == nil && sessionId != "" {
		return sessionId
	}

	return ""
}

// SetSessionId 设置会话 ID 到响应
func (r *SmartSessionIdResolver) SetSessionId(c *gin.Context, sessionId string) {
	// 检查请求是否使用 Header 认证
	if c.GetHeader(r.config.HeaderName) != "" {
		// 使用 Header 响应
		c.Header(r.config.HeaderName, sessionId)
	} else {
		// 使用 Cookie 响应
		c.SetSameSite(r.config.SameSite)
		c.SetCookie(
			r.config.CookieName,
			sessionId,
			int(r.config.MaxAge.Seconds()),
			r.config.Path,
			r.config.Domain,
			r.config.Secure,
			r.config.HttpOnly,
		)
	}
}

// ExpireSession 使会话过期
func (r *SmartSessionIdResolver) ExpireSession(c *gin.Context) {
	if c.GetHeader(r.config.HeaderName) != "" {
		c.Header(r.config.HeaderName, "")
	}

	// Header authentication can coexist with an active browser cookie.
	c.SetSameSite(r.config.SameSite)
	c.SetCookie(
		r.config.CookieName,
		"",
		-1, // 立即过期
		r.config.Path,
		r.config.Domain,
		r.config.Secure,
		r.config.HttpOnly,
	)
}

// 编译时接口检查
var _ SessionIdResolver = (*SmartSessionIdResolver)(nil)
