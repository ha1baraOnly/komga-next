package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// BookDtoRepository PostgreSQL 书籍 DTO 仓库实现
type BookDtoRepository struct {
	db *database.DB
}

var _ repository.BookVisibilityRepository = (*BookDtoRepository)(nil)

// NewBookDtoRepository 创建书籍 DTO 仓库
func NewBookDtoRepository(db *database.DB) repository.BookDtoRepository {
	return &BookDtoRepository{db: db}
}

// bookDtoRow 原始查询行
type bookDtoRow struct {
	// Book 字段
	ID               string  `db:"id"`
	SeriesID         string  `db:"series_id"`
	LibraryID        string  `db:"library_id"`
	Name             string  `db:"name"`
	URL              string  `db:"url"`
	Number           float64 `db:"number"`
	FileSize         int64   `db:"file_size"`
	OneShot          bool    `db:"one_shot"`
	DeletedDate      *string `db:"deleted_date"`
	FileHash         string  `db:"file_hash"`
	FileLastModified *string `db:"file_last_modified"`
	BookCreatedAt    string  `db:"book_created_at"`
	BookUpdatedAt    string  `db:"book_updated_at"`

	// Series 字段
	SeriesTitle string `db:"series_title"`

	// BookMetadata 字段
	Title       string  `db:"title"`
	NumberSort  float64 `db:"number_sort"`
	Summary     *string `db:"summary"`
	ReleaseDate *string `db:"release_date"`
	ISBN        *string `db:"isbn"`

	// Media 字段
	MediaStatus          *string `db:"media_status"`
	MediaType            *string `db:"media_type"`
	PageCount            *int    `db:"page_count"`
	MediaComment         *string `db:"media_comment"`
	EpubDivinaCompatible bool    `db:"epub_divina_compatible"`
	EpubIsKepub          bool    `db:"epub_is_kepub"`

	// ReadProgress 字段
	ReadProgressPage       *int    `db:"rp_page"`
	ReadProgressCompleted  *bool   `db:"rp_completed"`
	ReadProgressReadDate   *string `db:"rp_read_date"`
	ReadProgressCreatedAt  *string `db:"rp_created_at"`
	ReadProgressUpdatedAt  *string `db:"rp_updated_at"`
	ReadProgressDeviceID   *string `db:"rp_device_id"`
	ReadProgressDeviceName *string `db:"rp_device_name"`
}

