package service

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata"
	"github.com/ha1baraOnly/komga-next/pkg/validation"
)

// BookMetadataLifecycle 书籍元数据生命周期服务
type BookMetadataLifecycle struct {
	bookRepo         repository.BookRepository
	mediaRepo        repository.MediaRepository
	bookMetadataRepo repository.BookMetadataRepository
	libraryRepo      repository.LibraryRepository
	readListAdder    bookMetadataReadListAdder
	barcodeProvider  bookBarcodeISBNProvider
	metadataApplier  *MetadataApplier
	eventBus         *events.EventBus
}

type bookMetadataProvider struct {
	name             string
	capabilities     []string
	bookEnabled      func(*model.Library) bool
	readListsEnabled func(*model.Library) bool
	supportsMedia    func(string) bool
	readPatch        func(ctx context.Context, book *model.Book, media *model.Media) *BookMetadataPatch
}

type bookMetadataProviderPatch struct {
	patch          *BookMetadataPatch
	applyBook      bool
	applyReadLists bool
}

const (
	bookMetadataCapabilityTitle       = "TITLE"
	bookMetadataCapabilitySummary     = "SUMMARY"
	bookMetadataCapabilityNumber      = "NUMBER"
	bookMetadataCapabilityNumberSort  = "NUMBER_SORT"
	bookMetadataCapabilityReleaseDate = "RELEASE_DATE"
	bookMetadataCapabilityAuthors     = "AUTHORS"
	bookMetadataCapabilityTags        = "TAGS"
	bookMetadataCapabilityISBN        = "ISBN"
	bookMetadataCapabilityReadLists   = "READ_LISTS"
	bookMetadataCapabilityLinks       = "LINKS"
)

type bookMetadataReadListAdder interface {
	AddBookToReadList(ctx context.Context, readListName string, book *model.Book, numberInList *int) error
}

type bookBarcodeISBNProvider interface {
	FindISBN(ctx context.Context, bookPath string, media *model.Media) (string, error)
}

// BookMetadataLifecycleOption configures optional metadata refresh targets.
type BookMetadataLifecycleOption func(*BookMetadataLifecycle)

// WithBookMetadataReadListAdder enables provider-imported read list memberships.
func WithBookMetadataReadListAdder(adder bookMetadataReadListAdder) BookMetadataLifecycleOption {
	return func(s *BookMetadataLifecycle) {
		s.readListAdder = adder
	}
}

// WithBarcodeISBNProvider enables barcode ISBN scanning for book metadata refreshes.
func WithBarcodeISBNProvider(provider bookBarcodeISBNProvider) BookMetadataLifecycleOption {
	return func(s *BookMetadataLifecycle) {
		s.barcodeProvider = provider
	}
}

// NewBookMetadataLifecycle 创建书籍元数据生命周期服务
func NewBookMetadataLifecycle(
	bookRepo repository.BookRepository,
	mediaRepo repository.MediaRepository,
	bookMetadataRepo repository.BookMetadataRepository,
	libraryRepo repository.LibraryRepository,
	metadataApplier *MetadataApplier,
	eventBus *events.EventBus,
	opts ...BookMetadataLifecycleOption,
) *BookMetadataLifecycle {
	lifecycle := &BookMetadataLifecycle{
		bookRepo:         bookRepo,
		mediaRepo:        mediaRepo,
		bookMetadataRepo: bookMetadataRepo,
		libraryRepo:      libraryRepo,
		metadataApplier:  metadataApplier,
		eventBus:         eventBus,
	}
	for _, opt := range opts {
		opt(lifecycle)
	}
	return lifecycle
}

// RefreshMetadata 刷新书籍元数据
func (s *BookMetadataLifecycle) RefreshMetadata(ctx context.Context, bookID string, capabilities []string) error {
	book, media, existing, err := s.loadRefreshMetadataDeps(ctx, bookID)
	if err != nil {
		return err
	}
	if media == nil {
		return nil
	}

	library, err := s.loadBookMetadataLibrary(ctx, book)
	if err != nil {
		return err
	}

	patches := s.buildBookMetadataProviderPatches(ctx, book, media, library, capabilities)
	return s.applyRefreshedBookMetadataProviderPatches(ctx, bookID, book, existing, patches)
}

