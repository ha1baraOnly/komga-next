package postgres

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/koreader"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBookRepository_FindAllByHashKoreaderIntegration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "media", "book", "series", "library")
	ctx := context.Background()

	for _, statement := range []string{
		`INSERT INTO library (id, name, created_at, updated_at) VALUES ('lib-koreader', 'KOReader Library', NOW(), NOW())`,
		`INSERT INTO series (id, library_id, name, url, book_count, one_shot, file_last_modified, created_at, updated_at)
		 VALUES ('series-koreader', 'lib-koreader', 'series-koreader', '/', 3, false, NOW(), NOW(), NOW())`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed KOReader fixture: %v", err)
		}
	}
	for _, row := range []struct {
		id   string
		hash string
	}{
		{id: "book-koreader-a", hash: "partial-md5-same"},
		{id: "book-koreader-b", hash: "partial-md5-same"},
		{id: "book-koreader-other", hash: "partial-md5-other"},
	} {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, file_hash_koreader, one_shot, file_last_modified, created_at, updated_at)
			VALUES ($1, 'series-koreader', 'lib-koreader', $1, '/', 1, 1, '', $2, false, NOW(), NOW(), NOW())
		`, row.id, row.hash); err != nil {
			t.Fatalf("insert book %s: %v", row.id, err)
		}
	}

	repo := NewBookRepository(db)
	books, err := repo.FindAllByHashKoreader(ctx, "partial-md5-same")
	require.NoError(t, err)
	require.Len(t, books, 2)
	ids := []string{books[0].ID, books[1].ID}
	sort.Strings(ids)
	assert.Equal(t, []string{"book-koreader-a", "book-koreader-b"}, ids)

	books, err = repo.FindAllByHashKoreader(ctx, "missing")
	require.NoError(t, err)
	assert.Empty(t, books)
}

type koreaderIntegrationUsers struct {
	service.UserService
	user *model.KomgaUser
}

func (u *koreaderIntegrationUsers) AuthenticateByApiKey(_ context.Context, key string) (*model.KomgaUser, error) {
	if key != "test-key" {
		return nil, errors.New("invalid key")
	}
	return u.user, nil
}

func (u *koreaderIntegrationUsers) FindByID(_ context.Context, _ string) (*model.KomgaUser, error) {
	return u.user, nil
}

type koreaderIntegrationMedia struct {
	repository.MediaRepository
	calls int
}

func (m *koreaderIntegrationMedia) FindByBookID(_ context.Context, bookID string) (*model.Media, error) {
	m.calls++
	return &model.Media{BookID: bookID, MediaType: "application/pdf", PageCount: 10}, nil
}

type koreaderIntegrationProgress struct {
	service.ReadProgressService
	reads, writes  int
	bookID, userID string
}

func (p *koreaderIntegrationProgress) GetProgress(_ context.Context, bookID, userID string) (*model.ReadProgress, error) {
	p.reads++
	p.bookID, p.userID = bookID, userID
	return &model.ReadProgress{Page: 1}, nil
}

func (p *koreaderIntegrationProgress) MarkProgress(_ context.Context, bookID, userID string, _ int, _ bool, _ *model.R2Locator) error {
	p.writes++
	p.bookID, p.userID = bookID, userID
	return nil
}

func TestKoreaderRoutes_PostgresVisibilityIntegration(t *testing.T) {
	db := setupPostgresTestDB(t)
	seedContentVisibilityFixture(t, db)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `UPDATE book SET file_hash_koreader = id,
		deleted_date = CASE WHEN id = 'book-s-young' THEN NOW() ELSE NULL END`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE book SET file_hash_koreader = 'mixed' WHERE id IN ('book-s-old', 'book-s-null-age-safe')`)
	require.NoError(t, err)

	age := 12
	condition := string(model.AllowExcludeAllowOnly)
	users := &koreaderIntegrationUsers{user: &model.KomgaUser{ID: "visibility-user", Roles: model.UserRoles{model.UserRoleKoreaderSync}, SharedLibraryIDs: model.StringSlice{"lib-a"}, AgeRestriction: &age, AgeCondition: &condition, LabelsAllow: model.StringSlice{"safe"}, LabelsExclude: model.StringSlice{"blocked"}}}
	media := &koreaderIntegrationMedia{}
	progress := &koreaderIntegrationProgress{}
	controller := koreader.NewKoreaderSyncController(NewBookRepository(db), media, progress, users)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/koreader")
	group.Use(middleware.InjectAPIKeyFromHeader("X-Auth-User"), middleware.AuthMiddleware(middleware.AuthConfig{UserService: users}), middleware.RequireRole(string(model.UserRoleKoreaderSync)))
	controller.RegisterProtectedRoutes(group)

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, tt := range []struct {
			name, hash, bookID string
			status             int
		}{
			{name: "soft deleted", hash: "book-s-young", status: http.StatusNotFound},
			{name: "outside library", hash: "book-s-other-lib", status: http.StatusNotFound},
			{name: "excluded label", hash: "book-s-young-blocked", status: http.StatusNotFound},
			{name: "hidden duplicate", hash: "mixed", bookID: "book-s-null-age-safe", status: http.StatusOK},
		} {
			t.Run(method+"/"+tt.name, func(t *testing.T) {
				media.calls, progress.reads, progress.writes = 0, 0, 0
				path := "/koreader/syncs/progress/" + tt.hash
				body := ""
				if method == http.MethodPut {
					path = "/koreader/syncs/progress"
					body = `{"document":"` + tt.hash + `","progress":"1","percentage":0.1}`
				}
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				req.Header.Set("X-Auth-User", "test-key")
				req.Header.Set("Content-Type", "application/json")
				response := httptest.NewRecorder()
				router.ServeHTTP(response, req)
				require.Equal(t, tt.status, response.Code, response.Body.String())
				if tt.status == http.StatusOK {
					assert.Equal(t, 1, media.calls)
					assert.Equal(t, 1, progress.reads+progress.writes)
					assert.Equal(t, tt.bookID, progress.bookID)
					assert.Equal(t, "visibility-user", progress.userID)
				} else {
					assert.Zero(t, media.calls)
					assert.Zero(t, progress.reads+progress.writes)
				}
			})
		}
	}
}

