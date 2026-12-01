package media

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"path"
	"sort"
	"strings"
	"unicode"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
)

const epubMaxPageImageReferences = 1024

var errEpubNotImagePage = errors.New("EPUB page cannot be reduced to one image")

func indexEpubEntries(ctx context.Context, files []*zip.File) (map[string]*zip.File, error) {
	aliases := make(map[string]*zip.File, len(files))
	blocked := make(map[string]bool)
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if file == nil || file.FileInfo().IsDir() {
			continue
		}
		recordEpubEntryAliases(aliases, blocked, file)
	}
	entries := make(map[string]*zip.File, len(files))
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if file == nil || file.FileInfo().IsDir() {
			continue
		}
		name := archive.DecodeName(file)
		if name != "" && canonicalEpubEntryPath(name) == name && !blocked[name] {
			entries[name] = file
		}
	}
	return entries, nil
}

func recordEpubEntryAliases(aliases map[string]*zip.File, blocked map[string]bool, file *zip.File) {
	for _, name := range []string{archive.DecodeName(file), file.Name} {
		canonical := canonicalEpubEntryPath(name)
		if canonical == "" {
			continue
		}
		if name != canonical || (aliases[canonical] != nil && aliases[canonical] != file) {
			blocked[canonical] = true
		}
		aliases[canonical] = file
	}
}

func canonicalEpubEntryPath(name string) string {
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\x00\\") {
		return ""
	}
	canonical := path.Clean(name)
	if canonical == "." || canonical == ".." || strings.HasPrefix(canonical, "../") {
		return ""
	}
	return canonical
}

func buildEpubFilesAndPages(ctx context.Context, pkg *archive.EpubPackage, entries map[string]*zip.File, threshold int, packageErr error) ([]model.MediaFile, []model.MediaPage, bool, string, error) {
	if pkg != nil {
		return buildEpubFilesAndPagesFromManifest(ctx, pkg.Manifest, pkg.Spine, entries, threshold)
	}
	// A broken declared package must not turn its cover into a reading sequence.
	allowImages := entries["META-INF/container.xml"] == nil
	for name := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, false, "", err
		}
		if strings.HasSuffix(strings.ToLower(name), ".opf") {
			allowImages = false
		}
	}
	files, pageFiles, err := buildEpubFallbackFiles(ctx, entries)
	if err != nil {
		return nil, nil, false, "", err
	}
	comment := ""
	var pages []model.MediaPage
	if allowImages {
		pages, comment, err = classifyEpubPages(ctx, files, pageFiles, entries, threshold, true)
	} else if packageErr != nil {
		comment = "EPUB package could not be parsed"
	}
	return files, pages, len(pageFiles) > 0 || len(pages) > 0, comment, err
}

func buildEpubFilesAndPagesFromManifest(ctx context.Context, items []archive.ManifestItem, spine []archive.SpineItem, entries map[string]*zip.File, threshold int) ([]model.MediaFile, []model.MediaPage, bool, string, error) {
	manifest, err := readEpubManifestResources(ctx, items, entries)
	if err != nil {
		return nil, nil, false, "", err
	}
	pageFiles, spineIDs, err := manifest.spinePages(ctx, spine)
	if err != nil {
		return nil, nil, false, "", err
	}
	if len(spine) == 0 {
		pageFiles = epubHTMLPageFiles(manifest.resources)
	}
	files := appendEpubAssets(pageFiles, manifest.resources, items, spineIDs, len(spine) == 0)
	comment := ""
	var pages []model.MediaPage
	if manifest.validComic {
		pages, comment, err = classifyEpubPages(ctx, files, pageFiles, entries, threshold, len(spine) == 0)
	} else {
		comment = "EPUB contains missing, invalid or ambiguous resources"
	}
	return files, pages, len(pageFiles) > 0 || len(pages) > 0, comment, err
}

type epubManifestResources struct {
	byID         map[string]int
	ambiguousIDs map[string]bool
	resources    []model.MediaFile
	validComic   bool
}