func (s *BookMetadataLifecycle) loadRefreshMetadataDeps(
	ctx context.Context,
	bookID string,
) (*model.Book, *model.Media, *model.BookMetadata, error) {
	book, err := s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return nil, nil, nil, err
	}
	if book == nil {
		return nil, nil, nil, model.ErrBookNotFound
	}

	media, err := s.mediaRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return nil, nil, nil, err
	}
	if media == nil {
		log.Printf("Media not ready for book %s, skipping metadata refresh", bookID)
		return book, nil, nil, nil
	}

	existing, err := s.bookMetadataRepo.FindByBookID(ctx, bookID)
	if err != nil {
		return nil, nil, nil, err
	}
	if existing == nil {
		return nil, nil, nil, fmt.Errorf("book metadata not found for book: %s", bookID)
	}

	return book, media, existing, nil
}

func (s *BookMetadataLifecycle) buildBookMetadataProviderPatches(
	ctx context.Context,
	book *model.Book,
	media *model.Media,
	library *model.Library,
	capabilities []string,
) []bookMetadataProviderPatch {
	path := book.Path()
	if path == "" {
		log.Printf("Book path is empty for %s, skipping metadata refresh", book.ID)
		return nil
	}

	providers := s.bookMetadataProviders()
	patches := make([]bookMetadataProviderPatch, 0, len(providers))
	for _, provider := range providers {
		if !providerSupportsCapabilities(provider.capabilities, capabilities) {
			log.Printf("Provider does not support requested capabilities, skipping: %s", provider.name)
			continue
		}
		applyBook := provider.bookEnabled == nil || provider.bookEnabled(library)
		applyReadLists := provider.readListsEnabled != nil && provider.readListsEnabled(library)
		if !applyBook && !applyReadLists {
			log.Printf("Library import flags disabled provider, skipping: %s", provider.name)
			continue
		}
		if provider.supportsMedia != nil && !provider.supportsMedia(media.MediaType) {
			continue
		}
		if patch := provider.readPatch(ctx, book, media); patch != nil {
			patches = append(patches, bookMetadataProviderPatch{
				patch:          patch,
				applyBook:      applyBook,
				applyReadLists: applyReadLists,
			})
		}
	}
	return patches
}

func (s *BookMetadataLifecycle) bookMetadataProviders() []bookMetadataProvider {
	return []bookMetadataProvider{
		{
			name: "ComicInfo",
			capabilities: []string{
				bookMetadataCapabilityTitle,
				bookMetadataCapabilitySummary,
				bookMetadataCapabilityNumber,
				bookMetadataCapabilityNumberSort,
				bookMetadataCapabilityReleaseDate,
				bookMetadataCapabilityAuthors,
				bookMetadataCapabilityTags,
				bookMetadataCapabilityISBN,
				bookMetadataCapabilityReadLists,
				bookMetadataCapabilityLinks,
			},
			bookEnabled: func(library *model.Library) bool {
				return library == nil || enabledByDefault(library.ImportComicInfoBook)
			},
			readListsEnabled: func(library *model.Library) bool {
				return library == nil || enabledByDefault(library.ImportComicInfoReadList)
			},
			supportsMedia: isComicInfoMediaType,
			readPatch: func(_ context.Context, book *model.Book, media *model.Media) *BookMetadataPatch {
				return s.readComicInfoPatch(book.Path(), media.MediaType)
			},
		},
		{
			name: "EPUB",
			capabilities: []string{
				bookMetadataCapabilityTitle,
				bookMetadataCapabilitySummary,
				bookMetadataCapabilityNumber,
				bookMetadataCapabilityNumberSort,
				bookMetadataCapabilityReleaseDate,
				bookMetadataCapabilityAuthors,
				bookMetadataCapabilityISBN,
			},
			bookEnabled:   func(library *model.Library) bool { return library == nil || enabledByDefault(library.ImportEpubBook) },
			supportsMedia: isEpubMediaType,
			readPatch: func(_ context.Context, book *model.Book, media *model.Media) *BookMetadataPatch {
				return s.readEpubPatch(book.Path())
			},
		},
		{
			name:         "Barcode ISBN",
			capabilities: []string{bookMetadataCapabilityISBN},
			bookEnabled: func(library *model.Library) bool {
				return library == nil || enabledByDefault(library.ImportBarcodeIsbn)
			},
			supportsMedia: func(mediaType string) bool {
				return mediaType != string(model.MediaTypeEPUB)
			},
			readPatch: func(ctx context.Context, book *model.Book, media *model.Media) *BookMetadataPatch {
				return s.readBarcodeISBNPatch(ctx, book.Path(), media)
			},
		},
	}
}

