package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"sync"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// ThumbnailGeneratedRepair re-encodes oversized generated-family book thumbnail
// blobs in place. It is driven synchronously by the caller (the repair ops
// command); persistence ordering, ownership proofs and stale-file cleanup stay
// in the PostgreSQL adapter. Repaired rows receive their real dimension, so an
// interrupted run resumes without repeating finished rows.
type ThumbnailGeneratedRepair struct {
	repo      repository.ThumbnailBookGeneratedRepairRepository
	storage   repository.ThumbnailStorage
	processor ThumbnailImageProcessor
	maxEdge   int
	batchSize int
	workers   int
	dryRun    bool
	logger    *log.Logger
}

// ThumbnailGeneratedRepairStats counts the outcome of every scanned row.
type ThumbnailGeneratedRepairStats struct {
	Scanned            int64
	Resized            int64
	MetadataOnly       int64
	SkippedUnloadable  int64
	SkippedUndecodable int64
	Failed             int64
	BytesBefore        int64
	BytesAfter         int64
}

type ThumbnailGeneratedRepairOption func(*ThumbnailGeneratedRepair)

func WithRepairBatchSize(size int) ThumbnailGeneratedRepairOption {
	return func(r *ThumbnailGeneratedRepair) {
		if size > 0 {
			r.batchSize = size
		}
	}
}

func WithRepairWorkers(workers int) ThumbnailGeneratedRepairOption {
	return func(r *ThumbnailGeneratedRepair) {
		if workers > 0 {
			r.workers = workers
		}
	}
}

func WithRepairDryRun(dryRun bool) ThumbnailGeneratedRepairOption {
	return func(r *ThumbnailGeneratedRepair) { r.dryRun = dryRun }
}

func WithRepairLogger(logger *log.Logger) ThumbnailGeneratedRepairOption {
	return func(r *ThumbnailGeneratedRepair) {
		if logger != nil {
			r.logger = logger
		}
	}
}

func NewThumbnailGeneratedRepair(
	repo repository.ThumbnailBookGeneratedRepairRepository,
	storage repository.ThumbnailStorage,
	processor ThumbnailImageProcessor,
	maxEdge int,
	options ...ThumbnailGeneratedRepairOption,
) *ThumbnailGeneratedRepair {
	r := &ThumbnailGeneratedRepair{
		repo:      repo,
		storage:   storage,
		processor: processor,
		maxEdge:   maxEdge,
		batchSize: 256,
		workers:   4,
		logger:    log.Default(),
	}
	for _, option := range options {
		option(r)
	}
	return r
}

// Run scans every generated-family row once in keyset order. Rows that cannot
// be decoded or loaded keep their zero dimension and surface again on the next
// run; scan-level failures abort so the operator can rerun after the cause is fixed.
func (r *ThumbnailGeneratedRepair) Run(ctx context.Context) (ThumbnailGeneratedRepairStats, error) {
	if r.repo == nil || r.storage == nil || r.processor == nil {
		return ThumbnailGeneratedRepairStats{}, model.ErrServiceNotAvailable
	}
	if r.maxEdge < 1 {
		return ThumbnailGeneratedRepairStats{}, fmt.Errorf("thumbnail repair max edge must be positive")
	}
	var stats ThumbnailGeneratedRepairStats
	var afterID string
	for {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		batch, err := r.repo.FindGeneratedRepairBatch(ctx, afterID, r.batchSize)
		if err != nil {
			return stats, err
		}
		if len(batch) == 0 {
			return stats, nil
		}
		r.processBatch(ctx, batch, &stats)
		afterID = batch[len(batch)-1].ID
		r.logger.Printf("thumbnail repair progress: scanned=%d resized=%d metadata=%d unloadable=%d undecodable=%d failed=%d",
			stats.Scanned, stats.Resized, stats.MetadataOnly, stats.SkippedUnloadable, stats.SkippedUndecodable, stats.Failed)
	}
}

