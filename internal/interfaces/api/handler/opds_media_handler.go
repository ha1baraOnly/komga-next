package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

func (h *OPDSHandler) opdsMedia(action func(*BookHandler, *gin.Context)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.bookHandler == nil {
			abortContentError(c, model.ErrServiceNotAvailable)
			return
		}
		action(h.bookHandler, c)
	}
}

func (h *OPDSHandler) registerOPDSMedia(r *gin.RouterGroup, v2 bool) {
	r.GET("/books/:id/file", middleware.RequireRole(string(model.UserRoleFileDownload)), h.opdsMedia((*BookHandler).GetFile))
	r.GET("/books/:id/file/*path", middleware.RequireRole(string(model.UserRoleFileDownload)), h.opdsMedia((*BookHandler).GetFileWithPath))
	r.GET("/books/:id/thumbnail", h.opdsMedia((*BookHandler).GetOPDSThumbnail))
	r.GET("/books/:id/thumbnail/small", h.opdsMedia((*BookHandler).GetOPDSThumbnailSmall))
	if !v2 {
		return
	}
	r.GET("/books/:id/pages/:pageNumber", middleware.RequireRole(string(model.UserRolePageStreaming)), h.opdsMedia((*BookHandler).GetOPDSPage))
	r.GET("/books/:id/pages/:pageNumber/raw", middleware.RequireRole(string(model.UserRolePageStreaming)), h.opdsMedia((*BookHandler).GetPageRaw))
	r.GET("/books/:id/resource/*resource", h.opdsMedia((*BookHandler).GetResource))
	r.GET("/books/:id/progression", h.opdsMedia((*BookHandler).GetProgression))
	r.PUT("/books/:id/progression", h.opdsMedia((*BookHandler).UpdateProgression))
	r.GET("/books/:id/positions", h.opdsMedia((*BookHandler).GetPositions))
	r.GET("/books/:id/manifest", func(c *gin.Context) { h.opdsManifest(c, "") })
	r.GET("/books/:id/manifest/epub", func(c *gin.Context) { h.opdsManifest(c, "epub") })
	r.GET("/books/:id/manifest/pdf", func(c *gin.Context) { h.opdsManifest(c, "pdf") })
	r.GET("/books/:id/manifest/divina", func(c *gin.Context) { h.opdsManifest(c, "divina") })
}

// GetOPDSPage adapts OPDS-PSE's zero-based index to the common one-based media
// handler. Invalid values remain invalid, and content access is checked there
// before page parsing, cache validation, conversion or streaming.
func (h *OPDSHandler) GetOPDSPage(c *gin.Context) {
	if !middleware.HasRole(c, string(model.UserRolePageStreaming)) {
		middleware.AbortWithError(c, http.StatusForbidden, "Insufficient permissions")
		return
	}
	if h.bookHandler == nil {
		abortContentError(c, model.ErrServiceNotAvailable)
		return
	}
	params := c.Params
	c.Params = append(gin.Params(nil), params...)
	defer func() { c.Params = params }()
	for i := range c.Params {
		if c.Params[i].Key != "pageNumber" {
			continue
		}
		index, err := strconv.Atoi(c.Params[i].Value)
		if err != nil || index < 0 || index == int(^uint(0)>>1) {
			c.Params[i].Value = "0"
		} else {
			c.Params[i].Value = strconv.Itoa(index + 1)
		}
		break
	}
	h.bookHandler.GetOPDSPage(c)
}

type opdsManifestDocument struct {
	opdsV2Publication
	ReadingOrder []dto.WebPubLinkDTO    `json:"readingOrder"`
	Resources    []dto.WebPubLinkDTO    `json:"resources,omitempty"`
	TOC          []dto.WebPubTOCItemDTO `json:"toc,omitempty"`
}

func (h *OPDSHandler) opdsManifest(c *gin.Context, profile string) {
	bookDTO, book, media, scope, ok := h.loadOPDSManifestSource(c)
	if !ok {
		return
	}
	profile, ok = resolveOPDSManifestProfile(c, media, profile)
	if !ok {
		return
	}
	if h.bookHandler != nil {
		h.bookHandler.ensurePageDimensions(c.Request.Context(), book.ID, book.Media)
	}
	h.writeOPDSManifest(c, bookDTO, book, media, scope, profile)
}

func (h *OPDSHandler) loadOPDSManifestSource(c *gin.Context) (*repository.BookDTO, *model.Book, *model.Media, model.SearchContext, bool) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return nil, nil, nil, scope, false
	}
	visible, ok := h.bookDtoRepo.(repository.BookVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return nil, nil, nil, scope, false
	}
	bookDTO, err := visible.FindVisibleByIDOrNull(c.Request.Context(), c.Param("id"), scope)
	if err != nil {
		abortContentError(c, err)
		return nil, nil, nil, scope, false
	}
	if bookDTO == nil {
		abortContentError(c, model.ErrBookNotFound)
		return nil, nil, nil, scope, false
	}
	if h.bookService == nil {
		abortContentError(c, model.ErrServiceNotAvailable)
		return nil, nil, nil, scope, false
	}
	book, err := h.bookService.FindByID(c.Request.Context(), bookDTO.ID)
	if err != nil {
		abortContentError(c, err)
		return nil, nil, nil, scope, false
	}
	if book == nil {
		abortContentError(c, model.ErrBookNotFound)
		return nil, nil, nil, scope, false
	}
	media := book.Media
	if media == nil {
		media, err = h.bookService.GetMedia(c.Request.Context(), book.ID)
		if err != nil {
			abortContentError(c, err)
			return nil, nil, nil, scope, false
		}
	}
	if media == nil || (media.Status != "" && media.Status != model.MediaStatusReady) {
		middleware.AbortWithError(c, http.StatusNotFound, "Book analysis failed")
		return nil, nil, nil, scope, false
	}
	mediaCopy := *media
	mediaCopy.Pages = append([]model.MediaPage(nil), media.Pages...)
	bookCopy := *book
	bookCopy.Media = &mediaCopy
	return bookDTO, &bookCopy, media, scope, true
}

