package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// SeriesDtoRepository PostgreSQL 实现
type SeriesDtoRepository struct {
	db *database.DB
}

var _ repository.SeriesVisibilityRepository = (*SeriesDtoRepository)(nil)

// NewSeriesDtoRepository 创建新的 SeriesDtoRepository 实例
func NewSeriesDtoRepository(db *database.DB) repository.SeriesDtoRepository {
	return &SeriesDtoRepository{db: db}
}

// seriesRow 内部查询结果结构
type seriesRow struct {
	ID               string     `db:"id"`
	LibraryID        string     `db:"library_id"`
	Name             string     `db:"name"`
	URL              string     `db:"url"`
	BookCount        int        `db:"book_count"`
	OneShot          bool       `db:"one_shot"`
	DeletedDate      *time.Time `db:"deleted_date"`
	CreatedAt        time.Time  `db:"created_at"`
	UpdatedAt        time.Time  `db:"updated_at"`
	FileLastModified time.Time  `db:"file_last_modified"`

	// 元数据
	Title                *string    `db:"title"`
	TitleLock            *bool      `db:"title_lock"`
	TitleSort            *string    `db:"title_sort"`
	TitleSortLock        *bool      `db:"title_sort_lock"`
	Status               *string    `db:"status"`
	StatusLock           *bool      `db:"status_lock"`
	ReadingDirection     *string    `db:"reading_direction"`
	ReadingDirectionLock *bool      `db:"reading_direction_lock"`
	Summary              *string    `db:"summary"`
	SummaryLock          *bool      `db:"summary_lock"`
	Publisher            *string    `db:"publisher"`
	PublisherLock        *bool      `db:"publisher_lock"`
	AgeRating            *int       `db:"age_rating"`
	AgeRatingLock        *bool      `db:"age_rating_lock"`
	Language             *string    `db:"language"`
	LanguageLock         *bool      `db:"language_lock"`
	GenresLock           *bool      `db:"genres_lock"`
	TagsLock             *bool      `db:"tags_lock"`
	TotalBookCount       *int       `db:"total_book_count"`
	TotalBookCountLock   *bool      `db:"total_book_count_lock"`
	SharingLabelsLock    *bool      `db:"sharing_labels_lock"`
	LinksLock            *bool      `db:"links_lock"`
	AlternateTitlesLock  *bool      `db:"alternate_titles_lock"`
	MetadataCreatedAt    *time.Time `db:"metadata_created_at"`
	MetadataUpdatedAt    *time.Time `db:"metadata_updated_at"`

	// 阅读进度统计
	BooksReadCount       int `db:"books_read_count"`
	BooksUnreadCount     int `db:"books_unread_count"`
	BooksInProgressCount int `db:"books_in_progress_count"`

	// BooksMetadata 聚合
	BooksMetadataReleaseDate   *time.Time `db:"books_metadata_release_date"`
	BooksMetadataSummary       *string    `db:"books_metadata_summary"`
	BooksMetadataSummaryNumber *string    `db:"books_metadata_summary_number"`
	BooksMetadataCreatedAt     *time.Time `db:"books_metadata_created_at"`
	BooksMetadataUpdatedAt     *time.Time `db:"books_metadata_updated_at"`
}

type seriesMetadataJSONRow struct {
	SeriesID string `db:"series_id"`
	Genres   []byte `db:"genres"`
	Tags     []byte `db:"tags"`
}

type seriesAuthorAggregationRow struct {
	SeriesID string `db:"series_id"`
	Name     string `db:"name"`
	Role     string `db:"role"`
}

type seriesTagAggregationRow struct {
	SeriesID string `db:"series_id"`
	Tag      string `db:"tag"`
}

func nonEmptyStringOrDefault(value *string, defaultValue string) string {
	if value != nil && *value != "" {
		return *value
	}
	return defaultValue
}

func stringValueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func boolPtrIsTrue(value *bool) bool {
	return value != nil && *value
}

func assignStringFromPtr(value *string, dst *string) {
	if value != nil {
		*dst = *value
	}
}

func assignRFC3339FromPtr(value *time.Time, dst *string) {
	if value != nil {
		*dst = value.Format(time.RFC3339)
	}
}

