package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/jmoiron/sqlx"
)

var (
	_ repository.ReadListVisibilityRepository   = (*ReadListRepositoryImpl)(nil)
	_ repository.CollectionVisibilityRepository = (*CollectionRepositoryImpl)(nil)
)

// The aliases passed to these helpers are trusted repository SQL fragments.
func readListMembersSQL(alias string) string {
	return `SELECT rlb.book_id, rlb.number::bigint AS number
		FROM readlist_book rlb WHERE rlb.read_list_id = ` + alias + `.id
		UNION ALL
		SELECT legacy.book_id, legacy.ordinality - 1 AS number
		FROM jsonb_array_elements_text(` + membershipJSONSQL(alias+`.book_ids`) + `)
			WITH ORDINALITY AS legacy(book_id, ordinality)
		WHERE NOT EXISTS (SELECT 1 FROM readlist_book canonical WHERE canonical.read_list_id = ` + alias + `.id)`
}

func collectionMembersSQL(alias string) string {
	return `SELECT member.series_id, member.ordinality - 1 AS number
		FROM jsonb_array_elements_text(` + membershipJSONSQL(alias+`.series_ids`) + `)
			WITH ORDINALITY AS member(series_id, ordinality)`
}

func membershipJSONSQL(column string) string {
	return `COALESCE(NULLIF(NULLIF(convert_from(` + column + `, 'UTF8'), '')::jsonb, 'null'::jsonb), '[]'::jsonb)`
}

const readListMemberJoins = `JOIN book b ON b.id = member.book_id
	LEFT JOIN series_metadata sm ON sm.series_id = b.series_id`

const collectionMemberJoins = `JOIN series s ON s.id = member.series_id
	LEFT JOIN series_metadata sm ON sm.series_id = s.id`

func containerVisibilityPredicate(members, joins, libraryColumn string, scope model.SearchContext, belongsLibraryIDs []string) (string, []interface{}) {
	clauses, args := appendVisibilityFilter(nil, nil, libraryColumn, "sm", scope)
	if len(belongsLibraryIDs) > 0 {
		clauses, args = appendLibraryIDFilter(clauses, args, libraryColumn, belongsLibraryIDs)
	}
	// Both scope and belongs filters apply to this one member, preventing hidden-library enumeration.
	predicate := `EXISTS (SELECT 1 FROM LATERAL (` + members + `) member ` + joins + ` WHERE ` + visibilityConjunction(clauses) + `)`
	if scope.LibraryIDs == nil && len(belongsLibraryIDs) == 0 && scope.Restrictions.IsContentAllowed(nil, nil) {
		predicate = `(` + predicate + ` OR NOT EXISTS (SELECT 1 FROM LATERAL (` + members + `) member))`
	}
	return predicate, args
}

func visibilityConjunction(clauses []string) string {
	if len(clauses) == 0 {
		return "TRUE"
	}
	return strings.Join(clauses, " AND ")
}

func appendContainerSearch(clauses []string, args []interface{}, alias, search string) ([]string, []interface{}) {
	if search != "" {
		clauses = append(clauses, alias+`.name ILIKE ?`)
		args = append(args, "%"+search+"%")
	}
	return clauses, args
}

func appendContainerPage(query string, args []interface{}, page, size int) (string, []interface{}) {
	if size <= 0 {
		return query, args
	}
	if page < 0 {
		page = 0
	}
	return query + ` LIMIT ? OFFSET ?`, append(args, size, int64(page)*int64(size))
}

func (r *ReadListRepositoryImpl) FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.ReadList, error) {
	if strings.TrimSpace(scope.UserID) == "" {
		return nil, model.ErrAuthorizationUnavailable
	}
	predicate, args := containerVisibilityPredicate(readListMembersSQL("rl"), readListMemberJoins, "b.library_id", scope, nil)
	args = append(args, id)
	lists, err := r.queryVisibleReadLists(ctx, []string{predicate, "rl.id = ?"}, args, 0, 0, scope)
	if err != nil {
		return nil, err
	}
	if len(lists) == 0 {
		return nil, model.ErrReadListNotFound
	}
	return lists[0], nil
}

