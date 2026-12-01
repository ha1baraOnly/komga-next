package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// Visibility is applied to each source series before DISTINCT, COUNT or paging.
func scopedReferentialSource(searchCtx model.SearchContext, joins string, clauses []string, args []interface{}) (string, []interface{}) {
	clauses, args = appendVisibilityFilter(clauses, args, "s.library_id", "sm", searchCtx)
	source := fmt.Sprintf(" FROM %s s LEFT JOIN %s sm ON sm.series_id = s.id %s",
		database.TableSeries, database.TableSeriesMetadata, joins)
	if len(clauses) > 0 {
		source += " WHERE " + strings.Join(clauses, " AND ")
	}
	return source, args
}

func referentialJSONArray(column string) string {
	return fmt.Sprintf("COALESCE(NULLIF(convert_from(%s, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)", column)
}

func referentialCollectionClause() string {
	return fmt.Sprintf("EXISTS (SELECT 1 FROM %s c CROSS JOIN LATERAL jsonb_array_elements_text(%s) AS member(series_id) WHERE c.id = ? AND member.series_id = s.id)",
		database.TableCollection, referentialJSONArray("c.series_ids"))
}

func (r *ReferentialRepository) FindAllAuthorsWithContext(ctx context.Context, search, role string, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error) {
	return r.visibleAuthors(ctx, search, role, nil, nil, searchCtx, page, size)
}

// visibleAuthors aggregates authors per series (exact for collection/series scopes,
// which both include whole series). scopeClauses restrict the source series set.
func (r *ReferentialRepository) visibleAuthors(ctx context.Context, search, role string, scopeClauses []string, scopeArgs []interface{}, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error) {
	clauses := append([]string{}, scopeClauses...)
	args := append([]interface{}{}, scopeArgs...)
	if search != "" {
		clauses = append(clauses, "LOWER(bma.name) LIKE ?")
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	if role != "" {
		clauses = append(clauses, "bma.role = ?")
		args = append(args, role)
	}
	joins := fmt.Sprintf("JOIN %s bma ON bma.series_id = s.id", database.TableBookMetadataAggregationAuthor)
	source, args := scopedReferentialSource(searchCtx, joins, clauses, args)
	countQuery := "SELECT COUNT(DISTINCT (bma.name, bma.role))" + source
	var total int64
	if err := r.db.GetContext(ctx, &total, r.db.Rebind(countQuery), args...); err != nil {
		return nil, 0, fmt.Errorf("count visible authors: %w", err)
	}

	query := "SELECT DISTINCT bma.name, bma.role" + source + " ORDER BY bma.name ASC, bma.role ASC"
	if page >= 0 && size > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, size, page*size)
	}
	authors := make([]model.Author, 0)
	if err := r.db.SelectContext(ctx, &authors, r.db.Rebind(query), args...); err != nil {
		return nil, 0, fmt.Errorf("load visible authors: %w", err)
	}
	return authors, total, nil
}

func (r *ReferentialRepository) FindAllAuthorNamesWithContext(ctx context.Context, search string, searchCtx model.SearchContext) ([]string, error) {
	var clauses []string
	var args []interface{}
	if search != "" {
		clauses = append(clauses, "LOWER(bma.name) LIKE ?")
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	joins := fmt.Sprintf("JOIN %s bma ON bma.series_id = s.id", database.TableBookMetadataAggregationAuthor)
	return r.visibleReferentialStrings(ctx, searchCtx, "bma.name", joins, clauses, args)
}

func (r *ReferentialRepository) FindAllAuthorRolesWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	joins := fmt.Sprintf("JOIN %s bma ON bma.series_id = s.id", database.TableBookMetadataAggregationAuthor)
	return r.visibleReferentialStrings(ctx, searchCtx, "bma.role", joins, nil, nil)
}

func (r *ReferentialRepository) FindAllGenresWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	joins := "CROSS JOIN LATERAL jsonb_array_elements_text(" + referentialJSONArray("sm.genres") + ") AS genre"
	return r.visibleReferentialStrings(ctx, searchCtx, "genre", joins, nil, nil)
}

func (r *ReferentialRepository) FindAllSeriesTagsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	joins := "CROSS JOIN LATERAL jsonb_array_elements_text(" + referentialJSONArray("sm.tags") + ") AS tag"
	return r.visibleReferentialStrings(ctx, searchCtx, "tag", joins, nil, nil)
}