func assignDateFromPtr(value *time.Time, dst *string) {
	if value != nil {
		*dst = value.Format("2006-01-02")
	}
}

func collectSeriesDTOIDs(dtos []repository.SeriesDTO) []string {
	ids := make([]string, len(dtos))
	for i, dto := range dtos {
		ids[i] = dto.ID
	}
	return ids
}

// FindByIDOrNull 根据 ID 查找系列 DTO
func (r *SeriesDtoRepository) FindByIDOrNull(ctx context.Context, seriesID, userID string) (*repository.SeriesDTO, error) {
	query, args := r.buildBaseQuery(ctx, userID)
	query += " WHERE s.id = ?"
	args = append(args, seriesID)

	query = r.db.Rebind(query)
	var row seriesRow
	if err := r.db.GetContext(ctx, &row, query, args...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	dto := r.rowToDTO(&row)

	// 加载 genres 和 tags
	if err := r.loadGenresAndTags(ctx, &dto, seriesID); err != nil {
		return nil, err
	}

	return &dto, nil
}

func (r *SeriesDtoRepository) FindVisibleByIDOrNull(ctx context.Context, seriesID string, searchCtx model.SearchContext) (*repository.SeriesDTO, error) {
	query, args := r.buildBaseQuery(ctx, searchCtx.UserID)
	whereClauses, whereArgs := appendVisibilityFilter([]string{"s.id = ?"}, []interface{}{seriesID}, "s.library_id", "sm", searchCtx)
	query += " WHERE " + strings.Join(whereClauses, " AND ")
	args = append(args, whereArgs...)

	var row seriesRow
	if err := r.db.GetContext(ctx, &row, r.db.Rebind(query), args...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find visible series: %w", err)
	}
	dto := r.rowToDTO(&row)
	if err := r.loadGenresAndTags(ctx, &dto, seriesID); err != nil {
		return nil, fmt.Errorf("load visible series metadata: %w", err)
	}
	return &dto, nil
}

// FindAll 查找所有系列 DTO
func (r *SeriesDtoRepository) FindAll(ctx context.Context, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	return r.FindAllWithSearch(ctx, model.SeriesSearch{}, model.EmptySearchContext(), pageable)
}

// FindAllWithContext 带搜索上下文的系列查询
func (r *SeriesDtoRepository) FindAllWithContext(ctx context.Context, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	return r.FindAllWithSearch(ctx, model.SeriesSearch{}, searchCtx, pageable)
}

// FindAllWithSearch 完整搜索查询
func (r *SeriesDtoRepository) FindAllWithSearch(ctx context.Context, search model.SeriesSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	fullTextSearch := strings.TrimSpace(search.FullTextSearch)

	baseQuery, baseArgs := r.buildBaseQuery(ctx, searchCtx.UserID)

	// 应用搜索上下文过滤
	whereClauses, whereArgs, dynamicJoins := r.buildSearchWhere(search, searchCtx)
	dynamicJoins = collapseMultiValueSearchJoins(dynamicJoins)
	if fullTextSearch != "" {
		baseQuery += seriesSearchDocumentJoin
	}

	// 数据查询：在基础查询上补充动态 JOIN
	query := baseQuery
	args := append([]interface{}{}, baseArgs...)
	skipAliases := map[string]struct{}{
		"sm":  {},
		"bma": {},
	}
	if searchCtx.UserID != "" {
		skipAliases["rps"] = struct{}{}
	}
	joinSQL, joinArgs := buildJoinSQLAndArgs(dynamicJoins, skipAliases)
	if joinSQL != "" {
		query += " " + joinSQL
		args = append(args, joinArgs...)
	}

	if len(whereClauses) > 0 {
		query += " WHERE " + strings.Join(whereClauses, " AND ")
		args = append(args, whereArgs...)
	}

	// 统计总数
	countQuery := `SELECT COUNT(*) FROM series s`
	if fullTextSearch != "" {
		countQuery += seriesSearchDocumentJoin
	}
	countJoins := append([]JoinClause{SeriesMetadataJoin{}.BuildJoinClause("s")}, dynamicJoins...)
	countJoinSQL, countJoinArgs := buildJoinSQLAndArgs(countJoins, nil)
	if countJoinSQL != "" {
		countQuery += " " + countJoinSQL
	}

	countArgs := append([]interface{}{}, countJoinArgs...)
	if len(whereClauses) > 0 {
		countQuery += " WHERE " + strings.Join(whereClauses, " AND ")
		countArgs = append(countArgs, whereArgs...)
	}
	countQuery = r.db.Rebind(countQuery)

	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, countArgs...); err != nil {
		return nil, fmt.Errorf("count query failed: %w", err)
	}

	// 应用排序（支持 relevance/collection.number）
	orderBySQL, orderByArgs := r.buildOrderByWithContext(pageable.Sort, fullTextSearch, dynamicJoins, searchCtx.UserID != "")
	query += orderBySQL
	args = append(args, orderByArgs...)

	// 应用分页
	if pageable.Size > 0 {
		offset := pageable.Page * pageable.Size
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", pageable.Size, offset)
	}

	query = r.db.Rebind(query)

	var rows []seriesRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("data query failed: %w", err)
	}

	// 转换为 DTO
	dtos := make([]repository.SeriesDTO, len(rows))
	for i, row := range rows {
		dtos[i] = r.rowToDTO(&row)
	}

	// 批量加载 genres 和 tags
	if err := r.batchLoadGenresAndTags(ctx, dtos); err != nil {
		return nil, err
	}

	page := model.NewPage(dtos, total, pageable)
	return &page, nil
}

