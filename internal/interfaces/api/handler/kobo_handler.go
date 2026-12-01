package handler

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/kobo"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// KoboHandler Kobo 同步处理器
type KoboHandler struct {
	libraryService  service.LibraryService
	seriesService   service.SeriesService
	bookService     service.BookService
	progressService service.ReadProgressService
	readListService service.ReadListService
}

// NewKoboHandler 创建 Kobo 处理器
func NewKoboHandler(
	libraryService service.LibraryService,
	seriesService service.SeriesService,
	bookService service.BookService,
) *KoboHandler {
	return &KoboHandler{
		libraryService: libraryService,
		seriesService:  seriesService,
		bookService:    bookService,
	}
}

// KoboHandlerOption 可选依赖配置
type KoboHandlerOption func(*KoboHandler)

// WithKoboProgressService 注入阅读进度服务
func WithKoboProgressService(s service.ReadProgressService) KoboHandlerOption {
	return func(h *KoboHandler) {
		h.progressService = s
	}
}

// WithKoboReadListService 注入阅读列表服务
func WithKoboReadListService(s service.ReadListService) KoboHandlerOption {
	return func(h *KoboHandler) {
		h.readListService = s
	}
}

// NewKoboHandlerWithOptions 创建 Kobo 处理器（带可选依赖）
func NewKoboHandlerWithOptions(
	libraryService service.LibraryService,
	seriesService service.SeriesService,
	bookService service.BookService,
	opts ...KoboHandlerOption,
) *KoboHandler {
	h := &KoboHandler{
		libraryService: libraryService,
		seriesService:  seriesService,
		bookService:    bookService,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// RegisterRoutes 注册路由
func (h *KoboHandler) RegisterRoutes(r *gin.RouterGroup) {
	koboGroup := r.Group("/kobo/:authToken")
	// Kobo remains unsupported. The retained experimental handlers do not yet
	// implement scoped sync/membership/download contracts, so no authenticated
	// role may reach their reads, writes or raw file serving through HTTP.
	koboGroup.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Kobo synchronization is not supported")
	})
	{
		// 初始化
		koboGroup.GET("/v1/initialization", h.Initialization)

		// 同步
		koboGroup.GET("/v1/library/sync", h.Sync)
		koboGroup.POST("/v1/library/tags", h.CreateTag)
		koboGroup.DELETE("/v1/library/tags/:tagId", h.DeleteTag)

		// 书籍
		koboGroup.GET("/v1/library/:bookId/metadata", h.BookMetadata)
		koboGroup.GET("/v1/library/:bookId/state", h.ReadingState)
		koboGroup.PUT("/v1/library/:bookId/state", h.UpdateReadingState)

		// 下载
		koboGroup.GET("/v1/download/:bookId/*filename", h.Download)
	}
}

// Initialization 初始化
// @Summary Kobo device initialization
// @Tags Kobo
// @Deprecated
// @Description Kobo synchronization is unsupported. Registered routes return 503 after authentication and role checks.
// @Produce json
// @Param authToken path string true "Kobo auth token"
// @Failure 503 {object} map[string]string
// @Router /kobo/{authToken}/v1/initialization [get]
func (h *KoboHandler) Initialization(c *gin.Context) {
	// 返回设备初始化配置
	c.JSON(http.StatusOK, gin.H{
		"Resources": gin.H{
			"image_host":                 getBaseURL(c) + "/kobo/{authToken}",
			"image_url_template":         getBaseURL(c) + "/kobo/{authToken}/v1/images/{ImageId}/{Width}/{Height}/{Quality}/{IsGreyScale}/image.jpg",
			"image_url_quality_template": getBaseURL(c) + "/kobo/{authToken}/v1/images/{ImageId}/{Width}/{Height}/false/image.jpg",
		},
	})
}

