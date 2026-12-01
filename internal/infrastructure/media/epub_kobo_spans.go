package media

import (
	"archive/zip"
	"context"
	"io"
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
)

// extractNativeKoboSpanPositions detects native KEPUB content and records the
// source-byte progression of each span.koboSpan, matching Komga EpubExtractor.
func extractNativeKoboSpanPositions(ctx context.Context, files []model.MediaFile, entries map[string]*zip.File) (map[string][]koboSpanPosition, bool, error) {
	positions := make(map[string][]koboSpanPosition)
	isKepub := false
	for _, file := range files {
		if !strings.EqualFold(file.SubType, model.MediaFileSubTypeEpubPage) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		entry := findEpubZipEntry(entries, file.FileName)
		if entry == nil || file.FileSize <= 0 {
			continue
		}
		spans, err := parseNativeKoboSpans(ctx, entry, file.FileSize)
		if err != nil {
			if ctx.Err() != nil {
				return nil, false, ctx.Err()
			}
			// A malformed individual XHTML resource must not make the whole book unreadable.
			continue
		}
		if len(spans) > 0 {
			isKepub = true
			positions[file.FileName] = spans
		}
	}
	return positions, isKepub, nil
}

func findEpubZipEntry(entries map[string]*zip.File, fileName string) *zip.File {
	if entry := entries[fileName]; entry != nil {
		return entry
	}
	decoded, err := url.PathUnescape(fileName)
	if err == nil {
		if entry := entries[decoded]; entry != nil {
			return entry
		}
		if entry := entries[normalizeArchivePath(decoded)]; entry != nil {
			return entry
		}
	}
	for _, entry := range entries {
		if archive.DecodeName(entry) == fileName {
			return entry
		}
	}
	return nil
}

func parseNativeKoboSpans(ctx context.Context, entry *zip.File, fileSize int64) ([]koboSpanPosition, error) {
	if entry == nil || fileSize <= 0 {
		return nil, nil
	}
	reader, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	tokenizer := html.NewTokenizer(koboContextReader{ctx: ctx, reader: reader})
	spans := make([]koboSpanPosition, 0)
	var sourceOffset int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tokenType := tokenizer.Next()
		if tokenType == html.ErrorToken {
			if err := tokenizer.Err(); err != nil && err != io.EOF {
				return nil, err
			}
			return spans, nil
		}
		sourceOffset += int64(len(tokenizer.Raw()))
		if tokenType != html.StartTagToken && tokenType != html.SelfClosingTagToken {
			continue
		}
		if span, ok := parseNativeKoboSpanToken(tokenizer, sourceOffset, fileSize); ok {
			spans = append(spans, span)
		}
	}
}

func parseNativeKoboSpanToken(tokenizer *html.Tokenizer, sourceOffset, fileSize int64) (koboSpanPosition, bool) {
	tagName, hasAttr := tokenizer.TagName()
	if !strings.EqualFold(string(tagName), "span") {
		return koboSpanPosition{}, false
	}
	classValue, id := "", ""
	for hasAttr {
		key, value, more := tokenizer.TagAttr()
		switch strings.ToLower(string(key)) {
		case "class":
			classValue = string(value)
		case "id":
			id = string(value)
		}
		hasAttr = more
	}
	if id == "" || !hasClassToken(classValue, "koboSpan") {
		return koboSpanPosition{}, false
	}
	progression := float64(sourceOffset) / float64(fileSize)
	if progression < 0 {
		progression = 0
	}
	if progression > 1 {
		progression = 1
	}
	return koboSpanPosition{ID: id, Progression: progression}, true
}

func hasClassToken(classes, expected string) bool {
	for _, className := range strings.Fields(classes) {
		if className == expected {
			return true
		}
	}
	return false
}

type koboContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r koboContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
