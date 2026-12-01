package repository

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ReadProgressStateRepository adds causality without changing legacy CRUD callers.
type ReadProgressStateRepository interface {
	FindState(ctx context.Context, bookID, userID string) (*model.ReadProgressState, error)
	UpsertConditional(ctx context.Context, progress *model.ReadProgress, baseRevision int64, operationID, payloadHash string) (*model.ReadProgressWriteResult, error)
	UpsertProgressionIfNewer(ctx context.Context, progress *model.ReadProgress) (bool, error)
	Invalidate(ctx context.Context, bookID, userID string) error
}

type ReadProgressCompletionRepository interface {
	UpsertCompleted(ctx context.Context, progress *model.ReadProgress) (bool, error)
}
