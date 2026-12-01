package sqlitepg

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

// PathMap rewrites a source path prefix (as stored by the original Komga, usually
// inside its container) to the prefix under which komga-next will see the same files.
type PathMap struct {
	Src string
	Dst string
}

// ParsePathMap parses a "<src_prefix>=<dst_prefix>" flag value. Both sides may be a
// plain path or a file:// URI, POSIX or Windows style (C:\Comics or C:/Comics).
func ParsePathMap(raw string) (PathMap, error) {
	idx := strings.Index(raw, "=")
	if idx <= 0 || idx == len(raw)-1 {
		return PathMap{}, fmt.Errorf("invalid path map %q: expected <src_prefix>=<dst_prefix>", raw)
	}
	src, err := canonicalSourcePath(raw[:idx])
	if err != nil {
		return PathMap{}, fmt.Errorf("invalid path map %q source: %w", raw, err)
	}
	dst, err := canonicalSourcePath(raw[idx+1:])
	if err != nil {
		return PathMap{}, fmt.Errorf("invalid path map %q destination: %w", raw, err)
	}
	return PathMap{Src: src, Dst: dst}, nil
}

var windowsDrivePath = regexp.MustCompile(`^[A-Za-z]:(/|$)`)

// canonicalSourcePath turns a raw file:// URI or plain path into its canonical
// forward-slash absolute form without consulting the host filesystem.
func canonicalSourcePath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("path is empty")
	}
	if hasScheme(raw) {
		return decodeFileURI(raw)
	}
	return cleanAbsolutePath(strings.ReplaceAll(raw, `\`, "/"))
}

func hasScheme(raw string) bool {
	if windowsDrivePath.MatchString(raw) {
		return false
	}
	i := strings.Index(raw, ":")
	if i <= 1 {
		return false
	}
	for _, r := range raw[:i] {
		if !isSchemeChar(r) {
			return false
		}
	}
	return true
}

func isSchemeChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '+' || r == '-' || r == '.'
}

// decodeFileURI converts a file: URI as written by Komga (java.nio Path.toUri) into a
// canonical absolute path in the source operating system's own syntax. It never
// touches the local filesystem and never depends on the OS running the migrator.
//
// Handled forms:
//
//	file:///data/comics/My%20Series        -> /data/comics/My Series
//	file:/data/comics/a%25b                -> /data/comics/a%b   (single decode)
//	file:///C:/Comics/%E6%BC%AB%E7%94%BB   -> C:/Comics/漫画
//	file://server/share/dir                -> //server/share/dir (UNC)
func decodeFileURI(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse file URI: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "file") {
		return "", fmt.Errorf("unsupported path scheme: %s", parsed.Scheme)
	}
	// url.Parse already percent-decoded Path exactly once. Decoding again would corrupt
	// literal '%' characters (for example "100%25" or "%2541").
	p := parsed.Path
	if p == "" && parsed.Opaque != "" {
		unescaped, unescapeErr := url.PathUnescape(parsed.Opaque)
		if unescapeErr != nil {
			return "", fmt.Errorf("decode file URI: %w", unescapeErr)
		}
		p = unescaped
	}
	p = strings.ReplaceAll(p, `\`, "/")
	if host := strings.TrimSpace(parsed.Host); host != "" && !strings.EqualFold(host, "localhost") {
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		p = "//" + host + p
	}
	return cleanAbsolutePath(p)
}

// cleanAbsolutePath validates and cleans a forward-slash path that is absolute in
// POSIX ("/x"), Windows drive ("C:/x", also "/C:/x" from file URIs) or UNC ("//h/s")
// syntax.
func cleanAbsolutePath(p string) (string, error) {
	if p == "" {
		return "", fmt.Errorf("path is empty")
	}
	// file:///C:/x yields "/C:/x".
	if len(p) >= 3 && p[0] == '/' && windowsDrivePath.MatchString(p[1:]) {
		p = p[1:]
	}
	switch {
	case windowsDrivePath.MatchString(p):
		drive := strings.ToUpper(p[:1])
		rest := path.Clean("/" + strings.TrimPrefix(p[2:], "/"))
		if rest == "/" {
			return drive + ":/", nil
		}
		return drive + ":" + rest, nil
	case strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///"):
		return "/" + path.Clean(p), nil
	case strings.HasPrefix(p, "/"):
		return path.Clean(p), nil
	default:
		return "", fmt.Errorf("path is not absolute")
	}
}

func isWindowsStylePath(p string) bool {
	return windowsDrivePath.MatchString(p)
}

// matchPrefix reports whether p lies at or below prefix on a path-segment boundary
// and returns the remainder (empty when p equals prefix, otherwise starting with "/").
// Windows drive paths compare case-insensitively, POSIX and UNC paths case-sensitively.
func matchPrefix(p, prefix string) (string, bool) {
	cmpP, cmpPrefix := p, prefix
	if isWindowsStylePath(prefix) && isWindowsStylePath(p) {
		cmpP, cmpPrefix = strings.ToLower(p), strings.ToLower(prefix)
	}
	if strings.HasSuffix(cmpPrefix, "/") {
		// Only root prefixes ("/" or "C:/") keep a trailing slash after cleaning.
		if cmpP == cmpPrefix {
			return "", true
		}
		if strings.HasPrefix(cmpP, cmpPrefix) {
			return p[len(cmpPrefix)-1:], true
		}
		return "", false
	}
	if !strings.HasPrefix(cmpP, cmpPrefix) {
		return "", false
	}
	rest := p[len(cmpPrefix):]
	if rest == "" || strings.HasPrefix(rest, "/") {
		return rest, true
	}
	return "", false
}

// applyPathMaps rewrites p with the longest matching source prefix. It reports
// whether any map matched.
func applyPathMaps(p string, maps []PathMap) (string, bool) {
	bestLen := -1
	var best PathMap
	var bestRest string
	for _, m := range maps {
		rest, ok := matchPrefix(p, m.Src)
		if !ok {
			continue
		}
		if len(m.Src) > bestLen {
			bestLen, best, bestRest = len(m.Src), m, rest
		}
	}
	if bestLen < 0 {
		return p, false
	}
	if bestRest == "" {
		return best.Dst, true
	}
	return strings.TrimSuffix(best.Dst, "/") + bestRest, true
}
