package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// LibraryHandler 图书馆处理器
type LibraryHandler struct {
	libraryService service.LibraryService
}

// NewLibraryHandler 创建图书馆处理器
func NewLibraryHandler(libraryService service.LibraryService) *LibraryHandler {
	return &LibraryHandler{libraryService: libraryService}
}

// RegisterRoutes 注册路由
func (h *LibraryHandler) RegisterRoutes(r *gin.RouterGroup) {
	libraries := r.Group("/libraries")
	{
		libraries.GET("", h.GetAll)
		libraries.GET("/:id", h.GetByID)
		libraries.GET("/:id/series", h.GetSeries)
		libraries.POST("", middleware.RequireRole("ADMIN"), h.Create)
		libraries.PUT("/:id", middleware.RequireRole("ADMIN"), h.UpdatePut)
		libraries.PATCH("/:id", middleware.RequireRole("ADMIN"), h.Update)
		libraries.DELETE("/:id", middleware.RequireRole("ADMIN"), h.Delete)
		libraries.POST("/:id/scan", middleware.RequireRole("ADMIN"), h.Scan)
		libraries.POST("/:id/analyze", middleware.RequireRole("ADMIN"), h.Analyze)
		libraries.POST("/:id/metadata/refresh", middleware.RequireRole("ADMIN"), h.RefreshMetadata)
		libraries.POST("/:id/empty-trash", middleware.RequireRole("ADMIN"), h.EmptyTrash)
		libraries.POST("/:id/clean-single-page-books", middleware.RequireRole("ADMIN"), h.CleanSinglePageBooks)
		libraries.POST("/clean-single-page-books", middleware.RequireRole("ADMIN"), h.CleanAllLibrariesSinglePageBooks)
	}
}

// GetAll 获取所有图书馆
// @Summary 获取所有图书馆
// @Tags Libraries
// @Produce json
// @Success 200 {array} dto.LibraryDTO
// @Router /api/v1/libraries [get]
func (h *LibraryHandler) GetAll(c *gin.Context) {
	libraries, err := h.libraryService.FindAll(c.Request.Context())
	if err != nil {
		c.Error(err) // 记录完整错误
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToLibraryDTOList(libraries))
}

// GetByID 根据 ID 获取图书馆
// @Summary 根据 ID 获取图书馆
// @Tags Libraries
// @Produce json
// @Param id path string true "Library ID"
// @Success 200 {object} dto.LibraryDTO
// @Router /api/v1/libraries/{id} [get]
func (h *LibraryHandler) GetByID(c *gin.Context) {
	id := c.Param("id")

	library, err := h.libraryService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToLibraryDTO(library))
}

// GetSeries 重定向到系列 API (兼容 /libraries/:id/series 路径)
// @Summary 获取图书馆下的系列
// @Tags Libraries
// @Param id path string true "Library ID"
// @Success 307 "Redirect to /api/v1/series?library_id={id}"
// @Router /api/v1/libraries/{id}/series [get]
func (h *LibraryHandler) GetSeries(c *gin.Context) {
	id := c.Param("id")

	// 验证图书馆是否存在
	_, err := h.libraryService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 构建重定向 URL，保留其他查询参数
	targetURL := "/api/v1/series?library_id=" + id
	if rawQuery := c.Request.URL.RawQuery; rawQuery != "" {
		targetURL += "&" + rawQuery
	}

	c.Redirect(http.StatusTemporaryRedirect, targetURL)
}

// Create 创建图书馆
// @Summary 创建图书馆
// @Tags Libraries
// @Accept json
// @Produce json
// @Param body body dto.CreateLibraryRequest true "Library data"
// @Success 201 {object} dto.LibraryDTO
// @Router /api/v1/libraries [post]
func (h *LibraryHandler) Create(c *gin.Context) {
	var req dto.CreateLibraryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	library := req.ToLibrary()

	if err := h.libraryService.Create(c.Request.Context(), library); err != nil {
		switch err {
		case model.ErrLibraryNameExists:
			middleware.AbortWithError(c, http.StatusConflict, "Library name already exists")
		case model.ErrDirectoryNotFound:
			middleware.AbortWithError(c, http.StatusBadRequest, "Directory not found")
		default:
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}

	c.JSON(http.StatusCreated, dto.ToLibraryDTO(library))
}

// Update 更新图书馆
// @Summary 更新图书馆
// @Tags Libraries
// @Accept json
// @Produce json
// @Param id path string true "Library ID"
// @Param body body dto.CreateLibraryRequest true "Library data"
// @Success 200 {object} dto.LibraryDTO
// @Router /api/v1/libraries/{id} [patch]
func (h *LibraryHandler) Update(c *gin.Context) {
	id := c.Param("id")

	existing, err := h.libraryService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	var req dto.CreateLibraryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	// 更新字段
	// 更新字段
	req.Patch(existing)

	if err := h.libraryService.Update(c.Request.Context(), existing); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToLibraryDTO(existing))
}

