package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// ReferentialRepository PostgreSQL 实现
type ReferentialRepository struct {
	db *database.DB
}

// NewReferentialRepository 创建新的 ReferentialRepository 实例
func NewReferentialRepository(db *database.DB) *ReferentialRepository {
	return &ReferentialRepository{db: db}
}

var (
	_ repository.ReferentialRepository       = (*ReferentialRepository)(nil)
	_ repository.ScopedReferentialRepository = (*ReferentialRepository)(nil)
)

// ===== Authors =====

// FindAllAuthors 查找所有作者（支持搜索和过滤）
func (r *ReferentialRepository) FindAllAuthors(ctx context.Context, search string, role string, libraryIDs []string, page, size int) ([]model.Author, int64, error) {
	var whereClauses []string
	var args []interface{}
	argIndex := 1

	// 应用库过滤
	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = ANY($%d::text[])", argIndex))
		args = append(args, libraryIDs)
		argIndex++
	}

	// 应用搜索
	if search != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("LOWER(bma.name) LIKE $%d", argIndex))
		args = append(args, "%"+strings.ToLower(search)+"%")
		argIndex++
	}

	// 应用角色过滤
	if role != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("bma.role = $%d", argIndex))
		args = append(args, role)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	// 统计总数
	countQuery := fmt.Sprintf(`
		SELECT COUNT(DISTINCT (bma.name, bma.role))
		FROM %s bma
		LEFT JOIN %s s ON s.id = bma.series_id
	%s
	`, database.TableBookMetadataAggregationAuthor, database.TableSeries, whereSQL)

	var total int64
	if err := r.db.GetContext(ctx, &total, r.db.Rebind(countQuery), args...); err != nil {
		return nil, 0, err
	}

	// 构建完整查询
	query := fmt.Sprintf(`
		SELECT DISTINCT bma.name, bma.role
		FROM %s bma
		LEFT JOIN %s s ON s.id = bma.series_id
		%s
		ORDER BY bma.name ASC, bma.role ASC
	`, database.TableBookMetadataAggregationAuthor, database.TableSeries, whereSQL)

	// 分页
	if page >= 0 && size > 0 {
		query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
		args = append(args, size, page*size)
	}

	type authorRow struct {
		Name string `db:"name"`
		Role string `db:"role"`
	}
	var rows []authorRow
	if err := r.db.SelectContext(ctx, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, 0, err
	}

	authors := make([]model.Author, len(rows))
	for i, row := range rows {
		authors[i] = model.Author{Name: row.Name, Role: row.Role}
	}

	return authors, total, nil
}

// FindAllAuthorsByLibrary 根据图书馆查找作者
func (r *ReferentialRepository) FindAllAuthorsByLibrary(ctx context.Context, search string, libraryID string, libraryIDs []string) ([]model.Author, error) {
	var whereClauses []string
	var args []interface{}
	argIndex := 1

	whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = $%d", argIndex))
	args = append(args, libraryID)
	argIndex++

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = ANY($%d::text[])", argIndex))
		args = append(args, libraryIDs)
		argIndex++
	}

	if search != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("LOWER(bma.name) LIKE $%d", argIndex))
		args = append(args, "%"+strings.ToLower(search)+"%")
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT bma.name, bma.role
		FROM %s bma
		LEFT JOIN %s s ON s.id = bma.series_id
		%s
		ORDER BY bma.name ASC, bma.role ASC
	`, database.TableBookMetadataAggregationAuthor, database.TableSeries, whereSQL)

	type authorRow struct {
		Name string `db:"name"`
		Role string `db:"role"`
	}
	var rows []authorRow
	if err := r.db.SelectContext(ctx, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	authors := make([]model.Author, len(rows))
	for i, row := range rows {
		authors[i] = model.Author{Name: row.Name, Role: row.Role}
	}
	return authors, nil
}

// FindAllAuthorsByCollection 根据合集查找作者
func (r *ReferentialRepository) FindAllAuthorsByCollection(ctx context.Context, search string, collectionID string, libraryIDs []string) ([]model.Author, error) {
	var whereClauses []string
	var args []interface{}
	argIndex := 1

	whereClauses = append(whereClauses, fmt.Sprintf("c.id = $%d", argIndex))
	args = append(args, collectionID)
	argIndex++

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = ANY($%d::text[])", argIndex))
		args = append(args, libraryIDs)
		argIndex++
	}

	if search != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("LOWER(bma.name) LIKE $%d", argIndex))
		args = append(args, "%"+strings.ToLower(search)+"%")
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT bma.name, bma.role
		FROM %s bma
		LEFT JOIN %s s ON s.id = bma.series_id
		JOIN %s c ON EXISTS (
			SELECT 1
			FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
			WHERE collection_series_id = s.id
		)
		%s
		ORDER BY bma.name ASC, bma.role ASC
	`, database.TableBookMetadataAggregationAuthor, database.TableSeries, database.TableCollection, whereSQL)

	type authorRow struct {
		Name string `db:"name"`
		Role string `db:"role"`
	}
	var rows []authorRow
	if err := r.db.SelectContext(ctx, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	authors := make([]model.Author, len(rows))
	for i, row := range rows {
		authors[i] = model.Author{Name: row.Name, Role: row.Role}
	}
	return authors, nil
}

