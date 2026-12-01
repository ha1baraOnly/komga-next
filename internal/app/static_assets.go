package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

var (
	staticHashPattern    = regexp.MustCompile(`-[A-Za-z0-9_-]{8}\.[^./]+$`)
	staticQualityPattern = regexp.MustCompile(`^(0(\.[0-9]{0,3})?|1(\.0{0,3})?|\.[0-9]{1,3})$`)
	errStaticDirectory   = errors.New("static path is a directory")
	errStaticEncoding    = errors.New("no acceptable static representation")
)

// staticAssetServer serves a trusted deployment directory or immutable embed FS.
// It never lists directories. Only immutable files cache content digests: local
// STATIC_PATH edits must revalidate even when size and mtime happen to be reused.
type staticAssetServer struct {
	files     http.FileSystem
	immutable bool
	etags     sync.Map
}

func newStaticAssetServer(files http.FileSystem, immutable bool) *staticAssetServer {
	return &staticAssetServer{files: files, immutable: immutable}
}

func (s *staticAssetServer) serveSPA(c *gin.Context) {
	requestPath := c.Request.URL.Path
	if shouldBypassSPARoute(requestPath) || !validStaticPath(requestPath) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Not Found"})
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		c.Header("Allow", "GET, HEAD")
		c.Status(http.StatusMethodNotAllowed)
		return
	}
	if name, ok := resolveStaticAssetPath(requestPath); ok {
		if !s.serveFile(c, name) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not Found"})
		}
		return
	}
	name := strings.TrimPrefix(path.Clean(requestPath), "/")
	if name == "" || name == "." {
		name = "index.html"
	}
	if s.serveFile(c, name) {
		return
	}
	// A missing explicit asset must never turn into a successful HTML response.
	if path.Ext(name) != "" || !s.serveFile(c, "index.html") {
		c.JSON(http.StatusNotFound, gin.H{"error": "Not Found"})
	}
}

func shouldBypassSPARoute(name string) bool {
	for _, prefix := range []string{"/api", "/sse", "/opds", "/swagger"} {
		if name == prefix || strings.HasPrefix(name, prefix+"/") {
			return true
		}
	}
	return false
}

func validStaticPath(name string) bool {
	if strings.ContainsAny(name, "\\\x00") {
		return false
	}
	for _, segment := range strings.Split(name, "/") {
		if strings.HasPrefix(segment, ".") {
			return false
		}
	}
	return true
}

// Relative Vite URLs can be rooted under a deep client route.
func resolveStaticAssetPath(name string) (string, bool) {
	for _, prefix := range []string{"/assets", "/js", "/css", "/fonts", "/img"} {
		if name == prefix {
			return strings.TrimPrefix(prefix, "/"), true
		}
		if i := strings.Index(name, prefix+"/"); i >= 0 {
			return strings.TrimPrefix(path.Clean(name[i:]), "/"), true
		}
	}
	return "", false
}

type staticRepresentation struct {
	file     http.File
	info     fs.FileInfo
	name     string
	encoding string
}

func (s *staticAssetServer) open(name string) (staticRepresentation, error) {
	if s.files == nil {
		return staticRepresentation{}, fs.ErrNotExist
	}
	f, err := s.files.Open(name)
	if err != nil {
		return staticRepresentation{}, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return staticRepresentation{}, err
	}
	if info.IsDir() {
		_ = f.Close()
		return staticRepresentation{}, errStaticDirectory
	}
	return staticRepresentation{file: f, info: info, name: name}, nil
}

func (s *staticAssetServer) serveFile(c *gin.Context, name string) bool {
	source, err := s.open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errStaticDirectory) {
			status = http.StatusNotFound
		}
		c.Status(status)
		return true
	}
	defer source.file.Close()

	contentType, err := staticContentType(source)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return true
	}
	addStaticVary(c.Writer.Header(), "Accept-Encoding")
	selected, err := s.representationForRequest(source, c.Request)
	if err != nil {
		c.Status(http.StatusNotAcceptable)
		return true
	}
	if selected.file != source.file {
		defer selected.file.Close()
	}
	etag, err := s.etag(selected)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return true
	}
	c.Header("ETag", etag)
	c.Header("Content-Type", contentType)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-cache")
	if strings.HasPrefix(name, "assets/") && staticHashPattern.MatchString(path.Base(name)) {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	}
	if selected.encoding != "" {
		c.Header("Content-Encoding", selected.encoding)
	}
	request := c.Request
	if request.Header.Get("Range") != "" && (request.Method == http.MethodHead || selected.encoding != "") {
		// Do not encode a multipart range body. If identity was forbidden,
		// ignore Range and send the complete acceptable encoded representation.
		request = request.Clone(request.Context())
		request.Header.Del("Range")
	}
	writer := &staticResponseWriter{ResponseWriter: c.Writer, size: selected.info.Size()}
	http.ServeContent(writer, request, name, source.info.ModTime(), selected.file)
	return true
}

