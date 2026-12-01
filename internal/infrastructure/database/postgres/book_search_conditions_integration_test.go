package postgres

import (
	"context"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestBookSearchAuthorTagConditionsIntegration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "book_metadata", "media", "book", "series_metadata", "series", "library", `"user"`)
	ctx := context.Background()

	statements := []string{
		`INSERT INTO "user" (id, email, password, created_at, updated_at) VALUES ('cond-user', 'cond@example.org', '', NOW(), NOW())`,
		`INSERT INTO library (id, name, created_at, updated_at) VALUES ('lib-cond', 'Library Cond', NOW(), NOW())`,
		`INSERT INTO series (id, library_id, name, url, book_count, one_shot, file_last_modified, created_at, updated_at)
		 VALUES ('series-cond', 'lib-cond', 'series-cond', '/', 3, false, NOW(), NOW(), NOW())`,
		`INSERT INTO series_metadata (series_id, title, title_sort, created_at, updated_at)
		 VALUES ('series-cond', 'series-cond', 'series-cond', NOW(), NOW())`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed base fixture: %v", err)
		}
	}

	type bookSeed struct {
		id      string
		authors []byte
		tags    []byte
	}
	seeds := []bookSeed{
		{
			id:      "book-match",
			authors: mustJSONBytes(t, []map[string]string{{"name": "Émile Zala", "role": "writer"}, {"name": "Gon", "role": "artist"}}),
			tags:    mustJSONBytes(t, []string{"Seinen", "Action"}),
		},
		{
			id:      "book-other",
			authors: mustJSONBytes(t, []map[string]string{{"name": "Other Person", "role": "writer"}}),
			tags:    mustJSONBytes(t, []string{}),
		},
		{
			id:      "book-empty",
			authors: []byte("null"),
			tags:    []byte("null"),
		},
	}
	for i, seed := range seeds {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, one_shot, file_last_modified, created_at, updated_at)
			VALUES ($1, 'series-cond', 'lib-cond', $1, '/', 1, 1, '', false, NOW(), NOW(), NOW())
		`, seed.id); err != nil {
			t.Fatalf("insert book %s: %v", seed.id, err)
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO book_metadata (book_id, title, number_sort, authors, tags, created_at, updated_at)
			VALUES ($1, $1, $2, $3, $4, NOW(), NOW())
		`, seed.id, i+1, seed.authors, seed.tags); err != nil {
			t.Fatalf("insert book metadata %s: %v", seed.id, err)
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO media (book_id, status, media_type, page_count, created_at, updated_at)
			VALUES ($1, 'READY', 'application/zip', 1, NOW(), NOW())
		`, seed.id); err != nil {
			t.Fatalf("insert media %s: %v", seed.id, err)
		}
	}

	repo := &BookDtoRepository{db: db}
	scope := model.NewSearchContext("cond-user", model.ContentRestrictions{}, []string{"lib-cond"})
	pageable := model.NewPageable(0, 100)

	strPtr := func(s string) *string { return &s }
	searchIDs := func(t *testing.T, cond model.BookCond) []string {
		t.Helper()
		page, err := repo.FindAllWithSearch(ctx, model.BookSearch{BookCondition: cond}, scope, pageable)
		if err != nil {
			t.Fatalf("search failed: %v", err)
		}
		ids := make([]string, 0, len(page.Content))
		for _, b := range page.Content {
			ids = append(ids, b.ID)
		}
		return ids
	}
	authorCond := func(op string, name, role *string) model.BookCond {
		return &model.AuthorCondition{Operator: model.EqualityOp[model.AuthorMatch]{Operator: op, Value: model.AuthorMatch{Name: name, Role: role}}}
	}
	tagCond := func(op string, value *string) model.BookCond {
		return &model.TagCondition{Operator: model.EqualityNullableOp[string]{Operator: op, Value: value}}
	}

	tests := []struct {
		name string
		cond model.BookCond
		want []string
	}{
		{"author is name exact", authorCond(model.OpIs, strPtr("Émile Zala"), nil), []string{"book-match"}},
		{"author is name normalized", authorCond(model.OpIs, strPtr("emile zala"), nil), []string{"book-match"}},
		{"author is name+role match", authorCond(model.OpIs, strPtr("Émile Zala"), strPtr("writer")), []string{"book-match"}},
		{"author is name+role mismatch", authorCond(model.OpIs, strPtr("Émile Zala"), strPtr("artist")), []string{}},
		{"author is role only", authorCond(model.OpIs, nil, strPtr("artist")), []string{"book-match"}},
		{"author is other", authorCond(model.OpIs, strPtr("Other Person"), nil), []string{"book-other"}},
		{"author isNot", authorCond(model.OpIsNot, strPtr("Émile Zala"), nil), []string{"book-empty", "book-other"}},
		{"tag is", tagCond(model.OpIs, strPtr("Seinen")), []string{"book-match"}},
		{"tag is normalized", tagCond(model.OpIs, strPtr("seinen")), []string{"book-match"}},
		{"tag isNot", tagCond(model.OpIsNot, strPtr("Seinen")), []string{"book-empty", "book-other"}},
		{"tag isNull", tagCond(model.OpIsNull, nil), []string{"book-empty", "book-other"}},
		{"tag isNotNull", tagCond(model.OpIsNotNull, nil), []string{"book-match"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertVisibilityIDs(t, searchIDs(t, tt.cond), tt.want)
		})
	}
}
