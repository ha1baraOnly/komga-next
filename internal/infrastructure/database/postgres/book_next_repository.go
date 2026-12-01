package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

const (
	randomNextCurrentLibrarySample = "TABLESAMPLE SYSTEM (1)"
	randomNextAllLibrariesSample   = "TABLESAMPLE SYSTEM (0.5)"
)

var allRandomNextNonce atomic.Uint64

type nextBookCandidateOptions struct {
	libraryID          string
	excludeBookID      string
	requireActiveReady bool
	excludeCompleted   bool
}

type nextBookCandidateQuery struct {
	whereSQL  string
	whereArgs []interface{}
	joins     []JoinClause
}

type nextBookRandomSeed struct {
	repeatable float64
	order      string
	pivot      string
}

// FindRandomNextOrNull finds a stateful random candidate in the current library.
func (r *BookDtoRepository) FindRandomNextOrNull(
	ctx context.Context,
	bookID, userID string,
	search model.BookSearch,
	searchCtx model.SearchContext,
) (*repository.BookDTO, error) {
	if userID == "" {
		return nil, nil
	}

	libraryID, err := r.findBookLibraryID(ctx, bookID)
	if err != nil {
		return nil, err
	}
	if libraryID == "" {
		return nil, nil
	}

	state, err := r.claimRandomCycleState(ctx, userID, libraryID, randomNextPoolPreferred)
	if err != nil {
		return nil, err
	}
	seed := deriveNextBookRandomSeed(fmt.Sprintf("%d:%d", state.Seed, state.Cursor))

	searchCtx.UserID = userID
	candidate := r.buildNextBookCandidateQuery(
		search,
		searchCtx,
		nextBookCandidateOptions{
			libraryID:          libraryID,
			excludeBookID:      bookID,
			requireActiveReady: true,
			excludeCompleted:   true,
		},
	)
	return r.findRandomCandidateAndHydrate(
		ctx,
		candidate,
		searchCtx.UserID,
		randomNextCurrentLibrarySample,
		seed,
	)
}

// FindAllRandomNextOrNull finds a fresh random candidate in the requested all-library scope.
func (r *BookDtoRepository) FindAllRandomNextOrNull(
	ctx context.Context,
	bookID string,
	search model.BookSearch,
	searchCtx model.SearchContext,
) (*repository.BookDTO, error) {
	if searchCtx.UserID == "" {
		return nil, nil
	}

	candidate := r.buildNextBookCandidateQuery(
		search,
		searchCtx,
		nextBookCandidateOptions{
			excludeBookID:      bookID,
			requireActiveReady: true,
			excludeCompleted:   true,
		},
	)
	return r.findRandomCandidateAndHydrate(
		ctx,
		candidate,
		searchCtx.UserID,
		randomNextAllLibrariesSample,
		freshNextBookRandomSeed(),
	)
}

// FindFollowingBySearchOrNull finds the next candidate with one ordered-ID query.
func (r *BookDtoRepository) FindFollowingBySearchOrNull(
	ctx context.Context,
	bookID string,
	search model.BookSearch,
	searchCtx model.SearchContext,
	sorts []model.Sort,
	forceCurrentLibrary bool,
) (*repository.BookDTO, error) {
	options := nextBookCandidateOptions{}
	if forceCurrentLibrary {
		libraryID, err := r.findBookLibraryID(ctx, bookID)
		if err != nil {
			return nil, err
		}
		if libraryID == "" {
			return nil, nil
		}
		options.libraryID = libraryID
	}

	candidate := r.buildNextBookCandidateQuery(search, searchCtx, options)
	query, args := r.buildFollowingBookCandidateQuery(candidate, searchCtx.UserID, search, sorts, bookID)

	var candidateID string
	if err := r.db.GetContext(ctx, &candidateID, r.db.Rebind(query), args...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find following book candidate: %w", err)
	}
	return r.FindByIDOrNull(ctx, candidateID, searchCtx.UserID)
}

func (r *BookDtoRepository) findBookLibraryID(ctx context.Context, bookID string) (string, error) {
	var libraryID sql.NullString
	if err := r.db.GetContext(ctx, &libraryID, `SELECT library_id FROM book WHERE id = $1`, bookID); err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", fmt.Errorf("find current book library: %w", err)
	}
	if !libraryID.Valid {
		return "", nil
	}
	return libraryID.String, nil
}

