package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// BookMetadataAggregationRepository PostgreSQL 实现
type BookMetadataAggregationRepository struct {
	db *database.DB
}

// NewBookMetadataAggregationRepository 创建新的 BookMetadataAggregationRepository 实例
func NewBookMetadataAggregationRepository(db *database.DB) repository.BookMetadataAggregationRepository {
	return &BookMetadataAggregationRepository{db: db}
}

// FindBySeriesID 根据系列 ID 查找聚合元数据
func (r *BookMetadataAggregationRepository) FindBySeriesID(ctx context.Context, seriesID string) (*model.BookMetadataAggregation, error) {
	var aggregation model.BookMetadataAggregation
	err := r.db.GetContext(ctx, &aggregation, "SELECT * FROM book_metadata_aggregation WHERE series_id = $1", seriesID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	authors, err := r.findAuthors(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	aggregation.Authors = authors

	tags, err := r.findTags(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	aggregation.Tags = tags

	return &aggregation, nil
}

// FindBySeriesIDs 根据系列 ID 列表批量查找聚合元数据
func (r *BookMetadataAggregationRepository) FindBySeriesIDs(ctx context.Context, seriesIDs []string) ([]*model.BookMetadataAggregation, error) {
	if len(seriesIDs) == 0 {
		return []*model.BookMetadataAggregation{}, nil
	}

	query, args, err := sqlx.In("SELECT * FROM book_metadata_aggregation WHERE series_id IN (?)", seriesIDs)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)

	var aggregations []model.BookMetadataAggregation
	if err := r.db.SelectContext(ctx, &aggregations, query, args...); err != nil {
		return nil, err
	}

	// 批量加载作者
	query, args, err = sqlx.In("SELECT * FROM book_metadata_aggregation_author WHERE series_id IN (?)", seriesIDs)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)

	var allAuthors []model.BookMetadataAggregationAuthor
	if err := r.db.SelectContext(ctx, &allAuthors, query, args...); err != nil {
		return nil, err
	}

	authorsBySeriesID := make(map[string][]model.Author)
	for _, a := range allAuthors {
		authorsBySeriesID[a.SeriesID] = append(authorsBySeriesID[a.SeriesID], model.Author{
			Name: a.Name,
			Role: a.Role,
		})
	}

	// 批量加载标签
	query, args, err = sqlx.In("SELECT * FROM book_metadata_aggregation_tag WHERE series_id IN (?)", seriesIDs)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)

	var allTags []model.BookMetadataAggregationTag
	if err := r.db.SelectContext(ctx, &allTags, query, args...); err != nil {
		return nil, err
	}

	tagsBySeriesID := make(map[string][]string)
	for _, t := range allTags {
		tagsBySeriesID[t.SeriesID] = append(tagsBySeriesID[t.SeriesID], t.Tag)
	}

	results := make([]*model.BookMetadataAggregation, len(aggregations))
	for i := range aggregations {
		aggregations[i].Authors = authorsBySeriesID[aggregations[i].SeriesID]
		aggregations[i].Tags = tagsBySeriesID[aggregations[i].SeriesID]
		results[i] = &aggregations[i]
	}

	return results, nil
}