func (r *ThumbnailGeneratedRepair) processBatch(ctx context.Context, batch []*model.ThumbnailBook, stats *ThumbnailGeneratedRepairStats) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, r.workers)
	for _, row := range batch {
		if row == nil || row.ID == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			break
		}
		wg.Add(1)
		slots <- struct{}{}
		go func(row *model.ThumbnailBook) {
			defer wg.Done()
			defer func() { <-slots }()
			outcome := r.processRow(ctx, row)
			mu.Lock()
			outcome.apply(stats)
			mu.Unlock()
		}(row)
	}
	wg.Wait()
}

type repairRowOutcome struct {
	resized, metadata, unloadable, undecodable, failed bool
	bytesBefore, bytesAfter                            int64
}

func (o repairRowOutcome) apply(stats *ThumbnailGeneratedRepairStats) {
	stats.Scanned++
	switch {
	case o.resized:
		stats.Resized++
	case o.metadata:
		stats.MetadataOnly++
	case o.unloadable:
		stats.SkippedUnloadable++
	case o.undecodable:
		stats.SkippedUndecodable++
	case o.failed:
		stats.Failed++
	}
	stats.BytesBefore += o.bytesBefore
	stats.BytesAfter += o.bytesAfter
}

func (r *ThumbnailGeneratedRepair) processRow(ctx context.Context, row *model.ThumbnailBook) repairRowOutcome {
	data, err := r.loadRowData(ctx, row)
	if err != nil || len(data) == 0 {
		return repairRowOutcome{unloadable: true}
	}
	outcome := repairRowOutcome{bytesBefore: int64(len(data))}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		outcome.undecodable = true
		return outcome
	}
	if largest := max(config.Width, config.Height); largest <= r.maxEdge {
		if r.dryRun {
			outcome.metadata = true
			outcome.bytesAfter = int64(len(data))
			return outcome
		}
		if err := r.repo.RepairGeneratedMetadata(ctx, row.BookID, row.ID, int64(len(data)), model.Dimension{Width: config.Width, Height: config.Height}); err != nil {
			outcome.metadata = false
			outcome.failed = true
			return outcome
		}
		outcome.metadata = true
		outcome.bytesAfter = int64(len(data))
		return outcome
	}
	resized, resizedMediaType, err := r.processor.GenerateThumbnailMaxEdge(ctx, data, row.MediaType, r.maxEdge)
	if err != nil {
		outcome.undecodable = true
		return outcome
	}
	dimension, err := validateGeneratedThumbnailDimension(resized, resizedMediaType, r.maxEdge)
	if err != nil {
		// Deferred formats pass through unchanged; persisting them would keep
		// the oversized bytes, so they count as undecodable skips instead.
		outcome.undecodable = true
		return outcome
	}
	if len(resized) == 0 || dimension.Width == 0 || dimension.Height == 0 {
		// A zero dimension means the processor deferred the format unchanged;
		// rewriting identical oversized bytes is not a repair.
		outcome.undecodable = true
		return outcome
	}
	outcome.bytesAfter = int64(len(resized))
	if r.dryRun {
		outcome.resized = true
		return outcome
	}
	if err := r.repo.RepairGeneratedContent(ctx, row.BookID, row.ID, resized, resizedMediaType, dimension); err != nil {
		outcome.failed = true
		return outcome
	}
	outcome.resized = true
	return outcome
}

// loadRowData reads the current blob of a generated-family row after proving
// the path belongs to the managed cache. Rows whose files are missing, inline
// rows and non-canonical paths are all handled conservatively.
func (r *ThumbnailGeneratedRepair) loadRowData(ctx context.Context, row *model.ThumbnailBook) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(row.Thumbnail) > 0 {
		return row.Thumbnail, nil
	}
	if row.URL == nil || *row.URL == "" {
		return nil, model.ErrThumbnailNotFound
	}
	owned, ok := r.storage.(repository.ThumbnailStorageOwnership)
	if !ok {
		return nil, model.ErrServiceNotAvailable
	}
	if !owned.Owns("books", row.ID, *row.URL, row.MediaType) {
		return nil, model.ErrThumbnailNotFound
	}
	data, err := r.storage.Load(*row.URL)
	if errors.Is(err, os.ErrNotExist) {
		return nil, model.ErrThumbnailNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load generated thumbnail cache: %w", err)
	}
	return data, nil
}
