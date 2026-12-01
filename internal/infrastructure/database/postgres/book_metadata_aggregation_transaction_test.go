package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

var aggregationOutcomeDriverID atomic.Int64

func TestBookMetadataAggregation_TransactionOutcomes(t *testing.T) {
	for _, operation := range []string{"create", "update", "upsert", "delete", "batch delete"} {
		for _, outcome := range []string{"known rollback", "unknown commit", "unknown rollback"} {
			t.Run(operation+"/"+outcome, func(t *testing.T) {
				state := &aggregationOutcomeDriver{}
				operationErr := errors.New("aggregation write failed")
				outcomeErr := errors.New("transaction acknowledgement lost")
				if outcome != "unknown commit" {
					state.execErr = operationErr
				}
				if outcome == "unknown commit" {
					state.commitErr = outcomeErr
				}
				if outcome == "unknown rollback" {
					state.rollbackErr = outcomeErr
				}
				repo := newAggregationOutcomeRepository(t, state)
				err := runAggregationMutation(t.Context(), repo, operation, &model.BookMetadataAggregation{SeriesID: "series"})
				require.Error(t, err)
				var unknown interface{ TransactionOutcomeUnknown() bool }
				require.Equal(t, outcome != "known rollback", errors.As(err, &unknown))
				if unknown != nil {
					require.True(t, unknown.TransactionOutcomeUnknown())
					require.ErrorIs(t, err, outcomeErr)
				}
				if state.execErr != nil {
					require.ErrorIs(t, err, operationErr)
					require.Equal(t, 1, state.rollbacks)
					require.Zero(t, state.commits)
				} else {
					require.Equal(t, 1, state.commits)
					require.Zero(t, state.rollbacks)
				}
			})
		}
	}
	t.Run("unchanged upsert still reports unknown commit", func(t *testing.T) {
		commitErr := errors.New("read transaction commit acknowledgement lost")
		state := &aggregationOutcomeDriver{unchanged: true, commitErr: commitErr}
		repo := newAggregationOutcomeRepository(t, state)
		err := repo.Upsert(t.Context(), &model.BookMetadataAggregation{SeriesID: "series"})
		var unknown *database.CommitError
		require.ErrorAs(t, err, &unknown)
		require.ErrorIs(t, err, commitErr)
		require.Zero(t, state.executions)
	})
	t.Run("unknown rollback retains missing parent sentinel", func(t *testing.T) {
		rollbackErr := errors.New("rollback acknowledgement lost")
		state := &aggregationOutcomeDriver{missingParent: true, rollbackErr: rollbackErr}
		repo := newAggregationOutcomeRepository(t, state)
		err := repo.Upsert(t.Context(), &model.BookMetadataAggregation{SeriesID: "missing"})
		var unknown *database.RollbackError
		require.ErrorAs(t, err, &unknown)
		require.ErrorIs(t, err, rollbackErr)
		require.ErrorIs(t, err, model.ErrSeriesNotFound)
		require.Zero(t, state.executions)
		require.Equal(t, 1, state.rollbacks)
	})
}

func newAggregationOutcomeRepository(t *testing.T, state *aggregationOutcomeDriver) *BookMetadataAggregationRepository {
	t.Helper()
	driverName := fmt.Sprintf("aggregation-outcome-%d", aggregationOutcomeDriverID.Add(1))
	sql.Register(driverName, state)
	db, err := sql.Open(driverName, "")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return &BookMetadataAggregationRepository{db: &database.DB{DB: sqlx.NewDb(db, driverName)}}
}

type aggregationOutcomeDriver struct {
	execErr, commitErr, rollbackErr error
	commits, rollbacks, executions  int
	unchanged                       bool
	missingParent                   bool
}

type aggregationOutcomeConn struct{ state *aggregationOutcomeDriver }
type aggregationOutcomeTx struct{ state *aggregationOutcomeDriver }
type aggregationOutcomeRows struct {
	columns []string
	values  []driver.Value
	done    bool
}

func (d *aggregationOutcomeDriver) Open(string) (driver.Conn, error) {
	return &aggregationOutcomeConn{state: d}, nil
}

func (c *aggregationOutcomeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}

func (c *aggregationOutcomeConn) Close() error { return nil }
func (c *aggregationOutcomeConn) Begin() (driver.Tx, error) {
	return &aggregationOutcomeTx{state: c.state}, nil
}

func (c *aggregationOutcomeConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	c.state.executions++
	return driver.RowsAffected(1), c.state.execErr
}

func (c *aggregationOutcomeConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(query, "FOR UPDATE"):
		return &aggregationOutcomeRows{columns: []string{"id"}, values: []driver.Value{"series"}, done: c.state.missingParent}, nil
	case strings.Contains(query, "FROM book_metadata_aggregation_author"):
		return &aggregationOutcomeRows{columns: []string{"name", "role"}, done: true}, nil
	case strings.Contains(query, "FROM book_metadata_aggregation_tag"):
		return &aggregationOutcomeRows{columns: []string{"tag"}, done: true}, nil
	case strings.Contains(query, "FROM book_metadata_aggregation"):
		return &aggregationOutcomeRows{columns: []string{"matches"}, values: []driver.Value{true}, done: !c.state.unchanged}, nil
	default:
		return nil, fmt.Errorf("unexpected query: %s", query)
	}
}

func (tx *aggregationOutcomeTx) Commit() error   { tx.state.commits++; return tx.state.commitErr }
func (tx *aggregationOutcomeTx) Rollback() error { tx.state.rollbacks++; return tx.state.rollbackErr }

func (r *aggregationOutcomeRows) Columns() []string { return r.columns }
func (r *aggregationOutcomeRows) Close() error      { return nil }
func (r *aggregationOutcomeRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(dest, r.values)
	r.done = true
	return nil
}
