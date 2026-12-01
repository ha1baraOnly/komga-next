package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestBookMetadataLifecycle_LoadRefreshMetadataDeps(t *testing.T) {
	ctx := context.Background()

	t.Run("book repository error", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)

		expectedErr := errors.New("book repo failed")
		bookRepo.On("FindByID", ctx, "book-1").Return((*model.Book)(nil), expectedErr).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, nil, NewMetadataApplier(), nil)
		book, media, existing, err := lifecycle.loadRefreshMetadataDeps(ctx, "book-1")
		require.ErrorIs(t, err, expectedErr)
		assert.Nil(t, book)
		assert.Nil(t, media)
		assert.Nil(t, existing)
		mediaRepo.AssertNotCalled(t, "FindByBookID", mock.Anything, mock.Anything)
		bookMetadataRepo.AssertNotCalled(t, "FindByBookID", mock.Anything, mock.Anything)
	})

	t.Run("book not found", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)

		bookRepo.On("FindByID", ctx, "book-2").Return((*model.Book)(nil), nil).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, nil, NewMetadataApplier(), nil)
		book, media, existing, err := lifecycle.loadRefreshMetadataDeps(ctx, "book-2")
		require.ErrorIs(t, err, model.ErrBookNotFound)
		assert.Nil(t, book)
		assert.Nil(t, media)
		assert.Nil(t, existing)
		mediaRepo.AssertNotCalled(t, "FindByBookID", mock.Anything, mock.Anything)
		bookMetadataRepo.AssertNotCalled(t, "FindByBookID", mock.Anything, mock.Anything)
	})

	t.Run("media repository error", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)

		book := &model.Book{ID: "book-3", URL: "/tmp/book-3.cbz"}
		expectedErr := errors.New("media repo failed")

		bookRepo.On("FindByID", ctx, "book-3").Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, "book-3").Return((*model.Media)(nil), expectedErr).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, nil, NewMetadataApplier(), nil)
		gotBook, media, existing, err := lifecycle.loadRefreshMetadataDeps(ctx, "book-3")
		require.ErrorIs(t, err, expectedErr)
		assert.Nil(t, gotBook)
		assert.Nil(t, media)
		assert.Nil(t, existing)
		bookMetadataRepo.AssertNotCalled(t, "FindByBookID", mock.Anything, mock.Anything)
	})

	t.Run("media not ready", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)

		book := &model.Book{ID: "book-4", URL: "/tmp/book-4.cbz"}
		bookRepo.On("FindByID", ctx, "book-4").Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, "book-4").Return((*model.Media)(nil), nil).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, nil, NewMetadataApplier(), nil)
		gotBook, media, existing, err := lifecycle.loadRefreshMetadataDeps(ctx, "book-4")
		require.NoError(t, err)
		assert.Equal(t, book, gotBook)
		assert.Nil(t, media)
		assert.Nil(t, existing)
		bookMetadataRepo.AssertNotCalled(t, "FindByBookID", mock.Anything, mock.Anything)
	})

	t.Run("book metadata repository error", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)

		book := &model.Book{ID: "book-5", URL: "/tmp/book-5.cbz"}
		media := &model.Media{BookID: "book-5", MediaType: "application/zip"}
		expectedErr := errors.New("book metadata repo failed")

		bookRepo.On("FindByID", ctx, "book-5").Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, "book-5").Return(media, nil).Once()
		bookMetadataRepo.On("FindByBookID", ctx, "book-5").Return((*model.BookMetadata)(nil), expectedErr).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, nil, NewMetadataApplier(), nil)
		gotBook, gotMedia, existing, err := lifecycle.loadRefreshMetadataDeps(ctx, "book-5")
		require.ErrorIs(t, err, expectedErr)
		assert.Nil(t, gotBook)
		assert.Nil(t, gotMedia)
		assert.Nil(t, existing)
	})

	t.Run("book metadata missing", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)

		book := &model.Book{ID: "book-6", URL: "/tmp/book-6.cbz"}
		media := &model.Media{BookID: "book-6", MediaType: "application/zip"}

		bookRepo.On("FindByID", ctx, "book-6").Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, "book-6").Return(media, nil).Once()
		bookMetadataRepo.On("FindByBookID", ctx, "book-6").Return((*model.BookMetadata)(nil), nil).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, nil, NewMetadataApplier(), nil)
		gotBook, gotMedia, existing, err := lifecycle.loadRefreshMetadataDeps(ctx, "book-6")
		require.Error(t, err)
		assert.ErrorContains(t, err, "book metadata not found")
		assert.Nil(t, gotBook)
		assert.Nil(t, gotMedia)
		assert.Nil(t, existing)
	})

	t.Run("load dependencies success", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)

		book := &model.Book{ID: "book-7", URL: "/tmp/book-7.cbz"}
		media := &model.Media{BookID: "book-7", MediaType: "application/zip"}
		existing := &model.BookMetadata{BookID: "book-7"}

		bookRepo.On("FindByID", ctx, "book-7").Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, "book-7").Return(media, nil).Once()
		bookMetadataRepo.On("FindByBookID", ctx, "book-7").Return(existing, nil).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, nil, NewMetadataApplier(), nil)
		gotBook, gotMedia, gotExisting, err := lifecycle.loadRefreshMetadataDeps(ctx, "book-7")
		require.NoError(t, err)
		assert.Equal(t, book, gotBook)
		assert.Equal(t, media, gotMedia)
		assert.Equal(t, existing, gotExisting)
	})
}