// FindAllAuthorsBySeries 根据系列查找作者
func (r *ReferentialRepository) FindAllAuthorsBySeries(ctx context.Context, search string, seriesID string, libraryIDs []string) ([]model.Author, error) {
	var whereClauses []string
	var args []interface{}
	argIndex := 1

	whereClauses = append(whereClauses, fmt.Sprintf("bma.series_id = $%d", argIndex))
	args = append(args, seriesID)
	argIndex++

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = ANY($%d::text[])", argIndex))
		args = append(args, libraryIDs)
		argIndex++
	}

	if search != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("LOWER(bma.name) LIKE $%d", argIndex))
		args = append(args, "%"+strings.ToLower(search)+"%")
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT bma.name, bma.role
		FROM %s bma
		LEFT JOIN %s s ON s.id = bma.series_id
		%s
		ORDER BY bma.name ASC, bma.role ASC
	`, database.TableBookMetadataAggregationAuthor, database.TableSeries, whereSQL)

	type authorRow struct {
		Name string `db:"name"`
		Role string `db:"role"`
	}
	var rows []authorRow
	if err := r.db.SelectContext(ctx, &rows, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	authors := make([]model.Author, len(rows))
	for i, row := range rows {
		authors[i] = model.Author{Name: row.Name, Role: row.Role}
	}
	return authors, nil
}

// FindAllAuthorsByReadList 根据阅读列表查找作者
func (r *ReferentialRepository) FindAllAuthorsByReadList(ctx context.Context, search string, role string, readListID string, libraryIDs []string, page, size int) ([]model.Author, int64, error) {
	// 从 book_metadata 获取作者（阅读列表关联的是书籍）
	query := fmt.Sprintf(`
		SELECT DISTINCT author_elem->>'name' AS name, author_elem->>'role' AS role
		FROM %s bmd
		CROSS JOIN LATERAL jsonb_array_elements(convert_from(bmd.authors, 'UTF8')::jsonb) AS author_elem
		JOIN %s b ON b.id = bmd.book_id
		JOIN %s rb ON rb.book_id = b.id
		WHERE rb.read_list_id = $1
	`, database.TableBookMetadata, database.TableBook, database.TableReadListBook)

	var args []interface{}
	args = append(args, readListID)

	// 添加库过滤
	libraryFilter, libraryFilterArgs := r.buildLibraryFilter("b.library_id", libraryIDs, len(args)+1)
	query += libraryFilter
	args = append(args, libraryFilterArgs...)

	// 添加搜索过滤
	if search != "" {
		query += fmt.Sprintf(" AND LOWER(author_elem->>'name') LIKE $%d", len(args)+1)
		args = append(args, "%"+strings.ToLower(search)+"%")
	}

	// 添加角色过滤
	if role != "" {
		query += fmt.Sprintf(" AND author_elem->>'role' = $%d", len(args)+1)
		args = append(args, role)
	}

	// 添加分页
	if page > 0 && size > 0 {
		offset := (page - 1) * size
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", size, offset)
	}

	query = "SELECT DISTINCT name, role FROM (" + query + ") AS authors"

	type authorRow struct {
		Name string `db:"name"`
		Role string `db:"role"`
	}
	var rows []authorRow
	if err := r.db.SelectContext(ctx, &rows, r.db.Rebind(query), args...); err != nil {
		// 如果查询失败，返回空结果
		return []model.Author{}, 0, nil
	}

	authors := make([]model.Author, len(rows))
	for i, row := range rows {
		authors[i] = model.Author{Name: row.Name, Role: row.Role}
	}

	return authors, int64(len(authors)), nil
}

// FindAllAuthorNames 查找所有作者名称
func (r *ReferentialRepository) FindAllAuthorNames(ctx context.Context, search string, libraryIDs []string) ([]string, error) {
	var whereClauses []string
	var args []interface{}
	argIndex := 1

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = ANY($%d::text[])", argIndex))
		args = append(args, libraryIDs)
		argIndex++
	}

	if search != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("LOWER(bma.name) LIKE ($%d)", argIndex))
		args = append(args, "%"+strings.ToLower(search)+"%")
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT bma.name
		FROM %s bma
		LEFT JOIN %s s ON s.id = bma.series_id
		%s
		ORDER BY bma.name ASC
	`, database.TableBookMetadataAggregationAuthor, database.TableSeries, whereSQL)

	var names []string
	if err := r.db.SelectContext(ctx, &names, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	return names, nil
}

