package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/require"
)

func TestReadListProgressVisibility_FiltersBeforeDenseIndexAndCounts(t *testing.T) {
	database, _, _ := setupOrganizationVisibilityFixture(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	_, err := database.ExecContext(ctx, `INSERT INTO read_progress (book_id, user_id, page, completed, read_date, created_at, updated_at)
		VALUES ('b-1', 'reader', 1, true, $1, $1, $1),
		('b-hidden', 'reader', 1, false, $1, $1, $1),
		('b-blocked', 'reader', 1, true, $1, $1, $1),
		('b-2', 'reader', 1, true, $1, $1, $1),
		('b-1-second', 'other', 1, true, $1, $1, $1)`, now)
	require.NoError(t, err)
	scope := organizationVisibilityScope()
	repo := NewReadProgressDtoRepository(database.DB)
	got, err := repo.FindVisibleProgressByReadList(ctx, "rl-mixed", "reader", scope)
	require.NoError(t, err)
	require.Equal(t, &repository.TachiyomiReadProgressDTO{
		BooksCount: 3, BooksReadCount: 2, BooksUnreadCount: 1, LastReadContinuousIndex: 2,
	}, got)
	legacy, err := repo.FindVisibleProgressByReadList(ctx, "rl-legacy", "reader", scope)
	require.NoError(t, err)
	require.Equal(t, &repository.TachiyomiReadProgressDTO{
		BooksCount: 2, BooksReadCount: 2, LastReadContinuousIndex: 2,
	}, legacy)
	_, err = database.ExecContext(ctx, `UPDATE read_progress SET completed = false WHERE book_id = 'b-2' AND user_id = 'reader'`)
	require.NoError(t, err)
	got, err = repo.FindVisibleProgressByReadList(ctx, "rl-mixed", "reader", scope)
	require.NoError(t, err)
	require.Equal(t, &repository.TachiyomiReadProgressDTO{
		BooksCount: 3, BooksReadCount: 1, BooksUnreadCount: 1, BooksInProgressCount: 1, LastReadContinuousIndex: 1,
	}, got)
	_, err = repo.FindVisibleProgressByReadList(ctx, "rl-hidden", "reader", scope)
	require.ErrorIs(t, err, model.ErrReadListNotFound)
	_, err = repo.FindVisibleProgressByReadList(ctx, "rl-canonical", "reader", scope)
	require.ErrorIs(t, err, model.ErrReadListNotFound)
	_, err = repo.FindVisibleProgressByReadList(ctx, "rl-mixed", "reader", model.NewSearchContext("reader", model.ContentRestrictions{}, []string{}))
	require.ErrorIs(t, err, model.ErrReadListNotFound)
	_, err = repo.FindVisibleProgressByReadList(ctx, "rl-mixed", "other", scope)
	require.ErrorIs(t, err, model.ErrAuthorizationUnavailable)
	unrestricted := model.NewSearchContext("reader", model.ContentRestrictions{}, nil)
	empty, err := repo.FindVisibleProgressByReadList(ctx, "rl-empty", "reader", unrestricted)
	require.NoError(t, err)
	require.Equal(t, &repository.TachiyomiReadProgressDTO{}, empty)
}
