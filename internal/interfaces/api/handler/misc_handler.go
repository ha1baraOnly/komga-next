package handler

import (
	"fmt"
	"io"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// Version information - will be set by build flags
var (
	Version   = "dev"
	GitCommit = "unknown"
	GitBranch = "unknown"
	BuildTime = "unknown"
)

// SSEHandler SSE 处理器
type SSEHandler struct {
	broker *sse.Broker
}

// NewSSEHandler 创建 SSE 处理器
func NewSSEHandler(broker *sse.Broker) *SSEHandler {
	return &SSEHandler{broker: broker}
}

// RegisterRoutes 注册路由
func (h *SSEHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/sse/v1/events", h.Stream)
}

// Stream 处理 SSE 连接
func (h *SSEHandler) Stream(c *gin.Context) {
	userID := middleware.GetUserID(c)

	// 设置 SSE 响应头
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")

	// 创建客户端
	client := &sse.Client{
		ID:      utils.GenerateTSID().String(),
		UserID:  userID,
		IsAdmin: middleware.IsAdmin(c),
		Send:    make(chan sse.Event, 10),
		Done:    make(chan struct{}),
	}

	// 注册客户端
	if !h.broker.Register(client) {
		return
	}
	defer h.broker.Unregister(client)

	// 创建 done 通道监听客户端断开
	clientGone := c.Request.Context().Done()

	// 发送初始连接成功事件
	fmt.Fprintf(c.Writer, "event: connected\ndata: {\"clientId\":\"%s\"}\n\n", client.ID)
	c.Writer.Flush()

	// 心跳定时器
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-clientGone:
			return
		case <-ticker.C:
			// 发送心跳
			fmt.Fprintf(c.Writer, ": heartbeat\n\n")
			c.Writer.Flush()
		case event, ok := <-client.Send:
			if !ok {
				return
			}
			// 发送事件
			fmt.Fprint(c.Writer, sse.FormatEvent(event))
			c.Writer.Flush()
		}
	}
}

// HealthHandler 健康检查处理器
type HealthHandler struct{}

// NewHealthHandler 创建健康检查处理器
func NewHealthHandler() *HealthHandler {
	return &HealthHandler{}
}

// RegisterRoutes 注册路由
func (h *HealthHandler) RegisterRoutes(r *gin.Engine) {
	r.GET("/health", h.Health)
	r.GET("/actuator/health", h.Health)
	r.GET("/actuator/info", h.Info)
}

// Health 健康检查
func (h *HealthHandler) Health(c *gin.Context) {
	c.JSON(200, gin.H{
		"status": "UP",
		"time":   time.Now().UTC(),
	})
}

// Info 获取服务器信息
// @Summary 获取服务器信息(版本/构建信息)
// @Tags Management
// @Produce json
// @Success 200 {object} dto.ActuatorInfoDTO
// @Router /actuator/info [get]
func (h *HealthHandler) Info(c *gin.Context) {
	info := dto.ActuatorInfoDTO{
		Git: dto.ActuatorGitDTO{
			Branch: GitBranch,
			Commit: struct {
				ID   string `json:"id"`
				Time string `json:"time"`
			}{
				ID:   GitCommit,
				Time: BuildTime,
			},
		},
		Build: dto.ActuatorBuildDTO{
			Artifact: "komga-next",
			Name:     "Komga Next",
			Version:  Version,
			Time:     BuildTime,
		},
	}
	c.JSON(200, info)
}

// ClaimInfoHandler Claim 信息处理器
type ClaimInfoHandler struct {
	userService service.UserService
}

// NewClaimInfoHandler 创建 Claim 信息处理器
func NewClaimInfoHandler(userService service.UserService) *ClaimInfoHandler {
	return &ClaimInfoHandler{
		userService: userService,
	}
}

// RegisterRoutes 注册路由
func (h *ClaimInfoHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/claim-status", h.ClaimStatus)
}

// ClaimStatus 获取 claim 状态
func (h *ClaimInfoHandler) ClaimStatus(c *gin.Context) {
	count, err := h.userService.Count(c.Request.Context())
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{
		"isClaimed": count > 0,
	})
}

// StreamHandler 流式传输处理（用于大文件）
func StreamHandler(r io.Reader, contentType string, c *gin.Context) {
	c.Header("Content-Type", contentType)
	io.Copy(c.Writer, r)
}
