package koreader

import (
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// KoreaderSyncController KOReader 同步控制器。
//
// 对齐上游 KoreaderSyncController 合同：
//   - 认证：X-Auth-User 头携带 API key（中间件注入），要求 KOREADER_SYNC 角色
//   - 书籍查找：file_hash_koreader（KOReader partial MD5），空集 404、多本 409
//   - 进度双向映射：DIVINA/PDF 按页码字符串，EPUB 经 positions 表做
//     DocFragment 索引 ↔ href 转换，device/device_id 双向回显
//
// 与上游的明示偏差：
//   - 上游对非法进度字符串/越界资源索引抛出未捕获异常（500），本实现统一返回 400
//   - 上游无进度时抛出 ResponseStatusException(200) 产生 200 空体，本实现返回相同形态
type KoreaderSyncController struct {
	bookRepo        repository.BookRepository
	mediaRepo       repository.MediaRepository
	progressService service.ReadProgressService
	userService     service.UserService
}

// NewKoreaderSyncController 创建 KOReader 同步控制器
func NewKoreaderSyncController(
	bookRepo repository.BookRepository,
	mediaRepo repository.MediaRepository,
	progressService service.ReadProgressService,
	userService service.UserService,
) *KoreaderSyncController {
	return &KoreaderSyncController{
		bookRepo:        bookRepo,
		mediaRepo:       mediaRepo,
		progressService: progressService,
		userService:     userService,
	}
}

// DocFragment[(\d+)] 形式（1-based，KOReader 资源索引从 1 开始）
var resourceRegex1 = regexp.MustCompile(`(?i)DocFragment\[(\d+)]`)

// #_doc_fragment_(\d+)_ 形式（0-based，TOC 跳转链接）
var resourceRegex2 = regexp.MustCompile(`(?i)#_doc_fragment_(\d+)_`)

// RegisterRoutes 注册路由
func (c *KoreaderSyncController) RegisterRoutes(r *gin.RouterGroup) {
	koreader := r.Group("/koreader")
	c.RegisterPublicRoutes(koreader)
	c.RegisterProtectedRoutes(koreader)
}

// RegisterPublicRoutes 注册无需认证的路由。
func (c *KoreaderSyncController) RegisterPublicRoutes(r *gin.RouterGroup) {
	r.POST("/users/create", c.RegisterUser)
}

// RegisterProtectedRoutes 注册需要 KOReader 同步权限的路由。
func (c *KoreaderSyncController) RegisterProtectedRoutes(r *gin.RouterGroup) {
	r.GET("/users/auth", c.Authorize)
	r.GET("/syncs/progress/:bookHash", c.GetProgress)
	r.PUT("/syncs/progress", c.UpdateProgress)
}

// RegisterUser 注册用户（禁用）
// POST /koreader/users/create
// @Summary Disable KOReader user creation
// @Tags KOReader
// @Produce json
// @Success 403 {object} map[string]string
// @Router /koreader/users/create [post]
func (c *KoreaderSyncController) RegisterUser(ctx *gin.Context) {
	// KOReader 尝试创建用户时返回 403，禁止注册
	ctx.JSON(http.StatusForbidden, gin.H{
		"message": "User creation is disabled",
	})
}

// Authorize 验证用户认证
// GET /koreader/users/auth
// @Summary Authorize KOReader sync user
// @Tags KOReader
// @Produce json
// @Success 200 {object} UserAuthenticationDto
// @Router /koreader/users/auth [get]
func (c *KoreaderSyncController) Authorize(ctx *gin.Context) {
	// 对齐上游：{"authorized": "OK"}；实际认证由中间件完成
	ctx.JSON(http.StatusOK, UserAuthenticationDto{Authorized: "OK"})
}

// findBookByKoreaderHash 按 KOReader partial MD5 哈希定位唯一书籍
func (c *KoreaderSyncController) findBookByKoreaderHash(ctx *gin.Context, hash string) *model.Book {
	userID := middleware.GetUserID(ctx)
	if userID == "" {
		ctx.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return nil
	}
	if c.userService == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"message": "User service unavailable"})
		return nil
	}
	user, err := c.userService.FindByID(ctx.Request.Context(), userID)
	if errors.Is(err, model.ErrUserNotFound) || (err == nil && user == nil) {
		ctx.JSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return nil
	}
	if err != nil {
		log.Printf("Failed to load KOReader user authorization: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to load user authorization"})
		return nil
	}
	visible, ok := c.bookRepo.(repository.KoreaderBookVisibilityRepository)
	if !ok {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"message": "Content access service unavailable"})
		return nil
	}
	scope := model.NewSearchContext(userID, user.GetContentRestrictions(), user.GetAuthorizedLibraryIDs(nil))
	books, err := visible.FindAllVisibleByHashKoreader(ctx.Request.Context(), hash, scope)
	if err != nil {
		log.Printf("Failed to find visible KOReader books: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to find book"})
		return nil
	}
	if len(books) == 0 {
		ctx.JSON(http.StatusNotFound, gin.H{"message": "Book not found"})
		return nil
	}
	if len(books) > 1 {
		ctx.JSON(http.StatusConflict, gin.H{"message": "More than 1 book found with the same hash"})
		return nil
	}
	return books[0]
}

