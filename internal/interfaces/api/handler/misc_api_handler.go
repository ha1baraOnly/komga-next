package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

var clientSettingKeyPattern = regexp.MustCompile(`^[a-z](?:[a-z0-9_-]*[a-z0-9])*(?:\.[a-z0-9](?:[a-z0-9_-]*[a-z0-9])*)*$`)

// ClientSettingsHandler 客户端设置处理器
type ClientSettingsHandler struct {
	repo repository.ClientSettingsRepository
}

// NewClientSettingsHandler 创建客户端设置处理器
func NewClientSettingsHandler(repo repository.ClientSettingsRepository) *ClientSettingsHandler {
	return &ClientSettingsHandler{
		repo: repo,
	}
}

// RegisterRoutes 注册路由
func (h *ClientSettingsHandler) RegisterRoutes(publicGroup, authGroup *gin.RouterGroup, authMiddleware, optionalAuthMiddleware gin.HandlerFunc) {
	publicGroup.GET("/client-settings/global/list", optionalAuthMiddleware, h.GetGlobalSettingsList)

	// 全局客户端设置
	global := authGroup.Group("/client-settings/global")
	global.Use(authMiddleware)
	{
		global.GET("", h.GetGlobalSettings)
		global.PATCH("", middleware.RequireRole("ADMIN"), h.UpdateGlobalSettings)
		global.DELETE("", middleware.RequireRole("ADMIN"), h.DeleteGlobalSettings)
	}

	// 用户客户端设置
	user := authGroup.Group("/client-settings/user")
	user.Use(authMiddleware)
	{
		user.GET("", h.GetUserSettings)
		user.PATCH("", h.UpdateUserSettings)
		user.DELETE("", h.DeleteUserSettings)
		user.GET("/list", h.GetUserSettingsList)
	}
}

// GetGlobalSettings 获取全局客户端设置
// @Summary 获取全局客户端设置
// @Tags Client Settings
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/client-settings/global [get]
func (h *ClientSettingsHandler) GetGlobalSettings(c *gin.Context) {
	settings, err := h.repo.FindAllGlobal(c.Request.Context(), false)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, settings)
}

// UpdateGlobalSettings 更新全局客户端设置
// @Summary 更新全局客户端设置
// @Tags Client Settings
// @Accept json
// @Success 204
// @Router /api/v1/client-settings/global [patch]
func (h *ClientSettingsHandler) UpdateGlobalSettings(c *gin.Context) {
	var newSettings map[string]interface{}
	if err := c.ShouldBindJSON(&newSettings); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !validateClientSettingKeys(c, newSettings) {
		return
	}

	ctx := c.Request.Context()
	for k, v := range newSettings {
		strVal := ""
		allowUnauthorized := false

		if m, ok := v.(map[string]interface{}); ok {
			if val, ok := m["value"]; ok {
				if s, ok := val.(string); ok {
					strVal = s
				} else {
					b, _ := json.Marshal(val)
					strVal = string(b)
				}
			} else {
				b, _ := json.Marshal(v)
				strVal = string(b)
			}

			if au, ok := m["allowUnauthorized"]; ok {
				if b, ok := au.(bool); ok {
					allowUnauthorized = b
				}
			}
		} else if s, ok := v.(string); ok {
			strVal = s
		} else {
			b, _ := json.Marshal(v)
			strVal = string(b)
		}

		if err := h.repo.SaveGlobal(ctx, k, strVal, allowUnauthorized); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	c.Status(http.StatusNoContent)
}

// DeleteGlobalSettings 删除全局客户端设置
// @Summary 删除全局客户端设置
// @Tags Client Settings
// @Success 204
// @Router /api/v1/client-settings/global [delete]
func (h *ClientSettingsHandler) DeleteGlobalSettings(c *gin.Context) {
	keys, ok := bindClientSettingKeys(c)
	if !ok {
		return
	}
	if err := h.repo.DeleteGlobalByKeys(c.Request.Context(), keys); err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete global client settings"})
		return
	}
	c.Status(http.StatusNoContent)
}