func (r *BookDtoRepository) buildNextBookCandidateQuery(
	search model.BookSearch,
	searchCtx model.SearchContext,
	options nextBookCandidateOptions,
) nextBookCandidateQuery {
	legacySearch := model.BookSearch{Condition: search.Condition}
	clauses, args := r.buildSearchWhere(legacySearch, searchCtx)

	if options.libraryID != "" {
		clauses = append(clauses, "b.library_id = ?")
		args = append(args, options.libraryID)
	}
	if options.excludeBookID != "" {
		clauses = append(clauses, "b.id <> ?")
		args = append(args, options.excludeBookID)
	}
	if options.requireActiveReady {
		clauses = append(clauses, "b.deleted_date IS NULL", "m.status = ?")
		args = append(args, string(model.MediaStatusReady))
	}
	if options.excludeCompleted {
		if searchCtx.UserID == "" {
			clauses = append(clauses, "1 = 0")
		} else {
			clauses = append(clauses, `NOT EXISTS (
				SELECT 1
				FROM read_progress rp_completed
				WHERE rp_completed.book_id = b.id
				  AND rp_completed.user_id = ?
				  AND rp_completed.completed = true
			)`)
			args = append(args, searchCtx.UserID)
		}
	}

	fullTextSearch := strings.TrimSpace(search.FullTextSearch)
	var joins []JoinClause
	if fullTextSearch != "" {
		joins = append(joins, JoinClause{
			Type:  JoinTypeInner,
			Table: "book_search_document",
			Alias: "bsd",
			On:    "bsd.book_id = b.id",
		})
		clauses = append(clauses, "bsd.document @@ websearch_to_tsquery('simple', ?)")
		args = append(args, fullTextSearch)
	}
	if search.BookCondition != nil {
		condResult := NewBookQueryBuilder(searchCtx.UserID).Build(search.BookCondition)
		if condResult.WhereClause != "" {
			clauses = append(clauses, "("+condResult.WhereClause+")")
			args = append(args, condResult.Args...)
		}
		joins = append(joins, collapseMultiValueSearchJoins(filterNextBookCandidateJoins(condResult.Joins))...)
	}

	return nextBookCandidateQuery{
		whereSQL:  strings.Join(clauses, " AND "),
		whereArgs: args,
		joins:     joins,
	}
}

func filterNextBookCandidateJoins(joins []JoinClause) []JoinClause {
	filtered := make([]JoinClause, 0, len(joins))
	for _, join := range joins {
		switch join.Alias {
		case "bm", "m", "rp", "sm":
			continue
		default:
			filtered = append(filtered, join)
		}
	}
	return filtered
}

func buildNextBookCandidateFromClause(
	sampleClause string,
	userID string,
	extraJoins []JoinClause,
) (string, []interface{}) {
	fromSQL := "FROM book b"
	if sampleClause != "" {
		fromSQL += " " + sampleClause + " REPEATABLE (?::double precision)"
	}
	fromSQL += `
		LEFT JOIN series s ON s.id = b.series_id
		LEFT JOIN series_metadata sm ON sm.series_id = b.series_id
		LEFT JOIN book_metadata bm ON bm.book_id = b.id
		LEFT JOIN media m ON m.book_id = b.id`

	args := make([]interface{}, 0, len(extraJoins)+1)
	if userID != "" {
		fromSQL += " LEFT JOIN read_progress rp ON rp.book_id = b.id AND rp.user_id = ?"
		args = append(args, userID)
	}

	extraJoinSQL, extraJoinArgs := flattenJoinClauses(extraJoins)
	if extraJoinSQL != "" {
		fromSQL += " " + extraJoinSQL
		args = append(args, extraJoinArgs...)
	}
	return fromSQL, args
}

func buildRandomSampleCandidateQuery(
	candidate nextBookCandidateQuery,
	userID string,
	sampleClause string,
	seed nextBookRandomSeed,
) (string, []interface{}) {
	fromSQL, joinArgs := buildNextBookCandidateFromClause(sampleClause, userID, candidate.joins)
	query := "WITH candidates AS MATERIALIZED (SELECT DISTINCT b.id " + fromSQL
	if candidate.whereSQL != "" {
		query += " WHERE " + candidate.whereSQL
	}
	query += `)
		SELECT id
		FROM candidates
		ORDER BY md5(id || ?) ASC, id ASC
		LIMIT 1`

	args := make([]interface{}, 0, len(joinArgs)+len(candidate.whereArgs)+2)
	args = append(args, seed.repeatable)
	args = append(args, joinArgs...)
	args = append(args, candidate.whereArgs...)
	args = append(args, seed.order)
	return query, args
}

func buildRandomFallbackCandidateQuery(
	candidate nextBookCandidateQuery,
	userID string,
	seed nextBookRandomSeed,
) (string, []interface{}) {
	fromSQL, joinArgs := buildNextBookCandidateFromClause("", userID, candidate.joins)
	query := "WITH candidates AS MATERIALIZED (SELECT DISTINCT b.id " + fromSQL
	if candidate.whereSQL != "" {
		query += " WHERE " + candidate.whereSQL
	}
	query += `)
		SELECT id
		FROM candidates
		ORDER BY CASE WHEN md5(id) > ? THEN 0 ELSE 1 END, md5(id), id
		LIMIT 1`

	args := make([]interface{}, 0, len(joinArgs)+len(candidate.whereArgs)+1)
	args = append(args, joinArgs...)
	args = append(args, candidate.whereArgs...)
	args = append(args, seed.pivot)
	return query, args
}

