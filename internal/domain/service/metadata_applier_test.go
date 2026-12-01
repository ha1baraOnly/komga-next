package service

import (
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
)

func TestMetadataApplier_ApplyBookMetadata_UpdatesUnlockedFields(t *testing.T) {
	applier := NewMetadataApplier()

	oldDate := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	newDate := time.Date(2022, 2, 2, 0, 0, 0, 0, time.UTC)

	existing := &model.BookMetadata{
		Title:       "old-title",
		Number:      "1",
		NumberSort:  1,
		Summary:     "old-summary",
		ReleaseDate: &oldDate,
		Authors:     []model.Author{{Name: "Old", Role: "writer"}},
		Tags:        []string{"old"},
		ISBN:        "isbn-old",
		Links:       []model.WebLink{{Label: "old", URL: "https://old"}},
	}

	title := "new-title"
	number := "2"
	numberSort := 2.5
	summary := "new-summary"
	isbn := "isbn-new"
	patch := &BookMetadataPatch{
		Title:       &title,
		Number:      &number,
		NumberSort:  &numberSort,
		Summary:     &summary,
		ReleaseDate: &newDate,
		Authors:     []model.Author{{Name: "New", Role: "editor"}},
		Tags:        []string{"new"},
		ISBN:        &isbn,
		Links:       []model.WebLink{{Label: "new", URL: "https://new"}},
	}

	changed := applier.ApplyBookMetadata(existing, patch)

	assert.True(t, changed)
	assert.Equal(t, "new-title", existing.Title)
	assert.Equal(t, "2", existing.Number)
	assert.Equal(t, 2.5, existing.NumberSort)
	assert.Equal(t, "new-summary", existing.Summary)
	assert.NotNil(t, existing.ReleaseDate)
	assert.Equal(t, newDate, *existing.ReleaseDate)
	assert.Equal(t, []model.Author{{Name: "New", Role: "editor"}}, []model.Author(existing.Authors))
	assert.Equal(t, []string{"new"}, []string(existing.Tags))
	assert.Equal(t, "isbn-new", existing.ISBN)
	assert.Equal(t, []model.WebLink{{Label: "new", URL: "https://new"}}, []model.WebLink(existing.Links))
}

func TestMetadataApplier_ApplyBookMetadata_RespectsLocks(t *testing.T) {
	applier := NewMetadataApplier()

	existing := &model.BookMetadata{
		Title:           "locked-title",
		Number:          "locked-number",
		NumberSort:      5,
		Summary:         "locked-summary",
		ISBN:            "locked-isbn",
		TitleLock:       true,
		NumberLock:      true,
		NumberSortLock:  true,
		SummaryLock:     true,
		ReleaseDateLock: true,
		AuthorsLock:     true,
		TagsLock:        true,
		ISBNLock:        true,
		LinksLock:       true,
	}

	title := "new-title"
	number := "2"
	numberSort := 2.0
	summary := "new-summary"
	isbn := "new-isbn"
	date := time.Date(2023, 3, 3, 0, 0, 0, 0, time.UTC)
	changed := applier.ApplyBookMetadata(existing, &BookMetadataPatch{
		Title:       &title,
		Number:      &number,
		NumberSort:  &numberSort,
		Summary:     &summary,
		ReleaseDate: &date,
		Authors:     []model.Author{{Name: "New", Role: "writer"}},
		Tags:        []string{"new"},
		ISBN:        &isbn,
		Links:       []model.WebLink{{Label: "new", URL: "https://new"}},
	})

	assert.False(t, changed)
	assert.Equal(t, "locked-title", existing.Title)
	assert.Equal(t, "locked-number", existing.Number)
	assert.Equal(t, 5.0, existing.NumberSort)
	assert.Equal(t, "locked-summary", existing.Summary)
	assert.Equal(t, "locked-isbn", existing.ISBN)
}

