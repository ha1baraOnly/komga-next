package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
	"github.com/jmoiron/sqlx"
)

// These identifiers are fixed by the four repository adapters, never request data.
type thumbnailPersistence struct {
	db                                   *database.DB
	storage                              repository.ThumbnailStorage
	kind, table, ownerTable, ownerColumn string
}

type thumbnailRecord struct {
	ID        string          `db:"id"`
	OwnerID   string          `db:"owner_id"`
	Thumbnail []byte          `db:"thumbnail"`
	URL       *string         `db:"url"`
	Selected  bool            `db:"selected"`
	Type      string          `db:"type"`
	MediaType string          `db:"media_type"`
	FileSize  int64           `db:"file_size"`
	Dimension model.Dimension `db:"dimension"`
	CreatedAt time.Time       `db:"created_at"`
	UpdatedAt time.Time       `db:"updated_at"`
}

type thumbnailQueryer interface {
	GetContext(context.Context, any, string, ...any) error
	SelectContext(context.Context, any, string, ...any) error
}

func (p thumbnailPersistence) columns() string {
	return "id, " + p.ownerColumn + " AS owner_id, thumbnail, url, COALESCE(selected, false) AS selected, COALESCE(type, '') AS type, media_type, file_size, dimension, created_at, updated_at"
}

func (p thumbnailPersistence) find(ctx context.Context, q thumbnailQueryer, where string, args ...any) (*thumbnailRecord, error) {
	var row thumbnailRecord
	if err := q.GetContext(ctx, &row, "SELECT "+p.columns()+" FROM "+p.table+" WHERE "+where, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("load thumbnail: %w", err)
	}
	return &row, nil
}

func (p thumbnailPersistence) findOwned(ctx context.Context, ownerID, id string) (*thumbnailRecord, error) {
	row, err := p.find(ctx, p.db, p.ownerColumn+" = $1 AND id = $2", ownerID, id)
	if err == nil && row == nil {
		return nil, model.ErrThumbnailNotFound
	}
	return row, err
}

func (p thumbnailPersistence) findAll(ctx context.Context, ownerID string) ([]*thumbnailRecord, error) {
	rows := make([]*thumbnailRecord, 0)
	err := p.db.SelectContext(ctx, &rows, "SELECT "+p.columns()+" FROM "+p.table+" WHERE "+p.ownerColumn+" = $1 ORDER BY created_at, id", ownerID)
	if err != nil {
		return nil, fmt.Errorf("list thumbnails: %w", err)
	}
	return rows, nil
}

