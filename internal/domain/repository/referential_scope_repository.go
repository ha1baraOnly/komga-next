package repository

import (
	"context"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ScopedReferentialRepository reads metadata only from visible series.
// LibraryIDs nil means unrestricted; a non-nil empty slice denies all sources.
type ScopedReferentialRepository interface {
	FindAllAuthorsWithContext(ctx context.Context, search, role string, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error)
	FindAllAuthorNamesWithContext(ctx context.Context, search string, searchCtx model.SearchContext) ([]string, error)
	FindAllAuthorRolesWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	FindAllGenresWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	FindAllSeriesAndBookTagsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	FindAllSeriesTagsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	FindAllBookTagsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	FindAllLanguagesWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	FindAllPublishersWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	FindAllAgeRatingsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]*int, error)
	FindAllAgeRatingsByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]*int, error)
	FindAllSharingLabelsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error)
	FindAllSeriesReleaseDatesWithContext(ctx context.Context, searchCtx model.SearchContext) ([]time.Time, error)
	FindAllSeriesReleaseDatesByLibrariesWithContext(ctx context.Context, targetLibraryIDs []string, searchCtx model.SearchContext) ([]time.Time, error)
	FindAllSeriesReleaseDatesByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]time.Time, error)

	// Collection-scoped series metadata (exact: collections contain whole series).
	FindAllGenresByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error)
	FindAllSeriesAndBookTagsByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error)
	FindAllLanguagesByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error)
	FindAllPublishersByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error)
	FindAllSharingLabelsByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error)
	FindAllAuthorsByCollectionWithContext(ctx context.Context, search, role string, collectionID string, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error)

	// Series-scoped book metadata (exact: aggregation tables are per-series).
	FindAllBookTagsByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error)
	FindAllBookTagsBySeriesWithContext(ctx context.Context, seriesID string, searchCtx model.SearchContext) ([]string, error)
	FindAllAuthorsBySeriesWithContext(ctx context.Context, search, role string, seriesID string, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error)

	// Read-list-scoped book metadata (book-level precise: read lists reference individual books).
	FindAllBookTagsByReadListWithContext(ctx context.Context, readListID string, searchCtx model.SearchContext) ([]string, error)
	FindAllAuthorsByReadListWithContext(ctx context.Context, search, role string, readListID string, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error)

	// V2 paged referential queries with upstream FilterBy semantics.
	// filterBy is nil when unscoped; page < 0 or size <= 0 returns everything unpaged.
	// Visibility (library authorization and content restrictions) always applies first.
	FindAuthorsPagedWithContext(ctx context.Context, search, role string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error)
	FindAuthorRolesPagedWithContext(ctx context.Context, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error)
	FindAuthorNamesPagedWithContext(ctx context.Context, search, role string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error)
	FindGenresPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error)
	FindSharingLabelsPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error)
	FindLanguagesPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error)
	FindPublishersPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error)
	FindTagsPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, include model.FilterTags, searchCtx model.SearchContext, page, size int) ([]string, int64, error)
	FindSeriesReleaseYearsPagedWithContext(ctx context.Context, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error)
	FindAgeRatingsPagedWithContext(ctx context.Context, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]int, int64, error)
}