// FindByIDOrNull 根据 ID 查找书籍 DTO
func (r *BookDtoRepository) FindByIDOrNull(ctx context.Context, bookID, userID string) (*repository.BookDTO, error) {
	query, args := r.buildBaseQuery(userID)
	query += " WHERE b.id = ?"
	args = append(args, bookID)

	query = r.db.Rebind(query)
	var row bookDtoRow
	if err := r.db.GetContext(ctx, &row, query, args...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return r.rowToDTO(&row, userID)
}

func (r *BookDtoRepository) FindVisibleByIDOrNull(ctx context.Context, bookID string, searchCtx model.SearchContext) (*repository.BookDTO, error) {
	query, args := r.buildBaseQuery(searchCtx.UserID)
	whereClauses, whereArgs := appendVisibilityFilter([]string{"b.id = ?"}, []interface{}{bookID}, "b.library_id", "sm", searchCtx)
	query += " WHERE " + strings.Join(whereClauses, " AND ")
	args = append(args, whereArgs...)

	var row bookDtoRow
	if err := r.db.GetContext(ctx, &row, r.db.Rebind(query), args...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find visible book: %w", err)
	}
	return r.rowToDTO(&row, searchCtx.UserID)
}

// FindAll 查找所有书籍 DTO
func (r *BookDtoRepository) FindAll(ctx context.Context, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	return r.FindAllWithSearch(ctx, model.BookSearch{}, model.EmptySearchContext(), pageable)
}

// FindAllWithContext 带搜索上下文的书籍查询
func (r *BookDtoRepository) FindAllWithContext(ctx context.Context, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	return r.FindAllWithSearch(ctx, model.BookSearch{}, searchCtx, pageable)
}

// FindAllWithSearch 完整搜索查询
func (r *BookDtoRepository) FindAllWithSearch(ctx context.Context, search model.BookSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	if search.BookCondition != nil {
		return r.findAllWithBookCondition(ctx, search, searchCtx, pageable)
	}

	fullTextSearch := strings.TrimSpace(search.FullTextSearch)

	// 构建计数查询
	countQuery := `SELECT COUNT(*) FROM book b`
	countQuery += ` LEFT JOIN book_metadata bm ON bm.book_id = b.id`
	countQuery += ` LEFT JOIN media m ON m.book_id = b.id`
	countQuery += ` LEFT JOIN series_metadata sm ON sm.series_id = b.series_id`
	if fullTextSearch != "" {
		countQuery += bookSearchDocumentJoin
	}

	// 如果有 userID，需要 JOIN read_progress 表（用于 readStatus 过滤）
	var countArgs []interface{}
	if searchCtx.UserID != "" {
		countQuery += ` LEFT JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = ?`
		countArgs = append(countArgs, searchCtx.UserID)
	}

	whereClauses, whereArgs := r.buildSearchWhere(search, searchCtx)
	countArgs = append(countArgs, whereArgs...)

	if len(whereClauses) > 0 {
		countQuery += " WHERE " + strings.Join(whereClauses, " AND ")
	}

	var totalElements int64
	countQuery = r.db.Rebind(countQuery)
	if err := r.db.GetContext(ctx, &totalElements, countQuery, countArgs...); err != nil {
		return nil, err
	}

	// 构建数据查询
	query, args := r.buildBaseQuery(searchCtx.UserID)
	if fullTextSearch != "" {
		query += bookSearchDocumentJoin
	}

	// 应用过滤条件
	if len(whereClauses) > 0 {
		query += " WHERE " + strings.Join(whereClauses, " AND ")
		args = append(args, whereArgs...)
	}

	// 应用排序（支持 relevance/readList.number）
	orderBySQL, orderByArgs := r.buildOrderByWithContext(pageable.Sort, fullTextSearch, nil)
	query += orderBySQL
	args = append(args, orderByArgs...)

	// 分页
	if pageable.Size > 0 {
		offset := pageable.Page * pageable.Size
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", pageable.Size, offset)
	}

	query = r.db.Rebind(query)
	var rows []bookDtoRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	dtos, err := r.rowsToDTOs(ctx, rows, searchCtx.UserID)
	if err != nil {
		return nil, err
	}

	page := model.NewPage(dtos, totalElements, pageable)
	return &page, nil
}

func (r *BookDtoRepository) findAllWithBookCondition(
	ctx context.Context,
	search model.BookSearch,
	searchCtx model.SearchContext,
	pageable model.Pageable,
) (*model.Page[repository.BookDTO], error) {
	fullTextSearch := strings.TrimSpace(search.FullTextSearch)

	condResult := NewBookQueryBuilder(searchCtx.UserID).Build(search.BookCondition)
	whereClauses, whereArgs := r.buildBookConditionWhereClauses(searchCtx, fullTextSearch, condResult)
	extraJoins := collapseMultiValueSearchJoins(r.filterBookConditionJoins(condResult.Joins, searchCtx.UserID))
	extraJoinSQL, extraJoinArgs := flattenJoinClauses(extraJoins)

	totalElements, err := r.countBooksWithCondition(
		ctx,
		searchCtx.UserID,
		fullTextSearch != "",
		whereClauses,
		whereArgs,
		extraJoinSQL,
		extraJoinArgs,
	)
	if err != nil {
		return nil, err
	}

	rows, err := r.selectBooksWithCondition(
		ctx,
		searchCtx.UserID,
		fullTextSearch,
		whereClauses,
		whereArgs,
		extraJoins,
		extraJoinSQL,
		extraJoinArgs,
		pageable,
	)
	if err != nil {
		return nil, err
	}

	dtos, err := r.rowsToDTOs(ctx, rows, searchCtx.UserID)
	if err != nil {
		return nil, err
	}

	page := model.NewPage(dtos, totalElements, pageable)
	return &page, nil
}

func (r *BookDtoRepository) buildBookConditionWhereClauses(
	searchCtx model.SearchContext,
	fullTextSearch string,
	condResult QueryResult,
) ([]string, []interface{}) {
	whereClauses, whereArgs := r.buildSearchWhere(model.BookSearch{FullTextSearch: fullTextSearch}, searchCtx)
	if condResult.WhereClause != "" {
		whereClauses = append(whereClauses, condResult.WhereClause)
		whereArgs = append(whereArgs, condResult.Args...)
	}
	return whereClauses, whereArgs
}

func (r *BookDtoRepository) countBooksWithCondition(
	ctx context.Context,
	userID string,
	hasFullText bool,
	whereClauses []string,
	whereArgs []interface{},
	extraJoinSQL string,
	extraJoinArgs []interface{},
) (int64, error) {
	countQuery := `SELECT COUNT(*) FROM book b`
	countQuery += ` LEFT JOIN book_metadata bm ON bm.book_id = b.id`
	countQuery += ` LEFT JOIN media m ON m.book_id = b.id`
	countQuery += ` LEFT JOIN series_metadata sm ON sm.series_id = b.series_id`
	if hasFullText {
		countQuery += bookSearchDocumentJoin
	}

	countArgs := make([]interface{}, 0, len(whereArgs)+len(extraJoinArgs)+1)
	if userID != "" {
		countQuery += ` LEFT JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = ?`
		countArgs = append(countArgs, userID)
	}
	if extraJoinSQL != "" {
		countQuery += " " + extraJoinSQL
		countArgs = append(countArgs, extraJoinArgs...)
	}
	if len(whereClauses) > 0 {
		countQuery += " WHERE " + strings.Join(whereClauses, " AND ")
		countArgs = append(countArgs, whereArgs...)
	}

	var totalElements int64
	countQuery = r.db.Rebind(countQuery)
	if err := r.db.GetContext(ctx, &totalElements, countQuery, countArgs...); err != nil {
		return 0, err
	}
	return totalElements, nil
}

func (r *BookDtoRepository) selectBooksWithCondition(
	ctx context.Context,
	userID string,
	fullTextSearch string,
	whereClauses []string,
	whereArgs []interface{},
	extraJoins []JoinClause,
	extraJoinSQL string,
	extraJoinArgs []interface{},
	pageable model.Pageable,
) ([]bookDtoRow, error) {
	query, queryArgs := r.buildBaseQuery(userID)
	if fullTextSearch != "" {
		query += bookSearchDocumentJoin
	}
	if extraJoinSQL != "" {
		query += " " + extraJoinSQL
		queryArgs = append(queryArgs, extraJoinArgs...)
	}
	if len(whereClauses) > 0 {
		query += " WHERE " + strings.Join(whereClauses, " AND ")
		queryArgs = append(queryArgs, whereArgs...)
	}

	orderBySQL, orderByArgs := r.buildOrderByWithContext(pageable.Sort, fullTextSearch, extraJoins)
	query += orderBySQL
	queryArgs = append(queryArgs, orderByArgs...)
	if pageable.Size > 0 {
		offset := pageable.Page * pageable.Size
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", pageable.Size, offset)
	}

	query = r.db.Rebind(query)
	var rows []bookDtoRow
	if err := r.db.SelectContext(ctx, &rows, query, queryArgs...); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *BookDtoRepository) filterBookConditionJoins(joins []JoinClause, userID string) []JoinClause {
	filtered := make([]JoinClause, 0, len(joins))
	for _, join := range joins {
		switch join.Alias {
		case "bm", "m", "sm":
			continue
		case "rp":
			if userID != "" {
				continue
			}
		}
		filtered = append(filtered, join)
	}
	return filtered
}

// FindBySeriesID 根据系列 ID 查找书籍
func (r *BookDtoRepository) FindBySeriesID(ctx context.Context, seriesID, userID string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	// 计数
	var totalElements int64
	countQuery := "SELECT COUNT(*) FROM book WHERE series_id = ?"
	countQuery = r.db.Rebind(countQuery)
	if err := r.db.GetContext(ctx, &totalElements, countQuery, seriesID); err != nil {
		return nil, err
	}

	// 查询
	query, args := r.buildBaseQuery(userID)
	query += " WHERE b.series_id = ?"
	args = append(args, seriesID)
	query += r.buildOrderBy(pageable.Sort)

	if pageable.Size > 0 {
		offset := pageable.Page * pageable.Size
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", pageable.Size, offset)
	}

	query = r.db.Rebind(query)
	var rows []bookDtoRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	dtos, err := r.rowsToDTOs(ctx, rows, userID)
	if err != nil {
		return nil, err
	}

	page := model.NewPage(dtos, totalElements, pageable)
	return &page, nil
}

// FindByReadListID 根据阅读列表 ID 查找书籍
func (r *BookDtoRepository) FindByReadListID(ctx context.Context, readListID, userID string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	// 计数
	var totalElements int64
	countQuery := "SELECT COUNT(*) FROM " + database.TableReadListBook + " WHERE " + database.ColReadListBookReadListID + " = ?"
	countQuery = r.db.Rebind(countQuery)
	if err := r.db.GetContext(ctx, &totalElements, countQuery, readListID); err != nil {
		return nil, err
	}

	// 查询
	query, args := r.buildBaseQuery(userID)
	query += " JOIN " + database.TableReadListBook + " rlb ON rlb.book_id = b.id"
	query += " WHERE rlb." + database.ColReadListBookReadListID + " = ?"
	args = append(args, readListID)
	query += " ORDER BY rlb.number ASC"

	if pageable.Size > 0 {
		offset := pageable.Page * pageable.Size
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", pageable.Size, offset)
	}

	query = r.db.Rebind(query)
	var rows []bookDtoRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	dtos, err := r.rowsToDTOs(ctx, rows, userID)
	if err != nil {
		return nil, err
	}

	page := model.NewPage(dtos, totalElements, pageable)
	return &page, nil
}

// FindAllDuplicates 查找重复的书籍（基于文件哈希）
func (r *BookDtoRepository) FindAllDuplicates(ctx context.Context, userID string, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	// 子查询：找出出现超过1次的 file_hash
	duplicateHashSubquery := `
		SELECT file_hash
		FROM book
		WHERE file_hash IS NOT NULL AND file_hash != ''
		GROUP BY file_hash
		HAVING COUNT(*) > 1
	`

	// 计数查询
	countQuery := `SELECT COUNT(*) FROM book WHERE file_hash IN (` + duplicateHashSubquery + `)`
	countQuery = r.db.Rebind(countQuery)

	var totalElements int64
	if err := r.db.GetContext(ctx, &totalElements, countQuery); err != nil {
		return nil, err
	}

	// 数据查询
	query, args := r.buildBaseQuery(userID)
	query += ` WHERE b.file_hash IN (` + duplicateHashSubquery + `)`

	// 默认按 file_hash 排序，便于查看重复项分组
	if len(pageable.Sort) == 0 {
		query += " ORDER BY b.file_hash ASC, bm.number_sort ASC"
	} else {
		query += r.buildOrderBy(pageable.Sort)
	}

	// 分页
	if pageable.Size > 0 {
		offset := pageable.Page * pageable.Size
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", pageable.Size, offset)
	}

	query = r.db.Rebind(query)
	var rows []bookDtoRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	dtos, err := r.rowsToDTOs(ctx, rows, userID)
	if err != nil {
		return nil, err
	}

	page := model.NewPage(dtos, totalElements, pageable)
	return &page, nil
}

// FindPreviousInSeriesOrNull 查找系列中的上一本书籍
func (r *BookDtoRepository) FindPreviousInSeriesOrNull(ctx context.Context, bookID, userID string) (*repository.BookDTO, error) {
	return r.findSiblingSeries(ctx, bookID, userID, false)
}

// FindNextInSeriesOrNull 查找系列中的下一本书籍
func (r *BookDtoRepository) FindNextInSeriesOrNull(ctx context.Context, bookID, userID string) (*repository.BookDTO, error) {
	return r.findSiblingSeries(ctx, bookID, userID, true)
}

const (
	// randomNextPoolPreferred is the only cycle pool used for mode=random.
	// Authenticated-only; there is no anonymous RANDOM() path.
	randomNextPoolPreferred = "preferred"
)

type randomCycleState struct {
	UserID    string `db:"user_id"`
	LibraryID string `db:"library_id"`
	Pool      string `db:"pool"`
	Seed      int64  `db:"seed"`
	Cursor    int64  `db:"cursor"`
}

// findSiblingSeries 查找系列中的相邻书籍
func (r *BookDtoRepository) findSiblingSeries(ctx context.Context, bookID, userID string, next bool) (*repository.BookDTO, error) {
	// 步骤1：获取当前书籍的信息
	currentBookDTO, err := r.FindByIDOrNull(ctx, bookID, userID)
	if err != nil {
		return nil, err
	}
	if currentBookDTO == nil {
		return nil, nil
	}

	// 步骤2：查找同系列中的相邻书籍
	query, args := r.buildBaseQuery(userID)
	query += " WHERE b.series_id = ?"
	args = append(args, currentBookDTO.SeriesID)

	if next {
		// 下一本
		query += " AND (COALESCE(bm.number_sort, 0) > ? OR (COALESCE(bm.number_sort, 0) = ? AND b.name > ?))"
		args = append(args, currentBookDTO.NumberSort, currentBookDTO.NumberSort, currentBookDTO.Name)
		query += " ORDER BY COALESCE(bm.number_sort, 0) ASC, b.name ASC"
	} else {
		// 上一本
		query += " AND (COALESCE(bm.number_sort, 0) < ? OR (COALESCE(bm.number_sort, 0) = ? AND b.name < ?))"
		args = append(args, currentBookDTO.NumberSort, currentBookDTO.NumberSort, currentBookDTO.Name)
		query += " ORDER BY COALESCE(bm.number_sort, 0) DESC, b.name DESC"
	}

	query += " LIMIT 1"
	query = r.db.Rebind(query)

	var row bookDtoRow
	if err := r.db.GetContext(ctx, &row, query, args...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return r.rowToDTO(&row, userID)
}

// ===== 辅助方法 =====

// buildBaseQuery 构建基础查询
func (r *BookDtoRepository) buildBaseQuery(userID string) (string, []interface{}) {
	selectClause := `
		SELECT
			b.id, b.series_id, b.library_id, b.name, b.url, b.number, b.file_size, b.file_hash, b.one_shot,
			b.deleted_date, b.file_last_modified, b.created_at as book_created_at, b.updated_at as book_updated_at,
			COALESCE(sm.title, s.name, '') as series_title,
			COALESCE(bm.title, b.name) as title,
			COALESCE(bm.number_sort, b.number) as number_sort,
			bm.summary, bm.release_date, bm.isbn,
			m.status as media_status, m.media_type, m.page_count, m.comment as media_comment,
			COALESCE(m.epub_divina_compatible, false) as epub_divina_compatible,
			COALESCE(m.epub_is_kepub, false) as epub_is_kepub`

	args := []interface{}{}

	if userID != "" {
		selectClause += `,
			rp.page as rp_page, rp.completed as rp_completed, rp.read_date as rp_read_date,
			rp.created_at as rp_created_at, rp.updated_at as rp_updated_at,
			rp.device_id as rp_device_id, rp.device_name as rp_device_name`
	} else {
		selectClause += `,
			NULL as rp_page, NULL as rp_completed, NULL as rp_read_date,
			NULL as rp_created_at, NULL as rp_updated_at, NULL as rp_device_id, NULL as rp_device_name`
	}

	query := selectClause + `
		FROM book b
		LEFT JOIN series s ON s.id = b.series_id
		LEFT JOIN series_metadata sm ON sm.series_id = b.series_id
		LEFT JOIN book_metadata bm ON bm.book_id = b.id
		LEFT JOIN media m ON m.book_id = b.id`

	if userID != "" {
		query += " LEFT JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = ?"
		args = append(args, userID)
	}

	return query, args
}

// buildSearchWhere 构建搜索条件
func (r *BookDtoRepository) buildSearchWhere(search model.BookSearch, searchCtx model.SearchContext) ([]string, []interface{}) {
	whereClauses := make([]string, 0)
	args := make([]interface{}, 0)

	whereClauses, args = appendVisibilityFilter(whereClauses, args, "b.library_id", "sm", searchCtx)

	if fullTextSearch := strings.TrimSpace(search.FullTextSearch); fullTextSearch != "" {
		whereClauses = append(whereClauses, "bsd.document @@ websearch_to_tsquery('simple', ?)")
		args = append(args, fullTextSearch)
	}

	if search.Condition != nil {
		condClauses, condArgs := r.buildConditionWhere(search.Condition, searchCtx.UserID)
		whereClauses = append(whereClauses, condClauses...)
		args = append(args, condArgs...)
	}

	return whereClauses, args
}

// buildConditionWhere 构建条件查询
func (r *BookDtoRepository) buildConditionWhere(searchQuery *model.SearchQuery, userID string) ([]string, []interface{}) {
	var whereClauses []string
	var args []interface{}

	if searchQuery == nil {
		return whereClauses, args
	}

	// AllOf 条件 (AND)
	for _, cond := range searchQuery.AllOf {
		clause, condArgs := r.conditionToSQL(cond, userID)
		if clause != "" {
			whereClauses = append(whereClauses, clause)
			args = append(args, condArgs...)
		}
	}

	// AnyOf 条件 (OR)
	if len(searchQuery.AnyOf) > 0 {
		var orClauses []string
		for _, cond := range searchQuery.AnyOf {
			clause, condArgs := r.conditionToSQL(cond, userID)
			if clause != "" {
				orClauses = append(orClauses, clause)
				args = append(args, condArgs...)
			}
		}
		if len(orClauses) > 0 {
			whereClauses = append(whereClauses, "("+strings.Join(orClauses, " OR ")+")")
		}
	}

	return whereClauses, args
}

// conditionToSQL 将搜索条件转换为 SQL
func (r *BookDtoRepository) conditionToSQL(cond model.SearchCondition, userID string) (string, []interface{}) {
	var args []interface{}

	switch cond.Type {
	case model.SearchConditionLibraryID:
		return r.buildSimpleCondition("b.library_id", cond)
	case model.SearchConditionSeriesID:
		return r.buildSimpleCondition("b.series_id", cond)
	case model.SearchConditionMediaStatus:
		return r.buildSimpleCondition("m.status", cond)
	case model.SearchConditionMediaProfile:
		return r.buildMediaProfileCondition(cond)
	case model.SearchConditionPoster:
		return r.buildPosterCondition(cond)
	case model.SearchConditionNumberSort:
		return r.buildNumberSortCondition(cond)
	case model.SearchConditionDeleted:
		if cond.Operator == model.SearchOperatorIs {
			val := fmt.Sprintf("%v", cond.Value)
			if val == "false" {
				return "b.deleted_date IS NULL", nil
			}
			return "b.deleted_date IS NOT NULL", nil
		}
	case model.SearchConditionTag:
		// Book 的 tag 需要查询两个来源：
		// 1. book_metadata.tags (bytea JSON 数组) - 直接设置在书籍上的标签
		// 2. book_metadata_aggregation_tag 表 - 从系列聚合的标签（通过 series_id 关联）
		return r.buildBookTagCondition(cond)
	case model.SearchConditionAuthor:
		return r.buildAuthorCondition(cond)
	case model.SearchConditionReadStatus:
		return r.buildReadStatusCondition(cond, userID)
	}

	return "", args
}

// buildSimpleCondition 构建简单条件
func (r *BookDtoRepository) buildSimpleCondition(field string, cond model.SearchCondition) (string, []interface{}) {
	var args []interface{}

	switch cond.Operator {
	case model.SearchOperatorIs:
		if len(cond.Values) > 0 {
			placeholders := make([]string, len(cond.Values))
			for i, v := range cond.Values {
				placeholders[i] = "?"
				args = append(args, v)
			}
			return field + " IN (" + strings.Join(placeholders, ",") + ")", args
		}
		return field + " = ?", []interface{}{cond.Value}
	case model.SearchOperatorIsNot:
		if len(cond.Values) > 0 {
			placeholders := make([]string, len(cond.Values))
			for i, v := range cond.Values {
				placeholders[i] = "?"
				args = append(args, v)
			}
			return field + " NOT IN (" + strings.Join(placeholders, ",") + ")", args
		}
		return field + " != ?", []interface{}{cond.Value}
	case model.SearchOperatorIsNull:
		return field + " IS NULL", nil
	case model.SearchOperatorIsNotNull:
		return field + " IS NOT NULL", nil
	}

	return "", args
}

// buildAuthorCondition 构建作者条件（针对 bytea 存储的 JSON 数据）
func (r *BookDtoRepository) buildAuthorCondition(cond model.SearchCondition) (string, []interface{}) {
	payload, err := json.Marshal([]map[string]string{{"name": fmt.Sprintf("%v", cond.Value)}})
	if err != nil {
		return "", nil
	}
	jsonVal := string(payload)

	switch cond.Operator {
	case model.SearchOperatorIs:
		// bytea 需要先转换为 text 再转为 jsonb
		return "(bm.authors IS NOT NULL AND convert_from(bm.authors, 'UTF8')::jsonb @> ?::jsonb)", []interface{}{jsonVal}
	case model.SearchOperatorIsNot:
		return "(bm.authors IS NULL OR NOT (convert_from(bm.authors, 'UTF8')::jsonb @> ?::jsonb))", []interface{}{jsonVal}
	}
	return "", nil
}

// buildBookTagCondition 构建 Book 标签条件
// 查询两个来源：
// 1. book_metadata.tags (bytea JSON 数组) - 直接设置在书籍上的标签
// 2. book_metadata_aggregation_tag 表 - 从系列聚合的标签（通过 series_id 关联）
func (r *BookDtoRepository) buildBookTagCondition(cond model.SearchCondition) (string, []interface{}) {
	tagValue := fmt.Sprintf("%v", cond.Value)

	switch cond.Operator {
	case model.SearchOperatorIs:
		// 匹配指定标签：在 book_metadata.tags JSON 数组中，或在 book_metadata_aggregation_tag 表中
		sql := `(
			(bm.tags IS NOT NULL AND length(bm.tags) > 2 AND jsonb_exists(convert_from(bm.tags, 'UTF8')::jsonb, ?))
			OR EXISTS (SELECT 1 FROM book_metadata_aggregation_tag bmat WHERE bmat.series_id = b.series_id AND bmat.tag = ?)
		)`
		return sql, []interface{}{tagValue, tagValue}

	case model.SearchOperatorIsNot:
		// 不匹配指定标签
		sql := `(
			(bm.tags IS NULL OR length(bm.tags) <= 2 OR NOT jsonb_exists(convert_from(bm.tags, 'UTF8')::jsonb, ?))
			AND NOT EXISTS (SELECT 1 FROM book_metadata_aggregation_tag bmat WHERE bmat.series_id = b.series_id AND bmat.tag = ?)
		)`
		return sql, []interface{}{tagValue, tagValue}

	case model.SearchOperatorIsNull:
		// 没有任何标签
		sql := `(
			(bm.tags IS NULL OR length(bm.tags) <= 2)
			AND NOT EXISTS (SELECT 1 FROM book_metadata_aggregation_tag bmat WHERE bmat.series_id = b.series_id)
		)`
		return sql, nil

	case model.SearchOperatorIsNotNull:
		// 有标签
		sql := `(
			(bm.tags IS NOT NULL AND length(bm.tags) > 2)
			OR EXISTS (SELECT 1 FROM book_metadata_aggregation_tag bmat WHERE bmat.series_id = b.series_id)
		)`
		return sql, nil
	}

	return "", nil
}

// buildReadStatusCondition 构建阅读状态条件
func (r *BookDtoRepository) buildReadStatusCondition(cond model.SearchCondition, userID string) (string, []interface{}) {
	// 如果没有 userID，无法查询阅读状态
	if userID == "" {
		return "", nil
	}

	status := fmt.Sprintf("%v", cond.Value)
	isNegated := cond.Operator == model.SearchOperatorIsNot

	var sql string
	switch status {
	case "UNREAD":
		sql = "(rp.book_id IS NULL OR (rp.completed = false AND (rp.page IS NULL OR rp.page = 0)))"
	case "IN_PROGRESS":
		sql = "(rp.book_id IS NOT NULL AND rp.completed = false AND rp.page > 0)"
	case "READ":
		sql = "(rp.book_id IS NOT NULL AND rp.completed = true)"
	default:
		return "", nil
	}

	if isNegated {
		sql = "NOT " + sql
	}
	return sql, nil
}

// buildMediaProfileCondition 构建媒体格式条件
func (r *BookDtoRepository) buildMediaProfileCondition(cond model.SearchCondition) (string, []interface{}) {
	profileStr := fmt.Sprintf("%v", cond.Value)
	profile := model.MediaProfile(profileStr)
	mediaTypes := model.GetMediaTypesForProfile(profile)

	if len(mediaTypes) == 0 {
		return "", nil
	}

	placeholders := make([]string, len(mediaTypes))
	args := make([]interface{}, len(mediaTypes))
	for i, mt := range mediaTypes {
		placeholders[i] = "?"
		args[i] = mt
	}

	if cond.Operator == model.SearchOperatorIs {
		return "m.media_type IN (" + strings.Join(placeholders, ",") + ")", args
	}
	return "m.media_type NOT IN (" + strings.Join(placeholders, ",") + ")", args
}

// buildPosterCondition 构建封面条件（兼容 SearchQuery 旧路径）
func (r *BookDtoRepository) buildPosterCondition(cond model.SearchCondition) (string, []interface{}) {
	poster, ok := decodePosterMatch(cond.Value)
	if !ok {
		return "", nil
	}
	if !poster.HasType() && !poster.HasSelected() {
		return "", nil
	}

	var conditions []string
	var args []interface{}

	if poster.HasType() {
		conditions = append(conditions, "tb.type = ?")
		args = append(args, string(*poster.Type))
	}
	if poster.HasSelected() {
		if *poster.Selected {
			conditions = append(conditions, "tb.selected = true")
		} else {
			conditions = append(conditions, "tb.selected = false")
		}
	}

	innerWhere := "tb.book_id = b.id"
	if len(conditions) > 0 {
		innerWhere += " AND " + strings.Join(conditions, " AND ")
	}

	sql := fmt.Sprintf("EXISTS (SELECT 1 FROM thumbnail_book tb WHERE %s)", innerWhere)
	if cond.Operator == model.SearchOperatorIsNot {
		sql = "NOT " + sql
	}
	return sql, args
}

func decodePosterMatch(value interface{}) (model.PosterMatch, bool) {
	switch v := value.(type) {
	case model.PosterMatch:
		return v, true
	case *model.PosterMatch:
		if v == nil {
			return model.PosterMatch{}, false
		}
		return *v, true
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return model.PosterMatch{}, false
	}
	var poster model.PosterMatch
	if err := json.Unmarshal(raw, &poster); err != nil {
		return model.PosterMatch{}, false
	}
	return poster, true
}

// buildNumberSortCondition 构建 numberSort 条件（兼容 SearchQuery 旧路径）
func (r *BookDtoRepository) buildNumberSortCondition(cond model.SearchCondition) (string, []interface{}) {
	switch cond.Operator {
	case model.SearchOperatorIs:
		return "bm.number_sort = ?", []interface{}{cond.Value}
	case model.SearchOperatorIsNot:
		return "bm.number_sort != ?", []interface{}{cond.Value}
	case model.SearchOperatorGreaterThan:
		return "bm.number_sort > ?", []interface{}{cond.Value}
	case model.SearchOperatorLessThan:
		return "bm.number_sort < ?", []interface{}{cond.Value}
	default:
		return "", nil
	}
}

// buildOrderBy 构建排序 (使用 SortBuilder)
func (r *BookDtoRepository) buildOrderBy(sorts []model.Sort) string {
	builder := NewSortBuilder()
	return builder.BuildBookOrderBy(sorts, false)
}

func (r *BookDtoRepository) buildOrderByWithContext(
	sorts []model.Sort,
	fullTextSearch string,
	joins []JoinClause,
) (string, []interface{}) {
	fullTextSearch = strings.TrimSpace(fullTextSearch)
	if len(sorts) == 0 {
		if fullTextSearch == "" {
			return r.buildOrderBy(sorts) + ", b.id ASC", nil
		}
		sorts = []model.Sort{{Property: "relevance", Direction: "ASC"}}
	}

	orderClauses := make([]string, 0, len(sorts))
	args := make([]interface{}, 0)

	for _, sort := range sorts {
		property := strings.TrimSpace(sort.Property)
		if property == "" {
			continue
		}

		switch property {
		case "relevance":
			if fullTextSearch == "" {
				continue
			}
			relevanceDirection := "DESC"
			if normalizeSortDirection(sort.Direction) == "DESC" {
				// Komga 的 relevance ASC 表示“更相关在前”，对应 rank DESC。
				relevanceDirection = "ASC"
			}
			orderClauses = append(orderClauses, "ts_rank(bsd.document, websearch_to_tsquery('simple', ?)) "+relevanceDirection)
			args = append(args, fullTextSearch)
		case "readList.number", "readlist.number":
			alias := findJoinAliasByPrefix(joins, "rlb_")
			if alias == "" {
				continue
			}
			orderClauses = append(orderClauses, fmt.Sprintf("%s.number %s", alias, normalizeSortDirection(sort.Direction)))
		default:
			field, ok := BookSortableFields[property]
			if !ok {
				continue
			}
			orderClauses = append(orderClauses, field.Column+" "+normalizeSortDirection(sort.Direction))
		}
	}

	if len(orderClauses) == 0 {
		return r.buildOrderBy(nil) + ", b.id ASC", nil
	}

	return " ORDER BY " + strings.Join(orderClauses, ", ") + ", b.id ASC", args
}

func normalizeSortDirection(direction string) string {
	if strings.EqualFold(direction, "DESC") {
		return "DESC"
	}
	return "ASC"
}

func findJoinAliasByPrefix(joins []JoinClause, prefix string) string {
	for _, join := range joins {
		if strings.HasPrefix(join.Alias, prefix) {
			return join.Alias
		}
	}
	return ""
}

// rowToDTO 将行转换为 DTO
func (r *BookDtoRepository) rowToDTO(row *bookDtoRow, userID string) (*repository.BookDTO, error) {
	dto := &repository.BookDTO{
		ID:                   row.ID,
		SeriesID:             row.SeriesID,
		SeriesTitle:          row.SeriesTitle,
		LibraryID:            row.LibraryID,
		Name:                 row.Name,
		URL:                  row.URL,
		Number:               row.Number,
		FileSize:             row.FileSize,
		FileHash:             row.FileHash,
		FileLastModified:     stringValue(row.FileLastModified),
		OneShot:              row.OneShot,
		Deleted:              row.DeletedDate != nil,
		CreatedAt:            row.BookCreatedAt,
		UpdatedAt:            row.BookUpdatedAt,
		Title:                row.Title,
		NumberSort:           row.NumberSort,
		Summary:              stringValue(row.Summary),
		ReleaseDate:          stringValue(row.ReleaseDate),
		ISBN:                 stringValue(row.ISBN),
		MediaStatus:          stringValue(row.MediaStatus),
		MediaType:            stringValue(row.MediaType),
		PageCount:            intValue(row.PageCount),
		MediaComment:         stringValue(row.MediaComment),
		EpubDivinaCompatible: row.EpubDivinaCompatible,
		EpubIsKepub:          row.EpubIsKepub,
	}

	dto.ReadProgress = buildReadProgressDTO(userID, row)

	return dto, nil
}

func buildReadProgressDTO(userID string, row *bookDtoRow) *repository.ReadProgressDTO {
	if userID == "" || row.ReadProgressPage == nil {
		return nil
	}

	return &repository.ReadProgressDTO{
		Page:           *row.ReadProgressPage,
		Completed:      boolValue(row.ReadProgressCompleted),
		ReadDate:       stringValue(row.ReadProgressReadDate),
		CreatedAt:      stringValue(row.ReadProgressCreatedAt),
		LastModifiedAt: stringValue(row.ReadProgressUpdatedAt),
		DeviceID:       stringValue(row.ReadProgressDeviceID),
		DeviceName:     stringValue(row.ReadProgressDeviceName),
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func intValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func boolValue(value *bool) bool {
	return value != nil && *value
}

// rowsToDTOs 将多行转换为 DTO 列表
func (r *BookDtoRepository) rowsToDTOs(ctx context.Context, rows []bookDtoRow, userID string) ([]repository.BookDTO, error) {
	if len(rows) == 0 {
		return []repository.BookDTO{}, nil
	}

	// 收集所有书籍 ID
	bookIDs := make([]string, len(rows))
	for i, row := range rows {
		bookIDs[i] = row.ID
	}

	// 批量加载作者和标签
	authorsMap, err := r.batchLoadAuthors(ctx, bookIDs)
	if err != nil {
		return nil, err
	}
	tagsMap, err := r.batchLoadTags(ctx, bookIDs)
	if err != nil {
		return nil, err
	}

	dtos := make([]repository.BookDTO, len(rows))
	for i, row := range rows {
		dto, err := r.rowToDTO(&row, userID)
		if err != nil {
			return nil, err
		}

		// 添加作者和标签
		if authors, ok := authorsMap[row.ID]; ok {
			dto.Authors = authors
		}
		if tags, ok := tagsMap[row.ID]; ok {
			dto.Tags = tags
		}

		dtos[i] = *dto
	}

	return dtos, nil
}

// batchLoadAuthors 批量加载作者
func (r *BookDtoRepository) batchLoadAuthors(ctx context.Context, bookIDs []string) (map[string][]repository.Author, error) {
	query, args, err := sqlx.In(`
		SELECT book_id, authors
		FROM book_metadata
		WHERE book_id IN (?)
	`, bookIDs)
	if err != nil {
		return nil, err
	}

	query = r.db.Rebind(query)

	var results []struct {
		BookID  string `db:"book_id"`
		Authors []byte `db:"authors"`
	}

	if err := r.db.SelectContext(ctx, &results, query, args...); err != nil {
		return nil, err
	}

	authorsMap := make(map[string][]repository.Author)
	for _, result := range results {
		if len(result.Authors) == 0 {
			continue
		}
		var authors []repository.Author
		if err := json.Unmarshal(result.Authors, &authors); err != nil {
			continue
		}
		authorsMap[result.BookID] = authors
	}

	return authorsMap, nil
}

// batchLoadTags 批量加载标签
func (r *BookDtoRepository) batchLoadTags(ctx context.Context, bookIDs []string) (map[string][]string, error) {
	query, args, err := sqlx.In(`
		SELECT book_id, tags
		FROM book_metadata
		WHERE book_id IN (?)
	`, bookIDs)
	if err != nil {
		return nil, err
	}

	query = r.db.Rebind(query)

	var results []struct {
		BookID string `db:"book_id"`
		Tags   []byte `db:"tags"`
	}

	if err := r.db.SelectContext(ctx, &results, query, args...); err != nil {
		return nil, err
	}

	tagsMap := make(map[string][]string)
	for _, result := range results {
		if len(result.Tags) == 0 {
			continue
		}
		var tags []string
		if err := json.Unmarshal(result.Tags, &tags); err != nil {
			continue
		}
		tagsMap[result.BookID] = tags
	}

	return tagsMap, nil
}