func TestBookRepository_FindAllVisibleByHashKoreaderIntegration(t *testing.T) {
	db := setupPostgresTestDB(t)
	contents := seedContentVisibilityFixture(t, db)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `UPDATE book SET file_hash_koreader = 'shared-hash',
		deleted_date = CASE WHEN id = 'book-s-young' THEN NOW() ELSE NULL END`)
	require.NoError(t, err)

	age := 12
	excludeAge := 18
	allowOnly := string(model.AllowExcludeAllowOnly)
	exclude := string(model.AllowExcludeExclude)
	admin := model.KomgaUser{Roles: model.UserRoles{model.UserRoleAdmin}}
	allActive := make([]string, 0, len(contents)-1)
	for _, content := range contents {
		if content.id != "s-young" {
			allActive = append(allActive, "book-"+content.id)
		}
	}
	tests := []struct {
		name string
		user model.KomgaUser
		want []string
	}{
		{name: "unrestricted excludes soft deleted", user: admin, want: allActive},
		{name: "restricted empty libraries", user: model.KomgaUser{}, want: []string{}},
		{name: "authorized library with positive OR and excluded label", user: model.KomgaUser{SharedLibraryIDs: model.StringSlice{"lib-a"}, AgeRestriction: &age, AgeCondition: &allowOnly, LabelsAllow: model.StringSlice{"safe"}, LabelsExclude: model.StringSlice{"blocked"}}, want: []string{"book-s-old-safe", "book-s-null-age-safe"}},
		{name: "excluded age and label", user: model.KomgaUser{Roles: admin.Roles, AgeRestriction: &excludeAge, AgeCondition: &exclude, LabelsExclude: model.StringSlice{"blocked"}}, want: []string{"book-s-null-age-safe", "book-s-null-labels", "book-s-json-null", "book-s-missing-meta", "book-s-other-lib"}},
	}
	repo := NewBookRepository(db)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scope := model.NewSearchContext("visibility-user", tt.user.GetContentRestrictions(), tt.user.GetAuthorizedLibraryIDs(nil))
			books, err := repo.FindAllVisibleByHashKoreader(ctx, "shared-hash", scope)
			require.NoError(t, err)
			ids := make([]string, len(books))
			for i, book := range books {
				ids[i] = book.ID
			}
			assertVisibilityIDs(t, ids, tt.want)
			missing, err := repo.FindAllVisibleByHashKoreader(ctx, "missing", scope)
			require.NoError(t, err)
			assert.Empty(t, missing)
		})
	}
}

func TestMediaRepository_EpubPositionsExtensionRoundTripIntegration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "media", "book", "series", "library")
	ctx := context.Background()

	for _, statement := range []string{
		`INSERT INTO library (id, name, created_at, updated_at) VALUES ('lib-koreader-media', 'KOReader Media Library', NOW(), NOW())`,
		`INSERT INTO series (id, library_id, name, url, book_count, one_shot, file_last_modified, created_at, updated_at)
		 VALUES ('series-koreader-media', 'lib-koreader-media', 'series-koreader-media', '/', 1, false, NOW(), NOW(), NOW())`,
		`INSERT INTO book (id, series_id, library_id, name, url, number, file_size, file_hash, file_hash_koreader, one_shot, file_last_modified, created_at, updated_at)
		 VALUES ('book-koreader-media', 'series-koreader-media', 'lib-koreader-media', 'book-koreader-media', '/', 1, 1, '', 'hash', false, NOW(), NOW(), NOW())`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed media fixture: %v", err)
		}
	}

	progression := 0.0
	position := 1
	total := 1.0
	extension := &model.MediaExtensionEpub{
		IsFixedLayout: true,
		Positions: model.R2Locators{{
			Href:     "text/ch1.xhtml",
			Type:     "application/xhtml+xml",
			KoboSpan: "kobo.1.1",
			Locations: &model.R2LocatorLocations{
				Progression:      &progression,
				Position:         &position,
				TotalProgression: &total,
			},
		}},
	}
	repo := NewMediaRepository(db)
	require.NoError(t, repo.Upsert(ctx, &model.Media{
		BookID:    "book-koreader-media",
		Status:    model.MediaStatusReady,
		MediaType: "application/epub+zip",
		PageCount: 1,
		Pages:     model.MediaPages{},
		Files:     model.MediaFiles{},
		Extension: extension,
	}))

	got, err := repo.FindByBookID(ctx, "book-koreader-media")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.NotNil(t, got.Extension)
	assert.True(t, got.Extension.IsFixedLayout)
	require.Len(t, got.Extension.Positions, 1)
	locator := got.Extension.Positions[0]
	assert.Equal(t, "text/ch1.xhtml", locator.Href)
	assert.Equal(t, "kobo.1.1", locator.KoboSpan)
	require.NotNil(t, locator.Locations)
	require.NotNil(t, locator.Locations.TotalProgression)
	assert.Equal(t, 1.0, *locator.Locations.TotalProgression)
}