func TestBookMetadataLifecycle_BuildPatchFromFile(t *testing.T) {
	lifecycle := NewBookMetadataLifecycle(nil, nil, nil, nil, NewMetadataApplier(), nil)
	buildPatch := func(book *model.Book, media *model.Media) *BookMetadataPatch {
		patches := lifecycle.buildBookMetadataProviderPatches(context.Background(), book, media, nil, nil)
		if len(patches) == 0 {
			return nil
		}
		return patches[0].patch
	}

	t.Run("empty book path", func(t *testing.T) {
		patch := buildPatch(&model.Book{ID: "empty-path"}, &model.Media{MediaType: "application/zip"})
		assert.Nil(t, patch)
	})

	t.Run("unsupported media type", func(t *testing.T) {
		book := &model.Book{ID: "unsupported", URL: "/tmp/unsupported.cbz"}
		patch := buildPatch(book, &model.Media{MediaType: "application/octet-stream"})
		assert.Nil(t, patch)
	})

	t.Run("legacy cbz media type reads zip comic info", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "legacy.cbz")
		require.NoError(t, writeZip(path, map[string]string{
			"ComicInfo.xml": `<ComicInfo><Title>Legacy CBZ</Title></ComicInfo>`,
		}))

		book := &model.Book{ID: "cbz", URL: path}
		patch := buildPatch(book, &model.Media{MediaType: "application/x-cbz"})
		require.NotNil(t, patch)
		require.NotNil(t, patch.Title)
		assert.Equal(t, "Legacy CBZ", *patch.Title)
	})

	t.Run("renamed non zip cbz is ignored", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "renamed.cbz")
		require.NoError(t, os.WriteFile(path, []byte("not a zip archive"), 0o600))

		book := &model.Book{ID: "renamed-cbz", URL: path}
		patch := buildPatch(book, &model.Media{MediaType: "application/x-cbz"})
		assert.Nil(t, patch)
	})

	t.Run("comic info from zip", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "comic.cbz")
		require.NoError(t, writeZip(path, map[string]string{
			"ComicInfo.xml": `<ComicInfo><Title>Comic Title</Title><Summary>Comic Summary</Summary><Number>7.5</Number><AlternateSeries>Event</AlternateSeries><AlternateNumber>2</AlternateNumber><StoryArc>Arc One, , Arc Two</StoryArc><StoryArcNumber>1, bad, 3</StoryArcNumber><GTIN>978-0-306-40615-7</GTIN><Year>2024</Year><Month>5</Month><Day>2</Day><Writer>Alice, Bob</Writer><Tags>tag-a, Tag-B</Tags><Web>https://example.com https://example.org/path not-a-uri</Web></ComicInfo>`,
		}))

		book := &model.Book{ID: "comic", URL: path}
		media := &model.Media{MediaType: "application/zip"}
		patch := buildPatch(book, media)
		require.NotNil(t, patch)
		require.NotNil(t, patch.Title)
		require.NotNil(t, patch.Summary)
		require.NotNil(t, patch.Number)
		require.NotNil(t, patch.NumberSort)
		require.NotNil(t, patch.ISBN)
		require.NotNil(t, patch.ReleaseDate)
		assert.Equal(t, "Comic Title", *patch.Title)
		assert.Equal(t, "Comic Summary", *patch.Summary)
		assert.Equal(t, "7.5", *patch.Number)
		assert.Equal(t, 7.5, *patch.NumberSort)
		assert.Equal(t, "9780306406157", *patch.ISBN)
		assert.Equal(t, time.Date(2024, time.May, 2, 0, 0, 0, 0, time.UTC), *patch.ReleaseDate)
		assert.Equal(t, []string{"tag-a", "tag-b"}, patch.Tags)
		assert.ElementsMatch(t, []model.Author{
			model.NewAuthor("Alice", "writer"),
			model.NewAuthor("Bob", "writer"),
		}, patch.Authors)
		assert.Equal(t, []model.WebLink{
			{Label: "example.com", URL: "https://example.com"},
			{Label: "example.org", URL: "https://example.org/path"},
		}, patch.Links)
		assertReadListEntries(t, patch.ReadLists, []expectedReadListEntry{
			{name: "Event", number: 2},
			{name: "Arc One", number: 1},
			{name: "Arc Two", number: 3},
		})
	})

	t.Run("comic info read error", func(t *testing.T) {
		patch := lifecycle.readComicInfoPatch(filepath.Join(t.TempDir(), "missing.cbz"), "application/zip")
		assert.Nil(t, patch)
	})

	t.Run("epub metadata from opf", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "book.epub")
		require.NoError(t, writeZip(path, map[string]string{
			"OPS/content.opf": `<package xmlns:opf="http://www.idpf.org/2007/opf"><metadata><title>Epub Title</title><creator id="creator-writer">Alice</creator><creator id="creator-artist">Bob</creator><creator opf:role="trl">Carol</creator><description>Epub Summary</description><date>2025-02-14</date><identifier>not-isbn</identifier><identifier>ISBN:9780306406157</identifier><meta refines="#creator-artist" property="role" scheme="marc:relators">art</meta><meta id="series-id" property="belongs-to-collection">Series Name</meta><meta refines="#series-id" property="group-position">2.5</meta></metadata></package>`,
		}))

		patch := lifecycle.readEpubPatch(path)
		require.NotNil(t, patch)
		require.NotNil(t, patch.Title)
		require.NotNil(t, patch.Summary)
		require.NotNil(t, patch.ReleaseDate)
		require.NotNil(t, patch.ISBN)
		require.NotNil(t, patch.Number)
		require.NotNil(t, patch.NumberSort)
		assert.Equal(t, "Epub Title", *patch.Title)
		assert.Equal(t, "Epub Summary", *patch.Summary)
		assert.Equal(t, "9780306406157", *patch.ISBN)
		assert.Equal(t, "2.5", *patch.Number)
		assert.Equal(t, 2.5, *patch.NumberSort)
		assert.Equal(t, time.Date(2025, time.February, 14, 0, 0, 0, 0, time.UTC), *patch.ReleaseDate)
		assert.Equal(t, []model.Author{
			model.NewAuthor("Alice", "writer"),
			model.NewAuthor("Bob", "penciller"),
			model.NewAuthor("Carol", "translator"),
		}, patch.Authors)
	})

	t.Run("epub read error", func(t *testing.T) {
		patch := lifecycle.readEpubPatch(filepath.Join(t.TempDir(), "missing.epub"))
		assert.Nil(t, patch)
	})
}