// FindAllAuthorRoles 查找所有作者角色
func (r *ReferentialRepository) FindAllAuthorRoles(ctx context.Context, libraryIDs []string) ([]string, error) {
	var whereClauses []string
	var args []interface{}

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, "s.library_id = ANY($1::text[])")
		args = append(args, libraryIDs)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT bma.role
		FROM %s bma
		LEFT JOIN %s s ON s.id = bma.series_id
		%s
		ORDER BY bma.role ASC
	`, database.TableBookMetadataAggregationAuthor, database.TableSeries, whereSQL)

	var roles []string
	if err := r.db.SelectContext(ctx, &roles, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	return roles, nil
}

// ===== Genres =====

// FindAllGenres 查找所有类型
func (r *ReferentialRepository) FindAllGenres(ctx context.Context, libraryIDs []string) ([]string, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT genre
		FROM %s sm
		CROSS JOIN LATERAL jsonb_array_elements_text(convert_from(sm.genres, 'UTF8')::jsonb) AS genre
		JOIN %s s ON s.id = sm.series_id
		WHERE sm.genres IS NOT NULL
	`, database.TableSeriesMetadata, database.TableSeries)

	libraryFilter, args := r.buildLibraryFilter("s.library_id", libraryIDs, 1)
	query += libraryFilter + " ORDER BY genre ASC"

	var genres []string
	if err := r.db.SelectContext(ctx, &genres, r.db.Rebind(query), args...); err != nil {
		return []string{}, nil
	}

	return genres, nil
}

// FindAllGenresByLibraries 根据图书馆查找类型
func (r *ReferentialRepository) FindAllGenresByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	if len(targetLibraryIDs) == 0 {
		return r.FindAllGenres(ctx, libraryIDs)
	}

	// 合并两个过滤条件
	effectiveIDs := r.intersectLibraryIDs(targetLibraryIDs, libraryIDs)
	return r.FindAllGenres(ctx, effectiveIDs)
}

