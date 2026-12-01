package dto

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ============================================================
// WebPub Manifest DTOs
// ============================================================

// WebPubManifestDTO WebPub 清单 DTO
type WebPubManifestDTO struct {
	Context      []string           `json:"@context"`
	Metadata     WebPubMetadataDTO  `json:"metadata"`
	Links        []WebPubLinkDTO    `json:"links,omitempty"`
	ReadingOrder []WebPubLinkDTO    `json:"readingOrder"`
	Resources    []WebPubLinkDTO    `json:"resources,omitempty"`
	TOC          []WebPubTOCItemDTO `json:"toc,omitempty"`
}

// WebPubMetadataDTO WebPub 元数据 DTO
type WebPubMetadataDTO struct {
	Type          string              `json:"@type,omitempty"`
	Title         string              `json:"title"`
	Author        []string            `json:"author,omitempty"`
	Identifier    string              `json:"identifier,omitempty"`
	Language      string              `json:"language,omitempty"`
	Published     string              `json:"published,omitempty"`
	Modified      time.Time           `json:"modified,omitempty"`
	Description   string              `json:"description,omitempty"`
	NumberOfPages int                 `json:"numberOfPages,omitempty"`
	BelongsTo     *WebPubBelongsToDTO `json:"belongsTo,omitempty"`
}

// WebPubBelongsToDTO WebPub 归属信息
type WebPubBelongsToDTO struct {
	Series []WebPubSeriesDTO `json:"series,omitempty"`
}

// WebPubSeriesDTO WebPub 系列信息
type WebPubSeriesDTO struct {
	Name     string   `json:"name"`
	Position *float64 `json:"position,omitempty"`
}

// WebPubLinkDTO WebPub 链接 DTO
type WebPubLinkDTO struct {
	Href       string               `json:"href"`
	Type       string               `json:"type,omitempty"`
	Rel        string               `json:"rel,omitempty"`
	Title      string               `json:"title,omitempty"`
	Width      int                  `json:"width,omitempty"`
	Height     int                  `json:"height,omitempty"`
	Properties *WebPubPropertiesDTO `json:"properties,omitempty"`
}

// WebPubPropertiesDTO WebPub 属性 DTO
type WebPubPropertiesDTO struct {
	Page     string `json:"page,omitempty"`
	Spread   string `json:"spread,omitempty"`
	Fit      string `json:"fit,omitempty"`
	Overflow string `json:"overflow,omitempty"`
}

// WebPubTOCItemDTO 目录条目 DTO
type WebPubTOCItemDTO struct {
	Href     string             `json:"href"`
	Title    string             `json:"title"`
	Children []WebPubTOCItemDTO `json:"children,omitempty"`
}

// BuildWebPubManifest 根据书籍构建 WebPub Manifest
func BuildWebPubManifest(book *model.Book, req interface{}) *WebPubManifestDTO {
	_ = req

	contexts := []string{"https://readium.org/webpub-manifest/context.jsonld"}
	manifestType := "https://schema.org/Book"

	if book.Media != nil && isImageBasedMedia(book.Media.MediaType) {
		contexts = append(contexts, "https://readium.org/webpub-manifest/contexts/divina/context.jsonld")
		manifestType = "https://schema.org/ComicStory"
	}

	metadata := WebPubMetadataDTO{Type: manifestType, Identifier: book.ID, Modified: book.UpdatedAt}

	if book.Metadata != nil {
		metadata.Title = book.Metadata.Title
		if metadata.Title == "" {
			metadata.Title = book.Name
		}
		metadata.Description = book.Metadata.Summary
		authors := make([]string, 0)
		for _, a := range book.Metadata.Authors {
			authors = append(authors, a.Name)
		}
		metadata.Author = authors
		if book.Metadata.ReleaseDate != nil {
			metadata.Published = book.Metadata.ReleaseDate.Format("2006-01-02")
		}
	} else {
		metadata.Title = book.Name
	}

	if book.Media != nil {
		metadata.NumberOfPages = book.Media.PageCount
	}

	if book.SeriesID != "" {
		position := book.Number
		seriesName := ""
		if book.Series != nil {
			seriesName = book.Series.Name
		}
		metadata.BelongsTo = &WebPubBelongsToDTO{
			Series: []WebPubSeriesDTO{{Name: seriesName, Position: &position}},
		}
	}

	readingOrder := []WebPubLinkDTO{}
	resources := []WebPubLinkDTO{}
	toc := []WebPubTOCItemDTO{}

	if book.Media != nil {
		switch strings.ToLower(strings.TrimSpace(book.Media.MediaType)) {
		case string(model.MediaTypePDF):
			readingOrder = buildPDFReadingOrder(book.ID, book.Media.PageCount)
		case string(model.MediaTypeEPUB):
			readingOrder, resources = buildEPUBReadingOrderAndResources(book.ID, book.Media.Files)
			toc = buildTOCFromEpubExtension(book.ID, book.Media.Extension, book.Media.Files)
		default:
			readingOrder = buildImageReadingOrder(book.ID, book.Media.Pages)
		}
		if len(readingOrder) == 0 && len(book.Media.Pages) > 0 {
			readingOrder = buildImageReadingOrder(book.ID, book.Media.Pages)
		}
	}

	links := []WebPubLinkDTO{
		{Rel: "self", Href: fmt.Sprintf("/api/v1/books/%s/manifest", book.ID), Type: "application/webpub+json"},
		{Rel: "cover", Href: fmt.Sprintf("/api/v1/books/%s/thumbnail", book.ID), Type: "image/jpeg"},
	}

	return &WebPubManifestDTO{
		Context: contexts, Metadata: metadata, Links: links,
		ReadingOrder: readingOrder, Resources: resources, TOC: toc,
	}
}