func (s *BookMetadataLifecycle) loadBookMetadataLibrary(ctx context.Context, book *model.Book) (*model.Library, error) {
	if s.libraryRepo == nil {
		return nil, nil
	}
	library, err := s.libraryRepo.FindByID(ctx, book.LibraryID)
	if err != nil {
		return nil, err
	}
	if library == nil {
		return nil, model.ErrLibraryNotFound
	}
	return library, nil
}

func providerSupportsCapabilities(supported []string, requested []string) bool {
	if len(requested) == 0 {
		return true
	}
	supportedSet := make(map[string]struct{}, len(supported))
	for _, capability := range supported {
		supportedSet[normalizeCapability(capability)] = struct{}{}
	}
	for _, capability := range requested {
		if _, ok := supportedSet[normalizeCapability(capability)]; ok {
			return true
		}
	}
	return false
}

func normalizeCapability(capability string) string {
	return strings.ToUpper(strings.TrimSpace(capability))
}

func isComicInfoMediaType(mediaType string) bool {
	switch mediaType {
	case "application/zip", "application/x-cbz", "application/x-cbr", "application/x-rar", "application/x-rar-compressed", "application/vnd.comicbook+zip":
		return true
	default:
		return false
	}
}

func isEpubMediaType(mediaType string) bool {
	return mediaType == "application/epub+zip"
}

func (s *BookMetadataLifecycle) readComicInfoPatch(path, mediaType string) *BookMetadataPatch {
	if !isComicInfoZipMediaType(mediaType) {
		return nil
	}

	log.Printf("Analyzing book comic info: %s", path)
	comicInfo, err := metadata.ReadComicInfoFromZip(path)
	if err != nil {
		log.Printf("Failed to read ComicInfo.xml from %s: %v", path, err)
		return nil
	}
	if comicInfo == nil {
		return nil
	}
	return s.convertComicInfo(comicInfo)
}

func isComicInfoZipMediaType(mediaType string) bool {
	switch mediaType {
	case "application/zip", "application/x-cbz", "application/vnd.comicbook+zip":
		return true
	default:
		return false
	}
}

func (s *BookMetadataLifecycle) readEpubPatch(path string) *BookMetadataPatch {
	epubMeta, err := metadata.ReadEpubMetadata(path)
	if err != nil {
		log.Printf("Failed to read EPUB metadata from %s: %v", path, err)
		return nil
	}
	if epubMeta == nil {
		return nil
	}
	return s.convertEpubMetadata(epubMeta)
}

func (s *BookMetadataLifecycle) readBarcodeISBNPatch(ctx context.Context, path string, media *model.Media) *BookMetadataPatch {
	if s.barcodeProvider == nil {
		return nil
	}
	isbn, err := s.barcodeProvider.FindISBN(ctx, path, media)
	if err != nil {
		log.Printf("Failed to scan barcode ISBN from %s: %v", path, err)
		return nil
	}
	if isbn == "" {
		return nil
	}
	return &BookMetadataPatch{ISBN: &isbn}
}

