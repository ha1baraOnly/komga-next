package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// WebResourceHandler Web 资源处理器
type WebResourceHandler struct {
	staticDir string
}

// NewWebResourceHandler 创建 Web 资源处理器
func NewWebResourceHandler(staticDir string) *WebResourceHandler {
	return &WebResourceHandler{
		staticDir: staticDir,
	}
}

// RegisterRoutes 注册路由
func (h *WebResourceHandler) RegisterRoutes(r *gin.Engine) {
	// 静态资源
	r.Static("/assets", filepath.Join(h.staticDir, "assets"))
	r.StaticFile("/favicon.ico", filepath.Join(h.staticDir, "favicon.ico"))

	// SPA 路由 - 所有未匹配的路由返回 index.html
	r.NoRoute(h.IndexHandler)
}

// IndexHandler 处理 SPA 路由
func (h *WebResourceHandler) IndexHandler(c *gin.Context) {
	path := c.Request.URL.Path

	// API 路由不处理
	if strings.HasPrefix(path, "/api/") ||
		strings.HasPrefix(path, "/opds/") ||
		strings.HasPrefix(path, "/kobo/") ||
		strings.HasPrefix(path, "/sse/") {
		c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
		return
	}

	// 检查是否是静态资源
	if strings.Contains(path, ".") {
		// 尝试提供静态文件
		filePath := filepath.Join(h.staticDir, path)
		if _, err := os.Stat(filePath); err == nil {
			c.File(filePath)
			return
		}
	}

	// 返回 index.html
	indexPath := filepath.Join(h.staticDir, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Frontend not found"})
		return
	}

	c.File(indexPath)
}

// NotFoundHandler 404 处理器
type NotFoundHandler struct{}

// NewNotFoundHandler 创建 404 处理器
func NewNotFoundHandler() *NotFoundHandler {
	return &NotFoundHandler{}
}

// Handle 处理 404
func (h *NotFoundHandler) Handle(c *gin.Context) {
	c.JSON(http.StatusNotFound, gin.H{
		"error":   "Not Found",
		"message": "The requested resource was not found",
		"path":    c.Request.URL.Path,
	})
}
