package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// setupPageHashFixtures 插入 library/series/book/media 测试数据。
// pagesSpec: bookID -> 每页 fileHash 列表（空串表示无 hash）
func setupPageHashFixtures(t *testing.T, ctx context.Context, repo *PageHashRepositoryImpl, db *dbinfra.DB, pagesSpec map[string][]string) {
	t.Helper()

	mustExec := func(query string, args ...interface{}) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("exec failed: %v\nquery: %s", err, query)
		}
	}

	mustExec(`INSERT INTO library (id, name, root) VALUES ('lib1', 'Lib', '/lib') ON CONFLICT DO NOTHING`)
	mustExec(`INSERT INTO series (id, library_id, name, url) VALUES ('ser1', 'lib1', 'Ser', '/ser') ON CONFLICT DO NOTHING`)

	bookIndex := 0
	for bookID, hashes := range pagesSpec {
		bookIndex++
		mustExec(`INSERT INTO book (id, series_id, library_id, name, url, created_at, updated_at)
			VALUES ($1, 'ser1', 'lib1', $2, $3, now(), now()) ON CONFLICT DO NOTHING`,
			bookID, bookID, fmt.Sprintf("/books/%s.cbz", bookID))

		pages := make([]map[string]interface{}, len(hashes))
		for i, hash := range hashes {
			page := map[string]interface{}{
				"fileName":  fmt.Sprintf("page%02d.jpg", i+1),
				"mediaType": "image/jpeg",
				"width":     800,
				"height":    1200,
				"fileSize":  1000 + i,
			}
			if hash != "" {
				page["fileHash"] = hash
			}
			pages[i] = page
		}
		pagesJSON, err := json.Marshal(pages)
		if err != nil {
			t.Fatal(err)
		}
		mustExec(`INSERT INTO media (book_id, status, media_type, page_count, pages, created_at, updated_at)
			VALUES ($1, 'READY', 'application/zip', $2, $3, now(), now()) ON CONFLICT (book_id) DO UPDATE SET pages = EXCLUDED.pages`,
			bookID, len(hashes), pagesJSON)
	}
	_ = repo
}

func TestPageHashRepository_UnknownAggregation(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "media", "book", "series", "library", "page_hash_known", "page_hash_thumbnail")

	repo := NewPageHashRepository(db).(*PageHashRepositoryImpl)
	setupPageHashFixtures(t, ctx, repo, db, map[string][]string{
		// dup-a 出现在 book1 两页 + book2 一页（行数 3）；dup-b 出现在 book2/book3 各一页；
		// solo 只在 book3 出现一次，不应聚合为 unknown；空 hash 行不参与
		"book1": {"dup-a", "dup-a", "other1", ""},
		"book2": {"dup-a", "dup-b"},
		"book3": {"dup-b", "solo"},
	})

	unknowns, total, err := repo.FindAllUnknown(ctx, nil, 1, 20)
	if err != nil {
		t.Fatalf("FindAllUnknown failed: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected 2 unknown hashes, got %d", total)
	}
	byHash := map[string]*model.PageHashUnknown{}
	for _, u := range unknowns {
		byHash[u.Hash] = u
	}
	if len(byHash) != 2 {
		t.Fatalf("expected 2 unknown rows, got %d", len(byHash))
	}
	if byHash["dup-a"].MatchCount != 3 {
		t.Errorf("dup-a matchCount expected 3, got %d", byHash["dup-a"].MatchCount)
	}
	if byHash["dup-b"].MatchCount != 2 {
		t.Errorf("dup-b matchCount expected 2, got %d", byHash["dup-b"].MatchCount)
	}
	if _, ok := byHash["solo"]; ok {
		t.Errorf("solo should not be aggregated as unknown")
	}
	// fileSize: dup-a 页 fileSize 为 1000+0=1000（min 值）
	if byHash["dup-a"].Size != 1000 {
		t.Errorf("dup-a size expected 1000, got %d", byHash["dup-a"].Size)
	}
}

