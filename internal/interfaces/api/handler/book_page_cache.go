package handler

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func pageRepresentationKey(req pageStreamRequest, mediaType string) string {
	return fmt.Sprintf("book-page-v1\x00%s\x00%d\x00%s\x00%s\x00%s\x00",
		req.bookID, req.pageNumber, req.endpoint, req.convertTo, mediaType)
}

func pageStreamETag(req pageStreamRequest, mediaType string, stream io.ReadCloser) string {
	versioned, ok := stream.(interface {
		ContentVersion() string
		ContentSize() int64
	})
	if !ok || versioned.ContentSize() <= 0 || versioned.ContentVersion() == "" {
		return ""
	}
	// Metadata describes the opened generation; it is not a hash of page bytes.
	sum := sha256.Sum256([]byte(pageRepresentationKey(req, mediaType) + versioned.ContentVersion()))
	return fmt.Sprintf("W/\"%x\"", sum)
}

func pageBytesETag(req pageStreamRequest, mediaType string, data []byte) string {
	// These branches already generated data. Never buffer a stream to get a tag.
	hash := sha256.New()
	_, _ = io.WriteString(hash, pageRepresentationKey(req, mediaType))
	_, _ = hash.Write(data)
	return fmt.Sprintf("\"%x\"", hash.Sum(nil))
}

// validatePageCache is called only after normal access and representation/open
// checks succeed. A hit still releases the caller's stream lease through defer.
func (h *BookHandler) validatePageCache(c *gin.Context, req pageStreamRequest, etag string, start time.Time) bool {
	c.Header("Cache-Control", "private, no-store")
	if etag != "" {
		c.Header("Cache-Control", "private, no-cache")
	}
	c.Writer.Header().Add("Vary", "Cookie, Authorization, X-Auth-Token")
	if etag != "" {
		c.Header("ETag", etag)
	}
	if values := c.Request.Header.Values("If-Match"); len(values) > 0 &&
		!pageETagMatches(strings.Join(values, ","), etag, false) {
		c.Header("Cache-Control", "no-store")
		c.Writer.Header().Del("ETag")
		c.Status(http.StatusPreconditionFailed)
		h.recordBookPageStreamMetrics(c.Request.Context(), req.endpoint, "precondition_failed", 0, time.Since(start))
		return true
	}
	if pageETagMatches(strings.Join(c.Request.Header.Values("If-None-Match"), ","), etag, true) {
		c.Status(http.StatusNotModified)
		h.recordBookPageStreamMetrics(c.Request.Context(), req.endpoint, "not_modified", 0, time.Since(start))
		return true
	}
	// No Last-Modified is advertised: DB timestamps cannot identify file bytes.
	// Date conditions therefore cannot override the representation's ETag.
	return false
}

// pageETagMatches accepts complete entity-tag lists, including quoted commas.
// Malformed lists never produce a cache hit. If-Match uses strong comparison;
// If-None-Match uses weak comparison (RFC 9110 sections 13.1.1 and 13.1.2).
func pageETagMatches(value, current string, weak bool) bool {
	value = strings.TrimSpace(value)
	if value == "*" {
		return true // The caller has already established that the representation exists.
	}
	matched := false
	for value != "" {
		if value[0] == ',' {
			value = strings.TrimSpace(value[1:])
			continue
		}
		tag, rest, ok := scanPageETag(value)
		if !ok {
			return false
		}
		if weak {
			matched = matched || (current != "" && strings.TrimPrefix(tag, "W/") == strings.TrimPrefix(current, "W/"))
		} else {
			matched = matched || (current != "" && !strings.HasPrefix(tag, "W/") && tag == current)
		}
		value = strings.TrimSpace(rest)
		if value != "" && value[0] != ',' {
			return false
		}
	}
	return matched
}

func scanPageETag(value string) (tag, rest string, ok bool) {
	start := 0
	if strings.HasPrefix(value, "W/") {
		start = 2
	}
	if len(value) <= start || value[start] != '"' {
		return "", "", false
	}
	for i := start + 1; i < len(value); i++ {
		if value[i] == '"' {
			return value[:i+1], value[i+1:], true
		}
		if value[i] < 0x21 || value[i] == 0x7f {
			return "", "", false
		}
	}
	return "", "", false
}

// copyPageStream withholds the final byte until the entry reaches clean EOF.
// This preserves bounded streaming while preventing a late CRC/read failure
// from completing a cacheable Content-Length response. The actual archive entry
// size takes precedence over database metadata.
func copyPageStream(dst io.Writer, src io.Reader, size int64) (int64, error) {
	buffer := make([]byte, 32*1024)
	if size <= 0 {
		return io.CopyBuffer(dst, src, buffer)
	}
	written, err := io.CopyBuffer(dst, io.LimitReader(src, size-1), buffer)
	if err != nil {
		return written, err
	}
	if written != size-1 {
		return written, io.ErrUnexpectedEOF
	}
	tail, err := io.ReadAll(io.LimitReader(src, 2)) // bounded lookahead, never a page buffer
	if err != nil {
		return written, err
	}
	if len(tail) != 1 {
		return written, fmt.Errorf("page stream size differs from the opened entry")
	}
	n, err := dst.Write(tail)
	return written + int64(n), err
}

func disablePageCache(headers http.Header) {
	headers.Set("Cache-Control", "no-store")
	headers.Del("ETag")
	headers.Del("Last-Modified")
}

// Page conditions have already been evaluated against opened/final content.
// Let ServeContent handle only Range/If-Range, without reinterpreting date or
// malformed entity-tag conditions. Do not change the original request headers.
func servePageHTTPContent(c *gin.Context, content io.ReadSeeker) {
	request := c.Request.Clone(c.Request.Context())
	for _, name := range []string{"If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since"} {
		request.Header.Del(name)
	}
	http.ServeContent(pageMediaWriter{c.Writer}, request, "", time.Time{}, content)
}

type pageMediaWriter struct{ http.ResponseWriter }

func (w pageMediaWriter) WriteHeader(status int) {
	if status >= http.StatusBadRequest {
		disablePageCache(w.Header())
	}
	w.ResponseWriter.WriteHeader(status)
}

func (h *BookHandler) recordPageHTTPResult(c *gin.Context, req pageStreamRequest, start time.Time) {
	result := "ok"
	if c.Writer.Status() >= http.StatusBadRequest {
		result = "error"
	}
	h.recordBookPageStreamMetrics(c.Request.Context(), req.endpoint, result, int64(max(0, c.Writer.Size())), time.Since(start))
}
