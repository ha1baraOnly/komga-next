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

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/storage"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

var thumbnailDriverID atomic.Int64

type thumbnailOutcomeDriver struct {
	insertErr, commitErr, rollbackErr error
	commits, rollbacks                int
}
type thumbnailOutcomeConn struct{ state *thumbnailOutcomeDriver }
type thumbnailOutcomeTx struct{ state *thumbnailOutcomeDriver }
type thumbnailOutcomeRows struct {
	columns []string
	values  []driver.Value
	done    bool
}

func (d *thumbnailOutcomeDriver) Open(string) (driver.Conn, error) {
	return &thumbnailOutcomeConn{state: d}, nil
}
func (c *thumbnailOutcomeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (c *thumbnailOutcomeConn) Close() error { return nil }
func (c *thumbnailOutcomeConn) Begin() (driver.Tx, error) {
	return &thumbnailOutcomeTx{state: c.state}, nil
}
func (c *thumbnailOutcomeConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}
func (c *thumbnailOutcomeConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	if strings.HasPrefix(query, "INSERT INTO") && c.state.insertErr != nil {
		return nil, c.state.insertErr
	}
	return driver.RowsAffected(1), nil
}
func (c *thumbnailOutcomeConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, "FOR UPDATE") {
		return &thumbnailOutcomeRows{columns: []string{"id"}, values: []driver.Value{"owner"}}, nil
	}
	if strings.HasPrefix(query, "SELECT EXISTS") {
		return &thumbnailOutcomeRows{columns: []string{"exists"}, values: []driver.Value{false}}, nil
	}
	return nil, fmt.Errorf("unexpected query: %s", query)
}
func (tx *thumbnailOutcomeTx) Commit() error      { tx.state.commits++; return tx.state.commitErr }
func (tx *thumbnailOutcomeTx) Rollback() error    { tx.state.rollbacks++; return tx.state.rollbackErr }
func (r *thumbnailOutcomeRows) Columns() []string { return r.columns }
func (r *thumbnailOutcomeRows) Close() error      { return nil }
func (r *thumbnailOutcomeRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(dest, r.values)
	r.done = true
	return nil
}

func TestThumbnailRepository_TransactionOutcomeControlsFileCompensation(t *testing.T) {
	for _, thumbnailType := range []string{"USER_UPLOADED", "SIDECAR"} {
		for _, tt := range []struct {
			name                              string
			insertErr, commitErr, rollbackErr error
			keep                              bool
			commits, rollbacks                int
		}{
			{name: "confirmed rollback", insertErr: errors.New("insert failed"), rollbacks: 1},
			{name: "unknown commit", commitErr: errors.New("commit acknowledgement lost"), keep: true, commits: 1},
			{name: "unconfirmed rollback", insertErr: errors.New("insert failed"), rollbackErr: errors.New("rollback acknowledgement lost"), keep: true, rollbacks: 1},
		} {
			t.Run(thumbnailType+"/"+tt.name, func(t *testing.T) {
				state := &thumbnailOutcomeDriver{insertErr: tt.insertErr, commitErr: tt.commitErr, rollbackErr: tt.rollbackErr}
				driverName := fmt.Sprintf("thumbnail-outcome-%d", thumbnailDriverID.Add(1))
				sql.Register(driverName, state)
				db, err := sql.Open(driverName, "")
				require.NoError(t, err)
				defer db.Close()
				st := storage.NewFilesystemThumbnailStorage(t.TempDir())
				p := thumbnailPersistence{db: &database.DB{DB: sqlx.NewDb(db, driverName)}, storage: st, kind: "books", table: "thumbnail_book", ownerTable: "book", ownerColumn: "book_id"}
				row := &thumbnailRecord{OwnerID: "owner", Thumbnail: []byte("new bytes"), MediaType: "image/jpeg", Selected: true, Type: thumbnailType}
				err = p.create(context.Background(), row, false)
				require.Error(t, err)
				require.NotEmpty(t, row.ID)
				require.NotNil(t, row.URL)
				require.Equal(t, tt.keep, st.Exists(*row.URL))
				require.Equal(t, tt.commits, state.commits)
				require.Equal(t, tt.rollbacks, state.rollbacks)
				var unknown interface{ TransactionOutcomeUnknown() bool }
				require.Equal(t, tt.keep, errors.As(err, &unknown))
				if tt.insertErr != nil {
					require.ErrorIs(t, err, tt.insertErr)
				}
			})
		}
	}
}
