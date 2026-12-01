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
	bookInsertionColumns = `
		id, series_id, library_id, name, url, number, file_last_modified,
		file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
	`
	bookUpsertConflict = `
		ON CONFLICT (id) DO UPDATE SET
			series_id = EXCLUDED.series_id,
			library_id = EXCLUDED.library_id,
			name = EXCLUDED.name,
			url = EXCLUDED.url,
			number = EXCLUDED.number,
			file_last_modified = EXCLUDED.file_last_modified,
			file_size = EXCLUDED.file_size,
			file_hash = EXCLUDED.file_hash,
			file_hash_koreader = EXCLUDED.file_hash_koreader,
			deleted_date = EXCLUDED.deleted_date,
			one_shot = EXCLUDED.one_shot,
			updated_at = EXCLUDED.updated_at
	`
)

// BookRepositoryImpl 书籍仓库 database 实现
type BookRepositoryImpl struct {
	db *database.DB
}

var _ repository.KoreaderBookVisibilityRepository = (*BookRepositoryImpl)(nil)

// NewBookRepository 创建书籍仓库实例
func NewBookRepository(db *database.DB) *BookRepositoryImpl {
	return &BookRepositoryImpl{db: db}
}

func (r *BookRepositoryImpl) Upsert(ctx context.Context, book *model.Book) error {
	if book.ID == "" {
		book.ID = utils.GenerateTSID().String()
	}

	query := fmt.Sprintf(`
		INSERT INTO %s (%s)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		%s
	`, database.TableBook, bookInsertionColumns, bookUpsertConflict)
	now := time.Now().UTC()
	if book.CreatedAt.IsZero() {
		book.CreatedAt = now
	}
	book.UpdatedAt = now
	_, err := r.db.ExecContext(ctx, query,
		book.ID, book.SeriesID, book.LibraryID, book.Name, book.URL, book.Number,
		book.FileLastModified, book.FileSize, book.FileHash, book.FileHashKoreader,
		book.DeletedDate, book.OneShot, book.CreatedAt, book.UpdatedAt,
	)
	return err
}

func (r *BookRepositoryImpl) SoftDelete(ctx context.Context, id string) error {
	query := fmt.Sprintf(`
	 UPDATE %s SET deleted_date = $1 WHERE id = $2`, database.TableBook)
	_, err := r.db.ExecContext(ctx, query, time.Now().UTC(), id)
	return err
}

func (r *BookRepositoryImpl) SoftDeleteByIDs(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	now := time.Now().UTC()
	query := fmt.Sprintf(`UPDATE %s SET deleted_date = ?, updated_at = ? WHERE id IN (?)`, database.TableBook)
	query, args, err := sqlx.In(query, now, now, ids)
	if err != nil {
		return err
	}
	query = r.db.Rebind(query)
	_, err = r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *BookRepositoryImpl) Delete(ctx context.Context, id string) error {
	query := fmt.Sprintf(`
		DELETE FROM %s WHERE id = $1`, database.TableBook)
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

// FindByID 根据ID查询书籍
func (r *BookRepositoryImpl) FindByID(ctx context.Context, id string) (*model.Book, error) {
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, last_seen_scan_id,
		       file_delete_status, file_delete_requested_at, file_deleted_at, file_delete_error,
		       one_shot, created_at, updated_at
		FROM %s WHERE id = $1
	`, database.TableBook)
	var book model.Book
	err := r.db.GetContext(ctx, &book, query, id)
	if err == sql.ErrNoRows {
		return nil, model.ErrBookNotFound
	}
	if err != nil {
		return nil, err
	}
	return &book, nil
}

func (r *BookRepositoryImpl) FindBySeriesID(ctx context.Context, seriesID string, page, size int) ([]*model.Book, int64, error) {
	countQuery := fmt.Sprintf(`SELECT count(*) FROM %s WHERE series_id = $1`, database.TableBook)
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, seriesID); err != nil {
		return nil, 0, err
	}

	query := fmt.Sprintf(`
		SELECT %s
		FROM %s
		WHERE series_id = $1
		ORDER BY number
		LIMIT $2 OFFSET $3
	`, bookInsertionColumns, database.TableBook)

	var books []*model.Book
	if err := r.db.SelectContext(ctx, &books, query, seriesID, size, page*size); err != nil {
		return nil, 0, err
	}

	return books, total, nil
}

func (r *BookRepositoryImpl) FindByLibraryID(ctx context.Context, libraryID string, page, size int) ([]*model.Book, int64, error) {
	countQuery := fmt.Sprintf(`SELECT count(*) FROM %s WHERE library_id = $1`, database.TableBook)
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, libraryID); err != nil {
		return nil, 0, err
	}

	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE library_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, database.TableBook)

	var books []*model.Book
	if err := r.db.SelectContext(ctx, &books, query, libraryID, size, page*size); err != nil {
		return nil, 0, err
	}
	return books, total, nil
}

func (r *BookRepositoryImpl) FindByURL(ctx context.Context, url string) (*model.Book, error) {
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE url = $1
	`, database.TableBook)
	var book model.Book
	err := r.db.GetContext(ctx, &book, query, url)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &book, nil
}

