package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

const privateBookMediaCache = "private, max-age=0, must-revalidate"

func bookMediaETag(identity string) string {
	return fmt.Sprintf("%q", fmt.Sprintf("%x", sha256.Sum256([]byte(identity))))
}

func bookMediaPayloadETag(representation string, data []byte) string {
	digest := sha256.New()
	_, _ = io.WriteString(digest, representation+"\x00")
	_, _ = digest.Write(data)
	return fmt.Sprintf("\"%x\"", digest.Sum(nil))
}

func setBookMediaCache(c *gin.Context, etag string, modified time.Time) {
	c.Header("Cache-Control", privateBookMediaCache)
	c.Header("ETag", etag)
	if !modified.IsZero() {
		c.Header("Last-Modified", modified.UTC().Format(http.TimeFormat))
	}
}

func bookMediaModified(book *model.Book, media *model.Media) time.Time {
	if media != nil && !media.UpdatedAt.IsZero() {
		return media.UpdatedAt
	}
	if !book.FileLastModified.IsZero() {
		return book.FileLastModified
	}
	return book.UpdatedAt
}

func bookMediaDisposition(disposition, name string) string {
	return mime.FormatMediaType(disposition, map[string]string{"filename": name})
}

func bookPageFileName(req pageStreamRequest, mediaType string) string {
	extension := map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp",
		"image/gif": ".gif", "application/pdf": ".pdf", "image/svg+xml": ".svg",
	}[mediaType]
	return req.fileName + "-" + strconv.Itoa(req.pageNumber) + extension
}

func abortBookMediaError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrResourceNotFound):
		middleware.AbortWithError(c, http.StatusBadRequest, "Page number does not exist")
	case errors.Is(err, model.ErrBookNotFound), errors.Is(err, model.ErrMediaNotFound), errors.Is(err, os.ErrNotExist):
		middleware.AbortWithError(c, http.StatusNotFound, "Book media not found")
	default:
		_ = c.Error(err)
		middleware.AbortWithError(c, http.StatusInternalServerError, "Unable to read book media")
	}
}

func configureBookPageRequest(c *gin.Context, req *pageStreamRequest, book *model.Book, media *model.Media) bool {
	if !validateBookPageRequest(c, req, media) {
		return false
	}
	req.fileName = book.Name
	if req.fileName == "" {
		req.fileName = book.ID
	}
	req.pdfImage = req.endpoint != "raw" && (req.endpoint != "page" || !req.contentNegotiation || !bookPagePrefersPDF(c.GetHeader("Accept")))
	if req.endpoint == "page" && req.contentNegotiation {
		c.Writer.Header().Add("Vary", "Accept")
	}

	return true
}

func validateBookPageRequest(c *gin.Context, req *pageStreamRequest, media *model.Media) bool {
	if media == nil || (media.Status != "" && media.Status != model.MediaStatusReady) {
		middleware.AbortWithError(c, http.StatusNotFound, "Book analysis failed")
		return false
	}
	count := media.PageCount
	if count == 0 {
		count = len(media.Pages)
	}
	if (count > 0 || media.Status == model.MediaStatusReady) && req.pageIndex >= count {
		middleware.AbortWithError(c, http.StatusBadRequest, "Page number does not exist")
		return false
	}
	return true
}

// A missing Accept header requests the normal image representation. Explicit PDF
// preference is used only by the REST endpoint; OPDS always requests images.
func bookPagePrefersPDF(accept string) bool {
	bestQuality, bestSpecificity, pdf := -1.0, -1, false
	for _, item := range strings.Split(accept, ",") {
		quality, specificity, candidatePDF, valid := parsePageAcceptItem(item)
		if !valid {
			continue
		}
		if quality > bestQuality || (quality == bestQuality && specificity > bestSpecificity) {
			bestQuality, bestSpecificity, pdf = quality, specificity, candidatePDF
		}
	}
	return pdf
}

func parsePageAcceptItem(item string) (float64, int, bool, bool) {
	mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(item))
	if err != nil {
		return 0, 0, false, false
	}
	isPDF := mediaType == "application/pdf" || mediaType == "application/*" || mediaType == "*/*"
	if !isPDF && !strings.HasPrefix(mediaType, "image/") {
		return 0, 0, false, false
	}
	quality := 1.0
	if raw, exists := params["q"]; exists {
		quality, err = strconv.ParseFloat(raw, 64)
		if err != nil || quality <= 0 || quality > 1 {
			return 0, 0, false, false
		}
	}
	specificity := 2
	if strings.HasSuffix(mediaType, "/*") {
		specificity = 1
	}
	if mediaType == "*/*" {
		specificity = 0
	}
	return quality, specificity, isPDF, true
}

func (h *BookHandler) serveBookPageBytes(c *gin.Context, req pageStreamRequest, data []byte, mediaType string, start time.Time) {
	if h.validatePageCache(c, req, pageBytesETag(req, mediaType, data), start) {
		return
	}
	c.Header("Content-Type", mediaType)
	c.Header("Content-Disposition", bookMediaDisposition("inline", bookPageFileName(req, mediaType)))
	servePageHTTPContent(c, bytes.NewReader(data))
	h.recordPageHTTPResult(c, req, start)
}

type bookMediaContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r bookMediaContextReader) Read(data []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(data)
}

