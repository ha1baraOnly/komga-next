package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeriesMetadataLifecycle_AggregateMetadata_IgnoreDeleted(t *testing.T) {
	ctx := context.Background()
	seriesID := "series1"
	series := &model.Series{ID: seriesID}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	metadataRepo := new(MockBookMetadataRepository)
	deletedDate := time.Now()
	books := []*model.Book{
		{ID: "book1", SeriesID: seriesID},
		{ID: "book2", SeriesID: seriesID},
		{ID: "book3", SeriesID: seriesID, DeletedDate: &deletedDate},
	}
	seriesRepo.On("FindByID", ctx, seriesID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, seriesID).Return(books, nil).Once()
	metadataRepo.On("FindAllByBookIDs", ctx, []string{"book1", "book2"}).Return([]*model.BookMetadata{
		{BookID: "book1"}, {BookID: "book2"},
	}, nil).Once()

	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo, NewMetadataAggregator(), nil)
	result, err := lifecycle.ComputeRefresh(ctx, seriesID)
	require.NoError(t, err)
	require.Equal(t, 2, result.ActiveBookCount)
	require.Len(t, result.Patches, 1)
	metadata := &model.SeriesMetadata{SeriesID: seriesID}
	require.True(t, result.Patches[0].ApplyTo(metadata))
	require.NotNil(t, metadata.TotalBookCount)
	assert.Equal(t, 2, *metadata.TotalBookCount)
	seriesRepo.AssertExpectations(t)
	bookRepo.AssertExpectations(t)
	metadataRepo.AssertExpectations(t)
}
func TestSeriesMetadataLifecycle_OneProviderPassForBurstSizes(t *testing.T) {
	for _, size := range []int{1, 10, 50} {
		t.Run(fmt.Sprintf("books=%d", size), func(t *testing.T) {
			ctx := context.Background()
			series := &model.Series{ID: "series", LibraryID: "library"}
			books := make([]*model.Book, size)
			bookIDs := make([]string, size)
			metadataList := make([]*model.BookMetadata, size)
			mediaTypes := make(map[string]string, size)
			for i := range size {
				bookIDs[i] = fmt.Sprintf("book-%02d", i)
				books[i] = &model.Book{ID: bookIDs[i], SeriesID: series.ID, URL: bookIDs[i] + ".cbz", Number: float64(i)}
				metadataList[i] = &model.BookMetadata{BookID: bookIDs[i]}
				mediaTypes[bookIDs[i]] = "application/vnd.comicbook+zip"
			}
			seriesRepo := new(MockSeriesRepository)
			bookRepo := new(MockBookRepository)
			metadataRepo := new(MockBookMetadataRepository)
			libraryRepo := new(MockLibraryRepository)
			mediaRepo := new(MockMediaRepository)
			seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
			bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return(books, nil).Once()
			metadataRepo.On("FindAllByBookIDs", ctx, bookIDs).Return(metadataList, nil).Once()
			comic, disabled := true, false
			libraryRepo.On("FindByID", ctx, series.LibraryID).Return(&model.Library{
				ID: series.LibraryID, ImportComicInfoSeries: &comic,
				ImportComicInfoCollection: &disabled, ImportEpubSeries: &disabled, ImportMylarSeries: &disabled,
			}, nil).Once()
			mediaRepo.On("FindMediaTypesByBookIDs", ctx, bookIDs).Return(mediaTypes, nil).Once()
			opens := 0
			lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo,
				NewMetadataAggregator(), nil,
				WithSeriesMetadataProviderRepositories(libraryRepo, mediaRepo),
				WithSeriesMetadataComicInfoReader(func(string) (*metadata.ComicInfo, error) {
					opens++
					return &metadata.ComicInfo{Series: "Provider"}, nil
				}),
			)
			result, err := lifecycle.ComputeRefresh(ctx, series.ID)
			require.NoError(t, err)
			require.Equal(t, size, result.ActiveBookCount)
			require.Len(t, result.Patches, 2)
			require.Equal(t, size, opens, "one complete pass opens each applicable archive once")
			seriesRepo.AssertExpectations(t)
			bookRepo.AssertExpectations(t)
			metadataRepo.AssertExpectations(t)
			libraryRepo.AssertExpectations(t)
			mediaRepo.AssertExpectations(t)
		})
	}
}