func (r *BookRepositoryImpl) FindAllByURLs(ctx context.Context, urls []string) ([]*model.Book, error) {
	if len(urls) == 0 {
		return []*model.Book{}, nil
	}
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, last_seen_scan_id,
		       file_delete_status, file_delete_requested_at, file_deleted_at, file_delete_error,
		       one_shot, created_at, updated_at
		FROM %s WHERE url IN (?)
	`, database.TableBook)
	query, args, err := sqlx.In(query, urls)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)
	var books []*model.Book
	err = r.db.SelectContext(ctx, &books, query, args...)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) UpsertBatch(ctx context.Context, books []*model.Book) error {
	if len(books) == 0 {
		return nil
	}

	// PostgreSQL parameter limit is 65535.
	// We insert 14 columns per row.
	// Safe limit: 65535 / 14 = 4681.
	// We use 2000 as a safe batch size.
	batchSize := 2000
	now := time.Now().UTC()

	for i := 0; i < len(books); i += batchSize {
		end := i + batchSize
		if end > len(books) {
			end = len(books)
		}
		batch := books[i:end]

		valueStrings := make([]string, 0, len(batch))
		valueArgs := make([]interface{}, 0, len(batch)*14)

		for j, book := range batch {
			if book.ID == "" {
				book.ID = utils.GenerateTSID().String()
			}
			if book.CreatedAt.IsZero() {
				book.CreatedAt = now
			}
			book.UpdatedAt = now

			// Calculate parameter placeholders for this row
			// $1, $2, ... $14 (for first row)
			n := j * 14
			placeholders := make([]string, 14)
			for k := 0; k < 14; k++ {
				placeholders[k] = fmt.Sprintf("$%d", n+k+1)
			}
			valueStrings = append(valueStrings, fmt.Sprintf("(%s)", strings.Join(placeholders, ", ")))

			valueArgs = append(valueArgs,
				book.ID, book.SeriesID, book.LibraryID, book.Name, book.URL, book.Number,
				book.FileLastModified, book.FileSize, book.FileHash, book.FileHashKoreader,
				book.DeletedDate, book.OneShot, book.CreatedAt, book.UpdatedAt,
			)
		}

		stmt := fmt.Sprintf(`
			INSERT INTO %s (%s)
			VALUES %s
			%s
		`, database.TableBook, bookInsertionColumns, strings.Join(valueStrings, ","), bookUpsertConflict)

		_, err := r.db.ExecContext(ctx, stmt, valueArgs...)
		if err != nil {
			return err
		}
	}

	return nil
}

func (r *BookRepositoryImpl) UpdateScanNumberingBatch(ctx context.Context, books []*model.Book) error {
	const batchSize = 2000
	for start := 0; start < len(books); start += batchSize {
		end := min(start+batchSize, len(books))
		args := []interface{}{time.Now().UTC(), model.BookFileDeleteStatusPending, model.BookFileDeleteStatusFailed}
		values := make([]string, 0, end-start)
		for _, book := range books[start:end] {
			if book == nil || book.ID == "" {
				continue
			}
			index := len(args) + 1
			values = append(values, fmt.Sprintf("($%d::text,$%d::text,$%d::double precision)", index, index+1, index+2))
			args = append(args, book.ID, book.Name, book.Number)
		}
		if len(values) == 0 {
			continue
		}
		query := fmt.Sprintf(`
			UPDATE %s AS b
			SET name = numbering.name, number = numbering.number, updated_at = $1
			FROM (VALUES %s) AS numbering(id,name,number)
			WHERE b.id = numbering.id
			  AND b.deleted_date IS NULL
			  AND b.file_delete_status NOT IN ($2,$3)
			  AND (b.name IS DISTINCT FROM numbering.name OR b.number IS DISTINCT FROM numbering.number)
		`, database.TableBook, strings.Join(values, ","))
		if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("update scan numbering batch: %w", err)
		}
	}
	return nil
}

func (r *BookRepositoryImpl) FindByFileHash(ctx context.Context, fileHash string) (*model.Book, error) {
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE file_hash = $1 LIMIT 1
	`, database.TableBook)
	var book model.Book
	err := r.db.GetContext(ctx, &book, query, fileHash)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &book, nil
}

