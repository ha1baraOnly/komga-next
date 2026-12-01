package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

func strPtr(s string) *string  { return &s }
func boolPtrTest(v bool) *bool { return &v }
func intPtr(v int) *int        { return &v }

func TestBookDTOBehaviorConversions(t *testing.T) {
	now := time.Date(2026, 2, 14, 10, 20, 30, 0, time.UTC)

	t.Run("restrict url only keeps file name when requested", func(t *testing.T) {
		book := BookDTO{URL: "/data/books/Series/Book.cbz"}
		restricted := book.RestrictUrl(true)
		if restricted.URL != "Book.cbz" {
			t.Fatalf("restricted URL = %s", restricted.URL)
		}
		if got := book.RestrictUrl(false); got.URL != book.URL {
			t.Fatalf("restrict false changed URL: %s", got.URL)
		}
	})

	t.Run("to book dto fills defaults when media and metadata are missing", func(t *testing.T) {
		deleted := now.Add(2 * time.Hour)
		book := &model.Book{
			ID:               "book-1",
			SeriesID:         "series-1",
			LibraryID:        "library-1",
			Name:             "Book Name",
			URL:              "/books/book-1.cbz",
			Number:           12.7,
			FileLastModified: now.Add(-time.Hour),
			FileSize:         2048,
			FileHash:         "hash",
			DeletedDate:      &deleted,
			OneShot:          true,
			CreatedAt:        now,
			UpdatedAt:        now.Add(time.Hour),
		}

		dto := ToBookDTO(book)
		if dto.Media.Status != string(model.MediaStatusUnknown) || dto.Media.PagesCount != 0 {
			t.Fatalf("unexpected media defaults: %+v", dto.Media)
		}
		if dto.Metadata.Title != "Book Name" {
			t.Fatalf("metadata title = %s", dto.Metadata.Title)
		}
		if dto.Metadata.Authors == nil || dto.Metadata.Tags == nil || dto.Metadata.Links == nil {
			t.Fatalf("metadata slices must not be nil: %+v", dto.Metadata)
		}
		if !dto.Deleted {
			t.Fatalf("deleted flag should be true")
		}
		if dto.Number != 12 {
			t.Fatalf("dto number = %d", dto.Number)
		}
		if dto.Size == "" {
			t.Fatalf("size should be formatted")
		}
	})

	t.Run("to book metadata dto preserves domain values", func(t *testing.T) {
		release := now.AddDate(-1, 0, 0)
		meta := &model.BookMetadata{
			Title:           "Title",
			TitleLock:       true,
			Summary:         "Summary",
			SummaryLock:     true,
			Number:          "7",
			NumberLock:      true,
			NumberSort:      7.5,
			NumberSortLock:  true,
			ReleaseDate:     &release,
			ReleaseDateLock: true,
			Authors: model.Authors{
				{Name: "A", Role: "writer"},
			},
			AuthorsLock: true,
			Tags:        nil,
			TagsLock:    true,
			ISBN:        "isbn-1",
			ISBNLock:    true,
			Links: model.WebLinks{
				{Label: "Official", URL: "https://example.test"},
			},
			LinksLock: true,
			CreatedAt: now,
			UpdatedAt: now.Add(time.Hour),
		}
		dto := ToBookMetadataDTO(meta)
		if dto.Title != "Title" || dto.NumberSort != FloatNumber(7.5) {
			t.Fatalf("metadata conversion mismatch: %+v", dto)
		}
		if dto.ReleaseDate == nil || *dto.ReleaseDate != "2025-02-14" {
			t.Fatalf("release date = %v", dto.ReleaseDate)
		}
		if dto.Tags == nil || len(dto.Tags) != 0 {
			t.Fatalf("tags should become empty slice")
		}
		if len(dto.Authors) != 1 || dto.Authors[0].Name != "A" {
			t.Fatalf("authors mismatch: %+v", dto.Authors)
		}
		if len(dto.Links) != 1 || dto.Links[0].URL != "https://example.test" {
			t.Fatalf("links mismatch: %+v", dto.Links)
		}
	})

	t.Run("to book metadata dto nil returns non nil collections", func(t *testing.T) {
		dto := ToBookMetadataDTO(nil)
		if dto.Authors == nil || dto.Tags == nil || dto.Links == nil {
			t.Fatalf("nil metadata should still provide empty slices: %+v", dto)
		}
	})

	t.Run("to book dto prefers explicit media and metadata when provided", func(t *testing.T) {
		release := now.AddDate(0, -1, 0)
		book := &model.Book{
			ID:        "book-2",
			Name:      "Book 2",
			Number:    2,
			CreatedAt: now,
			UpdatedAt: now,
			Metadata: &model.BookMetadata{
				Title:       "Meta Title",
				NumberSort:  2.0,
				ReleaseDate: &release,
				Authors: model.Authors{
					{Name: "Author 2", Role: "writer"},
				},
				Links: model.WebLinks{{Label: "L", URL: "https://example.test/l"}},
			},
			Media: &model.Media{
				Status:    model.MediaStatusReady,
				MediaType: "application/pdf",
				PageCount: 9,
			},
		}

		dto := ToBookDTO(book)
		if dto.Metadata.Title != "Meta Title" {
			t.Fatalf("expected metadata title from explicit metadata, got %s", dto.Metadata.Title)
		}
		if dto.Media.Status != string(model.MediaStatusReady) || dto.Media.MediaProfile != "PDF" {
			t.Fatalf("explicit media should be preserved: %+v", dto.Media)
		}
	})

	t.Run("to media dto maps profiles by media type", func(t *testing.T) {
		cases := []struct {
			mediaType string
			profile   string
		}{
			{mediaType: "application/vnd.comicbook+zip", profile: "DIVINA"},
			{mediaType: "application/epub+zip", profile: "EPUB"},
			{mediaType: "application/pdf", profile: "PDF"},
			{mediaType: "text/plain", profile: ""},
		}
		for _, c := range cases {
			got := ToMediaDTO(&model.Media{Status: model.MediaStatusReady, MediaType: c.mediaType, PageCount: 3})
			if got.MediaProfile != c.profile {
				t.Fatalf("mediaType=%s profile=%s want=%s", c.mediaType, got.MediaProfile, c.profile)
			}
		}
	})

	t.Run("page dto conversions preserve dimensions and numbering", func(t *testing.T) {
		page := model.MediaPage{FileName: "001.jpg", MediaType: "image/jpeg", Width: 1000, Height: 1500, FileSize: 4096}
		converted := ToPageDTO(page, 2)
		if converted.Number != 2 || converted.Width == nil || converted.Height == nil || converted.SizeBytes == nil {
			t.Fatalf("converted page mismatch: %+v", converted)
		}

		pages := []model.MediaPage{{FileName: "a.jpg"}, {FileName: "b.jpg"}}
		list := ToPageDTOList(pages)
		if len(list) != 2 || list[0].Number != 1 || list[1].Number != 2 {
			t.Fatalf("page list numbering mismatch: %+v", list)
		}
	})

	t.Run("book list conversion keeps item order", func(t *testing.T) {
		books := []*model.Book{{ID: "b1", Name: "B1"}, {ID: "b2", Name: "B2"}}
		got := ToBookDTOList(books)
		if len(got) != 2 || got[0].ID != "b1" || got[1].ID != "b2" {
			t.Fatalf("book list conversion mismatch: %+v", got)
		}
	})

	t.Run("repository dto conversion maps metadata media and read progress", func(t *testing.T) {
		repoDTO := &repository.BookDTO{
			ID:               "book-repo",
			SeriesID:         "series-1",
			SeriesTitle:      "Series",
			LibraryID:        "library-1",
			Name:             "Repo Book",
			URL:              "/repo/book.cbz",
			Number:           3,
			FileSize:         1234,
			FileHash:         "hash",
			FileLastModified: "2026-02-14T09:00:00Z",
			OneShot:          true,
			Deleted:          false,
			CreatedAt:        "2026-02-14T08:00:00Z",
			UpdatedAt:        "2026-02-14T08:30:00Z",
			Title:            "Repo Title",
			NumberSort:       3,
			Summary:          "Summary",
			ReleaseDate:      "2026-02-01",
			ISBN:             "isbn",
			Authors:          []repository.Author{{Name: "Author", Role: "writer"}},
			Tags:             nil,
			MediaStatus:      string(model.MediaStatusReady),
			MediaType:        "application/epub+zip",
			PageCount:        22,
			ReadProgress: &repository.ReadProgressDTO{
				Page:           7,
				Completed:      false,
				ReadDate:       "2026-02-14T08:10:00Z",
				CreatedAt:      "2026-02-14T08:00:00Z",
				LastModifiedAt: "invalid-time",
				DeviceID:       "device-1",
				DeviceName:     "Kobo",
			},
		}

		converted := RepositoryBookDTOToResponse(repoDTO)
		if converted.Media.MediaProfile != "EPUB" {
			t.Fatalf("media profile = %s", converted.Media.MediaProfile)
		}
		if converted.Metadata.ReleaseDate == nil || *converted.Metadata.ReleaseDate != "2026-02-01" {
			t.Fatalf("release date mismatch: %v", converted.Metadata.ReleaseDate)
		}
		if converted.Metadata.Tags == nil || len(converted.Metadata.Tags) != 0 {
			t.Fatalf("tags should default to empty slice")
		}
		if converted.ReadProgress == nil || converted.ReadProgress.Page != 7 {
			t.Fatalf("read progress mismatch: %+v", converted.ReadProgress)
		}
		if !converted.ReadProgress.ReadDate.Time().Equal(time.Date(2026, 2, 14, 8, 10, 0, 0, time.UTC)) {
			t.Fatalf("read date mismatch: %v", converted.ReadProgress.ReadDate)
		}
	})

	t.Run("repository helpers handle nil and lists", func(t *testing.T) {
		if got := repoBookDTOToAPIBookDTO(nil); got.ID != "" || got.Name != "" || got.ReadProgress != nil {
			t.Fatalf("nil repo dto should produce zero-value BookDTO fields, got: %+v", got)
		}

		list := ToBookDTOListFromRepository([]repository.BookDTO{{ID: "r1"}, {ID: "r2"}})
		if len(list) != 2 || list[0].ID != "r1" || list[1].ID != "r2" {
			t.Fatalf("repo list conversion mismatch: %+v", list)
		}

		authors := ToAuthorDTOList([]repository.Author{{Name: "A1", Role: "writer"}})
		if len(authors) != 1 || authors[0].Role != "writer" {
			t.Fatalf("author conversion mismatch: %+v", authors)
		}
	})

	t.Run("update request to model and patch preserve patch semantics", func(t *testing.T) {
		title := "patched"
		number := "12"
		summary := "summary"
		release := "2026-02-14"
		numberSort := json.Number("12.5")
		flagTrue := true
		request := &UpdateBookMetadataRequest{
			Title:           &title,
			TitleLock:       &flagTrue,
			Summary:         &summary,
			SummaryLock:     &flagTrue,
			Number:          &number,
			NumberLock:      &flagTrue,
			NumberSort:      &numberSort,
			NumberSortLock:  &flagTrue,
			ReleaseDate:     &release,
			ReleaseDateLock: &flagTrue,
			Authors:         []AuthorDTO{{Name: "A", Role: "writer"}},
			AuthorsLock:     &flagTrue,
			Tags:            []string{"t1"},
			TagsLock:        &flagTrue,
			ISBN:            &title,
			ISBNLock:        &flagTrue,
			Links:           []WebLinkDTO{{Label: "l", URL: "u"}},
			LinksLock:       &flagTrue,
		}

		modelMeta := request.ToModel()
		if modelMeta.Title != "patched" || modelMeta.NumberSort != 12.5 {
			t.Fatalf("to model mismatch: %+v", modelMeta)
		}
		if modelMeta.ReleaseDate == nil || modelMeta.ReleaseDate.Format("2006-01-02") != "2026-02-14" {
			t.Fatalf("release date mismatch: %v", modelMeta.ReleaseDate)
		}
		if len(modelMeta.Authors) != 1 || len(modelMeta.Links) != 1 {
			t.Fatalf("nested conversions missing: %+v", modelMeta)
		}

		patch := request.ToPatch()
		if patch.NumberSort == nil || *patch.NumberSort != 12.5 {
			t.Fatalf("patch number sort mismatch: %+v", patch.NumberSort)
		}
		if patch.ReleaseDate == nil || patch.ReleaseDate.Format("2006-01-02") != "2026-02-14" {
			t.Fatalf("patch release date mismatch: %v", patch.ReleaseDate)
		}

		invalid := json.Number("not-a-number")
		request.NumberSort = &invalid
		if got := request.ToPatch(); got.NumberSort != nil {
			t.Fatalf("invalid number sort should be nil, got=%v", *got.NumberSort)
		}
	})

	t.Run("helpers keep nil slices when request omits values", func(t *testing.T) {
		request := &UpdateBookMetadataRequest{}
		modelMeta := request.ToModel()
		if modelMeta.Authors != nil || modelMeta.Links != nil {
			t.Fatalf("empty request should keep nil collections: %+v", modelMeta)
		}
		if patch := request.ToPatch(); patch.Authors != nil || patch.Links != nil {
			t.Fatalf("empty patch should keep nil optional collections: %+v", patch)
		}
	})
}