func (r *ReadListRepositoryImpl) FindAllVisible(ctx context.Context, search string, page, size int, scope model.SearchContext, belongsLibraryIDs []string) ([]*model.ReadList, int64, error) {
	if strings.TrimSpace(scope.UserID) == "" {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	predicate, args := containerVisibilityPredicate(readListMembersSQL("rl"), readListMemberJoins, "b.library_id", scope, belongsLibraryIDs)
	clauses, args := appendContainerSearch([]string{predicate}, args, "rl", search)
	var total int64
	query := r.database.Rebind(`SELECT COUNT(*) FROM readlist rl WHERE ` + visibilityConjunction(clauses))
	if err := r.database.GetContext(ctx, &total, query, args...); err != nil {
		return nil, 0, fmt.Errorf("count visible read lists: %w", err)
	}
	lists, err := r.queryVisibleReadLists(ctx, clauses, args, page, size, scope)
	if err != nil {
		return nil, 0, err
	}
	return lists, total, nil
}

func (r *ReadListRepositoryImpl) FindVisibleByBookID(ctx context.Context, bookID string, scope model.SearchContext) ([]*model.ReadList, error) {
	if err := requireVisibleContainerSource(ctx, r.database, "book", bookID, scope); err != nil {
		return nil, err
	}
	predicate, args := containerVisibilityPredicate(readListMembersSQL("rl"), readListMemberJoins, "b.library_id", scope, nil)
	clauses := []string{predicate, `EXISTS (SELECT 1 FROM LATERAL (` + readListMembersSQL("rl") + `) member WHERE member.book_id = ?)`}
	return r.queryVisibleReadLists(ctx, clauses, append(args, bookID), 0, 0, scope)
}

func (r *ReadListRepositoryImpl) queryVisibleReadLists(ctx context.Context, clauses []string, args []interface{}, page, size int, scope model.SearchContext) ([]*model.ReadList, error) {
	query := `SELECT rl.* FROM readlist rl WHERE ` + visibilityConjunction(clauses) + ` ORDER BY rl.name, rl.id`
	query, args = appendContainerPage(query, args, page, size)
	lists := make([]*model.ReadList, 0)
	if err := r.database.SelectContext(ctx, &lists, r.database.Rebind(query), args...); err != nil {
		return nil, fmt.Errorf("find visible read lists: %w", err)
	}
	if err := r.projectVisibleReadListBooks(ctx, lists, scope); err != nil {
		return nil, err
	}
	return lists, nil
}

type visibleReadListMember struct {
	ReadListID string `db:"read_list_id"`
	BookID     string `db:"book_id"`
	Number     int    `db:"number"`
	Visible    bool   `db:"visible"`
}

func (r *ReadListRepositoryImpl) projectVisibleReadListBooks(ctx context.Context, lists []*model.ReadList, scope model.SearchContext) error {
	if len(lists) == 0 {
		return nil
	}
	clauses, args := appendVisibilityFilter([]string{"b.id IS NOT NULL"}, nil, "b.library_id", "sm", scope)
	ids := make([]string, 0, len(lists))
	for _, list := range lists {
		ids = append(ids, list.ID)
	}
	query := `SELECT rl.id AS read_list_id, member.book_id, member.number,
		CASE WHEN ` + visibilityConjunction(clauses) + ` THEN TRUE ELSE FALSE END AS visible
		FROM readlist rl CROSS JOIN LATERAL (` + readListMembersSQL("rl") + `) member
		LEFT JOIN book b ON b.id = member.book_id
		LEFT JOIN series_metadata sm ON sm.series_id = b.series_id
		WHERE rl.id IN (` + containerIDPlaceholders(ids, &args) + `)
		ORDER BY rl.id, member.number, member.book_id`
	var members []visibleReadListMember
	if err := r.database.SelectContext(ctx, &members, r.database.Rebind(query), args...); err != nil {
		return fmt.Errorf("project visible read list books: %w", err)
	}
	byID := make(map[string][]visibleReadListMember, len(lists))
	for _, member := range members {
		byID[member.ReadListID] = append(byID[member.ReadListID], member)
	}
	for i, list := range lists {
		projection := *list
		projection.BookIDs = make(model.StringSlice, 0, len(byID[list.ID]))
		projection.BookNumbers = make([]int, 0, len(byID[list.ID]))
		for _, member := range byID[list.ID] {
			if member.Visible {
				projection.BookIDs = append(projection.BookIDs, member.BookID)
				projection.BookNumbers = append(projection.BookNumbers, member.Number)
			}
		}
		projection.Filtered = len(projection.BookIDs) != len(byID[list.ID])
		lists[i] = &projection
	}
	return nil
}

func containerIDPlaceholders(ids []string, args *[]interface{}) string {
	placeholders := make([]string, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		*args = append(*args, id)
	}
	return strings.Join(placeholders, ",")
}

func (r *CollectionRepositoryImpl) FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.SeriesCollection, error) {
	if strings.TrimSpace(scope.UserID) == "" {
		return nil, model.ErrAuthorizationUnavailable
	}
	predicate, args := containerVisibilityPredicate(collectionMembersSQL("c"), collectionMemberJoins, "s.library_id", scope, nil)
	lists, err := r.queryVisibleCollections(ctx, []string{predicate, "c.id = ?"}, append(args, id), 0, 0, scope)
	if err != nil {
		return nil, err
	}
	if len(lists) == 0 {
		return nil, model.ErrCollectionNotFound
	}
	return lists[0], nil
}