func BuildDivinaManifest(book *model.Book, req interface{}) *WebPubManifestDTO {
	manifest := BuildWebPubManifest(book, req)
	const divinaContext = "https://readium.org/webpub-manifest/contexts/divina/context.jsonld"
	hasDivinaContext := false
	for _, context := range manifest.Context {
		hasDivinaContext = hasDivinaContext || context == divinaContext
	}
	if !hasDivinaContext {
		manifest.Context = append(manifest.Context, divinaContext)
	}
	if book.Media != nil && !strings.EqualFold(strings.TrimSpace(book.Media.MediaType), string(model.MediaTypePDF)) {
		manifest.ReadingOrder = buildImageReadingOrder(book.ID, book.Media.Pages)
	}
	manifest.Resources = []WebPubLinkDTO{}
	manifest.TOC = []WebPubTOCItemDTO{}
	manifest.Links[0] = WebPubLinkDTO{Rel: "self", Href: fmt.Sprintf("/api/v1/books/%s/manifest/divina", book.ID), Type: "application/divina+json"}
	return manifest
}

func buildImageReadingOrder(bookID string, pages []model.MediaPage) []WebPubLinkDTO {
	if len(pages) == 0 {
		return []WebPubLinkDTO{}
	}
	readingOrder := make([]WebPubLinkDTO, 0, len(pages))
	for i, page := range pages {
		pageNum := i + 1
		mediaType := strings.TrimSpace(page.MediaType)
		if mediaType == "" {
			mediaType = string(model.MediaTypeFromExtension(page.FileName))
		}
		readingOrder = append(readingOrder, WebPubLinkDTO{
			Href:   fmt.Sprintf("/api/v1/books/%s/pages/%d", bookID, pageNum),
			Type:   mediaType,
			Width:  page.Width,
			Height: page.Height,
		})
	}
	return readingOrder
}

func buildPDFReadingOrder(bookID string, pageCount int) []WebPubLinkDTO {
	if pageCount <= 0 {
		return []WebPubLinkDTO{}
	}
	readingOrder := make([]WebPubLinkDTO, 0, pageCount)
	for i := 1; i <= pageCount; i++ {
		readingOrder = append(readingOrder, WebPubLinkDTO{
			Href: fmt.Sprintf("/api/v1/books/%s/pages/%d/raw", bookID, i),
			Type: string(model.MediaTypePDF),
		})
	}
	return readingOrder
}

