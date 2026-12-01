package repository

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ReadListVisibilityRepository returns per-request projections without changing raw membership.
type ReadListVisibilityRepository interface {
	FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.ReadList, error)
	FindAllVisible(ctx context.Context, search string, page, size int, scope model.SearchContext, belongsLibraryIDs []string) ([]*model.ReadList, int64, error)
	FindVisibleByBookID(ctx context.Context, bookID string, scope model.SearchContext) ([]*model.ReadList, error)
}

// CollectionVisibilityRepository filters containers before counting and pagination.
type CollectionVisibilityRepository interface {
	FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.SeriesCollection, error)
	FindAllVisible(ctx context.Context, search string, page, size int, scope model.SearchContext, belongsLibraryIDs []string) ([]*model.SeriesCollection, int64, error)
	FindVisibleBySeriesID(ctx context.Context, seriesID string, scope model.SearchContext) ([]*model.SeriesCollection, error)
}

// ReadListProgressVisibilityRepository aggregates only the visible, densely indexed sequence.
type ReadListProgressVisibilityRepository interface {
	FindVisibleProgressByReadList(ctx context.Context, readListID, userID string, scope model.SearchContext) (*TachiyomiReadProgressDTO, error)
}