func TestBookMetadataLifecycle_ApplyRefreshedBookMetadata(t *testing.T) {
	ctx := context.Background()

	t.Run("nil patch is a no-op", func(t *testing.T) {
		bookMetadataRepo := new(MockBookMetadataRepository)
		bus := events.NewEventBus(nil)
		defer bus.Stop()

		lifecycle := NewBookMetadataLifecycle(nil, nil, bookMetadataRepo, nil, NewMetadataApplier(), bus)
		err := lifecycle.applyRefreshedBookMetadataProviderPatches(
			ctx,
			"book-1",
			&model.Book{ID: "book-1"},
			&model.BookMetadata{BookID: "book-1"},
			[]bookMetadataProviderPatch{{applyBook: true}},
		)
		require.NoError(t, err)
		bookMetadataRepo.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
	})

	t.Run("no metadata change does not persist", func(t *testing.T) {
		bookMetadataRepo := new(MockBookMetadataRepository)
		bus := events.NewEventBus(nil)
		defer bus.Stop()

		lifecycle := NewBookMetadataLifecycle(nil, nil, bookMetadataRepo, nil, NewMetadataApplier(), bus)
		title := "same"
		err := lifecycle.applyRefreshedBookMetadataProviderPatches(
			ctx,
			"book-2",
			&model.Book{ID: "book-2"},
			&model.BookMetadata{BookID: "book-2", Title: "same"},
			[]bookMetadataProviderPatch{{patch: &BookMetadataPatch{Title: &title}, applyBook: true}},
		)
		require.NoError(t, err)
		bookMetadataRepo.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
	})

	t.Run("upsert error is returned", func(t *testing.T) {
		bookMetadataRepo := new(MockBookMetadataRepository)
		bus := events.NewEventBus(nil)
		defer bus.Stop()

		expectedErr := errors.New("upsert failed")
		bookMetadataRepo.On("Upsert", ctx, mock.MatchedBy(func(meta *model.BookMetadata) bool {
			return meta.BookID == "book-3" && meta.Title == "new-title"
		})).Return(expectedErr).Once()

		lifecycle := NewBookMetadataLifecycle(nil, nil, bookMetadataRepo, nil, NewMetadataApplier(), bus)
		title := "new-title"
		err := lifecycle.applyRefreshedBookMetadataProviderPatches(
			ctx,
			"book-3",
			&model.Book{ID: "book-3"},
			&model.BookMetadata{BookID: "book-3", Title: "old-title"},
			[]bookMetadataProviderPatch{{patch: &BookMetadataPatch{Title: &title}, applyBook: true}},
		)
		require.ErrorIs(t, err, expectedErr)
	})

	t.Run("upsert error prevents read list writes", func(t *testing.T) {
		bookMetadataRepo := new(MockBookMetadataRepository)
		readListAdder := &recordingBookMetadataReadListAdder{}
		expectedErr := errors.New("upsert failed")
		title := "new-title"
		number := intPtr(1)

		book := &model.Book{ID: "book-readlist-upsert", Name: "Book"}
		bookMetadataRepo.On("Upsert", ctx, mock.MatchedBy(func(meta *model.BookMetadata) bool {
			return meta.BookID == book.ID && meta.Title == title
		})).Return(expectedErr).Once()

		lifecycle := NewBookMetadataLifecycle(
			nil,
			nil,
			bookMetadataRepo,
			nil,
			NewMetadataApplier(),
			nil,
			WithBookMetadataReadListAdder(readListAdder),
		)
		err := lifecycle.applyRefreshedBookMetadataProviderPatches(
			ctx,
			book.ID,
			book,
			&model.BookMetadata{BookID: book.ID, Title: "old"},
			[]bookMetadataProviderPatch{{
				patch:          &BookMetadataPatch{Title: &title, ReadLists: []BookMetadataReadListEntry{{Name: "Event", Number: number}}},
				applyBook:      true,
				applyReadLists: true,
			}},
		)
		require.ErrorIs(t, err, expectedErr)
		assert.Empty(t, readListAdder.calls)
		bookMetadataRepo.AssertExpectations(t)
	})

	t.Run("successful apply publishes update events", func(t *testing.T) {
		bookMetadataRepo := new(MockBookMetadataRepository)
		bus := events.NewEventBus(nil)
		defer bus.Stop()

		book := &model.Book{ID: "book-4", SeriesID: "series-1", LibraryID: "library-1", Name: "Book 4"}
		bookMetadataRepo.On("Upsert", ctx, mock.MatchedBy(func(meta *model.BookMetadata) bool {
			return meta.BookID == "book-4" && meta.Title == "updated"
		})).Return(nil).Once()

		var eventCount int32
		var wg sync.WaitGroup
		wg.Add(2)

		bus.Subscribe(model.DomainEventBookUpdated, func(_ context.Context, _ model.DomainEvent) {
			atomic.AddInt32(&eventCount, 1)
			wg.Done()
		})
		bus.Subscribe(model.DomainEventBookMetadataUpdated, func(_ context.Context, _ model.DomainEvent) {
			atomic.AddInt32(&eventCount, 1)
			wg.Done()
		})

		lifecycle := NewBookMetadataLifecycle(nil, nil, bookMetadataRepo, nil, NewMetadataApplier(), bus)
		title := "updated"
		err := lifecycle.applyRefreshedBookMetadataProviderPatches(
			ctx,
			"book-4",
			book,
			&model.BookMetadata{BookID: "book-4", Title: "old"},
			[]bookMetadataProviderPatch{{patch: &BookMetadataPatch{Title: &title}, applyBook: true}},
		)
		require.NoError(t, err)

		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()

		select {
		case <-done:
			assert.Equal(t, int32(2), atomic.LoadInt32(&eventCount))
		case <-time.After(2 * time.Second):
			t.Fatal("timeout waiting for metadata update events")
		}
	})
}

