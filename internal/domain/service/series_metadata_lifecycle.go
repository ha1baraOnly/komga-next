package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata"
	"github.com/ha1baraOnly/komga-next/pkg/validation"
)

// SeriesMetadataLifecycle 系列元数据生命周期服务
type SeriesMetadataLifecycle struct {
	seriesRepo         repository.SeriesRepository
	bookMetadataRepo   repository.BookMetadataRepository
	bookRepo           repository.BookRepository
	libraryRepo        repository.LibraryRepository
	mediaRepo          repository.MediaRepository
	metadataAggregator *MetadataAggregator
	eventBus           *events.EventBus
	comicInfoReader    func(string) (*metadata.ComicInfo, error)
}

// ComputedSeriesMetadata is the read-only output of a complete refresh pass.
// Patches are ordered aggregation, ComicInfo, EPUB, then Mylar. The caller must
// apply them to current, locked metadata in its fenced final transaction.
type ComputedSeriesMetadata struct {
	Series          *model.Series
	Aggregation     *model.BookMetadataAggregation
	Patches         []*model.SeriesMetadataPatch
	Collections     []string
	ActiveBookCount int
}

// SeriesMetadataLifecycleOption configures optional provider-backed refresh sources.
type SeriesMetadataLifecycleOption func(*SeriesMetadataLifecycle)

// WithSeriesMetadataComicInfoReader lets a refresh attempt use an instance
// reader, including fixture readers that count archive opens.
func WithSeriesMetadataComicInfoReader(reader func(string) (*metadata.ComicInfo, error)) SeriesMetadataLifecycleOption {
	return func(s *SeriesMetadataLifecycle) {
		if reader != nil {
			s.comicInfoReader = reader
		}
	}
}

// WithSeriesMetadataProviderRepositories enables series metadata import from book-side providers.
func WithSeriesMetadataProviderRepositories(
	libraryRepo repository.LibraryRepository,
	mediaRepo repository.MediaRepository,
) SeriesMetadataLifecycleOption {
	return func(s *SeriesMetadataLifecycle) {
		s.libraryRepo = libraryRepo
		s.mediaRepo = mediaRepo
	}
}

// NewSeriesMetadataLifecycle 创建系列元数据生命周期服务
func NewSeriesMetadataLifecycle(
	seriesRepo repository.SeriesRepository,
	bookMetadataRepo repository.BookMetadataRepository,
	bookRepo repository.BookRepository,
	metadataAggregator *MetadataAggregator,
	eventBus *events.EventBus,
	opts ...SeriesMetadataLifecycleOption,
) *SeriesMetadataLifecycle {
	lifecycle := &SeriesMetadataLifecycle{
		seriesRepo:         seriesRepo,
		bookMetadataRepo:   bookMetadataRepo,
		bookRepo:           bookRepo,
		metadataAggregator: metadataAggregator,
		eventBus:           eventBus,
		comicInfoReader:    metadata.ReadComicInfoFromZip,
	}
	for _, opt := range opts {
		opt(lifecycle)
	}
	return lifecycle
}