// FindAllGenresByCollection 根据合集查找类型
func (r *ReferentialRepository) FindAllGenresByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT genre
		FROM %s sm
		CROSS JOIN LATERAL jsonb_array_elements_text(convert_from(sm.genres, 'UTF8')::jsonb) AS genre
		JOIN %s s ON s.id = sm.series_id
		JOIN %s c ON EXISTS (
			SELECT 1
			FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
			WHERE collection_series_id = s.id
		)
		WHERE sm.genres IS NOT NULL AND c.id = $1
	`, database.TableSeriesMetadata, database.TableSeries, database.TableCollection)

	libraryFilter, libraryFilterArgs := r.buildLibraryFilter("s.library_id", libraryIDs, 2)
	query += libraryFilter + " ORDER BY genre ASC"

	args := []interface{}{collectionID}
	args = append(args, libraryFilterArgs...)

	var genres []string
	if err := r.db.SelectContext(ctx, &genres, r.db.Rebind(query), args...); err != nil {
		return []string{}, nil
	}

	return genres, nil
}

// ===== Tags =====

// FindAllSeriesAndBookTags 查找所有系列和书籍标签
func (r *ReferentialRepository) FindAllSeriesAndBookTags(ctx context.Context, libraryIDs []string) ([]string, error) {
	seriesTags, _ := r.FindAllSeriesTags(ctx, libraryIDs)
	bookTags, _ := r.FindAllBookTags(ctx, libraryIDs)

	// 合并去重
	tagSet := make(map[string]bool)
	for _, t := range seriesTags {
		tagSet[t] = true
	}
	for _, t := range bookTags {
		tagSet[t] = true
	}

	result := make([]string, 0, len(tagSet))
	for t := range tagSet {
		result = append(result, t)
	}

	return result, nil
}

// FindAllSeriesAndBookTagsByLibraries 根据图书馆查找标签
func (r *ReferentialRepository) FindAllSeriesAndBookTagsByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	effectiveIDs := r.intersectLibraryIDs(targetLibraryIDs, libraryIDs)
	return r.FindAllSeriesAndBookTags(ctx, effectiveIDs)
}

// FindAllSeriesAndBookTagsByCollection 根据合集查找标签
func (r *ReferentialRepository) FindAllSeriesAndBookTagsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	// 从合集的系列获取标签
	query := fmt.Sprintf(`
		SELECT DISTINCT tag
		FROM %s bmat
		JOIN %s s ON s.id = bmat.series_id
		JOIN %s c ON EXISTS (
			SELECT 1
			FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
			WHERE collection_series_id = s.id
		)
		WHERE c.id = $1
	`, database.TableBookMetadataAggregationTag, database.TableSeries, database.TableCollection)

	libraryFilter, libraryFilterArgs := r.buildLibraryFilter("s.library_id", libraryIDs, 2)
	query += libraryFilter + " ORDER BY tag ASC"

	args := []interface{}{collectionID}
	args = append(args, libraryFilterArgs...)

	var tags []string
	if err := r.db.SelectContext(ctx, &tags, r.db.Rebind(query), args...); err != nil {
		return []string{}, nil
	}

	return tags, nil
}

// FindAllSeriesTags 查找所有系列标签
func (r *ReferentialRepository) FindAllSeriesTags(ctx context.Context, libraryIDs []string) ([]string, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT tag
		FROM %s sm
		CROSS JOIN LATERAL jsonb_array_elements_text(convert_from(sm.tags, 'UTF8')::jsonb) AS tag
		JOIN %s s ON s.id = sm.series_id
		WHERE sm.tags IS NOT NULL
	`, database.TableSeriesMetadata, database.TableSeries)

	libraryFilter, args := r.buildLibraryFilter("s.library_id", libraryIDs, 1)
	query += libraryFilter + " ORDER BY tag ASC"

	var tags []string
	if err := r.db.SelectContext(ctx, &tags, r.db.Rebind(query), args...); err != nil {
		return []string{}, nil
	}

	return tags, nil
}

// FindAllSeriesTagsByLibrary 根据图书馆查找系列标签
func (r *ReferentialRepository) FindAllSeriesTagsByLibrary(ctx context.Context, libraryID string, libraryIDs []string) ([]string, error) {
	effectiveIDs := r.intersectLibraryIDs([]string{libraryID}, libraryIDs)
	return r.FindAllSeriesTags(ctx, effectiveIDs)
}

// FindAllSeriesTagsByCollection 根据合集查找系列标签
func (r *ReferentialRepository) FindAllSeriesTagsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT tag
		FROM %s sm
		CROSS JOIN LATERAL jsonb_array_elements_text(convert_from(sm.tags, 'UTF8')::jsonb) AS tag
		JOIN %s s ON s.id = sm.series_id
		JOIN %s c ON EXISTS (
			SELECT 1
			FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
			WHERE collection_series_id = s.id
		)
		WHERE sm.tags IS NOT NULL AND c.id = $1
	`, database.TableSeriesMetadata, database.TableSeries, database.TableCollection)

	libraryFilter, libraryFilterArgs := r.buildLibraryFilter("s.library_id", libraryIDs, 2)
	query += libraryFilter + " ORDER BY tag ASC"

	args := []interface{}{collectionID}
	args = append(args, libraryFilterArgs...)

	var tags []string
	if err := r.db.SelectContext(ctx, &tags, r.db.Rebind(query), args...); err != nil {
		return []string{}, nil
	}

	return tags, nil
}

// FindAllBookTags 查找所有书籍标签
func (r *ReferentialRepository) FindAllBookTags(ctx context.Context, libraryIDs []string) ([]string, error) {
	var whereClauses []string
	var args []interface{}

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, "s.library_id = ANY($1::text[])")
		args = append(args, libraryIDs)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT bmat.tag
		FROM %s bmat
		LEFT JOIN %s s ON s.id = bmat.series_id
		%s
		ORDER BY bmat.tag ASC
	`, database.TableBookMetadataAggregationTag, database.TableSeries, whereSQL)

	var tags []string
	if err := r.db.SelectContext(ctx, &tags, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	return tags, nil
}

