package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

const (
	opdsV2FeedMediaType        = "application/opds+json"
	opdsV2PublicationMediaType = "application/opds-publication+json"
	opdsV2RecommendedSize      = 5
)

type opdsV2Link struct {
	Title      string                       `json:"title,omitempty"`
	Rel        string                       `json:"rel,omitempty"`
	Href       string                       `json:"href"`
	Type       string                       `json:"type,omitempty"`
	Templated  bool                         `json:"templated,omitempty"`
	Properties map[string]map[string]string `json:"properties,omitempty"`
}

type opdsV2Metadata struct {
	Title         string `json:"title"`
	Modified      string `json:"modified,omitempty"`
	Description   string `json:"description,omitempty"`
	ItemsPerPage  int    `json:"itemsPerPage,omitempty"`
	CurrentPage   int    `json:"currentPage,omitempty"`
	NumberOfItems *int64 `json:"numberOfItems,omitempty"`
}

type opdsV2Feed struct {
	Metadata     opdsV2Metadata      `json:"metadata"`
	Links        []opdsV2Link        `json:"links,omitempty"`
	Navigation   []opdsV2Link        `json:"navigation,omitempty"`
	Facets       []opdsV2Facet       `json:"facets,omitempty"`
	Groups       []opdsV2Group       `json:"groups,omitempty"`
	Publications []opdsV2Publication `json:"publications,omitempty"`
}

type opdsV2Group struct {
	Metadata     opdsV2Metadata      `json:"metadata"`
	Links        []opdsV2Link        `json:"links,omitempty"`
	Navigation   []opdsV2Link        `json:"navigation,omitempty"`
	Publications []opdsV2Publication `json:"publications,omitempty"`
}

type opdsV2Facet struct {
	Metadata opdsV2Metadata `json:"metadata"`
	Links    []opdsV2Link   `json:"links"`
}

type opdsV2Publication struct {
	Context  string                    `json:"@context"`
	Metadata opdsV2PublicationMetadata `json:"metadata"`
	Links    []opdsV2Link              `json:"links"`
	Images   []opdsV2Link              `json:"images,omitempty"`
}

type opdsV2PublicationMetadata struct {
	ConformsTo         string           `json:"conformsTo,omitempty"`
	Language           string           `json:"language,omitempty"`
	ReadingProgression string           `json:"readingProgression,omitempty"`
	Rendition          *opdsV2Rendition `json:"rendition,omitempty"`
	Title              string           `json:"title"`
	Identifier         string           `json:"identifier,omitempty"`
	Modified           string           `json:"modified,omitempty"`
	Published          string           `json:"published,omitempty"`
	Description        string           `json:"description,omitempty"`
	NumberOfPages      int              `json:"numberOfPages,omitempty"`
	Subject            []string         `json:"subject,omitempty"`
	Author             []string         `json:"author,omitempty"`
	Translator         []string         `json:"translator,omitempty"`
	Editor             []string         `json:"editor,omitempty"`
	Artist             []string         `json:"artist,omitempty"`
	Illustrator        []string         `json:"illustrator,omitempty"`
	Letterer           []string         `json:"letterer,omitempty"`
	Penciler           []string         `json:"penciler,omitempty"`
	Colorist           []string         `json:"colorist,omitempty"`
	Inker              []string         `json:"inker,omitempty"`
	Contributor        []string         `json:"contributor,omitempty"`
	BelongsTo          *opdsV2BelongsTo `json:"belongsTo,omitempty"`
}

type opdsV2Rendition struct {
	Layout string `json:"layout,omitempty"`
}

type opdsV2BelongsTo struct {
	Series []opdsV2Contributor `json:"series"`
}

type opdsV2Contributor struct {
	Name     string       `json:"name"`
	Position float64      `json:"position"`
	Links    []opdsV2Link `json:"links,omitempty"`
}

// Keep context-path mounts and every generated link in the OPDS v2 namespace.
func opdsV2Base(c *gin.Context) string {
	prefix := ""
	if index := strings.Index(c.Request.URL.Path, "/opds"); index >= 0 {
		prefix = c.Request.URL.Path[:index]
	}
	return getBaseURL(c) + prefix + "/opds/v2"
}

func opdsV2NavigationLink(c *gin.Context, title, path string) opdsV2Link {
	return opdsV2Link{Title: title, Href: opdsV2Base(c) + "/" + path, Type: opdsV2FeedMediaType}
}