func TestMetadataApplier_ApplySeriesMetadata_UpdatesUnlockedFields(t *testing.T) {
	applier := NewMetadataApplier()

	existingAge := 12
	existingTotal := 8
	existing := &model.SeriesMetadata{
		Title:            "old-title",
		TitleSort:        "old-sort",
		Status:           model.SeriesStatusOngoing,
		ReadingDirection: model.ReadingDirectionLeftToRight,
		Summary:          "old-summary",
		Publisher:        "old-publisher",
		AgeRating:        &existingAge,
		Language:         "en",
		TotalBookCount:   &existingTotal,
		Genres:           []string{"old-genre"},
		Tags:             []string{"old-tag"},
		SharingLabels:    []string{"old-label"},
		Links:            []model.WebLink{{Label: "old", URL: "https://old"}},
		AlternateTitles:  []model.AlternateTitle{{Label: "en", Title: "Old"}},
	}

	title := "new-title"
	titleSort := "new-sort"
	status := model.SeriesStatusEnded
	readingDirection := model.ReadingDirectionRightToLeft
	summary := "new-summary"
	publisher := "new-publisher"
	ageRating := 18
	language := "zh"
	totalBookCount := 10

	changed := applier.ApplySeriesMetadata(existing, &SeriesMetadataPatch{
		Title:            &title,
		TitleSort:        &titleSort,
		Status:           &status,
		ReadingDirection: &readingDirection,
		Summary:          &summary,
		Publisher:        &publisher,
		AgeRating:        &ageRating,
		Language:         &language,
		TotalBookCount:   &totalBookCount,
		Genres:           []string{"new-genre"},
		Tags:             []string{"new-tag"},
		SharingLabels:    []string{"new-label"},
		Links:            []model.WebLink{{Label: "new", URL: "https://new"}},
		AlternateTitles:  []model.AlternateTitle{{Label: "zh", Title: "New"}},
	})

	assert.True(t, changed)
	assert.Equal(t, "new-title", existing.Title)
	assert.Equal(t, "new-sort", existing.TitleSort)
	assert.Equal(t, model.SeriesStatusEnded, existing.Status)
	assert.Equal(t, model.ReadingDirectionRightToLeft, existing.ReadingDirection)
	assert.Equal(t, "new-summary", existing.Summary)
	assert.Equal(t, "new-publisher", existing.Publisher)
	assert.NotNil(t, existing.AgeRating)
	assert.Equal(t, 18, *existing.AgeRating)
	assert.Equal(t, "zh", existing.Language)
	assert.NotNil(t, existing.TotalBookCount)
	assert.Equal(t, 10, *existing.TotalBookCount)
	assert.Equal(t, []string{"new-genre"}, []string(existing.Genres))
	assert.Equal(t, []string{"new-tag"}, []string(existing.Tags))
	assert.Equal(t, []string{"new-label"}, []string(existing.SharingLabels))
	assert.Equal(t, []model.WebLink{{Label: "new", URL: "https://new"}}, []model.WebLink(existing.Links))
	assert.Equal(t, []model.AlternateTitle{{Label: "zh", Title: "New"}}, []model.AlternateTitle(existing.AlternateTitles))
}

func TestMetadataApplier_ApplySeriesMetadata_RespectsLocks(t *testing.T) {
	applier := NewMetadataApplier()

	existing := &model.SeriesMetadata{
		Title:                "locked-title",
		TitleSort:            "locked-sort",
		Status:               model.SeriesStatusOngoing,
		ReadingDirection:     model.ReadingDirectionLeftToRight,
		Summary:              "locked-summary",
		Publisher:            "locked-publisher",
		Language:             "en",
		TitleLock:            true,
		TitleSortLock:        true,
		StatusLock:           true,
		ReadingDirectionLock: true,
		SummaryLock:          true,
		PublisherLock:        true,
		AgeRatingLock:        true,
		LanguageLock:         true,
		GenresLock:           true,
		TagsLock:             true,
		TotalBookCountLock:   true,
		SharingLabelsLock:    true,
		LinksLock:            true,
		AlternateTitlesLock:  true,
	}

	title := "new-title"
	changed := applier.ApplySeriesMetadata(existing, &SeriesMetadataPatch{Title: &title, Genres: []string{"new"}})
	assert.False(t, changed)
	assert.Equal(t, "locked-title", existing.Title)
	assert.Equal(t, "locked-sort", existing.TitleSort)
	assert.Equal(t, model.SeriesStatusOngoing, existing.Status)
	assert.Equal(t, model.ReadingDirectionLeftToRight, existing.ReadingDirection)
	assert.Equal(t, "locked-summary", existing.Summary)
	assert.Equal(t, "locked-publisher", existing.Publisher)
	assert.Equal(t, "en", existing.Language)
}

