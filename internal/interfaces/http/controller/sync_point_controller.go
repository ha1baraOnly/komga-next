package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
)

// SyncPointController 同步点控制器
type SyncPointController struct {
	lifecycle *service.SyncPointLifecycle
}

// NewSyncPointController 创建同步点控制器
func NewSyncPointController() *SyncPointController {
	return &SyncPointController{
		lifecycle: service.NewSyncPointLifecycle(),
	}
}

// SyncPointRequest 同步点请求
type SyncPointRequest struct {
	BookID   string  `json:"bookId" binding:"required"`
	Progress float64 `json:"progress"`
	Position string  `json:"position"`
}

// CreateSyncPoint 创建同步点
// POST /api/v1/sync-points
func (c *SyncPointController) CreateSyncPoint(ctx *gin.Context) {
	var req SyncPointRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userID := ctx.GetString("userId")
	if userID == "" {
		userID = "anonymous"
	}

	syncType := service.SyncPointType(ctx.DefaultQuery("type", "KOBO"))
	syncPoint := c.lifecycle.CreateSyncPoint(userID, syncType, req.BookID, req.Progress, req.Position)

	ctx.JSON(http.StatusCreated, syncPoint)
}

// GetUserSyncPoints 获取用户同步点
// GET /api/v1/sync-points
func (c *SyncPointController) GetUserSyncPoints(ctx *gin.Context) {
	// 在实际场景中, 从存储获取同步点
	// 这里返回空列表作为示例
	ctx.JSON(http.StatusOK, []*service.SyncPoint{})
}

// UpdateProgress 更新同步进度
// PUT /api/v1/sync-points/:id
func (c *SyncPointController) UpdateProgress(ctx *gin.Context) {
	var req SyncPointRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 在实际场景中需要从存储获取并更新
	ctx.JSON(http.StatusOK, gin.H{"message": "progress updated"})
}

// DeleteSyncPoint 删除同步点
// DELETE /api/v1/sync-points/:id
func (c *SyncPointController) DeleteSyncPoint(ctx *gin.Context) {
	ctx.JSON(http.StatusNoContent, nil)
}

// RegisterRoutes 注册路由
func (c *SyncPointController) RegisterRoutes(r *gin.RouterGroup) {
	group := r.Group("/sync-points")
	{
		group.GET("", c.GetUserSyncPoints)
		group.POST("", c.CreateSyncPoint)
		group.PUT("/:id", c.UpdateProgress)
		group.DELETE("/:id", c.DeleteSyncPoint)
	}
}
