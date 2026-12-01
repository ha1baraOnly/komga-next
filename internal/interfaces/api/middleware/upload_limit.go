package middleware

import "github.com/gin-gonic/gin"

// maxUploadFileSizeBytesKey 是 gin.Context 中存储上传大小上限的键。
const maxUploadFileSizeBytesKey = "komga.maxUploadFileSizeBytes"

// DefaultMaxUploadFileSizeBytes 默认上传大小上限（10MiB，对齐上游 multipart max-file-size）。
const DefaultMaxUploadFileSizeBytes int64 = 10 * 1024 * 1024

// MaxUploadFileSizeBytesMiddleware 将配置的上传大小上限写入请求上下文。
func MaxUploadFileSizeBytesMiddleware(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(maxUploadFileSizeBytesKey, maxBytes)
		c.Next()
	}
}

// GetMaxUploadFileSizeBytes 读取请求上下文中的上传大小上限；未配置时返回默认值。
func GetMaxUploadFileSizeBytes(c *gin.Context) int64 {
	if v, ok := c.Get(maxUploadFileSizeBytesKey); ok {
		if maxBytes, ok := v.(int64); ok && maxBytes > 0 {
			return maxBytes
		}
	}
	return DefaultMaxUploadFileSizeBytes
}
