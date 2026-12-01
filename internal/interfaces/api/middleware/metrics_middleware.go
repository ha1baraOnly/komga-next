package middleware

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/observability"
)

// MetricsMiddleware 记录 HTTP 请求 metrics
func MetricsMiddleware(provider *observability.MetricsProvider) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		duration := time.Since(start)
		status := strconv.Itoa(c.Writer.Status())
		method := c.Request.Method
		path := c.FullPath()
		if path == "" {
			path = "unknown"
		}

		// 记录请求 metrics
		provider.RecordHTTPRequest(c.Request.Context(), method, path, status, duration)
		provider.RecordHTTPResponseSize(c.Request.Context(), method, path, status, int64(c.Writer.Size()))
	}
}
