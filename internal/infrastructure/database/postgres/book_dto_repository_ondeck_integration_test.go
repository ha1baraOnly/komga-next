package postgres

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

type onDeckQueryRecord struct {
	sql  string
	args []any
	rows int64
}

type onDeckQueryKey struct{}

type onDeckQueryTrace struct {
	mu      sync.Mutex
	records []onDeckQueryRecord
	before  func(string)
}

func (q *onDeckQueryTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if q.before != nil {
		q.before(data.SQL)
	}
	args := data.Args
	// database/sql prepends this pgx option; it is not a SQL bind parameter.
	if len(args) > 0 {
		if _, ok := args[0].(pgx.QueryResultFormatsByOID); ok {
			args = args[1:]
		}
	}
	return context.WithValue(ctx, onDeckQueryKey{}, onDeckQueryRecord{sql: data.SQL, args: append([]any{}, args...)})
}

func (q *onDeckQueryTrace) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	record := ctx.Value(onDeckQueryKey{}).(onDeckQueryRecord)
	record.rows = data.CommandTag.RowsAffected()
	q.mu.Lock()
	defer q.mu.Unlock()
	q.records = append(q.records, record)
}

func (q *onDeckQueryTrace) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.records = nil
}

func (q *onDeckQueryTrace) snapshot() []onDeckQueryRecord {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]onDeckQueryRecord{}, q.records...)
}

func newTracedOnDeckRepository(t *testing.T) (*BookDtoRepository, *onDeckQueryTrace) {
	t.Helper()
	env := setupPostgresTestEnv(t)
	cfg, err := pgx.ParseConfig(env.Cfg.DSN())
	if err != nil {
		t.Fatal(err)
	}
	trace := &onDeckQueryTrace{}
	cfg.Tracer = trace
	db := &database.DB{DB: sqlx.NewDb(stdlib.OpenDB(*cfg), "pgx")}
	t.Cleanup(func() { _ = db.Close() })
	return &BookDtoRepository{db: db}, trace
}

func requireOnDeckHydration(t *testing.T, trace *onDeckQueryTrace, wantIDs []string) {
	t.Helper()
	counts := map[string]int{}
	wantSortedIDs := append([]string{}, wantIDs...)
	sort.Strings(wantSortedIDs)
	for _, query := range trace.snapshot() {
		kind := ""
		switch {
		case strings.Contains(query.sql, "book_created_at"):
			kind = "details"
		case strings.Contains(query.sql, "SELECT book_id, authors"):
			kind = "authors"
		case strings.Contains(query.sql, "SELECT book_id, tags"):
			kind = "tags"
		}
		if kind == "" {
			continue
		}
		counts[kind]++
		if query.rows != int64(len(wantIDs)) {
			t.Errorf("%s returned %d SQL rows, want only %d page rows", kind, query.rows, len(wantIDs))
		}
		if kind != "details" {
			bindIDs := make([]string, len(query.args))
			for i, arg := range query.args {
				bindIDs[i], _ = arg.(string)
			}
			sort.Strings(bindIDs)
			if !reflect.DeepEqual(bindIDs, wantSortedIDs) {
				t.Errorf("%s bind IDs differ from page IDs (got %d IDs, want %v)", kind, len(query.args), wantIDs)
			}
		}
	}
	wantQueries := 1
	if len(wantIDs) == 0 {
		wantQueries = 0
	}
	for _, kind := range []string{"details", "authors", "tags"} {
		if counts[kind] != wantQueries {
			t.Errorf("%s queries=%d, want %d", kind, counts[kind], wantQueries)
		}
	}
}