// Create 创建聚合元数据
func (r *BookMetadataAggregationRepository) Create(ctx context.Context, aggregation *model.BookMetadataAggregation) error {
	return r.withSeriesLock(ctx, []string{aggregation.SeriesID}, true, func(tx *sqlx.Tx) error {
		now := time.Now().UTC()
		if aggregation.CreatedAt.IsZero() {
			aggregation.CreatedAt = now
		}
		aggregation.UpdatedAt = now
		query := fmt.Sprintf(`
			INSERT INTO %s (series_id, summary, summary_number, release_date, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, database.TableBookMetadataAggregation)
		_, err := tx.ExecContext(ctx, query, aggregation.SeriesID, aggregation.Summary,
			aggregation.SummaryNumber, aggregation.ReleaseDate, aggregation.CreatedAt, aggregation.UpdatedAt)
		if err != nil {
			return fmt.Errorf("create book metadata aggregation: %w", err)
		}
		return insertAggregationRelations(ctx, tx, aggregation)
	})
}

// Update 更新聚合元数据
func (r *BookMetadataAggregationRepository) Update(ctx context.Context, aggregation *model.BookMetadataAggregation) error {
	return r.withSeriesLock(ctx, []string{aggregation.SeriesID}, true, func(tx *sqlx.Tx) error {
		aggregation.UpdatedAt = time.Now().UTC()
		query := fmt.Sprintf(`
			UPDATE %s SET summary = $1, summary_number = $2, release_date = $3, updated_at = $4
			WHERE series_id = $5
		`, database.TableBookMetadataAggregation)
		result, err := tx.ExecContext(ctx, query, aggregation.Summary, aggregation.SummaryNumber,
			aggregation.ReleaseDate, aggregation.UpdatedAt, aggregation.SeriesID)
		if err != nil {
			return fmt.Errorf("update book metadata aggregation: %w", err)
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("count updated book metadata aggregations: %w", err)
		}
		if updated == 0 {
			return nil
		}
		return replaceAggregationRelations(ctx, tx, aggregation)
	})
}

// Upsert 创建或更新聚合元数据（有则更新，无则插入）
func (r *BookMetadataAggregationRepository) Upsert(ctx context.Context, aggregation *model.BookMetadataAggregation) error {
	return r.withSeriesLock(ctx, []string{aggregation.SeriesID}, true, func(tx *sqlx.Tx) error {
		unchanged, err := aggregationContentMatches(ctx, tx, aggregation)
		if err != nil || unchanged {
			return err
		}
		now := time.Now().UTC()
		if aggregation.CreatedAt.IsZero() {
			aggregation.CreatedAt = now
		}
		aggregation.UpdatedAt = now
		query := fmt.Sprintf(`
			INSERT INTO %s (series_id, summary, summary_number, release_date, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (series_id) DO UPDATE SET
				summary = EXCLUDED.summary,
				summary_number = EXCLUDED.summary_number,
				release_date = EXCLUDED.release_date,
				updated_at = EXCLUDED.updated_at
		`, database.TableBookMetadataAggregation)
		_, err = tx.ExecContext(ctx, query, aggregation.SeriesID, aggregation.Summary,
			aggregation.SummaryNumber, aggregation.ReleaseDate, aggregation.CreatedAt, aggregation.UpdatedAt)
		if err != nil {
			return fmt.Errorf("upsert book metadata aggregation: %w", err)
		}
		return replaceAggregationRelations(ctx, tx, aggregation)
	})
}

// Delete 删除聚合元数据
func (r *BookMetadataAggregationRepository) Delete(ctx context.Context, seriesID string) error {
	return r.DeleteBySeriesIDs(ctx, []string{seriesID})
}

// DeleteBySeriesIDs 批量删除聚合元数据
func (r *BookMetadataAggregationRepository) DeleteBySeriesIDs(ctx context.Context, seriesIDs []string) error {
	if len(seriesIDs) == 0 {
		return nil
	}

	return r.withSeriesLock(ctx, seriesIDs, false, func(tx *sqlx.Tx) error {
		return deleteAggregationRows(ctx, tx, seriesIDs, database.TableBookMetadataAggregationAuthor,
			database.TableBookMetadataAggregationTag, database.TableBookMetadataAggregation)
	})
}

func (r *BookMetadataAggregationRepository) withSeriesLock(ctx context.Context, seriesIDs []string, requireParent bool, fn func(*sqlx.Tx) error) error {
	return database.NewTxManager(r.db).WithTx(ctx, func(tx *sqlx.Tx) error {
		// The parent exists before the first aggregation, so concurrent first writes share a lock.
		query, args, err := sqlx.In(`SELECT id FROM series WHERE id IN (?) ORDER BY id FOR UPDATE`, seriesIDs)
		if err != nil {
			return fmt.Errorf("build aggregation series lock: %w", err)
		}
		var locked []string
		if err := tx.SelectContext(ctx, &locked, tx.Rebind(query), args...); err != nil {
			return fmt.Errorf("lock aggregation series: %w", err)
		}
		if requireParent && len(locked) == 0 {
			return model.ErrSeriesNotFound
		}
		// Cleanup still removes historical aggregation rows after their parent was deleted.
		return fn(tx)
	})
}

func aggregationContentMatches(ctx context.Context, tx *sqlx.Tx, aggregation *model.BookMetadataAggregation) (bool, error) {
	// Comparing the bound timestamptz uses the same microsecond precision as persistence.
	const query = `SELECT summary IS NOT DISTINCT FROM $2
		AND summary_number IS NOT DISTINCT FROM $3
		AND release_date IS NOT DISTINCT FROM $4::timestamptz
		FROM book_metadata_aggregation WHERE series_id = $1`
	var matches bool
	err := tx.GetContext(ctx, &matches, query, aggregation.SeriesID, aggregation.Summary, aggregation.SummaryNumber, aggregation.ReleaseDate)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("compare book metadata aggregation: %w", err)
	}
	if !matches {
		return false, nil
	}
	matches, err = aggregationAuthorsMatch(ctx, tx, aggregation)
	if err != nil || !matches {
		return matches, err
	}
	return aggregationTagsMatch(ctx, tx, aggregation)
}

func aggregationAuthorsMatch(ctx context.Context, tx *sqlx.Tx, aggregation *model.BookMetadataAggregation) (bool, error) {
	var authors []struct{ Name, Role sql.NullString }
	if err := tx.SelectContext(ctx, &authors, `SELECT name, role FROM book_metadata_aggregation_author WHERE series_id = $1`, aggregation.SeriesID); err != nil {
		return false, fmt.Errorf("compare aggregation authors: %w", err)
	}
	if len(authors) != len(aggregation.Authors) {
		return false, nil
	}
	counts := make(map[model.Author]int, len(authors))
	for _, author := range aggregation.Authors {
		counts[author]++
	}
	for _, author := range authors {
		key := model.Author{Name: author.Name.String, Role: author.Role.String}
		if !author.Name.Valid || !author.Role.Valid || counts[key] == 0 {
			return false, nil
		}
		counts[key]--
	}
	return true, nil
}

func aggregationTagsMatch(ctx context.Context, tx *sqlx.Tx, aggregation *model.BookMetadataAggregation) (bool, error) {
	var tags []sql.NullString
	if err := tx.SelectContext(ctx, &tags, `SELECT tag FROM book_metadata_aggregation_tag WHERE series_id = $1`, aggregation.SeriesID); err != nil {
		return false, fmt.Errorf("compare aggregation tags: %w", err)
	}
	if len(tags) != len(aggregation.Tags) {
		return false, nil
	}
	counts := make(map[string]int, len(tags))
	for _, tag := range aggregation.Tags {
		counts[tag]++
	}
	for _, tag := range tags {
		if !tag.Valid || counts[tag.String] == 0 {
			return false, nil
		}
		counts[tag.String]--
	}
	return true, nil
}

func replaceAggregationRelations(ctx context.Context, tx *sqlx.Tx, aggregation *model.BookMetadataAggregation) error {
	if err := deleteAggregationRows(ctx, tx, []string{aggregation.SeriesID}, database.TableBookMetadataAggregationAuthor, database.TableBookMetadataAggregationTag); err != nil {
		return err
	}
	return insertAggregationRelations(ctx, tx, aggregation)
}

func deleteAggregationRows(ctx context.Context, tx *sqlx.Tx, seriesIDs []string, tables ...string) error {
	for _, table := range tables {
		query, args, err := sqlx.In(fmt.Sprintf(`DELETE FROM %s WHERE series_id IN (?)`, table), seriesIDs)
		if err != nil {
			return fmt.Errorf("build aggregation deletion: %w", err)
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(query), args...); err != nil {
			return fmt.Errorf("delete %s: %w", table, err)
		}
	}
	return nil
}

func insertAggregationRelations(ctx context.Context, tx *sqlx.Tx, aggregation *model.BookMetadataAggregation) error {
	for _, author := range aggregation.Authors {
		_, err := tx.ExecContext(ctx, `INSERT INTO book_metadata_aggregation_author (series_id, name, role) VALUES ($1, $2, $3)`, aggregation.SeriesID, author.Name, author.Role)
		if err != nil {
			return fmt.Errorf("insert aggregation author: %w", err)
		}
	}
	for _, tag := range aggregation.Tags {
		_, err := tx.ExecContext(ctx, `INSERT INTO book_metadata_aggregation_tag (series_id, tag) VALUES ($1, $2)`, aggregation.SeriesID, tag)
		if err != nil {
			return fmt.Errorf("insert aggregation tag: %w", err)
		}
	}
	return nil
}

// Count 统计聚合元数据数量
func (r *BookMetadataAggregationRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	query := fmt.Sprintf(`SELECT count(*) FROM %s`, database.TableBookMetadataAggregation)
	err := r.db.GetContext(ctx, &count, query)
	return count, err
}

// findAuthors 查找指定系列的作者列表
func (r *BookMetadataAggregationRepository) findAuthors(ctx context.Context, seriesID string) ([]model.Author, error) {
	var authorRecords []model.BookMetadataAggregationAuthor
	query := fmt.Sprintf(`SELECT * FROM %s WHERE series_id = $1`, database.TableBookMetadataAggregationAuthor)
	err := r.db.SelectContext(ctx, &authorRecords, query, seriesID)
	if err != nil {
		return nil, err
	}

	authors := make([]model.Author, len(authorRecords))
	for i, a := range authorRecords {
		authors[i] = model.Author{
			Name: a.Name,
			Role: a.Role,
		}
	}
	return authors, nil
}

// findTags 查找指定系列的标签列表
func (r *BookMetadataAggregationRepository) findTags(ctx context.Context, seriesID string) ([]string, error) {
	var tagRecords []model.BookMetadataAggregationTag
	query := fmt.Sprintf(`SELECT * FROM %s WHERE series_id = $1`, database.TableBookMetadataAggregationTag)
	err := r.db.SelectContext(ctx, &tagRecords, query, seriesID)
	if err != nil {
		return nil, err
	}

	tags := make([]string, len(tagRecords))
	for i, t := range tagRecords {
		tags[i] = t.Tag
	}
	return tags, nil
}