func (s *BookMetadataLifecycle) applyRefreshedBookMetadataProviderPatches(
	ctx context.Context,
	bookID string,
	book *model.Book,
	existing *model.BookMetadata,
	patches []bookMetadataProviderPatch,
) error {
	if len(patches) == 0 {
		log.Printf("No metadata found in file for book: %s", bookID)
		return nil
	}

	changed := false
	hasBookPatch := false
	hasReadListPatch := false
	readListEntries := make([]BookMetadataReadListEntry, 0)
	for _, providerPatch := range patches {
		patch := providerPatch.patch
		if patch == nil {
			continue
		}
		if providerPatch.applyReadLists && len(patch.ReadLists) > 0 {
			hasReadListPatch = true
			readListEntries = append(readListEntries, patch.ReadLists...)
		}
		if providerPatch.applyBook {
			hasBookPatch = true
			changed = s.metadataApplier.ApplyBookMetadata(existing, patch) || changed
		}
	}
	if !hasBookPatch && !hasReadListPatch {
		log.Printf("No metadata found in file for book: %s", bookID)
		return nil
	}
	if !changed {
		if hasBookPatch {
			log.Printf("No metadata changes for book: %s", bookID)
		}
	} else {
		if err := s.bookMetadataRepo.Upsert(ctx, existing); err != nil {
			return err
		}
		if s.eventBus != nil {
			s.eventBus.Publish(ctx, model.BookUpdatedEvent(book))
			s.eventBus.Publish(ctx, model.BookMetadataUpdatedEvent(book))
		}
		log.Printf("Book metadata updated for: %s", bookID)
	}

	return s.applyReadListMetadata(ctx, book, readListEntries)
}

func (s *BookMetadataLifecycle) applyReadListMetadata(
	ctx context.Context,
	book *model.Book,
	entries []BookMetadataReadListEntry,
) error {
	if s.readListAdder == nil {
		return nil
	}
	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			continue
		}
		if err := s.readListAdder.AddBookToReadList(ctx, name, book, entry.Number); err != nil {
			return fmt.Errorf("apply read list metadata %q: %w", name, err)
		}
	}
	return nil
}

func (s *BookMetadataLifecycle) convertComicInfo(c *metadata.ComicInfo) *BookMetadataPatch {
	patch := &BookMetadataPatch{}

	if title := strings.TrimSpace(c.Title); title != "" {
		patch.Title = &title
	}
	if summary := strings.TrimSpace(c.Summary); summary != "" {
		patch.Summary = &summary
	}
	if number := strings.TrimSpace(c.Number); number != "" {
		patch.Number = &number
		if numberSort, err := strconv.ParseFloat(number, 64); err == nil {
			patch.NumberSort = &numberSort
		}
	}
	if c.Year > 0 {
		// 构造发布日期
		month := 1
		if c.Month > 0 {
			month = c.Month
		}
		day := 1
		if c.Day > 0 {
			day = c.Day
		}
		date := time.Date(c.Year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		patch.ReleaseDate = &date
	}

	// Authors
	authors := []model.Author{}
	for role, names := range c.GetAuthors() {
		for _, name := range names {
			authors = append(authors, model.NewAuthor(name, role))
		}
	}
	if len(authors) > 0 {
		patch.Authors = authors
	}

	// Tags
	tags := c.GetTags()
	if len(tags) > 0 {
		patch.Tags = tags
	}

	// Web Links
	links := webLinksFromComicInfo(c.Web)
	if len(links) > 0 {
		patch.Links = links
	}

	if isbn := validISBN(c.GTIN); isbn != "" {
		patch.ISBN = &isbn
	}
	patch.ReadLists = readListEntriesFromComicInfo(c)

	return patch
}

func (s *BookMetadataLifecycle) convertEpubMetadata(e *metadata.EpubMetadata) *BookMetadataPatch {
	patch := &BookMetadataPatch{}

	if e.Title != "" {
		patch.Title = &e.Title
	}
	if e.Description != "" {
		patch.Summary = &e.Description
	}
	if e.Date != "" {
		// 尝试解析日期
		// EPUB date format can vary (YYYY, YYYY-MM, YYYY-MM-DD)
		if t, err := time.Parse("2006-01-02", e.Date); err == nil {
			patch.ReleaseDate = &t
		} else if t, err := time.Parse("2006-01", e.Date); err == nil {
			patch.ReleaseDate = &t
		} else if t, err := time.Parse("2006", e.Date); err == nil {
			patch.ReleaseDate = &t
		}
	}
	if isbn := validEpubISBN(e); isbn != "" {
		patch.ISBN = &isbn
	}
	if number := strings.TrimSpace(e.SeriesIndex); number != "" {
		patch.Number = &number
		if numberSort, err := strconv.ParseFloat(number, 64); err == nil {
			patch.NumberSort = &numberSort
		}
	}

	if authors := epubAuthors(e); len(authors) > 0 {
		patch.Authors = authors
	}

	return patch
}

func validEpubISBN(e *metadata.EpubMetadata) string {
	identifiers := e.Identifiers
	if len(identifiers) == 0 && strings.TrimSpace(e.Identifier) != "" {
		identifiers = []string{e.Identifier}
	}

	for _, identifier := range identifiers {
		value := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(identifier)), "isbn:")
		if isbn := validISBN(value); isbn != "" {
			return isbn
		}
	}
	return ""
}

