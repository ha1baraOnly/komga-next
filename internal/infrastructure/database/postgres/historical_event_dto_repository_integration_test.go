package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/require"
)

func TestHistoricalEventDtoRepository_InlineEntityTitles_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	ctx := context.Background()
	truncateTables(t, db, "historical_event", "book_metadata", "book", "series_metadata", "series", "library")

	now := time.Now().UTC().Truncate(time.Second)

	_, err := db.ExecContext(ctx, "INSERT INTO library(id, name, root) VALUES ('lib-hist', 'Library', '/tmp/lib-hist')")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO series(id, library_id, name, created_at, updated_at) VALUES ('series-hist', 'lib-hist', 'Series Name', $1, $1)", now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO series_metadata(series_id, title, title_sort) VALUES ('series-hist', 'Inline Series Title', 'Inline Series Title')")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO book(id, series_id, library_id, name, created_at, updated_at) VALUES ('book-hist', 'series-hist', 'lib-hist', 'Book Name', $1, $1)", now)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO book_metadata(book_id, title) VALUES ('book-hist', 'Inline Book Title')")
	require.NoError(t, err)

	insertEvent := func(id, eventType string, bookID, seriesID *string, ts time.Time) {
		t.Helper()
		_, err := db.ExecContext(ctx,
			`INSERT INTO historical_event(id, type, book_id, series_id, properties, "timestamp") VALUES ($1, $2, $3, $4, $5, $6)`,
			id, eventType, bookID, seriesID, []byte(`{"key":"value"}`), ts)
		require.NoError(t, err)
	}

	strPtr := func(s string) *string { return &s }

	// 1. 引用存在实体的系列级事件 → 内联系列名称
	insertEvent("evt-series", "SeriesAdded", nil, strPtr("series-hist"), now.Add(-3*time.Hour))
	// 2. 引用存在实体的书籍级事件 → 内联书籍与系列名称
	insertEvent("evt-book", "BookImported", strPtr("book-hist"), strPtr("series-hist"), now.Add(-2*time.Hour))
	// 3. 引用已删除实体（无对应行）→ 名称为 NULL，ID 保留
	insertEvent("evt-deleted", "BookImported", strPtr("book-gone"), strPtr("series-gone"), now.Add(-1*time.Hour))
	// 4. 无实体引用事件 → 名称与 ID 均为 NULL
	insertEvent("evt-global", "DuplicatePageDeleted", nil, nil, now)

	repo := NewHistoricalEventDtoRepository(db.DB)
	pageable := model.NewPageable(0, 20, model.Sort{Property: "timestamp", Direction: "ASC"})
	page, err := repo.FindAll(ctx, pageable)
	require.NoError(t, err)
	require.Equal(t, int64(4), page.TotalElements)
	require.Len(t, page.Content, 4)

	byID := make(map[string]model.HistoricalEventDto, len(page.Content))
	for _, dto := range page.Content {
		byID[dto.ID] = dto
	}

	t.Run("series event resolves series title", func(t *testing.T) {
		dto := byID["evt-series"]
		require.NotNil(t, dto.SeriesTitle)
		require.Equal(t, "Inline Series Title", *dto.SeriesTitle)
		require.Nil(t, dto.BookTitle)
		require.Nil(t, dto.BookID)
	})

	t.Run("book event resolves book and series titles", func(t *testing.T) {
		dto := byID["evt-book"]
		require.NotNil(t, dto.BookTitle)
		require.Equal(t, "Inline Book Title", *dto.BookTitle)
		require.NotNil(t, dto.SeriesTitle)
		require.Equal(t, "Inline Series Title", *dto.SeriesTitle)
		require.Equal(t, "value", dto.Properties["key"])
	})

	t.Run("deleted entity keeps id but null title", func(t *testing.T) {
		dto := byID["evt-deleted"]
		require.NotNil(t, dto.BookID)
		require.Equal(t, "book-gone", *dto.BookID)
		require.Nil(t, dto.BookTitle)
		require.NotNil(t, dto.SeriesID)
		require.Nil(t, dto.SeriesTitle)
	})

	t.Run("global event has neither id nor title", func(t *testing.T) {
		dto := byID["evt-global"]
		require.Nil(t, dto.BookID)
		require.Nil(t, dto.SeriesID)
		require.Nil(t, dto.BookTitle)
		require.Nil(t, dto.SeriesTitle)
	})

	t.Run("ascending sort applies with join prefix", func(t *testing.T) {
		require.Equal(t, "evt-series", page.Content[0].ID)
		require.Equal(t, "evt-global", page.Content[3].ID)
	})

	t.Run("paged query row count unaffected by joins", func(t *testing.T) {
		firstPage, err := repo.FindAll(ctx, model.NewPageable(0, 2, model.Sort{Property: "timestamp", Direction: "DESC"}))
		require.NoError(t, err)
		require.Equal(t, int64(4), firstPage.TotalElements)
		require.Len(t, firstPage.Content, 2)
		require.Equal(t, "evt-global", firstPage.Content[0].ID)

		secondPage, err := repo.FindAll(ctx, model.NewPageable(1, 2, model.Sort{Property: "timestamp", Direction: "DESC"}))
		require.NoError(t, err)
		require.Len(t, secondPage.Content, 2)
		require.Equal(t, "evt-book", secondPage.Content[0].ID)
	})
}