// FindAllRecentlyUpdated 查找最近更新的系列
func (r *SeriesDtoRepository) FindAllRecentlyUpdated(ctx context.Context, search model.SeriesSearch, searchCtx model.SearchContext, pageable model.Pageable) (*model.Page[repository.SeriesDTO], error) {
	// 强制按更新时间降序排序
	sortedPageable := pageable
	sortedPageable.Sort = []model.Sort{{Property: "updated_at", Direction: "DESC"}}

	return r.FindAllWithSearch(ctx, search, searchCtx, sortedPageable)
}

// CountByFirstCharacter 按首字母分组统计
func (r *SeriesDtoRepository) CountByFirstCharacter(ctx context.Context, search model.SeriesSearch, searchCtx model.SearchContext) ([]model.GroupCountDTO, error) {
	query := `SELECT UPPER(LEFT(COALESCE(NULLIF(sm.title_sort, ''), s.name), 1)) as group_char, COUNT(*) as count`
	query += ` FROM series s`
	if strings.TrimSpace(search.FullTextSearch) != "" {
		query += seriesSearchDocumentJoin
	}

	whereClauses, whereArgs, dynamicJoins := r.buildSearchWhere(search, searchCtx)
	joins := append([]JoinClause{SeriesMetadataJoin{}.BuildJoinClause("s")}, collapseMultiValueSearchJoins(dynamicJoins)...)
	joinSQL, joinArgs := buildJoinSQLAndArgs(joins, nil)
	if joinSQL != "" {
		query += " " + joinSQL
	}

	args := append([]interface{}{}, joinArgs...)
	if len(whereClauses) > 0 {
		query += " WHERE " + strings.Join(whereClauses, " AND ")
		args = append(args, whereArgs...)
	}

	query += " GROUP BY group_char ORDER BY group_char ASC"
	query = r.db.Rebind(query)

	type groupRow struct {
		GroupChar string `db:"group_char"`
		Count     int64  `db:"count"`
	}
	var rows []groupRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	result := make([]model.GroupCountDTO, len(rows))
	for i, row := range rows {
		result[i] = model.GroupCountDTO{
			Group: row.GroupChar,
			Count: row.Count,
		}
	}

	return result, nil
}

