package postgres

import (
	"testing"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/require"
)

// 回归：Upsert ON CONFLICT 曾不更新锁列，锁状态永远无法经 API 变更。
func TestSeriesMetadataUpsertLockRoundTrip_Integration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, "series")
	seriesID := uuid.NewString()
	_, err := db.ExecContext(t.Context(), `INSERT INTO series (id, name, url, one_shot) VALUES ($1, 'series', '/tmp/series-upsert', false)`, seriesID)
	require.NoError(t, err)

	repo := NewSeriesMetadataRepository(db)

	age := 12
	initial := &model.SeriesMetadata{
		SeriesID:   seriesID,
		Title:      "initial",
		TitleSort:  "initial",
		Status:     model.SeriesStatusOngoing,
		Summary:    "sum",
		AgeRating:  &age,
		Genres:     model.StringSlice{"action"},
		TitleLock:  true,
		GenresLock: true,
	}
	require.NoError(t, repo.Upsert(t.Context(), initial))

	stored, err := repo.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.True(t, stored.TitleLock, "insert must persist lock columns")
	require.True(t, stored.GenresLock)

	// 模拟用户编辑后的整行回写：解锁 title、改值、其余锁保持
	stored.Title = "edited"
	stored.TitleLock = false
	stored.SummaryLock = true
	require.NoError(t, repo.Upsert(t.Context(), stored))

	reloaded, err := repo.FindBySeriesID(t.Context(), seriesID)
	require.NoError(t, err)
	require.NotNil(t, reloaded)
	require.Equal(t, "edited", reloaded.Title)
	require.False(t, reloaded.TitleLock, "conflict update must write lock columns")
	require.True(t, reloaded.SummaryLock)
	require.True(t, reloaded.GenresLock, "untouched locks persist via merged row")
	require.Equal(t, 12, *reloaded.AgeRating)
	require.Equal(t, model.StringSlice{"action"}, reloaded.Genres)
}
