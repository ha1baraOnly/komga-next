package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// TaskHandler 任务处理器
type TaskHandler struct {
	taskRepo repository.TaskRepository
}

// NewTaskHandler 创建任务处理器
func NewTaskHandler(taskRepo repository.TaskRepository) *TaskHandler {
	return &TaskHandler{taskRepo: taskRepo}
}

// RegisterRoutes 注册路由
func (h *TaskHandler) RegisterRoutes(r *gin.RouterGroup) {
	tasks := r.Group("/tasks")
	{
		tasks.GET("", h.GetTasks)
		tasks.DELETE("", middleware.RequireRole("ADMIN"), h.EmptyTaskQueue)
	}
}

// GetTasks 获取任务队列状态
// @Summary 获取任务队列状态
// @Tags Tasks
// @Produce json
// @Success 200 {object} dto.TaskQueueStatusDTO
// @Router /api/v1/tasks [get]
func (h *TaskHandler) GetTasks(c *gin.Context) {
	// CountByStatus is available but we want total count of all tasks or pending?
	// Based on Java code: tasksRepository.count() (all tasks) or countByType().
	// Typically we want a breakdown.
	// The repo method CountByStatus returns map[model.TaskStatus]int64.
	// We can sum them up for total count.

	// Re-checking repo definition locally from previous step:
	// CountByType(ctx) map[string]int64

	typeCounts, err := h.taskRepo.CountByType(c.Request.Context())
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	total := int64(0)
	resultMap := make(map[string]int)
	for k, v := range typeCounts {
		resultMap[k] = int(v)
		total += v
	}

	c.JSON(http.StatusOK, dto.TaskQueueStatusDTO{
		Count:       int(total),
		CountByType: resultMap,
	})
}

// EmptyTaskQueue 清空任务队列
// @Summary Clear task queue
// @Description Cancel all tasks queued
// @Tags Tasks
// @Accept json
// @Produce json
// @Success 200 {integer} int "Number of tasks deleted"
// @Router /api/v1/tasks [delete]
func (h *TaskHandler) EmptyTaskQueue(c *gin.Context) {
	count, err := h.taskRepo.DeleteAllWithoutOwner(c.Request.Context())
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, count)
}