// mediaProfileOf 解析媒体 profile；未知类型按上游语义返回 false（404）
func mediaProfileOf(media *model.Media) (model.MediaProfile, bool) {
	if media == nil {
		return "", false
	}
	return model.MediaProfileForMediaType(media.MediaType)
}

// orderedPositionHrefs 按 positions 出现顺序去重 href（对齐 Kotlin groupBy 的 LinkedHashMap 语义）
func orderedPositionHrefs(positions model.R2Locators) []string {
	seen := make(map[string]bool, len(positions))
	hrefs := make([]string, 0, len(positions))
	for _, locator := range positions {
		if locator.Href == "" || seen[locator.Href] {
			continue
		}
		seen[locator.Href] = true
		hrefs = append(hrefs, locator.Href)
	}
	return hrefs
}

// GetProgress 获取阅读进度
// GET /koreader/syncs/progress/:bookHash
// @Summary Get KOReader document progress
// @Tags KOReader
// @Produce json
// @Param bookHash path string true "KOReader document hash"
// @Success 200 {object} DocumentProgressDto
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Router /koreader/syncs/progress/{bookHash} [get]
func (c *KoreaderSyncController) GetProgress(ctx *gin.Context) {
	bookHash := ctx.Param("bookHash")
	userID := middleware.GetUserID(ctx)

	book := c.findBookByKoreaderHash(ctx, bookHash)
	if book == nil {
		return
	}

	media, err := c.mediaRepo.FindByBookID(ctx.Request.Context(), book.ID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to load media"})
		return
	}
	if media == nil {
		ctx.JSON(http.StatusNotFound, gin.H{"message": "Media not found"})
		return
	}

	progress, err := c.progressService.GetProgress(ctx.Request.Context(), book.ID, userID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to load progress"})
		return
	}
	if progress == nil {
		// 对齐上游：无进度记录时返回 200 空体，客户端按"无进度"处理
		ctx.Status(http.StatusOK)
		return
	}

	profile, ok := mediaProfileOf(media)
	if !ok {
		ctx.JSON(http.StatusNotFound, gin.H{"message": "Book has no media profile"})
		return
	}

	// percentage：优先 locator.totalProgression，回退 page/pageCount
	var percentage float32
	if progress.Locator != nil && progress.Locator.Locations != nil && progress.Locator.Locations.TotalProgression != nil {
		percentage = float32(*progress.Locator.Locations.TotalProgression)
	} else if media.PageCount > 0 {
		percentage = float32(progress.Page) / float32(media.PageCount)
	}

	var progressStr string
	switch profile {
	case model.MediaProfileDivina, model.MediaProfilePDF:
		progressStr = strconv.Itoa(progress.Page)
	case model.MediaProfileEPUB:
		if media.Extension == nil || len(media.Extension.Positions) == 0 {
			ctx.JSON(http.StatusBadRequest, gin.H{"message": "Epub extension not found"})
			return
		}
		// href 在 spine 顺序资源列表中的索引 → 1-based DocFragment 索引
		resourceIndex := -1
		if progress.Locator != nil {
			for i, href := range orderedPositionHrefs(media.Extension.Positions) {
				if href == progress.Locator.Href {
					resourceIndex = i
					break
				}
			}
		}
		// 对齐上游：href 未命中时 indexOf=-1，+1 后指向 DocFragment[0]
		progressStr = "/body/DocFragment[" + strconv.Itoa(resourceIndex+1) + "].0"
	}

	ctx.JSON(http.StatusOK, DocumentProgressDto{
		Document:   bookHash,
		Percentage: percentage,
		Progress:   progressStr,
		Device:     progress.DeviceName,
		DeviceId:   progress.DeviceID,
	})
}