// GetGlobalSettingsList 获取全局设置键列表
// @Summary 获取全局设置键列表
// @Tags Client Settings
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/client-settings/global/list [get]
func (h *ClientSettingsHandler) GetGlobalSettingsList(c *gin.Context) {
	onlyUnauthorized := middleware.GetUserID(c) == ""
	settings, err := h.repo.FindAllGlobal(c.Request.Context(), onlyUnauthorized)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, settings)
}

// GetUserSettings 获取用户客户端设置
// @Summary 获取用户客户端设置
// @Tags Client Settings
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/client-settings/user [get]
func (h *ClientSettingsHandler) GetUserSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	settings, err := h.repo.FindAllUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, settings)
}

// UpdateUserSettings 更新用户客户端设置
// @Summary 更新用户客户端设置
// @Tags Client Settings
// @Accept json
// @Success 204
// @Router /api/v1/client-settings/user [patch]
func (h *ClientSettingsHandler) UpdateUserSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var newSettings map[string]interface{}
	if err := c.ShouldBindJSON(&newSettings); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !validateClientSettingKeys(c, newSettings) {
		return
	}

	ctx := c.Request.Context()
	for k, v := range newSettings {
		strVal := ""
		if m, ok := v.(map[string]interface{}); ok {
			if val, ok := m["value"]; ok {
				if s, ok := val.(string); ok {
					strVal = s
				} else {
					b, _ := json.Marshal(val)
					strVal = string(b)
				}
			} else {
				b, _ := json.Marshal(v)
				strVal = string(b)
			}
		} else if s, ok := v.(string); ok {
			strVal = s
		} else {
			b, _ := json.Marshal(v)
			strVal = string(b)
		}

		if err := h.repo.SaveForUser(ctx, userID, k, strVal); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	c.Status(http.StatusNoContent)
}

// DeleteUserSettings 删除用户客户端设置
// @Summary 删除用户客户端设置
// @Tags Client Settings
// @Success 204
// @Router /api/v1/client-settings/user [delete]
func (h *ClientSettingsHandler) DeleteUserSettings(c *gin.Context) {
	userID := middleware.GetUserID(c)
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	keys, ok := bindClientSettingKeys(c)
	if !ok {
		return
	}
	if err := h.repo.DeleteByUserIDAndKeys(c.Request.Context(), userID, keys); err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete user client settings"})
		return
	}
	c.Status(http.StatusNoContent)
}

// validateClientSettingKeys 校验 PATCH 请求体的全部 key 格式，任一非法则整体拒绝（400）。
func validateClientSettingKeys(c *gin.Context, settings map[string]interface{}) bool {
	for key := range settings {
		if !clientSettingKeyPattern.MatchString(key) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid client setting keys"})
			return false
		}
	}
	return true
}

func bindClientSettingKeys(c *gin.Context) ([]string, bool) {
	var keys []string
	if err := c.ShouldBindJSON(&keys); err != nil || keys == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid client setting keys"})
		return nil, false
	}
	for _, key := range keys {
		if !clientSettingKeyPattern.MatchString(key) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid client setting keys"})
			return nil, false
		}
	}
	return keys, true
}

// GetUserSettingsList 获取用户设置键列表
// @Summary 获取用户设置键列表
// @Tags Client Settings
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/client-settings/user/list [get]
func (h *ClientSettingsHandler) GetUserSettingsList(c *gin.Context) {
	userID := middleware.GetUserID(c)
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	settings, err := h.repo.FindAllUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, settings)
}

// PageHashHandler 页面哈希处理器
// 对齐上游 PageHashController：match/unknown 即时聚合，known 物化 + 缩略图存储，
// 删除经 REMOVE_HASHED_PAGES 任务异步执行（202）。
type PageHashHandler struct {
	repo           repository.PageHashRepository
	bookService    service.BookService
	taskService    service.TaskService
	imageProcessor service.ThumbnailImageProcessor
}

// NewPageHashHandler 创建页面哈希处理器
func NewPageHashHandler(
	repo repository.PageHashRepository,
	bookService service.BookService,
	taskService service.TaskService,
	imageProcessor service.ThumbnailImageProcessor,
) *PageHashHandler {
	return &PageHashHandler{
		repo:           repo,
		bookService:    bookService,
		taskService:    taskService,
		imageProcessor: imageProcessor,
	}
}