func TestMetadataApplier_LockUnlockHelpers(t *testing.T) {
	applier := NewMetadataApplier()

	bookMeta := &model.BookMetadata{}
	applier.LockAllBookFields(bookMeta)
	assert.True(t, bookMeta.TitleLock)
	assert.True(t, bookMeta.NumberLock)
	assert.True(t, bookMeta.NumberSortLock)
	assert.True(t, bookMeta.SummaryLock)
	assert.True(t, bookMeta.ReleaseDateLock)
	assert.True(t, bookMeta.AuthorsLock)
	assert.True(t, bookMeta.TagsLock)
	assert.True(t, bookMeta.ISBNLock)
	assert.True(t, bookMeta.LinksLock)

	applier.UnlockAllBookFields(bookMeta)
	assert.False(t, bookMeta.TitleLock)
	assert.False(t, bookMeta.NumberLock)
	assert.False(t, bookMeta.NumberSortLock)
	assert.False(t, bookMeta.SummaryLock)
	assert.False(t, bookMeta.ReleaseDateLock)
	assert.False(t, bookMeta.AuthorsLock)
	assert.False(t, bookMeta.TagsLock)
	assert.False(t, bookMeta.ISBNLock)
	assert.False(t, bookMeta.LinksLock)

	seriesMeta := &model.SeriesMetadata{}
	applier.LockAllSeriesFields(seriesMeta)
	assert.True(t, seriesMeta.TitleLock)
	assert.True(t, seriesMeta.TitleSortLock)
	assert.True(t, seriesMeta.StatusLock)
	assert.True(t, seriesMeta.ReadingDirectionLock)
	assert.True(t, seriesMeta.SummaryLock)
	assert.True(t, seriesMeta.PublisherLock)
	assert.True(t, seriesMeta.AgeRatingLock)
	assert.True(t, seriesMeta.LanguageLock)
	assert.True(t, seriesMeta.GenresLock)
	assert.True(t, seriesMeta.TagsLock)
	assert.True(t, seriesMeta.TotalBookCountLock)
	assert.True(t, seriesMeta.SharingLabelsLock)
	assert.True(t, seriesMeta.LinksLock)
	assert.True(t, seriesMeta.AlternateTitlesLock)

	applier.UnlockAllSeriesFields(seriesMeta)
	assert.False(t, seriesMeta.TitleLock)
	assert.False(t, seriesMeta.TitleSortLock)
	assert.False(t, seriesMeta.StatusLock)
	assert.False(t, seriesMeta.ReadingDirectionLock)
	assert.False(t, seriesMeta.SummaryLock)
	assert.False(t, seriesMeta.PublisherLock)
	assert.False(t, seriesMeta.AgeRatingLock)
	assert.False(t, seriesMeta.LanguageLock)
	assert.False(t, seriesMeta.GenresLock)
	assert.False(t, seriesMeta.TagsLock)
	assert.False(t, seriesMeta.TotalBookCountLock)
	assert.False(t, seriesMeta.SharingLabelsLock)
	assert.False(t, seriesMeta.LinksLock)
	assert.False(t, seriesMeta.AlternateTitlesLock)
}

func TestMetadataApplier_HelperFunctions(t *testing.T) {
	t.Run("applyComparablePatch", func(t *testing.T) {
		target := "same"
		var nilPatch *string

		assert.False(t, applyComparablePatch(false, nilPatch, &target))
		assert.False(t, applyComparablePatch(true, ptr("new"), &target))
		assert.False(t, applyComparablePatch(false, ptr("same"), &target))
		assert.True(t, applyComparablePatch(false, ptr("new"), &target))
		assert.Equal(t, "new", target)
	})

	t.Run("applyPointerPatch", func(t *testing.T) {
		value := 1
		target := &value
		var nilPatch *int

		assert.False(t, applyPointerPatch(false, nilPatch, &target))
		assert.False(t, applyPointerPatch(true, ptr(2), &target))
		assert.True(t, applyPointerPatch(false, ptr(3), &target))
		assert.NotNil(t, target)
		assert.Equal(t, 3, *target)
	})

	t.Run("applySlicePatch", func(t *testing.T) {
		current := []string{"old"}

		assert.False(t, applySlicePatch(false, []string(nil), &current))
		assert.False(t, applySlicePatch(true, []string{"new"}, &current))
		assert.False(t, applySlicePatch(false, []string{"old"}, &current))
		assert.True(t, applySlicePatch(false, []string{"new"}, &current))
		assert.Equal(t, []string{"new"}, current)
	})
}

func TestMetadataApplier_SameContentIsNoOp(t *testing.T) {
	date := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	sameInstant := date.In(time.FixedZone("offset", 8*60*60))
	book := &model.BookMetadata{
		Title:       "Same",
		ReleaseDate: &date,
		Authors:     model.Authors{{Name: "Writer", Role: "writer"}},
		Tags:        model.StringSlice{"tag"},
		Links:       model.WebLinks{{Label: "site", URL: "https://example.com"}},
	}
	patch := &BookMetadataPatch{
		Title:       ptr("Same"),
		ReleaseDate: &sameInstant,
		Authors:     []model.Author{{Name: "Writer", Role: "writer"}},
		Tags:        []string{"tag"},
		Links:       []model.WebLink{{Label: "site", URL: "https://example.com"}},
	}
	assert.False(t, NewMetadataApplier().ApplyBookMetadata(book, patch))
	assert.Equal(t, date, *book.ReleaseDate)
	assert.True(t, NewMetadataApplier().ApplyBookMetadata(book, &BookMetadataPatch{Tags: []string{}}))
	assert.Empty(t, book.Tags)
	assert.False(t, NewMetadataApplier().ApplyBookMetadata(book, &BookMetadataPatch{Tags: []string{}}))
}

func ptr[T any](v T) *T {
	return &v
}
