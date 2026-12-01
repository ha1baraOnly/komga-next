package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"
)

func uniqueTableName(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

func TestDatabase_NewDB_InvalidDSN(t *testing.T) {
	t.Parallel()

	_, err := NewDB("postgres://user:pass@127.0.0.1:invalid/db")
	if err == nil {
		t.Fatal("expected invalid DSN error, got nil")
	}
}

func TestDatabase_DBExecAndQueryRowContext(t *testing.T) {
	tdb := setupTestDB(t)
	ctx := context.Background()
	tableName := uniqueTableName("db_exec")

	createSQL := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (id text PRIMARY KEY, value text NOT NULL)`, tableName)
	if _, err := tdb.DB.ExecContext(ctx, createSQL); err != nil {
		t.Fatalf("create table failed: %v", err)
	}
	defer tdb.DB.ExecContext(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS %s`, tableName))

	if _, err := tdb.DB.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s (id, value) VALUES ($1, $2)`, tableName), "id-1", "hello"); err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	var got string
	if err := tdb.DB.QueryRowContext(ctx, fmt.Sprintf(`SELECT value FROM %s WHERE id = $1`, tableName), "id-1").Scan(&got); err != nil {
		t.Fatalf("query row failed: %v", err)
	}
	if got != "hello" {
		t.Fatalf("unexpected row value: got %q, want %q", got, "hello")
	}
}

func TestDatabase_TxManagerWithTx(t *testing.T) {
	tdb := setupTestDB(t)
	ctx := context.Background()
	tableName := uniqueTableName("db_tx")

	createSQL := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (id text PRIMARY KEY, value text NOT NULL)`, tableName)
	if _, err := tdb.DB.ExecContext(ctx, createSQL); err != nil {
		t.Fatalf("create table failed: %v", err)
	}
	defer tdb.DB.ExecContext(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS %s`, tableName))

	tm := NewTxManager(tdb.DB)

	if err := tm.WithTx(ctx, func(tx *Tx) error {
		_, err := tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s (id, value) VALUES ($1, $2)`, tableName), "commit", "ok")
		return err
	}); err != nil {
		t.Fatalf("commit transaction failed: %v", err)
	}

	var count int
	if err := tdb.DB.GetContext(ctx, &count, fmt.Sprintf(`SELECT COUNT(*) FROM %s`, tableName)); err != nil {
		t.Fatalf("count after commit failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("unexpected row count after commit: got %d, want %d", count, 1)
	}

	errExpected := errors.New("rollback me")
	err := tm.WithTx(ctx, func(tx *Tx) error {
		_, execErr := tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s (id, value) VALUES ($1, $2)`, tableName), "rollback", "nope")
		if execErr != nil {
			return execErr
		}
		return errExpected
	})
	if !errors.Is(err, errExpected) {
		t.Fatalf("unexpected rollback error: got %v, want %v", err, errExpected)
	}

	if err := tdb.DB.GetContext(ctx, &count, fmt.Sprintf(`SELECT COUNT(*) FROM %s`, tableName)); err != nil {
		t.Fatalf("count after rollback failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("rollback should not persist row: got %d rows", count)
	}

	panicRecovered := false
	func() {
		defer func() {
			if recover() != nil {
				panicRecovered = true
			}
		}()
		_ = tm.WithTx(ctx, func(tx *Tx) error {
			_, execErr := tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s (id, value) VALUES ($1, $2)`, tableName), "panic", "nope")
			if execErr != nil {
				return execErr
			}
			panic("tx panic")
		})
	}()

	if !panicRecovered {
		t.Fatal("expected panic to be rethrown from WithTx")
	}

	if err := tdb.DB.GetContext(ctx, &count, fmt.Sprintf(`SELECT COUNT(*) FROM %s`, tableName)); err != nil {
		t.Fatalf("count after panic rollback failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("panic rollback should not persist row: got %d rows", count)
	}
}

func TestDatabase_RunMigrationsIndexes(t *testing.T) {
	tdb := setupTestDB(t)
	ctx := context.Background()

	if err := RunMigrations(tdb.DB, slog.Default()); err != nil {
		t.Fatalf("run main migrations failed: %v", err)
	}

	var hasRandomCycle bool
	if err := tdb.DB.GetContext(ctx, &hasRandomCycle, `
		SELECT EXISTS (
			SELECT 1
			FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'book_random_cycle'
		)
	`); err != nil {
		t.Fatalf("check migrated table failed: %v", err)
	}
	if !hasRandomCycle {
		t.Fatal("book_random_cycle table should exist after migrations")
	}

	if err := CreateIndexes(tdb.DB); err != nil {
		t.Fatalf("create indexes should not return error: %v", err)
	}

	var hasBookSeriesIndex bool
	if err := tdb.DB.GetContext(ctx, &hasBookSeriesIndex, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = 'idx_book_series_id'
		)
	`); err != nil {
		t.Fatalf("check index failed: %v", err)
	}
	if !hasBookSeriesIndex {
		t.Fatal("idx_book_series_id should exist")
	}
}
