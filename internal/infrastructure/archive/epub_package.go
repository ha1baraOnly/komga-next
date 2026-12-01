package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"sort"
	"strings"
)

const (
	EpubMaxXMLBytes   = 4 << 20
	EpubMaxXMLDepth   = 128
	EpubMaxReferences = 16384
)

var (
	ErrEpubXMLLimit         = errors.New("EPUB XML limit exceeded")
	ErrEpubInvalidReference = errors.New("invalid EPUB archive reference")
)

// EpubPackage is read from the same open archive as its page documents.
type EpubPackage struct {
	OPFPath  string
	Manifest []ManifestItem
	Spine    []SpineItem
	NavPaths []string
	NCXPaths []string
	// FixedLayout 对应上游 isFixedLayout：OPF metadata 中
	// <meta property="rendition:layout">pre-paginated</meta> 或
	// <meta name="fixed-layout" content="true"> 任一成立即为 fixed-layout。
	FixedLayout bool
}

// ResolveEpubReference resolves a URI against a decoded archive filename.
// url.Parse decodes the path once and separates literal query/fragment delimiters.
func ResolveEpubReference(referringFile, reference string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(reference))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" {
		return "", ErrEpubInvalidReference
	}
	if u.Path == "" || strings.HasPrefix(u.Path, "/") || strings.ContainsAny(u.Path, "\x00\\") {
		return "", ErrEpubInvalidReference
	}
	if strings.HasPrefix(referringFile, "/") || strings.ContainsAny(referringFile, "\x00\\") {
		return "", ErrEpubInvalidReference
	}
	resolved := path.Clean(path.Join(path.Dir(referringFile), u.Path))
	if resolved == "." || resolved == ".." || strings.HasPrefix(resolved, "../") {
		return "", ErrEpubInvalidReference
	}
	return resolved, nil
}

// InspectEpubXML streams one bounded document and closes its ZIP stream promptly.
func InspectEpubXML(ctx context.Context, entry *zip.File, visit func(xml.Token) error) error {
	return inspectEpubXML(ctx, entry, nil, visit)
}

func inspectEpubXML(ctx context.Context, entry *zip.File, copyTo io.Writer, visit func(xml.Token) error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if entry == nil {
		return errors.New("missing EPUB XML entry")
	}
	if entry.UncompressedSize64 > EpubMaxXMLBytes {
		return ErrEpubXMLLimit
	}
	stream, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stream.Close()) }()
	limited := &io.LimitedReader{R: epubContextReader{ctx: ctx, reader: stream}, N: EpubMaxXMLBytes + 1}
	var source io.Reader = limited
	if copyTo != nil {
		source = io.TeeReader(source, copyTo)
	}
	decoder := xml.NewDecoder(source)
	decoder.Entity = map[string]string{"nbsp": "\u00a0"}
	return scanEpubXML(ctx, decoder, limited, visit)
}

func scanEpubXML(ctx context.Context, decoder *xml.Decoder, limited *io.LimitedReader, visit func(xml.Token) error) error {
	var bounds epubXMLBounds
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		token, tokenErr := decoder.Token()
		if limited.N == 0 {
			return ErrEpubXMLLimit
		}
		if tokenErr == io.EOF {
			if bounds.roots != 1 || bounds.depth != 0 {
				return errors.New("invalid EPUB XML document root")
			}
			return ctx.Err()
		}
		if tokenErr != nil {
			return tokenErr
		}
		if err := bounds.accept(token); err != nil {
			return err
		}
		if visit != nil {
			if err := visit(token); err != nil {
				return err
			}
		}
	}
}

type epubXMLBounds struct {
	depth, roots, references int
}