func TestPageHashRepository_KnownLifecycle(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "media", "book", "series", "library", "page_hash_known", "page_hash_thumbnail")

	repo := NewPageHashRepository(db).(*PageHashRepositoryImpl)
	setupPageHashFixtures(t, ctx, repo, db, map[string][]string{
		"book1": {"dup-a", "dup-a"},
		"book2": {"dup-a", "dup-b"},
		"book3": {"dup-b"},
	})

	// 标记 dup-a 为 known DELETE_MANUAL
	size := int64(1000)
	known := &model.PageHashKnown{
		Hash:      "dup-a",
		Action:    model.PageHashActionDeleteManual,
		Size:      &size,
		CreatedAt: time.Now().UTC(),
	}
	if err := repo.CreateKnown(ctx, known); err != nil {
		t.Fatalf("CreateKnown failed: %v", err)
	}
	// 标记 dup-b 为 IGNORE
	knownB := &model.PageHashKnown{
		Hash:      "dup-b",
		Action:    model.PageHashActionIgnore,
		CreatedAt: time.Now().UTC(),
	}
	if err := repo.CreateKnown(ctx, knownB); err != nil {
		t.Fatalf("CreateKnown B failed: %v", err)
	}

	// known 列表：match_count 即时聚合
	knowns, total, err := repo.FindAllKnown(ctx, nil, nil, 1, 20)
	if err != nil {
		t.Fatalf("FindAllKnown failed: %v", err)
	}
	if total != 2 || len(knowns) != 2 {
		t.Fatalf("expected 2 known, got total=%d len=%d", total, len(knowns))
	}
	byHash := map[string]*model.PageHashKnown{}
	for _, k := range knowns {
		byHash[k.Hash] = k
	}
	if byHash["dup-a"].MatchCount != 3 {
		t.Errorf("dup-a matchCount expected 3, got %d", byHash["dup-a"].MatchCount)
	}
	if byHash["dup-b"].MatchCount != 2 {
		t.Errorf("dup-b matchCount expected 2, got %d", byHash["dup-b"].MatchCount)
	}

	// action 过滤
	filtered, totalFiltered, err := repo.FindAllKnown(ctx, []model.PageHashAction{model.PageHashActionDeleteManual}, nil, 1, 20)
	if err != nil {
		t.Fatalf("FindAllKnown filtered failed: %v", err)
	}
	if totalFiltered != 1 || len(filtered) != 1 || filtered[0].Hash != "dup-a" {
		t.Fatalf("action filter expected only dup-a, got total=%d len=%d", totalFiltered, len(filtered))
	}

	// 标记后 unknown 消失
	unknowns, unknownTotal, err := repo.FindAllUnknown(ctx, nil, 1, 20)
	if err != nil {
		t.Fatalf("FindAllUnknown failed: %v", err)
	}
	if unknownTotal != 0 || len(unknowns) != 0 {
		t.Errorf("expected no unknown after marking known, got total=%d len=%d", unknownTotal, len(unknowns))
	}

	// FindKnownByHash 带 match_count
	single, err := repo.FindKnownByHash(ctx, "dup-a")
	if err != nil || single == nil {
		t.Fatalf("FindKnownByHash failed: %v", err)
	}
	if single.MatchCount != 3 {
		t.Errorf("single dup-a matchCount expected 3, got %d", single.MatchCount)
	}

	// UpdateKnown 只改 action + last_modified
	single.Action = model.PageHashActionDeleteAuto
	if err := repo.UpdateKnown(ctx, single); err != nil {
		t.Fatalf("UpdateKnown failed: %v", err)
	}
	updated, err := repo.FindKnownByHash(ctx, "dup-a")
	if err != nil {
		t.Fatalf("re-find failed: %v", err)
	}
	if updated.Action != model.PageHashActionDeleteAuto {
		t.Errorf("expected action DELETE_AUTO, got %s", updated.Action)
	}
	if updated.LastModified == nil {
		t.Errorf("expected last_modified set after update")
	}

	// IncrementDeleteCount
	if err := repo.IncrementDeleteCount(ctx, "dup-a", 2); err != nil {
		t.Fatalf("IncrementDeleteCount failed: %v", err)
	}
	after, _ := repo.FindKnownByHash(ctx, "dup-a")
	if after.DeleteCount != 2 {
		t.Errorf("expected deleteCount 2, got %d", after.DeleteCount)
	}
}