func seedOnDeckPaginationFixture(t *testing.T, db *database.DB) {
	t.Helper()
	seedContentVisibilityFixture(t, db)
	statements := []string{
		`INSERT INTO "user" (id, email, password, created_at, updated_at)
		 VALUES ('other-user', 'other@example.test', '', NOW(), NOW())`,
		`INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, one_shot, created_at, updated_at)
		 VALUES ('next-safe', 's-old-safe', 'lib-a', 'Next', '/', 2, 1, '', false, NOW(), NOW())`,
		`INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, one_shot, created_at, updated_at)
		 SELECT 'unrelated-' || n, 's-old', 'lib-a', 'Unrelated', '/', n + 2, 1, '', false, NOW(), NOW()
		 FROM generate_series(1, 2000) n`,
		`INSERT INTO book_metadata (book_id, title, number_sort, authors, tags, created_at, updated_at)
		 SELECT id, name, number, convert_to('[{"name":"Page Author","role":"writer"}]', 'UTF8'), convert_to('["page-tag"]', 'UTF8'), NOW(), NOW()
		 FROM book WHERE id = 'next-safe' OR id LIKE 'unrelated-%'`,
		`UPDATE book_metadata SET authors = convert_to('[{"name":"Page Author","role":"writer"}]', 'UTF8'), tags = convert_to('["page-tag"]', 'UTF8')
		 WHERE book_id = 'book-s-young'`,
		`INSERT INTO read_progress (book_id, user_id, page, completed, created_at, updated_at)
		 VALUES ('book-s-young', 'visibility-user', 7, false, NOW(), '2026-01-03'),
		        ('book-s-old-safe', 'visibility-user', 10, true, NOW(), '2026-01-02'),
		        ('book-s-old', 'other-user', 9, false, NOW(), '2026-01-04')`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatalf("seed on-deck pagination: %v", err)
		}
	}
}

func TestOnDeckHydration_IntegrationBoundedPage(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedOnDeckPaginationFixture(t, db)
	repo, trace := newTracedOnDeckRepository(t)
	for _, libraries := range [][]string{nil, {}, {"lib-a"}} {
		for index, wantID := range []string{"book-s-young", "next-safe", ""} {
			trace.reset()
			page, err := repo.FindAllOnDeck(context.Background(), "visibility-user", libraries, model.NewPageable(index, 1))
			if err != nil {
				t.Fatalf("raw page %d libraries=%#v: %v", index, libraries, err)
			}
			if page.TotalElements != 2 || page.Number != index || page.Size != 1 {
				t.Fatalf("page metadata=%+v, want total=2 page=%d size=1", page, index)
			}
			if wantID == "" {
				if len(page.Content) != 0 {
					t.Fatalf("past-end page=%+v, want empty", page.Content)
				}
				requireOnDeckHydration(t, trace, nil)
				continue
			}
			if len(page.Content) != 1 || page.Content[0].ID != wantID {
				t.Fatalf("page %d content=%+v, want %s", index, page.Content, wantID)
			}
			book := page.Content[0]
			if !reflect.DeepEqual(book.Authors, []repository.Author{{Name: "Page Author", Role: "writer"}}) || !reflect.DeepEqual(book.Tags, []string{"page-tag"}) {
				t.Fatalf("page metadata not hydrated: %+v", book)
			}
			if index == 0 && (book.ReadProgress == nil || book.ReadProgress.Page != 7 || book.ReadProgress.Completed) {
				t.Fatalf("wrong user's progress: %+v", book.ReadProgress)
			}
			if index == 1 && book.ReadProgress != nil {
				t.Fatalf("next unread book has progress: %+v", book.ReadProgress)
			}
			requireOnDeckHydration(t, trace, []string{wantID})
		}
	}
	trace.reset()
	page, err := repo.FindAllOnDeck(context.Background(), "visibility-user", nil, model.NewPageable(0, 2))
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalElements != 2 || len(page.Content) != 2 || page.Content[0].ID != "book-s-young" || page.Content[1].ID != "next-safe" {
		t.Fatalf("hydration lost candidate order: %+v", page)
	}
	requireOnDeckHydration(t, trace, []string{"book-s-young", "next-safe"})
}

func requireScopedOnDeckRepository(t *testing.T, repo *BookDtoRepository) repository.BookOnDeckVisibilityRepository {
	t.Helper()
	scoped, ok := any(repo).(repository.BookOnDeckVisibilityRepository)
	if !ok {
		t.Fatal("on-deck repository lacks the scoped extension")
	}
	return scoped
}