// ComputeRefresh reads each source set once and performs no derived writes.
func (s *SeriesMetadataLifecycle) ComputeRefresh(ctx context.Context, seriesID string) (*ComputedSeriesMetadata, error) {
	result, books, err := s.computeAggregationRefresh(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	if s.libraryRepo != nil {
		if err := s.appendProviderRefreshPatches(ctx, result, books); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (s *SeriesMetadataLifecycle) computeAggregationRefresh(
	ctx context.Context, seriesID string,
) (*ComputedSeriesMetadata, []*model.Book, error) {
	series, err := s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return nil, nil, fmt.Errorf("load series %s: %w", seriesID, err)
	}
	if series == nil {
		return nil, nil, model.ErrSeriesNotFound
	}

	books, err := s.loadComputedActiveBooksWithMetadata(ctx, seriesID)
	if err != nil {
		return nil, nil, fmt.Errorf("load active books for series %s: %w", seriesID, err)
	}
	aggregated := s.aggregateSeriesBookMetadata(books)
	result := &ComputedSeriesMetadata{
		Series: series,
		Aggregation: &model.BookMetadataAggregation{
			SeriesID:      seriesID,
			Authors:       aggregated.Authors,
			Tags:          aggregated.Tags,
			Summary:       aggregated.Summary,
			SummaryNumber: aggregated.SummaryNumber,
			ReleaseDate:   aggregated.ReleaseDate,
		},
		Patches:         []*model.SeriesMetadataPatch{buildSeriesMetadataPatchFromAggregation(aggregated, len(books))},
		ActiveBookCount: len(books),
	}
	if len(books) == 0 {
		result.Patches[0] = buildEmptySeriesMetadataPatch()
	}
	return result, books, nil
}

func (s *SeriesMetadataLifecycle) appendProviderRefreshPatches(
	ctx context.Context, result *ComputedSeriesMetadata, books []*model.Book,
) error {
	library, err := s.libraryRepo.FindByID(ctx, result.Series.LibraryID)
	if err != nil {
		return fmt.Errorf("load library %s: %w", result.Series.LibraryID, err)
	}
	if library == nil {
		return model.ErrLibraryNotFound
	}

	comicSeries := enabledByDefault(library.ImportComicInfoSeries)
	comicCollections := enabledByDefault(library.ImportComicInfoCollection)
	epubSeries := enabledByDefault(library.ImportEpubSeries)
	if len(books) > 0 && (comicSeries || comicCollections || epubSeries) {
		if s.mediaRepo == nil {
			return fmt.Errorf("media repository unavailable for series %s provider refresh", result.Series.ID)
		}
		bookIDs := make([]string, 0, len(books))
		for _, book := range books {
			bookIDs = append(bookIDs, book.ID)
		}
		mediaTypes, err := s.mediaRepo.FindMediaTypesByBookIDs(ctx, bookIDs)
		if err != nil {
			return fmt.Errorf("load media types for series %s: %w", result.Series.ID, err)
		}
		if err := s.appendComicInfoRefreshPatches(ctx, result, books, mediaTypes,
			library, comicSeries, comicCollections); err != nil {
			return err
		}
		if epubSeries {
			if err := appendEpubRefreshPatches(ctx, result, books, mediaTypes); err != nil {
				return err
			}
		}
	}
	return appendMylarRefreshPatch(result, library)
}

func (s *SeriesMetadataLifecycle) appendComicInfoRefreshPatches(
	ctx context.Context, result *ComputedSeriesMetadata, books []*model.Book,
	mediaTypes map[string]string, library *model.Library, comicSeries, comicCollections bool,
) error {
	if !comicSeries && !comicCollections {
		return nil
	}
	patches, err := computeComicInfoSeriesPatches(ctx, books, mediaTypes,
		enabledByDefault(library.ImportComicInfoSeriesAppendVolume), s.comicInfoReader)
	if err != nil {
		return err
	}
	if len(patches) == 0 {
		return nil
	}
	if comicSeries {
		result.Patches = append(result.Patches, aggregateSeriesMetadataPatches(patches))
	}
	if comicCollections {
		result.Collections = unionSeriesPatchStrings(patches, func(p *SeriesMetadataPatch) []string { return p.Collections })
	}
	return nil
}

func appendEpubRefreshPatches(
	ctx context.Context, result *ComputedSeriesMetadata, books []*model.Book, mediaTypes map[string]string,
) error {
	patches, err := computeEpubSeriesPatches(ctx, books, mediaTypes)
	if err != nil {
		return err
	}
	if len(patches) > 0 {
		result.Patches = append(result.Patches, aggregateSeriesMetadataPatches(patches))
	}
	return nil
}

func appendMylarRefreshPatch(result *ComputedSeriesMetadata, library *model.Library) error {
	if !enabledByDefault(library.ImportMylarSeries) || result.Series.OneShot {
		return nil
	}
	mylar, err := metadata.NewMylarProvider().GetSeriesMetadata(result.Series.Path())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read Mylar series metadata from %s: %w", result.Series.Path(), err)
	}
	if err == nil {
		patch := seriesMetadataPatchFromMylar(mylar)
		if result.ActiveBookCount == 0 {
			// A retained sidecar cannot restore a stale count after the last book disappears.
			patch.TotalBookCount = nil
		}
		if seriesMetadataPatchHasContent(patch) {
			result.Patches = append(result.Patches, patch)
		}
	}
	return nil
}

func (s *SeriesMetadataLifecycle) loadComputedActiveBooksWithMetadata(ctx context.Context, seriesID string) ([]*model.Book, error) {
	books, err := s.bookRepo.FindAllBySeriesID(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	books = filterActiveBooks(books)
	if len(books) == 0 {
		return books, nil
	}
	sort.SliceStable(books, func(i, j int) bool {
		if books[i].Number == books[j].Number {
			return books[i].ID < books[j].ID
		}
		return books[i].Number < books[j].Number
	})
	bookIDs := make([]string, 0, len(books))
	for _, book := range books {
		bookIDs = append(bookIDs, book.ID)
	}
	metadataList, err := s.bookMetadataRepo.FindAllByBookIDs(ctx, bookIDs)
	if err != nil {
		return nil, err
	}
	metadataByBookID := make(map[string]*model.BookMetadata, len(metadataList))
	for _, bookMetadata := range metadataList {
		metadataByBookID[bookMetadata.BookID] = bookMetadata
	}
	for _, book := range books {
		book.Metadata = metadataByBookID[book.ID]
	}
	return books, nil
}

// PublishRefreshResult emits the existing series notification after a changed commit.
func (s *SeriesMetadataLifecycle) PublishRefreshResult(ctx context.Context, series *model.Series) {
	if s.eventBus != nil && series != nil {
		s.eventBus.Publish(ctx, model.SeriesUpdatedEvent(series))
	}
}

func computeComicInfoSeriesPatches(ctx context.Context, books []*model.Book, mediaTypes map[string]string,
	appendVolume bool, read func(string) (*metadata.ComicInfo, error)) ([]*SeriesMetadataPatch, error) {
	patches := make([]*SeriesMetadataPatch, 0)
	for _, book := range books {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !isComicInfoZipMediaType(mediaTypes[book.ID]) {
			continue
		}
		info, err := read(book.Path())
		if err != nil {
			return nil, fmt.Errorf("read series ComicInfo.xml from book %s: %w", book.ID, err)
		}
		if info != nil {
			if patch := seriesMetadataPatchFromComicInfo(info, appendVolume); seriesMetadataPatchHasContent(patch) {
				patches = append(patches, patch)
			}
		}
	}
	return patches, nil
}

func computeEpubSeriesPatches(ctx context.Context, books []*model.Book, mediaTypes map[string]string) ([]*SeriesMetadataPatch, error) {
	patches := make([]*SeriesMetadataPatch, 0)
	for _, book := range books {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !isEpubMediaType(mediaTypes[book.ID]) {
			continue
		}
		info, err := metadata.ReadEpubMetadata(book.Path())
		if err != nil {
			return nil, fmt.Errorf("read series EPUB metadata from book %s: %w", book.ID, err)
		}
		if info != nil {
			if patch := seriesMetadataPatchFromEpub(info); seriesMetadataPatchHasContent(patch) {
				patches = append(patches, patch)
			}
		}
	}
	return patches, nil
}

func filterActiveBooks(books []*model.Book) []*model.Book {
	activeBooks := make([]*model.Book, 0, len(books))
	for _, book := range books {
		if book.DeletedDate == nil {
			activeBooks = append(activeBooks, book)
		}
	}
	return activeBooks
}

func (s *SeriesMetadataLifecycle) aggregateSeriesBookMetadata(books []*model.Book) *AggregatedMetadata {
	bookValues := make([]model.Book, len(books))
	for i, b := range books {
		bookValues[i] = *b
	}
	return s.metadataAggregator.AggregateFromBooks(bookValues)
}

func buildSeriesMetadataPatchFromAggregation(aggregated *AggregatedMetadata, totalBookCount int) *SeriesMetadataPatch {
	patch := &SeriesMetadataPatch{
		TotalBookCount: &totalBookCount,
	}

	if len(aggregated.Genres) > 0 {
		patch.Genres = aggregated.Genres
	}
	if len(aggregated.Tags) > 0 {
		patch.Tags = aggregated.Tags
	}
	if aggregated.Publisher != "" {
		patch.Publisher = &aggregated.Publisher
	}
	if aggregated.AgeRating != nil {
		patch.AgeRating = aggregated.AgeRating
	}
	if aggregated.Summary != "" {
		patch.Summary = &aggregated.Summary
	}
	if len(aggregated.Languages) > 0 {
		patch.Language = &aggregated.Languages[0]
	}

	return patch
}

func buildEmptySeriesMetadataPatch() *SeriesMetadataPatch {
	empty := ""
	zero := 0
	return &SeriesMetadataPatch{
		Publisher:      &empty,
		Summary:        &empty,
		Language:       &empty,
		TotalBookCount: &zero,
		ClearAgeRating: true,
		Genres:         []string{},
		Tags:           []string{},
	}
}

func seriesMetadataPatchFromComicInfo(c *metadata.ComicInfo, appendVolumeToTitle bool) *SeriesMetadataPatch {
	patch := &SeriesMetadataPatch{}

	if title := computeComicInfoSeriesTitle(c.Series, optionalInt(c.Volume), appendVolumeToTitle); title != "" {
		patch.Title = &title
		patch.TitleSort = &title
	}
	if readingDirection := readingDirectionFromComicInfoManga(c.Manga); readingDirection != nil {
		patch.ReadingDirection = readingDirection
	}
	if publisher := strings.TrimSpace(c.Publisher); publisher != "" {
		patch.Publisher = &publisher
	}
	if ageRating := c.GetAgeRating(); ageRating != nil {
		patch.AgeRating = ageRating
	}
	if language := validMetadataLanguage(c.LanguageISO); language != "" {
		patch.Language = &language
	}
	if genres := comicInfoList(c.Genre); len(genres) > 0 {
		patch.Genres = genres
	}
	if count := optionalInt(c.Count); count != nil {
		patch.TotalBookCount = count
	}
	if collections := comicInfoList(c.SeriesGroup); len(collections) > 0 {
		patch.Collections = collections
	}

	return patch
}

func seriesMetadataPatchFromEpub(e *metadata.EpubMetadata) *SeriesMetadataPatch {
	patch := &SeriesMetadataPatch{}

	if title := strings.TrimSpace(e.Series); title != "" {
		patch.Title = &title
		patch.TitleSort = &title
	}
	if publisher := strings.TrimSpace(e.Publisher); publisher != "" {
		patch.Publisher = &publisher
	}
	if language := validMetadataLanguage(e.Language); language != "" {
		patch.Language = &language
	}
	if genres := epubSubjects(e.Subject); len(genres) > 0 {
		patch.Genres = genres
	}
	if readingDirection := readingDirectionFromEpub(e.ReadingDirection); readingDirection != nil {
		patch.ReadingDirection = readingDirection
	}

	return patch
}

func seriesMetadataPatchFromMylar(mylar *model.MylarSeriesMetadata) *SeriesMetadataPatch {
	patch := &SeriesMetadataPatch{}
	if mylar == nil {
		return patch
	}

	if title := strings.TrimSpace(metadata.MylarSeriesTitle(mylar)); title != "" {
		patch.Title = &title
		patch.TitleSort = &title
	}
	if status, ok := mylarStatusToSeriesStatus(mylar.Status); ok {
		patch.Status = &status
	}
	if summary := strings.TrimSpace(mylar.Description); summary != "" {
		patch.Summary = &summary
	}
	if publisher := strings.TrimSpace(mylar.Publisher); publisher != "" {
		patch.Publisher = &publisher
	}
	if ageRating := mylarAgeRating(mylar.AgeRating); ageRating != nil {
		patch.AgeRating = ageRating
	}
	if mylar.TotalIssues > 0 {
		total := mylar.TotalIssues
		patch.TotalBookCount = &total
	}

	return patch
}

func mylarStatusToSeriesStatus(status string) (model.SeriesStatus, bool) {
	switch strings.TrimSpace(status) {
	case "Continuing":
		return model.SeriesStatusOngoing, true
	case "Ended":
		return model.SeriesStatusEnded, true
	default:
		return "", false
	}
}

func mylarAgeRating(rating string) *int {
	var ageRating int
	switch strings.TrimSpace(rating) {
	case "All":
		ageRating = 0
	case "9+":
		ageRating = 9
	case "12+":
		ageRating = 12
	case "15+":
		ageRating = 15
	case "17+":
		ageRating = 17
	case "Adult":
		ageRating = 18
	default:
		return nil
	}
	return &ageRating
}

func computeComicInfoSeriesTitle(series string, volume *int, appendVolumeToTitle bool) string {
	title := strings.TrimSpace(series)
	if title == "" {
		return ""
	}
	if appendVolumeToTitle && volume != nil && *volume != 1 {
		return fmt.Sprintf("%s (%d)", title, *volume)
	}
	return title
}

func readingDirectionFromComicInfoManga(manga string) *model.ReadingDirection {
	switch strings.TrimSpace(manga) {
	case "No":
		readingDirection := model.ReadingDirectionLeftToRight
		return &readingDirection
	case "YesAndRightToLeft":
		readingDirection := model.ReadingDirectionRightToLeft
		return &readingDirection
	default:
		return nil
	}
}

func validMetadataLanguage(language string) string {
	normalized := validation.NormalizeBCP47(strings.TrimSpace(language))
	if normalized == "" || !validation.IsValidBCP47(normalized) {
		return ""
	}
	return normalized
}

func epubSubjects(subjects []string) []string {
	result := make([]string, 0, len(subjects))
	seen := make(map[string]struct{}, len(subjects))
	for _, subject := range subjects {
		item := strings.TrimSpace(subject)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

func readingDirectionFromEpub(direction string) *model.ReadingDirection {
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "ltr":
		readingDirection := model.ReadingDirectionLeftToRight
		return &readingDirection
	case "rtl":
		readingDirection := model.ReadingDirectionRightToLeft
		return &readingDirection
	default:
		return nil
	}
}

func comicInfoList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

func aggregateSeriesMetadataPatches(patches []*SeriesMetadataPatch) *SeriesMetadataPatch {
	patch := &SeriesMetadataPatch{
		Title:            mostFrequentSeriesPatchValue(patches, func(p *SeriesMetadataPatch) *string { return p.Title }),
		TitleSort:        mostFrequentSeriesPatchValue(patches, func(p *SeriesMetadataPatch) *string { return p.TitleSort }),
		Status:           mostFrequentSeriesPatchValue(patches, func(p *SeriesMetadataPatch) *model.SeriesStatus { return p.Status }),
		ReadingDirection: mostFrequentSeriesPatchValue(patches, func(p *SeriesMetadataPatch) *model.ReadingDirection { return p.ReadingDirection }),
		Publisher:        mostFrequentSeriesPatchValue(patches, func(p *SeriesMetadataPatch) *string { return p.Publisher }),
		Language:         mostFrequentSeriesPatchValue(patches, func(p *SeriesMetadataPatch) *string { return p.Language }),
		AgeRating:        maxSeriesPatchIntValue(patches, func(p *SeriesMetadataPatch) *int { return p.AgeRating }),
		TotalBookCount:   maxSeriesPatchIntValue(patches, func(p *SeriesMetadataPatch) *int { return p.TotalBookCount }),
		Genres:           unionSeriesPatchStrings(patches, func(p *SeriesMetadataPatch) []string { return p.Genres }),
		Collections:      unionSeriesPatchStrings(patches, func(p *SeriesMetadataPatch) []string { return p.Collections }),
	}
	return patch
}

func mostFrequentSeriesPatchValue[T comparable](
	patches []*SeriesMetadataPatch,
	get func(*SeriesMetadataPatch) *T,
) *T {
	counts := make(map[T]int)
	order := make([]T, 0)
	for _, patch := range patches {
		if patch == nil {
			continue
		}
		value := get(patch)
		if value == nil {
			continue
		}
		if _, ok := counts[*value]; !ok {
			order = append(order, *value)
		}
		counts[*value]++
	}
	if len(order) == 0 {
		return nil
	}

	selected := order[0]
	selectedCount := counts[selected]
	for _, value := range order[1:] {
		if counts[value] > selectedCount {
			selected = value
			selectedCount = counts[value]
		}
	}
	return &selected
}

func maxSeriesPatchIntValue(
	patches []*SeriesMetadataPatch,
	get func(*SeriesMetadataPatch) *int,
) *int {
	var max *int
	for _, patch := range patches {
		if patch == nil {
			continue
		}
		value := get(patch)
		if value == nil {
			continue
		}
		if max == nil || *value > *max {
			selected := *value
			max = &selected
		}
	}
	return max
}

func unionSeriesPatchStrings(
	patches []*SeriesMetadataPatch,
	get func(*SeriesMetadataPatch) []string,
) []string {
	seen := make(map[string]string)
	for _, patch := range patches {
		if patch == nil {
			continue
		}
		for _, value := range get(patch) {
			trimmed := strings.TrimSpace(value)
			if trimmed == "" {
				continue
			}
			key := strings.ToLower(trimmed)
			if _, ok := seen[key]; !ok {
				seen[key] = trimmed
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	result := make([]string, 0, len(seen))
	for _, value := range seen {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func seriesMetadataPatchHasContent(patch *SeriesMetadataPatch) bool {
	if patch == nil {
		return false
	}
	fields := []bool{
		patch.Title != nil,
		patch.TitleSort != nil,
		patch.Status != nil,
		patch.ReadingDirection != nil,
		patch.Summary != nil,
		patch.Publisher != nil,
		patch.AgeRating != nil,
		patch.ClearAgeRating,
		patch.Language != nil,
		patch.TotalBookCount != nil,
		patch.Genres != nil,
		patch.Tags != nil,
		patch.SharingLabels != nil,
		patch.Links != nil,
		patch.AlternateTitles != nil,
		patch.Collections != nil,
	}
	for _, present := range fields {
		if present {
			return true
		}
	}
	return false
}
