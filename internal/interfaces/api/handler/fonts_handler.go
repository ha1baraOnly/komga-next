package handler

import (
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/fonts"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// FontsHandler 字体处理器
type FontsHandler struct {
	fontDir   string
	fontCache map[string][]fonts.FontInfo
}

// NewFontsHandler 创建字体处理器
func NewFontsHandler(fontDir string) *FontsHandler {
	scanner := fonts.NewScanner(fontDir)
	fontCache, _ := scanner.Scan()

	return &FontsHandler{
		fontDir:   fontDir,
		fontCache: fontCache,
	}
}

// RegisterRoutes 注册路由
func (h *FontsHandler) RegisterRoutes(rg *gin.RouterGroup) {
	group := rg.Group("/fonts")
	{
		group.GET("/families", h.GetFontFamilies)
		group.GET("/resource/:fontFamily/css", h.GetFontCSS)
		group.GET("/resource/:fontFamily/:fontFile", h.GetFontFile)
	}
}

// GetFontFamilies 获取可用字体列表
// @Summary 获取可用字体列表
// @Tags Fonts
// @Produce json
// @Success 200 {array} dto.FontFamilyDTO
// @Router /api/v1/fonts/families [get]
func (h *FontsHandler) GetFontFamilies(c *gin.Context) {
	names := make([]string, 0, len(h.fontCache))
	for family := range h.fontCache {
		names = append(names, family)
	}
	sort.Strings(names)
	families := make([]dto.FontFamilyDTO, 0, len(h.fontCache))
	for _, family := range names {
		families = append(families, dto.FontFamilyDTO{
			Name:   family,
			Family: family,
		})
	}
	c.JSON(http.StatusOK, families)
}

// GetFontCSS 获取字体 CSS
// @Summary 获取字体 CSS
// @Tags Fonts
// @Produce text/css
// @Param fontFamily path string true "Font family name"
// @Success 200 {string} string
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/fonts/resource/{fontFamily}/css [get]
func (h *FontsHandler) GetFontCSS(c *gin.Context) {
	fontFamily := c.Param("fontFamily")

	fontInfos, found := h.fontCache[fontFamily]
	if !found {
		middleware.AbortWithError(c, http.StatusNotFound, "Font family not found")
		return
	}

	css := fonts.GenerateCSS(fontFamily, fontInfos)
	c.Header("Content-Type", "text/css")
	c.String(http.StatusOK, css)
}

// GetFontFile 获取字体文件
// @Summary 获取字体文件
// @Tags Fonts
// @Produce application/octet-stream
// @Param fontFamily path string true "Font family name"
// @Param fontFile path string true "Font file name"
// @Success 200 {file} binary
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/fonts/resource/{fontFamily}/{fontFile} [get]
func (h *FontsHandler) GetFontFile(c *gin.Context) {
	fontFamily := c.Param("fontFamily")
	fontFile := c.Param("fontFile")

	fontInfos, found := h.fontCache[fontFamily]
	if !found {
		middleware.AbortWithError(c, http.StatusNotFound, "Font family not found")
		return
	}

	// 查找匹配的字体文件
	var fontPath string
	for _, info := range fontInfos {
		if info.Filename == fontFile {
			fontPath = info.Path
			break
		}
	}

	if fontPath == "" {
		middleware.AbortWithError(c, http.StatusNotFound, "Font file not found")
		return
	}

	ext := strings.ToLower(filepath.Ext(fontFile))
	if ext == "" {
		ext = ".ttf"
	}
	c.Header("Content-Type", "font/"+ext[1:])
	c.Header("Cache-Control", "public, max-age=31536000")
	c.File(fontPath)
}