// buildJoinSQLAndArgs 构建 JOIN SQL 和参数，按输入顺序去重
func buildJoinSQLAndArgs(joins []JoinClause, skipAliases map[string]struct{}) (string, []interface{}) {
	if len(joins) == 0 {
		return "", nil
	}

	seen := make(map[string]struct{}, len(joins))
	parts := make([]string, 0, len(joins))
	args := make([]interface{}, 0)

	for _, join := range joins {
		if skipAliases != nil {
			if _, skip := skipAliases[join.Alias]; skip {
				continue
			}
		}
		if _, ok := seen[join.Alias]; ok {
			continue
		}
		seen[join.Alias] = struct{}{}
		parts = append(parts, join.ToSQL())
		args = append(args, join.Args...)
	}

	if len(parts) == 0 {
		return "", nil
	}
	return strings.Join(parts, " "), args
}

// ===== 辅助方法 =====

// buildBaseQuery 构建基础查询
func (r *SeriesDtoRepository) buildBaseQuery(ctx context.Context, userID string) (string, []interface{}) {
	selectClause := `
		SELECT
			s.id, s.library_id, s.name, s.url, s.book_count, s.one_shot,
			s.deleted_date, s.created_at, s.updated_at, s.file_last_modified,
			sm.title, sm.title_lock, sm.title_sort, sm.title_sort_lock,
			sm.status, sm.status_lock, sm.reading_direction, sm.reading_direction_lock,
			sm.summary, sm.summary_lock, sm.publisher, sm.publisher_lock,
			sm.age_rating, sm.age_rating_lock, sm.language, sm.language_lock,
			sm.genres_lock, sm.tags_lock, sm.total_book_count, sm.total_book_count_lock,
			sm.sharing_labels_lock, sm.links_lock, sm.alternate_titles_lock,
			sm.created_at as metadata_created_at, sm.updated_at as metadata_updated_at,
			bma.release_date as books_metadata_release_date,
			bma.summary as books_metadata_summary,
			bma.summary_number as books_metadata_summary_number,
			bma.created_at as books_metadata_created_at, bma.updated_at as books_metadata_updated_at`

	args := []interface{}{}

	if userID == "" {
		// 没有用户 ID，返回默认值
		selectClause += `, 0 as books_read_count, s.book_count as books_unread_count, 0 as books_in_progress_count`
	} else {
		// 使用预聚合子查询
		selectClause += `
			, COALESCE(rps.read_count, 0) as books_read_count
			, COALESCE(rps.total_book_count - COALESCE(rps.read_count, 0), 0) as books_unread_count
			, COALESCE(rps.in_progress_count, 0) as books_in_progress_count`
	}

	query := selectClause + `
		FROM series s
		LEFT JOIN series_metadata sm ON sm.series_id = s.id
		LEFT JOIN book_metadata_aggregation bma ON bma.series_id = s.id`

	if userID != "" {
		query += `
			LEFT JOIN (
				SELECT b.series_id,
					COUNT(*) AS total_book_count,
					CASE
						WHEN COUNT(rp.book_id) = 0 THEN NULL
						ELSE SUM(CASE WHEN rp.completed = true THEN 1 ELSE 0 END)
					END AS read_count,
					CASE
						WHEN COUNT(rp.book_id) = 0 THEN NULL
						ELSE SUM(CASE WHEN rp.completed = false AND rp.page > 0 THEN 1 ELSE 0 END)
					END AS in_progress_count,
					MAX(rp.read_date) AS most_recent_read_date
				FROM book b
				LEFT JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = ?
				WHERE b.deleted_date IS NULL
				GROUP BY b.series_id
			) rps ON rps.series_id = s.id`
		args = append(args, userID)
	}

	return query, args
}

// buildSearchWhere 构建搜索条件
// 返回: whereClauses, args, dynamicJoins（用于 COUNT 查询）
func (r *SeriesDtoRepository) buildSearchWhere(search model.SeriesSearch, searchCtx model.SearchContext) ([]string, []interface{}, []JoinClause) {
	whereClauses := make([]string, 0)
	args := make([]interface{}, 0)
	dynamicJoins := make([]JoinClause, 0)

	whereClauses, args = appendVisibilityFilter(whereClauses, args, "s.library_id", "sm", searchCtx)

	if fullTextSearch := strings.TrimSpace(search.FullTextSearch); fullTextSearch != "" {
		whereClauses = append(whereClauses, "ssd.document @@ websearch_to_tsquery('simple', ?)")
		args = append(args, fullTextSearch)
	}

	if search.Condition != nil {
		builder := NewSeriesQueryBuilder(searchCtx.UserID)
		result := builder.Build(search.Condition)
		if result.WhereClause != "" {
			whereClauses = append(whereClauses, result.WhereClause)
			args = append(args, result.Args...)
		}
		// 收集动态 JOIN（如 bma for release_date）
		dynamicJoins = result.Joins
	}

	return whereClauses, args, dynamicJoins
}