func TestSeriesMetadataLifecycle_AggregateMetadata_SummaryUsesNumberSort(t *testing.T) {
	ctx := context.Background()
	seriesID := "series-summary"
	series := &model.Series{ID: seriesID}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	metadataRepo := new(MockBookMetadataRepository)
	seriesRepo.On("FindByID", ctx, seriesID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, seriesID).Return([]*model.Book{
		{ID: "book-b", SeriesID: seriesID},
		{ID: "book-a", SeriesID: seriesID},
		{ID: "book-c", SeriesID: seriesID},
	}, nil).Once()
	metadataRepo.On("FindAllByBookIDs", ctx, []string{"book-a", "book-b", "book-c"}).Return([]*model.BookMetadata{
		{BookID: "book-a", Number: "1", NumberSort: 1, Summary: ""},
		{BookID: "book-b", Number: "3", NumberSort: 3, Summary: "summary-3"},
		{BookID: "book-c", Number: "2", NumberSort: 2, Summary: "summary-2"},
	}, nil).Once()

	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo, NewMetadataAggregator(), nil)
	result, err := lifecycle.ComputeRefresh(ctx, seriesID)
	require.NoError(t, err)
	assert.Equal(t, "summary-2", result.Aggregation.Summary)
	assert.Equal(t, "2", result.Aggregation.SummaryNumber)
	locked := &model.SeriesMetadata{SeriesID: seriesID, Summary: "manual", SummaryLock: true,
		TotalBookCountLock: true}
	assert.False(t, result.Patches[0].ApplyTo(locked))
	assert.Equal(t, "manual", locked.Summary)
	assert.Nil(t, locked.TotalBookCount)
	seriesRepo.AssertExpectations(t)
	bookRepo.AssertExpectations(t)
	metadataRepo.AssertExpectations(t)
}
func TestSeriesMetadataLifecycle_ComicInfoSeriesPatch(t *testing.T) {
	patch := seriesMetadataPatchFromComicInfo(&metadata.ComicInfo{
		Series:      "Comic Series",
		Count:       "12",
		Volume:      "2",
		Publisher:   "Example Press",
		LanguageISO: "EN-us",
		AgeRating:   "MA 15+",
		Manga:       "YesAndRightToLeft",
		Genre:       "Action, Drama, Action",
		SeriesGroup: "Event A, Event B, Event A",
	}, true)

	require.NotNil(t, patch)
	require.NotNil(t, patch.Title)
	require.NotNil(t, patch.TitleSort)
	require.NotNil(t, patch.TotalBookCount)
	require.NotNil(t, patch.Publisher)
	require.NotNil(t, patch.Language)
	require.NotNil(t, patch.AgeRating)
	require.NotNil(t, patch.ReadingDirection)
	assert.Equal(t, "Comic Series (2)", *patch.Title)
	assert.Equal(t, "Comic Series (2)", *patch.TitleSort)
	assert.Equal(t, 12, *patch.TotalBookCount)
	assert.Equal(t, "Example Press", *patch.Publisher)
	assert.Equal(t, "en-US", *patch.Language)
	assert.Equal(t, 15, *patch.AgeRating)
	assert.Equal(t, model.ReadingDirectionRightToLeft, *patch.ReadingDirection)
	assert.Equal(t, []string{"Action", "Drama"}, patch.Genres)
	assert.Equal(t, []string{"Event A", "Event B"}, patch.Collections)

	invalidLanguagePatch := seriesMetadataPatchFromComicInfo(&metadata.ComicInfo{LanguageISO: "not_a_language"}, false)
	require.NotNil(t, invalidLanguagePatch)
	assert.Nil(t, invalidLanguagePatch.Language)
}