// FindAllBookTagsBySeries 根据系列查找书籍标签
func (r *ReferentialRepository) FindAllBookTagsBySeries(ctx context.Context, seriesID string, libraryIDs []string) ([]string, error) {
	var whereClauses []string
	var args []interface{}
	argIndex := 1

	whereClauses = append(whereClauses, fmt.Sprintf("bmat.series_id = $%d", argIndex))
	args = append(args, seriesID)
	argIndex++

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = ANY($%d::text[])", argIndex))
		args = append(args, libraryIDs)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT bmat.tag
		FROM %s bmat
		LEFT JOIN %s s ON s.id = bmat.series_id
		%s
		ORDER BY bmat.tag ASC
	`, database.TableBookMetadataAggregationTag, database.TableSeries, whereSQL)

	var tags []string
	if err := r.db.SelectContext(ctx, &tags, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	return tags, nil
}

// FindAllBookTagsByReadList 根据阅读列表查找书籍标签
func (r *ReferentialRepository) FindAllBookTagsByReadList(ctx context.Context, readListID string, libraryIDs []string) ([]string, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT tag
		FROM %s bm
		CROSS JOIN LATERAL jsonb_array_elements_text(convert_from(bm.tags, 'UTF8')::jsonb) AS tag
		JOIN %s b ON b.id = bm.book_id
		JOIN %s rb ON rb.book_id = b.id
		WHERE bm.tags IS NOT NULL AND rb.read_list_id = $1
	`, database.TableBookMetadata, database.TableBook, database.TableReadListBook)

	libraryFilter, libraryFilterArgs := r.buildLibraryFilter("b.library_id", libraryIDs, 2)
	query += libraryFilter + " ORDER BY tag ASC"

	args := []interface{}{readListID}
	args = append(args, libraryFilterArgs...)

	var tags []string
	if err := r.db.SelectContext(ctx, &tags, r.db.Rebind(query), args...); err != nil {
		return []string{}, nil
	}

	return tags, nil
}

// ===== Languages =====

// FindAllLanguages 查找所有语言
func (r *ReferentialRepository) FindAllLanguages(ctx context.Context, libraryIDs []string) ([]string, error) {
	var whereClauses []string
	var args []interface{}

	whereClauses = append(whereClauses, "sm.language IS NOT NULL AND sm.language != ''")

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, "s.library_id = ANY($1::text[])")
		args = append(args, libraryIDs)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT sm.language
		FROM %s sm
		LEFT JOIN %s s ON s.id = sm.series_id
		%s
		ORDER BY sm.language ASC
	`, database.TableSeriesMetadata, database.TableSeries, whereSQL)

	var languages []string
	if err := r.db.SelectContext(ctx, &languages, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	return languages, nil
}

// FindAllLanguagesByLibraries 根据图书馆查找语言
func (r *ReferentialRepository) FindAllLanguagesByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	effectiveIDs := r.intersectLibraryIDs(targetLibraryIDs, libraryIDs)
	return r.FindAllLanguages(ctx, effectiveIDs)
}

// FindAllLanguagesByCollection 根据合集查找语言
func (r *ReferentialRepository) FindAllLanguagesByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	var whereClauses []string
	var args []interface{}
	argIndex := 1

	whereClauses = append(whereClauses, "sm.language IS NOT NULL AND sm.language != ''")
	whereClauses = append(whereClauses, fmt.Sprintf("c.id = $%d", argIndex))
	args = append(args, collectionID)
	argIndex++

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = ANY($%d::text[])", argIndex))
		args = append(args, libraryIDs)
	}

	whereSQL := " WHERE " + strings.Join(whereClauses, " AND ")

	query := fmt.Sprintf(`
		SELECT DISTINCT sm.language
		FROM %s sm
		LEFT JOIN %s s ON s.id = sm.series_id
		JOIN %s c ON EXISTS (
			SELECT 1
			FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
			WHERE collection_series_id = s.id
		)
		%s
		ORDER BY sm.language ASC
	`, database.TableSeriesMetadata, database.TableSeries, database.TableCollection, whereSQL)

	var languages []string
	if err := r.db.SelectContext(ctx, &languages, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	return languages, nil
}

// ===== Publishers =====

// FindAllPublishers 查找所有出版商
func (r *ReferentialRepository) FindAllPublishers(ctx context.Context, libraryIDs []string) ([]string, error) {
	var whereClauses []string
	var args []interface{}

	whereClauses = append(whereClauses, "sm.publisher IS NOT NULL AND sm.publisher != ''")

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, "s.library_id = ANY($1::text[])")
		args = append(args, libraryIDs)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT sm.publisher
		FROM %s sm
		LEFT JOIN %s s ON s.id = sm.series_id
		%s
		ORDER BY sm.publisher ASC
	`, database.TableSeriesMetadata, database.TableSeries, whereSQL)

	var publishers []string
	if err := r.db.SelectContext(ctx, &publishers, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	return publishers, nil
}

