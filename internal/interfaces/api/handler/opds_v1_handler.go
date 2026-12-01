package handler

import (
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/opds"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	interfaceopds "github.com/ha1baraOnly/komga-next/internal/interfaces/opds"
)

func (h *OPDSHandler) Catalog(c *gin.Context) {
	prefix := opdsRoutePrefix(c)
	feed := opdsV1Feed(c, "Komga OPDS catalog", opds.MimeTypeOPDSNav, "")
	feed.AddLink("alternate", strings.TrimSuffix(prefix, "/v1.2")+"/v2/catalog", "application/opds+json")
	items := []struct{ id, title, route, mediaType string }{
		{"keepReading", "Keep Reading", "/keep-reading", opds.MimeTypeOPDSAcq},
		{"onDeck", "On Deck", "/ondeck", opds.MimeTypeOPDSAcq},
		{"allSeries", "All series", "/series", opds.MimeTypeOPDSNav},
		{"latestSeries", "Latest series", "/series/latest", opds.MimeTypeOPDSNav},
		{"latestBooks", "Latest books", "/books/latest", opds.MimeTypeOPDSAcq},
		{"allLibraries", "All libraries", "/libraries", opds.MimeTypeOPDSNav},
		{"collections", "Collections", "/collections", opds.MimeTypeOPDSNav},
		{"readlists", "Read lists", "/readlists", opds.MimeTypeOPDSNav},
		{"publishers", "Publishers", "/publishers", opds.MimeTypeOPDSNav},
	}
	for _, item := range items {
		entry := opds.NewEntry(item.id, item.title)
		entry.AddLink(opds.RelSubsection, prefix+item.route, item.mediaType)
		feed.AddEntry(entry)
	}
	writeOPDSV1(c, feed, opds.MimeTypeOPDSNav)
}

func (h *OPDSHandler) Libraries(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	if h.libraryService == nil {
		abortContentError(c, model.ErrServiceNotAvailable)
		return
	}
	libraries, err := h.libraryService.FindAll(c.Request.Context())
	if err != nil {
		abortContentError(c, err)
		return
	}
	visible := make([]*model.Library, 0, len(libraries))
	for _, library := range libraries {
		if library != nil && opdsLibraryAllowed(scope, library.ID) {
			visible = append(visible, library)
		}
	}
	sort.SliceStable(visible, func(i, j int) bool {
		if visible[i].Name == visible[j].Name {
			return visible[i].ID < visible[j].ID
		}
		return strings.ToLower(visible[i].Name) < strings.ToLower(visible[j].Name)
	})
	prefix := opdsRoutePrefix(c)
	feed := opdsV1Feed(c, "Libraries", opds.MimeTypeOPDSNav, prefix+"/catalog")
	for _, library := range visible {
		entry := opds.NewEntry(library.ID, library.Name)
		entry.AddLink(opds.RelSubsection, prefix+"/libraries/"+url.PathEscape(library.ID), opds.MimeTypeOPDSNav)
		feed.AddEntry(entry)
	}
	writeOPDSV1(c, feed, opds.MimeTypeOPDSNav)
}

func (h *OPDSHandler) LibrarySeries(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	id := c.Param("id")
	if !opdsLibraryAllowed(scope, id) {
		middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
		return
	}
	if h.libraryService == nil {
		abortContentError(c, model.ErrServiceNotAvailable)
		return
	}
	library, err := h.libraryService.FindByID(c.Request.Context(), id)
	if errors.Is(err, model.ErrLibraryNotFound) || (err == nil && library == nil) {
		middleware.AbortWithError(c, http.StatusNotFound, "Library not found")
		return
	}
	if err != nil {
		abortContentError(c, err)
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "metadata.titleSort", Direction: "ASC"})
	if !ok {
		return
	}
	scope.LibraryIDs = []string{id}
	page, ok := h.opdsSeriesPage(c, opdsSeriesSearch(), scope, pageable)
	if !ok {
		return
	}
	h.writeOPDSSeries(c, library.Name, opdsRoutePrefix(c)+"/libraries", page, pageable)
}

