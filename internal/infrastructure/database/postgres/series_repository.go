package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

const (
	seriesInsertionColumns = `
		id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
	`
	seriesUpsertConflict = `
		ON CONFLICT (id) DO UPDATE SET
			library_id = EXCLUDED.library_id,
			name = EXCLUDED.name,
			url = EXCLUDED.url,
			file_last_modified = EXCLUDED.file_last_modified,
			book_count = EXCLUDED.book_count,
			deleted_date = EXCLUDED.deleted_date,
			one_shot = EXCLUDED.one_shot,
			updated_at = EXCLUDED.updated_at
	`
)

// SeriesRepositoryImpl 系列仓库实现
type SeriesRepositoryImpl struct {
	db *database.DB
}

// NewSeriesRepository 创建系列仓库实例
func NewSeriesRepository(db *database.DB) repository.SeriesRepository {
	return &SeriesRepositoryImpl{db: db}
}

func (r *SeriesRepositoryImpl) Create(ctx context.Context, series *model.Series) error {
	return r.Upsert(ctx, series)
}

func (r *SeriesRepositoryImpl) Upsert(ctx context.Context, series *model.Series) error {
	if series.ID == "" {
		series.ID = utils.GenerateTSID().String()
	}

	query := fmt.Sprintf(`
		INSERT INTO %s (%s)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		%s
	`, database.TableSeries, seriesInsertionColumns, seriesUpsertConflict)

	now := time.Now().UTC()
	if series.CreatedAt.IsZero() {
		series.CreatedAt = now
	}
	series.UpdatedAt = now

	_, err := r.db.ExecContext(ctx, query,
		series.ID, series.LibraryID, series.Name, series.URL, series.FileLastModified,
		series.BookCount, series.DeletedDate, series.OneShot, series.CreatedAt, series.UpdatedAt,
	)
	return err
}

func (r *SeriesRepositoryImpl) Update(ctx context.Context, series *model.Series) error {
	return r.Upsert(ctx, series)
}

func (r *SeriesRepositoryImpl) Delete(ctx context.Context, id string) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, database.TableSeries)
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *SeriesRepositoryImpl) FindByID(ctx context.Context, id string) (*model.Series, error) {
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE id = $1
	`, database.TableSeries)
	var series model.Series
	err := r.db.GetContext(ctx, &series, query, id)
	if err == sql.ErrNoRows {
		return nil, model.ErrSeriesNotFound
	}
	if err != nil {
		return nil, err
	}
	return &series, nil
}

func (r *SeriesRepositoryImpl) FindByLibraryID(ctx context.Context, libraryID string, page, size int) ([]*model.Series, int64, error) {
	countQuery := fmt.Sprintf(`SELECT count(*) FROM %s WHERE library_id = $1 AND deleted_date IS NULL`, database.TableSeries)
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, libraryID); err != nil {
		return nil, 0, err
	}

	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE library_id = $1 AND deleted_date IS NULL
		ORDER BY name
		LIMIT $2 OFFSET $3
	`, database.TableSeries)

	var series []*model.Series
	if err := r.db.SelectContext(ctx, &series, query, libraryID, size, page*size); err != nil {
		return nil, 0, err
	}
	return series, total, nil
}

func (r *SeriesRepositoryImpl) FindByURL(ctx context.Context, url string) (*model.Series, error) {
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE url = $1
	`, database.TableSeries)
	var series model.Series
	err := r.db.GetContext(ctx, &series, query, url)
	if err == sql.ErrNoRows {
		return nil, model.ErrSeriesNotFound
	}
	if err != nil {
		return nil, err
	}
	return &series, nil
}

func (r *SeriesRepositoryImpl) FindAllByURLs(ctx context.Context, urls []string) ([]*model.Series, error) {
	if len(urls) == 0 {
		return []*model.Series{}, nil
	}
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE url IN (?)
	`, database.TableSeries)
	query, args, err := sqlx.In(query, urls)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)
	var series []*model.Series
	err = r.db.SelectContext(ctx, &series, query, args...)
	if err != nil {
		return nil, err
	}
	return series, nil
}

func (r *SeriesRepositoryImpl) UpdateBatch(ctx context.Context, series []*model.Series) error {
	if len(series) == 0 {
		return nil
	}
	for _, s := range series {
		if err := r.Upsert(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

func (r *SeriesRepositoryImpl) FindNotDeletedByLibraryIDAndURL(ctx context.Context, libraryID string, url string) (*model.Series, error) {
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE library_id = $1 AND url = $2 AND deleted_date IS NULL
	`, database.TableSeries)
	var series model.Series
	err := r.db.GetContext(ctx, &series, query, libraryID, url)
	if err == sql.ErrNoRows {
		return nil, model.ErrSeriesNotFound
	}
	if err != nil {
		return nil, err
	}
	return &series, nil
}

func (r *SeriesRepositoryImpl) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Series, error) {
	if len(ids) == 0 {
		return []*model.Series{}, nil
	}
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE id IN (?)
	`, database.TableSeries)
	query, args, err := sqlx.In(query, ids)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)
	var series []*model.Series
	err = r.db.SelectContext(ctx, &series, query, args...)
	if err != nil {
		return nil, err
	}
	return series, nil
}

func (r *SeriesRepositoryImpl) Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Series, int64, error) {
	return r.SearchWithCond(ctx, nil, pageable)
}