// FindAllPublishersPaged 分页查找所有出版商
func (r *ReferentialRepository) FindAllPublishersPaged(ctx context.Context, libraryIDs []string, page, size int) ([]string, int64, error) {
	var whereClauses []string
	var args []interface{}

	whereClauses = append(whereClauses, "sm.publisher IS NOT NULL AND sm.publisher != ''")

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, "s.library_id = ANY($1::text[])")
		args = append(args, libraryIDs)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	// 统计总数
	countQuery := fmt.Sprintf(`
		SELECT COUNT(DISTINCT sm.publisher)
		FROM %s sm
		LEFT JOIN %s s ON s.id = sm.series_id
		%s
	`, database.TableSeriesMetadata, database.TableSeries, whereSQL)

	var total int64
	if err := r.db.GetContext(ctx, &total, r.db.Rebind(countQuery), args...); err != nil {
		return nil, 0, err
	}

	// 构建完整查询
	query := fmt.Sprintf(`
		SELECT DISTINCT sm.publisher
		FROM %s sm
		LEFT JOIN %s s ON s.id = sm.series_id
		%s
		ORDER BY sm.publisher ASC
	`, database.TableSeriesMetadata, database.TableSeries, whereSQL)

	// 分页
	if page > 0 && size > 0 {
		offset := (page - 1) * size
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", size, offset)
	}

	var publishers []string
	if err := r.db.SelectContext(ctx, &publishers, r.db.Rebind(query), args...); err != nil {
		return nil, 0, err
	}

	return publishers, total, nil
}

// FindAllPublishersByLibraries 根据图书馆查找出版商
func (r *ReferentialRepository) FindAllPublishersByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	effectiveIDs := r.intersectLibraryIDs(targetLibraryIDs, libraryIDs)
	return r.FindAllPublishers(ctx, effectiveIDs)
}

// FindAllPublishersByCollection 根据合集查找出版商
func (r *ReferentialRepository) FindAllPublishersByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	var whereClauses []string
	var args []interface{}
	argIndex := 1

	whereClauses = append(whereClauses, "sm.publisher IS NOT NULL AND sm.publisher != ''")
	whereClauses = append(whereClauses, fmt.Sprintf("c.id = $%d", argIndex))
	args = append(args, collectionID)
	argIndex++

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = ANY($%d::text[])", argIndex))
		args = append(args, libraryIDs)
	}

	whereSQL := " WHERE " + strings.Join(whereClauses, " AND ")

	query := fmt.Sprintf(`
		SELECT DISTINCT sm.publisher
		FROM %s sm
		LEFT JOIN %s s ON s.id = sm.series_id
		JOIN %s c ON EXISTS (
			SELECT 1
			FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
			WHERE collection_series_id = s.id
		)
		%s
		ORDER BY sm.publisher ASC
	`, database.TableSeriesMetadata, database.TableSeries, database.TableCollection, whereSQL)

	var publishers []string
	if err := r.db.SelectContext(ctx, &publishers, r.db.Rebind(query), args...); err != nil {
		return nil, err
	}

	return publishers, nil
}

// ===== AgeRatings =====