func (b *epubXMLBounds) accept(token xml.Token) error {
	switch current := token.(type) {
	case xml.StartElement:
		if b.depth == 0 {
			b.roots++
		}
		b.depth++
		if b.depth > EpubMaxXMLDepth || b.roots > 1 {
			return ErrEpubXMLLimit
		}
		for _, attr := range current.Attr {
			if epubReferenceAttribute(attr.Name.Local) {
				b.references++
			}
		}
		if b.references > EpubMaxReferences {
			return ErrEpubXMLLimit
		}
	case xml.EndElement:
		b.depth--
	case xml.CharData:
		if b.depth == 0 && len(bytes.TrimSpace(current)) > 0 {
			return errors.New("text outside EPUB XML root")
		}
	}
	return nil
}

func epubReferenceAttribute(name string) bool {
	switch name {
	case "href", "src", "idref", "full-path":
		return true
	}
	return false
}

type epubContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r epubContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.reader.Read(p)
	if contextErr := r.ctx.Err(); contextErr != nil {
		return n, contextErr
	}
	return n, err
}

func epubAttribute(start xml.StartElement, name string) string {
	for _, attr := range start.Attr {
		if attr.Name.Space == "" && attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

func hasEpubXMLBase(start xml.StartElement) bool {
	for _, attr := range start.Attr {
		if attr.Name.Local == "base" && attr.Name.Space == "http://www.w3.org/XML/1998/namespace" {
			return true
		}
	}
	return false
}

// ReadEpubPackage loads container and OPF exactly once from existing entries.
func ReadEpubPackage(ctx context.Context, entries map[string]*zip.File) (*EpubPackage, error) {
	opfPath, err := readEpubOPFPath(ctx, entries["META-INF/container.xml"])
	if err != nil {
		return nil, fmt.Errorf("read EPUB container: %w", err)
	}
	parser := epubPackageParser{pkg: &EpubPackage{OPFPath: opfPath}, stack: make([]string, 0, EpubMaxXMLDepth)}
	if err := InspectEpubXML(ctx, entries[opfPath], parser.visit); err != nil {
		return nil, fmt.Errorf("read EPUB package: %w", err)
	}
	for _, item := range parser.pkg.Manifest {
		if parser.tocID != "" && item.ID == parser.tocID {
			parser.pkg.NCXPaths = append([]string{item.Href}, parser.pkg.NCXPaths...)
			break
		}
	}
	return parser.pkg, nil
}

func readEpubOPFPath(ctx context.Context, entry *zip.File) (string, error) {
	opfReference := ""
	stack := make([]string, 0, EpubMaxXMLDepth)
	err := InspectEpubXML(ctx, entry, func(token xml.Token) error {
		switch current := token.(type) {
		case xml.StartElement:
			if hasEpubXMLBase(current) {
				return ErrEpubInvalidReference
			}
			stack = append(stack, current.Name.Local)
			if len(stack) == 1 && current.Name.Local != "container" {
				return errors.New("invalid EPUB container root")
			}
			if len(stack) == 3 && stack[1] == "rootfiles" && current.Name.Local == "rootfile" && opfReference == "" {
				opfReference = epubAttribute(current, "full-path")
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return ResolveEpubReference("container.xml", opfReference)
}

type epubPackageParser struct {
	pkg   *EpubPackage
	stack []string
	tocID string
	// captureRenditionLayout 标记当前位于 <meta property="rendition:layout"> 内，
	// 需要捕获其文本内容判断是否为 pre-paginated
	captureRenditionLayout bool
	renditionLayoutText    strings.Builder
}

func (p *epubPackageParser) visit(token xml.Token) error {
	switch current := token.(type) {
	case xml.StartElement:
		return p.start(current)
	case xml.CharData:
		if p.captureRenditionLayout {
			p.renditionLayoutText.Write([]byte(current))
		}
	case xml.EndElement:
		if p.captureRenditionLayout && len(p.stack) > 0 && p.stack[len(p.stack)-1] == "meta" {
			if strings.TrimSpace(p.renditionLayoutText.String()) == "pre-paginated" {
				p.pkg.FixedLayout = true
			}
			p.captureRenditionLayout = false
			p.renditionLayoutText.Reset()
		}
		p.stack = p.stack[:len(p.stack)-1]
	}
	return nil
}

func (p *epubPackageParser) start(start xml.StartElement) error {
	if hasEpubXMLBase(start) {
		return ErrEpubInvalidReference
	}
	p.stack = append(p.stack, start.Name.Local)
	if len(p.stack) == 1 && start.Name.Local != "package" {
		return errors.New("invalid EPUB package root")
	}
	if len(p.stack) == 2 && start.Name.Local == "spine" {
		p.tocID = epubAttribute(start, "toc")
	}
	if len(p.stack) != 3 {
		return nil
	}
	if p.stack[1] == "manifest" && start.Name.Local == "item" {
		p.addManifestItem(start)
	}
	if p.stack[1] == "spine" && start.Name.Local == "itemref" {
		p.pkg.Spine = append(p.pkg.Spine, SpineItem{IDRef: epubAttribute(start, "idref"), Linear: epubAttribute(start, "linear") != "no"})
	}
	if p.stack[1] == "metadata" && start.Name.Local == "meta" {
		// 形式一：<meta name="fixed-layout" content="true">（attribute 即可判定）
		if epubAttribute(start, "name") == "fixed-layout" && epubAttribute(start, "content") == "true" {
			p.pkg.FixedLayout = true
		}
		// 形式二：<meta property="rendition:layout">pre-paginated</meta>（需捕获文本）
		if epubAttribute(start, "property") == "rendition:layout" {
			p.captureRenditionLayout = true
			p.renditionLayoutText.Reset()
		}
	}
	if len(p.pkg.Manifest)+len(p.pkg.Spine) > EpubMaxReferences {
		return ErrEpubXMLLimit
	}
	return nil
}

func (p *epubPackageParser) addManifestItem(start xml.StartElement) {
	href, _ := ResolveEpubReference(p.pkg.OPFPath, epubAttribute(start, "href"))
	item := ManifestItem{ID: epubAttribute(start, "id"), Href: href, MediaType: epubAttribute(start, "media-type")}
	p.pkg.Manifest = append(p.pkg.Manifest, item)
	if hasPropertyToken(epubAttribute(start, "properties"), "nav") || isLikelyNavDocument(href, item.MediaType) {
		p.pkg.NavPaths = append(p.pkg.NavPaths, href)
	}
	if item.MediaType == "application/x-dtbncx+xml" || strings.HasSuffix(href, ".ncx") {
		p.pkg.NCXPaths = append(p.pkg.NCXPaths, href)
	}
}

// ReadEpubToc retains the existing TOC representation with bounded, same-generation reads.
func ReadEpubToc(ctx context.Context, pkg *EpubPackage, entries map[string]*zip.File) ([]TocEntry, error) {
	var navPaths, ncxPaths []string
	if pkg != nil {
		navPaths = append(navPaths, pkg.NavPaths...)
		ncxPaths = append(ncxPaths, pkg.NCXPaths...)
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	navPaths = append(navPaths, findFilesBySuffix(names, "nav.xhtml", "nav.html")...)
	ncxPaths = append(ncxPaths, findFilesBySuffix(names, ".ncx")...)
	for kind, candidates := range [][]string{navPaths, ncxPaths} {
		seen := make(map[string]bool)
		for _, candidate := range candidates {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if candidate == "" || seen[candidate] {
				continue
			}
			seen[candidate] = true
			var content bytes.Buffer
			if err := inspectEpubXML(ctx, entries[candidate], &content, nil); err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				continue
			}
			var toc []TocEntry
			if kind == 0 {
				toc = parseNavToc(content.Bytes())
			} else {
				toc = parseNCXToc(content.Bytes())
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if len(toc) > 0 {
				return toc, nil
			}
		}
	}
	return nil, nil
}