func TestSeriesDTOBehaviorConversions(t *testing.T) {
	now := time.Date(2026, 2, 14, 11, 0, 0, 0, time.UTC)

	t.Run("restrict url blanks it only when requested", func(t *testing.T) {
		series := SeriesDTO{URL: "/data/series"}
		if got := series.RestrictUrl(true); got.URL != "" {
			t.Fatalf("restricted URL should be empty, got %s", got.URL)
		}
		if got := series.RestrictUrl(false); got.URL != "/data/series" {
			t.Fatalf("restrict false changed URL: %s", got.URL)
		}
	})

	t.Run("to series dto fills defaults without metadata", func(t *testing.T) {
		deleted := now.Add(time.Hour)
		series := &model.Series{
			ID:               "series-1",
			LibraryID:        "library-1",
			Name:             "Series",
			URL:              "/series",
			FileLastModified: now,
			BookCount:        5,
			DeletedDate:      &deleted,
			OneShot:          true,
			CreatedAt:        now,
			UpdatedAt:        now.Add(time.Hour),
		}
		dto := ToSeriesDTO(series)
		if dto.Metadata.Title != "Series" || dto.Metadata.Status != string(model.SeriesStatusOngoing) {
			t.Fatalf("default metadata mismatch: %+v", dto.Metadata)
		}
		if dto.Metadata.Genres == nil || dto.Metadata.Tags == nil || dto.Metadata.SharingLabels == nil {
			t.Fatalf("default metadata slices must not be nil")
		}
		if dto.BooksUnreadCount != 5 || dto.BooksReadCount != 0 || !dto.Deleted {
			t.Fatalf("default counters mismatch: %+v", dto)
		}
		if dto.BooksMetadata.Authors == nil || dto.BooksMetadata.Tags == nil {
			t.Fatalf("books metadata slices must not be nil")
		}
	})

	t.Run("to series metadata dto preserves explicit metadata", func(t *testing.T) {
		age := 16
		total := 12
		meta := &model.SeriesMetadata{
			Status:               model.SeriesStatusEnded,
			StatusLock:           true,
			Title:                "Meta Title",
			TitleLock:            true,
			TitleSort:            "title sort",
			TitleSortLock:        true,
			Summary:              "summary",
			SummaryLock:          true,
			ReadingDirection:     model.ReadingDirectionRightToLeft,
			ReadingDirectionLock: true,
			Publisher:            "Pub",
			PublisherLock:        true,
			AgeRating:            &age,
			AgeRatingLock:        true,
			Language:             "en",
			LanguageLock:         true,
			Genres:               model.StringSlice{"Action"},
			GenresLock:           true,
			Tags:                 model.StringSlice{"Tag"},
			TagsLock:             true,
			TotalBookCount:       &total,
			TotalBookCountLock:   true,
			SharingLabels:        model.StringSlice{"safe"},
			SharingLabelsLock:    true,
			LinksLock:            true,
			AlternateTitlesLock:  true,
			CreatedAt:            now,
			UpdatedAt:            now.Add(time.Hour),
		}

		dto := ToSeriesMetadataDTO(meta)
		if dto.Status != string(model.SeriesStatusEnded) || dto.ReadingDirection != string(model.ReadingDirectionRightToLeft) {
			t.Fatalf("metadata mapping mismatch: %+v", dto)
		}
		if dto.AgeRating == nil || *dto.AgeRating != 16 || dto.TotalBookCount == nil || *dto.TotalBookCount != 12 {
			t.Fatalf("pointer fields mismatch: %+v", dto)
		}

		nilMeta := ToSeriesMetadataDTO(nil)
		if nilMeta.Genres == nil || nilMeta.Tags == nil || nilMeta.SharingLabels == nil || nilMeta.Links == nil || nilMeta.AlternateTitles == nil {
			t.Fatalf("nil metadata must return empty slices: %+v", nilMeta)
		}
	})

	t.Run("to series dto with metadata normalizes nil slices", func(t *testing.T) {
		series := &model.Series{ID: "series-2", Name: "Series-2", CreatedAt: now, UpdatedAt: now}
		meta := &model.SeriesMetadata{
			Status:        model.SeriesStatusOngoing,
			Title:         "Title",
			TitleSort:     "Title",
			Genres:        nil,
			Tags:          nil,
			SharingLabels: nil,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		dto := ToSeriesDTOWithMetadata(series, meta)
		if dto.Metadata.Genres == nil || dto.Metadata.Tags == nil || dto.Metadata.SharingLabels == nil {
			t.Fatalf("nil slices should be normalized: %+v", dto.Metadata)
		}
	})

	t.Run("to series dto uses attached metadata when present", func(t *testing.T) {
		series := &model.Series{
			ID:        "series-3",
			Name:      "Series-3",
			CreatedAt: now,
			UpdatedAt: now,
			Metadata: &model.SeriesMetadata{
				Status:    model.SeriesStatusEnded,
				Title:     "Attached Title",
				TitleSort: "Attached Title",
				CreatedAt: now,
				UpdatedAt: now,
			},
		}
		dto := ToSeriesDTO(series)
		if dto.Metadata.Status != string(model.SeriesStatusEnded) || dto.Metadata.Title != "Attached Title" {
			t.Fatalf("attached metadata should be used: %+v", dto.Metadata)
		}
	})

	t.Run("series list conversion keeps order", func(t *testing.T) {
		list := ToSeriesDTOList([]*model.Series{{ID: "s1"}, {ID: "s2"}})
		if len(list) != 2 || list[0].ID != "s1" || list[1].ID != "s2" {
			t.Fatalf("series list mismatch: %+v", list)
		}
	})

	t.Run("repository series dto conversion keeps defaults and fallbacks", func(t *testing.T) {
		age := 14
		total := 4
		repoDTO := &repository.SeriesDTO{
			ID:                     "series-repo",
			LibraryID:              "lib",
			Name:                   "Repo Series",
			URL:                    "/repo/series",
			BookCount:              4,
			OneShot:                true,
			Deleted:                false,
			CreatedAt:              "2026-02-14T01:00:00Z",
			UpdatedAt:              "2026-02-14T02:00:00Z",
			FileLastModified:       "2026-02-14T03:00:00Z",
			Title:                  "Repo Title",
			TitleSort:              "Repo Title",
			Status:                 "ONGOING",
			ReadingDirection:       "LEFT_TO_RIGHT",
			Publisher:              "Pub",
			AgeRating:              &age,
			Language:               "en",
			TotalBookCount:         &total,
			Genres:                 nil,
			Tags:                   nil,
			SharingLabels:          nil,
			MetadataCreatedAt:      "2026-02-14T01:10:00Z",
			MetadataUpdatedAt:      "2026-02-14T02:10:00Z",
			BooksReadCount:         1,
			BooksUnreadCount:       2,
			BooksInProgressCount:   1,
			BooksMetadataAuthors:   nil,
			BooksMetadataTags:      nil,
			BooksMetadataSummary:   "summary",
			BooksMetadataCreatedAt: "invalid-time",
			BooksMetadataUpdatedAt: "",
		}

		converted := ToSeriesDTOFromRepo(repoDTO)
		if converted.Metadata.Genres == nil || converted.Metadata.Tags == nil || converted.Metadata.SharingLabels == nil {
			t.Fatalf("metadata slices should default to empty: %+v", converted.Metadata)
		}
		if converted.BooksMetadata.Authors == nil || converted.BooksMetadata.Tags == nil {
			t.Fatalf("books metadata slices should default to empty: %+v", converted.BooksMetadata)
		}
		if !converted.BooksMetadata.Created.Time().Equal(converted.Created.Time()) {
			t.Fatalf("invalid books metadata created should fallback to series created")
		}
		if !converted.BooksMetadata.LastModified.Time().Equal(converted.LastModified.Time()) {
			t.Fatalf("invalid books metadata updated should fallback to series updated")
		}

		withAuthors := *repoDTO
		withAuthors.BooksMetadataAuthors = []repository.Author{{Name: "A", Role: "writer"}}
		withAuthors.BooksMetadataTags = []string{"tag"}
		withAuthors.BooksMetadataReleaseDate = "2026-02-01"
		convertedWithAuthors := ToSeriesDTOFromRepo(&withAuthors)
		if len(convertedWithAuthors.BooksMetadata.Authors) != 1 || convertedWithAuthors.BooksMetadata.Authors[0].Name != "A" {
			t.Fatalf("author mapping mismatch: %+v", convertedWithAuthors.BooksMetadata.Authors)
		}
		if convertedWithAuthors.BooksMetadata.ReleaseDate == nil || *convertedWithAuthors.BooksMetadata.ReleaseDate != "2026-02-01" {
			t.Fatalf("release date mapping mismatch: %v", convertedWithAuthors.BooksMetadata.ReleaseDate)
		}
	})

	t.Run("series repository list conversion keeps order", func(t *testing.T) {
		items := ToSeriesDTOListFromRepository([]repository.SeriesDTO{{ID: "a"}, {ID: "b"}})
		if len(items) != 2 || items[0].ID != "a" || items[1].ID != "b" {
			t.Fatalf("repo series list mismatch: %+v", items)
		}
	})

	t.Run("update series request maps optional fields", func(t *testing.T) {
		var request UpdateSeriesMetadataRequest
		body := `{
			"status": "ENDED", "statusLock": true,
			"title": "Series Title", "titleLock": true,
			"titleSort": "Series Title", "titleSortLock": true,
			"summary": "Summary", "summaryLock": true,
			"readingDirection": "WEBTOON", "readingDirectionLock": true,
			"publisher": "Pub", "publisherLock": true,
			"ageRating": 15, "ageRatingLock": true,
			"language": "ja", "languageLock": true,
			"genres": ["action"], "genresLock": true,
			"tags": ["tag"], "tagsLock": true,
			"totalBookCount": 9, "totalBookCountLock": true,
			"sharingLabels": ["share"], "sharingLabelsLock": true,
			"links": [{"label": "site", "url": "https://example.com"}], "linksLock": true,
			"alternateTitles": [{"label": "en", "title": "Alt"}], "alternateTitlesLock": true
		}`
		if err := json.Unmarshal([]byte(body), &request); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}

		converted := request.ToUpdate()
		if converted.Status == nil || *converted.Status != model.SeriesStatusEnded {
			t.Fatalf("status mismatch: %+v", converted)
		}
		if converted.ReadingDirection == nil || *converted.ReadingDirection != model.ReadingDirectionWebtoon {
			t.Fatalf("reading direction mismatch: %+v", converted)
		}
		if converted.Title == nil || *converted.Title != "Series Title" {
			t.Fatalf("title mismatch: %+v", converted)
		}
		if converted.Publisher == nil || *converted.Publisher != "Pub" || converted.Language == nil || *converted.Language != "ja" {
			t.Fatalf("string fields mismatch: %+v", converted)
		}
		if converted.AgeRating == nil || *converted.AgeRating != 15 || converted.TotalBookCount == nil || *converted.TotalBookCount != 9 {
			t.Fatalf("pointer fields mismatch: %+v", converted)
		}
		if converted.ClearAgeRating || converted.ClearTotalBookCount {
			t.Fatalf("clear flags should be off for valued fields: %+v", converted)
		}
		for name, lock := range map[string]*bool{
			"statusLock": converted.StatusLock, "titleLock": converted.TitleLock,
			"readingDirectionLock": converted.ReadingDirectionLock, "publisherLock": converted.PublisherLock,
			"ageRatingLock": converted.AgeRatingLock, "languageLock": converted.LanguageLock,
			"genresLock": converted.GenresLock, "tagsLock": converted.TagsLock,
			"totalBookCountLock": converted.TotalBookCountLock, "sharingLabelsLock": converted.SharingLabelsLock,
			"linksLock": converted.LinksLock, "alternateTitlesLock": converted.AlternateTitlesLock,
		} {
			if lock == nil || !*lock {
				t.Fatalf("%s not converted: %+v", name, converted)
			}
		}
		if len(converted.Genres) != 1 || converted.Genres[0] != "action" || len(converted.Tags) != 1 || len(converted.SharingLabels) != 1 {
			t.Fatalf("slice fields mismatch: %+v", converted)
		}
		if len(converted.Links) != 1 || converted.Links[0].URL != "https://example.com" {
			t.Fatalf("links mismatch: %+v", converted.Links)
		}
		if len(converted.AlternateTitles) != 1 || converted.AlternateTitles[0].Title != "Alt" {
			t.Fatalf("alternate titles mismatch: %+v", converted.AlternateTitles)
		}
	})

	t.Run("update series request explicit null clears nullable numbers", func(t *testing.T) {
		var request UpdateSeriesMetadataRequest
		if err := json.Unmarshal([]byte(`{"ageRating": null, "totalBookCount": null}`), &request); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		converted := request.ToUpdate()
		if !converted.ClearAgeRating || !converted.ClearTotalBookCount {
			t.Fatalf("explicit null should raise clear flags: %+v", converted)
		}
		if converted.AgeRating != nil || converted.TotalBookCount != nil {
			t.Fatalf("cleared fields must stay nil: %+v", converted)
		}

		// 键缺失时不得清除
		var absent UpdateSeriesMetadataRequest
		if err := json.Unmarshal([]byte(`{"title": "x"}`), &absent); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if absent.ToUpdate().ClearAgeRating || absent.ToUpdate().ClearTotalBookCount {
			t.Fatal("absent keys must not raise clear flags")
		}
	})
}