// FindAllAgeRatings 查找所有年龄分级
func (r *ReferentialRepository) FindAllAgeRatings(ctx context.Context, libraryIDs []string) ([]*int, error) {
	var whereClauses []string
	var args []interface{}

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, "s.library_id = ANY($1::text[])")
		args = append(args, libraryIDs)
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = " WHERE " + strings.Join(whereClauses, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT sm.age_rating
		FROM %s sm
		LEFT JOIN %s s ON s.id = sm.series_id
		%s
		ORDER BY sm.age_rating ASC
	`, database.TableSeriesMetadata, database.TableSeries, whereSQL)

	rows, err := r.db.QueryContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ratings []*int
	for rows.Next() {
		var rating *int
		if err := rows.Scan(&rating); err != nil {
			continue
		}
		ratings = append(ratings, rating)
	}

	return ratings, nil
}

// FindAllAgeRatingsByLibraries 根据图书馆查找年龄分级
func (r *ReferentialRepository) FindAllAgeRatingsByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]*int, error) {
	effectiveIDs := r.intersectLibraryIDs(targetLibraryIDs, libraryIDs)
	return r.FindAllAgeRatings(ctx, effectiveIDs)
}

// FindAllAgeRatingsByCollection 根据合集查找年龄分级
func (r *ReferentialRepository) FindAllAgeRatingsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]*int, error) {
	var whereClauses []string
	var args []interface{}
	argIndex := 1

	whereClauses = append(whereClauses, fmt.Sprintf("c.id = $%d", argIndex))
	args = append(args, collectionID)
	argIndex++

	if len(libraryIDs) > 0 {
		whereClauses = append(whereClauses, fmt.Sprintf("s.library_id = ANY($%d::text[])", argIndex))
		args = append(args, libraryIDs)
	}

	whereSQL := " WHERE " + strings.Join(whereClauses, " AND ")

	query := fmt.Sprintf(`
		SELECT DISTINCT sm.age_rating
		FROM %s sm
		LEFT JOIN %s s ON s.id = sm.series_id
		JOIN %s c ON EXISTS (
			SELECT 1
			FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
			WHERE collection_series_id = s.id
		)
		%s
		ORDER BY sm.age_rating ASC
	`, database.TableSeriesMetadata, database.TableSeries, database.TableCollection, whereSQL)

	rows, err := r.db.QueryContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ratings []*int
	for rows.Next() {
		var rating *int
		if err := rows.Scan(&rating); err != nil {
			continue
		}
		ratings = append(ratings, rating)
	}

	return ratings, nil
}

// ===== SharingLabels =====

// FindAllSharingLabels 查找所有共享标签
func (r *ReferentialRepository) FindAllSharingLabels(ctx context.Context, libraryIDs []string) ([]string, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT label
		FROM %s sm
		CROSS JOIN LATERAL jsonb_array_elements_text(convert_from(sm.sharing_labels, 'UTF8')::jsonb) AS label
		JOIN %s s ON s.id = sm.series_id
		WHERE sm.sharing_labels IS NOT NULL
	`, database.TableSeriesMetadata, database.TableSeries)

	libraryFilter, args := r.buildLibraryFilter("s.library_id", libraryIDs, 1)
	query += libraryFilter + " ORDER BY label ASC"

	var labels []string
	if err := r.db.SelectContext(ctx, &labels, r.db.Rebind(query), args...); err != nil {
		return []string{}, nil
	}

	return labels, nil
}

// FindAllSharingLabelsByLibraries 根据图书馆查找共享标签
func (r *ReferentialRepository) FindAllSharingLabelsByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]string, error) {
	effectiveIDs := r.intersectLibraryIDs(targetLibraryIDs, libraryIDs)
	return r.FindAllSharingLabels(ctx, effectiveIDs)
}

// FindAllSharingLabelsByCollection 根据合集查找共享标签
func (r *ReferentialRepository) FindAllSharingLabelsByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]string, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT label
		FROM %s sm
		CROSS JOIN LATERAL jsonb_array_elements_text(convert_from(sm.sharing_labels, 'UTF8')::jsonb) AS label
		JOIN %s s ON s.id = sm.series_id
		JOIN %s c ON EXISTS (
			SELECT 1
			FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
			WHERE collection_series_id = s.id
		)
		WHERE sm.sharing_labels IS NOT NULL AND c.id = $1
	`, database.TableSeriesMetadata, database.TableSeries, database.TableCollection)

	libraryFilter, libraryFilterArgs := r.buildLibraryFilter("s.library_id", libraryIDs, 2)
	query += libraryFilter + " ORDER BY label ASC"

	args := []interface{}{collectionID}
	args = append(args, libraryFilterArgs...)

	var labels []string
	if err := r.db.SelectContext(ctx, &labels, r.db.Rebind(query), args...); err != nil {
		return []string{}, nil
	}

	return labels, nil
}

// ===== Release Dates =====

// FindAllSeriesReleaseDates 查找所有系列发布日期
func (r *ReferentialRepository) FindAllSeriesReleaseDates(ctx context.Context, libraryIDs []string) ([]time.Time, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT bma.release_date
		FROM %s bma
	`, database.TableBookMetadataAggregation)
	args := make([]interface{}, 0, 1)

	// 如果有库过滤，需要 JOIN series 表
	if len(libraryIDs) > 0 {
		query += fmt.Sprintf(`
			JOIN %s s ON s.id = bma.series_id
			WHERE bma.release_date IS NOT NULL
		`, database.TableSeries)
		libraryFilter, libraryFilterArgs := r.buildLibraryFilter("s.library_id", libraryIDs, 1)
		query += libraryFilter
		args = append(args, libraryFilterArgs...)
	} else {
		query += " WHERE bma.release_date IS NOT NULL"
	}

	query += " ORDER BY bma.release_date DESC"

	var dates []time.Time
	if err := r.db.SelectContext(ctx, &dates, r.db.Rebind(query), args...); err != nil {
		return []time.Time{}, nil
	}

	return dates, nil
}