func (r *CollectionRepositoryImpl) FindAllVisible(ctx context.Context, search string, page, size int, scope model.SearchContext, belongsLibraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	if strings.TrimSpace(scope.UserID) == "" {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	predicate, args := containerVisibilityPredicate(collectionMembersSQL("c"), collectionMemberJoins, "s.library_id", scope, belongsLibraryIDs)
	clauses, args := appendContainerSearch([]string{predicate}, args, "c", search)
	var total int64
	query := r.database.Rebind(`SELECT COUNT(*) FROM collection c WHERE ` + visibilityConjunction(clauses))
	if err := r.database.GetContext(ctx, &total, query, args...); err != nil {
		return nil, 0, fmt.Errorf("count visible collections: %w", err)
	}
	collections, err := r.queryVisibleCollections(ctx, clauses, args, page, size, scope)
	if err != nil {
		return nil, 0, err
	}
	return collections, total, nil
}

func (r *CollectionRepositoryImpl) FindVisibleBySeriesID(ctx context.Context, seriesID string, scope model.SearchContext) ([]*model.SeriesCollection, error) {
	if err := requireVisibleContainerSource(ctx, r.database, "series", seriesID, scope); err != nil {
		return nil, err
	}
	predicate, args := containerVisibilityPredicate(collectionMembersSQL("c"), collectionMemberJoins, "s.library_id", scope, nil)
	clauses := []string{predicate, `EXISTS (SELECT 1 FROM LATERAL (` + collectionMembersSQL("c") + `) member WHERE member.series_id = ?)`}
	return r.queryVisibleCollections(ctx, clauses, append(args, seriesID), 0, 0, scope)
}

func (r *CollectionRepositoryImpl) queryVisibleCollections(ctx context.Context, clauses []string, args []interface{}, page, size int, scope model.SearchContext) ([]*model.SeriesCollection, error) {
	query := `SELECT c.* FROM collection c WHERE ` + visibilityConjunction(clauses) + ` ORDER BY c.name, c.id`
	query, args = appendContainerPage(query, args, page, size)
	collections := make([]*model.SeriesCollection, 0)
	if err := r.database.SelectContext(ctx, &collections, r.database.Rebind(query), args...); err != nil {
		return nil, fmt.Errorf("find visible collections: %w", err)
	}
	if err := r.projectVisibleCollectionSeries(ctx, collections, scope); err != nil {
		return nil, err
	}
	return collections, nil
}

type visibleCollectionMember struct {
	CollectionID string `db:"collection_id"`
	SeriesID     string `db:"series_id"`
	Visible      bool   `db:"visible"`
}

func (r *CollectionRepositoryImpl) projectVisibleCollectionSeries(ctx context.Context, collections []*model.SeriesCollection, scope model.SearchContext) error {
	if len(collections) == 0 {
		return nil
	}
	clauses, args := appendVisibilityFilter([]string{"s.id IS NOT NULL"}, nil, "s.library_id", "sm", scope)
	ids := make([]string, 0, len(collections))
	for _, collection := range collections {
		ids = append(ids, collection.ID)
	}
	query := `SELECT c.id AS collection_id, member.series_id,
		CASE WHEN ` + visibilityConjunction(clauses) + ` THEN TRUE ELSE FALSE END AS visible
		FROM collection c CROSS JOIN LATERAL (` + collectionMembersSQL("c") + `) member
		LEFT JOIN series s ON s.id = member.series_id
		LEFT JOIN series_metadata sm ON sm.series_id = s.id
		WHERE c.id IN (` + containerIDPlaceholders(ids, &args) + `)
		ORDER BY c.id, member.number`
	var members []visibleCollectionMember
	if err := r.database.SelectContext(ctx, &members, r.database.Rebind(query), args...); err != nil {
		return fmt.Errorf("project visible collection series: %w", err)
	}
	byID := make(map[string][]visibleCollectionMember, len(collections))
	for _, member := range members {
		byID[member.CollectionID] = append(byID[member.CollectionID], member)
	}
	for i, collection := range collections {
		projection := *collection
		projection.SeriesIDs = make(model.StringSlice, 0, len(byID[collection.ID]))
		for _, member := range byID[collection.ID] {
			if member.Visible {
				projection.SeriesIDs = append(projection.SeriesIDs, member.SeriesID)
			}
		}
		projection.Filtered = len(projection.SeriesIDs) != len(byID[collection.ID])
		collections[i] = &projection
	}
	return nil
}

func requireVisibleContainerSource(ctx context.Context, database *sqlx.DB, kind, id string, scope model.SearchContext) error {
	if strings.TrimSpace(scope.UserID) == "" {
		return model.ErrAuthorizationUnavailable
	}
	from := `book source LEFT JOIN series_metadata sm ON sm.series_id = source.series_id`
	notFound := model.ErrBookNotFound
	if kind == "series" {
		from = `series source LEFT JOIN series_metadata sm ON sm.series_id = source.id`
		notFound = model.ErrSeriesNotFound
	}
	clauses, args := appendVisibilityFilter([]string{"source.id = ?"}, []interface{}{id}, "source.library_id", "sm", scope)
	query := `SELECT EXISTS (SELECT 1 FROM ` + from + ` WHERE ` + visibilityConjunction(clauses) + `)`
	var visible bool
	if err := database.GetContext(ctx, &visible, database.Rebind(query), args...); err != nil {
		return fmt.Errorf("check visible container source: %w", err)
	}
	if !visible {
		return notFound
	}
	return nil
}
