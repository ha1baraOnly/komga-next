package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// ---------------------------------------------------------------------------
// V2 referential queries (upstream ReferentialV2Controller parity)
//
// Value sources are series-level: series tags/genres/sharing labels live on
// series_metadata, book tags and authors are aggregated per series. That is
// exact for library/collection/series scopes, because those always include
// whole series. Read list scopes are the exception: read lists reference
// individual books, so authors and book tags use book-level exact sources,
// mirroring upstream. Series tags and the combined tag union stay series-level
// for read lists — upstream makes the same approximation through its
// SERIES_AND_BOOK_TAG union table.
// ---------------------------------------------------------------------------

// referentialV2Source describes one series-level referential value source.
type referentialV2Source struct {
	selectExpr   string   // distinct value expression, aliased to "value"
	joins        string   // extra joins after the series+series_metadata base
	extraClauses []string // unconditional clauses (e.g. non-empty language)
	searchExpr   string   // expression the search term applies to; empty disables search
	sortDesc     bool
}

func inClause(column string, values []string) (string, []interface{}) {
	placeholders := make([]string, len(values))
	args := make([]interface{}, len(values))
	for i, value := range values {
		placeholders[i] = "?"
		args[i] = value
	}
	return column + " IN (" + strings.Join(placeholders, ",") + ")", args
}

// appendReferentialFilterBy applies the entity filter to the series-level source.
// The library filter is applied explicitly even though the search context already
// intersects requested library IDs: the AND of both is idempotent, and the clause
// keeps the repository correct for programmatic callers that bypass the handler.
func appendReferentialFilterBy(clauses []string, args []interface{}, filterBy *model.FilterBy) ([]string, []interface{}) {
	if filterBy == nil || len(filterBy.IDs) == 0 {
		return clauses, args
	}
	switch filterBy.Type {
	case model.FilterByLibrary:
		clause, clauseArgs := inClause("s.library_id", filterBy.IDs)
		clauses = append(clauses, clause)
		args = append(args, clauseArgs...)
	case model.FilterByCollection:
		clause, clauseArgs := inClause("c.id", filterBy.IDs)
		clauses = append(clauses, fmt.Sprintf("EXISTS (SELECT 1 FROM %s c CROSS JOIN LATERAL jsonb_array_elements_text(%s) AS member(series_id) WHERE %s AND member.series_id = s.id)",
			database.TableCollection, referentialJSONArray("c.series_ids"), clause))
		args = append(args, clauseArgs...)
	case model.FilterBySeries:
		clause, clauseArgs := inClause("s.id", filterBy.IDs)
		clauses = append(clauses, clause)
		args = append(args, clauseArgs...)
	case model.FilterByReadList:
		clause, clauseArgs := inClause("rlb.read_list_id", filterBy.IDs)
		clauses = append(clauses, fmt.Sprintf("EXISTS (SELECT 1 FROM %s rlb JOIN %s rl_book ON rl_book.id = rlb.book_id WHERE %s AND rl_book.series_id = s.id)",
			database.TableReadListBook, database.TableBook, clause))
		args = append(args, clauseArgs...)
	}
	return clauses, args
}

// visibleReferentialPagedValues runs a distinct, visibility-scoped, zero-based
// paged query over a series-level referential source. Values are scanned through
// sql.NullString so numeric projections (years, age ratings) convert transparently.
func (r *ReferentialRepository) visibleReferentialPagedValues(ctx context.Context, searchCtx model.SearchContext, src referentialV2Source, search string, filterBy *model.FilterBy, extraClauses []string, extraArgs []interface{}, page, size int) ([]string, int64, error) {
	clauses := append([]string{}, src.extraClauses...)
	clauses = append(clauses, extraClauses...)
	args := append([]interface{}{}, extraArgs...)
	clauses, args = appendReferentialFilterBy(clauses, args, filterBy)
	if search != "" && src.searchExpr != "" {
		clauses = append(clauses, "LOWER("+src.searchExpr+") LIKE ?")
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	source, args := scopedReferentialSource(searchCtx, src.joins, clauses, args)

	distinct := "SELECT DISTINCT " + src.selectExpr + " AS value" + source
	countQuery := "SELECT COUNT(*) FROM (" + distinct + ") AS distinct_values"
	var total int64
	if err := r.db.GetContext(ctx, &total, r.db.Rebind(countQuery), args...); err != nil {
		return nil, 0, fmt.Errorf("count visible referential values: %w", err)
	}

	direction := "ASC"
	if src.sortDesc {
		direction = "DESC"
	}
	query := distinct + " ORDER BY value " + direction
	if page >= 0 && size > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, size, page*size)
	}
	rows, err := r.db.QueryContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("load visible referential values: %w", err)
	}
	defer rows.Close()
	values := make([]string, 0)
	for rows.Next() {
		var value sql.NullString
		if err := rows.Scan(&value); err != nil {
			return nil, 0, fmt.Errorf("scan visible referential value: %w", err)
		}
		if value.Valid {
			values = append(values, value.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read visible referential values: %w", err)
	}
	return values, total, nil
}

func seriesMetadataColumnSource(selectExpr, searchExpr string, extraClauses ...string) referentialV2Source {
	return referentialV2Source{
		selectExpr:   selectExpr,
		searchExpr:   searchExpr,
		extraClauses: extraClauses,
	}
}

func jsonbArraySource(column, alias, searchExpr string) referentialV2Source {
	return referentialV2Source{
		selectExpr: alias,
		joins:      "CROSS JOIN LATERAL jsonb_array_elements_text(" + referentialJSONArray(column) + ") AS " + alias,
		searchExpr: searchExpr,
	}
}

func (r *ReferentialRepository) FindGenresPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error) {
	return r.visibleReferentialPagedValues(ctx, searchCtx, jsonbArraySource("sm.genres", "genre", "genre"), search, filterBy, nil, nil, page, size)
}

