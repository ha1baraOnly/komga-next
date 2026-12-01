package postgres

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func TestReadListRepository_UpsertSyncsReadListBookRows(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableReadListBook, dbinfra.TableReadList)

	ctx := context.Background()
	repoAny := NewReadListRepository(db.DB)
	repo, ok := repoAny.(*ReadListRepositoryImpl)
	if !ok {
		t.Fatalf("unexpected repository type %T", repoAny)
	}

	now := time.Now().UTC().Truncate(time.Second)
	readList := &model.ReadList{
		ID:          "rl-sync",
		Name:        "Sync List",
		Summary:     "initial",
		Ordered:     true,
		BookIDs:     model.StringSlice{"book-a", "book-b"},
		BookNumbers: []int{2, 5},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := repo.Upsert(ctx, readList); err != nil {
		t.Fatalf("upsert readlist failed: %v", err)
	}

	assertReadListBookRows(t, db, "rl-sync", []model.ReadListBook{
		{ReadListID: "rl-sync", BookID: "book-a", Number: 2},
		{ReadListID: "rl-sync", BookID: "book-b", Number: 5},
	})

	found, err := repo.FindByID(ctx, "rl-sync")
	if err != nil {
		t.Fatalf("find readlist failed: %v", err)
	}
	if !reflect.DeepEqual(found.BookIDs, model.StringSlice{"book-a", "book-b"}) {
		t.Fatalf("BookIDs = %#v", found.BookIDs)
	}
	if !reflect.DeepEqual(found.BookNumbers, []int{2, 5}) {
		t.Fatalf("BookNumbers = %#v", found.BookNumbers)
	}

	readList.BookIDs = model.StringSlice{"book-c"}
	readList.BookNumbers = []int{7}
	readList.UpdatedAt = now.Add(time.Minute)
	if err := repo.Upsert(ctx, readList); err != nil {
		t.Fatalf("upsert updated readlist failed: %v", err)
	}
	assertReadListBookRows(t, db, "rl-sync", []model.ReadListBook{{ReadListID: "rl-sync", BookID: "book-c", Number: 7}})

	lists, err := repo.FindByBookID(ctx, "book-c")
	if err != nil {
		t.Fatalf("find by book id failed: %v", err)
	}
	if len(lists) != 1 || lists[0].ID != "rl-sync" {
		t.Fatalf("unexpected readlists for book-c: %+v", lists)
	}
	if !reflect.DeepEqual(lists[0].BookIDs, model.StringSlice{"book-c"}) || !reflect.DeepEqual(lists[0].BookNumbers, []int{7}) {
		t.Fatalf("unexpected hydrated readlist: %+v", lists[0])
	}
}

func TestReadListRepository_HydratesLegacyBookIDsWhenJoinRowsMissing(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableReadListBook, dbinfra.TableReadList)

	ctx := context.Background()
	repoAny := NewReadListRepository(db.DB)
	repo, ok := repoAny.(*ReadListRepositoryImpl)
	if !ok {
		t.Fatalf("unexpected repository type %T", repoAny)
	}

	now := time.Now().UTC().Truncate(time.Second)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO readlist (id, name, summary, ordered, filtered, book_ids, created_at, updated_at)
		VALUES ('rl-legacy', 'Legacy List', '', true, false, $1, $2, $2)
	`, mustJSONBytes(t, []string{"book-a", "book-b"}), now); err != nil {
		t.Fatalf("insert legacy readlist failed: %v", err)
	}

	found, err := repo.FindByID(ctx, "rl-legacy")
	if err != nil {
		t.Fatalf("find legacy readlist failed: %v", err)
	}
	if !reflect.DeepEqual(found.BookIDs, model.StringSlice{"book-a", "book-b"}) {
		t.Fatalf("BookIDs = %#v", found.BookIDs)
	}
	if !reflect.DeepEqual(found.BookNumbers, []int{0, 1}) {
		t.Fatalf("BookNumbers = %#v", found.BookNumbers)
	}
}

func assertReadListBookRows(t *testing.T, db *dbinfra.DB, readListID string, want []model.ReadListBook) {
	t.Helper()

	var got []model.ReadListBook
	if err := db.SelectContext(context.Background(), &got, `
		SELECT read_list_id, book_id, number
		FROM readlist_book
		WHERE read_list_id = $1
		ORDER BY number ASC
	`, readListID); err != nil {
		t.Fatalf("query readlist_book rows failed: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readlist_book rows = %#v, want %#v", got, want)
	}
}
