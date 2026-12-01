package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// PageHashRepositoryImpl 页面哈希仓库 SQLX 实现
// 对齐上游架构：match/unknown 不物化，从 media.pages（bytea jsonb）即时聚合。
type PageHashRepositoryImpl struct {
	db *database.DB
}

// NewPageHashRepository 创建页面哈希仓库实例
func NewPageHashRepository(db *database.DB) repository.PageHashRepository {
	return &PageHashRepositoryImpl{db: db}
}

// 展开 media.pages 的共用 SQL 片段。每页一行：hash/file_name/file_size/media_type/book_id/page_number(1 基)。
// fileHash 带 omitempty，缺失键按空串处理并在 WHERE 过滤。
const pageHashPagesExpansion = `
	FROM media m, jsonb_array_elements(COALESCE(convert_from(m.pages, 'UTF8')::jsonb, '[]'::jsonb)) WITH ORDINALITY AS p(value, idx)
`

const pageHashPagesSelect = `
	SELECT m.book_id,
	       p.idx::int AS page_number,
	       COALESCE(p.value->>'fileHash', '') AS hash,
	       COALESCE(p.value->>'fileName', '') AS file_name,
	       COALESCE((p.value->>'fileSize')::bigint, 0) AS file_size,
	       COALESCE(p.value->>'mediaType', '') AS media_type
` + pageHashPagesExpansion

func knownSortExpression(property string) (string, bool) {
	switch property {
	case "hash":
		return "k.hash", true
	case "matchCount":
		return "match_count", true
	case "deleteCount":
		return "k.delete_count", true
	case "deleteSize":
		return "(COALESCE(k.size, 0) * k.delete_count)", true
	case "fileSize", "size":
		return "k.size", true
	case "createdDate", "created":
		return "k.created_at", true
	case "lastModifiedDate", "lastModified":
		return "k.last_modified", true
	}
	return "", false
}

func unknownSortExpression(property string) (string, bool) {
	switch property {
	case "hash":
		return "hash", true
	case "fileSize", "size":
		return "file_size", true
	case "matchCount", "count":
		return "match_count", true
	case "totalSize":
		return "total_size", true
	}
	return "", false
}

func matchSortExpression(property string) (string, bool) {
	switch property {
	case "url":
		return "url", true
	case "bookId":
		return "book_id", true
	case "pageNumber":
		return "page_number", true
	case "fileName":
		return "file_name", true
	case "fileSize":
		return "file_size", true
	case "mediaType":
		return "media_type", true
	}
	return "", false
}

// buildOrderBy 将排序条款映射为 ORDER BY；未识别属性跳过，全空时回退 fallback。
func buildOrderBy(sorts []repository.PageHashSort, mapper func(string) (string, bool), fallback string) string {
	var clauses []string
	for _, sort := range sorts {
		expr, ok := mapper(sort.Property)
		if !ok {
			continue
		}
		direction := "ASC"
		if sort.Descending {
			direction = "DESC"
		}
		clauses = append(clauses, expr+" "+direction+" NULLS LAST")
	}
	if len(clauses) == 0 {
		return fallback
	}
	return strings.Join(clauses, ", ")
}