// Sync 同步
// @Summary Kobo library sync
// @Tags Kobo
// @Deprecated
// @Description Kobo synchronization is unsupported. Registered routes return 503 after authentication and role checks.
// @Produce json
// @Param authToken path string true "Kobo auth token"
// @Param x-kobo-synctoken header string false "Kobo sync token"
// @Failure 503 {object} map[string]string
// @Router /kobo/{authToken}/v1/library/sync [get]
func (h *KoboHandler) Sync(c *gin.Context) {
	syncToken := c.GetHeader("x-kobo-synctoken")
	userID := middleware.GetUserID(c)
	authToken := c.Param("authToken")

	var token *kobo.SyncToken
	if syncToken != "" {
		token, _ = kobo.DecodeToken(syncToken)
	}
	if token == nil {
		token = kobo.NewSyncToken()
	}

	ctx := c.Request.Context()
	var newBooks []kobo.Book
	var changedTags []kobo.Tag

	// 获取书籍 - 根据 token 时间戳获取变更的书籍
	lastSyncTime := token.LastModified
	if lastSyncTime.IsZero() {
		lastSyncTime = token.Timestamp
	}

	// 获取所有库的书籍
	libraries, _ := h.libraryService.FindAll(ctx)
	for _, lib := range libraries {
		books, _ := h.bookService.FindAllByLibraryID(ctx, lib.ID)
		for _, book := range books {
			// 首次同步或书籍在上次同步之后有更新
			if token.BooksCount == 0 || book.UpdatedAt.After(lastSyncTime) {
				koboBook := h.convertToKoboBook(book, authToken, c)
				newBooks = append(newBooks, koboBook)
			}
		}
	}

	// 获取阅读列表作为 Tags
	if h.readListService != nil {
		readLists, _, _ := h.readListService.FindAll(ctx, 0, 100, nil)
		for _, rl := range readLists {
			// 首次同步或阅读列表有更新
			if token.BooksCount == 0 || rl.UpdatedAt.After(lastSyncTime) {
				tag := h.convertReadListToTag(rl)
				changedTags = append(changedTags, tag)
			}
		}
	}

	response := kobo.SyncResponse{
		NewEntitlement: newBooks,
		ChangedTag:     changedTags,
	}

	// 更新令牌
	newToken := kobo.NewSyncToken()
	newToken.BooksCount = len(newBooks)
	newToken.LastCreated = time.Now().UTC()
	newToken.LastModified = time.Now().UTC()

	encodedToken, _ := newToken.Encode()
	c.Header("x-kobo-sync-token", encodedToken)

	// 记录同步
	log.Printf("Kobo sync for user %s: %d books, %d tags", userID, len(newBooks), len(changedTags))

	c.JSON(http.StatusOK, response)
}