// Archive entry streams cannot seek backwards. Only Range requests spool to
// disk, so ordinary full-page requests retain bounded streaming memory.
func (h *BookHandler) serveBookPageRange(c *gin.Context, req pageStreamRequest, stream io.Reader, mediaType string, size int64) {
	file, err := os.CreateTemp("", "komga-page-range-*")
	if err != nil {
		disablePageCache(c.Writer.Header())
		abortBookMediaError(c, err)
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	start := time.Now()
	written, err := io.CopyBuffer(file, bookMediaContextReader{c.Request.Context(), stream}, make([]byte, 32*1024))
	if err == nil && size > 0 && written != size {
		err = fmt.Errorf("page stream size differs from the opened entry")
	}
	if err != nil {
		disablePageCache(c.Writer.Header())
		abortBookMediaError(c, err)
		return
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		disablePageCache(c.Writer.Header())
		abortBookMediaError(c, err)
		return
	}
	c.Header("Content-Type", mediaType)
	c.Header("Content-Disposition", bookMediaDisposition("inline", bookPageFileName(req, mediaType)))
	servePageHTTPContent(c, file)
	h.recordPageHTTPResult(c, req, start)
}

type bookImageConverter interface {
	ConvertToJPEG([]byte) ([]byte, error)
	ConvertToPNG([]byte) ([]byte, error)
}

func (h *BookHandler) convertBookImage(c *gin.Context, data []byte, mediaType, format string) ([]byte, string, bool) {
	target := "image/" + format
	if mediaType == target {
		return data, target, true
	}
	converter, ok := h.pageThumbnailProcessor.(bookImageConverter)
	if !ok {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Image converter not available")
		return nil, "", false
	}
	if err := c.Request.Context().Err(); err != nil {
		abortBookMediaError(c, err)
		return nil, "", false
	}
	var err error
	if format == "png" {
		data, err = converter.ConvertToPNG(data)
	} else {
		data, err = converter.ConvertToJPEG(data)
	}
	if err != nil {
		_ = c.Error(err)
		middleware.AbortWithError(c, http.StatusNotFound, "Unable to convert image")
		return nil, "", false
	}
	if err := c.Request.Context().Err(); err != nil {
		abortBookMediaError(c, err)
		return nil, "", false
	}
	return data, target, true
}

func (h *BookHandler) serveConvertedBookPage(c *gin.Context, req pageStreamRequest, stream io.Reader, mediaType string) {
	start := time.Now()
	data, err := io.ReadAll(bookMediaContextReader{c.Request.Context(), stream})
	if err != nil {
		abortBookMediaError(c, err)
		return
	}
	data, mediaType, ok := h.convertBookImage(c, data, mediaType, req.convertTo)
	if !ok {
		return
	}
	h.serveBookPageBytes(c, req, data, mediaType, start)
}

// GetOPDSPage uses the common one-based page contract without REST PDF negotiation.
// OPDS 1.2 callers translate their zero-based index before invoking it.
func (h *BookHandler) GetOPDSPage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	h.servePageStream(c, "opds-page")
}

// GetOPDSThumbnail keeps the OPDS thumbnail representation JPEG.
func (h *BookHandler) GetOPDSThumbnail(c *gin.Context) {
	h.getOPDSThumbnail(c, 0)
}

// GetOPDSThumbnailSmall bounds uploaded and sidecar covers to a 300-pixel edge.
func (h *BookHandler) GetOPDSThumbnailSmall(c *gin.Context) {
	h.getOPDSThumbnail(c, 300)
}

func (h *BookHandler) getOPDSThumbnail(c *gin.Context, maxEdge int) {
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	if h.thumbnailService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail service not available")
		return
	}
	data, mediaType, err := h.thumbnailService.GetBookThumbnail(c.Request.Context(), c.Param("id"))
	if err != nil {
		abortContentError(c, err)
		return
	}
	if maxEdge > 0 {
		if h.pageThumbnailProcessor == nil {
			middleware.AbortWithError(c, http.StatusServiceUnavailable, "Thumbnail processor not available")
			return
		}
		data, mediaType, err = h.pageThumbnailProcessor.GenerateThumbnailMaxEdge(c.Request.Context(), data, mediaType, maxEdge)
		if err != nil {
			abortBookMediaError(c, err)
			return
		}
	}
	data, mediaType, ok := h.convertBookImage(c, data, mediaType, "jpeg")
	if !ok {
		return
	}
	etag := bookMediaPayloadETag("opds-thumbnail-jpeg:"+strconv.Itoa(maxEdge), data)
	setBookMediaCache(c, etag, time.Time{})
	c.Header("Content-Type", mediaType)
	serveBookHTTPContent(c, "", time.Time{}, bytes.NewReader(data))
}

func servePrivateBookBytes(c *gin.Context, data []byte, mediaType, etag string, modified time.Time) {
	setBookMediaCache(c, etag, modified)
	c.Header("Content-Type", mediaType)
	serveBookHTTPContent(c, "", modified, bytes.NewReader(data))
}

// ServeContent removes cache headers on range/precondition errors. These responses
// still expose authorized resource metadata, so retain private caching on them.
type privateBookMediaWriter struct{ http.ResponseWriter }

func (w privateBookMediaWriter) WriteHeader(status int) {
	w.Header().Set("Cache-Control", privateBookMediaCache)
	w.ResponseWriter.WriteHeader(status)
}

func serveBookHTTPContent(c *gin.Context, name string, modified time.Time, content io.ReadSeeker) {
	http.ServeContent(privateBookMediaWriter{c.Writer}, c.Request, name, modified, content)
}

// These query switches belong only to the REST page endpoint. Spring's defaulted
// request parameters also use their defaults for missing or empty values.
func parseBookPageBool(c *gin.Context, name string, fallback bool) (bool, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return fallback, true
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid "+name+" value")
		return false, false
	}
	return value, true
}