func (r *BookRepositoryImpl) FindAllByFileHash(ctx context.Context, fileHash string) ([]*model.Book, error) {
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE file_hash = $1
	`, database.TableBook)
	var books []*model.Book
	err := r.db.SelectContext(ctx, &books, query, fileHash)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) FindAllByHashKoreader(ctx context.Context, hashKoreader string) ([]*model.Book, error) {
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE file_hash_koreader = $1
	`, database.TableBook)
	var books []*model.Book
	err := r.db.SelectContext(ctx, &books, query, hashKoreader)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) FindAllVisibleByHashKoreader(ctx context.Context, hash string, searchCtx model.SearchContext) ([]*model.Book, error) {
	query := `SELECT b.id, b.series_id, b.library_id, b.name, b.url, b.number, b.file_last_modified,
		b.file_size, b.file_hash, b.file_hash_koreader, b.deleted_date, b.one_shot, b.created_at, b.updated_at
		FROM book b LEFT JOIN series_metadata sm ON sm.series_id = b.series_id`
	clauses, args := appendVisibilityFilter([]string{"b.file_hash_koreader = ?", "b.deleted_date IS NULL"}, []interface{}{hash}, "b.library_id", "sm", searchCtx)
	query += " WHERE " + strings.Join(clauses, " AND ")
	var books []*model.Book
	if err := r.db.SelectContext(ctx, &books, r.db.Rebind(query), args...); err != nil {
		return nil, fmt.Errorf("find visible KOReader books: %w", err)
	}
	return books, nil
}

