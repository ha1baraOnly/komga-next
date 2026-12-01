package archive

import (
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// EpubExtractor EPUB 解压器
type EpubExtractor struct {
	zipExtractor *ZipExtractor
}

// NewEpubExtractor 创建 EPUB 解压器
func NewEpubExtractor() *EpubExtractor {
	return &EpubExtractor{
		zipExtractor: NewZipExtractor(),
	}
}

// EpubMetadata EPUB 元数据
type EpubMetadata struct {
	Title       string
	Creator     string
	Publisher   string
	Language    string
	Description string
	Subject     []string
	Date        string
	Identifier  string
	Rights      string
}

// ManifestItem 清单项
type ManifestItem struct {
	ID        string
	Href      string
	MediaType string
}

// SpineItem 书脊项
type SpineItem struct {
	IDRef  string
	Linear bool
}

// TocEntry 目录条目
type TocEntry struct {
	Label    string
	Href     string
	Children []TocEntry
}

type ncxNavPoint struct {
	NavLabel struct {
		Text string `xml:"text"`
	} `xml:"navLabel"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Children []ncxNavPoint `xml:"navPoint"`
}

// GetMetadata 获取 EPUB 元数据
func (e *EpubExtractor) GetMetadata(epubPath string) (*EpubMetadata, error) {
	opfPath, err := e.findOPF(epubPath)
	if err != nil {
		return nil, err
	}

	opfContent, err := e.zipExtractor.GetFileContent(epubPath, opfPath)
	if err != nil {
		return nil, err
	}

	return parseOPFMetadata(opfContent)
}

// GetManifest 获取清单
func (e *EpubExtractor) GetManifest(epubPath string) ([]ManifestItem, error) {
	opfPath, err := e.findOPF(epubPath)
	if err != nil {
		return nil, err
	}

	opfContent, err := e.zipExtractor.GetFileContent(epubPath, opfPath)
	if err != nil {
		return nil, err
	}

	return parseOPFManifest(opfContent, path.Dir(opfPath))
}

// GetSpine 获取书脊
func (e *EpubExtractor) GetSpine(epubPath string) ([]SpineItem, error) {
	opfPath, err := e.findOPF(epubPath)
	if err != nil {
		return nil, err
	}

	opfContent, err := e.zipExtractor.GetFileContent(epubPath, opfPath)
	if err != nil {
		return nil, err
	}

	return parseOPFSpine(opfContent)
}

// GetToc 获取目录
func (e *EpubExtractor) GetToc(epubPath string) ([]TocEntry, error) {
	files, err := e.zipExtractor.ListFiles(epubPath)
	if err != nil {
		return nil, err
	}

	navCandidates := make([]string, 0)
	ncxCandidates := make([]string, 0)

	if opfPath, findErr := e.findOPF(epubPath); findErr == nil {
		if opfContent, readErr := e.zipExtractor.GetFileContent(epubPath, opfPath); readErr == nil {
			if navRefs, ncxRefs, parseErr := parseOPFTocReferences(opfContent, path.Dir(opfPath)); parseErr == nil {
				navCandidates = append(navCandidates, navRefs...)
				ncxCandidates = append(ncxCandidates, ncxRefs...)
			}
		}
	}

	// Fallback candidates when OPF references are missing/incomplete.
	navCandidates = append(navCandidates, findFilesBySuffix(files, "nav.xhtml", "nav.html")...)
	ncxCandidates = append(ncxCandidates, findFilesBySuffix(files, ".ncx")...)

	for _, file := range uniqueTOCFileCandidates(navCandidates) {
		content, readErr := e.zipExtractor.GetFileContent(epubPath, file)
		if readErr != nil {
			continue
		}
		toc := parseNavToc(content)
		if len(toc) > 0 {
			return toc, nil
		}
	}

	for _, file := range uniqueTOCFileCandidates(ncxCandidates) {
		content, readErr := e.zipExtractor.GetFileContent(epubPath, file)
		if readErr != nil {
			continue
		}
		toc := parseNCXToc(content)
		if len(toc) > 0 {
			return toc, nil
		}
	}

	return nil, nil
}

func parseOPFTocReferences(opfContent []byte, basePath string) ([]string, []string, error) {
	type item struct {
		ID         string `xml:"id,attr"`
		Href       string `xml:"href,attr"`
		MediaType  string `xml:"media-type,attr"`
		Properties string `xml:"properties,attr"`
	}
	type manifest struct {
		Items []item `xml:"item"`
	}
	type spine struct {
		TOC string `xml:"toc,attr"`
	}
	type pkg struct {
		Manifest manifest `xml:"manifest"`
		Spine    spine    `xml:"spine"`
	}

	var parsed pkg
	if err := xml.Unmarshal(opfContent, &parsed); err != nil {
		return nil, nil, err
	}

	tocID := strings.TrimSpace(parsed.Spine.TOC)
	navRefs := make([]string, 0)
	ncxRefs := make([]string, 0)

	for _, item := range parsed.Manifest.Items {
		href := resolveOPFItemHref(basePath, item.Href)
		if href == "" {
			continue
		}

		mediaType := strings.ToLower(strings.TrimSpace(item.MediaType))
		if hasPropertyToken(item.Properties, "nav") {
			navRefs = append(navRefs, href)
		} else if isLikelyNavDocument(href, mediaType) {
			navRefs = append(navRefs, href)
		}

		if (tocID != "" && strings.EqualFold(strings.TrimSpace(item.ID), tocID)) ||
			mediaType == "application/x-dtbncx+xml" ||
			strings.HasSuffix(strings.ToLower(href), ".ncx") {
			ncxRefs = append(ncxRefs, href)
		}
	}

	return uniqueTOCFileCandidates(navRefs), uniqueTOCFileCandidates(ncxRefs), nil
}

func resolveOPFItemHref(basePath, href string) string {
	resolved, err := ResolveEpubReference(path.Join(basePath, "content.opf"), href)
	if err != nil {
		return ""
	}
	return resolved
}

func normalizeArchivePath(raw string) string {
	normalized := strings.TrimSpace(raw)
	if normalized == "" {
		return ""
	}
	normalized = strings.ReplaceAll(normalized, "\\", "/")
	normalized = strings.TrimPrefix(normalized, "/")
	cleaned := strings.TrimPrefix(path.Clean("/"+normalized), "/")
	if cleaned == "." {
		return ""
	}
	return cleaned
}

func hasPropertyToken(properties, token string) bool {
	target := strings.ToLower(strings.TrimSpace(token))
	if target == "" {
		return false
	}
	for _, property := range strings.Fields(strings.ToLower(properties)) {
		if strings.TrimSpace(property) == target {
			return true
		}
	}
	return false
}

func isLikelyNavDocument(href, mediaType string) bool {
	if mediaType != "application/xhtml+xml" && mediaType != "text/html" && mediaType != "application/html" {
		return false
	}
	lowerHref := strings.ToLower(strings.TrimSpace(href))
	if strings.HasSuffix(lowerHref, "nav.xhtml") || strings.HasSuffix(lowerHref, "nav.html") {
		return true
	}
	name := path.Base(lowerHref)
	return strings.Contains(name, "nav") || strings.Contains(name, "toc")
}

func findFilesBySuffix(files []string, suffixes ...string) []string {
	if len(files) == 0 || len(suffixes) == 0 {
		return nil
	}

	lowerSuffixes := make([]string, 0, len(suffixes))
	for _, suffix := range suffixes {
		normalized := strings.ToLower(strings.TrimSpace(suffix))
		if normalized != "" {
			lowerSuffixes = append(lowerSuffixes, normalized)
		}
	}

	matches := make([]string, 0)
	for _, file := range files {
		lowerFile := strings.ToLower(strings.TrimSpace(file))
		for _, suffix := range lowerSuffixes {
			if strings.HasSuffix(lowerFile, suffix) {
				matches = append(matches, file)
				break
			}
		}
	}
	return matches
}

func uniqueTOCFileCandidates(candidates []string) []string {
	if len(candidates) == 0 {
		return nil
	}

	unique := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		normalized := normalizeArchivePath(candidate)
		if normalized == "" {
			continue
		}
		lower := strings.ToLower(normalized)
		if _, exists := seen[lower]; exists {
			continue
		}
		seen[lower] = struct{}{}
		unique = append(unique, normalized)
	}
	return unique
}

// GetPages 获取页面列表
func (e *EpubExtractor) GetPages(epubPath string) ([]model.MediaPage, error) {
	files, err := e.zipExtractor.ListFiles(epubPath)
	if err != nil {
		return nil, err
	}

	var pages []model.MediaPage
	for _, file := range files {
		mediaType := model.MediaTypeFromExtension(file)
		if mediaType.IsImage() {
			pages = append(pages, model.MediaPage{
				FileName:  file,
				MediaType: string(mediaType),
			})
		}
	}

	return pages, nil
}

// GetCover 获取封面
func (e *EpubExtractor) GetCover(epubPath string) ([]byte, string, error) {
	manifest, err := e.GetManifest(epubPath)
	if err != nil {
		return nil, "", err
	}

	// 查找封面项
	for _, item := range manifest {
		if strings.Contains(strings.ToLower(item.ID), "cover") && strings.HasPrefix(item.MediaType, "image/") {
			content, err := e.zipExtractor.GetFileContent(epubPath, item.Href)
			if err == nil {
				return content, item.MediaType, nil
			}
		}
	}

	// 查找第一张图片
	for _, item := range manifest {
		if strings.HasPrefix(item.MediaType, "image/") {
			content, err := e.zipExtractor.GetFileContent(epubPath, item.Href)
			if err == nil {
				return content, item.MediaType, nil
			}
		}
	}

	return nil, "", nil
}

// findOPF 查找 OPF 文件
func (e *EpubExtractor) findOPF(epubPath string) (string, error) {
	// 读取 container.xml
	containerContent, err := e.zipExtractor.GetFileContent(epubPath, "META-INF/container.xml")
	if err != nil {
		return "", err
	}

	// 解析 container.xml
	type Rootfile struct {
		FullPath string `xml:"full-path,attr"`
	}
	type Container struct {
		Rootfile Rootfile `xml:"rootfiles>rootfile"`
	}

	var container Container
	if err := xml.Unmarshal(containerContent, &container); err != nil {
		return "", err
	}

	return container.Rootfile.FullPath, nil
}

// parseOPFMetadata 解析 OPF 元数据
func parseOPFMetadata(opfContent []byte) (*EpubMetadata, error) {
	type Metadata struct {
		Title       string   `xml:"title"`
		Creator     string   `xml:"creator"`
		Publisher   string   `xml:"publisher"`
		Language    string   `xml:"language"`
		Description string   `xml:"description"`
		Subject     []string `xml:"subject"`
		Date        string   `xml:"date"`
		Identifier  string   `xml:"identifier"`
		Rights      string   `xml:"rights"`
	}
	type Package struct {
		Metadata Metadata `xml:"metadata"`
	}

	var pkg Package
	if err := xml.Unmarshal(opfContent, &pkg); err != nil {
		return nil, err
	}

	return &EpubMetadata{
		Title:       pkg.Metadata.Title,
		Creator:     pkg.Metadata.Creator,
		Publisher:   pkg.Metadata.Publisher,
		Language:    pkg.Metadata.Language,
		Description: pkg.Metadata.Description,
		Subject:     pkg.Metadata.Subject,
		Date:        pkg.Metadata.Date,
		Identifier:  pkg.Metadata.Identifier,
		Rights:      pkg.Metadata.Rights,
	}, nil
}

// parseOPFManifest 解析 OPF 清单
func parseOPFManifest(opfContent []byte, basePath string) ([]ManifestItem, error) {
	type Item struct {
		ID        string `xml:"id,attr"`
		Href      string `xml:"href,attr"`
		MediaType string `xml:"media-type,attr"`
	}
	type Manifest struct {
		Items []Item `xml:"item"`
	}
	type Package struct {
		Manifest Manifest `xml:"manifest"`
	}

	var pkg Package
	if err := xml.Unmarshal(opfContent, &pkg); err != nil {
		return nil, err
	}

	var items []ManifestItem
	for _, item := range pkg.Manifest.Items {
		href := resolveOPFItemHref(basePath, item.Href)
		items = append(items, ManifestItem{
			ID:        item.ID,
			Href:      href,
			MediaType: item.MediaType,
		})
	}

	return items, nil
}

// parseOPFSpine 解析 OPF 书脊
func parseOPFSpine(opfContent []byte) ([]SpineItem, error) {
	type ItemRef struct {
		IDRef  string `xml:"idref,attr"`
		Linear string `xml:"linear,attr"`
	}
	type Spine struct {
		ItemRefs []ItemRef `xml:"itemref"`
	}
	type Package struct {
		Spine Spine `xml:"spine"`
	}

	var pkg Package
	if err := xml.Unmarshal(opfContent, &pkg); err != nil {
		return nil, err
	}

	var items []SpineItem
	for _, item := range pkg.Spine.ItemRefs {
		items = append(items, SpineItem{
			IDRef:  item.IDRef,
			Linear: item.Linear != "no",
		})
	}

	return items, nil
}

// parseNavToc 解析 nav.xhtml 目录
func parseNavToc(content []byte) []TocEntry {
	entries, err := parseNavTocXML(content)
	if err == nil && len(entries) > 0 {
		return entries
	}
	return parseNavTocFallback(content)
}

// parseNCXToc 解析 toc.ncx 目录
func parseNCXToc(content []byte) []TocEntry {
	entries, err := parseNCXTocXML(content)
	if err == nil && len(entries) > 0 {
		return entries
	}
	return parseNCXTocFallback(content)
}

func parseNavTocXML(content []byte) ([]TocEntry, error) {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	var firstNavEntries []TocEntry

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "nav" {
			continue
		}

		entries, parseErr := parseNavElement(decoder, start)
		if parseErr != nil {
			continue
		}
		if len(entries) == 0 {
			continue
		}

		if isTOCNavElement(start) {
			return entries, nil
		}
		if len(firstNavEntries) == 0 {
			firstNavEntries = entries
		}
	}

	if len(firstNavEntries) > 0 {
		return firstNavEntries, nil
	}
	return nil, nil
}

func parseNavElement(decoder *xml.Decoder, navStart xml.StartElement) ([]TocEntry, error) {
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}

		switch current := token.(type) {
		case xml.StartElement:
			if current.Name.Local == "ol" {
				return parseNavOrderedList(decoder, current)
			}
			if err := decoder.Skip(); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if current.Name.Local == navStart.Name.Local {
				return nil, nil
			}
		}
	}
}

func parseNavOrderedList(decoder *xml.Decoder, listStart xml.StartElement) ([]TocEntry, error) {
	entries := make([]TocEntry, 0)
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return entries, nil
		}
		if err != nil {
			return entries, err
		}

		switch current := token.(type) {
		case xml.StartElement:
			if current.Name.Local == "li" {
				entry, ok, parseErr := parseNavListItem(decoder, current)
				if parseErr != nil {
					return entries, parseErr
				}
				if ok {
					entries = append(entries, entry)
				}
				continue
			}
			if err := decoder.Skip(); err != nil {
				return entries, err
			}
		case xml.EndElement:
			if current.Name.Local == listStart.Name.Local {
				return entries, nil
			}
		}
	}
}

func parseNavListItem(decoder *xml.Decoder, itemStart xml.StartElement) (TocEntry, bool, error) {
	entry := TocEntry{}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			finalEntry, ok := finalizeNavListItem(entry)
			return finalEntry, ok, nil
		}
		if err != nil {
			return TocEntry{}, false, err
		}

		switch current := token.(type) {
		case xml.StartElement:
			nextEntry, parseErr := parseNavListItemStartElement(decoder, current, entry)
			if parseErr != nil {
				return TocEntry{}, false, parseErr
			}
			entry = nextEntry
		case xml.EndElement:
			if current.Name.Local == itemStart.Name.Local {
				finalEntry, ok := finalizeNavListItem(entry)
				return finalEntry, ok, nil
			}
		}
	}
}

func parseNavListItemStartElement(decoder *xml.Decoder, start xml.StartElement, entry TocEntry) (TocEntry, error) {
	switch start.Name.Local {
	case "a":
		label, href, err := parseAnchorElement(decoder, start)
		if err != nil {
			return TocEntry{}, err
		}
		if entry.Label == "" && label != "" {
			entry.Label = label
		}
		if href != "" {
			entry.Href = href
		}
	case "span":
		label, err := readElementText(decoder, start)
		if err != nil {
			return TocEntry{}, err
		}
		if entry.Label == "" && label != "" {
			entry.Label = label
		}
	case "ol":
		children, err := parseNavOrderedList(decoder, start)
		if err != nil {
			return TocEntry{}, err
		}
		entry.Children = children
	default:
		if err := decoder.Skip(); err != nil {
			return TocEntry{}, err
		}
	}
	return entry, nil
}

func finalizeNavListItem(entry TocEntry) (TocEntry, bool) {
	entry.Label = strings.TrimSpace(entry.Label)
	entry.Href = strings.TrimSpace(entry.Href)
	if entry.Label == "" {
		entry.Label = entry.Href
	}
	ok := entry.Label != "" || entry.Href != "" || len(entry.Children) > 0
	return entry, ok
}

func parseAnchorElement(decoder *xml.Decoder, anchorStart xml.StartElement) (string, string, error) {
	href := ""
	for _, attr := range anchorStart.Attr {
		if attr.Name.Local == "href" {
			href = strings.TrimSpace(attr.Value)
			break
		}
	}
	label, err := readElementText(decoder, anchorStart)
	return label, href, err
}

func readElementText(decoder *xml.Decoder, start xml.StartElement) (string, error) {
	depth := 1
	var builder strings.Builder

	for depth > 0 {
		token, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			return "", err
		}

		switch current := token.(type) {
		case xml.StartElement:
			depth++
			if current.Name.Local == "br" {
				builder.WriteByte(' ')
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			builder.Write(current)
		}
	}

	return strings.Join(strings.Fields(builder.String()), " "), nil
}

func isTOCNavElement(start xml.StartElement) bool {
	for _, attr := range start.Attr {
		if attr.Name.Local == "type" || attr.Name.Local == "role" {
			value := strings.ToLower(strings.TrimSpace(attr.Value))
			if strings.Contains(value, "toc") || strings.Contains(value, "doc-toc") {
				return true
			}
		}
	}
	return false
}

func parseNCXTocXML(content []byte) ([]TocEntry, error) {
	type ncx struct {
		NavMap struct {
			Points []ncxNavPoint `xml:"navPoint"`
		} `xml:"navMap"`
	}

	var parsed ncx
	if err := xml.Unmarshal(content, &parsed); err != nil {
		return nil, err
	}
	return toNCXTocEntries(parsed.NavMap.Points), nil
}

func toNCXTocEntries(points []ncxNavPoint) []TocEntry {
	entries := make([]TocEntry, 0, len(points))
	for _, point := range points {
		entry := TocEntry{
			Label: strings.TrimSpace(point.NavLabel.Text),
			Href:  strings.TrimSpace(point.Content.Src),
		}
		entry.Children = toNCXTocEntries(point.Children)
		if entry.Label == "" {
			entry.Label = entry.Href
		}
		if entry.Label == "" && entry.Href == "" && len(entry.Children) == 0 {
			continue
		}
		entries = append(entries, entry)
	}
	return entries
}

func parseNavTocFallback(content []byte) []TocEntry {
	// Fallback for non well-formed nav documents.
	var entries []TocEntry
	text := string(content)
	if idx := strings.Index(text, `<nav`); idx != -1 {
		navEnd := strings.Index(text[idx:], `</nav>`)
		if navEnd == -1 {
			navEnd = len(text) - idx
		}
		navText := text[idx : idx+navEnd]
		for {
			aStart := strings.Index(navText, `<a`)
			if aStart == -1 {
				break
			}
			aEnd := strings.Index(navText[aStart:], `</a>`)
			if aEnd == -1 {
				break
			}

			aTag := navText[aStart : aStart+aEnd+4]
			href := extractFirstAttributeValue(aTag, "href")
			if href == "" {
				navText = navText[aStart+aEnd+4:]
				continue
			}

			textStart := strings.Index(aTag, `>`)
			textEnd := strings.Index(aTag, `</a>`)
			if textStart != -1 && textEnd != -1 {
				label := strings.TrimSpace(aTag[textStart+1 : textEnd])
				if label == "" {
					label = href
				}
				entries = append(entries, TocEntry{
					Label: label,
					Href:  href,
				})
			}
			navText = navText[aStart+aEnd+4:]
		}
	}
	return entries
}

func parseNCXTocFallback(content []byte) []TocEntry {
	text := string(content)
	var entries []TocEntry

	for {
		labelStart := strings.Index(strings.ToLower(text), "<text>")
		if labelStart == -1 {
			break
		}
		labelEnd := strings.Index(strings.ToLower(text[labelStart:]), "</text>")
		if labelEnd == -1 {
			break
		}

		srcStart := strings.Index(strings.ToLower(text[labelStart:]), `src="`)
		if srcStart == -1 {
			srcStart = strings.Index(strings.ToLower(text[labelStart:]), `src='`)
			if srcStart == -1 {
				text = text[labelStart+labelEnd+7:]
				continue
			}
			srcValue := text[labelStart+srcStart+5:]
			srcEnd := strings.Index(srcValue, `'`)
			if srcEnd != -1 {
				label := strings.TrimSpace(text[labelStart+6 : labelStart+labelEnd])
				src := strings.TrimSpace(srcValue[:srcEnd])
				if label == "" {
					label = src
				}
				entries = append(entries, TocEntry{Label: label, Href: src})
			}
			text = text[labelStart+labelEnd+7:]
			continue
		}

		srcValue := text[labelStart+srcStart+5:]
		srcEnd := strings.Index(srcValue, `"`)
		if srcEnd != -1 {
			label := strings.TrimSpace(text[labelStart+6 : labelStart+labelEnd])
			src := strings.TrimSpace(srcValue[:srcEnd])
			if label == "" {
				label = src
			}
			entries = append(entries, TocEntry{Label: label, Href: src})
		}
		text = text[labelStart+labelEnd+7:]
	}

	return entries
}

func extractFirstAttributeValue(tag, attrName string) string {
	lowerTag := strings.ToLower(tag)
	lowerAttr := strings.ToLower(strings.TrimSpace(attrName))
	if lowerAttr == "" {
		return ""
	}

	patterns := []string{
		lowerAttr + `="`,
		lowerAttr + `='`,
	}

	for _, pattern := range patterns {
		start := strings.Index(lowerTag, pattern)
		if start == -1 {
			continue
		}
		valueStart := start + len(pattern)
		quote := pattern[len(pattern)-1]
		end := strings.IndexByte(tag[valueStart:], quote)
		if end == -1 {
			continue
		}
		return strings.TrimSpace(tag[valueStart : valueStart+end])
	}

	return ""
}