func (p thumbnailPersistence) lockOwner(ctx context.Context, tx *sqlx.Tx, ownerID string, required bool) error {
	var id string
	err := tx.GetContext(ctx, &id, "SELECT id FROM "+p.ownerTable+" WHERE id = $1 FOR UPDATE", ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		if required {
			return model.ErrThumbnailNotFound
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("lock thumbnail owner: %w", err)
	}
	return nil
}

func thumbnailOneRow(result sql.Result, err error) error {
	if err != nil {
		return fmt.Errorf("write thumbnail: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count thumbnail mutation: %w", err)
	}
	if count != 1 {
		return model.ErrThumbnailNotFound
	}
	return nil
}

func (p thumbnailPersistence) clearSelected(ctx context.Context, tx *sqlx.Tx, ownerID string) error {
	_, err := tx.ExecContext(ctx, "UPDATE "+p.table+" SET selected = false WHERE "+p.ownerColumn+" = $1 AND selected = true", ownerID)
	if err != nil {
		return fmt.Errorf("clear thumbnail selection: %w", err)
	}
	return nil
}

func (p thumbnailPersistence) setSelected(ctx context.Context, ownerID, id string) error {
	return p.withTx(ctx, ownerID, id, func(tx *sqlx.Tx) error {
		if err := p.lockOwner(ctx, tx, ownerID, true); err != nil {
			return err
		}
		row, err := p.find(ctx, tx, p.ownerColumn+" = $1 AND id = $2", ownerID, id)
		if err != nil {
			return err
		}
		if row == nil {
			return model.ErrThumbnailNotFound
		}
		if err := p.clearSelected(ctx, tx, ownerID); err != nil {
			return err
		}
		return thumbnailOneRow(tx.ExecContext(ctx, "UPDATE "+p.table+" SET selected = true WHERE "+p.ownerColumn+" = $1 AND id = $2", ownerID, id))
	})
}

func (p thumbnailPersistence) prepare(row *thumbnailRecord) (bool, error) {
	if row.ID == "" {
		row.ID = utils.GenerateTSID().String()
	}
	if row.CreatedAt.IsZero() {
		row.CreatedAt = time.Now().UTC()
	}
	if row.UpdatedAt.IsZero() {
		row.UpdatedAt = row.CreatedAt
	}
	if len(row.Thumbnail) == 0 {
		return false, nil
	}
	if p.storage == nil {
		return false, model.ErrServiceNotAvailable
	}
	if _, ok := p.storage.(repository.ThumbnailStorageOwnership); !ok {
		return false, model.ErrServiceNotAvailable
	}
	url, err := p.storage.Save(p.kind, row.ID, row.Thumbnail, row.MediaType)
	if err != nil {
		return false, fmt.Errorf("save thumbnail: %w", err)
	}
	row.URL = &url
	row.Thumbnail = nil
	return true, nil
}

func (p thumbnailPersistence) deleteGenerated(ctx context.Context, tx *sqlx.Tx, row *thumbnailRecord) ([]*thumbnailRecord, error) {
	var protected bool
	query := "SELECT EXISTS (SELECT 1 FROM " + p.table + " WHERE " + p.ownerColumn + " = $1 AND selected = true AND COALESCE(type, '') <> 'GENERATED')"
	if err := tx.GetContext(ctx, &protected, query, row.OwnerID); err != nil {
		return nil, fmt.Errorf("check generated selection priority: %w", err)
	}
	row.Selected = !protected
	query = "DELETE FROM " + p.table + " WHERE " + p.ownerColumn + " = $1 AND type = 'GENERATED' RETURNING " + p.columns()
	var old []*thumbnailRecord
	if err := tx.SelectContext(ctx, &old, query, row.OwnerID); err != nil {
		return nil, fmt.Errorf("replace generated thumbnails: %w", err)
	}
	return old, nil
}

func (p thumbnailPersistence) create(ctx context.Context, row *thumbnailRecord, replaceGenerated bool) error {
	saved, err := p.prepare(row)
	if err != nil {
		return err
	}
	var old []*thumbnailRecord
	err = p.withTx(ctx, row.OwnerID, row.ID, func(tx *sqlx.Tx) error {
		if err := p.lockOwner(ctx, tx, row.OwnerID, true); err != nil {
			return err
		}
		if replaceGenerated {
			var err error
			old, err = p.deleteGenerated(ctx, tx, row)
			if err != nil {
				return err
			}
		}
		if row.Selected {
			if err := p.clearSelected(ctx, tx, row.OwnerID); err != nil {
				return err
			}
		}
		query := "INSERT INTO " + p.table + " (id, " + p.ownerColumn + ", thumbnail, url, selected, type, media_type, file_size, dimension, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)"
		return thumbnailOneRow(tx.ExecContext(ctx, query, row.ID, row.OwnerID, row.Thumbnail, row.URL, row.Selected, row.Type, row.MediaType, row.FileSize, row.Dimension, row.CreatedAt, row.UpdatedAt))
	})
	if err != nil {
		if thumbnailOutcomeUnknown(err) {
			return err
		}
		if saved {
			if cleanupErr := p.cleanup(ctx, row); cleanupErr != nil {
				log.Printf("Thumbnail rollback cleanup failed; reconcile kind=%s ownerID=%s thumbnailID=%s", p.kind, row.OwnerID, row.ID)
				return errors.Join(err, cleanupErr)
			}
		}
		return err
	}
	for _, stale := range old {
		if err := p.cleanup(ctx, stale); err != nil {
			return err
		}
	}
	return nil
}

func (p thumbnailPersistence) reselect(ctx context.Context, tx *sqlx.Tx, ownerID string) error {
	if err := p.clearSelected(ctx, tx, ownerID); err != nil {
		return err
	}
	query := "UPDATE " + p.table + " SET selected = true WHERE " + p.ownerColumn + " = $1 AND id = (SELECT id FROM " + p.table + " WHERE " + p.ownerColumn + " = $1 ORDER BY CASE type WHEN 'USER_UPLOADED' THEN 0 WHEN 'SIDECAR' THEN 1 ELSE 2 END, created_at, id LIMIT 1)"
	if _, err := tx.ExecContext(ctx, query, ownerID); err != nil {
		return fmt.Errorf("reselect remaining thumbnail: %w", err)
	}
	return nil
}

func (p thumbnailPersistence) deleteOwned(ctx context.Context, ownerID, id string, selectedOnly, requiredOwner bool) (*thumbnailRecord, error) {
	var deleted *thumbnailRecord
	err := p.withTx(ctx, ownerID, id, func(tx *sqlx.Tx) error {
		if err := p.lockOwner(ctx, tx, ownerID, requiredOwner); err != nil {
			return err
		}
		where, args := p.ownerColumn+" = $1 AND id = $2", []any{ownerID, id}
		if selectedOnly {
			where, args = p.ownerColumn+" = $1 AND selected = true", []any{ownerID}
		}
		row, err := p.find(ctx, tx, where+" ORDER BY created_at, id LIMIT 1", args...)
		if err != nil {
			return err
		}
		if row == nil {
			return model.ErrThumbnailNotFound
		}
		var removed thumbnailRecord
		query := "DELETE FROM " + p.table + " WHERE " + p.ownerColumn + " = $1 AND id = $2 RETURNING " + p.columns()
		if err := tx.GetContext(ctx, &removed, query, ownerID, row.ID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return model.ErrThumbnailNotFound
			}
			return fmt.Errorf("delete owned thumbnail: %w", err)
		}
		deleted = &removed
		if removed.Selected {
			return p.reselect(ctx, tx, ownerID)
		}
		return nil
	})
	if err != nil {
		if selectedOnly && deleted != nil && thumbnailOutcomeUnknown(err) {
			log.Printf("Selected thumbnail deletion outcome unknown; reconcile kind=%s ownerID=%s thumbnailID=%s", p.kind, ownerID, deleted.ID)
		}
		return nil, err
	}
	if err := p.cleanup(ctx, deleted); err != nil {
		return nil, err
	}
	return deleted, nil
}