func (r *BookRepositoryImpl) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Book, error) {
	if len(ids) == 0 {
		return []*model.Book{}, nil
	}
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE id IN (?)
	`, database.TableBook)
	query, args, err := sqlx.In(query, ids)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)
	var books []*model.Book
	err = r.db.SelectContext(ctx, &books, query, args...)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Book, int64, error) {
	return r.SearchWithCond(ctx, nil, pageable)
}

func (r *BookRepositoryImpl) SearchWithCond(ctx context.Context, cond model.BookCond, pageable model.Pageable) ([]*model.Book, int64, error) {
	builder := NewBookQueryBuilder("")
	result := builder.Build(cond)
	sortBuilder := NewSortBuilder()
	joins := mergeJoinClauses(result.Joins, sortBuilder.GetRequiredJoinsForBookSort(pageable.Sort), "b")

	baseQuery := fmt.Sprintf(`SELECT b.id, b.series_id, b.library_id, b.name, b.url, b.number, b.file_last_modified, b.file_size, b.file_hash, b.file_hash_koreader, b.deleted_date, b.one_shot, b.created_at, b.updated_at FROM %s b`, database.TableBook)

	joinArgs := make([]interface{}, 0)
	if len(joins) > 0 {
		joinSQL, args := flattenJoinClauses(joins)
		baseQuery += " " + joinSQL
		joinArgs = append(joinArgs, args...)
	}

	whereClauses := []string{"1=1"}
	whereArgs := []interface{}{}

	if result.WhereClause != "" {
		whereClauses = append(whereClauses, result.WhereClause)
		whereArgs = append(whereArgs, result.Args...)
	}

	queryArgs := combineJoinAndWhereArgs(joinArgs, whereArgs)

	baseQuery += " WHERE " + strings.Join(whereClauses, " AND ")

	if result.UseDistinct {
		baseQuery = strings.Replace(baseQuery, "SELECT b.", "SELECT DISTINCT b.", 1)
	}

	countQuery := fmt.Sprintf(`SELECT count(%s) FROM %s b`, func() string {
		if result.UseDistinct {
			return "DISTINCT b.id"
		}
		return "*"
	}(), database.TableBook)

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

	baseQuery += sortBuilder.BuildBookOrderBy(pageable.Sort, result.UseDistinct)

	if pageable.Size > 0 {
		baseQuery += fmt.Sprintf(" LIMIT %d OFFSET %d", pageable.Size, pageable.Page*pageable.Size)
	}

	baseQuery = r.db.Rebind(baseQuery)
	var books []*model.Book
	if err := r.db.SelectContext(ctx, &books, baseQuery, queryArgs...); err != nil {
		return nil, 0, err
	}

	return books, total, nil
}

func (r *BookRepositoryImpl) CountBySeriesID(ctx context.Context, seriesID string) (int64, error) {
	query := fmt.Sprintf(`SELECT count(*) FROM %s WHERE series_id = $1`, database.TableBook)
	var count int64
	err := r.db.GetContext(ctx, &count, query, seriesID)
	return count, err
}

func (r *BookRepositoryImpl) CountByLibraryID(ctx context.Context, libraryID string) (int64, error) {
	query := fmt.Sprintf(`SELECT count(*) FROM %s WHERE library_id = $1`, database.TableBook)
	var count int64
	err := r.db.GetContext(ctx, &count, query, libraryID)
	return count, err
}

func (r *BookRepositoryImpl) SoftDeleteBySeriesID(ctx context.Context, seriesID string) error {
	// Mark series books as pending file deletion so EmptyTrash cannot hard-delete
	// them before DELETE_SERIES physical deletion completes.
	// Already-COMPLETED rows keep their durable completed state (file already gone).
	// FAILED rows are re-queued as PENDING.
	now := time.Now().UTC()
	query := fmt.Sprintf(`
		UPDATE %s
		SET deleted_date = COALESCE(deleted_date, $1),
		    file_delete_status = CASE
		        WHEN file_delete_status = $2 THEN file_delete_status
		        ELSE $3
		    END,
		    file_delete_requested_at = CASE
		        WHEN file_delete_status = $2 THEN file_delete_requested_at
		        ELSE COALESCE(file_delete_requested_at, $1)
		    END,
		    file_deleted_at = CASE
		        WHEN file_delete_status = $2 THEN file_deleted_at
		        ELSE NULL
		    END,
		    file_delete_error = CASE
		        WHEN file_delete_status = $2 THEN file_delete_error
		        ELSE ''
		    END,
		    updated_at = $1
		WHERE series_id = $4
	`, database.TableBook)
	_, err := r.db.ExecContext(
		ctx,
		query,
		now,
		model.BookFileDeleteStatusCompleted,
		model.BookFileDeleteStatusPending,
		seriesID,
	)
	return err
}

func (r *BookRepositoryImpl) Restore(ctx context.Context, id string) error {
	query := fmt.Sprintf(`UPDATE %s SET deleted_date = NULL WHERE id = $1`, database.TableBook)
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *BookRepositoryImpl) FindAll(ctx context.Context) ([]*model.Book, error) {
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
		FROM %s ORDER BY created_at DESC
	`, database.TableBook)
	var books []*model.Book
	err := r.db.SelectContext(ctx, &books, query)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) FindAllByLibraryIDNoPaging(ctx context.Context, libraryID string) ([]*model.Book, error) {
	// Include file-delete columns so EmptyTrash missing-file cleanup can skip
	// PENDING/FAILED rows that must remain for requeue / DELETE_SERIES.
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, last_seen_scan_id,
		       file_delete_status, file_delete_requested_at, file_deleted_at, file_delete_error,
		       one_shot, created_at, updated_at
		FROM %s WHERE library_id = $1 ORDER BY created_at DESC
	`, database.TableBook)
	var books []*model.Book
	err := r.db.SelectContext(ctx, &books, query, libraryID)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) FindActiveByLibraryIDNotSeenInScan(ctx context.Context, libraryID string, scanID string) ([]*model.Book, error) {
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, last_seen_scan_id,
		       file_delete_status, file_delete_requested_at, file_deleted_at, file_delete_error,
		       one_shot, created_at, updated_at
		FROM %s
		WHERE library_id = $1
		  AND deleted_date IS NULL
		  AND (last_seen_scan_id IS NULL OR last_seen_scan_id <> $2)
		ORDER BY created_at DESC
	`, database.TableBook)
	var books []*model.Book
	err := r.db.SelectContext(ctx, &books, query, libraryID, scanID)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) FindAllBySeriesID(ctx context.Context, seriesID string) ([]*model.Book, error) {
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, last_seen_scan_id,
		       file_delete_status, file_delete_requested_at, file_deleted_at, file_delete_error,
		       one_shot, created_at, updated_at
		FROM %s WHERE series_id = $1 ORDER BY number
	`, database.TableBook)
	var books []*model.Book
	err := r.db.SelectContext(ctx, &books, query, seriesID)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) FindAllNotDeletedByLibraryIDAndURLNotIn(ctx context.Context, libraryID string, urls []string) ([]*model.Book, error) {
	if len(urls) == 0 {
		// 如果没有要排除的 URL，查询所有未删除的书籍
		query := fmt.Sprintf(`
			SELECT id, series_id, library_id, name, url, number, file_last_modified,
			       file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
			FROM %s WHERE library_id = $1 AND deleted_date IS NULL
		`, database.TableBook)
		var books []*model.Book
		err := r.db.SelectContext(ctx, &books, query, libraryID)
		if err != nil {
			return nil, err
		}
		return books, nil
	}
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at
		FROM %s WHERE library_id = ? AND deleted_date IS NULL AND url NOT IN (?)
	`, database.TableBook)
	query, args, err := sqlx.In(query, libraryID, urls)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)
	var books []*model.Book
	err = r.db.SelectContext(ctx, &books, query, args...)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) GetLibraryID(ctx context.Context, bookID string) (string, error) {
	query := fmt.Sprintf(`SELECT library_id FROM %s WHERE id = $1`, database.TableBook)
	var libraryID string
	err := r.db.GetContext(ctx, &libraryID, query, bookID)
	if err == sql.ErrNoRows {
		return "", model.ErrBookNotFound
	}
	return libraryID, err
}