// UpdateProgress 更新阅读进度
// PUT /koreader/syncs/progress
// @Summary Update KOReader document progress
// @Tags KOReader
// @Accept json
// @Produce json
// @Param request body DocumentProgressDto true "Document progress"
// @Success 200
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Router /koreader/syncs/progress [put]
func (c *KoreaderSyncController) UpdateProgress(ctx *gin.Context) {
	var req DocumentProgressDto
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request body"})
		return
	}

	userID := middleware.GetUserID(ctx)

	book := c.findBookByKoreaderHash(ctx, req.Document)
	if book == nil {
		return
	}

	media, err := c.mediaRepo.FindByBookID(ctx.Request.Context(), book.ID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to load media"})
		return
	}
	if media == nil {
		ctx.JSON(http.StatusNotFound, gin.H{"message": "Media not found"})
		return
	}

	profile, ok := mediaProfileOf(media)
	if !ok {
		ctx.JSON(http.StatusNotFound, gin.H{"message": "Book has no media profile"})
		return
	}

	totalProgression := float64(req.Percentage)
	var locator *model.R2Locator
	var page int
	var completed bool

	switch profile {
	case model.MediaProfileDivina, model.MediaProfilePDF:
		position, err := strconv.Atoi(req.Progress)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid progress page number: " + req.Progress})
			return
		}
		if position < 1 || media.PageCount <= 0 || position > media.PageCount {
			ctx.JSON(http.StatusBadRequest, gin.H{"message": "Page argument must be within 1 and book page count"})
			return
		}
		locator = &model.R2Locator{
			Href: "",
			Type: "",
			Locations: &model.R2LocatorLocations{
				Position:         &position,
				TotalProgression: &totalProgression,
			},
		}
		page = position
		completed = media.PageCount > 0 && position == media.PageCount

	case model.MediaProfileEPUB:
		resourceIndex, err := parseEpubResourceIndex(req.Progress)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"message": "Could not get Epub resource index from progress: " + req.Progress})
			return
		}
		if media.Extension == nil || len(media.Extension.Positions) == 0 {
			ctx.JSON(http.StatusBadRequest, gin.H{"message": "Epub extension not found"})
			return
		}
		hrefs := orderedPositionHrefs(media.Extension.Positions)
		if resourceIndex < 0 || resourceIndex >= len(hrefs) {
			ctx.JSON(http.StatusBadRequest, gin.H{"message": "Epub resource index out of range: " + req.Progress})
			return
		}
		href := hrefs[resourceIndex]

		// 对齐上游 markProgression：按 href+progression 匹配 positions 表中的位置，
		// 用服务器位置表的 totalProgression 覆盖客户端值（客户端的可能不准）
		zero := float64(0)
		matched := matchEpubPosition(media.Extension.Positions, href, zero, media.Extension.IsFixedLayout)
		if matched == nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"message": "Invalid progression"})
			return
		}

		matchedTotal := float64(0)
		if matched.Locations != nil && matched.Locations.TotalProgression != nil {
			matchedTotal = *matched.Locations.TotalProgression
		}
		if media.PageCount > 0 {
			page = int(float64(media.PageCount)*matchedTotal + 0.5)
		}
		completed = matchedTotal >= 0.99
		matchedType := matched.Type
		locator = &model.R2Locator{
			Href:     href,
			Type:     matchedType,
			KoboSpan: matched.KoboSpan,
			Locations: &model.R2LocatorLocations{
				Progression:      &zero,
				TotalProgression: &matchedTotal,
			},
		}
	}

	// 设备信息双向传递（对齐上游 R2Device）
	var device *model.R2Device
	if req.Device != "" || req.DeviceId != "" {
		device = &model.R2Device{ID: req.DeviceId, Name: req.Device}
	}

	markCtx := ctx.Request.Context()
	modified := time.Now().UTC()
	if reader, ok := c.progressService.(service.ReaderProgressService); ok {
		_, err := reader.MarkReaderProgress(markCtx, book.ID, userID, model.ReadProgressUpdate{
			Page:      page,
			Completed: completed,
			Locator:   locator,
			Modified:  &modified,
			Device:    device,
		})
		switch {
		case err == nil:
		case errors.Is(err, model.ErrProgressConflict):
			// 服务器已持有更新的进度：sync 语义下此次写入过期，按 no-op 成功处理，
			// 客户端下次 pull 会拿到更新状态（上游此处为 500，属明示偏差）
		default:
			ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to update progress"})
			return
		}
	} else {
		// 内存实现等无版本化进度服务：退化为普通标记（无设备信息）
		if err := c.progressService.MarkProgress(markCtx, book.ID, userID, page, completed, locator); err != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{"message": "Failed to update progress"})
			return
		}
	}

	// 对齐上游：成功返回 200 空体
	ctx.Status(http.StatusOK)
}