func TestBookMetadataLifecycle_RefreshMetadata_Success(t *testing.T) {
	ctx := context.Background()

	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	bookMetadataRepo := new(MockBookMetadataRepository)
	bus := events.NewEventBus(nil)
	defer bus.Stop()

	path := filepath.Join(t.TempDir(), "refresh.cbz")
	require.NoError(t, writeZip(path, map[string]string{
		"ComicInfo.xml": `<ComicInfo><Title>Refreshed Title</Title><Summary>Refreshed Summary</Summary><Number>42</Number><Year>2026</Year></ComicInfo>`,
	}))

	book := &model.Book{ID: "book-refresh", URL: path, SeriesID: "s1", LibraryID: "l1", Name: "Refresh"}
	media := &model.Media{BookID: book.ID, MediaType: "application/zip"}
	existing := &model.BookMetadata{BookID: book.ID, Title: "old"}

	bookRepo.On("FindByID", ctx, book.ID).Return(book, nil).Once()
	mediaRepo.On("FindByBookID", ctx, book.ID).Return(media, nil).Once()
	bookMetadataRepo.On("FindByBookID", ctx, book.ID).Return(existing, nil).Once()
	bookMetadataRepo.On("Upsert", ctx, mock.MatchedBy(func(meta *model.BookMetadata) bool {
		return meta.BookID == book.ID && meta.Title == "Refreshed Title" && meta.Summary == "Refreshed Summary" && meta.Number == "42"
	})).Return(nil).Once()

	var eventCount int32
	var wg sync.WaitGroup
	wg.Add(2)
	bus.Subscribe(model.DomainEventBookUpdated, func(_ context.Context, _ model.DomainEvent) {
		atomic.AddInt32(&eventCount, 1)
		wg.Done()
	})
	bus.Subscribe(model.DomainEventBookMetadataUpdated, func(_ context.Context, _ model.DomainEvent) {
		atomic.AddInt32(&eventCount, 1)
		wg.Done()
	})

	lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, nil, NewMetadataApplier(), bus)
	err := lifecycle.RefreshMetadata(ctx, book.ID, []string{"TITLE"})
	require.NoError(t, err)

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		assert.Equal(t, int32(2), atomic.LoadInt32(&eventCount))
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for refresh events")
	}

	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
	bookMetadataRepo.AssertExpectations(t)
}