func (r *BookRepositoryImpl) GetSeriesID(ctx context.Context, bookID string) (string, error) {
	query := fmt.Sprintf(`SELECT series_id FROM %s WHERE id = $1`, database.TableBook)
	var seriesID string
	err := r.db.GetContext(ctx, &seriesID, query, bookID)
	if err == sql.ErrNoRows {
		return "", model.ErrBookNotFound
	}
	return seriesID, err
}

func (r *BookRepositoryImpl) FindAllIDsByLibraryID(ctx context.Context, libraryID string) ([]string, error) {
	query := fmt.Sprintf(`SELECT id FROM %s WHERE library_id = $1`, database.TableBook)
	var ids []string
	err := r.db.SelectContext(ctx, &ids, query, libraryID)
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *BookRepositoryImpl) FindAllIDsBySeriesID(ctx context.Context, seriesID string) ([]string, error) {
	query := fmt.Sprintf(`SELECT id FROM %s WHERE series_id = $1 ORDER BY number, id`, database.TableBook)
	var ids []string
	err := r.db.SelectContext(ctx, &ids, query, seriesID)
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *BookRepositoryImpl) GetSeriesBookCounts(ctx context.Context, seriesIDs []string) (map[string]int, error) {
	if len(seriesIDs) == 0 {
		return make(map[string]int), nil
	}
	query := fmt.Sprintf(`
		SELECT series_id, COUNT(*) as count
		FROM %s
		WHERE series_id IN (?) AND deleted_date IS NULL
		GROUP BY series_id
	`, database.TableBook)
	query, args, err := sqlx.In(query, seriesIDs)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]int)
	for rows.Next() {
		var seriesID string
		var count int
		if err := rows.Scan(&seriesID, &count); err != nil {
			return nil, err
		}
		result[seriesID] = count
	}
	return result, rows.Err()
}