func resolveOPDSManifestProfile(c *gin.Context, media *model.Media, requested string) (string, bool) {
	actual, known := model.MediaProfileForMediaType(media.MediaType)
	if !known {
		middleware.AbortWithError(c, http.StatusNotFound, "Book analysis failed")
		return "", false
	}
	if requested == "" {
		requested = strings.ToLower(string(actual))
	}
	compatible := (requested == "epub" && actual == model.MediaProfileEPUB) ||
		(requested == "pdf" && actual == model.MediaProfilePDF) ||
		(requested == "divina" && actual != model.MediaProfileEPUB || requested == "divina" && media.EpubDivinaCompatible)
	if !compatible {
		middleware.AbortWithError(c, http.StatusBadRequest, "Book media is not compatible with the requested profile")
		return "", false
	}
	return requested, true
}

func (h *OPDSHandler) writeOPDSManifest(c *gin.Context, bookDTO *repository.BookDTO, book *model.Book, media *model.Media, scope model.SearchContext, profile string) {
	manifest := dto.BuildWebPubManifest(book, c.Request)
	if profile == "divina" {
		manifest = dto.BuildDivinaManifest(book, c.Request)
		if actual, _ := model.MediaProfileForMediaType(media.MediaType); actual == model.MediaProfilePDF {
			for i := range manifest.ReadingOrder {
				link := &manifest.ReadingOrder[i]
				link.Href = strings.TrimSuffix(link.Href, "/raw") + "?convert=jpeg"
				link.Type = "image/jpeg"
			}
		}
	}
	// The REST manifest builder owns EPUB spine/resource/TOC and image dimensions.
	// Only its route namespace and OPDS discovery metadata differ here.
	base := opdsV2Base(c) + "/books/"
	rewrite := func(href string) string { return strings.Replace(href, "/api/v1/books/", base, 1) }
	for i := range manifest.ReadingOrder {
		manifest.ReadingOrder[i].Href = rewrite(manifest.ReadingOrder[i].Href)
	}
	for i := range manifest.Resources {
		manifest.Resources[i].Href = rewrite(manifest.Resources[i].Href)
	}
	rewriteOPDSTOC(manifest.TOC, rewrite)
	publication := opdsV2BookPublication(c, bookDTO)
	if !h.opdsManifestMetadata(c, &publication.Metadata, bookDTO, media, scope, profile) {
		return
	}
	for i := range publication.Links {
		if publication.Links[i].Rel == "self" {
			publication.Links[i].Href = getBaseURL(c) + c.Request.URL.RequestURI()
			publication.Links[i].Type = opdsV2PublicationMediaType
		}
	}
	data, err := json.Marshal(opdsManifestDocument{
		opdsV2Publication: publication, ReadingOrder: manifest.ReadingOrder,
		Resources: manifest.Resources, TOC: manifest.TOC,
	})
	if err != nil {
		abortContentError(c, err)
		return
	}
	servePrivateBookBytes(c, data, opdsV2PublicationMediaType, bookMediaPayloadETag("opds-manifest", data), time.Time{})
}

func rewriteOPDSTOC(items []dto.WebPubTOCItemDTO, rewrite func(string) string) {
	for i := range items {
		items[i].Href = rewrite(items[i].Href)
		rewriteOPDSTOC(items[i].Children, rewrite)
	}
}

// Manifest profiles carry the reader presentation contract, while catalog
// publications keep only discovery metadata.
func (h *OPDSHandler) opdsManifestMetadata(c *gin.Context, metadata *opdsV2PublicationMetadata, book *repository.BookDTO, media *model.Media, scope model.SearchContext, profile string) bool {
	metadata.ConformsTo = "https://readium.org/webpub-manifest/profiles/" + profile
	if profile == "epub" && media.Extension != nil {
		layout := "reflowable"
		if media.Extension.IsFixedLayout {
			layout = "fixed"
		}
		metadata.Rendition = &opdsV2Rendition{Layout: layout}
	}
	if book.SeriesID == "" {
		return true
	}
	visible, ok := h.seriesDtoRepo.(repository.SeriesVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return false
	}
	series, err := visible.FindVisibleByIDOrNull(c.Request.Context(), book.SeriesID, scope)
	if err != nil {
		abortContentError(c, err)
		return false
	}
	if series == nil {
		abortContentError(c, model.ErrSeriesNotFound)
		return false
	}
	metadata.Language = series.Language
	switch model.ReadingDirection(series.ReadingDirection) {
	case model.ReadingDirectionLeftToRight:
		metadata.ReadingProgression = "ltr"
	case model.ReadingDirectionRightToLeft:
		metadata.ReadingProgression = "rtl"
	case model.ReadingDirectionVertical, model.ReadingDirectionWebtoon:
		metadata.ReadingProgression = "ttb"
	}
	return true
}