func opdsV2FeedLinks(c *gin.Context) []opdsV2Link {
	return []opdsV2Link{
		{Rel: "self", Href: getBaseURL(c) + c.Request.URL.RequestURI(), Type: opdsV2FeedMediaType},
		{Title: "Home", Rel: "start", Href: opdsV2Base(c) + "/catalog", Type: opdsV2FeedMediaType},
		{Title: "Search", Rel: "search", Href: opdsV2Base(c) + "/search{?query}", Type: opdsV2FeedMediaType, Templated: true},
	}
}

func opdsV2PageLinks(c *gin.Context, pageable model.Pageable, total int64) []opdsV2Link {
	links := make([]opdsV2Link, 0, 2)
	if pageable.Page > 0 {
		links = append(links, opdsV2Link{Rel: "previous", Href: getBaseURL(c) + opdsPageURL(c, pageable.Page-1, pageable.Size), Type: opdsV2FeedMediaType})
	}
	if total > 0 && int64(pageable.Page) < (total-1)/int64(pageable.Size) {
		links = append(links, opdsV2Link{Rel: "next", Href: getBaseURL(c) + opdsPageURL(c, pageable.Page+1, pageable.Size), Type: opdsV2FeedMediaType})
	}
	return links
}

func opdsV2PagedMetadata(title, modified string, pageable model.Pageable, total int64) opdsV2Metadata {
	return opdsV2Metadata{Title: title, Modified: modified, ItemsPerPage: pageable.Size, CurrentPage: pageable.Page + 1, NumberOfItems: &total}
}

func opdsV2Write(c *gin.Context, mediaType string, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to generate OPDS feed")
		return
	}
	c.Header("Cache-Control", "private, no-cache")
	c.Data(http.StatusOK, mediaType, data)
}