func (r *BookRepositoryImpl) DeleteByIDs(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	query := fmt.Sprintf(`DELETE FROM %s WHERE id IN (?)`, database.TableBook)
	query, args, err := sqlx.In(query, ids)
	if err != nil {
		return err
	}
	query = r.db.Rebind(query)
	_, err = r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *BookRepositoryImpl) DeleteAll(ctx context.Context) error {
	query := fmt.Sprintf(`DELETE FROM %s`, database.TableBook)
	_, err := r.db.ExecContext(ctx, query)
	return err
}

func (r *BookRepositoryImpl) MarkSeenByScanID(ctx context.Context, ids []string, scanID string) error {
	if len(ids) == 0 {
		return nil
	}
	query := fmt.Sprintf(`
		UPDATE %s
		SET last_seen_scan_id = ?
		WHERE id IN (?)
	`, database.TableBook)
	query, args, err := sqlx.In(query, scanID, ids)
	if err != nil {
		return err
	}
	query = r.db.Rebind(query)
	_, err = r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *BookRepositoryImpl) Count(ctx context.Context) (int64, error) {
	query := fmt.Sprintf(`SELECT count(*) FROM %s`, database.TableBook)
	var count int64
	err := r.db.GetContext(ctx, &count, query)
	return count, err
}

func (r *BookRepositoryImpl) SumFileSize(ctx context.Context) (int64, error) {
	query := fmt.Sprintf(`SELECT COALESCE(SUM(file_size), 0) FROM %s`, database.TableBook)
	var sum int64
	err := r.db.GetContext(ctx, &sum, query)
	return sum, err
}

func (r *BookRepositoryImpl) CountGroupedByLibraryID(ctx context.Context) (map[string]int, error) {
	query := fmt.Sprintf(`SELECT library_id, count(*) as count FROM %s GROUP BY library_id`, database.TableBook)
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

func (r *BookRepositoryImpl) CountGroupedBySeriesID(ctx context.Context) (map[string]int, error) {
	query := fmt.Sprintf(`SELECT series_id, count(*) as count FROM %s GROUP BY series_id`, database.TableBook)
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]int)
	for rows.Next() {
		var seriesID string
		var count int
		if err := rows.Scan(&seriesID, &count); err != nil {
			return nil, err
		}
		result[seriesID] = count
	}
	return result, rows.Err()
}

func (r *BookRepositoryImpl) UpsertWithModifiedTime(ctx context.Context, book *model.Book, updateModifiedTime bool) error {
	if !updateModifiedTime {
		book.FileLastModified = time.Time{}
	}
	return r.Upsert(ctx, book)
}

func (r *BookRepositoryImpl) FindAllSoftDeletedByLibraryID(ctx context.Context, libraryID string) ([]*model.Book, error) {
	// EmptyTrash must not hard-delete rows whose physical file delete is still
	// pending or failed; those remain for startup requeue / operator inspection.
	// Scan-missing soft deletes (status '') and completed file deletions are eligible.
	query := fmt.Sprintf(`
		SELECT id, series_id, library_id, name, url, number, file_last_modified,
		       file_size, file_hash, file_hash_koreader, deleted_date, last_seen_scan_id,
		       file_delete_status, file_delete_requested_at, file_deleted_at, file_delete_error,
		       one_shot, created_at, updated_at
		FROM %s
		WHERE library_id = $1
		  AND deleted_date IS NOT NULL
		  AND file_delete_status NOT IN ($2, $3)
	`, database.TableBook)
	var books []*model.Book
	err := r.db.SelectContext(
		ctx,
		&books,
		query,
		libraryID,
		model.BookFileDeleteStatusPending,
		model.BookFileDeleteStatusFailed,
	)
	if err != nil {
		return nil, err
	}
	return books, nil
}

