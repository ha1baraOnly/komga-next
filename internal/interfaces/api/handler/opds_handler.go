package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/opds"
	interfaceopds "github.com/ha1baraOnly/komga-next/internal/interfaces/opds"
)

// OPDSHandler OPDS 处理器
type OPDSHandler struct {
	libraryService    service.LibraryService
	bookService       service.BookService
	userService       service.UserService
	bookOnDeckRepo    repository.BookOnDeckVisibilityRepository
	bookDtoRepo       repository.BookDtoRepository
	seriesDtoRepo     repository.SeriesDtoRepository
	collectionService service.CollectionService
	readListService   service.ReadListService
	referentialRepo   repository.ScopedReferentialRepository
	bookHandler       *BookHandler
}

// OPDSHandlerOption OPDSHandler 选项函数
type OPDSHandlerOption func(*OPDSHandler)

// WithOPDSUserService injects user lookup for OPDS content authorization.
func WithOPDSUserService(svc service.UserService) OPDSHandlerOption {
	return func(h *OPDSHandler) {
		h.userService = svc
	}
}

// WithOPDSOnDeckRepository injects the visibility-scoped on-deck query.
func WithOPDSOnDeckRepository(repo repository.BookDtoRepository) OPDSHandlerOption {
	return func(h *OPDSHandler) {
		h.bookDtoRepo = repo
		if scoped, ok := repo.(repository.BookOnDeckVisibilityRepository); ok {
			h.bookOnDeckRepo = scoped
		}
	}
}

func WithOPDSSeriesRepository(repo repository.SeriesDtoRepository) OPDSHandlerOption {
	return func(h *OPDSHandler) { h.seriesDtoRepo = repo }
}

func WithOPDSCollectionService(svc service.CollectionService) OPDSHandlerOption {
	return func(h *OPDSHandler) { h.collectionService = svc }
}

func WithOPDSReadListService(svc service.ReadListService) OPDSHandlerOption {
	return func(h *OPDSHandler) { h.readListService = svc }
}

func WithOPDSReferentialRepository(repo repository.ScopedReferentialRepository) OPDSHandlerOption {
	return func(h *OPDSHandler) { h.referentialRepo = repo }
}