func TestOnDeckVisibility_IntegrationScopeBeforePagination(t *testing.T) {
	db := setupPostgresTestDB(t)
	contents := seedContentVisibilityFixture(t, db)
	repo, trace := newTracedOnDeckRepository(t)
	scoped := requireScopedOnDeckRepository(t, repo)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO read_progress (book_id, user_id, page, completed, created_at, updated_at)
		SELECT id, 'visibility-user', 1, false, NOW(), '2026-01-01'::timestamptz + bm.number_sort * INTERVAL '1 day'
		FROM book b JOIN book_metadata bm ON bm.book_id = b.id`); err != nil {
		t.Fatal(err)
	}
	allIDs := make([]string, len(contents))
	for i, content := range contents {
		allIDs[len(contents)-1-i] = "book-" + content.id
	}
	age := &model.AgeRestriction{Age: 12, Restriction: model.AllowExcludeAllowOnly}
	for _, tt := range []struct {
		name         string
		libraries    []string
		restrictions model.ContentRestrictions
		want         []string
	}{
		{name: "unrestricted nil libraries", want: allIDs},
		{name: "empty libraries deny all", libraries: []string{}, want: []string{}},
		{name: "authorized library", libraries: []string{"lib-a"}, want: allIDs[1:]},
		{name: "unknown library", libraries: []string{"unknown"}, want: []string{}},
		{name: "age and label OR with exclusion", libraries: []string{"lib-a"}, restrictions: model.ContentRestrictions{AgeRestriction: age, LabelsAllow: []string{" SAFE "}, LabelsExclude: []string{"blocked"}}, want: []string{"book-s-null-age-safe", "book-s-old-safe", "book-s-young"}},
		{name: "age allowance denies NULL", restrictions: model.ContentRestrictions{AgeRestriction: age}, want: []string{"book-s-other-lib", "book-s-young-blocked", "book-s-young"}},
		{name: "label allowance denies NULL and empty", restrictions: model.ContentRestrictions{LabelsAllow: []string{"safe"}}, want: []string{"book-s-other-lib", "book-s-null-age-safe", "book-s-young-blocked", "book-s-old-safe"}},
		{name: "age exclusion beats allowed label", restrictions: model.ContentRestrictions{AgeRestriction: &model.AgeRestriction{Age: 18, Restriction: model.AllowExcludeExclude}, LabelsAllow: []string{"safe"}, LabelsExclude: []string{"blocked"}}, want: []string{"book-s-other-lib", "book-s-null-age-safe"}},
		{name: "negative only permits NULL metadata", restrictions: model.ContentRestrictions{AgeRestriction: &model.AgeRestriction{Age: 18, Restriction: model.AllowExcludeExclude}, LabelsExclude: []string{"blocked"}}, want: []string{"book-s-other-lib", "book-s-missing-meta", "book-s-json-null", "book-s-null-labels", "book-s-null-age-safe", "book-s-young"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			scope := model.SearchContext{UserID: "visibility-user", LibraryIDs: tt.libraries, Restrictions: tt.restrictions}
			for index := 0; index <= len(tt.want); index++ {
				trace.reset()
				page, err := scoped.FindAllOnDeckVisible(ctx, scope, model.NewPageable(index, 1))
				if err != nil {
					t.Fatal(err)
				}
				wantIDs := []string{}
				if index < len(tt.want) {
					wantIDs = append(wantIDs, tt.want[index])
				}
				gotIDs := make([]string, len(page.Content))
				for i, book := range page.Content {
					gotIDs[i] = book.ID
				}
				if page.TotalElements != int64(len(tt.want)) || !reflect.DeepEqual(gotIDs, wantIDs) {
					t.Fatalf("page=%d total=%d IDs=%v, want total=%d IDs=%v", index, page.TotalElements, gotIDs, len(tt.want), wantIDs)
				}
				requireOnDeckHydration(t, trace, wantIDs)
			}
		})
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := scoped.FindAllOnDeckVisible(canceled, model.SearchContext{UserID: "visibility-user"}, model.NewPageable(0, 1)); !errors.Is(err, context.Canceled) {
		t.Fatalf("request cancellation not propagated: %v", err)
	}
}

func TestOnDeckVisibility_IntegrationNextBookAndHistoryScope(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedContentVisibilityFixture(t, db)
	repo, trace := newTracedOnDeckRepository(t)
	scoped := requireScopedOnDeckRepository(t, repo)
	ctx := context.Background()
	statements := []string{
		`INSERT INTO "user" (id, email, password, created_at, updated_at)
		 VALUES ('other-user', 'other@example.test', '', NOW(), NOW())`,
		`INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, one_shot, created_at, updated_at)
		 VALUES ('hidden-history', 's-young', 'lib-b', 'Hidden history', '/', 0, 1, '', false, NOW(), NOW()),
		        ('visible-history', 's-old-safe', 'lib-a', 'Visible history', '/', 0, 1, '', false, NOW(), NOW()),
		        ('hidden-next', 's-old-safe', 'lib-b', 'Hidden next', '/', 0, 1, '', false, NOW(), NOW())`,
		`INSERT INTO book_metadata (book_id, title, number_sort, created_at, updated_at)
		 SELECT id, name, number, NOW(), NOW() FROM book WHERE id IN ('hidden-history', 'visible-history', 'hidden-next')`,
		`INSERT INTO read_progress (book_id, user_id, page, completed, created_at, updated_at)
		 VALUES ('hidden-history', 'visibility-user', 1, true, NOW(), '2026-01-05'),
		        ('visible-history', 'visibility-user', 1, true, NOW(), '2026-01-03'),
		        ('book-s-null-age-safe', 'other-user', 1, false, NOW(), '2026-01-06')`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	scope := model.SearchContext{UserID: "visibility-user", LibraryIDs: []string{"lib-a"}, Restrictions: model.ContentRestrictions{
		AgeRestriction: &model.AgeRestriction{Age: 12, Restriction: model.AllowExcludeAllowOnly}, LabelsAllow: []string{"safe"}, LabelsExclude: []string{"blocked"},
	}}
	page, err := scoped.FindAllOnDeckVisible(ctx, scope, model.NewPageable(0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if page.TotalElements != 1 || len(page.Content) != 1 || page.Content[0].ID != "book-s-old-safe" {
		t.Fatalf("hidden history or candidate affected scoped next book: %+v", page)
	}
	requireOnDeckHydration(t, trace, []string{"book-s-old-safe"})
	if _, err := db.ExecContext(ctx, `
		INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, one_shot, created_at, updated_at)
		VALUES ('young-history', 's-young', 'lib-a', 'Young history', '/', 0, 1, '', false, NOW(), NOW())`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO read_progress (book_id, user_id, page, completed, created_at, updated_at)
		VALUES ('young-history', 'visibility-user', 1, true, NOW(), '2026-01-02')`); err != nil {
		t.Fatal(err)
	}
	for index, wantID := range []string{"book-s-old-safe", "book-s-young"} {
		trace.reset()
		page, err := scoped.FindAllOnDeckVisible(ctx, scope, model.NewPageable(index, 1))
		if err != nil {
			t.Fatal(err)
		}
		if page.TotalElements != 2 || len(page.Content) != 1 || page.Content[0].ID != wantID {
			t.Fatalf("hidden history changed last-read ordering: page=%+v, want %s", page, wantID)
		}
		requireOnDeckHydration(t, trace, []string{wantID})
	}
	scope.UserID = "other-user"
	page, err = scoped.FindAllOnDeckVisible(ctx, scope, model.NewPageable(0, 20))
	if err != nil || page == nil || page.TotalElements != 1 || len(page.Content) != 1 || page.Content[0].ID != "book-s-null-age-safe" {
		t.Fatalf("scoped user progress was mixed: page=%+v, err=%v", page, err)
	}
}