func TestBookMetadataLifecycle_RefreshMetadata_DispatcherFilters(t *testing.T) {
	ctx := context.Background()

	t.Run("unsupported capability skips provider", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)
		libraryRepo := new(MockLibraryRepository)

		path := filepath.Join(t.TempDir(), "capability.cbz")
		require.NoError(t, writeZip(path, map[string]string{
			"ComicInfo.xml": `<ComicInfo><Title>Should Not Apply</Title></ComicInfo>`,
		}))

		book := &model.Book{ID: "book-capability", URL: path, LibraryID: "library-1"}
		media := &model.Media{BookID: book.ID, MediaType: "application/zip"}
		existing := &model.BookMetadata{BookID: book.ID, Title: "old"}
		library := &model.Library{ID: "library-1"}

		bookRepo.On("FindByID", ctx, book.ID).Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, book.ID).Return(media, nil).Once()
		bookMetadataRepo.On("FindByBookID", ctx, book.ID).Return(existing, nil).Once()
		libraryRepo.On("FindByID", ctx, "library-1").Return(library, nil).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, libraryRepo, NewMetadataApplier(), nil)
		err := lifecycle.RefreshMetadata(ctx, book.ID, []string{"THUMBNAILS"})
		require.NoError(t, err)
		bookMetadataRepo.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
		bookRepo.AssertExpectations(t)
		mediaRepo.AssertExpectations(t)
		bookMetadataRepo.AssertExpectations(t)
		libraryRepo.AssertExpectations(t)
	})

	t.Run("comic info import disabled skips provider", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)
		libraryRepo := new(MockLibraryRepository)

		path := filepath.Join(t.TempDir(), "disabled.cbz")
		require.NoError(t, writeZip(path, map[string]string{
			"ComicInfo.xml": `<ComicInfo><Title>Should Not Apply</Title></ComicInfo>`,
		}))

		importComicInfoBook := false
		book := &model.Book{ID: "book-disabled", URL: path, LibraryID: "library-1"}
		media := &model.Media{BookID: book.ID, MediaType: "application/zip"}
		existing := &model.BookMetadata{BookID: book.ID, Title: "old"}
		library := &model.Library{ID: "library-1", ImportComicInfoBook: &importComicInfoBook}

		bookRepo.On("FindByID", ctx, book.ID).Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, book.ID).Return(media, nil).Once()
		bookMetadataRepo.On("FindByBookID", ctx, book.ID).Return(existing, nil).Once()
		libraryRepo.On("FindByID", ctx, "library-1").Return(library, nil).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, libraryRepo, NewMetadataApplier(), nil)
		err := lifecycle.RefreshMetadata(ctx, book.ID, nil)
		require.NoError(t, err)
		bookMetadataRepo.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
		bookRepo.AssertExpectations(t)
		mediaRepo.AssertExpectations(t)
		bookMetadataRepo.AssertExpectations(t)
		libraryRepo.AssertExpectations(t)
	})

	t.Run("epub import disabled skips provider", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)
		libraryRepo := new(MockLibraryRepository)

		path := filepath.Join(t.TempDir(), "disabled.epub")
		require.NoError(t, writeZip(path, map[string]string{
			"OPS/content.opf": `<package><metadata><title>Should Not Apply</title></metadata></package>`,
		}))

		importEpubBook := false
		book := &model.Book{ID: "book-epub-disabled", URL: path, LibraryID: "library-1"}
		media := &model.Media{BookID: book.ID, MediaType: "application/epub+zip"}
		existing := &model.BookMetadata{BookID: book.ID, Title: "old"}
		library := &model.Library{ID: "library-1", ImportEpubBook: &importEpubBook}

		bookRepo.On("FindByID", ctx, book.ID).Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, book.ID).Return(media, nil).Once()
		bookMetadataRepo.On("FindByBookID", ctx, book.ID).Return(existing, nil).Once()
		libraryRepo.On("FindByID", ctx, "library-1").Return(library, nil).Once()

		lifecycle := NewBookMetadataLifecycle(bookRepo, mediaRepo, bookMetadataRepo, libraryRepo, NewMetadataApplier(), nil)
		err := lifecycle.RefreshMetadata(ctx, book.ID, nil)
		require.NoError(t, err)
		bookMetadataRepo.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
		bookRepo.AssertExpectations(t)
		mediaRepo.AssertExpectations(t)
		bookMetadataRepo.AssertExpectations(t)
		libraryRepo.AssertExpectations(t)
	})

	t.Run("barcode isbn provider obeys capability and library flag", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)
		libraryRepo := new(MockLibraryRepository)
		barcodeProvider := &recordingBarcodeISBNProvider{isbn: "9780306406157"}

		importBarcodeIsbn := true
		book := &model.Book{ID: "book-barcode", URL: "/books/book.pdf", LibraryID: "library-1"}
		media := &model.Media{BookID: book.ID, MediaType: string(model.MediaTypePDF), PageCount: 1}
		existing := &model.BookMetadata{BookID: book.ID, ISBN: "old"}
		library := &model.Library{ID: "library-1", ImportBarcodeIsbn: &importBarcodeIsbn}

		bookRepo.On("FindByID", ctx, book.ID).Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, book.ID).Return(media, nil).Once()
		bookMetadataRepo.On("FindByBookID", ctx, book.ID).Return(existing, nil).Once()
		libraryRepo.On("FindByID", ctx, "library-1").Return(library, nil).Once()
		bookMetadataRepo.On("Upsert", ctx, mock.MatchedBy(func(meta *model.BookMetadata) bool {
			return meta.BookID == book.ID && meta.ISBN == "9780306406157"
		})).Return(nil).Once()

		lifecycle := NewBookMetadataLifecycle(
			bookRepo,
			mediaRepo,
			bookMetadataRepo,
			libraryRepo,
			NewMetadataApplier(),
			nil,
			WithBarcodeISBNProvider(barcodeProvider),
		)
		err := lifecycle.RefreshMetadata(ctx, book.ID, []string{"ISBN"})
		require.NoError(t, err)

		require.Len(t, barcodeProvider.calls, 1)
		assert.Equal(t, "/books/book.pdf", barcodeProvider.calls[0].path)
		bookRepo.AssertExpectations(t)
		mediaRepo.AssertExpectations(t)
		bookMetadataRepo.AssertExpectations(t)
		libraryRepo.AssertExpectations(t)
	})

	t.Run("barcode isbn disabled skips provider", func(t *testing.T) {
		bookRepo := new(MockBookRepository)
		mediaRepo := new(MockMediaRepository)
		bookMetadataRepo := new(MockBookMetadataRepository)
		libraryRepo := new(MockLibraryRepository)
		barcodeProvider := &recordingBarcodeISBNProvider{isbn: "9780306406157"}

		importBarcodeIsbn := false
		book := &model.Book{ID: "book-barcode-disabled", URL: "/books/book.pdf", LibraryID: "library-1"}
		media := &model.Media{BookID: book.ID, MediaType: string(model.MediaTypePDF), PageCount: 1}
		existing := &model.BookMetadata{BookID: book.ID, ISBN: "old"}
		library := &model.Library{ID: "library-1", ImportBarcodeIsbn: &importBarcodeIsbn}

		bookRepo.On("FindByID", ctx, book.ID).Return(book, nil).Once()
		mediaRepo.On("FindByBookID", ctx, book.ID).Return(media, nil).Once()
		bookMetadataRepo.On("FindByBookID", ctx, book.ID).Return(existing, nil).Once()
		libraryRepo.On("FindByID", ctx, "library-1").Return(library, nil).Once()

		lifecycle := NewBookMetadataLifecycle(
			bookRepo,
			mediaRepo,
			bookMetadataRepo,
			libraryRepo,
			NewMetadataApplier(),
			nil,
			WithBarcodeISBNProvider(barcodeProvider),
		)
		err := lifecycle.RefreshMetadata(ctx, book.ID, []string{"ISBN"})
		require.NoError(t, err)

		assert.Empty(t, barcodeProvider.calls)
		bookMetadataRepo.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
		bookRepo.AssertExpectations(t)
		mediaRepo.AssertExpectations(t)
		bookMetadataRepo.AssertExpectations(t)
		libraryRepo.AssertExpectations(t)
	})
}