func readEpubManifestResources(ctx context.Context, items []archive.ManifestItem, entries map[string]*zip.File) (*epubManifestResources, error) {
	manifest := &epubManifestResources{byID: make(map[string]int, len(items)), ambiguousIDs: make(map[string]bool), resources: make([]model.MediaFile, len(items)), validComic: true}
	byName := make(map[string]string, len(items))
	for i, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, exists := manifest.byID[item.ID]; exists || item.ID == "" {
			manifest.ambiguousIDs[item.ID] = true
			manifest.validComic = false
		}
		manifest.byID[item.ID] = i
		entry := entries[item.Href]
		if item.Href == "" || entry == nil {
			manifest.validComic = false
			continue
		}
		mediaType := strings.ToLower(strings.TrimSpace(item.MediaType))
		if mediaType == "" {
			mediaType = string(model.MediaTypeFromExtension(item.Href))
		}
		if previous, exists := byName[item.Href]; exists && previous != mediaType {
			manifest.validComic = false
		}
		byName[item.Href] = mediaType
		manifest.resources[i] = model.MediaFile{FileName: archive.DecodeName(entry), MediaType: mediaType, FileSize: lookupEntrySize(entries, item.Href), SubType: model.MediaFileSubTypeEpubAsset}
	}
	return manifest, nil
}

func (m *epubManifestResources) spinePages(ctx context.Context, spine []archive.SpineItem) ([]model.MediaFile, map[string]bool, error) {
	pageFiles := make([]model.MediaFile, 0, len(spine))
	spineIDs := make(map[string]bool, len(spine))
	for _, ref := range spine {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		spineIDs[ref.IDRef] = true
		i, exists := m.byID[ref.IDRef]
		if !exists || ref.IDRef == "" || m.ambiguousIDs[ref.IDRef] || m.resources[i].FileName == "" {
			m.validComic = false
			continue
		}
		resource := m.resources[i]
		resource.SubType = model.MediaFileSubTypeEpubPage
		pageFiles = append(pageFiles, resource)
	}
	return pageFiles, spineIDs, nil
}

func epubHTMLPageFiles(resources []model.MediaFile) []model.MediaFile {
	var pages []model.MediaFile
	for _, resource := range resources {
		if resource.FileName != "" && isHTMLLikeMediaType(resource.MediaType, resource.FileName) {
			resource.SubType = model.MediaFileSubTypeEpubPage
			pages = append(pages, resource)
		}
	}
	return pages
}

func appendEpubAssets(pageFiles, resources []model.MediaFile, items []archive.ManifestItem, spineIDs map[string]bool, emptySpine bool) []model.MediaFile {
	files := make([]model.MediaFile, 0, len(resources)+len(pageFiles))
	files = append(files, pageFiles...)
	for i, resource := range resources {
		if resource.FileName == "" || spineIDs[items[i].ID] || (emptySpine && isHTMLLikeMediaType(resource.MediaType, resource.FileName)) {
			continue
		}
		files = append(files, resource)
	}
	return files
}

func buildEpubFallbackFiles(ctx context.Context, entries map[string]*zip.File) ([]model.MediaFile, []model.MediaFile, error) {
	names := make([]string, 0, len(entries))
	for name := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		names = append(names, name)
	}
	sort.Strings(names)
	pages := make([]model.MediaFile, 0)
	assets := make([]model.MediaFile, 0, len(names))
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		file := model.MediaFile{FileName: name, MediaType: string(model.MediaTypeFromExtension(name)), FileSize: int64(entries[name].UncompressedSize64), SubType: model.MediaFileSubTypeEpubAsset}
		if isHTMLLikeMediaType(file.MediaType, name) {
			file.SubType = model.MediaFileSubTypeEpubPage
			pages = append(pages, file)
		} else {
			assets = append(assets, file)
		}
	}
	return append(append([]model.MediaFile(nil), pages...), assets...), pages, nil
}