func (h *OPDSHandler) SeriesBooks(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	visible, ok := h.seriesDtoRepo.(repository.SeriesVisibilityRepository)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	id := c.Param("id")
	series, err := visible.FindVisibleByIDOrNull(c.Request.Context(), id, scope)
	if err != nil {
		abortContentError(c, err)
		return
	}
	if series == nil {
		abortContentError(c, model.ErrSeriesNotFound)
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "metadata.numberSort", Direction: "ASC"})
	if !ok {
		return
	}
	search := opdsBookSearch(&model.SeriesIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: id}})
	page, ok := h.opdsBookPage(c, search, scope, pageable)
	if !ok {
		return
	}
	title := series.Title
	if title == "" {
		title = series.Name
	}
	h.writeOPDSBooks(c, title, opdsRoutePrefix(c)+"/libraries/"+url.PathEscape(series.LibraryID), page, pageable, false)
}

// BookEntry is the local single-entry extension; its MIME type describes an
// Atom entry, so serialize an entry root rather than a one-item feed.
func (h *OPDSHandler) BookEntry(c *gin.Context) {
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
	entry := opdsV1BookEntry(c, *book, false)
	entry.AddLink(opds.RelSelf, c.Request.URL.RequestURI(), opds.MimeTypeOPDSEntry)
	document := struct {
		XMLName  xml.Name `xml:"entry"`
		XMLNS    string   `xml:"xmlns,attr"`
		XMLNSPSE string   `xml:"xmlns:pse,attr"`
		opds.Entry
	}{XMLNS: "http://www.w3.org/2005/Atom", XMLNSPSE: "http://vaemendis.net/opds-pse/ns", Entry: entry}
	data, err := xml.MarshalIndent(document, "", "  ")
	if err != nil {
		abortContentError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-cache")
	c.Data(http.StatusOK, opds.MimeTypeOPDSEntry, data)
}

func (h *OPDSHandler) Publishers(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	if h.referentialRepo == nil {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	pageable, ok := opdsPageable(c)
	if !ok {
		return
	}
	items, total, err := h.referentialRepo.FindPublishersPagedWithContext(c.Request.Context(), opdsQuery(c), nil, scope, pageable.Page, pageable.Size)
	if err != nil {
		abortContentError(c, err)
		return
	}
	prefix := opdsRoutePrefix(c)
	feed := opdsV1Feed(c, "All publishers", opds.MimeTypeOPDSNav, prefix+"/catalog")
	opdsV1Pages(c, feed, pageable, total, opds.MimeTypeOPDSNav)
	for _, publisher := range items {
		entry := opds.NewEntry("publisher:"+publisher, publisher)
		entry.AddLink(opds.RelSubsection, prefix+"/series?publisher="+url.QueryEscape(publisher), opds.MimeTypeOPDSNav)
		feed.AddEntry(entry)
	}
	writeOPDSV1(c, feed, opds.MimeTypeOPDSNav)
}

func (h *OPDSHandler) Collections(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	visible, ok := h.collectionService.(service.CollectionVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	pageable, ok := opdsPageable(c)
	if !ok {
		return
	}
	items, total, err := visible.FindAllVisible(c.Request.Context(), opdsQuery(c), pageable.Page, pageable.Size, scope, nil)
	if err != nil {
		abortContentError(c, err)
		return
	}
	prefix := opdsRoutePrefix(c)
	feed := opdsV1Feed(c, "Collections", opds.MimeTypeOPDSNav, prefix+"/catalog")
	opdsV1Pages(c, feed, pageable, total, opds.MimeTypeOPDSNav)
	for _, item := range items {
		if item == nil {
			continue
		}
		entry := opds.NewEntry(item.ID, item.Name)
		entry.AddLink(opds.RelSubsection, prefix+"/collections/"+url.PathEscape(item.ID), opds.MimeTypeOPDSNav)
		feed.AddEntry(entry)
	}
	writeOPDSV1(c, feed, opds.MimeTypeOPDSNav)
}

func (h *OPDSHandler) CollectionSeries(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	visible, ok := h.collectionService.(service.CollectionVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	id := c.Param("id")
	item, err := visible.FindVisibleByID(c.Request.Context(), id, scope)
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
	search := opdsSeriesSearch(&model.CollectionIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: id}})
	page, ok := h.opdsSeriesPage(c, search, scope, pageable)
	if !ok {
		return
	}
	h.writeOPDSSeries(c, item.Name, opdsRoutePrefix(c)+"/collections", page, pageable)
}

func (h *OPDSHandler) ReadLists(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	visible, ok := h.readListService.(service.ReadListVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	pageable, ok := opdsPageable(c)
	if !ok {
		return
	}
	items, total, err := visible.FindAllVisible(c.Request.Context(), opdsQuery(c), pageable.Page, pageable.Size, scope, nil)
	if err != nil {
		abortContentError(c, err)
		return
	}
	prefix := opdsRoutePrefix(c)
	feed := opdsV1Feed(c, "Read lists", opds.MimeTypeOPDSNav, prefix+"/catalog")
	opdsV1Pages(c, feed, pageable, total, opds.MimeTypeOPDSNav)
	for _, item := range items {
		if item == nil {
			continue
		}
		entry := opds.NewEntry(item.ID, item.Name)
		entry.Summary = item.Summary
		entry.AddLink(opds.RelSubsection, prefix+"/readlists/"+url.PathEscape(item.ID), opds.MimeTypeOPDSAcq)
		feed.AddEntry(entry)
	}
	writeOPDSV1(c, feed, opds.MimeTypeOPDSNav)
}

func (h *OPDSHandler) ReadListBooks(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	visible, ok := h.readListService.(service.ReadListVisibilityService)
	if !ok {
		abortContentError(c, model.ErrAuthorizationUnavailable)
		return
	}
	id := c.Param("id")
	item, err := visible.FindVisibleByID(c.Request.Context(), id, scope)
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
	search := opdsBookSearch(&model.ReadListIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: id}})
	page, ok := h.opdsBookPage(c, search, scope, pageable)
	if !ok {
		return
	}
	h.writeOPDSBooks(c, item.Name, opdsRoutePrefix(c)+"/readlists", page, pageable, true)
}

func (h *OPDSHandler) LatestSeries(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "lastModified", Direction: "DESC"})
	if !ok {
		return
	}
	page, ok := h.opdsSeriesPage(c, opdsSeriesSearch(), scope, pageable)
	if !ok {
		return
	}
	h.writeOPDSSeries(c, "Latest series", opdsRoutePrefix(c)+"/catalog", page, pageable)
}