// parseEpubResourceIndex 解析 KOReader EPUB 进度字符串中的资源索引。
// 两种形式（对齐上游 regex1/regex2）：
//   - DocFragment[N]：1-based，需减 1
//   - #_doc_fragment_N_：0-based，直接使用
func parseEpubResourceIndex(progress string) (int, error) {
	if m := resourceRegex1.FindStringSubmatch(progress); len(m) == 2 {
		if idx, err := strconv.Atoi(m[1]); err == nil {
			return idx - 1, nil
		}
	}
	if m := resourceRegex2.FindStringSubmatch(progress); len(m) == 2 {
		if idx, err := strconv.Atoi(m[1]); err == nil {
			return idx, nil
		}
	}
	return 0, strconv.ErrSyntax
}

// matchEpubPosition 在 positions 表中按 href+progression 匹配位置，对齐上游逻辑：
//   - fixed-layout 且该 href 仅 1 个位置时直接取用
//   - 优先精确匹配 progression
//   - 否则取 progression 小于目标值中 position 最大者（before），
//     before/after 缺失或倒序视为非法
func matchEpubPosition(positions model.R2Locators, href string, progression float64, isFixedLayout bool) *model.R2Locator {
	matching := epubPositionsForHref(positions, href)
	if len(matching) == 0 {
		return nil
	}
	if isFixedLayout && len(matching) == 1 {
		return matching[0]
	}
	for _, candidate := range matching {
		if epubProgressionOf(candidate) == progression {
			return candidate
		}
	}
	before, after := bracketingEpubPositions(matching, progression)
	if before == nil || after == nil || epubPositionOf(before) > epubPositionOf(after) {
		return nil
	}
	return before
}

func epubPositionsForHref(positions model.R2Locators, href string) []*model.R2Locator {
	matching := make([]*model.R2Locator, 0, 4)
	for i := range positions {
		if positions[i].Href == href {
			matching = append(matching, &positions[i])
		}
	}
	return matching
}

func epubProgressionOf(locator *model.R2Locator) float64 {
	if locator.Locations != nil && locator.Locations.Progression != nil {
		return *locator.Locations.Progression
	}
	return 0
}

func epubPositionOf(locator *model.R2Locator) int {
	if locator.Locations != nil && locator.Locations.Position != nil {
		return *locator.Locations.Position
	}
	return 0
}

func bracketingEpubPositions(matching []*model.R2Locator, progression float64) (before, after *model.R2Locator) {
	for _, candidate := range matching {
		p := epubProgressionOf(candidate)
		if p < progression && (before == nil || epubPositionOf(candidate) > epubPositionOf(before)) {
			before = candidate
		}
		if p > progression && (after == nil || epubPositionOf(candidate) < epubPositionOf(after)) {
			after = candidate
		}
	}
	return before, after
}