// buildOrderBy 构建排序 (使用 SortBuilder)
func (r *SeriesDtoRepository) buildOrderBy(sorts []model.Sort) string {
	builder := NewSortBuilder()
	return builder.BuildSeriesOrderBy(sorts)
}

func (r *SeriesDtoRepository) buildOrderByWithContext(
	sorts []model.Sort,
	fullTextSearch string,
	joins []JoinClause,
	hasUserReadProgress bool,
) (string, []interface{}) {
	fullTextSearch = strings.TrimSpace(fullTextSearch)
	if len(sorts) == 0 {
		if fullTextSearch == "" {
			return r.buildOrderBy(sorts) + ", s.id ASC", nil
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
			orderClauses = append(orderClauses, "ts_rank(ssd.document, websearch_to_tsquery('simple', ?)) "+relevanceDirection)
			args = append(args, fullTextSearch)
		case "readDate":
			readDateColumn := "bma.release_date"
			if hasUserReadProgress {
				readDateColumn = "rps.most_recent_read_date"
			}
			orderClauses = append(orderClauses, readDateColumn+" "+normalizeSortDirection(sort.Direction))
		case "collection.number":
			alias := findJoinAliasByPrefix(joins, "cs_")
			if alias == "" {
				continue
			}
			orderClauses = append(orderClauses, fmt.Sprintf("%s.number %s", alias, normalizeSortDirection(sort.Direction)))
		default:
			field, ok := SeriesSortableFields[property]
			if !ok {
				continue
			}
			orderClauses = append(orderClauses, field.Column+" "+normalizeSortDirection(sort.Direction))
		}
	}

	if len(orderClauses) == 0 {
		return r.buildOrderBy(nil) + ", s.id ASC", nil
	}

	return " ORDER BY " + strings.Join(orderClauses, ", ") + ", s.id ASC", args
}

// rowToDTO 将行转换为 DTO
func (r *SeriesDtoRepository) rowToDTO(row *seriesRow) repository.SeriesDTO {
	title := nonEmptyStringOrDefault(row.Title, row.Name)
	titleSort := nonEmptyStringOrDefault(row.TitleSort, row.Name)
	status := stringValueOrEmpty(row.Status)

	dto := repository.SeriesDTO{
		ID:                   row.ID,
		LibraryID:            row.LibraryID,
		Name:                 row.Name,
		URL:                  row.URL,
		BookCount:            row.BookCount,
		OneShot:              row.OneShot,
		Deleted:              row.DeletedDate != nil,
		CreatedAt:            row.CreatedAt.Format(time.RFC3339),
		UpdatedAt:            row.UpdatedAt.Format(time.RFC3339),
		FileLastModified:     row.FileLastModified.Format(time.RFC3339),
		Title:                title,
		TitleLock:            boolPtrIsTrue(row.TitleLock),
		TitleSort:            titleSort,
		TitleSortLock:        boolPtrIsTrue(row.TitleSortLock),
		Status:               status,
		StatusLock:           boolPtrIsTrue(row.StatusLock),
		ReadingDirectionLock: boolPtrIsTrue(row.ReadingDirectionLock),
		SummaryLock:          boolPtrIsTrue(row.SummaryLock),
		PublisherLock:        boolPtrIsTrue(row.PublisherLock),
		AgeRatingLock:        boolPtrIsTrue(row.AgeRatingLock),
		LanguageLock:         boolPtrIsTrue(row.LanguageLock),
		GenresLock:           boolPtrIsTrue(row.GenresLock),
		TagsLock:             boolPtrIsTrue(row.TagsLock),
		TotalBookCountLock:   boolPtrIsTrue(row.TotalBookCountLock),
		SharingLabelsLock:    boolPtrIsTrue(row.SharingLabelsLock),
		LinksLock:            boolPtrIsTrue(row.LinksLock),
		AlternateTitlesLock:  boolPtrIsTrue(row.AlternateTitlesLock),
		BooksReadCount:       row.BooksReadCount,
		BooksUnreadCount:     row.BooksUnreadCount,
		BooksInProgressCount: row.BooksInProgressCount,
		TotalBookCount:       row.TotalBookCount,
		AgeRating:            row.AgeRating,
	}

	assignStringFromPtr(row.ReadingDirection, &dto.ReadingDirection)
	assignStringFromPtr(row.Summary, &dto.Summary)
	assignStringFromPtr(row.Publisher, &dto.Publisher)
	assignStringFromPtr(row.Language, &dto.Language)
	assignRFC3339FromPtr(row.MetadataCreatedAt, &dto.MetadataCreatedAt)
	assignRFC3339FromPtr(row.MetadataUpdatedAt, &dto.MetadataUpdatedAt)
	assignRFC3339FromPtr(row.BooksMetadataCreatedAt, &dto.BooksMetadataCreatedAt)
	assignRFC3339FromPtr(row.BooksMetadataUpdatedAt, &dto.BooksMetadataUpdatedAt)
	assignDateFromPtr(row.BooksMetadataReleaseDate, &dto.BooksMetadataReleaseDate)
	assignStringFromPtr(row.BooksMetadataSummary, &dto.BooksMetadataSummary)
	assignStringFromPtr(row.BooksMetadataSummaryNumber, &dto.BooksMetadataSummaryNumber)

	return dto
}