func (r *ReferentialRepository) FindAllBookTagsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	joins := fmt.Sprintf("JOIN %s bmat ON bmat.series_id = s.id", database.TableBookMetadataAggregationTag)
	return r.visibleReferentialStrings(ctx, searchCtx, "bmat.tag", joins, nil, nil)
}

func (r *ReferentialRepository) FindAllSeriesAndBookTagsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	seriesTags, err := r.FindAllSeriesTagsWithContext(ctx, searchCtx)
	if err != nil {
		return nil, err
	}
	bookTags, err := r.FindAllBookTagsWithContext(ctx, searchCtx)
	if err != nil {
		return nil, err
	}
	tagSet := make(map[string]bool, len(seriesTags)+len(bookTags))
	for _, tag := range seriesTags {
		tagSet[tag] = true
	}
	for _, tag := range bookTags {
		tagSet[tag] = true
	}
	tags := make([]string, 0, len(tagSet))
	for tag := range tagSet {
		tags = append(tags, tag)
	}
	return tags, nil
}

func (r *ReferentialRepository) FindAllLanguagesWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	return r.visibleReferentialStrings(ctx, searchCtx, "sm.language", "", []string{"sm.language IS NOT NULL", "sm.language != ''"}, nil)
}

func (r *ReferentialRepository) FindAllPublishersWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	return r.visibleReferentialStrings(ctx, searchCtx, "sm.publisher", "", []string{"sm.publisher IS NOT NULL", "sm.publisher != ''"}, nil)
}

func (r *ReferentialRepository) FindAllSharingLabelsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	joins := "CROSS JOIN LATERAL jsonb_array_elements_text(" + referentialJSONArray("sm.sharing_labels") + ") AS label"
	return r.visibleReferentialStrings(ctx, searchCtx, "label", joins, nil, nil)
}

// Projection and joins are static fragments from the methods above.
func (r *ReferentialRepository) visibleReferentialStrings(ctx context.Context, searchCtx model.SearchContext, projection, joins string, clauses []string, args []interface{}) ([]string, error) {
	source, args := scopedReferentialSource(searchCtx, joins, clauses, args)
	query := "SELECT DISTINCT " + projection + source + " ORDER BY " + projection + " ASC"
	values := make([]string, 0)
	if err := r.db.SelectContext(ctx, &values, r.db.Rebind(query), args...); err != nil {
		return nil, fmt.Errorf("load visible referential values: %w", err)
	}
	return values, nil
}

func (r *ReferentialRepository) FindAllAgeRatingsWithContext(ctx context.Context, searchCtx model.SearchContext) ([]*int, error) {
	return r.visibleReferentialAgeRatings(ctx, searchCtx, "", nil)
}

func (r *ReferentialRepository) FindAllAgeRatingsByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]*int, error) {
	return r.visibleReferentialAgeRatings(ctx, searchCtx, referentialCollectionClause(), []interface{}{collectionID})
}

func (r *ReferentialRepository) visibleReferentialAgeRatings(ctx context.Context, searchCtx model.SearchContext, collectionClause string, args []interface{}) ([]*int, error) {
	var clauses []string
	if collectionClause != "" {
		clauses = append(clauses, collectionClause)
	}
	source, args := scopedReferentialSource(searchCtx, "", clauses, args)
	query := "SELECT DISTINCT sm.age_rating" + source + " ORDER BY sm.age_rating ASC"
	rows, err := r.db.QueryContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return nil, fmt.Errorf("load visible age ratings: %w", err)
	}
	defer rows.Close()
	ratings := make([]*int, 0)
	for rows.Next() {
		var rating *int
		if err := rows.Scan(&rating); err != nil {
			return nil, fmt.Errorf("scan visible age rating: %w", err)
		}
		ratings = append(ratings, rating)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read visible age ratings: %w", err)
	}
	return ratings, nil
}

func (r *ReferentialRepository) FindAllSeriesReleaseDatesWithContext(ctx context.Context, searchCtx model.SearchContext) ([]time.Time, error) {
	return r.visibleReferentialReleaseDates(ctx, searchCtx, nil, nil)
}

func (r *ReferentialRepository) FindAllSeriesReleaseDatesByLibrariesWithContext(ctx context.Context, targetLibraryIDs []string, searchCtx model.SearchContext) ([]time.Time, error) {
	clauses, args := appendLibraryIDFilter(nil, nil, "s.library_id", targetLibraryIDs)
	return r.visibleReferentialReleaseDates(ctx, searchCtx, clauses, args)
}