func (h *OPDSHandler) LatestBooks(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "createdDate", Direction: "DESC"})
	if !ok {
		return
	}
	page, ok := h.opdsBookPage(c, opdsBookSearch(), scope, pageable)
	if !ok {
		return
	}
	h.writeOPDSBooks(c, "Latest Books", opdsRoutePrefix(c)+"/catalog", page, pageable, true)
}

func (h *OPDSHandler) KeepReading(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: "readProgress.readDate", Direction: "DESC"})
	if !ok {
		return
	}
	search := opdsBookSearch(&model.ReadStatusCondition{Operator: model.EqualityOp[model.ReadStatus]{Operator: model.OpIs, Value: model.ReadStatusInProgress}})
	page, ok := h.opdsBookPage(c, search, scope, pageable)
	if !ok {
		return
	}
	h.writeOPDSBooks(c, "Keep Reading", opdsRoutePrefix(c)+"/catalog", page, pageable, true)
}

func (h *OPDSHandler) OnDeck(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	pageable, ok := opdsPageable(c)
	if !ok {
		return
	}
	page, ok := h.opdsOnDeckPage(c, scope, pageable)
	if !ok {
		return
	}
	h.writeOPDSBooks(c, "On Deck", opdsRoutePrefix(c)+"/catalog", page, pageable, true)
}