func opdsV2Timestamp(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func opdsV2SeriesLinks(c *gin.Context, entries []repository.SeriesDTO) []opdsV2Link {
	links := make([]opdsV2Link, 0, len(entries))
	for _, entry := range entries {
		title := entry.Title
		if title == "" {
			title = entry.Name
		}
		links = append(links, opdsV2NavigationLink(c, title, "series/"+url.PathEscape(entry.ID)))
	}
	return links
}

func opdsV2BookPublication(c *gin.Context, book *repository.BookDTO) opdsV2Publication {
	title := book.Title
	if title == "" {
		title = book.Name
	}
	metadata := opdsV2PublicationMetadata{
		Title: title, Modified: book.UpdatedAt, Published: book.ReleaseDate,
		Description: book.Summary, NumberOfPages: book.PageCount, Subject: book.Tags,
	}
	if book.ISBN != "" {
		metadata.Identifier = "urn:isbn:" + book.ISBN
	}
	if book.SeriesID != "" {
		metadata.BelongsTo = &opdsV2BelongsTo{Series: []opdsV2Contributor{{
			Name: book.SeriesTitle, Position: book.NumberSort,
			Links: []opdsV2Link{opdsV2NavigationLink(c, "", "series/"+url.PathEscape(book.SeriesID))},
		}}}
	}
	for _, author := range book.Authors {
		metadata.addAuthor(author)
	}
	bookPath := opdsV2Base(c) + "/books/" + url.PathEscape(book.ID)
	properties := map[string]map[string]string{"authenticate": {
		"href": opdsV2Base(c) + "/auth", "type": "application/opds-authentication+json",
	}}
	mediaType := book.MediaType
	if mediaType == "" {
		mediaType = getMimeType(strings.ToLower(book.URL))
	}
	exportType := opdsV2AcquisitionType(mediaType)
	links := []opdsV2Link{{Rel: "self", Href: bookPath + "/manifest", Type: opdsV2PublicationMediaType, Properties: properties}}
	if mediaType == "application/pdf" || mediaType == "application/epub+zip" && book.EpubDivinaCompatible {
		links = append(links, opdsV2Link{Href: bookPath + "/manifest/divina", Type: opdsV2PublicationMediaType, Properties: properties})
	}
	links = append(links,
		opdsV2Link{Rel: "http://opds-spec.org/acquisition", Href: bookPath + "/file", Type: exportType, Properties: properties},
		opdsV2Link{Rel: "http://www.cantook.com/api/progression", Href: bookPath + "/progression", Type: "application/vnd.readium.progression+json", Properties: properties},
	)
	return opdsV2Publication{
		Context:  "https://readium.org/webpub-manifest/context.jsonld",
		Metadata: metadata, Links: links,
		Images: []opdsV2Link{{Href: bookPath + "/thumbnail", Type: "image/jpeg", Properties: properties}},
	}
}

func opdsV2AcquisitionType(mediaType string) string {
	switch mediaType {
	case "application/zip", "application/x-cbz", "application/vnd.comicbook+zip":
		return "application/vnd.comicbook+zip"
	case "application/x-rar-compressed", "application/x-rar-compressed; version=4", "application/x-rar-compressed; version=5", "application/vnd.rar", "application/x-cbr", "application/vnd.comicbook+rar", "application/vnd.comicbook-rar":
		return "application/vnd.comicbook-rar"
	default:
		return mediaType
	}
}

func (metadata *opdsV2PublicationMetadata) addAuthor(author repository.Author) {
	switch author.Role {
	case "author":
		metadata.Author = append(metadata.Author, author.Name)
	case "translator":
		metadata.Translator = append(metadata.Translator, author.Name)
	case "editor":
		metadata.Editor = append(metadata.Editor, author.Name)
	case "artist":
		metadata.Artist = append(metadata.Artist, author.Name)
	case "illustrator":
		metadata.Illustrator = append(metadata.Illustrator, author.Name)
	case "letterer":
		metadata.Letterer = append(metadata.Letterer, author.Name)
	case "penciler", "penciller":
		metadata.Penciler = append(metadata.Penciler, author.Name)
	case "colorist":
		metadata.Colorist = append(metadata.Colorist, author.Name)
	case "inker":
		metadata.Inker = append(metadata.Inker, author.Name)
	default:
		metadata.Contributor = append(metadata.Contributor, author.Name)
	}
}

func opdsV2Publications(c *gin.Context, books []repository.BookDTO) []opdsV2Publication {
	publications := make([]opdsV2Publication, 0, len(books))
	for i := range books {
		publications = append(publications, opdsV2BookPublication(c, &books[i]))
	}
	return publications
}

type opdsV2LibraryScope struct {
	Library   *model.Library
	Scope     model.SearchContext
	FullScope model.SearchContext
}

func (s opdsV2LibraryScope) name() string {
	if s.Library != nil {
		return s.Library.Name
	}
	return "All libraries"
}

func (s opdsV2LibraryScope) path() string {
	if s.Library != nil {
		return "libraries/" + url.PathEscape(s.Library.ID)
	}
	return "libraries"
}

func (s opdsV2LibraryScope) modified() string {
	if s.Library != nil {
		return opdsV2Timestamp(s.Library.UpdatedAt)
	}
	return opdsV2Timestamp(time.Now())
}

func (s opdsV2LibraryScope) filter() []string {
	if s.Library != nil {
		return []string{s.Library.ID}
	}
	return nil
}

func (h *OPDSHandler) opdsV2Library(c *gin.Context) (opdsV2LibraryScope, bool) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return opdsV2LibraryScope{}, false
	}
	result := opdsV2LibraryScope{Scope: scope, FullScope: scope}
	id := c.Param("id")
	if id == "" {
		return result, true
	}
	if !opdsLibraryAllowed(scope, id) {
		middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
		return result, false
	}
	if h.libraryService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return result, false
	}
	library, err := h.libraryService.FindByID(c.Request.Context(), id)
	if errors.Is(err, model.ErrLibraryNotFound) {
		middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
		return result, false
	}
	if err != nil {
		abortContentError(c, err)
		return result, false
	}
	if library == nil {
		middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
		return result, false
	}
	result.Library = library
	result.Scope.LibraryIDs = []string{id}
	return result, true
}

func (h *OPDSHandler) opdsV2Collections(c *gin.Context, scope model.SearchContext, libraries []string, pageable model.Pageable, query string) ([]*model.SeriesCollection, int64, bool) {
	visible, ok := h.collectionService.(service.CollectionVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return nil, 0, false
	}
	items, total, err := visible.FindAllVisible(c.Request.Context(), query, pageable.Page, pageable.Size, scope, libraries)
	if err != nil {
		abortContentError(c, err)
		return nil, 0, false
	}
	return items, total, true
}

func (h *OPDSHandler) opdsV2ReadLists(c *gin.Context, scope model.SearchContext, libraries []string, pageable model.Pageable, query string) ([]*model.ReadList, int64, bool) {
	visible, ok := h.readListService.(service.ReadListVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return nil, 0, false
	}
	items, total, err := visible.FindAllVisible(c.Request.Context(), query, pageable.Page, pageable.Size, scope, libraries)
	if err != nil {
		abortContentError(c, err)
		return nil, 0, false
	}
	return items, total, true
}

