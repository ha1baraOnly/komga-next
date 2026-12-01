package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// HistoryHandler 历史事件处理器
type HistoryHandler struct {
	repo repository.HistoricalEventDtoRepository
}

// NewHistoryHandler 创建历史事件处理器
func NewHistoryHandler(repo repository.HistoricalEventDtoRepository) *HistoryHandler {
	return &HistoryHandler{repo: repo}
}

// RegisterRoutes 注册路由
func (h *HistoryHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/history", middleware.RequireRole("ADMIN"), h.GetHistoricalEvents)
}

// GetHistoricalEvents 获取历史事件列表
// @Summary 获取历史事件列表
// @Description 获取服务器历史事件，需要管理员权限
// @Tags History
// @Produce json
// @Param page query int false "页码 (0-indexed)"
// @Param size query int false "每页大小"
// @Param sort query []string false "排序 (格式: property,asc|desc)"
// @Success 200 {object} model.Page[model.HistoricalEventDto]
// @Failure 400 {object} middleware.ErrorResponse
// @Router /api/v1/history [get]
func (h *HistoryHandler) GetHistoricalEvents(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)

	// 解析排序参数
	sortParams := c.QueryArray("sort")
	var sorts []model.Sort
	for _, s := range sortParams {
		parts := strings.Split(s, ",")
		property := parts[0]
		direction := "ASC"
		if len(parts) > 1 {
			if strings.ToUpper(parts[1]) == "DESC" {
				direction = "DESC"
			}
		}
		sorts = append(sorts, model.Sort{Property: property, Direction: direction})
	}

	// 默认按时间戳降序排序
	if len(sorts) == 0 {
		sorts = append(sorts, model.Sort{Property: "timestamp", Direction: "DESC"})
	}

	pageable := model.NewPageable(page, size, sorts...)

	result, err := h.repo.FindAll(c.Request.Context(), pageable)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, result)
}