// Search is the OPDS 1.2 series navigation feed, with or without a search term.
func (h *OPDSHandler) Search(c *gin.Context) {
	scope, ok := h.opdsSearchContext(c)
	if !ok {
		return
	}
	query := opdsQuery(c)
	sortBy := "metadata.titleSort"
	title := "All series"
	if query != "" {
		sortBy, title = "relevance", "Search Results"
	}
	pageable, ok := opdsPageable(c, model.Sort{Property: sortBy, Direction: "ASC"})
	if !ok {
		return
	}
	conditions := make([]model.SeriesCond, 0, 1)
	if publishers := c.QueryArray("publisher"); len(publishers) > 0 {
		any := make([]model.SeriesCond, 0, len(publishers))
		for _, publisher := range publishers {
			any = append(any, &model.PublisherCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: publisher}})
		}
		conditions = append(conditions, &model.SeriesAnyOf{Conditions: any})
	}
	search := opdsSeriesSearch(conditions...)
	search.FullTextSearch = query
	page, ok := h.opdsSeriesPage(c, search, scope, pageable)
	if !ok {
		return
	}
	h.writeOPDSSeries(c, title, opdsRoutePrefix(c)+"/catalog", page, pageable)
}

func (h *OPDSHandler) OpenSearch(c *gin.Context) {
	prefix := opdsRoutePrefix(c)
	template := getBaseURL(c) + prefix + "/series?search={searchTerms}"
	mediaType := opds.MimeTypeOPDSNav
	if strings.HasSuffix(prefix, "/v2") {
		template = getBaseURL(c) + prefix + "/search?q={searchTerms}"
		mediaType = "application/opds+json"
	}
	desc := interfaceopds.NewOpenSearchDescription("Search", "Search for series", template)
	desc.URL.Type = mediaType
	data, err := desc.ToXML()
	if err != nil {
		abortContentError(c, err)
		return
	}
	c.Data(http.StatusOK, opds.MimeTypeOpenSearch, data)
}

func opdsV1Feed(c *gin.Context, title, mediaType, up string) *opds.Feed {
	prefix := opdsRoutePrefix(c)
	feed := opds.NewFeed(getBaseURL(c)+c.Request.URL.RequestURI(), title)
	feed.AddLink(opds.RelSelf, c.Request.URL.RequestURI(), mediaType)
	feed.AddLink(opds.RelStart, prefix+"/catalog", opds.MimeTypeOPDSNav)
	feed.AddLink(opds.RelSearch, prefix+"/search", opds.MimeTypeOpenSearch)
	if up != "" {
		feed.AddLink(opds.RelUp, up, opds.MimeTypeOPDSNav)
	}
	return feed
}

func opdsV1Pages(c *gin.Context, feed *opds.Feed, pageable model.Pageable, total int64, mediaType string) {
	last := 0
	if total > 0 {
		last = int((total - 1) / int64(pageable.Size))
	}
	feed.AddLink(opds.RelFirst, opdsPageURL(c, 0, pageable.Size), mediaType)
	feed.AddLink(opds.RelLast, opdsPageURL(c, last, pageable.Size), mediaType)
	if pageable.Page > 0 {
		feed.AddLink(opds.RelPrev, opdsPageURL(c, pageable.Page-1, pageable.Size), mediaType)
	}
	if pageable.Page < last {
		feed.AddLink(opds.RelNext, opdsPageURL(c, pageable.Page+1, pageable.Size), mediaType)
	}
}

