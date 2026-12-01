package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

var readerOutcomeID atomic.Int64

type readerOutcomeDriver struct {
	aggregationOutcomeDriver
	conflict bool
}

type readerOutcomeConn struct{ state *readerOutcomeDriver }

func (d *readerOutcomeDriver) Open(string) (driver.Conn, error) {
	return &readerOutcomeConn{state: d}, nil
}
func (c *readerOutcomeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected reader prepare")
}
func (c *readerOutcomeConn) Close() error { return nil }
func (c *readerOutcomeConn) Begin() (driver.Tx, error) {
	return &aggregationOutcomeTx{state: &c.state.aggregationOutcomeDriver}, nil
}
func (c *readerOutcomeConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(1), c.state.execErr
}
func (c *readerOutcomeConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, "FOR UPDATE") {
		revision := int64(0)
		if c.state.conflict {
			revision = 1
		}
		return &aggregationOutcomeRows{
			columns: []string{"revision", "last_operation_id", "last_operation_hash", "last_base_revision", "modified_at"},
			values:  []driver.Value{revision, nil, nil, nil, nil},
		}, nil
	}
	if strings.Contains(query, "RETURNING revision") {
		return &aggregationOutcomeRows{columns: []string{"revision"}, values: []driver.Value{int64(1)}}, nil
	}
	return nil, fmt.Errorf("unexpected reader query: %s", query)
}

func TestReaderProgressTransaction_UnknownOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		conflict bool
	}{
		{name: "unknown commit after applying"}, {name: "unknown rollback after conflict", conflict: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outcomeErr := errors.New("reader transaction acknowledgement lost")
			state := &readerOutcomeDriver{conflict: tc.conflict}
			if tc.conflict {
				state.rollbackErr = outcomeErr
			} else {
				state.commitErr = outcomeErr
			}
			name := fmt.Sprintf("reader-outcome-%d", readerOutcomeID.Add(1))
			sql.Register(name, state)
			db, err := sql.Open(name, "")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, db.Close()) })
			repo := &ReadProgressRepositoryImpl{database: sqlx.NewDb(db, name)}
			result, err := repo.UpsertConditional(t.Context(), readerStateProgress(), 0, "operation", "hash")
			require.Nil(t, result)
			require.ErrorIs(t, err, outcomeErr)
			var unknown interface{ TransactionOutcomeUnknown() bool }
			require.ErrorAs(t, err, &unknown)
			require.True(t, unknown.TransactionOutcomeUnknown())
			if tc.conflict {
				require.ErrorIs(t, err, model.ErrProgressConflict, "unknown rollback must remain visible even around a conflict sentinel")
			}
		})
	}
}