func TestBookMetadataLifecycle_RefreshMetadata_ReadLists(t *testing.T) {
	ctx := context.Background()

	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	bookMetadataRepo := new(MockBookMetadataRepository)
	libraryRepo := new(MockLibraryRepository)
	readListAdder := &recordingBookMetadataReadListAdder{}

	path := filepath.Join(t.TempDir(), "readlists.cbz")
	require.NoError(t, writeZip(path, map[string]string{
		"ComicInfo.xml": `<ComicInfo><Title>Should Not Apply</Title><AlternateSeries>Event</AlternateSeries><AlternateNumber>2</AlternateNumber><StoryArc>Arc One, Arc Two</StoryArc></ComicInfo>`,
	}))

	importComicInfoBook := false
	importComicInfoReadList := true
	book := &model.Book{ID: "book-readlist", URL: path, LibraryID: "library-1", Name: "Readlist Book"}
	media := &model.Media{BookID: book.ID, MediaType: "application/zip"}
	existing := &model.BookMetadata{BookID: book.ID, Title: "old"}
	library := &model.Library{
		ID:                      "library-1",
		ImportComicInfoBook:     &importComicInfoBook,
		ImportComicInfoReadList: &importComicInfoReadList,
	}

	bookRepo.On("FindByID", ctx, book.ID).Return(book, nil).Once()
	mediaRepo.On("FindByBookID", ctx, book.ID).Return(media, nil).Once()
	bookMetadataRepo.On("FindByBookID", ctx, book.ID).Return(existing, nil).Once()
	libraryRepo.On("FindByID", ctx, "library-1").Return(library, nil).Once()

	lifecycle := NewBookMetadataLifecycle(
		bookRepo,
		mediaRepo,
		bookMetadataRepo,
		libraryRepo,
		NewMetadataApplier(),
		nil,
		WithBookMetadataReadListAdder(readListAdder),
	)

	err := lifecycle.RefreshMetadata(ctx, book.ID, []string{"READ_LISTS"})
	require.NoError(t, err)
	bookMetadataRepo.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
	require.Len(t, readListAdder.calls, 3)
	assert.Equal(t, "Event", readListAdder.calls[0].name)
	assert.Equal(t, book, readListAdder.calls[0].book)
	require.NotNil(t, readListAdder.calls[0].number)
	assert.Equal(t, 2, *readListAdder.calls[0].number)
	assert.Equal(t, "Arc One", readListAdder.calls[1].name)
	assert.Nil(t, readListAdder.calls[1].number)
	assert.Equal(t, "Arc Two", readListAdder.calls[2].name)
	assert.Nil(t, readListAdder.calls[2].number)

	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
	bookMetadataRepo.AssertExpectations(t)
	libraryRepo.AssertExpectations(t)
}