func (r *ReferentialRepository) FindAllSeriesReleaseDatesByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]time.Time, error) {
	return r.visibleReferentialReleaseDates(ctx, searchCtx, []string{referentialCollectionClause()}, []interface{}{collectionID})
}

func (r *ReferentialRepository) visibleReferentialReleaseDates(ctx context.Context, searchCtx model.SearchContext, clauses []string, args []interface{}) ([]time.Time, error) {
	clauses = append(clauses, "bma.release_date IS NOT NULL")
	joins := fmt.Sprintf("JOIN %s bma ON bma.series_id = s.id", database.TableBookMetadataAggregation)
	source, args := scopedReferentialSource(searchCtx, joins, clauses, args)
	query := "SELECT DISTINCT bma.release_date" + source + " ORDER BY bma.release_date DESC"
	dates := make([]time.Time, 0)
	if err := r.db.SelectContext(ctx, &dates, r.db.Rebind(query), args...); err != nil {
		return nil, fmt.Errorf("load visible release dates: %w", err)
	}
	return dates, nil
}

// ---------------------------------------------------------------------------
// Collection-scoped series metadata (exact: collections contain whole series)
// ---------------------------------------------------------------------------

func (r *ReferentialRepository) FindAllGenresByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error) {
	joins := "CROSS JOIN LATERAL jsonb_array_elements_text(" + referentialJSONArray("sm.genres") + ") AS genre"
	return r.visibleReferentialStrings(ctx, searchCtx, "genre", joins, []string{referentialCollectionClause()}, []interface{}{collectionID})
}

func (r *ReferentialRepository) FindAllSeriesAndBookTagsByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error) {
	seriesTagJoins := "CROSS JOIN LATERAL jsonb_array_elements_text(" + referentialJSONArray("sm.tags") + ") AS tag"
	seriesTags, err := r.visibleReferentialStrings(ctx, searchCtx, "tag", seriesTagJoins, []string{referentialCollectionClause()}, []interface{}{collectionID})
	if err != nil {
		return nil, err
	}
	bookTagJoins := fmt.Sprintf("JOIN %s bmat ON bmat.series_id = s.id", database.TableBookMetadataAggregationTag)
	bookTags, err := r.visibleReferentialStrings(ctx, searchCtx, "bmat.tag", bookTagJoins, []string{referentialCollectionClause()}, []interface{}{collectionID})
	if err != nil {
		return nil, err
	}
	tagSet := make(map[string]bool, len(seriesTags)+len(bookTags))
	for _, tag := range seriesTags {
		tagSet[tag] = true
	}
	for _, tag := range bookTags {
		tagSet[tag] = true
	}
	tags := make([]string, 0, len(tagSet))
	for tag := range tagSet {
		tags = append(tags, tag)
	}
	return tags, nil
}

func (r *ReferentialRepository) FindAllLanguagesByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error) {
	clauses := []string{referentialCollectionClause(), "sm.language IS NOT NULL", "sm.language != ''"}
	return r.visibleReferentialStrings(ctx, searchCtx, "sm.language", "", clauses, []interface{}{collectionID})
}

func (r *ReferentialRepository) FindAllPublishersByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error) {
	clauses := []string{referentialCollectionClause(), "sm.publisher IS NOT NULL", "sm.publisher != ''"}
	return r.visibleReferentialStrings(ctx, searchCtx, "sm.publisher", "", clauses, []interface{}{collectionID})
}

func (r *ReferentialRepository) FindAllSharingLabelsByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error) {
	joins := "CROSS JOIN LATERAL jsonb_array_elements_text(" + referentialJSONArray("sm.sharing_labels") + ") AS label"
	return r.visibleReferentialStrings(ctx, searchCtx, "label", joins, []string{referentialCollectionClause()}, []interface{}{collectionID})
}

func (r *ReferentialRepository) FindAllAuthorsByCollectionWithContext(ctx context.Context, search, role string, collectionID string, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error) {
	return r.visibleAuthors(ctx, search, role, []string{referentialCollectionClause()}, []interface{}{collectionID}, searchCtx, page, size)
}