func (h *OPDSHandler) opdsV2LibraryNavigation(c *gin.Context, library opdsV2LibraryScope) ([]opdsV2Link, bool) {
	_, collections, ok := h.opdsV2Collections(c, library.FullScope, library.filter(), model.NewPageable(0, 1), "")
	if !ok {
		return nil, false
	}
	_, readLists, ok := h.opdsV2ReadLists(c, library.FullScope, library.filter(), model.NewPageable(0, 1), "")
	if !ok {
		return nil, false
	}
	links := []opdsV2Link{
		opdsV2NavigationLink(c, "Recommended", library.path()),
		opdsV2NavigationLink(c, "Browse", library.path()+"/browse"),
	}
	if collections > 0 {
		links = append(links, opdsV2NavigationLink(c, "Collections", library.path()+"/collections"))
	}
	if readLists > 0 {
		links = append(links, opdsV2NavigationLink(c, "Read lists", library.path()+"/readlists"))
	}
	for i := range links {
		links[i].Rel = "subsection"
	}
	return links, true
}

func (h *OPDSHandler) opdsV2LibrariesGroup(c *gin.Context, scope model.SearchContext) (opdsV2Group, bool) {
	group := opdsV2Group{Metadata: opdsV2Metadata{Title: "Libraries"}, Links: []opdsV2Link{opdsV2NavigationLink(c, "", "libraries")}}
	group.Links[0].Rel = "self"
	if h.libraryService == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return group, false
	}
	libraries, err := h.libraryService.FindAll(c.Request.Context())
	if err != nil {
		abortContentError(c, err)
		return group, false
	}
	for _, library := range libraries {
		if library != nil && opdsLibraryAllowed(scope, library.ID) {
			group.Navigation = append(group.Navigation, opdsV2NavigationLink(c, library.Name, "libraries/"+url.PathEscape(library.ID)))
		}
	}
	return group, true
}

// CatalogV2, LibrariesV2 and LibraryV2 share the upstream recommendation feed.
func (h *OPDSHandler) CatalogV2(c *gin.Context) { h.LibrariesV2(c) }
func (h *OPDSHandler) LibraryV2(c *gin.Context) { h.LibrariesV2(c) }

func (h *OPDSHandler) LibrariesV2(c *gin.Context) {
	library, ok := h.opdsV2Library(c)
	if !ok {
		return
	}
	navigation, ok := h.opdsV2LibraryNavigation(c, library)
	if !ok {
		return
	}
	feed := opdsV2Feed{Metadata: opdsV2Metadata{Title: library.name() + " - Recommended", Modified: library.modified()}, Links: opdsV2FeedLinks(c), Navigation: navigation}
	if library.Library == nil {
		group, ok := h.opdsV2LibrariesGroup(c, library.FullScope)
		if !ok {
			return
		}
		feed.Groups = append(feed.Groups, group)
	}
	pageable := model.NewPageable(0, opdsV2RecommendedSize, model.Sort{Property: "readProgress.readDate", Direction: "DESC"})
	keepReading, ok := h.opdsBookPage(c, opdsBookSearch(&model.ReadStatusCondition{Operator: model.EqualityOp[model.ReadStatus]{Operator: model.OpIs, Value: model.ReadStatusInProgress}}), library.Scope, pageable)
	if !ok {
		return
	}
	onDeck, ok := h.opdsOnDeckPage(c, library.Scope, model.NewPageable(0, opdsV2RecommendedSize))
	if !ok {
		return
	}
	latestBooks, ok := h.opdsBookPage(c, opdsBookSearch(), library.Scope, model.NewPageable(0, opdsV2RecommendedSize, model.Sort{Property: "createdDate", Direction: "DESC"}))
	if !ok {
		return
	}
	latestSeries, ok := h.opdsSeriesPage(c, opdsSeriesSearch(&model.OneShotCondition{Operator: model.BooleanOp{Operator: model.OpIsFalse}}), library.Scope, model.NewPageable(0, opdsV2RecommendedSize, model.Sort{Property: "lastModified", Direction: "DESC"}))
	if !ok {
		return
	}
	for _, item := range []struct {
		title, path string
		page        *model.Page[repository.BookDTO]
	}{
		{"Keep Reading", "keep-reading", keepReading}, {"On Deck", "on-deck", onDeck}, {"Latest Books", "books/latest", latestBooks},
	} {
		if len(item.page.Content) == 0 {
			continue
		}
		link := opdsV2NavigationLink(c, item.title, library.path()+"/"+item.path)
		link.Rel = "self"
		feed.Groups = append(feed.Groups, opdsV2Group{
			Metadata: opdsV2PagedMetadata(item.title, "", model.NewPageable(0, opdsV2RecommendedSize), item.page.TotalElements),
			Links:    []opdsV2Link{link}, Publications: opdsV2Publications(c, item.page.Content),
		})
	}
	if len(latestSeries.Content) > 0 {
		link := opdsV2NavigationLink(c, "Latest Series", library.path()+"/series/latest")
		link.Rel = "self"
		feed.Groups = append(feed.Groups, opdsV2Group{
			Metadata: opdsV2PagedMetadata("Latest Series", "", model.NewPageable(0, opdsV2RecommendedSize), latestSeries.TotalElements),
			Links:    []opdsV2Link{link}, Navigation: opdsV2SeriesLinks(c, latestSeries.Content),
		})
	}
	opdsV2Write(c, opdsV2FeedMediaType, feed)
}