func buildEPUBReadingOrderAndResources(bookID string, files []model.MediaFile) ([]WebPubLinkDTO, []WebPubLinkDTO) {
	if len(files) == 0 {
		return []WebPubLinkDTO{}, []WebPubLinkDTO{}
	}

	pageFiles := make([]model.MediaFile, 0)
	assetFiles := make([]model.MediaFile, 0)
	for _, file := range files {
		if isEpubPageFile(file) {
			pageFiles = append(pageFiles, file)
		} else {
			assetFiles = append(assetFiles, file)
		}
	}

	if len(pageFiles) == 0 {
		pageFiles = inferEpubPageFiles(files)
		pageSet := make(map[string]struct{}, len(pageFiles))
		for _, file := range pageFiles {
			pageSet[file.FileName] = struct{}{}
		}
		assetFiles = make([]model.MediaFile, 0, len(files))
		for _, file := range files {
			if _, ok := pageSet[file.FileName]; ok {
				continue
			}
			assetFiles = append(assetFiles, file)
		}
	}

	readingOrder := make([]WebPubLinkDTO, 0, len(pageFiles))
	for _, file := range pageFiles {
		readingOrder = append(readingOrder, WebPubLinkDTO{
			Href: buildBookResourceHref(bookID, file.FileName),
			Type: resolveManifestMediaType(file.MediaType, file.FileName),
		})
	}

	resources := make([]WebPubLinkDTO, 0, len(assetFiles))
	for _, file := range assetFiles {
		resources = append(resources, WebPubLinkDTO{
			Href: buildBookResourceHref(bookID, file.FileName),
			Type: resolveManifestMediaType(file.MediaType, file.FileName),
		})
	}

	return readingOrder, resources
}

func inferEpubPageFiles(files []model.MediaFile) []model.MediaFile {
	pages := make([]model.MediaFile, 0)
	for _, file := range files {
		if isHTMLLikeMediaType(file.MediaType, file.FileName) {
			pages = append(pages, file)
		}
	}
	return pages
}

func isEpubPageFile(file model.MediaFile) bool {
	if strings.EqualFold(file.SubType, model.MediaFileSubTypeEpubPage) {
		return true
	}
	if strings.EqualFold(file.SubType, model.MediaFileSubTypeEpubAsset) {
		return false
	}
	return isHTMLLikeMediaType(file.MediaType, file.FileName)
}

func isHTMLLikeMediaType(mediaType, fileName string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "application/xhtml+xml", "text/html", "application/html":
		return true
	}
	ext := strings.ToLower(filepath.Ext(fileName))
	return ext == ".xhtml" || ext == ".html" || ext == ".htm"
}

func resolveManifestMediaType(mediaType, fileName string) string {
	resolved := strings.TrimSpace(mediaType)
	if resolved != "" {
		return resolved
	}
	detected := model.MediaTypeFromExtension(fileName)
	if detected != "" {
		return string(detected)
	}
	if isHTMLLikeMediaType(mediaType, fileName) {
		return "application/xhtml+xml"
	}
	return "application/octet-stream"
}

func buildBookResourceHref(bookID, fileName string) string {
	trimmed := strings.TrimSpace(fileName)
	fragment := ""
	if idx := strings.Index(trimmed, "#"); idx >= 0 {
		fragment = trimmed[idx+1:]
		trimmed = trimmed[:idx]
	}

	normalized := normalizeResourcePath(trimmed)
	if normalized == "" {
		normalized = strings.TrimPrefix(strings.ReplaceAll(trimmed, "\\", "/"), "/")
	}
	parts := strings.Split(normalized, "/")
	escaped := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		segment := p
		if decoded, err := url.PathUnescape(p); err == nil {
			segment = decoded
		}
		escaped = append(escaped, url.PathEscape(segment))
	}
	href := fmt.Sprintf("/api/v1/books/%s/resource/%s", bookID, strings.Join(escaped, "/"))
	if len(escaped) == 0 {
		href = fmt.Sprintf("/api/v1/books/%s/resource", bookID)
	}
	if fragment != "" {
		fragmentToEncode := fragment
		if decoded, err := url.PathUnescape(fragment); err == nil {
			fragmentToEncode = decoded
		}
		href += "#" + url.PathEscape(fragmentToEncode)
	}
	return href
}

func buildTOCFromEpubExtension(bookID string, extension *model.MediaExtensionEpub, files model.MediaFiles) []WebPubTOCItemDTO {
	if extension == nil || len(extension.TOC) == 0 {
		return []WebPubTOCItemDTO{}
	}
	toc := make([]WebPubTOCItemDTO, 0, len(extension.TOC))
	for _, entry := range extension.TOC {
		toc = append(toc, toWebPubTOCItem(bookID, entry, files))
	}
	return toc
}

