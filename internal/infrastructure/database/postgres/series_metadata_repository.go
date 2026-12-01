package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// SeriesMetadataRepositoryImpl 系列元数据仓库实现
type SeriesMetadataRepositoryImpl struct {
	db *database.DB
}

// NewSeriesMetadataRepository 创建系列元数据仓库实例
func NewSeriesMetadataRepository(db *database.DB) repository.SeriesMetadataRepository {
	return &SeriesMetadataRepositoryImpl{db: db}
}

func (r *SeriesMetadataRepositoryImpl) Create(ctx context.Context, metadata *model.SeriesMetadata) error {
	query := fmt.Sprintf(`
		INSERT INTO %s (
			series_id, title, title_sort, status, summary, reading_direction, age_rating, language, publisher,
			genres, tags, total_book_count, sharing_labels, alternate_titles, links,
			title_lock, title_sort_lock, status_lock, summary_lock, reading_direction_lock,
			age_rating_lock, language_lock, publisher_lock, genres_lock, tags_lock,
			total_book_count_lock, sharing_labels_lock, alternate_titles_lock, links_lock,
			created_at, updated_at
		) VALUES (
			:series_id, :title, :title_sort, :status, :summary, :reading_direction, :age_rating, :language, :publisher,
			:genres, :tags, :total_book_count, :sharing_labels, :alternate_titles, :links,
			:title_lock, :title_sort_lock, :status_lock, :summary_lock, :reading_direction_lock,
			:age_rating_lock, :language_lock, :publisher_lock, :genres_lock, :tags_lock,
			:total_book_count_lock, :sharing_labels_lock, :alternate_titles_lock, :links_lock,
			:created_at, :updated_at
		)
	`, database.TableSeriesMetadata)

	now := time.Now().UTC()
	if metadata.CreatedAt.IsZero() {
		metadata.CreatedAt = now
	}
	metadata.UpdatedAt = now

	_, err := r.db.NamedExecContext(ctx, query, metadata)
	return err
}

func (r *SeriesMetadataRepositoryImpl) Update(ctx context.Context, metadata *model.SeriesMetadata) error {
	query := fmt.Sprintf(`
		UPDATE %s SET
			title = :title, title_sort = :title_sort, status = :status, summary = :summary,
			reading_direction = :reading_direction, age_rating = :age_rating, language = :language,
			publisher = :publisher, genres = :genres, tags = :tags, total_book_count = :total_book_count,
			sharing_labels = :sharing_labels, alternate_titles = :alternate_titles, links = :links,
			title_lock = :title_lock, title_sort_lock = :title_sort_lock, status_lock = :status_lock,
			summary_lock = :summary_lock, reading_direction_lock = :reading_direction_lock,
			age_rating_lock = :age_rating_lock, language_lock = :language_lock, publisher_lock = :publisher_lock,
			genres_lock = :genres_lock, tags_lock = :tags_lock, total_book_count_lock = :total_book_count_lock,
			sharing_labels_lock = :sharing_labels_lock, alternate_titles_lock = :alternate_titles_lock,
			links_lock = :links_lock, updated_at = :updated_at
		WHERE series_id = :series_id
	`, database.TableSeriesMetadata)

	metadata.UpdatedAt = time.Now().UTC()
	_, err := r.db.NamedExecContext(ctx, query, metadata)
	return err
}