func TestSeriesMetadataLifecycle_EpubSeriesPatch(t *testing.T) {
	patch := seriesMetadataPatchFromEpub(&metadata.EpubMetadata{
		Series:           "EPUB Series",
		Publisher:        "Example Press",
		Language:         "EN-us",
		Subject:          []string{"Fantasy", "Adventure", "Fantasy", " "},
		ReadingDirection: "rtl",
	})

	require.NotNil(t, patch)
	require.NotNil(t, patch.Title)
	require.NotNil(t, patch.TitleSort)
	require.NotNil(t, patch.Publisher)
	require.NotNil(t, patch.Language)
	require.NotNil(t, patch.ReadingDirection)
	assert.Equal(t, "EPUB Series", *patch.Title)
	assert.Equal(t, "EPUB Series", *patch.TitleSort)
	assert.Equal(t, "Example Press", *patch.Publisher)
	assert.Equal(t, "en-US", *patch.Language)
	assert.Equal(t, model.ReadingDirectionRightToLeft, *patch.ReadingDirection)
	assert.Equal(t, []string{"Fantasy", "Adventure"}, patch.Genres)
	assert.Nil(t, patch.Collections)

	invalidLanguagePatch := seriesMetadataPatchFromEpub(&metadata.EpubMetadata{Language: "not_a_language"})
	require.NotNil(t, invalidLanguagePatch)
	assert.Nil(t, invalidLanguagePatch.Language)
}

func TestSeriesMetadataLifecycle_MylarSeriesPatch(t *testing.T) {
	volume := 2
	patch := seriesMetadataPatchFromMylar(&model.MylarSeriesMetadata{
		Name:        "Mylar Series",
		Description: "Summary",
		Status:      "Ended",
		Year:        2024,
		Volume:      &volume,
		Publisher:   "Example Press",
		AgeRating:   "15+",
		TotalIssues: 12,
	})

	require.NotNil(t, patch)
	require.NotNil(t, patch.Title)
	require.NotNil(t, patch.TitleSort)
	require.NotNil(t, patch.Status)
	require.NotNil(t, patch.Summary)
	require.NotNil(t, patch.Publisher)
	require.NotNil(t, patch.AgeRating)
	require.NotNil(t, patch.TotalBookCount)
	assert.Equal(t, "Mylar Series (2024)", *patch.Title)
	assert.Equal(t, "Mylar Series (2024)", *patch.TitleSort)
	assert.Equal(t, model.SeriesStatusEnded, *patch.Status)
	assert.Equal(t, "Summary", *patch.Summary)
	assert.Equal(t, "Example Press", *patch.Publisher)
	assert.Equal(t, 15, *patch.AgeRating)
	assert.Equal(t, 12, *patch.TotalBookCount)

	unsupportedPatch := seriesMetadataPatchFromMylar(&model.MylarSeriesMetadata{
		Status:    "Paused",
		AgeRating: "Unknown",
	})
	require.NotNil(t, unsupportedPatch)
	assert.Nil(t, unsupportedPatch.Status)
	assert.Nil(t, unsupportedPatch.AgeRating)
	assert.False(t, seriesMetadataPatchHasContent(seriesMetadataPatchFromMylar(nil)))
}

