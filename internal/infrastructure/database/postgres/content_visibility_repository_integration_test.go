package postgres

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

type visibilityFixtureContent struct {
	id           string
	libraryID    string
	age          *int
	labels       []string
	labelsJSON   []byte
	sqlNull      bool
	skipMetadata bool
}

func seedContentVisibilityFixture(t *testing.T, db *database.DB) []visibilityFixtureContent {
	t.Helper()
	truncateTables(t, db, "library", "collection", `"user"`)
	ctx := context.Background()
	statements := []string{
		`INSERT INTO "user" (id, email, password, created_at, updated_at)
		 VALUES ('visibility-user', 'visibility@example.test', '', NOW(), NOW())`,
		`INSERT INTO library (id, name, created_at, updated_at)
		 VALUES ('lib-a', 'Library A', NOW(), NOW()), ('lib-b', 'Library B', NOW(), NOW())`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed visibility fixture: %v", err)
		}
	}
	age := func(value int) *int { return &value }
	contents := []visibilityFixtureContent{
		{id: "s-young", libraryID: "lib-a", age: age(12), labels: []string{}},
		{id: "s-old-safe", libraryID: "lib-a", age: age(18), labels: []string{" \t\u00a0SAFE\u3000\t "}},
		{id: "s-young-blocked", libraryID: "lib-a", age: age(12), labels: []string{"safe", " BLOCKED "}},
		{id: "s-old", libraryID: "lib-a", age: age(18), labels: []string{}},
		{id: "s-null-age-safe", libraryID: "lib-a", labels: []string{"safe"}},
		{id: "s-null-labels", libraryID: "lib-a", sqlNull: true},
		{id: "s-json-null", libraryID: "lib-a", labelsJSON: []byte("null")},
		{id: "s-missing-meta", libraryID: "lib-a", skipMetadata: true},
		{id: "s-other-lib", libraryID: "lib-b", age: age(12), labels: []string{"safe"}},
	}
	for i, content := range contents {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO series (id, library_id, name, url, book_count, one_shot, file_last_modified, created_at, updated_at)
			VALUES ($1, $2, $1, '/', 1, false, NOW(), NOW(), NOW())
		`, content.id, content.libraryID); err != nil {
			t.Fatalf("insert visibility series %s: %v", content.id, err)
		}
		if !content.skipMetadata {
			labelsJSON := content.labelsJSON
			if labelsJSON == nil && !content.sqlNull {
				labelsJSON = mustJSONBytes(t, content.labels)
			}
			if _, err := db.ExecContext(ctx, `
				INSERT INTO series_metadata (series_id, title, title_sort, age_rating, sharing_labels, created_at, updated_at)
				VALUES ($1, $1, $1, $2, $3, NOW(), NOW())
			`, content.id, content.age, labelsJSON); err != nil {
				t.Fatalf("insert visibility metadata %s: %v", content.id, err)
			}
		}
		bookID := "book-" + content.id
		if _, err := db.ExecContext(ctx, `
			INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, one_shot, file_last_modified, created_at, updated_at)
			VALUES ($1, $2, $3, $1, '/', 1, 1, '', false, NOW(), NOW(), NOW())
		`, bookID, content.id, content.libraryID); err != nil {
			t.Fatalf("insert visibility book %s: %v", bookID, err)
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO book_metadata (book_id, title, number_sort, created_at, updated_at)
			VALUES ($1, $1, $2, NOW(), NOW())
		`, bookID, i+1); err != nil {
			t.Fatalf("insert visibility book metadata %s: %v", bookID, err)
		}
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO media (book_id, status, media_type, page_count, created_at, updated_at)
		SELECT id, 'READY', 'application/zip', 1, NOW(), NOW() FROM book
	`); err != nil {
		t.Fatalf("insert visibility media: %v", err)
	}
	return contents
}

func assertVisibilityIDs(t *testing.T, got, want []string) {
	t.Helper()
	got = append([]string{}, got...)
	want = append([]string{}, want...)
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("visible IDs=%v, want %v", got, want)
	}
}

func TestContentAuthorizationRepository_IntegrationMatrix(t *testing.T) {
	db := setupPostgresTestDB(t)
	contents := seedContentVisibilityFixture(t, db)
	bookRepo := &BookDtoRepository{db: db}
	seriesRepo := &SeriesDtoRepository{db: db}
	ctx := context.Background()
	age := 12
	excludeAge := 18
	allowOnly := string(model.AllowExcludeAllowOnly)
	exclude := string(model.AllowExcludeExclude)
	allIDs := make([]string, len(contents))
	for i, content := range contents {
		allIDs[i] = content.id
	}
	admin := model.KomgaUser{Roles: model.UserRoles{model.UserRoleAdmin}}
	tests := []struct {
		name      string
		user      model.KomgaUser
		requested []string
		want      []string
	}{
		{name: "unrestricted", user: admin, want: allIDs},
		{name: "restricted nil libraries", user: model.KomgaUser{}, want: []string{}},
		{name: "restricted empty libraries", user: model.KomgaUser{SharedLibraryIDs: model.StringSlice{}}, want: []string{}},
		{name: "explicit authorized library", user: model.KomgaUser{SharedLibraryIDs: model.StringSlice{"lib-a"}}, want: allIDs[:len(allIDs)-1]},
		{name: "no requested intersection", user: model.KomgaUser{SharedLibraryIDs: model.StringSlice{"lib-a"}}, requested: []string{"lib-b"}, want: []string{}},
		{name: "unrestricted explicit empty", user: admin, requested: []string{}, want: []string{}},
		{
			name: "positive OR with label exclusion",
			user: model.KomgaUser{Roles: admin.Roles, AgeRestriction: &age, AgeCondition: &allowOnly, LabelsAllow: model.StringSlice{" SAFE ", "safe"}, LabelsExclude: model.StringSlice{" BLOCKED "}},
			want: []string{"s-young", "s-old-safe", "s-null-age-safe", "s-other-lib"},
		},
		{
			name: "positive OR in authorized library",
			user: model.KomgaUser{SharedLibraryIDs: model.StringSlice{"lib-a"}, AgeRestriction: &age, AgeCondition: &allowOnly, LabelsAllow: model.StringSlice{"safe"}, LabelsExclude: model.StringSlice{"blocked"}},
			want: []string{"s-young", "s-old-safe", "s-null-age-safe"},
		},
		{
			name: "age allow boundary and missing metadata",
			user: model.KomgaUser{Roles: admin.Roles, AgeRestriction: &age, AgeCondition: &allowOnly},
			want: []string{"s-young", "s-young-blocked", "s-other-lib"},
		},
		{
			name: "age exclusion wins over allowed label",
			user: model.KomgaUser{Roles: admin.Roles, AgeRestriction: &excludeAge, AgeCondition: &exclude, LabelsAllow: model.StringSlice{"safe"}, LabelsExclude: model.StringSlice{"blocked"}},
			want: []string{"s-null-age-safe", "s-other-lib"},
		},
		{
			name: "negative only permits NULL metadata",
			user: model.KomgaUser{Roles: admin.Roles, AgeRestriction: &excludeAge, AgeCondition: &exclude, LabelsExclude: model.StringSlice{"blocked"}},
			want: []string{"s-young", "s-null-age-safe", "s-null-labels", "s-json-null", "s-missing-meta", "s-other-lib"},
		},
		{
			name: "label allowance denies empty labels",
			user: model.KomgaUser{Roles: admin.Roles, LabelsAllow: model.StringSlice{"safe"}},
			want: []string{"s-old-safe", "s-young-blocked", "s-null-age-safe", "s-other-lib"},
		},
		{
			name: "allow excludes overlapping labels during normalization",
			user: model.KomgaUser{Roles: admin.Roles, LabelsAllow: model.StringSlice{" SAFE "}, LabelsExclude: model.StringSlice{"safe"}},
			want: []string{"s-young", "s-old", "s-null-labels", "s-json-null", "s-missing-meta"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scope := model.NewSearchContext("visibility-user", tt.user.GetContentRestrictions(), tt.user.GetAuthorizedLibraryIDs(tt.requested))
			modelIDs := []string{}
			allowedIDs := make(map[string]bool, len(tt.want))
			for _, id := range tt.want {
				allowedIDs[id] = true
			}
			for _, content := range contents {
				libraryAllowed := scope.LibraryIDs == nil
				for _, id := range scope.LibraryIDs {
					libraryAllowed = libraryAllowed || id == content.libraryID
				}
				if libraryAllowed && tt.user.IsContentAllowed(content.age, content.labels) {
					modelIDs = append(modelIDs, content.id)
				}
				book, err := bookRepo.FindVisibleByIDOrNull(ctx, "book-"+content.id, scope)
				if err != nil || (book != nil) != allowedIDs[content.id] {
					t.Fatalf("visible book lookup %s=%+v, err=%v; allowed=%v", content.id, book, err, allowedIDs[content.id])
				}
				series, err := seriesRepo.FindVisibleByIDOrNull(ctx, content.id, scope)
				if err != nil || (series != nil) != allowedIDs[content.id] {
					t.Fatalf("visible series lookup %s=%+v, err=%v; allowed=%v", content.id, series, err, allowedIDs[content.id])
				}
			}
			assertVisibilityIDs(t, modelIDs, tt.want)
			pageable := model.NewPageable(0, 100)
			books, err := bookRepo.FindAllWithSearch(ctx, model.BookSearch{}, scope, pageable)
			if err != nil {
				t.Fatalf("visible book search: %v", err)
			}
			bookIDs := make([]string, len(books.Content))
			for i, book := range books.Content {
				bookIDs[i] = book.SeriesID
			}
			assertVisibilityIDs(t, bookIDs, tt.want)
			series, err := seriesRepo.FindAllWithSearch(ctx, model.SeriesSearch{}, scope, pageable)
			if err != nil {
				t.Fatalf("visible series search: %v", err)
			}
			seriesIDs := make([]string, len(series.Content))
			for i, item := range series.Content {
				seriesIDs[i] = item.ID
			}
			assertVisibilityIDs(t, seriesIDs, tt.want)
			if books.TotalElements != int64(len(tt.want)) || series.TotalElements != int64(len(tt.want)) {
				t.Fatalf("visible totals books=%d, series=%d, want %d", books.TotalElements, series.TotalElements, len(tt.want))
			}
			candidate := bookRepo.buildNextBookCandidateQuery(model.BookSearch{}, scope, nextBookCandidateOptions{requireActiveReady: true, excludeCompleted: true})
			fromSQL, nextArgs := buildNextBookCandidateFromClause("", scope.UserID, candidate.joins)
			nextQuery := "SELECT b.series_id " + fromSQL + " WHERE " + candidate.whereSQL
			nextArgs = append(nextArgs, candidate.whereArgs...)
			var nextIDs []string
			if err := db.SelectContext(ctx, &nextIDs, db.Rebind(nextQuery), nextArgs...); err != nil {
				t.Fatalf("visible next candidates: %v", err)
			}
			assertVisibilityIDs(t, nextIDs, tt.want)
			next, err := bookRepo.FindAllRandomNextOrNull(ctx, "missing-anchor", model.BookSearch{}, scope)
			if err != nil || (next == nil) != (len(tt.want) == 0) {
				t.Fatalf("random next=%+v, err=%v; visible candidate count=%d", next, err, len(tt.want))
			}
			if next != nil && !allowedIDs[next.SeriesID] {
				t.Fatalf("random next returned invisible book %+v", next)
			}
		})
	}
	if book, err := bookRepo.FindByIDOrNull(ctx, "book-s-old", "visibility-user"); err != nil || book == nil {
		t.Fatalf("raw book lookup changed: book=%+v, err=%v", book, err)
	}
	if series, err := seriesRepo.FindByIDOrNull(ctx, "s-old", "visibility-user"); err != nil || series == nil {
		t.Fatalf("raw series lookup changed: series=%+v, err=%v", series, err)
	}
	if book, err := bookRepo.FindVisibleByIDOrNull(ctx, "missing", model.EmptySearchContext()); err != nil || book != nil {
		t.Fatalf("missing visible book=%+v, err=%v", book, err)
	}
	if series, err := seriesRepo.FindVisibleByIDOrNull(ctx, "missing", model.EmptySearchContext()); err != nil || series != nil {
		t.Fatalf("missing visible series=%+v, err=%v", series, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := bookRepo.FindVisibleByIDOrNull(canceled, "book-s-young", model.EmptySearchContext()); !errors.Is(err, context.Canceled) {
		t.Fatalf("book lookup did not propagate cancellation: %v", err)
	}
	if _, err := seriesRepo.FindVisibleByIDOrNull(canceled, "s-young", model.EmptySearchContext()); !errors.Is(err, context.Canceled) {
		t.Fatalf("series lookup did not propagate cancellation: %v", err)
	}
}

func TestCollectionMembershipSearch_IntegrationJSONRelation(t *testing.T) {
	db := setupPostgresTestDB(t)
	contents := seedContentVisibilityFixture(t, db)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO collection (id, name, ordered, filtered, series_ids, created_at, updated_at)
		VALUES ('col-ordered', 'Ordered', true, false, $1, NOW(), NOW()),
		       ('col-empty', 'Empty', true, false, $2, NOW(), NOW()),
		       ('col-sql-null', 'SQL Null', true, false, NULL, NOW(), NOW()),
		       ('col-json-null', 'JSON Null', true, false, $3, NOW(), NOW())
	`, []byte(`["s-old-safe", "s-young-blocked", "s-young", null, "s-old"]`), []byte(`[]`), []byte(`null`)); err != nil {
		t.Fatalf("insert JSON collections: %v", err)
	}
	repo := &SeriesDtoRepository{db: db}
	search := model.SeriesSearch{Condition: &model.CollectionIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "col-ordered"}}}
	scope := model.SearchContext{
		UserID:     "visibility-user",
		LibraryIDs: []string{"lib-a"},
		Restrictions: model.ContentRestrictions{
			AgeRestriction: &model.AgeRestriction{Age: 12, Restriction: model.AllowExcludeAllowOnly},
			LabelsAllow:    []string{"safe"},
			LabelsExclude:  []string{"blocked"},
		},
	}
	for index, wantID := range []string{"s-old-safe", "s-young"} {
		page, err := repo.FindAllWithSearch(ctx, search, scope, model.NewPageable(index, 1, model.Sort{Property: "collection.number", Direction: "ASC"}))
		if err != nil {
			t.Fatalf("scoped collection search page %d: %v", index, err)
		}
		if page.TotalElements != 2 || len(page.Content) != 1 || page.Content[0].ID != wantID {
			t.Fatalf("page %d=%+v, want total=2, member=%s", index, page, wantID)
		}
	}
	for _, collectionID := range []string{"col-ordered", "col-empty", "col-sql-null", "col-json-null"} {
		search := model.SeriesSearch{Condition: &model.CollectionIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIsNot, Value: collectionID}}}
		page, err := repo.FindAllWithSearch(ctx, search, model.EmptySearchContext(), model.NewPageable(0, 100))
		if err != nil {
			t.Fatalf("collection exclusion %s: %v", collectionID, err)
		}
		wantIDs := []string{}
		for _, content := range contents {
			if collectionID == "col-ordered" && (content.id == "s-old-safe" || content.id == "s-young-blocked" || content.id == "s-young" || content.id == "s-old") {
				continue
			}
			wantIDs = append(wantIDs, content.id)
		}
		gotIDs := make([]string, len(page.Content))
		for i, series := range page.Content {
			gotIDs[i] = series.ID
		}
		assertVisibilityIDs(t, gotIDs, wantIDs)
		if page.TotalElements != int64(len(wantIDs)) {
			t.Fatalf("collection exclusion total=%d, want %d", page.TotalElements, len(wantIDs))
		}
		if collectionID != "col-ordered" {
			search.Condition = &model.CollectionIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: collectionID}}
			page, err = repo.FindAllWithSearch(ctx, search, model.EmptySearchContext(), model.NewPageable(0, 100))
			if err != nil || page.TotalElements != 0 || len(page.Content) != 0 {
				t.Fatalf("empty collection membership %s=%+v, err=%v", collectionID, page, err)
			}
		}
	}
}