func classifyEpubPages(ctx context.Context, files, pageFiles []model.MediaFile, entries map[string]*zip.File, threshold int, allowImageFallback bool) ([]model.MediaPage, string, error) {
	images := make(map[string]model.MediaFile, len(files))
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		if isImageLikeMediaType(file.MediaType, file.FileName) {
			images[file.FileName] = file
		}
	}
	if len(pageFiles) == 0 {
		if !allowImageFallback {
			return nil, "", nil
		}
		pageFiles = epubFallbackImages(files)
	}
	pages := make([]model.MediaPage, 0, len(pageFiles))
	for _, file := range pageFiles {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		image, err := resolveEpubImagePage(ctx, file, images, entries, threshold)
		if err != nil {
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			return nil, epubImageInspectionComment(err), nil
		}
		pages = append(pages, model.MediaPage{FileName: image.FileName, MediaType: image.MediaType, FileSize: image.FileSize})
	}
	return pages, "", nil
}

func epubFallbackImages(files []model.MediaFile) []model.MediaFile {
	var images []model.MediaFile
	for _, file := range files {
		if isImageLikeMediaType(file.MediaType, file.FileName) {
			images = append(images, file)
		} else if !epubAncillaryFile(file) {
			return nil
		}
	}
	return images
}

func epubAncillaryFile(file model.MediaFile) bool {
	if file.FileName == "mimetype" || file.FileName == "META-INF/container.xml" || strings.HasPrefix(file.MediaType, "font/") {
		return true
	}
	switch file.MediaType {
	case "text/css", "application/x-dtbncx+xml", "application/vnd.ms-opentype", "application/font-sfnt", "application/font-woff":
		return true
	}
	switch strings.ToLower(path.Ext(file.FileName)) {
	case ".opf", ".ncx", ".css", ".ttf", ".otf", ".woff", ".woff2":
		return true
	}
	return false
}

func epubImageInspectionComment(err error) string {
	if errors.Is(err, errEpubNotImagePage) {
		return ""
	}
	if errors.Is(err, archive.ErrEpubXMLLimit) {
		return "EPUB image page inspection exceeded document limits"
	}
	return "EPUB image page contains invalid XML or image references"
}

func resolveEpubImagePage(ctx context.Context, file model.MediaFile, images map[string]model.MediaFile, entries map[string]*zip.File, threshold int) (model.MediaFile, error) {
	if isImageLikeMediaType(file.MediaType, file.FileName) && file.MediaType != string(model.MediaTypeSVG) {
		return file, nil
	}
	standaloneSVG := file.MediaType == string(model.MediaTypeSVG)
	if !standaloneSVG && !isHTMLLikeMediaType(file.MediaType, file.FileName) {
		return model.MediaFile{}, errEpubNotImagePage
	}
	doc, err := inspectEpubImageDocument(ctx, entries[file.FileName], standaloneSVG, threshold)
	if err != nil {
		return model.MediaFile{}, err
	}
	if standaloneSVG && len(doc.references) == 0 {
		return file, nil
	}
	if standaloneSVG && doc.hasVectorContent {
		return model.MediaFile{}, errEpubNotImagePage
	}
	return resolveEpubDocumentImage(ctx, file, doc, images, entries, threshold)
}

func resolveEpubDocumentImage(ctx context.Context, file model.MediaFile, doc epubImageDocument, images map[string]model.MediaFile, entries map[string]*zip.File, threshold int) (model.MediaFile, error) {
	unique := make(map[string]bool)
	var image model.MediaFile
	for _, reference := range doc.references {
		name, err := archive.ResolveEpubReference(file.FileName, reference)
		if err != nil {
			return model.MediaFile{}, err
		}
		resource, exists := images[name]
		if !exists || entries[name] == nil {
			return model.MediaFile{}, errEpubNotImagePage
		}
		unique[name] = true
		image = resource
	}
	if len(unique) != 1 {
		return model.MediaFile{}, errEpubNotImagePage
	}
	if image.MediaType == string(model.MediaTypeSVG) {
		target, err := inspectEpubImageDocument(ctx, entries[image.FileName], true, threshold)
		if err != nil || len(target.references) != 0 {
			return model.MediaFile{}, errEpubNotImagePage
		}
	}
	return image, nil
}

type epubImageDocument struct {
	references       []string
	hasVectorContent bool
}

