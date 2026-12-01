package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

type poolTestConnector struct{}
type poolTestDriver struct{}
type poolTestConn struct{}

func (poolTestConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &poolTestConn{}, nil
}

func (poolTestConnector) Driver() driver.Driver { return poolTestDriver{} }
func (poolTestDriver) Open(string) (driver.Conn, error) {
	return &poolTestConn{}, nil
}
func (*poolTestConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*poolTestConn) Close() error { return nil }
func (*poolTestConn) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected transaction")
}

func TestDefaultPoolConfig(t *testing.T) {
	require.Equal(t, PoolConfig{MaxIdleConns: 3, MaxOpenConns: 10, ConnMaxLifetime: 5 * time.Minute}, DefaultPoolConfig())
}

func TestConfigurePoolEffectiveLimits(t *testing.T) {
	tests := []struct {
		name   string
		config PoolConfig
	}{
		{name: "defaults", config: DefaultPoolConfig()},
		{name: "explicit", config: PoolConfig{MaxIdleConns: 2, MaxOpenConns: 7, ConnMaxLifetime: 11 * time.Minute}},
		{name: "explicit zero", config: PoolConfig{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := sqlx.NewDb(sql.OpenDB(poolTestConnector{}), "pool-test")
			t.Cleanup(func() { require.NoError(t, db.Close()) })
			configurePool(db, tt.config)
			require.Equal(t, tt.config.MaxOpenConns, db.Stats().MaxOpenConnections)
			count := tt.config.MaxOpenConns
			if count == 0 {
				count = 12
			}
			connections := make([]*sql.Conn, 0, count)
			for range count {
				conn, err := db.Conn(context.Background())
				require.NoError(t, err)
				connections = append(connections, conn)
			}
			t.Cleanup(func() {
				for _, conn := range connections {
					_ = conn.Close()
				}
			})
			require.Equal(t, count, db.Stats().InUse)
			if tt.config.MaxOpenConns > 0 {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
				defer cancel()
				conn, err := db.Conn(ctx)
				require.ErrorIs(t, err, context.DeadlineExceeded)
				require.Nil(t, conn)
			}
			for _, conn := range connections {
				require.NoError(t, conn.Close())
			}
			require.Equal(t, tt.config.MaxIdleConns, db.Stats().Idle)
			require.Equal(t, int64(count-tt.config.MaxIdleConns), db.Stats().MaxIdleClosed)
			require.Zero(t, db.Stats().MaxLifetimeClosed)
		})
	}
}

func TestConfigurePoolEffectiveLifetime(t *testing.T) {
	db := sqlx.NewDb(sql.OpenDB(poolTestConnector{}), "pool-test")
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	configurePool(db, PoolConfig{MaxIdleConns: 1, MaxOpenConns: 1, ConnMaxLifetime: time.Nanosecond})
	conn, err := db.Conn(context.Background())
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.Equal(t, int64(1), db.Stats().MaxLifetimeClosed)
	require.Zero(t, db.Stats().Idle)
}
