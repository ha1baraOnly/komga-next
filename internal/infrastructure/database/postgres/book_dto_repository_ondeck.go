package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

var _ repository.BookOnDeckVisibilityRepository = (*BookDtoRepository)(nil)

// FindAllOnDeck 查找待阅读书籍
// 逻辑：
// 1. 正在阅读的书籍 (In Progress)
// 2. 下一本要读的书籍 (Next in Series)
//   - 系列中已有已读记录
//   - 用户未读
//   - 按系列最后阅读时间排序
func (r *BookDtoRepository) FindAllOnDeck(ctx context.Context, userID string, filterOnLibraryIDs []string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	searchCtx := model.SearchContext{UserID: userID}
	// The raw API historically treats both nil and empty filters as unrestricted.
	if len(filterOnLibraryIDs) > 0 {
		searchCtx.LibraryIDs = filterOnLibraryIDs
	}
	return r.FindAllOnDeckVisible(ctx, searchCtx, pageable)
}

// FindAllOnDeckVisible applies the user's full scope before counting and pagination.
func (r *BookDtoRepository) FindAllOnDeckVisible(ctx context.Context, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	finalSQL, args := buildOnDeckQuery(searchCtx)

	// 执行 Count
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM (%s) as total", finalSQL)
	countSQL = r.db.Rebind(countSQL)

	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, args...); err != nil {
		return nil, fmt.Errorf("count on deck books: %w", err)
	}

	// 分页
	limit := 20
	offset := 0
	if pageable.Size > 0 {
		limit = pageable.Size
		offset = pageable.Page * pageable.Size
	}

	// 执行分页查询获取 ID
	finalPageSQL := fmt.Sprintf("%s LIMIT ? OFFSET ?", finalSQL)
	args = append(args, limit, offset)

	type onDeckRow struct {
		BookID       string `db:"book_id"`
		LastReadDate []byte `db:"last_read_date"` // PostgreSQL timestamp
	}

	var items []onDeckRow
	finalPageSQL = r.db.Rebind(finalPageSQL)
	if err := r.db.SelectContext(ctx, &items, finalPageSQL, args...); err != nil {
		return nil, fmt.Errorf("query on deck books: %w", err)
	}

	if len(items) == 0 {
		page := model.NewPage([]repository.BookDTO{}, total, pageable)
		return &page, nil
	}

	// 获取 IDs
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.BookID
	}

	// 构建 WHERE id IN (...) 查询
	whereClause := "b.id IN (?" + strings.Repeat(", ?", len(ids)-1) + ")"

	// 将 []string 转换为 []interface{}
	idIfaces := make([]interface{}, len(ids))
	for i, id := range ids {
		idIfaces[i] = id
	}
	baseQuery, baseArgs := r.buildBaseQuery(searchCtx.UserID)
	whereClauses, whereArgs := appendVisibilityFilter([]string{whereClause, "b.deleted_date IS NULL"}, idIfaces, "b.library_id", "sm", searchCtx)
	querySQL := r.db.Rebind(baseQuery + " WHERE " + strings.Join(whereClauses, " AND "))
	finalArgs := append(baseArgs, whereArgs...)

	// 执行查询
	var rows []bookDtoRow
	if err := r.db.SelectContext(ctx, &rows, querySQL, finalArgs...); err != nil {
		return nil, fmt.Errorf("query book details: %w", err)
	}

	dtos, err := r.rowsToDTOs(ctx, rows, searchCtx.UserID)
	if err != nil {
		return nil, err
	}

	// 内存中重排序以匹配 IDs 顺序
	dtoMap := make(map[string]repository.BookDTO, len(dtos))
	for _, dto := range dtos {
		dtoMap[dto.ID] = dto
	}

	sortedDtos := make([]repository.BookDTO, 0, len(ids))
	for _, id := range ids {
		if dto, ok := dtoMap[id]; ok {
			sortedDtos = append(sortedDtos, dto)
		}
	}

	page := model.NewPage(sortedDtos, total, pageable)
	return &page, nil
}

func buildOnDeckQuery(searchCtx model.SearchContext) (string, []interface{}) {
	inProgressWhere, inProgressArgs := appendVisibilityFilter(
		[]string{"rp.user_id = ?", "rp.completed = false", "b.deleted_date IS NULL"},
		[]interface{}{searchCtx.UserID}, "b.library_id", "sm", searchCtx,
	)
	inProgressSQL := fmt.Sprintf(`
		SELECT b.id as book_id, rp.updated_at as last_read_date
		FROM book b
		INNER JOIN read_progress rp ON b.id = rp.book_id
		LEFT JOIN series_metadata sm ON sm.series_id = b.series_id
		WHERE %s`, strings.Join(inProgressWhere, " AND "))

	historyWhere, historyArgs := appendVisibilityFilter(
		[]string{"rp2.user_id = ?"}, []interface{}{searchCtx.UserID}, "b2.library_id", "sm2", searchCtx,
	)
	nextWhere, nextArgs := appendVisibilityFilter(
		[]string{"b.deleted_date IS NULL", "(rp.book_id IS NULL OR rp.completed = false)"},
		nil, "b.library_id", "sm", searchCtx,
	)
	nextBooksSQL := fmt.Sprintf(`
		SELECT DISTINCT ON (b.series_id) b.id as book_id, rs.last_read_date
		FROM book b
		LEFT JOIN book_metadata bm ON b.id = bm.book_id
		LEFT JOIN series_metadata sm ON sm.series_id = b.series_id
		INNER JOIN (
			SELECT b2.series_id, MAX(rp2.updated_at) as last_read_date
			FROM book b2
			INNER JOIN read_progress rp2 ON b2.id = rp2.book_id
			LEFT JOIN series_metadata sm2 ON sm2.series_id = b2.series_id
			WHERE %s
			GROUP BY b2.series_id
		) rs ON b.series_id = rs.series_id
		LEFT JOIN read_progress rp ON b.id = rp.book_id AND rp.user_id = ?
		WHERE %s
		ORDER BY b.series_id, COALESCE(bm.number_sort, b.number) ASC
	`, strings.Join(historyWhere, " AND "), strings.Join(nextWhere, " AND "))

	query := fmt.Sprintf(`
		WITH on_deck AS (
			(%s)
			UNION
			(%s)
		)
		SELECT book_id, MAX(last_read_date) as last_read_date
		FROM on_deck
		GROUP BY book_id
		ORDER BY last_read_date DESC
	`, inProgressSQL, nextBooksSQL)

	// Match placeholder order across the history subquery, progress join, and outer filters.
	args := append(inProgressArgs, historyArgs...)
	args = append(args, searchCtx.UserID)
	args = append(args, nextArgs...)
	return query, args
}
