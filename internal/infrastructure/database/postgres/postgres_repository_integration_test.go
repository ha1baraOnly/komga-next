package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func mustJSONBytes(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json marshal failed: %v", err)
	}
	return b
}

func TestApiKeyRepository_IntegrationCRUD(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableApiKey)

	ctx := context.Background()
	repo := NewApiKeyRepository(db.DB)
	now := time.Now().UTC().Truncate(time.Second)

	apiKey := &model.ApiKey{
		ID:               "ak-1",
		UserID:           "user-1",
		Key:              "secret-1",
		Comment:          "first key",
		CreatedAt:        now,
		LastModifiedDate: now,
	}

	if err := repo.Create(ctx, apiKey); err != nil {
		t.Fatalf("create api key failed: %v", err)
	}

	byID, err := repo.FindByID(ctx, "ak-1")
	if err != nil {
		t.Fatalf("find by id failed: %v", err)
	}
	if byID == nil || byID.Key != "secret-1" {
		t.Fatalf("unexpected api key by id: %+v", byID)
	}

	byKey, err := repo.FindByKey(ctx, "secret-1")
	if err != nil {
		t.Fatalf("find by key failed: %v", err)
	}
	if byKey == nil || byKey.ID != "ak-1" {
		t.Fatalf("unexpected api key by key: %+v", byKey)
	}

	forUser, err := repo.FindByUserID(ctx, "user-1")
	if err != nil {
		t.Fatalf("find by user id failed: %v", err)
	}
	if len(forUser) != 1 || forUser[0].ID != "ak-1" {
		t.Fatalf("unexpected keys for user: %+v", forUser)
	}

	if err := repo.Delete(ctx, "ak-1"); err != nil {
		t.Fatalf("delete api key failed: %v", err)
	}

	missingByID, err := repo.FindByID(ctx, "ak-1")
	if err != nil {
		t.Fatalf("find missing by id failed: %v", err)
	}
	if missingByID != nil {
		t.Fatalf("expected missing api key by id to be nil, got %+v", missingByID)
	}

	missingByKey, err := repo.FindByKey(ctx, "secret-1")
	if err != nil {
		t.Fatalf("find missing by key failed: %v", err)
	}
	if missingByKey != nil {
		t.Fatalf("expected missing api key by key to be nil, got %+v", missingByKey)
	}
}

func TestClientSettingsRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableClientSettingsUser, dbinfra.TableClientSettingsGlobal)

	ctx := context.Background()
	repo := NewClientSettingsRepository(db.DB)

	if err := repo.SaveGlobal(ctx, "g1", "v1", true); err != nil {
		t.Fatalf("save global g1 failed: %v", err)
	}
	if err := repo.SaveGlobal(ctx, "g2", "v2", false); err != nil {
		t.Fatalf("save global g2 failed: %v", err)
	}

	allGlobal, err := repo.FindAllGlobal(ctx, false)
	if err != nil {
		t.Fatalf("find all global failed: %v", err)
	}
	if len(allGlobal) != 2 {
		t.Fatalf("unexpected global settings count: got %d, want 2", len(allGlobal))
	}

	unauthorizedOnly, err := repo.FindAllGlobal(ctx, true)
	if err != nil {
		t.Fatalf("find unauthorized global failed: %v", err)
	}
	if len(unauthorizedOnly) != 1 {
		t.Fatalf("unexpected unauthorized global count: got %d, want 1", len(unauthorizedOnly))
	}
	if dto, ok := unauthorizedOnly["g1"]; !ok || dto.AllowUnauthorized == nil || !*dto.AllowUnauthorized {
		t.Fatalf("unexpected unauthorized dto: %+v", unauthorizedOnly)
	}

	if err := repo.SaveForUser(ctx, "u-1", "theme", "dark"); err != nil {
		t.Fatalf("save for user failed: %v", err)
	}
	if err := repo.SaveForUser(ctx, "u-1", "lang", "en"); err != nil {
		t.Fatalf("save for user lang failed: %v", err)
	}

	userSettings, err := repo.FindAllUser(ctx, "u-1")
	if err != nil {
		t.Fatalf("find all user settings failed: %v", err)
	}
	if len(userSettings) != 2 {
		t.Fatalf("unexpected user settings count: got %d, want 2", len(userSettings))
	}
	if userSettings["theme"].AllowUnauthorized != nil {
		t.Fatal("user setting dto should have nil AllowUnauthorized")
	}

	if err := repo.DeleteGlobalByKeys(ctx, nil); err != nil {
		t.Fatalf("delete global by empty keys should not fail: %v", err)
	}
	if err := repo.DeleteGlobalByKeys(ctx, []string{"g2"}); err != nil {
		t.Fatalf("delete global by key failed: %v", err)
	}

	remainingGlobal, err := repo.FindAllGlobal(ctx, false)
	if err != nil {
		t.Fatalf("find remaining global failed: %v", err)
	}
	if len(remainingGlobal) != 1 {
		t.Fatalf("unexpected remaining global count: got %d, want 1", len(remainingGlobal))
	}

	if err := repo.DeleteByUserIDAndKeys(ctx, "u-1", nil); err != nil {
		t.Fatalf("delete user by empty keys should not fail: %v", err)
	}
	if err := repo.DeleteByUserIDAndKeys(ctx, "u-1", []string{"theme"}); err != nil {
		t.Fatalf("delete user key failed: %v", err)
	}

	afterKeyDelete, err := repo.FindAllUser(ctx, "u-1")
	if err != nil {
		t.Fatalf("find user settings after key delete failed: %v", err)
	}
	if len(afterKeyDelete) != 1 {
		t.Fatalf("unexpected user settings count after key delete: got %d, want 1", len(afterKeyDelete))
	}

	if err := repo.DeleteByUserID(ctx, "u-1"); err != nil {
		t.Fatalf("delete by user id failed: %v", err)
	}
	afterUserDelete, err := repo.FindAllUser(ctx, "u-1")
	if err != nil {
		t.Fatalf("find user settings after user delete failed: %v", err)
	}
	if len(afterUserDelete) != 0 {
		t.Fatalf("expected no user settings after delete by user id, got %+v", afterUserDelete)
	}

	if err := repo.DeleteAll(ctx); err != nil {
		t.Fatalf("delete all settings failed: %v", err)
	}
	finalGlobal, err := repo.FindAllGlobal(ctx, false)
	if err != nil {
		t.Fatalf("find globals after delete all failed: %v", err)
	}
	if len(finalGlobal) != 0 {
		t.Fatalf("expected no global settings after delete all, got %+v", finalGlobal)
	}
}

func TestUserRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableUser, dbinfra.TableServerSettings)

	ctx := context.Background()
	repoAny := NewUserRepository(db.DB)
	repo, ok := repoAny.(*UserRepositoryImpl)
	if !ok {
		t.Fatalf("unexpected user repository type: %T", repoAny)
	}
	now := time.Now().UTC().Truncate(time.Second)

	age := 18
	ageCondition := string(model.AllowExcludeExclude)
	sharedAll := false

	user := &model.KomgaUser{
		ID:                 "u-1",
		Email:              "alice@example.com",
		Password:           "pw-1",
		Roles:              model.UserRoles{model.UserRoleAdmin, model.UserRoleKoboSync},
		AgeRestriction:     &age,
		AgeCondition:       &ageCondition,
		LabelsAllow:        model.StringSlice{"vip"},
		LabelsExclude:      model.StringSlice{"adult"},
		SharedLibraryIDs:   model.StringSlice{"lib-1", "lib-2"},
		SharedAllLibraries: &sharedAll,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	if err := repo.Create(ctx, user); err != nil {
		t.Fatalf("create user failed: %v", err)
	}

	exists, err := repo.ExistsByEmail(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("exists by email failed: %v", err)
	}
	if !exists {
		t.Fatal("expected user to exist by email")
	}

	count, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("count users failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("unexpected user count: got %d, want 1", count)
	}

	foundByID, err := repo.FindByID(ctx, "u-1")
	if err != nil {
		t.Fatalf("find by id failed: %v", err)
	}
	if foundByID.Email != "alice@example.com" || !foundByID.HasRole(model.UserRoleAdmin) {
		t.Fatalf("unexpected user from find by id: %+v", foundByID)
	}

	user.Email = "alice.new@example.com"
	user.Password = "pw-2"
	user.AuthVersion = 5
	user.UpdatedAt = now.Add(time.Hour)
	if err := repo.Update(ctx, user); err != nil {
		t.Fatalf("update user failed: %v", err)
	}

	updated, err := repo.FindByEmail(ctx, "alice.new@example.com")
	if err != nil {
		t.Fatalf("find by updated email failed: %v", err)
	}
	if updated.Password != "pw-2" {
		t.Fatalf("ordinary update must preserve auth version 4, got password=%q authVersion=%d", updated.Password, updated.AuthVersion)
	}

	sharedAll = true
	user.SharedAllLibraries = &sharedAll
	user.AuthVersion = 6
	user.LabelsAllow = model.StringSlice{"vip", "preview"}
	user.UpdatedAt = now.Add(2 * time.Hour)
	if err := repo.Upsert(ctx, user); err != nil {
		t.Fatalf("upsert user failed: %v", err)
	}

	allUsers, err := repo.FindAll(ctx)
	if err != nil {
		t.Fatalf("find all users failed: %v", err)
	}
	if len(allUsers) != 1 {
		t.Fatalf("unexpected user list length: got %d, want 1", len(allUsers))
	}
	if allUsers[0].SharedAllLibraries == nil || !*allUsers[0].SharedAllLibraries {
		t.Fatalf("ordinary upsert must preserve auth version 4, got %+v authVersion=%d", allUsers[0].SharedAllLibraries, allUsers[0].AuthVersion)
	}
	versionBefore, err := repo.FindAuthVersion(ctx, "u-1")
	if err != nil || versionBefore != 0 {
		t.Fatalf("initial auth version=%d err=%v", versionBefore, err)
	}
	if err := repo.UpdatePasswordAndIncrementAuthVersion(ctx, "u-1", "pw-3", now.Add(3*time.Hour)); err != nil {
		t.Fatalf("increment auth version on password reset failed: %v", err)
	}
	resetUser, err := repo.FindByID(ctx, "u-1")
	if err != nil || resetUser.Password != "pw-3" {
		t.Fatalf("unexpected password reset row: user=%+v err=%v", resetUser, err)
	}
	versionAfter, err := repo.FindAuthVersion(ctx, "u-1")
	if err != nil || versionAfter != 1 {
		t.Fatalf("auth version after reset=%d err=%v", versionAfter, err)
	}

	if err := repo.Delete(ctx, "u-1"); err != nil {
		t.Fatalf("delete user failed: %v", err)
	}

	_, err = repo.FindByID(ctx, "u-1")
	if !errors.Is(err, model.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestAuthenticationActivityRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableAuthenticationActivity)

	ctx := context.Background()
	repo := NewAuthenticationActivityRepository(db)
	now := time.Now().UTC().Truncate(time.Second)

	newer := &model.AuthenticationActivity{
		UserID:        ptr("u-1"),
		Email:         ptr("alice@example.com"),
		ApiKeyID:      ptr("ak-1"),
		ApiKeyComment: ptr("device"),
		IP:            ptr("127.0.0.1"),
		UserAgent:     ptr("test-agent"),
		Success:       true,
		Source:        ptr("API_KEY"),
		Error:         nil,
		DateTime:      time.Time{},
	}
	if err := repo.Create(ctx, newer); err != nil {
		t.Fatalf("create newer activity failed: %v", err)
	}
	if newer.ID == "" {
		t.Fatal("expected create to auto-generate activity id")
	}

	older := &model.AuthenticationActivity{
		ID:            "act-old",
		UserID:        ptr("u-1"),
		Email:         ptr("alice@example.com"),
		ApiKeyID:      ptr("ak-1"),
		ApiKeyComment: ptr("old"),
		IP:            ptr("127.0.0.2"),
		UserAgent:     ptr("old-agent"),
		Success:       false,
		Source:        ptr("API_KEY"),
		Error:         ptr("expired"),
		DateTime:      now.Add(-48 * time.Hour),
	}
	if err := repo.Create(ctx, older); err != nil {
		t.Fatalf("create older activity failed: %v", err)
	}

	items, total, err := repo.FindByUserID(ctx, "u-1", 0, 10)
	if err != nil {
		t.Fatalf("find by user id failed: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("unexpected find by user id result: total=%d len=%d", total, len(items))
	}

	recent, err := repo.FindRecent(ctx, 1)
	if err != nil {
		t.Fatalf("find recent failed: %v", err)
	}
	if len(recent) != 1 {
		t.Fatalf("expected exactly one recent activity, got %d", len(recent))
	}

	latest, err := repo.FindLatestByUserID(ctx, "u-1")
	if err != nil {
		t.Fatalf("find latest by user id failed: %v", err)
	}
	if latest == nil || latest.ID == "" {
		t.Fatalf("unexpected latest activity: %+v", latest)
	}

	all, totalAll, err := repo.FindAll(ctx, 0, 10)
	if err != nil {
		t.Fatalf("find all failed: %v", err)
	}
	if totalAll != 2 || len(all) != 2 {
		t.Fatalf("unexpected find all result: total=%d len=%d", totalAll, len(all))
	}

	deletedCount, err := repo.DeleteOlderThan(ctx, 1)
	if err != nil {
		t.Fatalf("delete older than failed: %v", err)
	}
	if deletedCount != 1 {
		t.Fatalf("unexpected deleted count: got %d, want 1", deletedCount)
	}

	afterDelete, totalAfter, err := repo.FindAll(ctx, 0, 10)
	if err != nil {
		t.Fatalf("find all after delete failed: %v", err)
	}
	if totalAfter != 1 || len(afterDelete) != 1 {
		t.Fatalf("unexpected state after delete older than: total=%d len=%d", totalAfter, len(afterDelete))
	}

	missingLatest, err := repo.FindLatestByUserID(ctx, "missing-user")
	if err != nil {
		t.Fatalf("find latest for missing user failed: %v", err)
	}
	if missingLatest != nil {
		t.Fatalf("expected nil latest for missing user, got %+v", missingLatest)
	}
}

func TestReferentialRepository_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db,
		dbinfra.TableBookMetadataAggregationAuthor,
		dbinfra.TableBookMetadataAggregationTag,
		dbinfra.TableBookMetadataAggregation,
		dbinfra.TableSeriesMetadata,
		dbinfra.TableSeries,
		dbinfra.TableLibrary,
	)

	ctx := context.Background()
	repo := NewReferentialRepository(db)
	now := time.Now().UTC().Truncate(time.Second)

	if _, err := db.ExecContext(ctx, `
		INSERT INTO library (id, name, created_at, updated_at)
		VALUES
			('lib-1', 'Library 1', $1, $1),
			('lib-2', 'Library 2', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert libraries failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO series (id, library_id, name, created_at, updated_at)
		VALUES
			('s-1', 'lib-1', 'Series One', $1, $1),
			('s-2', 'lib-2', 'Series Two', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert series failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO series_metadata (
			series_id, title, title_sort, status, reading_direction, summary, publisher,
			age_rating, language, total_book_count,
			genres, tags, sharing_labels,
			created_at, updated_at
		)
		VALUES
			($1, 'Series One', 'Series One', 'ENDED', 'LEFT_TO_RIGHT', 'summary-1', 'pub-a', 12, 'en', 10, $2, $3, $4, $5, $5),
			($6, 'Series Two', 'Series Two', 'ONGOING', 'LEFT_TO_RIGHT', 'summary-2', 'pub-b', 18, 'ja', 20, $7, $8, $9, $5, $5)
	`,
		"s-1", mustJSONBytes(t, []string{"Fantasy", "Action"}), mustJSONBytes(t, []string{"tag-s1", "tag-common"}), mustJSONBytes(t, []string{"label-a", "label-b"}), now,
		"s-2", mustJSONBytes(t, []string{"Drama"}), mustJSONBytes(t, []string{"tag-s2", "tag-common"}), mustJSONBytes(t, []string{"label-c"}),
	); err != nil {
		t.Fatalf("insert series metadata failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation_author (series_id, name, role)
		VALUES
			('s-1', 'Alice', 'WRITER'),
			('s-1', 'Bob', 'ARTIST'),
			('s-2', 'Alice', 'WRITER')
	`); err != nil {
		t.Fatalf("insert aggregation authors failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation_tag (series_id, tag)
		VALUES
			('s-1', 'tag-a'),
			('s-1', 'tag-b'),
			('s-2', 'tag-c')
	`); err != nil {
		t.Fatalf("insert aggregation tags failed: %v", err)
	}

	releaseS1 := now.AddDate(-1, 0, 0)
	releaseS2 := now.AddDate(-2, 0, 0)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation (series_id, release_date, summary, summary_number, authors, tags, created_at, updated_at)
		VALUES
			('s-1', $1, 'summary-1', '1', $2, $3, $4, $4),
			('s-2', $5, 'summary-2', '2', $6, $7, $4, $4)
	`,
		releaseS1, mustJSONBytes(t, []map[string]string{{"name": "Alice", "role": "WRITER"}}), mustJSONBytes(t, []string{"tag-a", "tag-b"}), now,
		releaseS2, mustJSONBytes(t, []map[string]string{{"name": "Bob", "role": "ARTIST"}}), mustJSONBytes(t, []string{"tag-c"}),
	); err != nil {
		t.Fatalf("insert aggregation rows failed: %v", err)
	}

	authorNames, err := repo.FindAllAuthorNames(ctx, "", nil)
	if err != nil {
		t.Fatalf("find all author names failed: %v", err)
	}
	if !reflect.DeepEqual(authorNames, []string{"Alice", "Bob"}) {
		t.Fatalf("unexpected author names: got %v", authorNames)
	}

	authorRoles, err := repo.FindAllAuthorRoles(ctx, nil)
	if err != nil {
		t.Fatalf("find all author roles failed: %v", err)
	}
	if !reflect.DeepEqual(authorRoles, []string{"ARTIST", "WRITER"}) {
		t.Fatalf("unexpected author roles: got %v", authorRoles)
	}

	genresAll, err := repo.FindAllGenres(ctx, nil)
	if err != nil {
		t.Fatalf("find all genres failed: %v", err)
	}
	if !reflect.DeepEqual(genresAll, []string{"Action", "Drama", "Fantasy"}) {
		t.Fatalf("unexpected genres (all): got %v", genresAll)
	}

	genresLib1, err := repo.FindAllGenres(ctx, []string{"lib-1"})
	if err != nil {
		t.Fatalf("find genres by lib-1 failed: %v", err)
	}
	if !reflect.DeepEqual(genresLib1, []string{"Action", "Fantasy"}) {
		t.Fatalf("unexpected genres (lib-1): got %v", genresLib1)
	}

	seriesTags, err := repo.FindAllSeriesTags(ctx, nil)
	if err != nil {
		t.Fatalf("find all series tags failed: %v", err)
	}
	if !reflect.DeepEqual(seriesTags, []string{"tag-common", "tag-s1", "tag-s2"}) {
		t.Fatalf("unexpected series tags: got %v", seriesTags)
	}

	bookTagsLib1, err := repo.FindAllBookTags(ctx, []string{"lib-1"})
	if err != nil {
		t.Fatalf("find book tags by lib-1 failed: %v", err)
	}
	if !reflect.DeepEqual(bookTagsLib1, []string{"tag-a", "tag-b"}) {
		t.Fatalf("unexpected book tags for lib-1: got %v", bookTagsLib1)
	}

	languagesLib1, err := repo.FindAllLanguages(ctx, []string{"lib-1"})
	if err != nil {
		t.Fatalf("find languages by lib-1 failed: %v", err)
	}
	if !reflect.DeepEqual(languagesLib1, []string{"en"}) {
		t.Fatalf("unexpected languages for lib-1: got %v", languagesLib1)
	}

	publishersPage1, totalPublishers, err := repo.FindAllPublishersPaged(ctx, nil, 1, 1)
	if err != nil {
		t.Fatalf("find paged publishers failed: %v", err)
	}
	if totalPublishers != 2 || len(publishersPage1) != 1 {
		t.Fatalf("unexpected paged publishers result: total=%d page=%v", totalPublishers, publishersPage1)
	}

	agesLib2, err := repo.FindAllAgeRatings(ctx, []string{"lib-2"})
	if err != nil {
		t.Fatalf("find age ratings by lib-2 failed: %v", err)
	}
	if len(agesLib2) != 1 || agesLib2[0] == nil || *agesLib2[0] != 18 {
		t.Fatalf("unexpected age ratings for lib-2: %+v", agesLib2)
	}

	sharingLabelsLib1, err := repo.FindAllSharingLabels(ctx, []string{"lib-1"})
	if err != nil {
		t.Fatalf("find sharing labels by lib-1 failed: %v", err)
	}
	if !reflect.DeepEqual(sharingLabelsLib1, []string{"label-a", "label-b"}) {
		t.Fatalf("unexpected sharing labels for lib-1: got %v", sharingLabelsLib1)
	}

	releaseDatesLib1, err := repo.FindAllSeriesReleaseDates(ctx, []string{"lib-1"})
	if err != nil {
		t.Fatalf("find release dates by lib-1 failed: %v", err)
	}
	if len(releaseDatesLib1) != 1 || !releaseDatesLib1[0].Equal(releaseS1) {
		t.Fatalf("unexpected release dates for lib-1: got %v", releaseDatesLib1)
	}

	tagsMerged, err := repo.FindAllSeriesAndBookTags(ctx, []string{"lib-1"})
	if err != nil {
		t.Fatalf("find merged tags by lib-1 failed: %v", err)
	}
	sort.Strings(tagsMerged)
	if !reflect.DeepEqual(tagsMerged, []string{"tag-a", "tag-b", "tag-common", "tag-s1"}) {
		t.Fatalf("unexpected merged tags for lib-1: got %v", tagsMerged)
	}
}