func (r *SeriesRepositoryImpl) SearchWithCond(ctx context.Context, cond model.SeriesCond, pageable model.Pageable) ([]*model.Series, int64, error) {
	builder := NewSeriesQueryBuilder("")
	result := builder.Build(cond)
	sortBuilder := NewSortBuilder()
	joins := mergeJoinClauses(result.Joins, sortBuilder.GetRequiredJoinsForSeriesSort(pageable.Sort), "s")

	baseQuery := fmt.Sprintf(`SELECT s.id, s.library_id, s.name, s.url, s.file_last_modified, s.book_count, s.deleted_date, s.one_shot, s.created_at, s.updated_at FROM %s s`, database.TableSeries)

	joinArgs := make([]interface{}, 0)
	if len(joins) > 0 {
		joinSQL, args := flattenJoinClauses(joins)
		baseQuery += " " + joinSQL
		joinArgs = append(joinArgs, args...)
	}

	whereClauses := []string{"s.deleted_date IS NULL"}
	whereArgs := []interface{}{}

	if result.WhereClause != "" {
		whereClauses = append(whereClauses, result.WhereClause)
		whereArgs = append(whereArgs, result.Args...)
	}

	queryArgs := combineJoinAndWhereArgs(joinArgs, whereArgs)

	baseQuery += " WHERE " + strings.Join(whereClauses, " AND ")

	if result.UseDistinct {
		baseQuery = strings.Replace(baseQuery, "SELECT s.", "SELECT DISTINCT s.", 1)
	}

	countQuery := fmt.Sprintf(`SELECT count(%s) FROM %s s`, func() string {
		if result.UseDistinct {
			return "DISTINCT s.id"
		}
		return "*"
	}(), database.TableSeries)

	if len(joins) > 0 {
		joinSQL, _ := flattenJoinClauses(joins)
		countQuery += " " + joinSQL
	}
	countQuery += " WHERE " + strings.Join(whereClauses, " AND ")

	countQuery = r.db.Rebind(countQuery)
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, queryArgs...); err != nil {
		return nil, 0, err
	}

	baseQuery += sortBuilder.BuildSeriesOrderBy(pageable.Sort)

	if pageable.Size > 0 {
		baseQuery += fmt.Sprintf(" LIMIT %d OFFSET %d", pageable.Size, pageable.Page*pageable.Size)
	}

	baseQuery = r.db.Rebind(baseQuery)
	var series []*model.Series
	if err := r.db.SelectContext(ctx, &series, baseQuery, queryArgs...); err != nil {
		return nil, 0, err
	}

	return series, total, nil
}

func (r *SeriesRepositoryImpl) CountByLibraryID(ctx context.Context, libraryID string) (int64, error) {
	query := fmt.Sprintf(`SELECT count(*) FROM %s WHERE library_id = $1 AND deleted_date IS NULL`, database.TableSeries)
	var count int64
	err := r.db.GetContext(ctx, &count, query, libraryID)
	return count, err
}

func (r *SeriesRepositoryImpl) SoftDelete(ctx context.Context, id string) error {
	query := fmt.Sprintf(`UPDATE %s SET deleted_date = $1 WHERE id = $2`, database.TableSeries)
	_, err := r.db.ExecContext(ctx, query, time.Now().UTC(), id)
	return err
}

func (r *SeriesRepositoryImpl) Restore(ctx context.Context, id string) error {
	query := fmt.Sprintf(`UPDATE %s SET deleted_date = NULL WHERE id = $1`, database.TableSeries)
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *SeriesRepositoryImpl) UpdateWithModifiedTime(ctx context.Context, series *model.Series, updateModifiedTime bool) error {
	if updateModifiedTime {
		series.FileLastModified = time.Now().UTC()
	}
	return r.Upsert(ctx, series)
}

func (r *SeriesRepositoryImpl) DeleteByIDs(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	query := fmt.Sprintf(`DELETE FROM %s WHERE id IN (?)`, database.TableSeries)
	query, args, err := sqlx.In(query, ids)
	if err != nil {
		return err
	}
	query = r.db.Rebind(query)
	_, err = r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *SeriesRepositoryImpl) DeleteAll(ctx context.Context) error {
	query := fmt.Sprintf(`DELETE FROM %s`, database.TableSeries)
	_, err := r.db.ExecContext(ctx, query)
	return err
}