func epubAuthors(e *metadata.EpubMetadata) []model.Author {
	if len(e.Creators) == 0 {
		if creator := strings.TrimSpace(e.Creator); creator != "" {
			return []model.Author{model.NewAuthor(creator, "writer")}
		}
		return nil
	}

	authors := make([]model.Author, 0, len(e.Creators))
	for _, creator := range e.Creators {
		name := strings.TrimSpace(creator.Name)
		if name == "" {
			continue
		}
		role := strings.TrimSpace(creator.Role)
		if role == "" {
			role = "writer"
		}
		authors = append(authors, model.NewAuthor(name, role))
	}
	return authors
}

func validISBN(s string) string {
	normalized := validation.NormalizeISBN(strings.TrimSpace(s))
	if normalized == "" || !validation.IsValidISBN(normalized) {
		return ""
	}
	return normalized
}

func webLinksFromComicInfo(web string) []model.WebLink {
	if strings.TrimSpace(web) == "" {
		return nil
	}
	tokens := strings.Fields(web)
	links := make([]model.WebLink, 0, len(tokens))
	for _, token := range tokens {
		parsed, err := url.Parse(strings.TrimSpace(token))
		if err != nil || parsed.Host == "" {
			continue
		}
		links = append(links, model.WebLink{Label: parsed.Host, URL: parsed.String()})
	}
	return links
}

func readListEntriesFromComicInfo(c *metadata.ComicInfo) []BookMetadataReadListEntry {
	var entries []BookMetadataReadListEntry
	if alternateSeries := strings.TrimSpace(c.AlternateSeries); alternateSeries != "" {
		entries = append(entries, BookMetadataReadListEntry{
			Name:   alternateSeries,
			Number: optionalInt(c.AlternateNumber),
		})
	}

	arcs := splitOptionalComicInfoList(c.StoryArc)
	if len(arcs) == 0 {
		return entries
	}
	numbers := splitComicInfoIntList(c.StoryArcNumber)
	if len(numbers) > 0 {
		limit := len(arcs)
		if len(numbers) < limit {
			limit = len(numbers)
		}
		for i := 0; i < limit; i++ {
			if arcs[i] == "" || numbers[i] == nil {
				continue
			}
			entries = append(entries, BookMetadataReadListEntry{Name: arcs[i], Number: numbers[i]})
		}
		return entries
	}

	for _, arc := range arcs {
		if arc != "" {
			entries = append(entries, BookMetadataReadListEntry{Name: arc})
		}
	}
	return entries
}

func splitOptionalComicInfoList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, len(parts))
	for i, part := range parts {
		result[i] = strings.TrimSpace(part)
	}
	return result
}

func splitComicInfoIntList(value string) []*int {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]*int, len(parts))
	for i, part := range parts {
		result[i] = optionalInt(part)
	}
	return result
}

func optionalInt(value string) *int {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil {
		return nil
	}
	return &parsed
}

// FormatNumber 格式化数字 (helper)
func FormatNumber(n float64) string {
	return strconv.FormatFloat(n, 'f', -1, 64)
}
