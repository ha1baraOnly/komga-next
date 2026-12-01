package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Logger 全局日志实例
var Logger *zap.Logger

// InitLogger 初始化日志
func InitLogger(level, format string) error {
	var config zap.Config

	if format == "json" {
		config = zap.NewProductionConfig()
	} else {
		config = zap.NewDevelopmentConfig()
		config.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	}

	// 设置日志级别
	switch level {
	case "debug":
		config.Level = zap.NewAtomicLevelAt(zap.DebugLevel)
	case "info":
		config.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
	case "warn":
		config.Level = zap.NewAtomicLevelAt(zap.WarnLevel)
	case "error":
		config.Level = zap.NewAtomicLevelAt(zap.ErrorLevel)
	default:
		config.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
	}

	var err error
	Logger, err = config.Build()
	if err != nil {
		return err
	}

	return nil
}

// LoggerMiddleware 日志中间件
func LoggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		// 处理请求
		c.Next()

		// 记录日志
		latency := time.Since(start)
		status := c.Writer.Status()

		fields := []zap.Field{
			zap.Int("status", status),
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.String("query", query),
			zap.String("ip", c.ClientIP()),
			zap.String("user-agent", c.Request.UserAgent()),
			zap.Duration("latency", latency),
		}

		if len(c.Errors) > 0 {
			fields = append(fields, zap.String("errors", c.Errors.String()))
		}

		switch {
		case status >= http.StatusInternalServerError:
			Logger.Error("Server error", fields...)
		case status == http.StatusUnauthorized:
			// 401 errors are common and often due to frontend probing/concurrency, treat as INFO
			Logger.Info("Unauthorized access", fields...)
		case status >= http.StatusBadRequest:
			Logger.Warn("Client error", fields...)
		default:
			Logger.Info("Request", fields...)
		}
	}
}

// RecoveryMiddleware 恢复中间件，处理 panic
func RecoveryMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				Logger.Error("Panic recovered",
					zap.Any("error", err),
					zap.String("path", c.Request.URL.Path),
					zap.String("method", c.Request.Method),
					zap.Stack("stacktrace"),
				)

				c.AbortWithStatusJSON(http.StatusInternalServerError, ErrorResponse{
					Code:    http.StatusInternalServerError,
					Message: "Internal Server Error",
				})
			}
		}()
		c.Next()
	}
}

// ErrorResponse 统一错误响应结构
type ErrorResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Details interface{} `json:"details,omitempty"`
}

// NewErrorResponse 创建错误响应
func NewErrorResponse(code int, message string) ErrorResponse {
	return ErrorResponse{
		Code:    code,
		Message: message,
	}
}

// NewErrorResponseWithDetails 创建带详情的错误响应
func NewErrorResponseWithDetails(code int, message string, details interface{}) ErrorResponse {
	return ErrorResponse{
		Code:    code,
		Message: message,
		Details: details,
	}
}

// AbortWithError 中止请求并返回错误响应
func AbortWithError(c *gin.Context, code int, message string) {
	if code == http.StatusUnauthorized {
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/opds/") || (strings.HasPrefix(path, "/api/v1/books/") && strings.Contains(path, "/pages")) {
			c.Header("WWW-Authenticate", `Basic realm="Komga"`)
		}
	}
	c.AbortWithStatusJSON(code, NewErrorResponse(code, message))
}

// AbortWithErrorDetails 中止请求并返回带详情的错误响应
func AbortWithErrorDetails(c *gin.Context, code int, message string, details interface{}) {
	c.AbortWithStatusJSON(code, NewErrorResponseWithDetails(code, message, details))
}