// loadGenresAndTags 加载单个系列的 genres 和 tags
func (r *SeriesDtoRepository) loadGenresAndTags(ctx context.Context, dto *repository.SeriesDTO, seriesID string) error {
	// 1. 加载 series_metadata 的 genres 和 tags
	query := `SELECT genres, tags FROM series_metadata WHERE series_id = ?`
	query = r.db.Rebind(query)

	type metadataJSON struct {
		Genres []byte `db:"genres"`
		Tags   []byte `db:"tags"`
	}

	var meta metadataJSON
	if err := r.db.GetContext(ctx, &meta, query, seriesID); err != nil {
		if err != sql.ErrNoRows {
			return err
		}
	}

	if len(meta.Genres) > 0 {
		_ = json.Unmarshal(meta.Genres, &dto.Genres)
	}
	if len(meta.Tags) > 0 {
		_ = json.Unmarshal(meta.Tags, &dto.Tags)
	}

	// 2. 加载 book_metadata_aggregation_author
	type authorRecord struct {
		Name string `db:"name"`
		Role string `db:"role"`
	}

	var authors []authorRecord
	query = `SELECT name, role FROM book_metadata_aggregation_author WHERE series_id = ?`
	query = r.db.Rebind(query)
	if err := r.db.SelectContext(ctx, &authors, query, seriesID); err != nil {
		return err
	}

	dto.BooksMetadataAuthors = make([]repository.Author, len(authors))
	for i, a := range authors {
		dto.BooksMetadataAuthors[i] = repository.Author{
			Name: a.Name,
			Role: a.Role,
		}
	}

	// 3. 加载 book_metadata_aggregation_tag
	type tagRecord struct {
		Tag string `db:"tag"`
	}

	var tags []tagRecord
	query = `SELECT tag FROM book_metadata_aggregation_tag WHERE series_id = ?`
	query = r.db.Rebind(query)
	if err := r.db.SelectContext(ctx, &tags, query, seriesID); err != nil {
		return err
	}

	dto.BooksMetadataTags = make([]string, len(tags))
	for i, t := range tags {
		dto.BooksMetadataTags[i] = t.Tag
	}

	return nil
}