func (r *PageHashRepositoryImpl) CreateKnown(ctx context.Context, hash *model.PageHashKnown) error {
	query := `
		INSERT INTO page_hash_known (hash, action, size, media_type, delete_count, created_at, last_modified)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	if hash.CreatedAt.IsZero() {
		hash.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.ExecContext(ctx, query,
		hash.Hash, hash.Action, hash.Size, hash.MediaType, hash.DeleteCount, hash.CreatedAt, hash.LastModified,
	)
	return err
}

func (r *PageHashRepositoryImpl) UpdateKnown(ctx context.Context, hash *model.PageHashKnown) error {
	query := `
		UPDATE page_hash_known SET
			action = $1, size = $2, media_type = $3, delete_count = $4, last_modified = $5
		WHERE hash = $6
	`
	now := time.Now().UTC()
	_, err := r.db.ExecContext(ctx, query,
		hash.Action, hash.Size, hash.MediaType, hash.DeleteCount, now, hash.Hash,
	)
	return err
}

func (r *PageHashRepositoryImpl) DeleteKnown(ctx context.Context, hash string) error {
	query := `DELETE FROM page_hash_known WHERE hash = $1`
	_, err := r.db.ExecContext(ctx, query, hash)
	return err
}

const knownColumns = `
	SELECT k.hash, k.action, k.size, k.media_type, k.delete_count, k.created_at, k.last_modified,
	       COALESCE(mc.cnt, 0)::int AS match_count
	FROM page_hash_known k
	LEFT JOIN (
		SELECT p.value->>'fileHash' AS hash, count(*) AS cnt
	` + pageHashPagesExpansion + `
		WHERE COALESCE(p.value->>'fileHash', '') <> ''
		GROUP BY 1
	) mc ON mc.hash = k.hash
`

func scanKnown(rows *sql.Rows) ([]*model.PageHashKnown, error) {
	var result []*model.PageHashKnown
	for rows.Next() {
		var known model.PageHashKnown
		var size sql.NullInt64
		var mediaType sql.NullString
		var lastModified sql.NullTime
		if err := rows.Scan(&known.Hash, &known.Action, &size, &mediaType, &known.DeleteCount,
			&known.CreatedAt, &lastModified, &known.MatchCount); err != nil {
			return nil, err
		}
		if size.Valid {
			known.Size = &size.Int64
		}
		known.MediaType = mediaType.String
		if lastModified.Valid {
			t := lastModified.Time
			known.LastModified = &t
		}
		result = append(result, &known)
	}
	return result, rows.Err()
}

func (r *PageHashRepositoryImpl) FindKnownByHash(ctx context.Context, hash string) (*model.PageHashKnown, error) {
	query := knownColumns + ` WHERE k.hash = $1`
	rows, err := r.db.QueryContext(ctx, query, hash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	knowns, err := scanKnown(rows)
	if err != nil || len(knowns) == 0 {
		return nil, err
	}
	return knowns[0], nil
}

func (r *PageHashRepositoryImpl) FindAllKnown(
	ctx context.Context,
	actions []model.PageHashAction,
	sorts []repository.PageHashSort,
	page, size int,
) ([]*model.PageHashKnown, int64, error) {
	var args []interface{}
	whereClause := ""
	if len(actions) > 0 {
		whereClause = " WHERE k.action = ANY($1)"
		actionStrings := make([]string, len(actions))
		for i, action := range actions {
			actionStrings[i] = string(action)
		}
		args = append(args, actionStrings)
	}

	countQuery := `SELECT count(*) FROM page_hash_known k` + whereClause
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, args...); err != nil {
		return nil, 0, err
	}

	orderBy := buildOrderBy(sorts, knownSortExpression, "k.created_at DESC")
	query := knownColumns + whereClause + fmt.Sprintf(" ORDER BY %s LIMIT %d OFFSET %d", orderBy, size, (page-1)*size)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	knowns, err := scanKnown(rows)
	return knowns, total, err
}

func (r *PageHashRepositoryImpl) FindAllUnknown(
	ctx context.Context,
	sorts []repository.PageHashSort,
	page, size int,
) ([]*model.PageHashUnknown, int64, error) {
	// 同 hash 匹配行数 > 1（同书多页也计，对齐上游 count(book_id) 语义）且不在 known 表
	aggregated := `
		SELECT hash, min(file_size) AS file_size, count(*)::int AS match_count, (count(*) * min(file_size)) AS total_size
		FROM (` + pageHashPagesSelect + `) x
		WHERE x.hash <> ''
		  AND NOT EXISTS (SELECT 1 FROM page_hash_known k WHERE k.hash = x.hash)
		GROUP BY hash
		HAVING count(*) > 1
	`

	countQuery := `SELECT count(*) FROM (` + aggregated + `) agg`
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery); err != nil {
		return nil, 0, err
	}

	orderBy := buildOrderBy(sorts, unknownSortExpression, "total_size DESC")
	query := `SELECT hash, file_size, match_count FROM (` + aggregated + fmt.Sprintf(") agg ORDER BY %s LIMIT %d OFFSET %d", orderBy, size, (page-1)*size)

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var result []*model.PageHashUnknown
	for rows.Next() {
		var unknown model.PageHashUnknown
		if err := rows.Scan(&unknown.Hash, &unknown.Size, &unknown.MatchCount); err != nil {
			return nil, 0, err
		}
		result = append(result, &unknown)
	}
	return result, total, rows.Err()
}

func (r *PageHashRepositoryImpl) FindMatchesByHash(
	ctx context.Context,
	hash string,
	sorts []repository.PageHashSort,
	page, size int,
) ([]*model.PageHashMatch, int64, error) {
	matched := `
		SELECT x.book_id, b.url, x.page_number, x.file_name, x.file_size, x.media_type
		FROM (` + pageHashPagesSelect + `) x
		JOIN book b ON b.id = x.book_id
		WHERE x.hash = $1
	`

	countQuery := `SELECT count(*) FROM (` + matched + ") m"
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, hash); err != nil {
		return nil, 0, err
	}

	orderBy := buildOrderBy(sorts, matchSortExpression, "url ASC, page_number ASC")
	query := `SELECT book_id, url, page_number, file_name, file_size, media_type FROM (` + matched + fmt.Sprintf(") m ORDER BY %s LIMIT %d OFFSET %d", orderBy, size, (page-1)*size)

	rows, err := r.db.QueryContext(ctx, query, hash)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var result []*model.PageHashMatch
	for rows.Next() {
		var match model.PageHashMatch
		if err := rows.Scan(&match.BookID, &match.PageURL, &match.PageNumber, &match.FileName, &match.FileSize, &match.MediaType); err != nil {
			return nil, 0, err
		}
		match.Hash = hash
		result = append(result, &match)
	}
	return result, total, rows.Err()
}

func (r *PageHashRepositoryImpl) GetKnownThumbnail(ctx context.Context, hash string) ([]byte, error) {
	var thumbnail []byte
	err := r.db.GetContext(ctx, &thumbnail, `SELECT thumbnail FROM page_hash_thumbnail WHERE hash = $1`, hash)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return thumbnail, nil
}

func (r *PageHashRepositoryImpl) UpsertKnownThumbnail(ctx context.Context, hash string, thumbnail []byte) error {
	query := `
		INSERT INTO page_hash_thumbnail (hash, thumbnail)
		VALUES ($1, $2)
		ON CONFLICT (hash) DO UPDATE SET thumbnail = EXCLUDED.thumbnail
	`
	_, err := r.db.ExecContext(ctx, query, hash, thumbnail)
	return err
}

func (r *PageHashRepositoryImpl) IncrementDeleteCount(ctx context.Context, hash string, count int) error {
	if count <= 0 {
		return nil
	}
	query := `
		UPDATE page_hash_known SET delete_count = delete_count + $1, last_modified = $2
		WHERE hash = $3
	`
	_, err := r.db.ExecContext(ctx, query, count, time.Now().UTC(), hash)
	return err
}