// RegisterRoutes 注册路由
func (h *PageHashHandler) RegisterRoutes(r *gin.RouterGroup) {
	group := r.Group("/page-hashes")
	group.Use(middleware.RequireRole("ADMIN"))
	{
		group.GET("", h.GetPageHashes)
		group.POST("", h.CreateOrUpdatePageHash)
		group.PUT("", h.CreateOrUpdatePageHash)
		group.GET("/unknown", h.GetUnknownHashes)
		group.GET("/unknown/:pageHash/thumbnail", h.GetUnknownHashThumbnail)
		group.GET("/:pageHash", h.GetPageHashMatches)
		group.PUT("/:pageHash", h.UpdatePageHashAction)
		group.GET("/:pageHash/thumbnail", h.GetPageHashThumbnail)
		group.POST("/:pageHash/delete-all", h.DeleteAllMatchingPages)
		group.POST("/:pageHash/delete-match", h.DeleteMatchingPage)
	}
}

// parsePageHashSorts 解析 sort=key,(asc|desc) 多值查询参数（项目惯例）
func parsePageHashSorts(c *gin.Context) []repository.PageHashSort {
	var sorts []repository.PageHashSort
	for _, raw := range c.QueryArray("sort") {
		parts := strings.SplitN(raw, ",", 2)
		property := strings.TrimSpace(parts[0])
		if property == "" {
			continue
		}
		sorts = append(sorts, repository.PageHashSort{
			Property:   property,
			Descending: len(parts) == 2 && strings.EqualFold(strings.TrimSpace(parts[1]), "desc"),
		})
	}
	return sorts
}

// GetPageHashes 获取已知页面哈希列表
// @Summary 获取已知页面哈希列表
// @Tags Page Hashes
// @Produce json
// @Param action query []string false "Action filter (DELETE_AUTO/DELETE_MANUAL/IGNORE)"
// @Param sort query []string false "Sort clauses"
// @Success 200 {object} dto.PageResponse[any]
// @Router /api/v1/page-hashes [get]
func (h *PageHashHandler) GetPageHashes(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)

	var actions []model.PageHashAction
	for _, raw := range c.QueryArray("action") {
		action := model.PageHashAction(strings.TrimSpace(raw))
		switch action {
		case model.PageHashActionDeleteAuto, model.PageHashActionDeleteManual, model.PageHashActionIgnore:
			actions = append(actions, action)
		}
	}

	knowns, total, err := h.repo.FindAllKnown(c.Request.Context(), actions, parsePageHashSorts(c), page+1, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToPageHashKnownDTOList(knowns), total, page, size))
}

func validPageHashAction(action dto.PageHashAction) bool {
	switch action {
	case dto.PageHashActionDeleteAuto, dto.PageHashActionDeleteManual, dto.PageHashActionIgnore:
		return true
	}
	return false
}

// CreateOrUpdatePageHash 标记重复页面为已知（不存在则创建并提取缩略图，存在则仅更新 action）
// @Summary 标记重复页面为已知
// @Tags Page Hashes
// @Accept json
// @Produce json
// @Param request body dto.PageHashCreationDTO true "页面哈希创建请求"
// @Success 202
// @Failure 400 {object} map[string]string
// @Router /api/v1/page-hashes [put]
func (h *PageHashHandler) CreateOrUpdatePageHash(c *gin.Context) {
	var req dto.PageHashCreationDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !validPageHashAction(req.Action) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid action"})
		return
	}

	ctx := c.Request.Context()
	existing, err := h.repo.FindKnownByHash(ctx, req.Hash)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if existing != nil {
		// 对齐上游 existing.copy(action)：仅更新 action，其余字段保留
		existing.Action = model.PageHashAction(req.Action)
		if err := h.repo.UpdateKnown(ctx, existing); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusAccepted)
		return
	}

	known := &model.PageHashKnown{
		Hash:      req.Hash,
		Size:      req.Size,
		Action:    model.PageHashAction(req.Action),
		CreatedAt: time.Now().UTC(),
	}
	if err := h.repo.CreateKnown(ctx, known); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// insert 时提取 500px 缩略图存储（对齐上游）；提取失败不阻断创建
	if thumbnail, _, err := h.extractPageThumbnail(ctx, req.Hash, 500); err == nil && len(thumbnail) > 0 {
		if err := h.repo.UpsertKnownThumbnail(ctx, req.Hash, thumbnail); err != nil {
			log.Printf("failed to store page hash thumbnail for %s: %v", req.Hash, err)
		}
	}

	c.Status(http.StatusAccepted)
}