// batchLoadGenresAndTags 批量加载 genres 和 tags
func (r *SeriesDtoRepository) batchLoadGenresAndTags(ctx context.Context, dtos []repository.SeriesDTO) error {
	if len(dtos) == 0 {
		return nil
	}

	ids := collectSeriesDTOIDs(dtos)

	metadataBySeriesID, err := r.loadBatchSeriesMetadata(ctx, ids)
	if err != nil {
		return err
	}
	applyBatchSeriesMetadata(dtos, metadataBySeriesID)

	authorsBySeriesID, err := r.loadBatchSeriesAuthors(ctx, ids)
	if err != nil {
		return err
	}

	tagsBySeriesID, err := r.loadBatchSeriesTags(ctx, ids)
	if err != nil {
		return err
	}
	applyBatchSeriesAggregations(dtos, authorsBySeriesID, tagsBySeriesID)

	return nil
}

func (r *SeriesDtoRepository) loadBatchSeriesMetadata(ctx context.Context, ids []string) (map[string]seriesMetadataJSONRow, error) {
	query, args, err := sqlx.In(`
		SELECT series_id, genres, tags
		FROM series_metadata
		WHERE series_id IN (?)
	`, ids)
	if err != nil {
		return nil, err
	}

	query = r.db.Rebind(query)

	var metadataRows []seriesMetadataJSONRow
	if err := r.db.SelectContext(ctx, &metadataRows, query, args...); err != nil {
		return nil, err
	}

	metadataBySeriesID := make(map[string]seriesMetadataJSONRow, len(metadataRows))
	for _, row := range metadataRows {
		metadataBySeriesID[row.SeriesID] = row
	}
	return metadataBySeriesID, nil
}

func applyBatchSeriesMetadata(dtos []repository.SeriesDTO, metadataBySeriesID map[string]seriesMetadataJSONRow) {
	for i := range dtos {
		metadataRow, ok := metadataBySeriesID[dtos[i].ID]
		if !ok {
			continue
		}
		if len(metadataRow.Genres) > 0 {
			_ = json.Unmarshal(metadataRow.Genres, &dtos[i].Genres)
		}
		if len(metadataRow.Tags) > 0 {
			_ = json.Unmarshal(metadataRow.Tags, &dtos[i].Tags)
		}
	}
}

func (r *SeriesDtoRepository) loadBatchSeriesAuthors(ctx context.Context, ids []string) (map[string][]repository.Author, error) {
	query, args, err := sqlx.In(`
		SELECT series_id, name, role
		FROM book_metadata_aggregation_author
		WHERE series_id IN (?)
	`, ids)
	if err != nil {
		return nil, err
	}

	query = r.db.Rebind(query)

	var authorRows []seriesAuthorAggregationRow
	if err := r.db.SelectContext(ctx, &authorRows, query, args...); err != nil {
		return nil, err
	}

	authorsBySeriesID := make(map[string][]repository.Author)
	for _, row := range authorRows {
		authorsBySeriesID[row.SeriesID] = append(authorsBySeriesID[row.SeriesID], repository.Author{
			Name: row.Name,
			Role: row.Role,
		})
	}
	return authorsBySeriesID, nil
}

func (r *SeriesDtoRepository) loadBatchSeriesTags(ctx context.Context, ids []string) (map[string][]string, error) {
	query, args, err := sqlx.In(`
		SELECT series_id, tag
		FROM book_metadata_aggregation_tag
		WHERE series_id IN (?)
	`, ids)
	if err != nil {
		return nil, err
	}

	query = r.db.Rebind(query)

	var tagRows []seriesTagAggregationRow
	if err := r.db.SelectContext(ctx, &tagRows, query, args...); err != nil {
		return nil, err
	}

	tagsBySeriesID := make(map[string][]string)
	for _, row := range tagRows {
		tagsBySeriesID[row.SeriesID] = append(tagsBySeriesID[row.SeriesID], row.Tag)
	}
	return tagsBySeriesID, nil
}

func applyBatchSeriesAggregations(dtos []repository.SeriesDTO, authorsBySeriesID map[string][]repository.Author, tagsBySeriesID map[string][]string) {
	for i := range dtos {
		dtos[i].BooksMetadataAuthors = authorsBySeriesID[dtos[i].ID]
		dtos[i].BooksMetadataTags = tagsBySeriesID[dtos[i].ID]
	}
}