func (r *ReferentialRepository) FindSharingLabelsPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error) {
	return r.visibleReferentialPagedValues(ctx, searchCtx, jsonbArraySource("sm.sharing_labels", "label", "label"), search, filterBy, nil, nil, page, size)
}

func (r *ReferentialRepository) FindLanguagesPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error) {
	src := seriesMetadataColumnSource("sm.language", "sm.language", "sm.language IS NOT NULL", "sm.language != ''")
	return r.visibleReferentialPagedValues(ctx, searchCtx, src, search, filterBy, nil, nil, page, size)
}

func (r *ReferentialRepository) FindPublishersPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error) {
	src := seriesMetadataColumnSource("sm.publisher", "sm.publisher", "sm.publisher IS NOT NULL", "sm.publisher != ''")
	return r.visibleReferentialPagedValues(ctx, searchCtx, src, search, filterBy, nil, nil, page, size)
}

func (r *ReferentialRepository) FindSeriesReleaseYearsPagedWithContext(ctx context.Context, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error) {
	src := referentialV2Source{
		selectExpr:   "EXTRACT(YEAR FROM bma.release_date)::int",
		joins:        fmt.Sprintf("JOIN %s bma ON bma.series_id = s.id", database.TableBookMetadataAggregation),
		extraClauses: []string{"bma.release_date IS NOT NULL"},
		sortDesc:     true,
	}
	return r.visibleReferentialPagedValues(ctx, searchCtx, src, "", filterBy, nil, nil, page, size)
}

func (r *ReferentialRepository) FindAgeRatingsPagedWithContext(ctx context.Context, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]int, int64, error) {
	// Preserve upstream jOOQ behavior: COUNT includes the DISTINCT NULL rating,
	// while the item mapper drops NULL values after SQL paging.
	src := seriesMetadataColumnSource("sm.age_rating", "", nil...)
	values, total, err := r.visibleReferentialPagedValues(ctx, searchCtx, src, "", filterBy, nil, nil, page, size)
	if err != nil {
		return nil, 0, err
	}
	ratings := make([]int, 0, len(values))
	for _, value := range values {
		var rating int
		if _, err := fmt.Sscanf(value, "%d", &rating); err != nil {
			return nil, 0, fmt.Errorf("parse visible age rating %q: %w", value, err)
		}
		ratings = append(ratings, rating)
	}
	return ratings, total, nil
}

// ---------------------------------------------------------------------------
// Tags (include = SERIES | BOOK | BOTH)
// ---------------------------------------------------------------------------

func seriesTagsV2Source() referentialV2Source {
	return jsonbArraySource("sm.tags", "tag", "tag")
}

func bookTagsV2Source() referentialV2Source {
	return referentialV2Source{
		selectExpr: "bmat.tag",
		joins:      fmt.Sprintf("JOIN %s bmat ON bmat.series_id = s.id", database.TableBookMetadataAggregationTag),
		searchExpr: "bmat.tag",
	}
}

// seriesAndBookTagsV2Source unions series tags with per-series aggregated book
// tags inside a lateral subquery, so distinct counting and paging stay in SQL.
func seriesAndBookTagsV2Source() referentialV2Source {
	joins := fmt.Sprintf("CROSS JOIN LATERAL (SELECT series_tag.elem AS tag FROM jsonb_array_elements_text(%s) AS series_tag(elem) UNION SELECT bmat.tag FROM %s bmat WHERE bmat.series_id = s.id) AS tag",
		referentialJSONArray("sm.tags"), database.TableBookMetadataAggregationTag)
	return referentialV2Source{
		selectExpr: "tag",
		joins:      joins,
		searchExpr: "tag",
	}
}