// FindAllSeriesReleaseDatesByLibraries 根据图书馆查找系列发布日期
func (r *ReferentialRepository) FindAllSeriesReleaseDatesByLibraries(ctx context.Context, targetLibraryIDs []string, libraryIDs []string) ([]time.Time, error) {
	// 计算有效的库 ID 列表（交集）
	effectiveLibraryIDs := r.intersectLibraryIDs(targetLibraryIDs, libraryIDs)

	query := fmt.Sprintf(`
		SELECT DISTINCT bma.release_date
		FROM %s bma
		JOIN %s s ON s.id = bma.series_id
		WHERE bma.release_date IS NOT NULL
	`, database.TableBookMetadataAggregation, database.TableSeries)

	libraryFilter, args := r.buildLibraryFilter("s.library_id", effectiveLibraryIDs, 1)
	query += libraryFilter
	query += " ORDER BY bma.release_date DESC"

	var dates []time.Time
	if err := r.db.SelectContext(ctx, &dates, r.db.Rebind(query), args...); err != nil {
		return []time.Time{}, nil
	}

	return dates, nil
}

// FindAllSeriesReleaseDatesByCollection 根据合集查找系列发布日期
func (r *ReferentialRepository) FindAllSeriesReleaseDatesByCollection(ctx context.Context, collectionID string, libraryIDs []string) ([]time.Time, error) {
	query := fmt.Sprintf(`
		SELECT DISTINCT bma.release_date
		FROM %s bma
		JOIN %s c ON EXISTS (
			SELECT 1
			FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
			WHERE collection_series_id = bma.series_id
		)
		WHERE bma.release_date IS NOT NULL AND c.id = $1
	`, database.TableBookMetadataAggregation, database.TableCollection)

	// 如果有库过滤，需要 JOIN series 表
	args := []interface{}{collectionID}
	if len(libraryIDs) > 0 {
		query = fmt.Sprintf(`
			SELECT DISTINCT bma.release_date
			FROM %s bma
			JOIN %s c ON EXISTS (
				SELECT 1
				FROM jsonb_array_elements_text(convert_from(c.series_ids, 'UTF8')::jsonb) AS collection_series_id
				WHERE collection_series_id = bma.series_id
			)
			JOIN %s s ON s.id = bma.series_id
			WHERE bma.release_date IS NOT NULL AND c.id = $1
		`, database.TableBookMetadataAggregation, database.TableCollection, database.TableSeries)
		libraryFilter, libraryFilterArgs := r.buildLibraryFilter("s.library_id", libraryIDs, 2)
		query += libraryFilter
		args = append(args, libraryFilterArgs...)
	}

	query += " ORDER BY bma.release_date DESC"

	var dates []time.Time
	if err := r.db.SelectContext(ctx, &dates, r.db.Rebind(query), args...); err != nil {
		return []time.Time{}, nil
	}

	return dates, nil
}

// ===== Helper Methods =====

// buildLibraryFilter 构建库过滤条件
func (r *ReferentialRepository) buildLibraryFilter(column string, libraryIDs []string, argIndex int) (string, []interface{}) {
	if len(libraryIDs) == 0 {
		return "", nil
	}

	return fmt.Sprintf(" AND %s = ANY($%d::text[])", column, argIndex), []interface{}{libraryIDs}
}

// intersectLibraryIDs 计算两个 libraryIDs 列表的交集
func (r *ReferentialRepository) intersectLibraryIDs(ids1, ids2 []string) []string {
	if len(ids1) == 0 {
		return ids2
	}
	if len(ids2) == 0 {
		return ids1
	}

	set := make(map[string]bool)
	for _, id := range ids1 {
		set[id] = true
	}

	result := make([]string, 0)
	for _, id := range ids2 {
		if set[id] {
			result = append(result, id)
		}
	}

	return result
}