func TestSeriesMetadataLifecycle_ComputeRefreshComicInfoSeriesProvider(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "comicinfo-series.cbz")
	require.NoError(t, writeZip(path, map[string]string{"ComicInfo.xml": "<ComicInfo><Title>Book Title</Title><Series>Comic Series</Series><Count>12</Count><Volume>2</Volume><Publisher>Example Press</Publisher><LanguageISO>en-US</LanguageISO><AgeRating>Teen</AgeRating><Manga>YesAndRightToLeft</Manga><Genre>Action, Drama</Genre></ComicInfo>"}))
	series := &model.Series{ID: "series-comicinfo", LibraryID: "library-1"}
	book := &model.Book{ID: "book-1", SeriesID: series.ID, LibraryID: series.LibraryID, URL: path}
	bookMetadata := &model.BookMetadata{BookID: book.ID, Title: "Old Book Title", NumberSort: 1}
	disabled, enabled := false, true
	library := &model.Library{ID: series.LibraryID, ImportComicInfoBook: &disabled,
		ImportComicInfoSeries: &enabled, ImportComicInfoSeriesAppendVolume: &enabled,
		ImportComicInfoCollection: &disabled, ImportEpubSeries: &disabled, ImportMylarSeries: &disabled}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	metadataRepo := new(MockBookMetadataRepository)
	libraryRepo := new(MockLibraryRepository)
	mediaRepo := new(MockMediaRepository)
	seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{book}, nil).Once()
	metadataRepo.On("FindAllByBookIDs", ctx, []string{book.ID}).Return([]*model.BookMetadata{bookMetadata}, nil).Once()
	libraryRepo.On("FindByID", ctx, series.LibraryID).Return(library, nil).Once()
	mediaRepo.On("FindMediaTypesByBookIDs", ctx, []string{book.ID}).Return(
		map[string]string{book.ID: "application/x-cbz"}, nil).Once()
	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo, NewMetadataAggregator(), nil,
		WithSeriesMetadataProviderRepositories(libraryRepo, mediaRepo))
	result, err := lifecycle.ComputeRefresh(ctx, series.ID)
	require.NoError(t, err)
	require.Len(t, result.Patches, 2)
	metadata := &model.SeriesMetadata{SeriesID: series.ID, Title: "Old Series", TitleSort: "Old Series"}
	for _, patch := range result.Patches {
		patch.ApplyTo(metadata)
	}
	assert.Equal(t, "Comic Series (2)", metadata.Title)
	assert.Equal(t, "Comic Series (2)", metadata.TitleSort)
	assert.Equal(t, "Example Press", metadata.Publisher)
	assert.Equal(t, "en-US", metadata.Language)
	require.NotNil(t, metadata.AgeRating)
	assert.Equal(t, 13, *metadata.AgeRating)
	assert.Equal(t, model.ReadingDirectionRightToLeft, metadata.ReadingDirection)
	require.NotNil(t, metadata.TotalBookCount)
	assert.Equal(t, 12, *metadata.TotalBookCount)
	assert.Equal(t, model.StringSlice{"Action", "Drama"}, metadata.Genres)
	assert.Equal(t, "Old Book Title", bookMetadata.Title)
	seriesRepo.AssertExpectations(t)
	bookRepo.AssertExpectations(t)
	metadataRepo.AssertExpectations(t)
	libraryRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestSeriesMetadataLifecycle_ComputeRefreshEpubSeriesProvider(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "epub-series.epub")
	require.NoError(t, writeZip(path, map[string]string{"OPS/content.opf": "<package><metadata><publisher>Example Press</publisher><language>en-US</language><subject>Fantasy</subject><subject>Adventure</subject><meta id=\"series-id\" property=\"belongs-to-collection\">EPUB Series</meta><meta refines=\"#series-id\" property=\"group-position\">2</meta></metadata><spine page-progression-direction=\"ltr\"></spine></package>"}))
	series := &model.Series{ID: "series-epub", LibraryID: "library-1"}
	book := &model.Book{ID: "book-1", SeriesID: series.ID, URL: path}
	disabled, enabled := false, true
	library := &model.Library{ID: series.LibraryID, ImportComicInfoSeries: &disabled,
		ImportComicInfoCollection: &disabled, ImportEpubBook: &disabled,
		ImportEpubSeries: &enabled, ImportMylarSeries: &disabled}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	metadataRepo := new(MockBookMetadataRepository)
	libraryRepo := new(MockLibraryRepository)
	mediaRepo := new(MockMediaRepository)
	seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{book}, nil).Once()
	metadataRepo.On("FindAllByBookIDs", ctx, []string{book.ID}).Return([]*model.BookMetadata{{BookID: book.ID}}, nil).Once()
	libraryRepo.On("FindByID", ctx, series.LibraryID).Return(library, nil).Once()
	mediaRepo.On("FindMediaTypesByBookIDs", ctx, []string{book.ID}).Return(
		map[string]string{book.ID: "application/epub+zip"}, nil).Once()
	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo, NewMetadataAggregator(), nil,
		WithSeriesMetadataProviderRepositories(libraryRepo, mediaRepo))
	result, err := lifecycle.ComputeRefresh(ctx, series.ID)
	require.NoError(t, err)
	require.Len(t, result.Patches, 2)
	metadata := &model.SeriesMetadata{SeriesID: series.ID, Title: "Old Series", TitleSort: "Old Series"}
	for _, patch := range result.Patches {
		patch.ApplyTo(metadata)
	}
	assert.Equal(t, "EPUB Series", metadata.Title)
	assert.Equal(t, "EPUB Series", metadata.TitleSort)
	assert.Equal(t, "Example Press", metadata.Publisher)
	assert.Equal(t, "en-US", metadata.Language)
	assert.Equal(t, model.ReadingDirectionLeftToRight, metadata.ReadingDirection)
	assert.Equal(t, model.StringSlice{"Adventure", "Fantasy"}, metadata.Genres)
	seriesRepo.AssertExpectations(t)
	bookRepo.AssertExpectations(t)
	metadataRepo.AssertExpectations(t)
	libraryRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestSeriesMetadataLifecycle_ComputeRefreshMylarSeriesProvider(t *testing.T) {
	ctx := context.Background()
	seriesDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(seriesDir, "series.json"), []byte("{\"metadata\":{\"type\":\"comicSeries\",\"name\":\"Mylar Series\",\"description_formatted\":\"Formatted summary\",\"status\":\"Ended\",\"publisher\":\"Example Press\",\"age_rating\":\"15+\",\"year\":2024,\"volume\":2,\"total_issues\":12}}"), 0o644))
	series := &model.Series{ID: "series-mylar", LibraryID: "library-1", URL: seriesDir}
	book := &model.Book{ID: "book-1", SeriesID: series.ID}
	disabled, enabled := false, true
	library := &model.Library{ID: series.LibraryID, ImportComicInfoSeries: &disabled,
		ImportComicInfoCollection: &disabled, ImportEpubSeries: &disabled, ImportMylarSeries: &enabled}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	metadataRepo := new(MockBookMetadataRepository)
	libraryRepo := new(MockLibraryRepository)
	seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{book}, nil).Once()
	metadataRepo.On("FindAllByBookIDs", ctx, []string{book.ID}).Return([]*model.BookMetadata{{BookID: book.ID}}, nil).Once()
	libraryRepo.On("FindByID", ctx, series.LibraryID).Return(library, nil).Once()
	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo, NewMetadataAggregator(), nil,
		WithSeriesMetadataProviderRepositories(libraryRepo, nil))
	result, err := lifecycle.ComputeRefresh(ctx, series.ID)
	require.NoError(t, err)
	require.Len(t, result.Patches, 2)
	metadata := &model.SeriesMetadata{SeriesID: series.ID, Title: "Old Series", TitleSort: "Old Series"}
	for _, patch := range result.Patches {
		patch.ApplyTo(metadata)
	}
	assert.Equal(t, "Mylar Series (2024)", metadata.Title)
	assert.Equal(t, "Mylar Series (2024)", metadata.TitleSort)
	assert.Equal(t, model.SeriesStatusEnded, metadata.Status)
	assert.Equal(t, "Formatted summary", metadata.Summary)
	assert.Equal(t, "Example Press", metadata.Publisher)
	require.NotNil(t, metadata.AgeRating)
	assert.Equal(t, 15, *metadata.AgeRating)
	require.NotNil(t, metadata.TotalBookCount)
	assert.Equal(t, 12, *metadata.TotalBookCount)
	seriesRepo.AssertExpectations(t)
	bookRepo.AssertExpectations(t)
	metadataRepo.AssertExpectations(t)
	libraryRepo.AssertExpectations(t)
}