func (r *ReferentialRepository) FindTagsPagedWithContext(ctx context.Context, search string, filterBy *model.FilterBy, include model.FilterTags, searchCtx model.SearchContext, page, size int) ([]string, int64, error) {
	// Read lists reference individual books: book tags are exact at book level,
	// mirroring upstream. Series tags and the union stay series-level, which is
	// the same approximation upstream makes through its SERIES_AND_BOOK_TAG table.
	if include == model.FilterTagsBook && filterBy != nil && filterBy.Type == model.FilterByReadList {
		return r.visibleReadListBookTagsPaged(ctx, search, filterBy.IDs, searchCtx, page, size)
	}
	var src referentialV2Source
	switch include {
	case model.FilterTagsSeries:
		src = seriesTagsV2Source()
	case model.FilterTagsBook:
		src = bookTagsV2Source()
	default:
		src = seriesAndBookTagsV2Source()
	}
	return r.visibleReferentialPagedValues(ctx, searchCtx, src, search, filterBy, nil, nil, page, size)
}

// ---------------------------------------------------------------------------
// Authors / roles / names
// ---------------------------------------------------------------------------

func authorsAggregationSource(selectExpr, searchExpr string) referentialV2Source {
	return referentialV2Source{
		selectExpr: selectExpr,
		joins:      fmt.Sprintf("JOIN %s bmaa ON bmaa.series_id = s.id", database.TableBookMetadataAggregationAuthor),
		searchExpr: searchExpr,
	}
}

func useBookLevelAuthors(filterBy *model.FilterBy) bool {
	return filterBy != nil && filterBy.Type == model.FilterByReadList
}

func (r *ReferentialRepository) FindAuthorsPagedWithContext(ctx context.Context, search, role string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error) {
	if useBookLevelAuthors(filterBy) {
		return r.visibleReadListAuthorsPaged(ctx, search, role, filterBy.IDs, searchCtx, page, size)
	}
	scopeClauses, scopeArgs := appendReferentialFilterBy(nil, nil, filterBy)
	return r.visibleAuthors(ctx, search, role, scopeClauses, scopeArgs, searchCtx, page, size)
}

func (r *ReferentialRepository) FindAuthorRolesPagedWithContext(ctx context.Context, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error) {
	if useBookLevelAuthors(filterBy) {
		return r.visibleReadListAuthorStringsPaged(ctx, "", "", filterBy.IDs, searchCtx, "role", page, size)
	}
	return r.visibleReferentialPagedValues(ctx, searchCtx, authorsAggregationSource("bmaa.role", ""), "", filterBy, nil, nil, page, size)
}

func (r *ReferentialRepository) FindAuthorNamesPagedWithContext(ctx context.Context, search, role string, filterBy *model.FilterBy, searchCtx model.SearchContext, page, size int) ([]string, int64, error) {
	if useBookLevelAuthors(filterBy) {
		return r.visibleReadListAuthorStringsPaged(ctx, search, role, filterBy.IDs, searchCtx, "name", page, size)
	}
	var extraClauses []string
	var extraArgs []interface{}
	if role != "" {
		extraClauses = append(extraClauses, "bmaa.role = ?")
		extraArgs = append(extraArgs, role)
	}
	return r.visibleReferentialPagedValues(ctx, searchCtx, authorsAggregationSource("bmaa.name", "bmaa.name"), search, filterBy, extraClauses, extraArgs, page, size)
}

// ---------------------------------------------------------------------------
// Book-level exact read list sources
// ---------------------------------------------------------------------------

// readListBookSource builds the shared book-level source joining read list
// membership with series visibility.
func readListBookSource(readListIDs []string, searchCtx model.SearchContext, joins string, clauses []string, args []interface{}) (string, []interface{}) {
	readListClause, readListArgs := inClause("rb.read_list_id", readListIDs)
	clauses = append([]string{readListClause}, clauses...)
	args = append(append([]interface{}{}, readListArgs...), args...)
	clauses, args = appendVisibilityFilter(clauses, args, "s.library_id", "sm", searchCtx)
	source := fmt.Sprintf(" FROM %s bm JOIN %s b ON b.id = bm.book_id JOIN %s s ON s.id = b.series_id LEFT JOIN %s sm ON sm.series_id = s.id JOIN %s rb ON rb.book_id = b.id %s",
		database.TableBookMetadata, database.TableBook, database.TableSeries, database.TableSeriesMetadata, database.TableReadListBook, joins)
	if len(clauses) > 0 {
		source += " WHERE " + strings.Join(clauses, " AND ")
	}
	return source, args
}