type epubDocumentInspector struct {
	document     epubImageDocument
	stack        []xml.Name
	standalone   bool
	threshold    int
	bodyDepth    int
	excluded     int
	bodySeen     bool
	text         epubVisibleText
	styleContent strings.Builder
}

func inspectEpubImageDocument(ctx context.Context, entry *zip.File, standaloneSVG bool, threshold int) (epubImageDocument, error) {
	inspector := epubDocumentInspector{standalone: standaloneSVG, threshold: threshold, stack: make([]xml.Name, 0, archive.EpubMaxXMLDepth)}
	err := archive.InspectEpubXML(ctx, entry, inspector.visit)
	if err == nil && !standaloneSVG && !inspector.bodySeen {
		err = errEpubNotImagePage
	}
	return inspector.document, err
}

func (p *epubDocumentInspector) visit(token xml.Token) error {
	switch current := token.(type) {
	case xml.StartElement:
		return p.start(current)
	case xml.EndElement:
		return p.end(current)
	case xml.CharData:
		return p.charData(current)
	case xml.ProcInst:
		if p.standalone && current.Target != "xml" {
			return errEpubNotImagePage
		}
	}
	return nil
}

func (p *epubDocumentInspector) end(end xml.EndElement) error {
	if p.standalone && end.Name.Local == "style" && epubCSSHasExternalReference(p.styleContent.String()) {
		return errEpubNotImagePage
	}
	if p.excluded == len(p.stack) {
		p.excluded = 0
	}
	if p.bodyDepth > 0 && p.excluded == 0 && epubTextBlock(end.Name.Local) {
		p.text.space()
	}
	if p.bodyDepth == len(p.stack) {
		p.bodyDepth = 0
	}
	p.stack = p.stack[:len(p.stack)-1]
	return nil
}

func (p *epubDocumentInspector) charData(data xml.CharData) error {
	if p.standalone && len(p.stack) > 0 && p.stack[len(p.stack)-1].Local == "style" {
		p.styleContent.Write(data)
	}
	if p.bodyDepth > 0 && p.excluded == 0 {
		p.text.add(string(data))
		if p.text.length > p.threshold {
			return errEpubNotImagePage
		}
	}
	return nil
}

func (p *epubDocumentInspector) start(start xml.StartElement) error {
	if err := p.validateElement(start); err != nil {
		return err
	}
	if p.standalone {
		if err := p.classifySVGElement(start.Name.Local); err != nil {
			return err
		}
	}
	if start.Name.Local == "img" || start.Name.Local == "image" {
		if err := p.addImageReference(start); err != nil {
			return err
		}
	}
	p.stack = append(p.stack, start.Name)
	return p.startText(start.Name.Local)
}

func (p *epubDocumentInspector) startText(local string) error {
	if local == "body" && !p.standalone {
		if p.bodySeen {
			return errEpubNotImagePage
		}
		p.bodySeen, p.bodyDepth = true, len(p.stack)
	}
	if p.excluded == 0 && (local == "head" || local == "script" || local == "style") {
		p.excluded = len(p.stack)
	}
	if p.bodyDepth > 0 && p.excluded == 0 && epubTextBlock(local) {
		p.text.space()
	}
	return nil
}

func (p *epubDocumentInspector) validateElement(start xml.StartElement) error {
	if len(p.stack) == 0 && !epubImageDocumentRoot(start.Name, p.standalone) {
		return errEpubNotImagePage
	}
	for _, attr := range start.Attr {
		if attr.Name.Local == "base" && attr.Name.Space == "http://www.w3.org/XML/1998/namespace" {
			return errEpubNotImagePage
		}
		if p.standalone && !epubSVGAttributeIsLocal(start.Name.Local, attr) {
			return errEpubNotImagePage
		}
	}
	switch start.Name.Local {
	case "base", "foreignObject", "object", "embed", "iframe", "picture", "source", "video", "audio", "canvas":
		return errEpubNotImagePage
	}
	return nil
}

