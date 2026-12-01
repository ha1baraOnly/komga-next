package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

type SeriesMetadataRefreshWriterImpl struct {
	db     *database.DB
	intent *SeriesMetadataRefreshIntentRepositoryImpl
}

func NewSeriesMetadataRefreshWriter(db *database.DB) repository.SeriesMetadataRefreshWriter {
	return &SeriesMetadataRefreshWriterImpl{
		db: db, intent: &SeriesMetadataRefreshIntentRepositoryImpl{db: db},
	}
}

// Apply keeps the lease and source generation check in the same transaction as
// every derived write. An obsolete calculation returns applied=false with no DML.
func (w *SeriesMetadataRefreshWriterImpl) Apply(ctx context.Context, lease model.TaskLease, seriesID string, generation int64,
	aggregation *model.BookMetadataAggregation, patches []*model.SeriesMetadataPatch,
	collections []string) (applied bool, changed bool, err error) {
	if aggregation == nil || aggregation.SeriesID != seriesID || seriesID == "" || generation <= 0 {
		return false, false, fmt.Errorf("invalid series metadata refresh result for %q", seriesID)
	}
	err = database.NewTxManager(w.db).WithTx(ctx, func(tx *sqlx.Tx) error {
		var applyErr error
		applied, changed, applyErr = w.applyInTx(ctx, tx, lease, seriesID, generation,
			aggregation, patches, collections)
		return applyErr
	})
	if err != nil {
		// A COMMIT error leaves the outcome unknown. Never report in-memory success.
		return false, false, err
	}
	return applied, changed, nil
}

func (w *SeriesMetadataRefreshWriterImpl) applyInTx(
	ctx context.Context, tx *sqlx.Tx, lease model.TaskLease, seriesID string, generation int64,
	aggregation *model.BookMetadataAggregation, patches []*model.SeriesMetadataPatch, collections []string,
) (bool, bool, error) {
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	if err := lockRefreshSeriesParent(ctx, tx, seriesID); err != nil {
		return false, false, err
	}
	current, err := w.intent.LockCurrentInTx(ctx, tx, seriesID, generation, lease)
	if err != nil || !current {
		return false, false, err
	}
	metadata, err := loadRefreshSeriesMetadata(ctx, tx, seriesID)
	if err != nil {
		return false, false, err
	}
	aggChanged, err := upsertRefreshAggregation(ctx, tx, aggregation)
	if err != nil {
		return false, false, err
	}
	metadataChanged := applyRefreshMetadataPatches(metadata, patches)
	collectionChanged, err := applyRefreshCollections(ctx, tx, seriesID, collections)
	if err != nil {
		return false, false, err
	}
	if metadataChanged {
		if err := updateRefreshSeriesMetadata(ctx, tx, metadata); err != nil {
			return false, false, err
		}
	}
	advanced, err := w.intent.AdvanceAppliedInTx(ctx, tx, seriesID, generation)
	if err != nil {
		return false, false, err
	}
	if !advanced {
		return false, false, fmt.Errorf("series %s refresh generation %d changed before commit", seriesID, generation)
	}
	return true, aggChanged || metadataChanged || collectionChanged, nil
}

func lockRefreshSeriesParent(ctx context.Context, tx *sqlx.Tx, seriesID string) error {
	// Source series updates hold the parent before their dirty trigger takes
	// the intent lock. Match that order before any derived DML.
	var parentID string
	if err := tx.GetContext(ctx, &parentID, `SELECT id FROM series WHERE id = $1 FOR NO KEY UPDATE`, seriesID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrSeriesNotFound
		}
		return fmt.Errorf("lock refresh series %s: %w", seriesID, err)
	}
	return nil
}

func loadRefreshSeriesMetadata(ctx context.Context, tx *sqlx.Tx, seriesID string) (*model.SeriesMetadata, error) {
	var metadata model.SeriesMetadata
	if err := tx.GetContext(ctx, &metadata, `SELECT * FROM series_metadata WHERE series_id = $1 FOR UPDATE`, seriesID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrSeriesNotFound
		}
		return nil, fmt.Errorf("load current series metadata %s: %w", seriesID, err)
	}
	return &metadata, nil
}

func applyRefreshMetadataPatches(metadata *model.SeriesMetadata, patches []*model.SeriesMetadataPatch) bool {
	before := *metadata
	for _, patch := range patches {
		if patch != nil {
			patch.ApplyTo(metadata)
		}
	}
	return !refreshSeriesMetadataEqual(&before, metadata)
}