func (r *ReferentialRepository) visibleReadListBookTagsPaged(ctx context.Context, search string, readListIDs []string, searchCtx model.SearchContext, page, size int) ([]string, int64, error) {
	var clauses []string
	var args []interface{}
	if search != "" {
		clauses = append(clauses, "LOWER(tag) LIKE ?")
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	joins := "CROSS JOIN LATERAL jsonb_array_elements_text(" + referentialJSONArray("bm.tags") + ") AS tag"
	source, args := readListBookSource(readListIDs, searchCtx, joins, clauses, args)
	return r.pagedStringsFromSource(ctx, "tag", source, args, "ASC", page, size, "read list book tags")
}

func (r *ReferentialRepository) visibleReadListAuthorsPaged(ctx context.Context, search, role string, readListIDs []string, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error) {
	clauses, args := readListAuthorClauses(search, role)
	joins := "CROSS JOIN LATERAL jsonb_array_elements(" + referentialJSONArray("bm.authors") + ") AS author_elem"
	source, args := readListBookSource(readListIDs, searchCtx, joins, clauses, args)
	projection := "author_elem->>'name' AS name, author_elem->>'role' AS role"

	countQuery := "SELECT COUNT(*) FROM (SELECT DISTINCT " + projection + source + ") AS scoped_authors"
	var total int64
	if err := r.db.GetContext(ctx, &total, r.db.Rebind(countQuery), args...); err != nil {
		return nil, 0, fmt.Errorf("count visible read list authors: %w", err)
	}

	query := "SELECT DISTINCT " + projection + source + " ORDER BY name ASC, role ASC"
	if page >= 0 && size > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, size, page*size)
	}
	authors := make([]model.Author, 0)
	if err := r.db.SelectContext(ctx, &authors, r.db.Rebind(query), args...); err != nil {
		return nil, 0, fmt.Errorf("load visible read list authors: %w", err)
	}
	return authors, total, nil
}

func readListAuthorClauses(search, role string) ([]string, []interface{}) {
	var clauses []string
	var args []interface{}
	if search != "" {
		clauses = append(clauses, "LOWER(author_elem->>'name') LIKE ?")
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	if role != "" {
		clauses = append(clauses, "author_elem->>'role' = ?")
		args = append(args, role)
	}
	return clauses, args
}

// visibleReadListAuthorStringsPaged serves roles (projection "role") and names
// (projection "name") from the book-level exact read list source.
func (r *ReferentialRepository) visibleReadListAuthorStringsPaged(ctx context.Context, search, role string, readListIDs []string, searchCtx model.SearchContext, projectionField string, page, size int) ([]string, int64, error) {
	clauses, args := readListAuthorClauses(search, role)
	joins := "CROSS JOIN LATERAL jsonb_array_elements(" + referentialJSONArray("bm.authors") + ") AS author_elem"
	source, args := readListBookSource(readListIDs, searchCtx, joins, clauses, args)
	projection := "author_elem->>'" + projectionField + "'"
	return r.pagedStringsFromSource(ctx, projection, source, args, "ASC", page, size, "read list author "+projectionField+"s")
}

// pagedStringsFromSource runs a distinct paged string query over a fully built
// source fragment. Values scan through sql.NullString for numeric tolerance.
func (r *ReferentialRepository) pagedStringsFromSource(ctx context.Context, projection, source string, args []interface{}, direction string, page, size int, label string) ([]string, int64, error) {
	distinct := "SELECT DISTINCT " + projection + " AS value" + source
	countQuery := "SELECT COUNT(*) FROM (" + distinct + ") AS distinct_values"
	var total int64
	if err := r.db.GetContext(ctx, &total, r.db.Rebind(countQuery), args...); err != nil {
		return nil, 0, fmt.Errorf("count visible %s: %w", label, err)
	}

	query := distinct + " ORDER BY value " + direction
	if page >= 0 && size > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, size, page*size)
	}
	rows, err := r.db.QueryContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("load visible %s: %w", label, err)
	}
	defer rows.Close()
	values := make([]string, 0)
	for rows.Next() {
		var value sql.NullString
		if err := rows.Scan(&value); err != nil {
			return nil, 0, fmt.Errorf("scan visible %s: %w", label, err)
		}
		if value.Valid {
			values = append(values, value.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read visible %s: %w", label, err)
	}
	return values, total, nil
}