func epubImageDocumentRoot(name xml.Name, standaloneSVG bool) bool {
	expected, namespace := "html", "http://www.w3.org/1999/xhtml"
	if standaloneSVG {
		expected, namespace = "svg", "http://www.w3.org/2000/svg"
	}
	return name.Local == expected && (name.Space == "" || name.Space == namespace)
}

func (p *epubDocumentInspector) classifySVGElement(local string) error {
	switch local {
	case "svg", "g", "image", "title", "desc", "metadata":
	case "script":
		return errEpubNotImagePage
	case "style":
		p.styleContent.Reset()
	default:
		p.document.hasVectorContent = true
	}
	return nil
}

func (p *epubDocumentInspector) addImageReference(start xml.StartElement) error {
	var reference string
	var err error
	if start.Name.Local == "img" {
		if p.standalone {
			return errEpubNotImagePage
		}
		reference, err = epubHTMLImageReference(start)
	} else {
		if len(p.stack) == 0 || (!p.standalone && p.stack[len(p.stack)-1].Local != "svg") {
			return errEpubNotImagePage
		}
		reference, err = epubSVGImageReference(start)
	}
	if err != nil {
		return err
	}
	p.document.references = append(p.document.references, reference)
	if len(p.document.references) > epubMaxPageImageReferences {
		return archive.ErrEpubXMLLimit
	}
	return nil
}

func epubHTMLImageReference(start xml.StartElement) (string, error) {
	if start.Name.Space != "" && start.Name.Space != "http://www.w3.org/1999/xhtml" {
		return "", errEpubNotImagePage
	}
	reference := ""
	for _, attr := range start.Attr {
		if attr.Name.Local == "srcset" && attr.Value != "" {
			return "", errEpubNotImagePage
		}
		if attr.Name.Local == "src" && attr.Name.Space == "" {
			reference = attr.Value
		}
	}
	if reference == "" {
		return "", errEpubNotImagePage
	}
	return reference, nil
}

func epubSVGImageReference(start xml.StartElement) (string, error) {
	if start.Name.Space != "" && start.Name.Space != "http://www.w3.org/2000/svg" {
		return "", errEpubNotImagePage
	}
	reference := ""
	found := false
	for _, attr := range start.Attr {
		if attr.Name.Local == "href" && (attr.Name.Space == "" || attr.Name.Space == "http://www.w3.org/1999/xlink") {
			if found && reference != attr.Value {
				return "", errEpubNotImagePage
			}
			reference, found = attr.Value, true
		}
	}
	if !found {
		return "", errEpubNotImagePage
	}
	return reference, nil
}

func epubSVGAttributeIsLocal(element string, attr xml.Attr) bool {
	if attr.Name.Local == "href" && element != "image" && !strings.HasPrefix(strings.TrimSpace(attr.Value), "#") {
		return false
	}
	return !epubCSSHasExternalReference(attr.Value)
}

func epubCSSHasExternalReference(value string) bool {
	value = strings.ToLower(value)
	if strings.Contains(value, "@import") || strings.Contains(value, "\\") {
		return true
	}
	for {
		i := strings.Index(value, "url(")
		if i < 0 {
			return false
		}
		value = value[i+4:]
		end := strings.Index(value, ")")
		if end < 0 || !strings.HasPrefix(strings.Trim(strings.TrimSpace(value[:end]), "\"'"), "#") {
			return true
		}
		value = value[end+1:]
	}
}

type epubVisibleText struct {
	length       int
	pendingSpace bool
}

func (t *epubVisibleText) space() {
	if t.length > 0 {
		t.pendingSpace = true
	}
}

func (t *epubVisibleText) add(value string) {
	for _, r := range value {
		if unicode.IsSpace(r) {
			t.space()
			continue
		}
		if t.pendingSpace {
			t.length++
			t.pendingSpace = false
		}
		t.length++
		if r > 0xffff {
			t.length++
		}
	}
}

func epubTextBlock(name string) bool {
	switch name {
	case "address", "article", "aside", "blockquote", "br", "caption", "dd", "div", "dl", "dt", "fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hr", "li", "main", "nav", "ol", "p", "pre", "section", "table", "td", "th", "tr", "ul":
		return true
	}
	return false
}