func (h *OPDSHandler) KeepReadingV2(c *gin.Context) {
	h.opdsV2BooksFeed(c, "Keep Reading", model.Sort{Property: "readProgress.readDate", Direction: "DESC"}, false,
		&model.ReadStatusCondition{Operator: model.EqualityOp[model.ReadStatus]{Operator: model.OpIs, Value: model.ReadStatusInProgress}})
}

func (h *OPDSHandler) OnDeckV2(c *gin.Context) {
	h.opdsV2BooksFeed(c, "On Deck", model.Sort{}, true)
}

func (h *OPDSHandler) LatestBooksV2(c *gin.Context) {
	h.opdsV2BooksFeed(c, "Latest Books", model.Sort{Property: "createdDate", Direction: "DESC"}, false)
}

func (h *OPDSHandler) opdsV2BooksFeed(c *gin.Context, title string, order model.Sort, onDeck bool, conditions ...model.BookCond) {
	library, ok := h.opdsV2Library(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c, order)
	if !ok {
		return
	}
	var page *model.Page[repository.BookDTO]
	if onDeck {
		page, ok = h.opdsOnDeckPage(c, library.Scope, pageable)
	} else {
		page, ok = h.opdsBookPage(c, opdsBookSearch(conditions...), library.Scope, pageable)
	}
	if !ok {
		return
	}
	opdsV2Write(c, opdsV2FeedMediaType, opdsV2Feed{
		Metadata:     opdsV2PagedMetadata(library.name()+" - "+title, library.modified(), pageable, page.TotalElements),
		Links:        append(opdsV2FeedLinks(c), opdsV2PageLinks(c, pageable, page.TotalElements)...),
		Publications: opdsV2Publications(c, page.Content),
	})
}

func (h *OPDSHandler) LatestSeriesV2(c *gin.Context) {
	library, ok := h.opdsV2Library(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "lastModified", Direction: "DESC"})
	if !ok {
		return
	}
	page, ok := h.opdsSeriesPage(c, opdsSeriesSearch(&model.OneShotCondition{Operator: model.BooleanOp{Operator: model.OpIsFalse}}), library.Scope, pageable)
	if !ok {
		return
	}
	opdsV2Write(c, opdsV2FeedMediaType, opdsV2Feed{
		Metadata:   opdsV2PagedMetadata(library.name()+" - Latest Series", library.modified(), pageable, page.TotalElements),
		Links:      append(opdsV2FeedLinks(c), opdsV2PageLinks(c, pageable, page.TotalElements)...),
		Navigation: opdsV2SeriesLinks(c, page.Content),
	})
}

func opdsV2FilterLink(c *gin.Context, title, path, key, value string) opdsV2Link {
	query := c.Request.URL.Query()
	query.Del("page")
	query.Set(key, value)
	link := opdsV2NavigationLink(c, title, path)
	link.Href += "?" + query.Encode()
	return link
}

