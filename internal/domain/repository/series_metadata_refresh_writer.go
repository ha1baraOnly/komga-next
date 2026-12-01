package repository

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// SeriesMetadataRefreshWriter atomically applies one computed refresh only while
// its source generation and queue lease are still current.
type SeriesMetadataRefreshWriter interface {
	Apply(ctx context.Context, lease model.TaskLease, seriesID string, generation int64,
		aggregation *model.BookMetadataAggregation, patches []*model.SeriesMetadataPatch,
		collections []string) (applied bool, changed bool, err error)
}