// Delete 删除图书馆
// @Summary 删除图书馆
// @Tags Libraries
// @Param id path string true "Library ID"
// @Success 204
// @Router /api/v1/libraries/{id} [delete]
func (h *LibraryHandler) Delete(c *gin.Context) {
	id := c.Param("id")

	if err := h.libraryService.Delete(c.Request.Context(), id); err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusNoContent)
}

// Scan 扫描图书馆
// @Summary 扫描图书馆
// @Tags Libraries
// @Accept json
// @Param id path string true "Library ID"
// @Param deep query bool false "Deep scan"
// @Param forceAnalyze query bool false "Force analyze all books"
// @Param body body dto.ScanLibraryRequest false "Scan options"
// @Success 202
// @Router /api/v1/libraries/{id}/scan [post]
func (h *LibraryHandler) Scan(c *gin.Context) {
	id := c.Param("id")

	// 支持 JSON body 和 query parameters 两种方式
	var req dto.ScanLibraryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// 如果 JSON 解析失败，尝试从 query parameters 读取
		req.Deep = c.Query("deep") == "true"
		req.ForceAnalyze = c.Query("forceAnalyze") == "true"
	}

	if err := h.libraryService.Scan(c.Request.Context(), id, req.Deep, req.ForceAnalyze); err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// Analyze 分析图书馆所有书籍
// @Summary 分析图书馆
// @Tags Libraries
// @Param id path string true "Library ID"
// @Param force query bool false "Force analyze"
// @Success 202
// @Router /api/v1/libraries/{id}/analyze [post]
func (h *LibraryHandler) Analyze(c *gin.Context) {
	id := c.Param("id")
	force := c.Query("force") == "true"

	if err := h.libraryService.Analyze(c.Request.Context(), id, force); err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// RefreshMetadata 刷新图书馆元数据
// @Summary 刷新图书馆元数据
// @Tags Libraries
// @Param id path string true "Library ID"
// @Success 202
// @Router /api/v1/libraries/{id}/metadata/refresh [post]
func (h *LibraryHandler) RefreshMetadata(c *gin.Context) {
	id := c.Param("id")

	if err := h.libraryService.RefreshMetadata(c.Request.Context(), id); err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// EmptyTrash 清空图书馆回收站
// @Summary 清空图书馆回收站
// @Tags Libraries
// @Param id path string true "Library ID"
// @Success 202
// @Router /api/v1/libraries/{id}/empty-trash [post]
func (h *LibraryHandler) EmptyTrash(c *gin.Context) {
	id := c.Param("id")

	if err := h.libraryService.EmptyTrash(c.Request.Context(), id); err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// CleanSinglePageBooks 清理单页书籍
// @Summary 清理单页书籍
// @Tags Libraries
// @Param id path string true "Library ID"
// @Success 202
// @Router /api/v1/libraries/{id}/clean-single-page-books [post]
func (h *LibraryHandler) CleanSinglePageBooks(c *gin.Context) {
	id := c.Param("id")

	if err := h.libraryService.CleanSinglePageBooks(c.Request.Context(), id); err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
			return
		}
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// CleanAllLibrariesSinglePageBooks 清理所有库的单页书籍
// @Summary 清理所有库的单页书籍
// @Tags Libraries
// @Success 202
// @Router /api/v1/libraries/clean-single-page-books [post]
func (h *LibraryHandler) CleanAllLibrariesSinglePageBooks(c *gin.Context) {
	if err := h.libraryService.CleanAllLibrariesSinglePageBooks(c.Request.Context()); err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.Status(http.StatusAccepted)
}

// UpdatePut 更新图书馆 (PUT语义，完全替换)
// @Summary 更新图书馆
// @Tags Libraries
// @Accept json
// @Produce json
// @Param id path string true "Library ID"
// @Param body body dto.LibraryUpdateDTO true "Library data"
// @Success 200 {object} dto.LibraryDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Router /api/v1/libraries/{id} [put]
func (h *LibraryHandler) UpdatePut(c *gin.Context) {
	id := c.Param("id")

	var req dto.LibraryUpdateDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, err.Error())
		return
	}

	library, err := h.libraryService.FindByID(c.Request.Context(), id)
	if err != nil {
		if err == model.ErrLibraryNotFound {
			middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
		} else {
			middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		}
		return
	}

	// PUT语义：完全替换
	if req.Name != nil {
		library.Name = *req.Name
	}
	if req.Root != nil {
		library.Root = *req.Root
	}

	err = h.libraryService.Update(c.Request.Context(), library)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// 重新获取更新后的数据
	updated, err := h.libraryService.FindByID(c.Request.Context(), id)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, err.Error())
		return
	}

	c.JSON(http.StatusOK, dto.ToLibraryDTO(updated))
}