func (r *BookDtoRepository) findRandomCandidateAndHydrate(
	ctx context.Context,
	candidate nextBookCandidateQuery,
	userID string,
	sampleClause string,
	seed nextBookRandomSeed,
) (*repository.BookDTO, error) {
	sampleQuery, sampleArgs := buildRandomSampleCandidateQuery(candidate, userID, sampleClause, seed)
	candidateID, err := r.findNextBookCandidateID(ctx, sampleQuery, sampleArgs)
	if err != nil {
		return nil, fmt.Errorf("sample random next book candidate: %w", err)
	}
	if candidateID == "" {
		fallbackQuery, fallbackArgs := buildRandomFallbackCandidateQuery(candidate, userID, seed)
		candidateID, err = r.findNextBookCandidateID(ctx, fallbackQuery, fallbackArgs)
		if err != nil {
			return nil, fmt.Errorf("fallback random next book candidate: %w", err)
		}
	}
	if candidateID == "" {
		return nil, nil
	}
	return r.FindByIDOrNull(ctx, candidateID, userID)
}

func (r *BookDtoRepository) findNextBookCandidateID(
	ctx context.Context,
	query string,
	args []interface{},
) (string, error) {
	var candidateID string
	if err := r.db.GetContext(ctx, &candidateID, r.db.Rebind(query), args...); err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return candidateID, nil
}

func (r *BookDtoRepository) buildFollowingBookCandidateQuery(
	candidate nextBookCandidateQuery,
	userID string,
	search model.BookSearch,
	sorts []model.Sort,
	bookID string,
) (string, []interface{}) {
	fromSQL, joinArgs := buildNextBookCandidateFromClause("", userID, candidate.joins)
	orderBySQL, orderArgs := r.buildOrderByWithContext(sorts, strings.TrimSpace(search.FullTextSearch), candidate.joins)
	orderExpression := strings.TrimSpace(strings.TrimPrefix(orderBySQL, " ORDER BY "))
	if orderExpression == "" {
		orderExpression = strings.TrimSpace(strings.TrimPrefix(r.buildOrderBy(nil), " ORDER BY "))
	}

	query := `WITH ordered_candidates AS MATERIALIZED (
		SELECT
			b.id,
			ROW_NUMBER() OVER candidate_order AS position,
			LEAD(b.id) OVER candidate_order AS next_id
		` + fromSQL
	if candidate.whereSQL != "" {
		query += " WHERE " + candidate.whereSQL
	}
	query += " WINDOW candidate_order AS (ORDER BY " + orderExpression + `)
	), selected_candidate AS (
		SELECT next_id AS id, 0 AS priority, position
		FROM ordered_candidates
		WHERE id = ? AND next_id IS NOT NULL
		UNION ALL
		SELECT id, 1 AS priority, position
		FROM ordered_candidates
		WHERE NOT EXISTS (SELECT 1 FROM ordered_candidates WHERE id = ?)
	)
	SELECT id
	FROM selected_candidate
	ORDER BY priority, position
	LIMIT 1`

	args := make([]interface{}, 0, len(joinArgs)+len(candidate.whereArgs)+len(orderArgs)+2)
	args = append(args, joinArgs...)
	args = append(args, candidate.whereArgs...)
	args = append(args, orderArgs...)
	args = append(args, bookID, bookID)
	return query, args
}

func deriveNextBookRandomSeed(material string) nextBookRandomSeed {
	sampleHash := sha256.Sum256([]byte("sample:" + material))
	orderHash := sha256.Sum256([]byte("order:" + material))
	pivotHash := sha256.Sum256([]byte("pivot:" + material))
	return nextBookRandomSeed{
		repeatable: float64(binary.BigEndian.Uint32(sampleHash[:4])),
		order:      hex.EncodeToString(orderHash[:]),
		pivot:      hex.EncodeToString(pivotHash[:16]),
	}
}

func freshNextBookRandomSeed() nextBookRandomSeed {
	nonce := allRandomNextNonce.Add(1)
	return deriveNextBookRandomSeed(fmt.Sprintf("%d:%d", time.Now().UnixNano(), nonce))
}

func (r *BookDtoRepository) claimRandomCycleState(
	ctx context.Context,
	userID string,
	libraryID string,
	pool string,
) (*randomCycleState, error) {
	seed := time.Now().UnixNano()
	query := `
		INSERT INTO book_random_cycle (user_id, library_id, pool, seed, cursor, updated_at)
		VALUES (?, ?, ?, ?, 0, NOW())
		ON CONFLICT (user_id, library_id, pool)
		DO UPDATE SET
			cursor = book_random_cycle.cursor + 1,
			updated_at = NOW()
		RETURNING user_id, library_id, pool, seed, cursor`

	var state randomCycleState
	if err := r.db.GetContext(ctx, &state, r.db.Rebind(query), userID, libraryID, pool, seed); err != nil {
		return nil, fmt.Errorf("claim random next cycle: %w", err)
	}
	return &state, nil
}
