package repository

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// BookVisibilityRepository provides an authorized lookup without changing raw DTO reads.
type BookVisibilityRepository interface {
	FindVisibleByIDOrNull(ctx context.Context, bookID string, searchCtx model.SearchContext) (*BookDTO, error)
}

// KoreaderBookVisibilityRepository resolves only active books visible to the user.
type KoreaderBookVisibilityRepository interface {
	FindAllVisibleByHashKoreader(ctx context.Context, hash string, searchCtx model.SearchContext) ([]*model.Book, error)
}

// SeriesVisibilityRepository provides an authorized lookup without changing raw DTO reads.
type SeriesVisibilityRepository interface {
	FindVisibleByIDOrNull(ctx context.Context, seriesID string, searchCtx model.SearchContext) (*SeriesDTO, error)
}