func TestSeriesMetadataLifecycle_ComputeRefreshComicInfoCollections(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "comicinfo-collections.cbz")
	require.NoError(t, writeZip(path, map[string]string{"ComicInfo.xml": "<ComicInfo><SeriesGroup>Event A, Event B, Event A</SeriesGroup></ComicInfo>"}))
	series := &model.Series{ID: "series-collections", LibraryID: "library-1"}
	book := &model.Book{ID: "book-1", SeriesID: series.ID, URL: path}
	disabled, enabled := false, true
	library := &model.Library{ID: series.LibraryID, ImportComicInfoSeries: &disabled,
		ImportComicInfoCollection: &enabled, ImportComicInfoBook: &disabled,
		ImportComicInfoReadList: &disabled, ImportComicInfoSeriesAppendVolume: &disabled,
		ImportEpubSeries: &disabled, ImportMylarSeries: &disabled}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	metadataRepo := new(MockBookMetadataRepository)
	libraryRepo := new(MockLibraryRepository)
	mediaRepo := new(MockMediaRepository)
	seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{book}, nil).Once()
	metadataRepo.On("FindAllByBookIDs", ctx, []string{book.ID}).Return([]*model.BookMetadata{{BookID: book.ID}}, nil).Once()
	libraryRepo.On("FindByID", ctx, series.LibraryID).Return(library, nil).Once()
	mediaRepo.On("FindMediaTypesByBookIDs", ctx, []string{book.ID}).Return(
		map[string]string{book.ID: "application/zip"}, nil).Once()
	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo, NewMetadataAggregator(), nil,
		WithSeriesMetadataProviderRepositories(libraryRepo, mediaRepo))
	result, err := lifecycle.ComputeRefresh(ctx, series.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"Event A", "Event B"}, result.Collections)
	require.Len(t, result.Patches, 1)
	assert.Nil(t, result.Patches[0].Title)
	seriesRepo.AssertExpectations(t)
	bookRepo.AssertExpectations(t)
	metadataRepo.AssertExpectations(t)
	libraryRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}
