package repository

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ThumbnailURLReferences checks all thumbnail kinds, including historical rows.
type ThumbnailURLReferences interface {
	HasOtherURLReference(ctx context.Context, url, thumbnailID string) (bool, error)
}

// ThumbnailStorageOwnership proves that a managed path belongs to a record.
type ThumbnailStorageOwnership interface {
	Owns(entityType, id, path, mediaType string) bool
}

// ThumbnailStoragePathClassification permits the sidecar source exception only
// when the path is proven outside managed storage. Unsafe paths use cache rules;
// classification errors must never fall back to reading a source file.
type ThumbnailStoragePathClassification interface {
	IsManaged(path string) (bool, error)
}

// Owner mutations lock the real parent row and commit before cache cleanup.
// Create(selected=true) clears the old selection in the same transaction.
type ThumbnailBookOwnershipRepository interface {
	ThumbnailBookRepository
	ThumbnailURLReferences
	FindByIDAndBookID(ctx context.Context, bookID, thumbnailID string) (*model.ThumbnailBook, error)
	DeleteByIDAndBookID(ctx context.Context, bookID, thumbnailID string) (*model.ThumbnailBook, error)
	DeleteSelectedByBookID(ctx context.Context, bookID string) (*model.ThumbnailBook, error)
	// ReplaceGenerated preserves selected uploaded/sidecar rows and replaces
	// generated rows atomically. Old files are cleaned only after commit.
	ReplaceGenerated(ctx context.Context, thumbnail *model.ThumbnailBook) error
}

type ThumbnailSeriesOwnershipRepository interface {
	ThumbnailSeriesRepository
	ThumbnailURLReferences
	FindByIDAndSeriesID(ctx context.Context, seriesID, thumbnailID string) (*model.ThumbnailSeries, error)
	DeleteByIDAndSeriesID(ctx context.Context, seriesID, thumbnailID string) (*model.ThumbnailSeries, error)
	DeleteSelectedBySeriesID(ctx context.Context, seriesID string) (*model.ThumbnailSeries, error)
}

type ThumbnailCollectionOwnershipRepository interface {
	ThumbnailCollectionRepository
	ThumbnailURLReferences
	FindByIDAndCollectionID(ctx context.Context, collectionID, thumbnailID string) (*model.ThumbnailCollection, error)
	DeleteByIDAndCollectionID(ctx context.Context, collectionID, thumbnailID string) (*model.ThumbnailCollection, error)
	DeleteSelectedByCollectionID(ctx context.Context, collectionID string) (*model.ThumbnailCollection, error)
}

type ThumbnailReadListOwnershipRepository interface {
	ThumbnailReadListRepository
	ThumbnailURLReferences
	FindByIDAndReadListID(ctx context.Context, readListID, thumbnailID string) (*model.ThumbnailReadList, error)
	DeleteByIDAndReadListID(ctx context.Context, readListID, thumbnailID string) (*model.ThumbnailReadList, error)
	DeleteSelectedByReadListID(ctx context.Context, readListID string) (*model.ThumbnailReadList, error)
}

// ThumbnailBookGeneratedRepairRepository supports the oversized generated
// thumbnail repair. Scan batches keyset-paginate generated-family rows whose
// dimension metadata was never written, so repaired rows naturally leave the
// result set and interrupted runs resume without repeating work.
// Implementations keep file replacement, row update and stale-file cleanup in
// the PostgreSQL adapter's ownership and transaction ordering: cache content
// is written before the transaction, previous files are removed only after a
// known commit, and an unknown transaction outcome never triggers compensation.
type ThumbnailBookGeneratedRepairRepository interface {
	FindGeneratedRepairBatch(ctx context.Context, afterID string, limit int) ([]*model.ThumbnailBook, error)
	RepairGeneratedContent(ctx context.Context, bookID, thumbnailID string, content []byte, mediaType string, dimension model.Dimension) error
	RepairGeneratedMetadata(ctx context.Context, bookID, thumbnailID string, fileSize int64, dimension model.Dimension) error
}
