package handler

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// SettingsHandler 设置处理器
type SettingsHandler struct {
	settingsService        *service.SettingsService
	maxUploadFileSizeBytes int64
	effectiveServerPort    int
	configServerPort       *int
}

// SettingsHandlerOption 设置处理器可选依赖
type SettingsHandlerOption func(*SettingsHandler)

// WithSettingsMaxUploadFileSizeBytes 注入上传大小上限（用于公共设置读取）
func WithSettingsMaxUploadFileSizeBytes(maxBytes int64) SettingsHandlerOption {
	return func(h *SettingsHandler) {
		h.maxUploadFileSizeBytes = maxBytes
	}
}

// WithSettingsServerPortResolution 注入端口解析结果：effective 为实际绑定端口，config 为显式环境配置（未显式配置为 nil）
func WithSettingsServerPortResolution(effective int, config *int) SettingsHandlerOption {
	return func(h *SettingsHandler) {
		h.effectiveServerPort = effective
		h.configServerPort = config
	}
}

// NewSettingsHandler 创建设置处理器
func NewSettingsHandler(settingsService *service.SettingsService, opts ...SettingsHandlerOption) *SettingsHandler {
	h := &SettingsHandler{
		settingsService:        settingsService,
		maxUploadFileSizeBytes: middleware.DefaultMaxUploadFileSizeBytes,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// RegisterRoutes 注册路由
// 对齐上游：GET 对所有已认证用户开放（非管理员只读公共子集），PATCH 限 ADMIN。
func (h *SettingsHandler) RegisterRoutes(r *gin.RouterGroup) {
	settings := r.Group("/settings")
	{
		settings.GET("", h.GetSettings)
		settings.PATCH("", middleware.RequireRole("ADMIN"), h.UpdateSettings)
	}
}

// GetSettings 获取服务器设置
// @Summary 获取服务器设置
// @Tags Server Settings
// @Produce json
// @Success 200 {object} dto.SettingsDTO
// @Router /api/v1/settings [get]
func (h *SettingsHandler) GetSettings(c *gin.Context) {
	// 非管理员只读公共子集（对齐上游 SettingsDto.public()）
	if !middleware.IsAdmin(c) {
		maxUpload := h.maxUploadFileSizeBytes
		c.JSON(http.StatusOK, dto.SettingsDTO{
			MaxUploadFileSizeBytes: &maxUpload,
		})
		return
	}

	settings := h.settingsService.GetSettings(c.Request.Context())

	deleteEmptyCollections := settings.DeleteEmptyCollections
	deleteEmptyReadLists := settings.DeleteEmptyReadLists
	rememberMeDays := int64(settings.RememberMeDays)
	thumbnailSize := dto.ThumbnailSizeDTO(toThumbnailSizeValue(settings.ThumbnailSize))
	taskPoolSize := settings.TaskPoolSize
	koboProxy := false
	maxUpload := h.maxUploadFileSizeBytes

	effectivePort := h.effectiveServerPort
	if effectivePort <= 0 {
		effectivePort = settings.ServerPort
	}
	serverPort := dto.SettingMultiSourceDTO[*int]{
		ConfigurationSource: h.configServerPort,
		DatabaseSource:      h.settingsService.GetServerPortOrNull(c.Request.Context()),
		EffectiveValue:      &effectivePort,
	}
	contextPath := "/"
	serverContextPath := dto.SettingMultiSourceDTO[*string]{
		ConfigurationSource: nil,
		DatabaseSource:      nil,
		EffectiveValue:      &contextPath,
	}
	kepubifyPath := dto.SettingMultiSourceDTO[*string]{}

	c.JSON(http.StatusOK, dto.SettingsDTO{
		DeleteEmptyCollections: &deleteEmptyCollections,
		DeleteEmptyReadLists:   &deleteEmptyReadLists,
		RememberMeDurationDays: &rememberMeDays,
		ThumbnailSize:          &thumbnailSize,
		TaskPoolSize:           &taskPoolSize,
		ServerPort:             &serverPort,
		ServerContextPath:      &serverContextPath,
		KoboProxy:              &koboProxy,
		KoboPort:               nil,
		KepubifyPath:           &kepubifyPath,
		MaxUploadFileSizeBytes: &maxUpload,
	})
}

// UpdateSettings 更新服务器设置
// @Summary 更新服务器设置
// @Tags Server Settings
// @Accept json
// @Param body body dto.SettingsUpdateDTO true "Settings to update"
// @Success 204
// @Router /api/v1/settings [patch]
func (h *SettingsHandler) UpdateSettings(c *gin.Context) {
	var req dto.SettingsUpdateDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 获取当前设置
	settings := h.settingsService.GetSettings(c.Request.Context())

	// 更新字段
	if req.DeleteEmptyCollections != nil {
		settings.DeleteEmptyCollections = *req.DeleteEmptyCollections
	}
	if req.DeleteEmptyReadLists != nil {
		settings.DeleteEmptyReadLists = *req.DeleteEmptyReadLists
	}
	if req.RememberMeDurationDays != nil {
		settings.RememberMeDays = int(*req.RememberMeDurationDays)
	}
	if req.ThumbnailSize != nil {
		settings.ThumbnailSize = fromThumbnailSizeValue(*req.ThumbnailSize)
	}
	if req.TaskPoolSize != nil {
		settings.TaskPoolSize = *req.TaskPoolSize
	}

	// 常规设置与显式 serverPort 作为一个更新单元提交，避免非法值或数据库错误造成部分修改。
	if err := h.settingsService.UpdateSettingsWithServerPort(c.Request.Context(), settings, req.ServerPort); err != nil {
		if req.ServerPort != nil && (*req.ServerPort < 1 || *req.ServerPort > 65535) {
			middleware.AbortWithError(c, http.StatusBadRequest, "Invalid serverPort")
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 不支持字段：服务端显式记录，避免静默丢弃（文档同步明示）
	if req.RenewRememberMeKey != nil {
		log.Printf("[WARN] settings PATCH field renewRememberMeKey is not supported: remember-me tokens are JWT signed with JWT_SECRET, rotate it and restart to invalidate")
	}
	if req.ServerContextPath != nil {
		log.Printf("[WARN] settings PATCH field serverContextPath is not supported: context path is not configurable at runtime")
	}
	if req.KoboProxy != nil {
		log.Printf("[WARN] settings PATCH field koboProxy is not supported: Kobo proxy is out of scope")
	}
	if req.KoboPort != nil {
		log.Printf("[WARN] settings PATCH field koboPort is not supported: Kobo proxy is out of scope")
	}
	if req.KepubifyPath != nil {
		log.Printf("[WARN] settings PATCH field kepubifyPath is not supported: kepub conversion is out of scope")
	}

	c.Status(http.StatusNoContent)
}

// toThumbnailSizeValue 转换缩略图大小到值字符串
func toThumbnailSizeValue(size int) string {
	switch {
	case size <= 300:
		return "DEFAULT"
	case size <= 400:
		return "MEDIUM"
	case size <= 600:
		return "LARGE"
	default:
		return "XLARGE"
	}
}

// fromThumbnailSizeValue 从值字符串转换缩略图大小
func fromThumbnailSizeValue(value string) int {
	switch value {
	case "DEFAULT":
		return 300
	case "MEDIUM":
		return 400
	case "LARGE":
		return 600
	case "XLARGE":
		return 800
	default:
		return 300
	}
}

// ptrString 返回字符串指针
func ptrString(s string) *string {
	return &s
}