func (h *OPDSHandler) writeOPDSSeries(c *gin.Context, title, up string, page *model.Page[repository.SeriesDTO], pageable model.Pageable) {
	feed := opdsV1Feed(c, title, opds.MimeTypeOPDSNav, up)
	opdsV1Pages(c, feed, pageable, page.TotalElements, opds.MimeTypeOPDSNav)
	for _, item := range page.Content {
		title := item.Title
		if title == "" {
			title = item.Name
		}
		entry := opds.NewEntry(item.ID, title)
		if item.UpdatedAt != "" {
			entry.Updated = item.UpdatedAt
		}
		entry.AddLink(opds.RelSubsection, opdsRoutePrefix(c)+"/series/"+url.PathEscape(item.ID), opds.MimeTypeOPDSAcq)
		feed.AddEntry(entry)
	}
	writeOPDSV1(c, feed, opds.MimeTypeOPDSNav)
}

func (h *OPDSHandler) writeOPDSBooks(c *gin.Context, title, up string, page *model.Page[repository.BookDTO], pageable model.Pageable, prependSeries bool) {
	feed := opdsV1Feed(c, title, opds.MimeTypeOPDSAcq, up)
	opdsV1Pages(c, feed, pageable, page.TotalElements, opds.MimeTypeOPDSAcq)
	for _, book := range page.Content {
		feed.AddEntry(opdsV1BookEntry(c, book, prependSeries))
	}
	writeOPDSV1(c, feed, opds.MimeTypeOPDSAcq)
}

func opdsV1BookEntry(c *gin.Context, book repository.BookDTO, prependSeries bool) opds.Entry {
	title := book.Title
	if title == "" {
		title = book.Name
	}
	if prependSeries && book.SeriesTitle != "" {
		title = book.SeriesTitle + " " + strconv.FormatFloat(book.Number, 'f', -1, 64) + ": " + title
	}
	entry := opds.NewEntry(book.ID, title)
	if book.UpdatedAt != "" {
		entry.Updated = book.UpdatedAt
	}
	entry.Summary = book.Summary
	entry.Content = &opds.Content{Type: "text", Value: fmt.Sprintf("%s - %d bytes", strings.TrimPrefix(strings.ToLower(path.Ext(book.URL)), "."), book.FileSize)}
	for _, author := range book.Authors {
		entry.Author = append(entry.Author, opds.Author{Name: author.Name})
	}
	prefix := opdsRoutePrefix(c) + "/books/" + url.PathEscape(book.ID)
	entry.AddLink(opds.RelThumbnail, prefix+"/thumbnail/small", opds.MimeTypeJPEG)
	entry.AddLink(opds.RelImage, prefix+"/thumbnail", opds.MimeTypeJPEG)
	mediaType := book.MediaType
	if mediaType == "" {
		mediaType = getMimeType(book.URL)
	}
	filename := strings.ReplaceAll(path.Base(book.URL), ";", "")
	if filename == "." || filename == "/" || filename == "" {
		filename = book.Name
	}
	entry.AddLink(opds.RelAcquisition, prefix+"/file/"+url.PathEscape(filename), mediaType)
	if book.PageCount > 0 && (mediaType != opds.MimeTypeEPUB || book.EpubDivinaCompatible) {
		// The DTO already contains page counts and EPUB compatibility. Advertising
		// explicit JPEG conversion avoids fetching every media row to inspect
		// mixed image formats and gives PSE clients a guaranteed supported format.
		entry.AddPSELink(prefix+"/pages/{pageNumber}?convert=jpeg", book.PageCount, 0)
		link := &entry.Links[len(entry.Links)-1]
		if book.ReadProgress != nil {
			link.PSELastRead = book.ReadProgress.Page
			link.PSELastReadDate = book.ReadProgress.ReadDate
		}
	}
	return entry
}

func writeOPDSV1(c *gin.Context, feed *opds.Feed, mediaType string) {
	data, err := feed.ToXML()
	if err != nil {
		abortContentError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-cache")
	c.Data(http.StatusOK, mediaType, data)
}
