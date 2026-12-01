package service

import "context"

// SeriesMetadataRefresher records a durable per-series refresh request.
// Computation and writes run later through the managed task lease.
type SeriesMetadataRefresher interface {
	RefreshMetadata(ctx context.Context, seriesID string) error
}