func (r *BookRepositoryImpl) HasInFlightFileDeletionBySeriesID(ctx context.Context, seriesID string) (bool, error) {
	query := fmt.Sprintf(`
		SELECT EXISTS (
			SELECT 1
			FROM %s
			WHERE series_id = $1
			  AND file_delete_status IN ($2, $3)
		)
	`, database.TableBook)
	var exists bool
	err := r.db.GetContext(
		ctx,
		&exists,
		query,
		seriesID,
		model.BookFileDeleteStatusPending,
		model.BookFileDeleteStatusFailed,
	)
	return exists, err
}

func (r *BookRepositoryImpl) FindIDsForPendingFileDeletion(ctx context.Context) ([]string, error) {
	query := fmt.Sprintf(`
		SELECT id
		FROM %s
		WHERE deleted_date IS NOT NULL
		  AND file_delete_status IN ($1, $2)
		ORDER BY file_delete_requested_at NULLS LAST, id
	`, database.TableBook)
	var ids []string
	err := r.db.SelectContext(
		ctx,
		&ids,
		query,
		model.BookFileDeleteStatusPending,
		model.BookFileDeleteStatusFailed,
	)
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *BookRepositoryImpl) MarkFileDeletionRequested(ctx context.Context, id string, requestedAt time.Time) error {
	query := fmt.Sprintf(`
		UPDATE %s
		SET deleted_date = COALESCE(deleted_date, $1),
		    file_delete_status = $2,
		    file_delete_requested_at = $1,
		    file_deleted_at = NULL,
		    file_delete_error = '',
		    updated_at = $1
		WHERE id = $3
	`, database.TableBook)
	_, err := r.db.ExecContext(ctx, query, requestedAt, model.BookFileDeleteStatusPending, id)
	return err
}

func (r *BookRepositoryImpl) MarkFileDeletionCompleted(ctx context.Context, id string, completedAt time.Time) error {
	query := fmt.Sprintf(`
		UPDATE %s
		SET file_delete_status = $1,
		    file_deleted_at = $2,
		    file_delete_error = '',
		    updated_at = $2
		WHERE id = $3
	`, database.TableBook)
	_, err := r.db.ExecContext(ctx, query, model.BookFileDeleteStatusCompleted, completedAt, id)
	return err
}

func (r *BookRepositoryImpl) MarkFileDeletionFailed(ctx context.Context, id string, message string) error {
	query := fmt.Sprintf(`
		UPDATE %s
		SET file_delete_status = $1,
		    file_delete_error = $2,
		    updated_at = $3
		WHERE id = $4
	`, database.TableBook)
	_, err := r.db.ExecContext(ctx, query, model.BookFileDeleteStatusFailed, message, time.Now().UTC(), id)
	return err
}

func (r *BookRepositoryImpl) FindFirstIDInSeries(ctx context.Context, seriesID string) (string, error) {
	query := fmt.Sprintf(`SELECT id FROM %s WHERE series_id = $1 ORDER BY number LIMIT 1`, database.TableBook)
	var id string
	err := r.db.GetContext(ctx, &id, query, seriesID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

func (r *BookRepositoryImpl) FindLastIDInSeries(ctx context.Context, seriesID string) (string, error) {
	query := fmt.Sprintf(`SELECT id FROM %s WHERE series_id = $1 ORDER BY number DESC LIMIT 1`, database.TableBook)
	var id string
	err := r.db.GetContext(ctx, &id, query, seriesID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

func (r *BookRepositoryImpl) FindFirstUnreadIDInSeries(ctx context.Context, seriesID, userID string) (string, error) {
	query := fmt.Sprintf(`
		SELECT b.id FROM %s b
		LEFT JOIN read_progress rp ON b.id = rp.book_id AND rp.user_id = $2
		WHERE b.series_id = $1 AND (rp.completed = false OR rp.completed IS NULL)
		ORDER BY b.number LIMIT 1
	`, database.TableBook)
	var id string
	err := r.db.GetContext(ctx, &id, query, seriesID, userID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}
