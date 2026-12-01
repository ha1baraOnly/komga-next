package repository

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// BookOnDeckVisibilityRepository applies user visibility before on-deck pagination.
type BookOnDeckVisibilityRepository interface {
	FindAllOnDeckVisible(ctx context.Context, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[BookDTO], error)
}