func TestBookMetadataLifecycle_ConvertHelpers(t *testing.T) {
	lifecycle := NewBookMetadataLifecycle(nil, nil, nil, nil, NewMetadataApplier(), nil)

	t.Run("convert comic info with default release day", func(t *testing.T) {
		patch := lifecycle.convertComicInfo(&metadata.ComicInfo{
			Title:           "Comic",
			Summary:         "Summary",
			Number:          "5.5",
			AlternateSeries: "Event",
			AlternateNumber: "not-a-number",
			StoryArc:        "Arc Without Number, Second Arc",
			GTIN:            "978-0-306-40615-7",
			Year:            2024,
			Writer:          "Alice",
			Penciller:       "Bob",
			Tags:            "tag1, Tag2",
			Web:             "https://example.org https://example.net/path",
		})

		require.NotNil(t, patch)
		require.NotNil(t, patch.Title)
		require.NotNil(t, patch.Summary)
		require.NotNil(t, patch.Number)
		require.NotNil(t, patch.NumberSort)
		require.NotNil(t, patch.ISBN)
		require.NotNil(t, patch.ReleaseDate)
		assert.Equal(t, "Comic", *patch.Title)
		assert.Equal(t, "Summary", *patch.Summary)
		assert.Equal(t, "5.5", *patch.Number)
		assert.Equal(t, 5.5, *patch.NumberSort)
		assert.Equal(t, "9780306406157", *patch.ISBN)
		assert.Equal(t, time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC), *patch.ReleaseDate)
		assert.ElementsMatch(t, []model.Author{
			model.NewAuthor("Alice", "writer"),
			model.NewAuthor("Bob", "penciller"),
		}, patch.Authors)
		assert.Equal(t, []string{"tag1", "tag2"}, patch.Tags)
		assert.Equal(t, []model.WebLink{
			{Label: "example.org", URL: "https://example.org"},
			{Label: "example.net", URL: "https://example.net/path"},
		}, patch.Links)
		assertReadListEntries(t, patch.ReadLists, []expectedReadListEntry{
			{name: "Event"},
			{name: "Arc Without Number"},
			{name: "Second Arc"},
		})
	})

	t.Run("convert epub metadata with supported date formats", func(t *testing.T) {
		testCases := []struct {
			name       string
			date       string
			expected   time.Time
			id         string
			expectISBN bool
		}{
			{name: "full date", date: "2025-02-14", expected: time.Date(2025, time.February, 14, 0, 0, 0, 0, time.UTC), id: "9780306406157", expectISBN: true},
			{name: "year month", date: "2025-02", expected: time.Date(2025, time.February, 1, 0, 0, 0, 0, time.UTC), id: "0306406152", expectISBN: true},
			{name: "year only", date: "2025", expected: time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC), id: "not-isbn", expectISBN: false},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				patch := lifecycle.convertEpubMetadata(&metadata.EpubMetadata{
					Title:       "Epub",
					Description: "Desc",
					Date:        tc.date,
					Identifier:  tc.id,
					Creator:     "Creator",
					SeriesIndex: "3.5",
				})
				require.NotNil(t, patch)
				require.NotNil(t, patch.Title)
				require.NotNil(t, patch.Summary)
				require.NotNil(t, patch.ReleaseDate)
				assert.Equal(t, "Epub", *patch.Title)
				assert.Equal(t, "Desc", *patch.Summary)
				require.NotNil(t, patch.Number)
				require.NotNil(t, patch.NumberSort)
				assert.Equal(t, "3.5", *patch.Number)
				assert.Equal(t, 3.5, *patch.NumberSort)
				assert.Equal(t, tc.expected, *patch.ReleaseDate)
				assert.Equal(t, []model.Author{model.NewAuthor("Creator", "writer")}, patch.Authors)
				if tc.expectISBN {
					require.NotNil(t, patch.ISBN)
					assert.Equal(t, tc.id, *patch.ISBN)
				} else {
					assert.Nil(t, patch.ISBN)
				}
			})
		}
	})

	t.Run("convert epub metadata selects first valid identifier", func(t *testing.T) {
		patch := lifecycle.convertEpubMetadata(&metadata.EpubMetadata{
			Identifiers: []string{
				"not-isbn",
				"isbn:9780306406158",
				"ISBN:978-0-306-40615-7",
				"0306406152",
			},
		})
		require.NotNil(t, patch)
		require.NotNil(t, patch.ISBN)
		assert.Equal(t, "9780306406157", *patch.ISBN)
	})

	t.Run("convert epub metadata with creator roles", func(t *testing.T) {
		patch := lifecycle.convertEpubMetadata(&metadata.EpubMetadata{
			Creators: []metadata.EpubCreator{
				{Name: "Alice", Role: "writer"},
				{Name: "Bob", Role: "penciller"},
				{Name: "Carol", Role: "translator"},
			},
		})
		require.NotNil(t, patch)
		assert.Equal(t, []model.Author{
			model.NewAuthor("Alice", "writer"),
			model.NewAuthor("Bob", "penciller"),
			model.NewAuthor("Carol", "translator"),
		}, patch.Authors)
	})

	t.Run("convert epub metadata invalid date", func(t *testing.T) {
		patch := lifecycle.convertEpubMetadata(&metadata.EpubMetadata{Date: "not-a-date"})
		require.NotNil(t, patch)
		assert.Nil(t, patch.ReleaseDate)
	})

	t.Run("utility helpers", func(t *testing.T) {
		assert.Equal(t, "0306406152", validISBN("0306406152"))
		assert.Equal(t, "9780306406157", validISBN("9780306406157"))
		assert.Empty(t, validISBN("123"))
		assert.Equal(t, "1", FormatNumber(1.0))
		assert.Equal(t, "1.25", FormatNumber(1.25))
	})
}