// extractPageThumbnail 提取指定哈希第一个匹配页的图像，maxEdge > 0 时缩放
func (h *PageHashHandler) extractPageThumbnail(ctx context.Context, hash string, maxEdge int) ([]byte, string, error) {
	if h.bookService == nil {
		return nil, "", fmt.Errorf("bookService not available")
	}
	matches, _, err := h.repo.FindMatchesByHash(ctx, hash, nil, 1, 1)
	if err != nil {
		return nil, "", err
	}
	if len(matches) == 0 {
		return nil, "", fmt.Errorf("no matches for hash")
	}
	match := matches[0]
	content, mediaType, err := h.bookService.GetPageContent(ctx, match.BookID, match.PageNumber-1)
	if err != nil {
		return nil, "", err
	}
	if maxEdge > 0 && h.imageProcessor != nil {
		return h.imageProcessor.GenerateThumbnailMaxEdge(ctx, content, mediaType, maxEdge)
	}
	return content, mediaType, nil
}

// GetPageHashMatches 获取指定哈希的匹配页列表
// @Summary 获取指定页面哈希的匹配列表
// @Tags Page Hashes
// @Produce json
// @Param pageHash path string true "Page Hash"
// @Success 200 {object} dto.PageResponse[any]
// @Router /api/v1/page-hashes/{pageHash} [get]
func (h *PageHashHandler) GetPageHashMatches(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	hash := c.Param("pageHash")

	matches, total, err := h.repo.FindMatchesByHash(c.Request.Context(), hash, parsePageHashSorts(c), page+1, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToPageHashMatchDTOList(matches), total, page, size))
}

