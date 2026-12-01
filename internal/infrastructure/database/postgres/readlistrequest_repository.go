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
	"github.com/jmoiron/sqlx"
)

// ReadListRequestRepositoryImpl 阅读列表请求仓库 SQLX 实现
type ReadListRequestRepositoryImpl struct {
	db *database.DB
}

// NewReadListRequestRepository 创建阅读列表请求仓库实例
func NewReadListRequestRepository(db *database.DB) repository.ReadListRequestRepository {
	return &ReadListRequestRepositoryImpl{db: db}
}

func (r *ReadListRequestRepositoryImpl) Create(ctx context.Context, request *model.ReadListRequest) error {
	query := `
		INSERT INTO ` + database.TableReadListRequest + ` (id, name, readlist_id, match_count, error_count, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	_, err := r.db.ExecContext(ctx, query,
		request.ID, request.Name, request.ReadListID,
		request.MatchCount, request.ErrorCount, request.CreatedAt,
	)
	return err
}

func (r *ReadListRequestRepositoryImpl) Upsert(ctx context.Context, request *model.ReadListRequest) error {
	query := `
		INSERT INTO ` + database.TableReadListRequest + ` (id, name, readlist_id, match_count, error_count, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			readlist_id = EXCLUDED.readlist_id,
			match_count = EXCLUDED.match_count,
			error_count = EXCLUDED.error_count
	`
	_, err := r.db.ExecContext(ctx, query,
		request.ID, request.Name, request.ReadListID,
		request.MatchCount, request.ErrorCount, request.CreatedAt,
	)
	return err
}

func (r *ReadListRequestRepositoryImpl) Update(ctx context.Context, request *model.ReadListRequest) error {
	query := `
		UPDATE ` + database.TableReadListRequest + ` SET
			name = $1, readlist_id = $2, match_count = $3, error_count = $4
		WHERE id = $5
	`
	_, err := r.db.ExecContext(ctx, query,
		request.Name, request.ReadListID, request.MatchCount, request.ErrorCount, request.ID,
	)
	return err
}

func (r *ReadListRequestRepositoryImpl) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM ` + database.TableReadListRequest + ` WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *ReadListRequestRepositoryImpl) FindByID(ctx context.Context, id string) (*model.ReadListRequest, error) {
	query := `
		SELECT id, name, readlist_id, match_count, error_count, created_at
		FROM ` + database.TableReadListRequest + ` WHERE id = $1
	`
	var request model.ReadListRequest
	err := r.db.GetContext(ctx, &request, query, id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &request, nil
}

func (r *ReadListRequestRepositoryImpl) FindAll(ctx context.Context, page, size int) ([]*model.ReadListRequest, int64, error) {
	// Count
	countQuery := `SELECT COUNT(*) FROM ` + database.TableReadListRequest
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery); err != nil {
		return nil, 0, err
	}

	// Find
	query := `
		SELECT id, name, readlist_id, match_count, error_count, created_at
		FROM ` + database.TableReadListRequest + `
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`
	var requests []*model.ReadListRequest
	err := r.db.SelectContext(ctx, &requests, query, size, (page-1)*size)
	return requests, total, err
}

func (r *ReadListRequestRepositoryImpl) FindByReadListID(ctx context.Context, readListID string) ([]*model.ReadListRequest, error) {
	query := `
		SELECT id, name, readlist_id, match_count, error_count, created_at
		FROM ` + database.TableReadListRequest + ` WHERE readlist_id = $1
	`
	var requests []*model.ReadListRequest
	err := r.db.SelectContext(ctx, &requests, query, readListID)
	return requests, err
}

func (r *ReadListRequestRepositoryImpl) DeleteByReadListID(ctx context.Context, readListID string) error {
	query := `DELETE FROM ` + database.TableReadListRequest + ` WHERE readlist_id = $1`
	_, err := r.db.ExecContext(ctx, query, readListID)
	return err
}

func (r *ReadListRequestRepositoryImpl) MatchBookRequests(ctx context.Context, requests []model.ReadListRequestBook) ([]model.ReadListRequestBookMatches, error) {
	results := newReadListRequestMatchResults(requests)
	if len(requests) == 0 {
		return results, nil
	}

	values, args := buildReadListRequestMatchValues(requests)
	if len(values) == 0 {
		return results, nil
	}

	query := fmt.Sprintf(`
		WITH request(idx, series, number) AS (VALUES %s)
		SELECT
			request.idx,
			sm.series_id,
			COALESCE(sm.title, '') AS series_title,
			b.id,
			COALESCE(bm.number, '') AS book_number,
			COALESCE(bm.title, b.name, '') AS book_title,
			bma.release_date
		FROM request
		INNER JOIN %s sm ON lower(COALESCE(sm.title, '')) = lower(request.series)
		LEFT JOIN %s bma ON sm.series_id = bma.series_id
		INNER JOIN %s b ON sm.series_id = b.series_id
		INNER JOIN %s bm ON b.id = bm.book_id
			AND lower(ltrim(COALESCE(bm.number, ''), '0')) = lower(ltrim(request.number, '0'))
		ORDER BY request.idx, sm.title, bm.number_sort NULLS LAST, bm.number, bm.title, b.id
	`, strings.Join(values, ", "), database.TableSeriesMetadata, database.TableBookMetadataAggregation, database.TableBook, database.TableBookMetadata)

	rows, err := r.db.QueryxContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanReadListRequestMatches(rows, results)
}

func newReadListRequestMatchResults(requests []model.ReadListRequestBook) []model.ReadListRequestBookMatches {
	results := make([]model.ReadListRequestBookMatches, len(requests))
	for i, request := range requests {
		results[i] = model.ReadListRequestBookMatches{
			Request: request,
			Matches: []model.ReadListRequestBookMatch{},
		}
	}
	return results
}

func buildReadListRequestMatchValues(requests []model.ReadListRequestBook) ([]string, []any) {
	var values []string
	var args []any
	for i, request := range requests {
		for _, series := range request.Series {
			series = strings.TrimSpace(series)
			if series == "" {
				continue
			}
			args = append(args, i, series, request.Number)
			n := len(args)
			values = append(values, fmt.Sprintf("($%d::int, $%d::text, $%d::text)", n-2, n-1, n))
		}
	}
	return values, args
}

type readListRequestMatchRow struct {
	idx         int
	seriesID    string
	seriesTitle string
	bookID      string
	bookNumber  string
	bookTitle   string
	releaseDate sql.NullTime
}

func scanReadListRequestMatches(rows *sqlx.Rows, results []model.ReadListRequestBookMatches) ([]model.ReadListRequestBookMatches, error) {
	matchIndexes := make([]map[string]int, len(results))
	matchedBooks := make([]map[string]map[string]struct{}, len(results))
	for rows.Next() {
		row, err := scanReadListRequestMatchRow(rows)
		if err != nil {
			return nil, err
		}
		if row.idx < 0 || row.idx >= len(results) {
			continue
		}

		matchIndex := ensureReadListRequestSeriesMatch(results, matchIndexes, row)
		if markReadListRequestBookMatched(matchedBooks, row) {
			continue
		}
		results[row.idx].Matches[matchIndex].Books = append(results[row.idx].Matches[matchIndex].Books, model.ReadListRequestBookMatchBook{
			ID:     row.bookID,
			Number: row.bookNumber,
			Title:  row.bookTitle,
		})
	}

	return results, rows.Err()
}

func scanReadListRequestMatchRow(rows *sqlx.Rows) (readListRequestMatchRow, error) {
	var row readListRequestMatchRow
	err := rows.Scan(
		&row.idx,
		&row.seriesID,
		&row.seriesTitle,
		&row.bookID,
		&row.bookNumber,
		&row.bookTitle,
		&row.releaseDate,
	)
	return row, err
}

func ensureReadListRequestSeriesMatch(results []model.ReadListRequestBookMatches, matchIndexes []map[string]int, row readListRequestMatchRow) int {
	if matchIndexes[row.idx] == nil {
		matchIndexes[row.idx] = make(map[string]int)
	}
	if matchIndex, ok := matchIndexes[row.idx][row.seriesID]; ok {
		return matchIndex
	}

	results[row.idx].Matches = append(results[row.idx].Matches, model.ReadListRequestBookMatch{
		Series: model.ReadListRequestBookMatchSeries{
			ID:          row.seriesID,
			Title:       row.seriesTitle,
			ReleaseDate: nullableTimePtr(row.releaseDate),
		},
		Books: []model.ReadListRequestBookMatchBook{},
	})
	matchIndex := len(results[row.idx].Matches) - 1
	matchIndexes[row.idx][row.seriesID] = matchIndex
	return matchIndex
}

func nullableTimePtr(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	t := value.Time
	return &t
}

func markReadListRequestBookMatched(matchedBooks []map[string]map[string]struct{}, row readListRequestMatchRow) bool {
	if matchedBooks[row.idx] == nil {
		matchedBooks[row.idx] = make(map[string]map[string]struct{})
	}
	if matchedBooks[row.idx][row.seriesID] == nil {
		matchedBooks[row.idx][row.seriesID] = make(map[string]struct{})
	}
	if _, ok := matchedBooks[row.idx][row.seriesID][row.bookID]; ok {
		return true
	}
	matchedBooks[row.idx][row.seriesID][row.bookID] = struct{}{}
	return false
}