func TestSeriesMetadataLifecycle_ComputeRefreshOnePassAndPrecedence(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	comicPath := filepath.Join(root, "comic.cbz")
	epubPath := filepath.Join(root, "book.epub")
	require.NoError(t, writeZip(comicPath, map[string]string{
		"ComicInfo.xml": `<ComicInfo><Series>Comic</Series><SeriesGroup>Event B, Event A</SeriesGroup><Publisher>Comic Press</Publisher></ComicInfo>`,
	}))
	require.NoError(t, writeZip(epubPath, map[string]string{
		"OPS/content.opf": `<package><metadata><publisher>EPUB Press</publisher><meta property="belongs-to-collection">EPUB</meta></metadata></package>`,
	}))
	require.NoError(t, os.WriteFile(filepath.Join(root, "series.json"), []byte(`{"name":"Mylar","publisher":"Mylar Press"}`), 0o644))
	series := &model.Series{ID: "series", LibraryID: "library", URL: root}
	comic := &model.Book{ID: "comic", SeriesID: series.ID, URL: comicPath, Number: 1}
	epub := &model.Book{ID: "epub", SeriesID: series.ID, URL: epubPath, Number: 2}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	metadataRepo := new(MockBookMetadataRepository)
	libraryRepo := new(MockLibraryRepository)
	mediaRepo := new(MockMediaRepository)
	seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{epub, comic}, nil).Once()
	metadataRepo.On("FindAllByBookIDs", ctx, []string{comic.ID, epub.ID}).Return([]*model.BookMetadata{{BookID: comic.ID}, {BookID: epub.ID}}, nil).Once()
	libraryRepo.On("FindByID", ctx, series.LibraryID).Return(&model.Library{ID: series.LibraryID}, nil).Once()
	mediaRepo.On("FindMediaTypesByBookIDs", ctx, []string{comic.ID, epub.ID}).Return(map[string]string{
		comic.ID: "application/x-cbz",
		epub.ID:  "application/epub+zip",
	}, nil).Once()
	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo, NewMetadataAggregator(), nil,
		WithSeriesMetadataProviderRepositories(libraryRepo, mediaRepo))
	result, err := lifecycle.ComputeRefresh(ctx, series.ID)
	require.NoError(t, err)
	require.Equal(t, series, result.Series)
	require.Equal(t, 2, result.ActiveBookCount)
	require.Len(t, result.Patches, 4)
	assert.Equal(t, []string{"Event A", "Event B"}, result.Collections)
	assert.Equal(t, "Comic", *result.Patches[1].Title)
	assert.Equal(t, "EPUB Press", *result.Patches[2].Publisher)
	assert.Equal(t, "Mylar", *result.Patches[3].Title)
	metadata := &model.SeriesMetadata{}
	for _, patch := range result.Patches {
		patch.ApplyTo(metadata)
	}
	assert.Equal(t, "Mylar", metadata.Title)
	assert.Equal(t, "Mylar Press", metadata.Publisher)
	seriesRepo.AssertExpectations(t)
	bookRepo.AssertExpectations(t)
	metadataRepo.AssertExpectations(t)
	libraryRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
}