// NewOPDSHandler 创建 OPDS 处理器
func NewOPDSHandler(
	libraryService service.LibraryService,
	seriesService service.SeriesService,
	bookService service.BookService,
	opts ...OPDSHandlerOption,
) *OPDSHandler {
	h := &OPDSHandler{
		libraryService: libraryService,
		bookService:    bookService,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// WithOPDSBookHandler shares the authorized media and progression implementation.
func WithOPDSBookHandler(handler *BookHandler) OPDSHandlerOption {
	return func(h *OPDSHandler) { h.bookHandler = handler }
}

// RegisterRoutes keeps version-specific discovery and shared media contracts.
func (h *OPDSHandler) RegisterRoutes(r *gin.RouterGroup) {
	for _, route := range []string{"/opds", "/opds/v1", "/opds/v1/catalog", "/opds/v1.2", "/opds/v1.2/catalog"} {
		r.GET(route, h.Catalog)
	}
	v1 := r.Group("/opds/v1.2")
	v1.GET("/search", h.OpenSearch)
	v1.GET("/ondeck", h.OnDeck)
	v1.GET("/keep-reading", h.KeepReading)
	v1.GET("/series", h.Search)
	v1.GET("/series/latest", h.LatestSeries)
	v1.GET("/libraries", h.Libraries)
	v1.GET("/libraries/:id", h.LibrarySeries)
	v1.GET("/series/:id", h.SeriesBooks)
	v1.GET("/books/latest", h.LatestBooks)
	v1.GET("/books/keep-reading", h.KeepReading)
	v1.GET("/books/:id", h.BookEntry)
	v1.GET("/collections", h.Collections)
	v1.GET("/collections/:id", h.CollectionSeries)
	v1.GET("/readlists", h.ReadLists)
	v1.GET("/readlists/:id", h.ReadListBooks)
	v1.GET("/publishers", h.Publishers)
	v1.GET("/books/:id/pages/:pageNumber", h.GetOPDSPage)
	h.registerOPDSMedia(v1, false)

	v2 := r.Group("/opds/v2")
	v2.GET("", h.CatalogV2)
	v2.GET("/auth", h.AuthDocument)
	v2.GET("/catalog", h.CatalogV2)
	v2.GET("/opensearch.xml", h.OpenSearch)
	v2.GET("/libraries", h.LibrariesV2)
	v2.GET("/libraries/:id", h.LibraryV2)
	for _, base := range []string{"/libraries", "/libraries/:id"} {
		v2.GET(base+"/keep-reading", h.KeepReadingV2)
		v2.GET(base+"/on-deck", h.OnDeckV2)
		v2.GET(base+"/books/latest", h.LatestBooksV2)
		v2.GET(base+"/series/latest", h.LatestSeriesV2)
		v2.GET(base+"/browse", h.BrowseV2)
		v2.GET(base+"/collections", h.CollectionsV2)
		v2.GET(base+"/readlists", h.ReadListsV2)
	}
	v2.GET("/series", h.BrowseV2)
	v2.GET("/series/latest", h.LatestSeriesV2)
	v2.GET("/series/:id", h.SeriesV2)
	v2.GET("/books/:id", h.BookV2)
	v2.GET("/books/latest", h.LatestBooksV2)
	v2.GET("/books/keep-reading", h.KeepReadingV2)
	v2.GET("/ondeck", h.OnDeckV2)
	v2.GET("/recommended", h.LibrariesV2)
	v2.GET("/search", h.SearchV2)
	v2.GET("/collections", h.CollectionsV2)
	v2.GET("/collections/:id", h.CollectionV2)
	v2.GET("/readlists", h.ReadListsV2)
	v2.GET("/readlists/:id", h.ReadListV2)
	v2.GET("/publishers", h.PublishersV2)
	h.registerOPDSMedia(v2, true)
}

// AuthDocument returns the OPDS 2 authentication document.
func (h *OPDSHandler) AuthDocument(c *gin.Context) {
	doc := interfaceopds.NewAuthenticationDocument(getBaseURL(c))
	data, err := doc.ToJSON()
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to generate OPDS auth document")
		return
	}
	c.Data(http.StatusOK, interfaceopds.MimeTypeOPDSAuthenticationJSON, data)
}

func (h *OPDSHandler) opdsSearchContext(c *gin.Context) (model.SearchContext, bool) {
	return resourceSearchContext(c, h.userService)
}

// getBaseURL 获取基础 URL
func opdsRoutePrefix(c *gin.Context) string {
	requestPath := c.Request.URL.Path
	base := ""
	if index := strings.Index(requestPath, "/opds"); index >= 0 {
		base = requestPath[:index]
		requestPath = requestPath[index:]
	}
	if requestPath == "/opds/v2" || strings.HasPrefix(requestPath, "/opds/v2/") {
		return base + "/opds/v2"
	}
	return base + "/opds/v1.2"
}

// getBaseURL 获取基础 URL
func getBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host
}

// getMimeType 获取文件 MIME 类型
func getMimeType(filename string) string {
	// 简单的扩展名映射
	ext := ""
	for i := len(filename) - 1; i >= 0; i-- {
		if filename[i] == '.' {
			ext = filename[i:]
			break
		}
	}

	switch strings.ToLower(ext) {
	case ".epub":
		return opds.MimeTypeEPUB
	case ".cbz", ".zip":
		return opds.MimeTypeCBZ
	case ".cbr", ".rar":
		return opds.MimeTypeCBR
	case ".pdf":
		return opds.MimeTypePDF
	default:
		return "application/octet-stream"
	}
}