// UpdatePageHashAction 更新指定已知哈希的 action
// @Summary 更新页面哈希动作
// @Tags Page Hashes
// @Accept json
// @Param pageHash path string true "Page Hash"
// @Success 202
// @Router /api/v1/page-hashes/{pageHash} [put]
func (h *PageHashHandler) UpdatePageHashAction(c *gin.Context) {
	var req struct {
		Action dto.PageHashAction `json:"action" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !validPageHashAction(req.Action) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid action"})
		return
	}

	ctx := c.Request.Context()
	existing, err := h.repo.FindKnownByHash(ctx, c.Param("pageHash"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if existing == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "page hash not found"})
		return
	}
	existing.Action = model.PageHashAction(req.Action)
	if err := h.repo.UpdateKnown(ctx, existing); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusAccepted)
}

// GetPageHashThumbnail 获取已知哈希缩略图（PUT 创建时提取存储）
// @Summary 获取已知页面哈希缩略图
// @Tags Page Hashes
// @Produce image/jpeg
// @Param pageHash path string true "Page Hash"
// @Success 200 {file} binary
// @Router /api/v1/page-hashes/{pageHash}/thumbnail [get]
func (h *PageHashHandler) GetPageHashThumbnail(c *gin.Context) {
	thumbnail, err := h.repo.GetKnownThumbnail(c.Request.Context(), c.Param("pageHash"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if len(thumbnail) == 0 {
		c.Status(http.StatusNotFound)
		return
	}
	c.Data(http.StatusOK, "image/jpeg", thumbnail)
}

// GetUnknownHashThumbnail 动态提取未知哈希第一个匹配页的图像
// @Summary 获取未知页面哈希缩略图
// @Tags Page Hashes
// @Produce image/jpeg
// @Param pageHash path string true "Page Hash"
// @Param resize query int false "Resize to max edge"
// @Success 200 {file} binary
// @Router /api/v1/page-hashes/unknown/{pageHash}/thumbnail [get]
func (h *PageHashHandler) GetUnknownHashThumbnail(c *gin.Context) {
	resize := 0
	if raw := strings.TrimSpace(c.Query("resize")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			resize = parsed
		}
	}

	content, mediaType, err := h.extractPageThumbnail(c.Request.Context(), c.Param("pageHash"), resize)
	if err != nil || len(content) == 0 {
		c.Status(http.StatusNotFound)
		return
	}
	if mediaType == "" {
		mediaType = "image/jpeg"
	}
	c.Data(http.StatusOK, mediaType, content)
}

// fetchAllMatches 循环分页取全量匹配（删除操作需要全集）
func (h *PageHashHandler) fetchAllMatches(ctx context.Context, hash string) ([]*model.PageHashMatch, error) {
	var all []*model.PageHashMatch
	for page := 1; ; page++ {
		matches, total, err := h.repo.FindMatchesByHash(ctx, hash, nil, page, 500)
		if err != nil {
			return nil, err
		}
		all = append(all, matches...)
		if len(matches) == 0 || int64(len(all)) >= total {
			return all, nil
		}
	}
}

// enqueueRemoveHashedPages 按书分组创建 REMOVE_HASHED_PAGES 任务
func (h *PageHashHandler) enqueueRemoveHashedPages(ctx context.Context, hash string, matches []*model.PageHashMatch) error {
	if h.taskService == nil {
		return fmt.Errorf("taskService not available")
	}
	pagesByBook := make(map[string][]string)
	countByBook := make(map[string]int)
	for _, match := range matches {
		pagesByBook[match.BookID] = append(pagesByBook[match.BookID], match.FileName)
		countByBook[match.BookID]++
	}
	for bookID, pages := range pagesByBook {
		if _, err := h.taskService.CreateTask(ctx, model.TaskTypeRemoveHashedPages, map[string]interface{}{
			"bookId":         bookID,
			"pages":          pages,
			"hashes":         []string{hash},
			"hashPageCounts": map[string]int{hash: countByBook[bookID]},
		}); err != nil {
			return fmt.Errorf("create REMOVE_HASHED_PAGES task for book %s: %w", bookID, err)
		}
	}
	return nil
}

// DeleteAllMatchingPages 删除指定哈希的所有匹配页（异步任务）
// @Summary 删除所有匹配的页面
// @Tags Page Hashes
// @Param pageHash path string true "Page Hash"
// @Success 202
// @Router /api/v1/page-hashes/{pageHash}/delete-all [post]
func (h *PageHashHandler) DeleteAllMatchingPages(c *gin.Context) {
	ctx := c.Request.Context()
	hash := c.Param("pageHash")

	matches, err := h.fetchAllMatches(ctx, hash)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if len(matches) == 0 {
		c.Status(http.StatusAccepted)
		return
	}
	if err := h.enqueueRemoveHashedPages(ctx, hash, matches); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusAccepted)
}

// DeleteMatchingPage 删除指定哈希的单个匹配页（异步任务）
// @Summary 删除一个匹配的页面
// @Tags Page Hashes
// @Accept json
// @Param pageHash path string true "Page Hash"
// @Param request body dto.PageHashMatchDTO true "匹配信息"
// @Success 202
// @Router /api/v1/page-hashes/{pageHash}/delete-match [post]
func (h *PageHashHandler) DeleteMatchingPage(c *gin.Context) {
	var req dto.PageHashMatchDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(req.BookID) == "" || strings.TrimSpace(req.FileName) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bookId and fileName are required"})
		return
	}

	ctx := c.Request.Context()
	hash := c.Param("pageHash")
	match := &model.PageHashMatch{
		BookID:   req.BookID,
		FileName: req.FileName,
	}
	if err := h.enqueueRemoveHashedPages(ctx, hash, []*model.PageHashMatch{match}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusAccepted)
}

// GetUnknownHashes 获取未知页面哈希列表（即时聚合）
// @Summary 获取未知页面哈希列表
// @Tags Page Hashes
// @Produce json
// @Param sort query []string false "Sort clauses"
// @Success 200 {object} dto.PageResponse[any]
// @Router /api/v1/page-hashes/unknown [get]
func (h *PageHashHandler) GetUnknownHashes(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)

	unknowns, total, err := h.repo.FindAllUnknown(c.Request.Context(), parsePageHashSorts(c), page+1, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, dto.NewPageResponse(dto.ToPageHashUnknownDTOList(unknowns), total, page, size))
}

// HistoricalEventHandler 历史事件处理器
type HistoricalEventHandler struct{}

// NewHistoricalEventHandler 创建历史事件处理器
func NewHistoricalEventHandler() *HistoricalEventHandler {
	return &HistoricalEventHandler{}
}

// RegisterRoutes 注册路由
func (h *HistoricalEventHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/history", h.GetEvents)
}

// GetEvents 获取历史事件
// @Summary 获取历史事件
// @Tags History
// @Produce json
// @Param page query int false "Page number"
// @Param size query int false "Page size"
// @Success 200 {object} dto.PageResponse[dto.HistoricalEventDTO]
// @Router /api/v1/history [get]
func (h *HistoricalEventHandler) GetEvents(c *gin.Context) {
	page, size := middleware.GetPageRequest(c)
	c.JSON(http.StatusOK, dto.NewPageResponse([]dto.HistoricalEventDTO{}, 0, page, size))
}

// AnnouncementHandler 公告处理器
type AnnouncementHandler struct {
	dismissed map[string]bool
}

// NewAnnouncementHandler 创建公告处理器
func NewAnnouncementHandler() *AnnouncementHandler {
	return &AnnouncementHandler{
		dismissed: make(map[string]bool),
	}
}

// RegisterRoutes 注册路由
func (h *AnnouncementHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/announcements", h.GetAnnouncements)
	r.PUT("/announcements", h.MarkAnnouncementsRead)
}

// GetAnnouncements 获取公告列表
// @Summary 获取公告列表
// @Tags Announcements
// @Produce json
// @Success 200 {array} dto.AnnouncementDTO
// @Router /api/v1/announcements [get]
func (h *AnnouncementHandler) GetAnnouncements(c *gin.Context) {
	c.JSON(http.StatusOK, []dto.AnnouncementDTO{})
}

// MarkAnnouncementsRead 标记公告为已读
// @Summary 标记公告为已读
// @Tags Announcements
// @Accept json
// @Success 200
// @Router /api/v1/announcements [put]
func (h *AnnouncementHandler) MarkAnnouncementsRead(c *gin.Context) {
	var ids []string
	if err := c.ShouldBindJSON(&ids); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	for _, id := range ids {
		h.dismissed[id] = true
	}
	c.Status(http.StatusOK)
}

// ReleaseHandler 版本发布处理器
type ReleaseHandler struct{}

// NewReleaseHandler 创建版本发布处理器
func NewReleaseHandler() *ReleaseHandler {
	return &ReleaseHandler{}
}

// RegisterRoutes 注册路由
func (h *ReleaseHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/releases", h.GetReleases)
}

// GetReleases 获取版本发布信息
// @Summary 获取版本发布信息
// @Tags Releases
// @Produce json
// @Success 200 {array} dto.ReleaseDTO
// @Router /api/v1/releases [get]
func (h *ReleaseHandler) GetReleases(c *gin.Context) {
	c.JSON(http.StatusOK, []dto.ReleaseDTO{})
}

// SyncPointHandler 同步点处理器
type SyncPointHandler struct{}

// NewSyncPointHandler 创建同步点处理器
func NewSyncPointHandler() *SyncPointHandler {
	return &SyncPointHandler{}
}

// RegisterRoutes 注册路由
func (h *SyncPointHandler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/syncpoints/me", h.GetMySyncPoints)
	r.DELETE("/syncpoints/me", h.DeleteMySyncPoints)
}

// GetMySyncPoints 获取当前用户同步点
// @Summary 获取当前用户同步点
// @Tags Sync Points
// @Produce json
// @Success 200 {array} interface{}
// @Router /api/v1/syncpoints/me [get]
func (h *SyncPointHandler) GetMySyncPoints(c *gin.Context) {
	c.JSON(http.StatusOK, []interface{}{})
}

// DeleteMySyncPoints 删除当前用户同步点
// @Summary 删除当前用户同步点
// @Tags Sync Points
// @Success 204
// @Router /api/v1/syncpoints/me [delete]
func (h *SyncPointHandler) DeleteMySyncPoints(c *gin.Context) {
	c.Status(http.StatusNoContent)
}