func TestSeriesMetadataLifecycle_ComputeRefreshEmptyClearsUnlockedDerivedFields(t *testing.T) {
	ctx := context.Background()
	series := &model.Series{ID: "series"}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{}, nil).Once()
	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, nil, bookRepo, NewMetadataAggregator(), nil)
	result, err := lifecycle.ComputeRefresh(ctx, series.ID)
	require.NoError(t, err)
	assert.Zero(t, result.ActiveBookCount)
	require.NotNil(t, result.Aggregation)
	assert.Empty(t, result.Aggregation.Authors)
	assert.Empty(t, result.Aggregation.Tags)
	require.Len(t, result.Patches, 1)
	age := 13
	count := 5
	meta := &model.SeriesMetadata{Publisher: "Old", Summary: "Old", Language: "en", Genres: model.StringSlice{"Old"}, Tags: model.StringSlice{"Old"}, AgeRating: &age, TotalBookCount: &count}
	assert.True(t, result.Patches[0].ApplyTo(meta))
	assert.Empty(t, meta.Publisher)
	assert.Empty(t, meta.Summary)
	assert.Empty(t, meta.Language)
	assert.Empty(t, meta.Genres)
	assert.Empty(t, meta.Tags)
	assert.Nil(t, meta.AgeRating)
	require.NotNil(t, meta.TotalBookCount)
	assert.Zero(t, *meta.TotalBookCount)
	assert.False(t, result.Patches[0].ApplyTo(meta))
}

func TestSeriesMetadataLifecycle_ComputeRefreshEmptyKeepsCountZeroWithMylarSidecar(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "series.json"),
		[]byte(`{"metadata":{"type":"comicSeries","name":"Retained","total_issues":12}}`), 0o644))
	series := &model.Series{ID: "series", LibraryID: "library", URL: root}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	libraryRepo := new(MockLibraryRepository)
	seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{}, nil).Once()
	disabled, enabled := false, true
	libraryRepo.On("FindByID", ctx, series.LibraryID).Return(&model.Library{
		ID: series.LibraryID, ImportComicInfoSeries: &disabled,
		ImportComicInfoCollection: &disabled, ImportEpubSeries: &disabled,
		ImportMylarSeries: &enabled,
	}, nil).Once()
	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, nil, bookRepo, NewMetadataAggregator(), nil,
		WithSeriesMetadataProviderRepositories(libraryRepo, nil))
	result, err := lifecycle.ComputeRefresh(ctx, series.ID)
	require.NoError(t, err)
	require.Zero(t, result.ActiveBookCount)
	require.Len(t, result.Patches, 2)
	assert.Nil(t, result.Patches[1].TotalBookCount)
	oldCount := 5
	metadata := &model.SeriesMetadata{TotalBookCount: &oldCount}
	for _, patch := range result.Patches {
		patch.ApplyTo(metadata)
	}
	require.NotNil(t, metadata.TotalBookCount)
	assert.Zero(t, *metadata.TotalBookCount)
	assert.Equal(t, "Retained", metadata.Title)
}

func TestSeriesMetadataLifecycle_ComputeRefreshCollectionOnlyAndOneShot(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	comicPath := filepath.Join(root, "comic.cbz")
	require.NoError(t, writeZip(comicPath, map[string]string{
		"ComicInfo.xml": `<ComicInfo><Series>Comic</Series><SeriesGroup>Event A</SeriesGroup></ComicInfo>`,
	}))
	require.NoError(t, os.WriteFile(filepath.Join(root, "series.json"), []byte(`{"name":"Mylar"}`), 0o644))
	series := &model.Series{ID: "series", LibraryID: "library", URL: root, OneShot: true}
	book := &model.Book{ID: "book", SeriesID: series.ID, URL: comicPath}
	seriesRepo := new(MockSeriesRepository)
	bookRepo := new(MockBookRepository)
	metadataRepo := new(MockBookMetadataRepository)
	libraryRepo := new(MockLibraryRepository)
	mediaRepo := new(MockMediaRepository)
	seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{book}, nil).Once()
	metadataRepo.On("FindAllByBookIDs", ctx, []string{book.ID}).Return([]*model.BookMetadata{{BookID: book.ID}}, nil).Once()
	falseValue := false
	trueValue := true
	libraryRepo.On("FindByID", ctx, series.LibraryID).Return(&model.Library{
		ID:                        series.LibraryID,
		ImportComicInfoSeries:     &falseValue,
		ImportComicInfoCollection: &trueValue,
		ImportEpubSeries:          &falseValue,
		ImportMylarSeries:         &trueValue,
	}, nil).Once()
	mediaRepo.On("FindMediaTypesByBookIDs", ctx, []string{book.ID}).Return(map[string]string{book.ID: "application/zip"}, nil).Once()
	lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo, NewMetadataAggregator(), nil,
		WithSeriesMetadataProviderRepositories(libraryRepo, mediaRepo))
	result, err := lifecycle.ComputeRefresh(ctx, series.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"Event A"}, result.Collections)
	require.Len(t, result.Patches, 1)
	assert.Nil(t, result.Patches[0].Title)
}