func (h *OPDSHandler) BrowseV2(c *gin.Context) {
	library, ok := h.opdsV2Library(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "metadata.titleSort", Direction: "ASC"})
	if !ok {
		return
	}
	if h.referentialRepo == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	conditions := make([]model.SeriesCond, 0)
	for _, publisher := range c.QueryArray("publisher") {
		conditions = append(conditions, &model.PublisherCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: publisher}})
	}
	search := opdsSeriesSearch(conditions...)
	search.FullTextSearch = opdsQuery(c)
	page, ok := h.opdsSeriesPage(c, search, library.Scope, pageable)
	if !ok {
		return
	}
	publishers, err := h.referentialRepo.FindAllPublishersWithContext(c.Request.Context(), library.Scope)
	if err != nil {
		abortContentError(c, err)
		return
	}
	navigation, ok := h.opdsV2LibraryNavigation(c, library)
	if !ok {
		return
	}
	feed := opdsV2Feed{
		Metadata:   opdsV2PagedMetadata(library.name(), library.modified(), pageable, page.TotalElements),
		Links:      append(opdsV2FeedLinks(c), opdsV2PageLinks(c, pageable, page.TotalElements)...),
		Navigation: navigation,
		Groups:     []opdsV2Group{{Metadata: opdsV2Metadata{Title: "Series"}, Navigation: opdsV2SeriesLinks(c, page.Content)}},
	}
	if len(publishers) > 0 {
		group := opdsV2Group{Metadata: opdsV2Metadata{Title: "Publisher"}}
		for _, publisher := range publishers {
			group.Navigation = append(group.Navigation, opdsV2FilterLink(c, publisher, library.path()+"/browse", "publisher", publisher))
		}
		feed.Groups = append(feed.Groups, group)
	}
	opdsV2Write(c, opdsV2FeedMediaType, feed)
}

func opdsV2CollectionLinks(c *gin.Context, entries []*model.SeriesCollection) []opdsV2Link {
	links := make([]opdsV2Link, 0, len(entries))
	for _, item := range entries {
		if item != nil {
			links = append(links, opdsV2NavigationLink(c, item.Name, "collections/"+url.PathEscape(item.ID)))
		}
	}
	return links
}

func opdsV2ReadListLinks(c *gin.Context, entries []*model.ReadList) []opdsV2Link {
	links := make([]opdsV2Link, 0, len(entries))
	for _, item := range entries {
		if item != nil {
			links = append(links, opdsV2NavigationLink(c, item.Name, "readlists/"+url.PathEscape(item.ID)))
		}
	}
	return links
}

func (h *OPDSHandler) CollectionsV2(c *gin.Context) {
	h.opdsV2ContainersFeed(c, false)
}

func (h *OPDSHandler) ReadListsV2(c *gin.Context) {
	h.opdsV2ContainersFeed(c, true)
}

func (h *OPDSHandler) opdsV2ContainersFeed(c *gin.Context, readLists bool) {
	library, ok := h.opdsV2Library(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "name", Direction: "ASC"})
	if !ok {
		return
	}
	var total int64
	var entries []opdsV2Link
	title := "Collections"
	if readLists {
		title = "Read Lists"
		items, count, loaded := h.opdsV2ReadLists(c, library.FullScope, library.filter(), pageable, opdsQuery(c))
		if !loaded {
			return
		}
		total, entries = count, opdsV2ReadListLinks(c, items)
	} else {
		items, count, loaded := h.opdsV2Collections(c, library.FullScope, library.filter(), pageable, opdsQuery(c))
		if !loaded {
			return
		}
		total, entries = count, opdsV2CollectionLinks(c, items)
	}
	navigation, ok := h.opdsV2LibraryNavigation(c, library)
	if !ok {
		return
	}
	opdsV2Write(c, opdsV2FeedMediaType, opdsV2Feed{
		Metadata:   opdsV2PagedMetadata(library.name()+" - "+title, library.modified(), pageable, total),
		Links:      append(opdsV2FeedLinks(c), opdsV2PageLinks(c, pageable, total)...),
		Navigation: navigation, Groups: []opdsV2Group{{Metadata: opdsV2Metadata{Title: title}, Navigation: entries}},
	})
}

func (h *OPDSHandler) CollectionV2(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	visible, ok := h.collectionService.(service.CollectionVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	item, err := visible.FindVisibleByID(c.Request.Context(), c.Param("id"), scope)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if item == nil {
		abortContentError(c, model.ErrCollectionNotFound)
		return
	}
	order := "metadata.titleSort"
	if item.Ordered {
		order = "collection.number"
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: order, Direction: "ASC"})
	if !ok {
		return
	}
	page, ok := h.opdsSeriesPage(c, opdsSeriesSearch(&model.CollectionIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: item.ID}}), scope, pageable)
	if !ok {
		return
	}
	opdsV2Write(c, opdsV2FeedMediaType, opdsV2Feed{
		Metadata:   opdsV2PagedMetadata(item.Name, opdsV2Timestamp(item.UpdatedAt), pageable, page.TotalElements),
		Links:      append(opdsV2FeedLinks(c), opdsV2PageLinks(c, pageable, page.TotalElements)...),
		Navigation: opdsV2SeriesLinks(c, page.Content),
	})
}

