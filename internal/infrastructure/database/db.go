package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // 注册 pgx 驱动
	"github.com/jmoiron/sqlx"
)

// DB 是 sqlx.DB 的封装，提供统一的数据库访问接口
type DB struct {
	*sqlx.DB
}

// Tx 是 sqlx.Tx 的封装，提供统一的事务接口
type Tx = sqlx.Tx

// PoolConfig controls the SQL connection pool limits.
type PoolConfig struct {
	MaxIdleConns    int
	MaxOpenConns    int
	ConnMaxLifetime time.Duration
}

// DefaultPoolConfig preserves the single-argument NewDB pool limits.
func DefaultPoolConfig() PoolConfig {
	return PoolConfig{
		MaxIdleConns:    3,
		MaxOpenConns:    10,
		ConnMaxLifetime: 5 * time.Minute,
	}
}

// NewDB 创建新的数据库连接（sqlx）
// dsn 示例: "postgres://user:password@localhost:5432/dbname?sslmode=disable"
func NewDB(dsn string, poolConfigs ...PoolConfig) (*DB, error) {
	// 使用 pgx 驱动连接
	db, err := sqlx.Connect("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	poolConfig := DefaultPoolConfig()
	if len(poolConfigs) > 0 {
		poolConfig = poolConfigs[0]
	}
	configurePool(db, poolConfig)

	return &DB{DB: db}, nil
}

func configurePool(db *sqlx.DB, config PoolConfig) {
	db.SetMaxOpenConns(config.MaxOpenConns)
	db.SetMaxIdleConns(config.MaxIdleConns)
	db.SetConnMaxLifetime(config.ConnMaxLifetime)
}

// ExecContext 执行无返回结果的 SQL (实现 ExecerContext 接口)
func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return db.DB.ExecContext(ctx, query, args...)
}

// QueryRowContext 查询单行 (实现 QueryerContext 接口)
func (db *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return db.DB.QueryRowContext(ctx, query, args...)
}

// Close 关闭数据库连接
func (db *DB) Close() error {
	return db.DB.Close()
}