func (r *ReferentialRepository) FindAllBookTagsByCollectionWithContext(ctx context.Context, collectionID string, searchCtx model.SearchContext) ([]string, error) {
	joins := fmt.Sprintf("JOIN %s bmat ON bmat.series_id = s.id", database.TableBookMetadataAggregationTag)
	return r.visibleReferentialStrings(ctx, searchCtx, "bmat.tag", joins, []string{referentialCollectionClause()}, []interface{}{collectionID})
}

// ---------------------------------------------------------------------------
// Series-scoped book metadata (exact: aggregation tables are per-series)
// ---------------------------------------------------------------------------

func (r *ReferentialRepository) FindAllBookTagsBySeriesWithContext(ctx context.Context, seriesID string, searchCtx model.SearchContext) ([]string, error) {
	joins := fmt.Sprintf("JOIN %s bmat ON bmat.series_id = s.id", database.TableBookMetadataAggregationTag)
	return r.visibleReferentialStrings(ctx, searchCtx, "bmat.tag", joins, []string{"s.id = ?"}, []interface{}{seriesID})
}

func (r *ReferentialRepository) FindAllAuthorsBySeriesWithContext(ctx context.Context, search, role string, seriesID string, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error) {
	return r.visibleAuthors(ctx, search, role, []string{"s.id = ?"}, []interface{}{seriesID}, searchCtx, page, size)
}

// ---------------------------------------------------------------------------
// Read-list-scoped book metadata (book-level precise: read lists reference
// individual books, so series-level aggregation would over-include)
// ---------------------------------------------------------------------------

func readListVisibilityClauses(readListID string, searchCtx model.SearchContext) ([]string, []interface{}) {
	clauses := []string{"rb.read_list_id = ?"}
	args := []interface{}{readListID}
	return appendVisibilityFilter(clauses, args, "s.library_id", "sm", searchCtx)
}

func (r *ReferentialRepository) FindAllBookTagsByReadListWithContext(ctx context.Context, readListID string, searchCtx model.SearchContext) ([]string, error) {
	source := fmt.Sprintf(" FROM %s bm CROSS JOIN LATERAL jsonb_array_elements_text(%s) AS tag JOIN %s b ON b.id = bm.book_id JOIN %s s ON s.id = b.series_id LEFT JOIN %s sm ON sm.series_id = s.id JOIN %s rb ON rb.book_id = b.id",
		database.TableBookMetadata, referentialJSONArray("bm.tags"), database.TableBook, database.TableSeries, database.TableSeriesMetadata, database.TableReadListBook)
	clauses, args := readListVisibilityClauses(readListID, searchCtx)
	query := "SELECT DISTINCT tag" + source + " WHERE " + strings.Join(clauses, " AND ") + " ORDER BY tag ASC"
	values := make([]string, 0)
	if err := r.db.SelectContext(ctx, &values, r.db.Rebind(query), args...); err != nil {
		return nil, fmt.Errorf("load visible read list book tags: %w", err)
	}
	return values, nil
}

func (r *ReferentialRepository) FindAllAuthorsByReadListWithContext(ctx context.Context, search, role string, readListID string, searchCtx model.SearchContext, page, size int) ([]model.Author, int64, error) {
	source := fmt.Sprintf(" FROM %s bm CROSS JOIN LATERAL jsonb_array_elements(%s) AS author_elem JOIN %s b ON b.id = bm.book_id JOIN %s s ON s.id = b.series_id LEFT JOIN %s sm ON sm.series_id = s.id JOIN %s rb ON rb.book_id = b.id",
		database.TableBookMetadata, referentialJSONArray("bm.authors"), database.TableBook, database.TableSeries, database.TableSeriesMetadata, database.TableReadListBook)
	clauses, args := readListVisibilityClauses(readListID, searchCtx)
	if search != "" {
		clauses = append(clauses, "LOWER(author_elem->>'name') LIKE ?")
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	if role != "" {
		clauses = append(clauses, "author_elem->>'role' = ?")
		args = append(args, role)
	}
	where := " WHERE " + strings.Join(clauses, " AND ")
	projection := "author_elem->>'name' AS name, author_elem->>'role' AS role"

	countQuery := "SELECT COUNT(*) FROM (SELECT DISTINCT " + projection + source + where + ") AS scoped_authors"
	var total int64
	if err := r.db.GetContext(ctx, &total, r.db.Rebind(countQuery), args...); err != nil {
		return nil, 0, fmt.Errorf("count visible read list authors: %w", err)
	}

	query := "SELECT DISTINCT " + projection + source + where + " ORDER BY name ASC, role ASC"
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
