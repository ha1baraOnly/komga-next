package middleware

import (
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// ETagFilter ETag 响应头过滤器
// 用于缓存优化
type ETagFilter struct{}

// NewETagFilter 创建 ETag 过滤器
func NewETagFilter() *ETagFilter {
	return &ETagFilter{}
}

// Handler 返回 Gin 中间件处理函数
func (e *ETagFilter) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 只处理 GET 请求
		if c.Request.Method != http.MethodGet {
			c.Next()
			return
		}

		// 使用自定义响应写入器来捕获响应
		writer := &etagResponseWriter{
			ResponseWriter: c.Writer,
			body:           make([]byte, 0),
		}
		c.Writer = writer

		c.Next()

		// 生成 ETag
		if writer.status == http.StatusOK && len(writer.body) > 0 {
			etag := e.generateETag(writer.body)
			c.Header("ETag", etag)

			// 检查 If-None-Match
			if c.GetHeader("If-None-Match") == etag {
				c.Writer = writer.ResponseWriter
				c.Status(http.StatusNotModified)
				return
			}
		}

		// 写入实际响应
		c.Writer = writer.ResponseWriter
		if writer.status != 0 {
			c.Status(writer.status)
		}
		if len(writer.body) > 0 {
			_, _ = c.Writer.Write(writer.body)
		}
	}
}

// etagResponseWriter 自定义响应写入器
type etagResponseWriter struct {
	gin.ResponseWriter
	body   []byte
	status int
}

func (w *etagResponseWriter) Write(data []byte) (int, error) {
	w.body = append(w.body, data...)
	return len(data), nil
}

func (w *etagResponseWriter) WriteHeader(status int) {
	w.status = status
}

// generateETag 生成 ETag
func (e *ETagFilter) generateETag(data []byte) string {
	hash := md5.Sum(data)
	return `"` + hex.EncodeToString(hash[:]) + `"`
}

// GenerateETagForResource 为资源生成 ETag
func (e *ETagFilter) GenerateETagForResource(data []byte, lastModified time.Time) string {
	// 组合内容哈希和最后修改时间
	combined := append(data, []byte(lastModified.String())...)
	return e.generateETag(combined)
}

// GenerateWeakETag 生成弱 ETag
func (e *ETagFilter) GenerateWeakETag(data []byte) string {
	hash := md5.Sum(data)
	return `W/"` + hex.EncodeToString(hash[:]) + `"`
}

// GenerateETagFromModTime 根据修改时间生成 ETag
func (e *ETagFilter) GenerateETagFromModTime(modTime time.Time, size int64) string {
	data := strconv.FormatInt(modTime.UnixNano(), 16) + "-" + strconv.FormatInt(size, 16)
	return `"` + data + `"`
}

// CheckIfNoneMatch 检查 If-None-Match 头
func (e *ETagFilter) CheckIfNoneMatch(clientETag, serverETag string) bool {
	if clientETag == "" {
		return false
	}
	return clientETag == serverETag
}

// CheckIfMatch 检查 If-Match 头
func (e *ETagFilter) CheckIfMatch(clientETag, serverETag string) bool {
	if clientETag == "" {
		return true // 无条件匹配
	}
	if clientETag == "*" {
		return true // 任何 ETag 都匹配
	}
	return clientETag == serverETag
}

// SetCacheHeaders 设置缓存相关头部
func (e *ETagFilter) SetCacheHeaders(c *gin.Context, etag string, maxAge int, isPrivate bool) {
	c.Header("ETag", etag)

	cacheControl := "max-age=" + strconv.Itoa(maxAge)
	if isPrivate {
		cacheControl = "private, " + cacheControl
	} else {
		cacheControl = "public, " + cacheControl
	}
	c.Header("Cache-Control", cacheControl)
}