func toWebPubTOCItem(bookID string, entry model.EpubTocEntry, files model.MediaFiles) WebPubTOCItemDTO {
	resolvedHref := resolveTOCResourceHref(entry.Href, files)
	item := WebPubTOCItemDTO{
		Href:  buildBookResourceHref(bookID, resolvedHref),
		Title: entry.Title,
	}
	if len(entry.Children) > 0 {
		item.Children = make([]WebPubTOCItemDTO, 0, len(entry.Children))
		for _, child := range entry.Children {
			item.Children = append(item.Children, toWebPubTOCItem(bookID, child, files))
		}
	}
	return item
}

func resolveTOCResourceHref(rawHref string, files model.MediaFiles) string {
	trimmed := strings.TrimSpace(rawHref)
	if trimmed == "" {
		return trimmed
	}

	pathPart, fragment := splitHrefFragment(trimmed)
	normalizedPath := normalizeResourcePath(pathPart)
	if normalizedPath == "" {
		return trimmed
	}

	resolvedPath := resolveResourcePathAgainstFiles(normalizedPath, files)
	if resolvedPath == "" {
		resolvedPath = normalizedPath
	}

	if fragment == "" {
		return resolvedPath
	}
	return resolvedPath + "#" + fragment
}

func splitHrefFragment(href string) (string, string) {
	if idx := strings.Index(href, "#"); idx >= 0 {
		return href[:idx], href[idx+1:]
	}
	return href, ""
}

func resolveResourcePathAgainstFiles(targetPath string, files model.MediaFiles) string {
	targetCandidates := normalizedResourceCandidates(targetPath)
	if len(targetCandidates) == 0 {
		return ""
	}

	for _, file := range files {
		fileCandidates := normalizedResourceCandidates(file.FileName)
		for _, fileCandidate := range fileCandidates {
			for _, target := range targetCandidates {
				if fileCandidate == target {
					return normalizeResourcePath(file.FileName)
				}
			}
		}
	}

	var suffixMatch string
	for _, file := range files {
		fileCandidates := normalizedResourceCandidates(file.FileName)
		matched := false
		for _, fileCandidate := range fileCandidates {
			for _, target := range targetCandidates {
				if hasResourcePathSuffix(fileCandidate, target) {
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			continue
		}
		resolved := normalizeResourcePath(file.FileName)
		if suffixMatch != "" && suffixMatch != resolved {
			return ""
		}
		suffixMatch = resolved
	}
	return suffixMatch
}

func normalizedResourceCandidates(rawPath string) []string {
	normalized := normalizeResourcePath(rawPath)
	if normalized == "" {
		return nil
	}

	candidates := []string{normalized}
	if decoded, err := url.PathUnescape(normalized); err == nil {
		decodedNormalized := normalizeResourcePath(decoded)
		if decodedNormalized != "" && decodedNormalized != normalized {
			candidates = append(candidates, decodedNormalized)
		}
	}
	return candidates
}

func hasResourcePathSuffix(fullPath, target string) bool {
	if fullPath == target {
		return true
	}
	return strings.HasSuffix(fullPath, "/"+target)
}

func normalizeResourcePath(rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}

	if parsed, err := url.Parse(trimmed); err == nil && parsed.Path != "" {
		trimmed = parsed.Path
	}
	if idx := strings.Index(trimmed, "#"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	if idx := strings.Index(trimmed, "?"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	trimmed = strings.ReplaceAll(trimmed, "\\", "/")
	trimmed = strings.TrimPrefix(trimmed, "/")

	clean := strings.TrimPrefix(path.Clean("/"+trimmed), "/")
	if clean == "." || clean == "" {
		return ""
	}
	return clean
}

// isImageBasedMedia 判断是否为图片类型媒体
func isImageBasedMedia(mediaType string) bool {
	switch mediaType {
	case "application/zip", "application/x-cbz", "application/vnd.comicbook+zip",
		"application/x-cbr", "application/vnd.comicbook+rar", "application/x-rar-compressed",
		"application/x-7z-compressed", "application/x-cb7-compressed":
		return true
	}
	return false
}