func TestOnDeckVisibility_IntegrationRechecksHydrationScope(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedOnDeckPaginationFixture(t, db)
	repo, trace := newTracedOnDeckRepository(t)
	scoped := requireScopedOnDeckRepository(t, repo)
	changed := false
	trace.before = func(query string) {
		if !changed && strings.Contains(query, "book_created_at") {
			changed = true
			if _, err := db.ExecContext(context.Background(), `UPDATE series_metadata SET sharing_labels = convert_to('["blocked"]', 'UTF8') WHERE series_id = 's-young'`); err != nil {
				t.Fatal(err)
			}
		}
	}
	page, err := scoped.FindAllOnDeckVisible(context.Background(), model.SearchContext{
		UserID: "visibility-user", Restrictions: model.ContentRestrictions{LabelsExclude: []string{"blocked"}},
	}, model.NewPageable(0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if !changed || len(page.Content) != 0 {
		t.Fatalf("book hidden after ID selection leaked through hydration: changed=%v, page=%+v", changed, page)
	}
	for _, query := range trace.snapshot() {
		if strings.Contains(query.sql, "book_created_at") && query.rows != 0 {
			t.Fatalf("hidden book hydrated %d SQL rows", query.rows)
		}
		if strings.Contains(query.sql, "SELECT book_id, authors") || strings.Contains(query.sql, "SELECT book_id, tags") {
			t.Fatal("hidden page triggered metadata hydration")
		}
	}
}
