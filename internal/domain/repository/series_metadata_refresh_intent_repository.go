package repository

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// SeriesMetadataRefreshIntentRepository records requests independently of task cleanup.
type SeriesMetadataRefreshIntentRepository interface {
	MarkDirty(ctx context.Context, seriesID string) (int64, error)
	MarkLibraryDirty(ctx context.Context, libraryID string) (int64, error)
	MarkBookDirty(ctx context.Context, bookID string) (int64, error)
	FindBySeriesID(ctx context.Context, seriesID string) (*model.SeriesMetadataRefreshIntent, error)
	FindDue(ctx context.Context, limit int) ([]*model.SeriesMetadataRefreshIntent, error)
	EnsurePendingTasks(ctx context.Context, limit int) (int64, error)
}