func (s *staticAssetServer) representationForRequest(source staticRepresentation, request *http.Request) (staticRepresentation, error) {
	preferences := parseStaticEncodings(request.Header.Values("Accept-Encoding"))
	// Byte ranges use the identity representation when it is acceptable.
	if request.Method == http.MethodGet && request.Header.Get("Range") != "" && preferences.identityAllowed() {
		return source, nil
	}
	return s.selectRepresentation(source, preferences)
}

func staticContentType(source staticRepresentation) (string, error) {
	if strings.HasSuffix(source.name, ".resource") && strings.Contains(path.Base(source.name), ".css") {
		return "text/css; charset=utf-8", nil
	}
	if contentType := mime.TypeByExtension(path.Ext(source.name)); contentType != "" {
		return contentType, nil
	}
	var sample [512]byte
	n, err := source.file.Read(sample[:])
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if _, err := source.file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return http.DetectContentType(sample[:n]), nil
}

func (s *staticAssetServer) etag(selected staticRepresentation) (string, error) {
	if s.immutable {
		if cached, ok := s.etags.Load(selected.name); ok {
			return cached.(string), nil
		}
	}
	digest := sha256.New()
	if _, err := io.Copy(digest, selected.file); err != nil {
		return "", err
	}
	if _, err := selected.file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	tag := "\"" + hex.EncodeToString(digest.Sum(nil)) + "\""
	if s.immutable {
		s.etags.Store(selected.name, tag)
	}
	return tag, nil
}

func addStaticVary(header http.Header, value string) {
	for _, line := range header.Values("Vary") {
		for _, existing := range strings.Split(line, ",") {
			if strings.TrimSpace(existing) == "*" || strings.EqualFold(strings.TrimSpace(existing), value) {
				return
			}
		}
	}
	header.Add("Vary", value)
}

// ServeContent omits encoded Content-Length. Add it only on successful 200,
// after preconditions: setting it earlier would leave an invalid length on 412.
type staticResponseWriter struct {
	http.ResponseWriter
	size        int64
	wroteHeader bool
}

func (w *staticResponseWriter) WriteHeader(status int) {
	if status >= http.StatusBadRequest {
		w.Header().Del("Content-Encoding")
		w.Header().Del("Content-Length")
		w.Header().Set("Cache-Control", "no-store")
	}
	if !w.wroteHeader && status == http.StatusOK && w.Header().Get("Content-Encoding") != "" {
		w.Header().Set("Content-Length", strconv.FormatInt(w.size, 10))
	}
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *staticResponseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

type staticEncodings map[string]float64

func parseStaticEncodings(lines []string) staticEncodings {
	preferences := staticEncodings{}
	if strings.TrimSpace(strings.Join(lines, ",")) == "" {
		preferences["identity"] = 1
		return preferences
	}
	for _, item := range strings.Split(strings.Join(lines, ","), ",") {
		fields := strings.Split(item, ";")
		name := strings.ToLower(strings.TrimSpace(fields[0]))
		if name == "" {
			continue
		}
		quality := 1.0
		if len(fields) > 1 {
			quality = 0
			key, value, ok := strings.Cut(strings.TrimSpace(fields[1]), "=")
			value = strings.TrimSpace(value)
			if len(fields) == 2 && ok && strings.EqualFold(strings.TrimSpace(key), "q") && staticQualityPattern.MatchString(value) {
				quality, _ = strconv.ParseFloat(value, 64)
			}
		}
		// Conflicting duplicate declarations take the restrictive value.
		if old, found := preferences[name]; !found || quality < old {
			preferences[name] = quality
		}
	}
	return preferences
}

func (p staticEncodings) quality(name string) float64 {
	if quality, found := p[name]; found {
		return quality
	}
	return p["*"]
}

func (p staticEncodings) identityAllowed() bool {
	if quality, explicit := p["identity"]; explicit {
		return quality > 0
	}
	quality, wildcard := p["*"]
	return !wildcard || quality > 0
}

func (s *staticAssetServer) selectRepresentation(source staticRepresentation, preferences staticEncodings) (staticRepresentation, error) {
	type choice struct {
		encoding string
		suffix   string
		quality  float64
	}
	choices := []choice{
		{encoding: "br", suffix: ".br", quality: preferences.quality("br")},
		{encoding: "gzip", suffix: ".gz", quality: preferences.quality("gzip")},
		{encoding: "identity", quality: preferences["identity"]},
	}
	sort.SliceStable(choices, func(i, j int) bool { return choices[i].quality > choices[j].quality })
	for _, candidate := range choices {
		if candidate.quality <= 0 {
			continue
		}
		if candidate.encoding == "identity" {
			return source, nil
		}
		encoded, err := s.open(source.name + candidate.suffix)
		if err != nil {
			continue
		}
		// A local source can be replaced without rerunning the build step.
		if !s.immutable && encoded.info.ModTime().Before(source.info.ModTime()) {
			_ = encoded.file.Close()
			continue
		}
		encoded.encoding = candidate.encoding
		return encoded, nil
	}
	if preferences.identityAllowed() {
		return source, nil
	}
	return staticRepresentation{}, errStaticEncoding
}