type recordingBookMetadataReadListAdder struct {
	calls []recordedReadListAdd
}

type recordedReadListAdd struct {
	name   string
	book   *model.Book
	number *int
}

func (r *recordingBookMetadataReadListAdder) AddBookToReadList(_ context.Context, name string, book *model.Book, number *int) error {
	r.calls = append(r.calls, recordedReadListAdd{name: name, book: book, number: number})
	return nil
}

type recordingBarcodeISBNProvider struct {
	isbn  string
	err   error
	calls []recordedBarcodeISBNCall
}

type recordedBarcodeISBNCall struct {
	path  string
	media *model.Media
}

func (r *recordingBarcodeISBNProvider) FindISBN(_ context.Context, path string, media *model.Media) (string, error) {
	r.calls = append(r.calls, recordedBarcodeISBNCall{path: path, media: media})
	return r.isbn, r.err
}

type expectedReadListEntry struct {
	name      string
	number    int
	hasNumber bool
}

func assertReadListEntries(t *testing.T, actual []BookMetadataReadListEntry, expected []expectedReadListEntry) {
	t.Helper()
	require.Len(t, actual, len(expected))
	for i, want := range expected {
		assert.Equal(t, want.name, actual[i].Name)
		if want.hasNumber || want.number != 0 {
			require.NotNil(t, actual[i].Number)
			assert.Equal(t, want.number, *actual[i].Number)
		} else {
			assert.Nil(t, actual[i].Number)
		}
	}
}