func (h *OPDSHandler) ReadListV2(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	visible, ok := h.readListService.(service.ReadListVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	item, err := visible.FindVisibleByID(c.Request.Context(), c.Param("id"), scope)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if item == nil {
		abortContentError(c, model.ErrReadListNotFound)
		return
	}
	order := "metadata.releaseDate"
	if item.Ordered {
		order = "readList.number"
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: order, Direction: "ASC"})
	if !ok {
		return
	}
	page, ok := h.opdsBookPage(c, opdsBookSearch(&model.ReadListIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: item.ID}}), scope, pageable)
	if !ok {
		return
	}
	metadata := opdsV2PagedMetadata(item.Name, opdsV2Timestamp(item.UpdatedAt), pageable, page.TotalElements)
	metadata.Description = item.Summary
	opdsV2Write(c, opdsV2FeedMediaType, opdsV2Feed{
		Metadata: metadata, Links: append(opdsV2FeedLinks(c), opdsV2PageLinks(c, pageable, page.TotalElements)...),
		Publications: opdsV2Publications(c, page.Content),
	})
}

func (h *OPDSHandler) SeriesV2(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	visible, ok := h.seriesDtoRepo.(repository.SeriesVisibilityRepository)
	if !ok || h.referentialRepo == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	item, err := visible.FindVisibleByIDOrNull(c.Request.Context(), c.Param("id"), scope)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if item == nil {
		abortContentError(c, model.ErrSeriesNotFound)
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "metadata.numberSort", Direction: "ASC"})
	if !ok {
		return
	}
	conditions := []model.BookCond{&model.SeriesIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: item.ID}}}
	if tag, exists := c.GetQuery("tag"); exists {
		conditions = append(conditions, &model.TagCondition{Operator: model.EqualityNullableOp[string]{Operator: model.OpIs, Value: &tag}})
	}
	page, ok := h.opdsBookPage(c, opdsBookSearch(conditions...), scope, pageable)
	if !ok {
		return
	}
	tags, err := h.referentialRepo.FindAllBookTagsBySeriesWithContext(c.Request.Context(), item.ID, scope)
	if err != nil {
		abortContentError(c, err)
		return
	}
	title := item.Title
	if title == "" {
		title = item.Name
	}
	metadata := opdsV2PagedMetadata(title, item.UpdatedAt, pageable, page.TotalElements)
	metadata.Description = item.Summary
	if metadata.Description == "" {
		metadata.Description = item.BooksMetadataSummary
	}
	feed := opdsV2Feed{
		Metadata: metadata, Links: append(opdsV2FeedLinks(c), opdsV2PageLinks(c, pageable, page.TotalElements)...),
		Publications: opdsV2Publications(c, page.Content),
	}
	if len(tags) > 0 {
		facet := opdsV2Facet{Metadata: opdsV2Metadata{Title: "Tag"}}
		for _, tag := range tags {
			link := opdsV2FilterLink(c, tag, "series/"+url.PathEscape(item.ID), "tag", tag)
			if tag == c.Query("tag") {
				link.Rel = "self"
			}
			facet.Links = append(facet.Links, link)
		}
		feed.Facets = []opdsV2Facet{facet}
	}
	opdsV2Write(c, opdsV2FeedMediaType, feed)
}