// CreateTag 创建标签 (映射到 ReadList)
// @Summary Create Kobo tag
// @Tags Kobo
// @Deprecated
// @Description Kobo synchronization is unsupported. Registered routes return 503 after authentication and role checks.
// @Accept json
// @Produce json
// @Param authToken path string true "Kobo auth token"
// @Param request body map[string]interface{} true "Kobo tag request"
// @Failure 503 {object} map[string]string
// @Failure 400 {object} map[string]string
// @Router /kobo/{authToken}/v1/library/tags [post]
func (h *KoboHandler) CreateTag(c *gin.Context) {
	if h.readListService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "ReadList service not available"})
		return
	}

	var req struct {
		Name  string   `json:"Name"`
		Items []string `json:"Items,omitempty"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.String(http.StatusBadRequest, err.Error())
		return
	}

	ctx := c.Request.Context()

	// 创建阅读列表
	readList, err := h.readListService.Create(ctx, req.Name, "", req.Items)
	if err != nil {
		log.Printf("Failed to create readlist for Kobo tag: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"Id":           readList.ID,
		"LastModified": kobo.FormatTimestamp(time.Now()),
		"Name":         readList.Name,
		"Type":         "UserTag",
	})
}

// DeleteTag 删除标签 (映射到 ReadList)
// @Summary Delete Kobo tag
// @Tags Kobo
// @Deprecated
// @Description Kobo synchronization is unsupported. Registered routes return 503 after authentication and role checks.
// @Param authToken path string true "Kobo auth token"
// @Param tagId path string true "Kobo tag ID"
// @Failure 503 {object} map[string]string
// @Router /kobo/{authToken}/v1/library/tags/{tagId} [delete]
func (h *KoboHandler) DeleteTag(c *gin.Context) {
	if h.readListService == nil {
		c.Status(http.StatusNoContent)
		return
	}

	tagID := c.Param("tagId")
	ctx := c.Request.Context()

	// 删除阅读列表
	if err := h.readListService.Delete(ctx, tagID); err != nil {
		// 即使删除失败也返回 204，保持幂等性
		log.Printf("Failed to delete readlist for Kobo tag %s: %v", tagID, err)
	}

	c.Status(http.StatusNoContent)
}

// BookMetadata 书籍元数据
// @Summary Get Kobo book metadata
// @Tags Kobo
// @Deprecated
// @Description Kobo synchronization is unsupported. Registered routes return 503 after authentication and role checks.
// @Produce json
// @Param authToken path string true "Kobo auth token"
// @Param bookId path string true "Book ID"
// @Failure 503 {object} map[string]string
// @Failure 404 {string} string
// @Router /kobo/{authToken}/v1/library/{bookId}/metadata [get]
func (h *KoboHandler) BookMetadata(c *gin.Context) {
	bookID := c.Param("bookId")
	authToken := c.Param("authToken")

	book, err := h.bookService.FindByID(c.Request.Context(), bookID)
	if err != nil {
		c.String(http.StatusNotFound, "Book not found")
		return
	}

	metadata := kobo.Metadata{
		EntitlementId: book.ID,
		Title:         book.Name,
		WorkId:        book.SeriesID,
		DownloadUrls: []kobo.DownloadUrl{
			{
				Format:   getKoboFormat(book.URL),
				Size:     book.FileSize,
				Platform: "Generic",
				Url:      getBaseURL(c) + "/kobo/" + authToken + "/v1/download/" + book.ID + "/" + book.Name,
			},
		},
	}

	// 添加额外的元数据
	if book.Metadata != nil {
		// 处理 Authors
		if len(book.Metadata.Authors) > 0 {
			var authorNames []string
			for _, author := range book.Metadata.Authors {
				authorNames = append(authorNames, author.Name)
			}
			metadata.Authors = strings.Join(authorNames, ", ")
		}
		metadata.Description = book.Metadata.Summary
		if book.Metadata.Number != "" {
			metadata.SeriesNumber = book.Metadata.Number
		}
	}

	if book.Series != nil {
		metadata.Series = book.Series.Name
	}

	c.JSON(http.StatusOK, metadata)
}

// ReadingState 获取阅读状态
// @Summary Get Kobo reading state
// @Tags Kobo
// @Deprecated
// @Description Kobo synchronization is unsupported. Registered routes return 503 after authentication and role checks.
// @Produce json
// @Param authToken path string true "Kobo auth token"
// @Param bookId path string true "Book ID"
// @Failure 503 {object} map[string]string
// @Router /kobo/{authToken}/v1/library/{bookId}/state [get]
func (h *KoboHandler) ReadingState(c *gin.Context) {
	bookID := c.Param("bookId")
	userID := middleware.GetUserID(c)
	ctx := c.Request.Context()

	// 默认状态
	state := kobo.ReadingState{
		EntitlementId: bookID,
		StatusInfo: &kobo.StatusInfo{
			LastModified: kobo.FormatTimestamp(time.Now()),
			Status:       "ReadyToRead",
		},
	}

	// 从进度服务获取实际阅读状态
	if h.progressService != nil {
		progress, err := h.progressService.GetProgress(ctx, bookID, userID)
		if err == nil && progress != nil {
			// 转换为 Kobo 状态
			status := "Reading"
			if progress.Completed {
				status = "Finished"
			} else if progress.Page == 0 {
				status = "ReadyToRead"
			}

			state.StatusInfo = &kobo.StatusInfo{
				LastModified: kobo.FormatTimestamp(progress.ReadDate),
				Status:       status,
			}

			// 计算进度百分比
			progressPercent := 0.0
			if progress.Page > 0 {
				// 尝试获取总页数
				if media, _ := h.bookService.GetMedia(ctx, bookID); media != nil && media.PageCount > 0 {
					progressPercent = float64(progress.Page) / float64(media.PageCount) * 100
				}
			}
			if progress.Completed {
				progressPercent = 100.0
			}

			state.CurrentBookmark = &kobo.Bookmark{
				ContentSourceProgressPercent: progressPercent,
				ProgressPercent:              progressPercent,
			}

			state.Statistics = &kobo.Statistics{
				LastModified: kobo.FormatTimestamp(progress.ReadDate),
			}
		}
	}

	c.JSON(http.StatusOK, []kobo.ReadingState{state})
}

// ReadingStateUpdate Kobo 阅读状态更新请求
type ReadingStateUpdate struct {
	ReadingStates []struct {
		CurrentBookmark struct {
			ContentSourceProgressPercent float64  `json:"ContentSourceProgressPercent"`
			ProgressPercent              *float64 `json:"ProgressPercent,omitempty"`
			Location                     *struct {
				Source string `json:"Source,omitempty"`
				Type   string `json:"Type,omitempty"`
				Value  string `json:"Value,omitempty"`
			} `json:"Location,omitempty"`
		} `json:"CurrentBookmark"`
		StatusInfo struct {
			Status       string `json:"Status"`
			LastModified string `json:"LastModified,omitempty"`
		} `json:"StatusInfo"`
		LastModified string `json:"LastModified,omitempty"`
	} `json:"ReadingStates"`
}

// UpdateReadingState 更新阅读状态
// @Summary Update Kobo reading state
// @Tags Kobo
// @Deprecated
// @Description Kobo synchronization is unsupported. Registered routes return 503 after authentication and role checks.
// @Accept json
// @Produce json
// @Param authToken path string true "Kobo auth token"
// @Param bookId path string true "Book ID"
// @Param request body ReadingStateUpdate true "Kobo reading state update"
// @Failure 503 {object} map[string]string
// @Failure 400 {string} string
// @Failure 404 {string} string
// @Router /kobo/{authToken}/v1/library/{bookId}/state [put]
func (h *KoboHandler) UpdateReadingState(c *gin.Context) {
	bookID := c.Param("bookId")
	userID := middleware.GetUserID(c)
	ctx := c.Request.Context()

	var req ReadingStateUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		c.String(http.StatusBadRequest, err.Error())
		return
	}

	if len(req.ReadingStates) == 0 {
		c.String(http.StatusBadRequest, "No reading states provided")
		return
	}

	koboUpdate := req.ReadingStates[0]

	// 检查书籍是否存在
	book, err := h.bookService.FindByID(ctx, bookID)
	if err != nil {
		c.String(http.StatusNotFound, "Book not found")
		return
	}

	// 更新阅读进度
	if h.progressService != nil {
		// 获取总页数以计算实际页码
		page := 1
		completed := false

		if media, _ := h.bookService.GetMedia(ctx, bookID); media != nil && media.PageCount > 0 {
			progressPercent := koboUpdate.CurrentBookmark.ContentSourceProgressPercent
			page = int(progressPercent / 100.0 * float64(media.PageCount))
			if page < 1 {
				page = 1
			}
			if page > media.PageCount {
				page = media.PageCount
			}
		}

		// 检查状态
		if koboUpdate.StatusInfo.Status == "Finished" {
			completed = true
		}

		if err := h.progressService.MarkProgress(ctx, bookID, userID, page, completed, nil); err != nil {
			log.Printf("Failed to update progress for book %s: %v", bookID, err)
		}
	}

	// 返回成功响应
	c.JSON(http.StatusOK, gin.H{
		"RequestResult": "Success",
		"UpdateResults": []gin.H{
			{
				"EntitlementId":         book.ID,
				"CurrentBookmarkResult": gin.H{"Result": "Success"},
				"StatisticsResult":      gin.H{"Result": "Ignored"},
				"StatusInfoResult":      gin.H{"Result": "Success"},
			},
		},
	})
}

// Download 下载书籍
// @Summary Download Kobo book file
// @Tags Kobo
// @Deprecated
// @Description Kobo synchronization is unsupported. Registered routes return 503 after authentication and role checks.
// @Produce application/octet-stream
// @Param authToken path string true "Kobo auth token"
// @Param bookId path string true "Book ID"
// @Param filename path string true "File name"
// @Failure 503 {object} map[string]string
// @Failure 404 {string} string
// @Router /kobo/{authToken}/v1/download/{bookId}/{filename} [get]
func (h *KoboHandler) Download(c *gin.Context) {
	bookID := c.Param("bookId")

	book, err := h.bookService.FindByID(c.Request.Context(), bookID)
	if err != nil {
		c.String(http.StatusNotFound, "Book not found")
		return
	}

	// 获取文件路径
	filePath := book.Path()

	// 确定内容类型
	contentType := "application/octet-stream"
	lowerPath := strings.ToLower(filePath)
	if strings.HasSuffix(lowerPath, ".epub") {
		contentType = "application/epub+zip"
	} else if strings.HasSuffix(lowerPath, ".cbz") {
		contentType = "application/vnd.comicbook+zip"
	} else if strings.HasSuffix(lowerPath, ".pdf") {
		contentType = "application/pdf"
	}

	c.Header("Content-Disposition", "attachment; filename=\""+book.Name+"\"")
	c.Header("Content-Type", contentType)
	c.File(filePath)
}

// convertToKoboBook 转换为 Kobo 书籍格式
func (h *KoboHandler) convertToKoboBook(book *model.Book, authToken string, c *gin.Context) kobo.Book {
	now := kobo.FormatTimestamp(time.Now())
	created := now
	if !book.CreatedAt.IsZero() {
		created = kobo.FormatTimestamp(book.CreatedAt)
	}
	lastModified := now
	if !book.UpdatedAt.IsZero() {
		lastModified = kobo.FormatTimestamp(book.UpdatedAt)
	}

	return kobo.Book{
		CreatedAt:           created,
		EntitlementId:       book.ID,
		IsHiddenFromArchive: false,
		IsLocked:            false,
		LastModified:        lastModified,
		Priority:            0,
		PublicationId:       book.ID,
		RevisionId:          utils.GenerateTSID().String(),
	}
}

// convertReadListToTag 转换阅读列表为 Kobo Tag
func (h *KoboHandler) convertReadListToTag(rl *model.ReadList) kobo.Tag {
	lastModified := kobo.FormatTimestamp(time.Now())
	if !rl.UpdatedAt.IsZero() {
		lastModified = kobo.FormatTimestamp(rl.UpdatedAt)
	}

	return kobo.Tag{
		Id:           rl.ID,
		LastModified: lastModified,
		Name:         rl.Name,
		Items:        rl.BookIDs,
		Type:         "UserTag",
	}
}

// getKoboFormat 获取 Kobo 格式
func getKoboFormat(filename string) string {
	if strings.HasSuffix(strings.ToLower(filename), ".epub") {
		return "EPUB"
	}
	if strings.HasSuffix(strings.ToLower(filename), ".cbz") {
		return "CBZ"
	}
	if strings.HasSuffix(strings.ToLower(filename), ".pdf") {
		return "PDF"
	}
	return "UNKNOWN"
}