func (r *SeriesMetadataRepositoryImpl) Upsert(ctx context.Context, metadata *model.SeriesMetadata) error {
	query := fmt.Sprintf(`
		INSERT INTO %s (
			series_id, title, title_sort, status, summary, reading_direction, age_rating, language, publisher,
			genres, tags, total_book_count, sharing_labels, alternate_titles, links,
			title_lock, title_sort_lock, status_lock, summary_lock, reading_direction_lock,
			age_rating_lock, language_lock, publisher_lock, genres_lock, tags_lock,
			total_book_count_lock, sharing_labels_lock, alternate_titles_lock, links_lock,
			created_at, updated_at
		) VALUES (
			:series_id, :title, :title_sort, :status, :summary, :reading_direction, :age_rating, :language, :publisher,
			:genres, :tags, :total_book_count, :sharing_labels, :alternate_titles, :links,
			:title_lock, :title_sort_lock, :status_lock, :summary_lock, :reading_direction_lock,
			:age_rating_lock, :language_lock, :publisher_lock, :genres_lock, :tags_lock,
			:total_book_count_lock, :sharing_labels_lock, :alternate_titles_lock, :links_lock,
			:created_at, :updated_at
		)
		ON CONFLICT (series_id) DO UPDATE SET
			title = EXCLUDED.title, title_sort = EXCLUDED.title_sort, status = EXCLUDED.status,
			summary = EXCLUDED.summary, reading_direction = EXCLUDED.reading_direction,
			age_rating = EXCLUDED.age_rating, language = EXCLUDED.language, publisher = EXCLUDED.publisher,
			genres = EXCLUDED.genres, tags = EXCLUDED.tags, total_book_count = EXCLUDED.total_book_count,
			sharing_labels = EXCLUDED.sharing_labels, alternate_titles = EXCLUDED.alternate_titles,
			links = EXCLUDED.links,
			title_lock = EXCLUDED.title_lock, title_sort_lock = EXCLUDED.title_sort_lock,
			status_lock = EXCLUDED.status_lock, summary_lock = EXCLUDED.summary_lock,
			reading_direction_lock = EXCLUDED.reading_direction_lock,
			age_rating_lock = EXCLUDED.age_rating_lock, language_lock = EXCLUDED.language_lock,
			publisher_lock = EXCLUDED.publisher_lock, genres_lock = EXCLUDED.genres_lock,
			tags_lock = EXCLUDED.tags_lock, total_book_count_lock = EXCLUDED.total_book_count_lock,
			sharing_labels_lock = EXCLUDED.sharing_labels_lock,
			alternate_titles_lock = EXCLUDED.alternate_titles_lock, links_lock = EXCLUDED.links_lock,
			updated_at = EXCLUDED.updated_at
	`, database.TableSeriesMetadata)

	now := time.Now().UTC()
	if metadata.CreatedAt.IsZero() {
		metadata.CreatedAt = now
	}
	metadata.UpdatedAt = now

	_, err := r.db.NamedExecContext(ctx, query, metadata)
	return err
}

func (r *SeriesMetadataRepositoryImpl) FindBySeriesID(ctx context.Context, seriesID string) (*model.SeriesMetadata, error) {
	query := fmt.Sprintf(`SELECT * FROM %s WHERE series_id = $1`, database.TableSeriesMetadata)
	var metadata model.SeriesMetadata
	err := r.db.GetContext(ctx, &metadata, query, seriesID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &metadata, nil
}

func (r *SeriesMetadataRepositoryImpl) FindBySeriesIDs(ctx context.Context, seriesIDs []string) ([]*model.SeriesMetadata, error) {
	if len(seriesIDs) == 0 {
		return []*model.SeriesMetadata{}, nil
	}
	query, args, err := sqlx.In(fmt.Sprintf(`SELECT * FROM %s WHERE series_id IN (?)`, database.TableSeriesMetadata), seriesIDs)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)
	var metadataList []*model.SeriesMetadata
	err = r.db.SelectContext(ctx, &metadataList, query, args...)
	if err != nil {
		return nil, err
	}
	return metadataList, nil
}

func (r *SeriesMetadataRepositoryImpl) Delete(ctx context.Context, seriesID string) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE series_id = $1`, database.TableSeriesMetadata)
	_, err := r.db.ExecContext(ctx, query, seriesID)
	return err
}

func (r *SeriesMetadataRepositoryImpl) DeleteBySeriesIDs(ctx context.Context, seriesIDs []string) error {
	if len(seriesIDs) == 0 {
		return nil
	}
	query, args, err := sqlx.In(fmt.Sprintf(`DELETE FROM %s WHERE series_id IN (?)`, database.TableSeriesMetadata), seriesIDs)
	if err != nil {
		return err
	}
	query = r.db.Rebind(query)
	_, err = r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *SeriesMetadataRepositoryImpl) Count(ctx context.Context) (int64, error) {
	var count int64
	query := fmt.Sprintf(`SELECT count(*) FROM %s`, database.TableSeriesMetadata)
	err := r.db.GetContext(ctx, &count, query)
	return count, err
}