func (p thumbnailPersistence) deleteAll(ctx context.Context, ownerID string) error {
	var removed []*thumbnailRecord
	err := p.withTx(ctx, ownerID, "", func(tx *sqlx.Tx) error {
		// Raw background cleanup must still handle orphan rows after parent deletion.
		if err := p.lockOwner(ctx, tx, ownerID, false); err != nil {
			return err
		}
		query := "DELETE FROM " + p.table + " WHERE " + p.ownerColumn + " = $1 RETURNING " + p.columns()
		if err := tx.SelectContext(ctx, &removed, query, ownerID); err != nil {
			return fmt.Errorf("delete owner thumbnails: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	var cleanupErrors []error
	for _, row := range removed {
		if err := p.cleanup(ctx, row); err != nil {
			cleanupErrors = append(cleanupErrors, err)
		}
	}
	return errors.Join(cleanupErrors...)
}

func (p thumbnailPersistence) withTx(ctx context.Context, ownerID, thumbnailID string, fn func(*sqlx.Tx) error) error {
	err := database.NewTxManager(p.db).WithTx(ctx, fn)
	if thumbnailOutcomeUnknown(err) {
		log.Printf("Thumbnail transaction outcome unknown; reconcile kind=%s ownerID=%s thumbnailID=%s", p.kind, ownerID, thumbnailID)
	}
	return err
}

func thumbnailOutcomeUnknown(err error) bool {
	var unknown interface{ TransactionOutcomeUnknown() bool }
	return errors.As(err, &unknown) && unknown.TransactionOutcomeUnknown()
}

func (p thumbnailPersistence) hasOtherURLReference(ctx context.Context, url, id string) (bool, error) {
	query := `SELECT EXISTS (
		SELECT 1 FROM thumbnail_book WHERE url = $1 AND NOT ($3 = 'books' AND id = $2)
		UNION ALL SELECT 1 FROM thumbnail_series WHERE url = $1 AND NOT ($3 = 'series' AND id = $2)
		UNION ALL SELECT 1 FROM thumbnail_collection WHERE url = $1 AND NOT ($3 = 'collections' AND id = $2)
		UNION ALL SELECT 1 FROM thumbnail_readlist WHERE url = $1 AND NOT ($3 = 'readlists' AND id = $2)
	)`
	var referenced bool
	if err := p.db.GetContext(ctx, &referenced, query, url, id, p.kind); err != nil {
		return false, fmt.Errorf("check thumbnail URL references: %w", err)
	}
	return referenced, nil
}

// thumbnailZeroDimensionJSON is the exact bytea serialization of an unset dimension.
var thumbnailZeroDimensionJSON = []byte(`{"width":0,"height":0}`)

// findGeneratedRepairBatch keyset-paginates generated-family rows whose
// dimension metadata was never written. Repaired rows leave the result set, so
// an interrupted scan resumes without repeating work; rows that cannot be
// processed keep their zero dimension and are retried on a later run.
func (p thumbnailPersistence) findGeneratedRepairBatch(ctx context.Context, afterID string, limit int) ([]*thumbnailRecord, error) {
	rows := make([]*thumbnailRecord, 0)
	query := "SELECT " + p.columns() + " FROM " + p.table +
		" WHERE COALESCE(type, '') IN ('', 'GENERATED')" +
		" AND (dimension IS NULL OR dimension = $1) AND id > $2 ORDER BY id LIMIT $3"
	if err := p.db.SelectContext(ctx, &rows, query, thumbnailZeroDimensionJSON, afterID, limit); err != nil {
		return nil, fmt.Errorf("scan generated thumbnails for repair: %w", err)
	}
	return rows, nil
}

// repairGeneratedContent replaces the stored blob of a generated-family row
// with re-encoded content. The cache file is written before the transaction;
// the previous file is removed only after a known commit and only when the
// path changed, and an unknown transaction outcome never triggers file
// compensation. A definite failure removes the newly written file unless it
// overlaps the live row path.
func (p thumbnailPersistence) repairGeneratedContent(ctx context.Context, ownerID, id string, content []byte, mediaType string, dimension model.Dimension) error {
	if len(content) == 0 {
		return fmt.Errorf("repair content is empty")
	}
	replacer, ok := p.storage.(repository.ThumbnailStorageAtomicReplace)
	if !ok {
		return model.ErrServiceNotAvailable
	}
	if _, ok := p.storage.(repository.ThumbnailStorageOwnership); !ok {
		return model.ErrServiceNotAvailable
	}
	// Verify the target before touching any file. Generated-family type is
	// immutable, so a verified row can only be deleted concurrently — never
	// turn into user content — and the transaction-time guard covers deletion.
	if err := p.requireGeneratedFamilyRow(ctx, ownerID, id); err != nil {
		return err
	}
	url, err := replacer.Replace(p.kind, id, content, mediaType)
	if err != nil {
		return fmt.Errorf("replace generated thumbnail cache: %w", err)
	}
	old, err := p.updateGeneratedContentTx(ctx, ownerID, id, url, mediaType, int64(len(content)), dimension)
	if err != nil {
		return p.compensateRepairedContent(ctx, err, ownerID, id, url, mediaType, old)
	}
	if old != nil && old.URL != nil && *old.URL != "" && *old.URL != url {
		stale := *old
		if err := p.cleanupRepairedFile(ctx, &stale); err != nil {
			return err
		}
	}
	return nil
}

// requireGeneratedFamilyRow proves the repair target exists and belongs to the
// generated family before any cache file is written.
func (p thumbnailPersistence) requireGeneratedFamilyRow(ctx context.Context, ownerID, id string) error {
	current, err := p.find(ctx, p.db, p.ownerColumn+" = $1 AND id = $2", ownerID, id)
	if err != nil {
		return err
	}
	if current == nil || (current.Type != "" && current.Type != "GENERATED") {
		return model.ErrThumbnailNotFound
	}
	return nil
}

// updateGeneratedContentTx repoints a generated-family row at the repaired
// cache file inside one transaction and returns the pre-update row so the
// caller can retire the stale file after a known commit.
func (p thumbnailPersistence) updateGeneratedContentTx(ctx context.Context, ownerID, id, url, mediaType string, fileSize int64, dimension model.Dimension) (*thumbnailRecord, error) {
	now := time.Now().UTC()
	var old *thumbnailRecord
	err := p.withTx(ctx, ownerID, id, func(tx *sqlx.Tx) error {
		row, err := p.find(ctx, tx, p.ownerColumn+" = $1 AND id = $2", ownerID, id)
		if err != nil {
			return err
		}
		if row == nil || (row.Type != "" && row.Type != "GENERATED") {
			return model.ErrThumbnailNotFound
		}
		old = row
		query := "UPDATE " + p.table + " SET thumbnail = NULL, url = $3, media_type = $4, file_size = $5, dimension = $6, updated_at = $7" +
			" WHERE " + p.ownerColumn + " = $1 AND id = $2 AND COALESCE(type, '') IN ('', 'GENERATED')"
		return thumbnailOneRow(tx.ExecContext(ctx, query, ownerID, id, url, mediaType, fileSize, dimension, now))
	})
	return old, err
}

// compensateRepairedContent handles a failed content update. An unknown
// transaction outcome never triggers file compensation; a definite failure
// removes the newly written file unless it overlaps the live row path.
func (p thumbnailPersistence) compensateRepairedContent(ctx context.Context, err error, ownerID, id, url, mediaType string, old *thumbnailRecord) error {
	if thumbnailOutcomeUnknown(err) {
		return err
	}
	if old != nil && old.URL != nil && *old.URL == url {
		return err
	}
	compensation := &thumbnailRecord{ID: id, OwnerID: ownerID, URL: &url, MediaType: mediaType}
	if cleanupErr := p.cleanupRepairedFile(ctx, compensation); cleanupErr != nil {
		log.Printf("Thumbnail repair rollback cleanup failed; reconcile kind=%s ownerID=%s thumbnailID=%s", p.kind, ownerID, id)
		return errors.Join(err, cleanupErr)
	}
	return err
}

// repairGeneratedMetadata fixes dimension and file size metadata of a
// generated-family row whose stored content already satisfies the size limit.
func (p thumbnailPersistence) repairGeneratedMetadata(ctx context.Context, ownerID, id string, fileSize int64, dimension model.Dimension) error {
	return p.withTx(ctx, ownerID, id, func(tx *sqlx.Tx) error {
		query := "UPDATE " + p.table + " SET file_size = $3, dimension = $4, updated_at = $5" +
			" WHERE " + p.ownerColumn + " = $1 AND id = $2 AND COALESCE(type, '') IN ('', 'GENERATED')"
		return thumbnailOneRow(tx.ExecContext(ctx, query, ownerID, id, fileSize, dimension, time.Now().UTC()))
	})
}

// cleanupRepairedFile deletes a generated-family cache file after proving
// canonical ownership and the absence of other references. Unlike cleanup it
// does not exempt empty-type rows: the repair scan only selects
// generated-family rows, and both proofs still apply before deletion.
func (p thumbnailPersistence) cleanupRepairedFile(ctx context.Context, row *thumbnailRecord) error {
	if row == nil || row.URL == nil || *row.URL == "" || p.storage == nil {
		return nil
	}
	owned, ok := p.storage.(repository.ThumbnailStorageOwnership)
	if !ok || !owned.Owns(p.kind, row.ID, *row.URL, row.MediaType) {
		return nil
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	shared, err := p.hasOtherURLReference(cleanupCtx, *row.URL, row.ID)
	if err != nil {
		return err
	}
	if shared {
		return nil
	}
	if err := p.storage.Delete(*row.URL); err != nil {
		return fmt.Errorf("clean repaired thumbnail cache: %w", err)
	}
	return nil
}

func (p thumbnailPersistence) cleanup(ctx context.Context, row *thumbnailRecord) error {
	if row == nil || row.Type == "" || row.URL == nil || *row.URL == "" || p.storage == nil {
		return nil
	}
	managed, err := p.isManagedCache(row)
	if err != nil || !managed {
		return err
	}
	owned, ok := p.storage.(repository.ThumbnailStorageOwnership)
	if !ok || !owned.Owns(p.kind, row.ID, *row.URL, row.MediaType) {
		return nil
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	shared, err := p.hasOtherURLReference(cleanupCtx, *row.URL, row.ID)
	if err != nil {
		return err
	}
	if shared {
		return nil
	}
	if err := p.storage.Delete(*row.URL); err != nil {
		return fmt.Errorf("clean thumbnail cache: %w", err)
	}
	return nil
}

func (p thumbnailPersistence) isManagedCache(row *thumbnailRecord) (bool, error) {
	if row.Type != "SIDECAR" {
		return true, nil
	}
	classifier, ok := p.storage.(repository.ThumbnailStoragePathClassification)
	if !ok {
		return false, model.ErrServiceNotAvailable
	}
	managed, err := classifier.IsManaged(*row.URL)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("classify sidecar cleanup path: %w", err)
	}
	return managed, nil
}