func TestSeriesMetadataLifecycle_ComputeRefreshProviderFailureAndMissing(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name           string
		mediaType      string
		filename       string
		contents       map[string]string
		missingArchive bool
		wantError      bool
	}{
		{name: "comic missing sidecar", mediaType: "application/zip", filename: "book.cbz", contents: map[string]string{"page.txt": "ok"}},
		{name: "comic bad XML", mediaType: "application/zip", filename: "book.cbz", contents: map[string]string{"ComicInfo.xml": "<ComicInfo>"}, wantError: true},
		{name: "comic missing archive", mediaType: "application/zip", filename: "book.cbz", missingArchive: true, wantError: true},
		{name: "epub missing OPF", mediaType: "application/epub+zip", filename: "book.epub", contents: map[string]string{"page.txt": "ok"}},
		{name: "epub bad OPF", mediaType: "application/epub+zip", filename: "book.epub", contents: map[string]string{"content.opf": "<package>"}, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, tc.filename)
			if !tc.missingArchive {
				require.NoError(t, writeZip(path, tc.contents))
			}
			series := &model.Series{ID: "series", LibraryID: "library", URL: root}
			book := &model.Book{ID: "book", SeriesID: series.ID, URL: path}
			seriesRepo := new(MockSeriesRepository)
			bookRepo := new(MockBookRepository)
			metadataRepo := new(MockBookMetadataRepository)
			libraryRepo := new(MockLibraryRepository)
			mediaRepo := new(MockMediaRepository)
			seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
			bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{book}, nil).Once()
			metadataRepo.On("FindAllByBookIDs", ctx, []string{book.ID}).Return([]*model.BookMetadata{{BookID: book.ID}}, nil).Once()
			importMylar := false
			libraryRepo.On("FindByID", ctx, series.LibraryID).Return(&model.Library{ID: series.LibraryID, ImportMylarSeries: &importMylar}, nil).Once()
			mediaRepo.On("FindMediaTypesByBookIDs", ctx, []string{book.ID}).Return(map[string]string{book.ID: tc.mediaType}, nil).Once()
			lifecycle := NewSeriesMetadataLifecycle(seriesRepo, metadataRepo, bookRepo, NewMetadataAggregator(), nil,
				WithSeriesMetadataProviderRepositories(libraryRepo, mediaRepo))
			result, err := lifecycle.ComputeRefresh(ctx, series.ID)
			if tc.wantError {
				require.Error(t, err)
				assert.Nil(t, result)
				assert.True(t, strings.Contains(err.Error(), "book book"), err)
			} else {
				require.NoError(t, err)
				require.Len(t, result.Patches, 1)
			}
		})
	}

	for _, tc := range []struct {
		name      string
		content   *string
		wantError bool
	}{
		{name: "mylar missing"},
		{name: "mylar bad JSON", content: ptr("{"), wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.content != nil {
				require.NoError(t, os.WriteFile(filepath.Join(root, "series.json"), []byte(*tc.content), 0o644))
			}
			series := &model.Series{ID: "series", LibraryID: "library", URL: root}
			seriesRepo := new(MockSeriesRepository)
			bookRepo := new(MockBookRepository)
			libraryRepo := new(MockLibraryRepository)
			seriesRepo.On("FindByID", ctx, series.ID).Return(series, nil).Once()
			bookRepo.On("FindAllBySeriesID", ctx, series.ID).Return([]*model.Book{}, nil).Once()
			libraryRepo.On("FindByID", ctx, series.LibraryID).Return(&model.Library{ID: series.LibraryID}, nil).Once()
			lifecycle := NewSeriesMetadataLifecycle(seriesRepo, nil, bookRepo, NewMetadataAggregator(), nil,
				WithSeriesMetadataProviderRepositories(libraryRepo, nil))
			result, err := lifecycle.ComputeRefresh(ctx, series.ID)
			if tc.wantError {
				require.Error(t, err)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				require.Len(t, result.Patches, 1)
			}
		})
	}
}
