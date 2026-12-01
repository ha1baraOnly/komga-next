package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// MediaRepositoryImpl 媒体仓库 database 实现
type MediaRepositoryImpl struct {
	db *database.DB
}

func mediaSelectColumns(alias string) string {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}

	return strings.Join([]string{
		fmt.Sprintf("%sbook_id AS book_id", prefix),
		fmt.Sprintf("COALESCE(%sstatus, 'UNKNOWN') AS status", prefix),
		fmt.Sprintf("COALESCE(%smedia_type, '') AS media_type", prefix),
		fmt.Sprintf("COALESCE(%spage_count, 0) AS page_count", prefix),
		fmt.Sprintf("COALESCE(%scomment, '') AS comment", prefix),
		fmt.Sprintf("COALESCE(%sepub_divina_compatible, FALSE) AS epub_divina_compatible", prefix),
		fmt.Sprintf("COALESCE(%sepub_is_kepub, FALSE) AS epub_is_kepub", prefix),
		fmt.Sprintf("%spages AS pages", prefix),
		fmt.Sprintf("%sfiles AS files", prefix),
		fmt.Sprintf("%sextension AS extension", prefix),
		fmt.Sprintf("COALESCE(%screated_at, to_timestamp(0)) AS created_at", prefix),
		fmt.Sprintf("COALESCE(%supdated_at, to_timestamp(0)) AS updated_at", prefix),
	}, ", ")
}

// NewMediaRepository 创建媒体仓库实例
func NewMediaRepository(db *database.DB) repository.MediaRepository {
	return &MediaRepositoryImpl{db: db}
}

func (r *MediaRepositoryImpl) Upsert(ctx context.Context, media *model.Media) error {
	query := fmt.Sprintf(`
		INSERT INTO %s (
			book_id, status, media_type, page_count, comment, epub_divina_compatible, epub_is_kepub,
			pages, files, "extension", created_at, updated_at
		) VALUES (
			:book_id, :status, :media_type, :page_count, :comment, :epub_divina_compatible, :epub_is_kepub,
			:pages, :files, :extension, :created_at, :updated_at
		)
		ON CONFLICT (book_id) DO UPDATE SET
			status = EXCLUDED.status,
			media_type = EXCLUDED.media_type,
			page_count = EXCLUDED.page_count,
			comment = EXCLUDED.comment,
			epub_divina_compatible = EXCLUDED.epub_divina_compatible,
			epub_is_kepub = EXCLUDED.epub_is_kepub,
			pages = EXCLUDED.pages,
			files = EXCLUDED.files,
			"extension" = EXCLUDED.extension,
			updated_at = EXCLUDED.updated_at
	`, database.TableMedia)

	now := time.Now().UTC()
	if media.CreatedAt.IsZero() {
		media.CreatedAt = now
	}
	media.UpdatedAt = now

	_, err := r.db.NamedExecContext(ctx, query, media)
	return err
}

func (r *MediaRepositoryImpl) FindByBookID(ctx context.Context, bookID string) (*model.Media, error) {
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE book_id = $1`, mediaSelectColumns(""), database.TableMedia)
	var media model.Media
	err := r.db.GetContext(ctx, &media, query, bookID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &media, nil
}

func (r *MediaRepositoryImpl) Delete(ctx context.Context, bookID string) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE book_id = $1`, database.TableMedia)
	_, err := r.db.ExecContext(ctx, query, bookID)
	return err
}