func (r *SeriesRepositoryImpl) FindAll(ctx context.Context) ([]*model.Series, error) {
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s ORDER BY name
	`, database.TableSeries)
	var series []*model.Series
	err := r.db.SelectContext(ctx, &series, query)
	if err != nil {
		return nil, err
	}
	return series, nil
}

func (r *SeriesRepositoryImpl) FindAllByLibraryIDNoPaging(ctx context.Context, libraryID string) ([]*model.Series, error) {
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE library_id = $1 ORDER BY name
	`, database.TableSeries)
	var series []*model.Series
	err := r.db.SelectContext(ctx, &series, query, libraryID)
	if err != nil {
		return nil, err
	}
	return series, nil
}

func (r *SeriesRepositoryImpl) FindAllNotDeletedByLibraryIDAndURLNotIn(ctx context.Context, libraryID string, urls []string) ([]*model.Series, error) {
	if len(urls) == 0 {
		// 如果没有要排除的 URL，查询所有未删除的系列
		query := fmt.Sprintf(`
			SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
			FROM %s WHERE library_id = $1 AND deleted_date IS NULL
		`, database.TableSeries)
		var series []*model.Series
		err := r.db.SelectContext(ctx, &series, query, libraryID)
		if err != nil {
			return nil, err
		}
		return series, nil
	}
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE library_id = ? AND deleted_date IS NULL AND url NOT IN (?)
	`, database.TableSeries)
	query, args, err := sqlx.In(query, libraryID, urls)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)
	var series []*model.Series
	err = r.db.SelectContext(ctx, &series, query, args...)
	if err != nil {
		return nil, err
	}
	return series, nil
}

func (r *SeriesRepositoryImpl) FindAllByTitleContaining(ctx context.Context, title string) ([]*model.Series, error) {
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE name ILIKE $1
	`, database.TableSeries)
	var series []*model.Series
	err := r.db.SelectContext(ctx, &series, query, "%"+title+"%")
	if err != nil {
		return nil, err
	}
	return series, nil
}

func (r *SeriesRepositoryImpl) GetLibraryID(ctx context.Context, seriesID string) (string, error) {
	query := fmt.Sprintf(`SELECT library_id FROM %s WHERE id = $1`, database.TableSeries)
	var libraryID string
	err := r.db.GetContext(ctx, &libraryID, query, seriesID)
	if err == sql.ErrNoRows {
		return "", model.ErrSeriesNotFound
	}
	return libraryID, err
}

func (r *SeriesRepositoryImpl) FindAllIDsByLibraryID(ctx context.Context, libraryID string) ([]string, error) {
	query := fmt.Sprintf(`SELECT id FROM %s WHERE library_id = $1`, database.TableSeries)
	var ids []string
	err := r.db.SelectContext(ctx, &ids, query, libraryID)
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *SeriesRepositoryImpl) Count(ctx context.Context) (int64, error) {
	query := fmt.Sprintf(`SELECT count(*) FROM %s`, database.TableSeries)
	var count int64
	err := r.db.GetContext(ctx, &count, query)
	return count, err
}

func (r *SeriesRepositoryImpl) CountGroupedByLibraryID(ctx context.Context) (map[string]int, error) {
	query := fmt.Sprintf(`SELECT library_id, count(*) as count FROM %s GROUP BY library_id`, database.TableSeries)
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]int)
	for rows.Next() {
		var libraryID string
		var count int
		if err := rows.Scan(&libraryID, &count); err != nil {
			return nil, err
		}
		result[libraryID] = count
	}
	return result, rows.Err()
}

func (r *SeriesRepositoryImpl) FindAllSoftDeletedByLibraryID(ctx context.Context, libraryID string) ([]*model.Series, error) {
	query := fmt.Sprintf(`
		SELECT id, library_id, name, url, file_last_modified, book_count, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE library_id = $1 AND deleted_date IS NOT NULL
	`, database.TableSeries)
	var series []*model.Series
	err := r.db.SelectContext(ctx, &series, query, libraryID)
	if err != nil {
		return nil, err
	}
	return series, nil
}

// SyncBookCount 同步更新系列的 book_count 字段（基于未删除的书籍数量）
func (r *SeriesRepositoryImpl) SyncBookCount(ctx context.Context, seriesID string) error {
	query := fmt.Sprintf(`
		UPDATE %s s
		SET book_count = counts.active_count, updated_at = $2
		FROM (
			SELECT COUNT(*) AS active_count FROM %s
			WHERE series_id = $1 AND deleted_date IS NULL
		) counts
		WHERE s.id = $1 AND s.book_count IS DISTINCT FROM counts.active_count
	`, database.TableSeries, database.TableBook)

	_, err := r.db.ExecContext(ctx, query, seriesID, time.Now().UTC())
	return err
}
