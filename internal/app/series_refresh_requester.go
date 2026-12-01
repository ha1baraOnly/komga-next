package app

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// A refresh request is durable before the best-effort wake notification.
type seriesRefreshRequester struct {
	intent      repository.SeriesMetadataRefreshIntentRepository
	coordinator *seriesRefreshCoordinator
}

func (r *seriesRefreshRequester) RefreshMetadata(ctx context.Context, seriesID string) error {
	if _, err := r.intent.MarkDirty(ctx, seriesID); err != nil {
		return err
	}
	r.coordinator.Wake()
	return nil
}

// Source-table triggers have already recorded event-driven work in the source
// transaction. The EventBus only asks the coordinator to check sooner.
type seriesRefreshWakeOnly struct{ coordinator *seriesRefreshCoordinator }

func (r seriesRefreshWakeOnly) RefreshMetadata(context.Context, string) error {
	r.coordinator.Wake()
	return nil
}