func (r *MediaRepositoryImpl) FindByStatus(ctx context.Context, status model.MediaStatus) ([]*model.Media, error) {
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE status = $1`, mediaSelectColumns(""), database.TableMedia)
	var medias []*model.Media
	err := r.db.SelectContext(ctx, &medias, query, status)
	return medias, err
}

func (r *MediaRepositoryImpl) FindAllByBookIDs(ctx context.Context, bookIDs []string) ([]*model.Media, error) {
	if len(bookIDs) == 0 {
		return []*model.Media{}, nil
	}
	query, args, err := sqlx.In(
		fmt.Sprintf(`SELECT %s FROM %s WHERE book_id IN (?)`, mediaSelectColumns(""), database.TableMedia),
		bookIDs,
	)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)

	var list []*model.Media
	err = r.db.SelectContext(ctx, &list, query, args...)
	return list, err
}

// FindMediaTypesByBookIDs avoids loading the large pages/files media columns.
func (r *MediaRepositoryImpl) FindMediaTypesByBookIDs(ctx context.Context, bookIDs []string) (map[string]string, error) {
	result := make(map[string]string, len(bookIDs))
	if len(bookIDs) == 0 {
		return result, nil
	}
	query, args, err := sqlx.In(
		fmt.Sprintf(`SELECT book_id, COALESCE(media_type, '') AS media_type FROM %s WHERE book_id IN (?)`, database.TableMedia),
		bookIDs,
	)
	if err != nil {
		return nil, fmt.Errorf("build media type query: %w", err)
	}
	var rows []struct {
		BookID    string `db:"book_id"`
		MediaType string `db:"media_type"`
	}
	if err := r.db.SelectContext(ctx, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, fmt.Errorf("load media types: %w", err)
	}
	for _, row := range rows {
		result[row.BookID] = row.MediaType
	}
	return result, nil
}

func (r *MediaRepositoryImpl) DeleteByBookIDs(ctx context.Context, bookIDs []string) error {
	if len(bookIDs) == 0 {
		return nil
	}
	query, args, err := sqlx.In(fmt.Sprintf(`DELETE FROM %s WHERE book_id IN (?)`, database.TableMedia), bookIDs)
	if err != nil {
		return err
	}
	query = r.db.Rebind(query)
	_, err = r.db.ExecContext(ctx, query, args...)
	return err

}

func (r *MediaRepositoryImpl) Count(ctx context.Context) (int64, error) {
	var count int64
	query := fmt.Sprintf(`SELECT count(*) FROM %s`, database.TableMedia)
	err := r.db.GetContext(ctx, &count, query)
	return count, err
}

// UpsertBatch 批量插入或更新 Media 记录
func (r *MediaRepositoryImpl) UpsertBatch(ctx context.Context, medias []*model.Media) error {
	if len(medias) == 0 {
		return nil
	}

	// PostgreSQL 参数限制：65535
	// Media 表有 12 列，安全批次大小：65535 / 12 = 5461
	// 使用 2000 作为安全批次大小
	batchSize := 2000
	now := time.Now().UTC()

	for i := 0; i < len(medias); i += batchSize {
		end := i + batchSize
		if end > len(medias) {
			end = len(medias)
		}
		batch := medias[i:end]

		valueStrings := make([]string, 0, len(batch))
		valueArgs := make([]interface{}, 0, len(batch)*12)

		for j, media := range batch {
			if media.CreatedAt.IsZero() {
				media.CreatedAt = now
			}
			media.UpdatedAt = now

			// 计算参数占位符
			n := j * 12
			placeholders := make([]string, 12)
			for k := 0; k < 12; k++ {
				placeholders[k] = fmt.Sprintf("$%d", n+k+1)
			}
			valueStrings = append(valueStrings, fmt.Sprintf("(%s)", strings.Join(placeholders, ", ")))

			valueArgs = append(valueArgs,
				media.BookID,
				media.Status,
				media.MediaType,
				media.PageCount,
				media.Comment,
				media.EpubDivinaCompatible,
				media.EpubIsKepub,
				media.Pages,
				media.Files,
				media.Extension,
				media.CreatedAt,
				media.UpdatedAt,
			)
		}

		stmt := fmt.Sprintf(`
			INSERT INTO %s (
				book_id, status, media_type, page_count, comment,
				epub_divina_compatible, epub_is_kepub, pages, files, extension,
				created_at, updated_at
			)
			VALUES %s
			ON CONFLICT (book_id) DO UPDATE SET
				status = EXCLUDED.status,
				media_type = EXCLUDED.media_type,
				page_count = EXCLUDED.page_count,
				comment = EXCLUDED.comment,
				epub_divina_compatible = EXCLUDED.epub_divina_compatible,
				epub_is_kepub = EXCLUDED.epub_is_kepub,
				pages = EXCLUDED.pages,
				files = EXCLUDED.files,
				extension = EXCLUDED.extension,
				updated_at = EXCLUDED.updated_at
		`, database.TableMedia, strings.Join(valueStrings, ","))

		_, err := r.db.ExecContext(ctx, stmt, valueArgs...)
		if err != nil {
			return err
		}
	}

	return nil
}

// FindByLibraryIDAndStatus 查询指定图书馆和状态的 Media
func (r *MediaRepositoryImpl) FindByLibraryIDAndStatus(
	ctx context.Context,
	libraryID string,
	statuses []model.MediaStatus,
) ([]*model.Media, error) {
	if len(statuses) == 0 {
		return []*model.Media{}, nil
	}

	// 先构建带 IN (?) 的查询
	query := fmt.Sprintf(`
		SELECT %s
		FROM %s m
		JOIN %s b ON m.book_id = b.id
		WHERE b.library_id = ?
		  AND b.deleted_date IS NULL
		  AND m.status IN (?)
		ORDER BY b.series_id, b.number
	`, mediaSelectColumns("m"), database.TableMedia, database.TableBook)

	// 转换 statuses 为 interface{} slice
	statusStrs := make([]interface{}, len(statuses))
	for i, s := range statuses {
		statusStrs[i] = string(s)
	}

	// 使用 sqlx.In 展开 IN (?) 占位符
	query, args, err := sqlx.In(query, libraryID, statusStrs)
	if err != nil {
		return nil, err
	}

	// Rebind 将 ? 转换为 PostgreSQL 的 $1, $2, ... 格式
	query = r.db.Rebind(query)

	var medias []*model.Media
	err = r.db.SelectContext(ctx, &medias, query, args...)
	return medias, err
}

// FindSuspiciousReadyByLibraryID 查询 READY 但疑似未完成分析的 Media。
// 条件：media_type 为空或 page_count <= 0。
func (r *MediaRepositoryImpl) FindSuspiciousReadyByLibraryID(
	ctx context.Context,
	libraryID string,
) ([]*model.Media, error) {
	query := fmt.Sprintf(`
		SELECT %s
		FROM %s m
		JOIN %s b ON m.book_id = b.id
		WHERE b.library_id = $1
		  AND b.deleted_date IS NULL
		  AND m.status = $2
		  AND (COALESCE(m.media_type, '') = '' OR COALESCE(m.page_count, 0) <= 0)
		ORDER BY b.series_id, b.number
	`, mediaSelectColumns("m"), database.TableMedia, database.TableBook)

	var medias []*model.Media
	err := r.db.SelectContext(ctx, &medias, query, libraryID, model.MediaStatusReady)
	return medias, err
}

// UpdateStatusByLibraryID 批量更新指定图书馆的 Media 状态
func (r *MediaRepositoryImpl) UpdateStatusByLibraryID(
	ctx context.Context,
	libraryID string,
	status model.MediaStatus,
) error {
	query := fmt.Sprintf(`
		UPDATE %s m
		SET status = $1, updated_at = $2
		FROM %s b
		WHERE m.book_id = b.id
		  AND b.library_id = $3
		  AND b.deleted_date IS NULL
	`, database.TableMedia, database.TableBook)

	result, err := r.db.ExecContext(ctx, query, status, time.Now().UTC(), libraryID)
	if err != nil {
		return err
	}

	rowsAffected, _ := result.RowsAffected()
	log.Printf("Updated %d media records to status %s for library %s", rowsAffected, status, libraryID)
	return nil
}
