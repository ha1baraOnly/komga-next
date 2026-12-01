package controller

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// FontsController 字体管理控制器
type FontsController struct {
	fontsDir string
}

// NewFontsController 创建字体控制器
func NewFontsController(fontsDir string) *FontsController {
	return &FontsController{
		fontsDir: fontsDir,
	}
}

// FontInfo 字体信息
type FontInfo struct {
	Name     string `json:"name"`
	FileName string `json:"fileName"`
	Size     int64  `json:"size"`
}

// ListFonts 列出可用字体
// GET /api/v1/fonts
func (c *FontsController) ListFonts(ctx *gin.Context) {
	var fonts []FontInfo

	entries, err := os.ReadDir(c.fontsDir)
	if err != nil {
		// 目录不存在时返回空列表
		ctx.JSON(http.StatusOK, fonts)
		return
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".ttf" && ext != ".otf" && ext != ".woff" && ext != ".woff2" {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		fonts = append(fonts, FontInfo{
			Name:     strings.TrimSuffix(entry.Name(), ext),
			FileName: entry.Name(),
			Size:     info.Size(),
		})
	}

	ctx.JSON(http.StatusOK, fonts)
}

// DownloadFont 下载字体文件
// GET /api/v1/fonts/:filename
func (c *FontsController) DownloadFont(ctx *gin.Context) {
	filename := ctx.Param("filename")

	// 安全检查：防止路径遍历
	if strings.Contains(filename, "..") {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid filename"})
		return
	}

	fontPath := filepath.Join(c.fontsDir, filename)

	if _, err := os.Stat(fontPath); os.IsNotExist(err) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "font not found"})
		return
	}

	// 设置内容类型
	ext := strings.ToLower(filepath.Ext(filename))
	contentType := "application/octet-stream"
	switch ext {
	case ".ttf":
		contentType = "font/ttf"
	case ".otf":
		contentType = "font/otf"
	case ".woff":
		contentType = "font/woff"
	case ".woff2":
		contentType = "font/woff2"
	}

	ctx.Header("Content-Type", contentType)
	ctx.File(fontPath)
}

// RegisterRoutes 注册路由
func (c *FontsController) RegisterRoutes(r *gin.RouterGroup) {
	group := r.Group("/fonts")
	{
		group.GET("", c.ListFonts)
		group.GET("/:filename", c.DownloadFont)
	}
}