func refreshSeriesMetadataEqual(a, b *model.SeriesMetadata) bool {
	if a.Title != b.Title || a.TitleSort != b.TitleSort || a.Status != b.Status ||
		a.ReadingDirection != b.ReadingDirection || a.Summary != b.Summary ||
		a.Publisher != b.Publisher || a.Language != b.Language ||
		!refreshOptionalIntEqual(a.AgeRating, b.AgeRating) ||
		!refreshOptionalIntEqual(a.TotalBookCount, b.TotalBookCount) {
		return false
	}
	return slices.Equal(a.Genres, b.Genres) && slices.Equal(a.Tags, b.Tags) &&
		slices.Equal(a.SharingLabels, b.SharingLabels) &&
		slices.Equal(a.Links, b.Links) && slices.Equal(a.AlternateTitles, b.AlternateTitles)
}

func refreshOptionalIntEqual(a, b *int) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func upsertRefreshAggregation(ctx context.Context, tx *sqlx.Tx, aggregation *model.BookMetadataAggregation) (bool, error) {
	unchanged, err := aggregationContentMatches(ctx, tx, aggregation)
	if err != nil || unchanged {
		return false, err
	}
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, `INSERT INTO book_metadata_aggregation
		(series_id, summary, summary_number, release_date, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)
		ON CONFLICT (series_id) DO UPDATE SET summary = EXCLUDED.summary,
			summary_number = EXCLUDED.summary_number, release_date = EXCLUDED.release_date,
			updated_at = EXCLUDED.updated_at`, aggregation.SeriesID, aggregation.Summary,
		aggregation.SummaryNumber, aggregation.ReleaseDate, now)
	if err != nil {
		return false, fmt.Errorf("upsert refresh aggregation: %w", err)
	}
	if err := replaceAggregationRelations(ctx, tx, aggregation); err != nil {
		return false, err
	}
	return true, nil
}

func updateRefreshSeriesMetadata(ctx context.Context, tx *sqlx.Tx, metadata *model.SeriesMetadata) error {
	metadata.UpdatedAt = time.Now().UTC()
	_, err := tx.NamedExecContext(ctx, `UPDATE series_metadata SET
		title=:title, title_sort=:title_sort, status=:status, reading_direction=:reading_direction,
		summary=:summary, publisher=:publisher, age_rating=:age_rating, language=:language,
		total_book_count=:total_book_count, genres=:genres, tags=:tags,
		sharing_labels=:sharing_labels, links=:links, alternate_titles=:alternate_titles,
		updated_at=:updated_at WHERE series_id=:series_id`, metadata)
	if err != nil {
		return fmt.Errorf("update refreshed series metadata %s: %w", metadata.SeriesID, err)
	}
	return nil
}

func applyRefreshCollections(ctx context.Context, tx *sqlx.Tx, seriesID string, names []string) (bool, error) {
	seen := make(map[string]struct{}, len(names))
	ordered := make([]string, 0, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; !exists {
			seen[name] = struct{}{}
			ordered = append(ordered, name)
		}
	}
	sort.Strings(ordered)
	changed := false
	for _, name := range ordered {
		// The name lock serializes concurrent first imports from different series.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 41))`, name); err != nil {
			return false, fmt.Errorf("lock collection name %q: %w", name, err)
		}
		var collection model.SeriesCollection
		err := tx.GetContext(ctx, &collection, `SELECT * FROM collection WHERE name = $1 ORDER BY id LIMIT 1 FOR UPDATE`, name)
		if errors.Is(err, sql.ErrNoRows) {
			now := time.Now().UTC()
			_, err = tx.ExecContext(ctx, `INSERT INTO collection
				(id, name, ordered, filtered, series_ids, created_at, updated_at)
				VALUES ($1, $2, false, false, $3, $4, $4)`, uuid.NewString(), name, model.StringSlice{seriesID}, now)
			if err != nil {
				return false, fmt.Errorf("create collection %q: %w", name, err)
			}
			changed = true
			continue
		}
		if err != nil {
			return false, fmt.Errorf("load collection %q: %w", name, err)
		}
		contains := false
		for _, member := range collection.SeriesIDs {
			if member == seriesID {
				contains = true
				break
			}
		}
		if contains {
			continue
		}
		collection.SeriesIDs = append(collection.SeriesIDs, seriesID)
		if _, err := tx.ExecContext(ctx, `UPDATE collection SET series_ids=$1, updated_at=$2 WHERE id=$3`,
			collection.SeriesIDs, time.Now().UTC(), collection.ID); err != nil {
			return false, fmt.Errorf("add series to collection %q: %w", name, err)
		}
		changed = true
	}
	return changed, nil
}