// BookV2 is the publication representation retained for the existing book alias.
func (h *OPDSHandler) BookV2(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	visible, ok := h.bookDtoRepo.(repository.BookVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	book, err := visible.FindVisibleByIDOrNull(c.Request.Context(), c.Param("id"), scope)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if book == nil {
		abortContentError(c, model.ErrBookNotFound)
		return
	}
	opdsV2Write(c, opdsV2PublicationMediaType, opdsV2BookPublication(c, book))
}

func (h *OPDSHandler) SearchV2(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "relevance", Direction: "ASC"})
	if !ok {
		return
	}
	query := opdsQuery(c)
	seriesConditions := []model.SeriesCond{&model.OneShotCondition{Operator: model.BooleanOp{Operator: model.OpIsFalse}}}
	bookConditions := []model.BookCond{&model.DeletedCondition{Operator: model.BooleanOp{Operator: model.OpIsFalse}}}
	for _, term := range strings.Fields(query) {
		condition := &model.TitleCondition{Operator: model.StringOp{Operator: model.OpContains, Value: term}}
		seriesConditions = append(seriesConditions, condition)
		bookConditions = append(bookConditions, condition)
	}
	series, ok := h.opdsSeriesPage(c, opdsSeriesSearch(seriesConditions...), scope, pageable)
	if !ok {
		return
	}
	// Upstream searches active titles regardless of analysis status; browsing
	// and recommendation feeds separately require READY media.
	books, ok := h.opdsBookPage(c, model.BookSearch{BookCondition: &model.BookAllOf{Conditions: bookConditions}}, scope, pageable)
	if !ok {
		return
	}
	collections, collectionTotal, ok := h.opdsV2Collections(c, scope, nil, pageable, query)
	if !ok {
		return
	}
	readLists, readListTotal, ok := h.opdsV2ReadLists(c, scope, nil, pageable, query)
	if !ok {
		return
	}
	feed := opdsV2Feed{Metadata: opdsV2Metadata{Title: "Search results", Modified: opdsV2Timestamp(time.Now())}, Links: opdsV2FeedLinks(c), Groups: make([]opdsV2Group, 0, 4)}
	maxTotal := int64(0)
	for _, result := range []struct {
		title        string
		total        int64
		navigation   []opdsV2Link
		publications []opdsV2Publication
	}{
		{"Series", series.TotalElements, opdsV2SeriesLinks(c, series.Content), nil},
		{"Books", books.TotalElements, nil, opdsV2Publications(c, books.Content)},
		{"Collections", collectionTotal, opdsV2CollectionLinks(c, collections), nil},
		{"Read Lists", readListTotal, opdsV2ReadListLinks(c, readLists), nil},
	} {
		if result.total > maxTotal {
			maxTotal = result.total
		}
		if result.total == 0 {
			continue
		}
		// Page links expose every match beyond the upstream 20-item preview.
		feed.Groups = append(feed.Groups, opdsV2Group{
			Metadata:   opdsV2PagedMetadata(result.title, "", pageable, result.total),
			Links:      opdsV2PageLinks(c, pageable, result.total),
			Navigation: result.navigation, Publications: result.publications,
		})
	}
	feed.Links = append(feed.Links, opdsV2PageLinks(c, pageable, maxTotal)...)
	opdsV2Write(c, opdsV2FeedMediaType, feed)
}

// PublishersV2 preserves the older local alias as a paged JSON navigation feed.
func (h *OPDSHandler) PublishersV2(c *gin.Context) {
	library, ok := h.opdsV2Library(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c)
	if !ok {
		return
	}
	if h.referentialRepo == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	publishers, total, err := h.referentialRepo.FindPublishersPagedWithContext(c.Request.Context(), opdsQuery(c), nil, library.Scope, pageable.Page, pageable.Size)
	if err != nil {
		abortContentError(c, err)
		return
	}
	feed := opdsV2Feed{
		Metadata: opdsV2PagedMetadata("Publishers", library.modified(), pageable, total),
		Links:    append(opdsV2FeedLinks(c), opdsV2PageLinks(c, pageable, total)...),
	}
	for _, publisher := range publishers {
		feed.Navigation = append(feed.Navigation, opdsV2FilterLink(c, publisher, library.path()+"/browse", "publisher", publisher))
	}
	opdsV2Write(c, opdsV2FeedMediaType, feed)
}

// Preserve the selected collection as [] for empty results. OPDS 2 feeds and
// groups must still declare their navigation/publication/group collection.
func (feed opdsV2Feed) MarshalJSON() ([]byte, error) {
	type wireFeed opdsV2Feed
	if feed.Navigation == nil && feed.Publications == nil && feed.Groups == nil {
		feed.Navigation = []opdsV2Link{}
	}
	return json.Marshal(struct {
		wireFeed
		Navigation   *[]opdsV2Link        `json:"navigation,omitempty"`
		Groups       *[]opdsV2Group       `json:"groups,omitempty"`
		Publications *[]opdsV2Publication `json:"publications,omitempty"`
	}{
		wireFeed: wireFeed(feed), Navigation: opdsV2OptionalSlice(feed.Navigation),
		Groups: opdsV2OptionalSlice(feed.Groups), Publications: opdsV2OptionalSlice(feed.Publications),
	})
}

func (group opdsV2Group) MarshalJSON() ([]byte, error) {
	type wireGroup opdsV2Group
	if group.Navigation == nil && group.Publications == nil {
		group.Navigation = []opdsV2Link{}
	}
	return json.Marshal(struct {
		wireGroup
		Navigation   *[]opdsV2Link        `json:"navigation,omitempty"`
		Publications *[]opdsV2Publication `json:"publications,omitempty"`
	}{
		wireGroup: wireGroup(group), Navigation: opdsV2OptionalSlice(group.Navigation),
		Publications: opdsV2OptionalSlice(group.Publications),
	})
}

func opdsV2OptionalSlice[T any](items []T) *[]T {
	if items == nil {
		return nil
	}
	return &items
}
