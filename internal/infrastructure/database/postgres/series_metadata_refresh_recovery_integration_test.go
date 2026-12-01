package postgres

import (
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func setupAppliedRefreshAttempt(t *testing.T) (*database.DB, *SeriesMetadataRefreshIntentRepositoryImpl, *TaskRepositoryImpl, *model.Task) {
	t.Helper()
	db, intent := setupRefreshIntentFixture(t)
	_, err := db.ExecContext(t.Context(), `UPDATE series_metadata_refresh_intent
		SET applied_generation = desired_generation WHERE series_id = 'refresh-series-b'`)
	require.NoError(t, err)
	require.NoError(t, NewSeriesMetadataRepository(db).Upsert(t.Context(), &model.SeriesMetadata{
		SeriesID: "refresh-series-a", Title: "Before",
	}))
	forceSeriesRefreshDue(t, db, "refresh-series-a")
	created, err := intent.EnsurePendingTasks(t.Context(), 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, created)
	tasks := &TaskRepositoryImpl{db: db}
	claimed, err := tasks.ClaimPending(t.Context(), "refresh-owner", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	current, err := intent.FindBySeriesID(t.Context(), "refresh-series-a")
	require.NoError(t, err)
	updated := "After"
	applied, _, err := NewSeriesMetadataRefreshWriter(db).Apply(t.Context(), claimed[0].Lease(),
		"refresh-series-a", current.DesiredGeneration,
		&model.BookMetadataAggregation{SeriesID: "refresh-series-a"},
		[]*model.SeriesMetadataPatch{{Title: &updated}}, nil)
	require.NoError(t, err)
	require.True(t, applied)
	return db, intent, tasks, claimed[0]
}

func TestSeriesRefreshIntent_CleanManagedTaskSettlesAfterInterruptedFinish_Integration(t *testing.T) {
	for _, mode := range []string{"release", "recover", "reconcile"} {
		t.Run(mode, func(t *testing.T) {
			db, intent, tasks, attempt := setupAppliedRefreshAttempt(t)
			switch mode {
			case "release":
				matched, err := tasks.ReleaseLeased(t.Context(), attempt.Lease())
				require.NoError(t, err)
				require.True(t, matched)
			case "recover":
				_, err := db.ExecContext(t.Context(), `UPDATE task
					SET last_heartbeat = clock_timestamp() - interval '2 minutes' WHERE id = $1`, attempt.ID)
				require.NoError(t, err)
				recovered, err := tasks.RecoverStale(t.Context(), time.Minute)
				require.NoError(t, err)
				require.EqualValues(t, 1, recovered)
			case "reconcile":
				_, err := db.ExecContext(t.Context(), `UPDATE task SET status='PENDING', owner_id='',
						started_at=NULL, last_heartbeat=NULL WHERE id=$1`, attempt.ID)
				require.NoError(t, err)
				created, err := intent.EnsurePendingTasks(t.Context(), 1)
				require.NoError(t, err)
				require.Zero(t, created)
			}
			stored, err := tasks.FindByID(t.Context(), attempt.ID)
			require.NoError(t, err)
			require.Equal(t, model.TaskStatusCompleted, stored.Status)
			claimed, err := tasks.ClaimPending(t.Context(), "later-owner", 1)
			require.NoError(t, err)
			require.Empty(t, claimed)
			current, err := intent.FindBySeriesID(t.Context(), "refresh-series-a")
			require.NoError(t, err)
			require.Equal(t, current.DesiredGeneration, current.AppliedGeneration)
		})
	}
}

func TestSeriesRefreshIntent_NewDirtyAfterAppliedRetainsTaskAndFencesOldLease_Integration(t *testing.T) {
	db, intent, tasks, attempt := setupAppliedRefreshAttempt(t)
	newGeneration, err := intent.MarkDirty(t.Context(), "refresh-series-a")
	require.NoError(t, err)
	matched, err := tasks.ReleaseLeased(t.Context(), attempt.Lease())
	require.NoError(t, err)
	require.True(t, matched)
	stored, err := tasks.FindByID(t.Context(), attempt.ID)
	require.NoError(t, err)
	require.Equal(t, model.TaskStatusPending, stored.Status)
	forceSeriesRefreshDue(t, db, "refresh-series-a")
	claimed, err := tasks.ClaimPending(t.Context(), "later-owner", 1)
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	require.Equal(t, attempt.ID, claimed[0].ID)
	require.Greater(t, claimed[0].LeaseGeneration, attempt.LeaseGeneration)
	matched, err = tasks.ReleaseLeased(t.Context(), attempt.Lease())
	require.NoError(t, err)
	require.False(t, matched)
	matched, err = tasks.FinishLeased(t.Context(), attempt.Lease(), model.TaskStatusCompleted, "")
	require.NoError(t, err)
	require.False(t, matched)
	stored, err = tasks.FindByID(t.Context(), attempt.ID)
	require.NoError(t, err)
	require.Equal(t, model.TaskStatusRunning, stored.Status)
	current, err := intent.FindBySeriesID(t.Context(), "refresh-series-a")
	require.NoError(t, err)
	require.Equal(t, newGeneration, current.DesiredGeneration)
	require.Less(t, current.AppliedGeneration, current.DesiredGeneration)
}

func TestSeriesRefreshIntent_ClearedPendingTaskIsRecreated_Integration(t *testing.T) {
	db, intent := setupRefreshIntentFixture(t)
	forceSeriesRefreshDue(t, db, "refresh-series-a")
	created, err := intent.EnsurePendingTasks(t.Context(), 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, created)
	tasks := NewTaskRepository(db)
	deleted, err := tasks.DeleteAllWithoutOwner(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)
	created, err = intent.EnsurePendingTasks(t.Context(), 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, created)
	var replacement model.Task
	require.NoError(t, db.GetContext(t.Context(), &replacement, `
		SELECT id, type, unique_id, priority, group_id, status, data, message,
			created_at, started_at, completed_at, owner_id, last_heartbeat, lease_generation
		FROM task WHERE unique_id='series-metadata:refresh-series-a' AND status='PENDING'
	`))
	cancelled, err := tasks.CancelPending(t.Context(), replacement.ID)
	require.NoError(t, err)
	require.True(t, cancelled)
	created, err = intent.EnsurePendingTasks(t.Context(), 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, created)
	var pending int
	require.NoError(t, db.GetContext(t.Context(), &pending, `
		SELECT count(*) FROM task WHERE unique_id='series-metadata:refresh-series-a' AND status='PENDING'
	`))
	require.Equal(t, 1, pending)
}