func TestPageHashRepository_MatchesPaging(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "media", "book", "series", "library", "page_hash_known", "page_hash_thumbnail")

	repo := NewPageHashRepository(db).(*PageHashRepositoryImpl)
	setupPageHashFixtures(t, ctx, repo, db, map[string][]string{
		"book1": {"dup-a", "dup-a", "x"},
		"book2": {"dup-a"},
	})

	matches, total, err := repo.FindMatchesByHash(ctx, "dup-a", nil, 1, 20)
	if err != nil {
		t.Fatalf("FindMatchesByHash failed: %v", err)
	}
	if total != 3 || len(matches) != 3 {
		t.Fatalf("expected 3 matches, got total=%d len=%d", total, len(matches))
	}
	for _, m := range matches {
		if m.PageNumber < 1 {
			t.Errorf("pageNumber should be 1-based, got %d", m.PageNumber)
		}
		if m.PageURL == "" {
			t.Errorf("expected book url populated")
		}
		if m.Hash != "dup-a" {
			t.Errorf("expected hash populated, got %q", m.Hash)
		}
	}

	// 排序：url desc → book2 的 url (/books/book2.cbz) 排前
	sorted, _, err := repo.FindMatchesByHash(ctx, "dup-a", []repository.PageHashSort{{Property: "url", Descending: true}}, 1, 20)
	if err != nil {
		t.Fatalf("sorted matches failed: %v", err)
	}
	if len(sorted) != 3 || sorted[0].BookID != "book2" {
		t.Errorf("expected book2 first with url desc, got %+v", sorted)
	}

	// 分页：size 2 → 第一页 2 行，第二页 1 行
	page1, _, _ := repo.FindMatchesByHash(ctx, "dup-a", nil, 1, 2)
	page2, _, _ := repo.FindMatchesByHash(ctx, "dup-a", nil, 2, 2)
	if len(page1) != 2 || len(page2) != 1 {
		t.Errorf("paging expected 2+1, got %d+%d", len(page1), len(page2))
	}
	// 页不重叠
	if page1[0].BookID == page2[0].BookID && page1[0].PageNumber == page2[0].PageNumber {
		t.Errorf("paging pages overlap")
	}
}

func TestPageHashRepository_Thumbnail(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "page_hash_thumbnail")

	repo := NewPageHashRepository(db)

	// 不存在返回 nil, nil
	missing, err := repo.GetKnownThumbnail(ctx, "nope")
	if err != nil || missing != nil {
		t.Fatalf("expected nil thumbnail, got len=%d err=%v", len(missing), err)
	}

	data := []byte{0xFF, 0xD8, 0xFF, 0xE0} // jpeg magic
	if err := repo.UpsertKnownThumbnail(ctx, "hash1", data); err != nil {
		t.Fatalf("upsert failed: %v", err)
	}
	got, err := repo.GetKnownThumbnail(ctx, "hash1")
	if err != nil || len(got) != len(data) {
		t.Fatalf("expected thumbnail roundtrip, got len=%d err=%v", len(got), err)
	}

	// upsert 覆盖
	data2 := []byte{1, 2, 3}
	if err := repo.UpsertKnownThumbnail(ctx, "hash1", data2); err != nil {
		t.Fatalf("re-upsert failed: %v", err)
	}
	got2, _ := repo.GetKnownThumbnail(ctx, "hash1")
	if len(got2) != 3 {
		t.Errorf("expected overwritten thumbnail len 3, got %d", len(got2))
	}
}

func TestPageHashRepository_UnknownSortingPaging(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "media", "book", "series", "library", "page_hash_known", "page_hash_thumbnail")

	repo := NewPageHashRepository(db).(*PageHashRepositoryImpl)
	setupPageHashFixtures(t, ctx, repo, db, map[string][]string{
		"book1": {"aa", "bb"},
		"book2": {"aa", "bb", "cc"},
		"book3": {"cc"},
	})

	// aa pages: book1 idx0 size 1000, book2 idx0 size 1000 → min 1000, total 2000
	// bb pages: book1 idx1 size 1001, book2 idx1 size 1001 → min 1001, total 2002
	// cc pages: book2 idx2 size 1002, book3 idx0 size 1000 → min 1000, total 2000
	sorted, total, err := repo.FindAllUnknown(ctx, []repository.PageHashSort{{Property: "totalSize", Descending: true}}, 1, 20)
	if err != nil {
		t.Fatalf("FindAllUnknown sort failed: %v", err)
	}
	if total != 3 {
		t.Fatalf("expected 3 unknown, got %d", total)
	}
	if sorted[0].Hash != "bb" {
		t.Errorf("expected bb first by totalSize desc, got %s", sorted[0].Hash)
	}
}
