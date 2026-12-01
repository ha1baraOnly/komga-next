package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database/migrations"
	"github.com/pressly/goose/v3"
)

const (
	// searchDocumentSchemaVersion is the migration that creates the search document
	// tables and maintenance triggers; the resumable backfill and GIN build run right
	// after it, before any later migration.
	searchDocumentSchemaVersion = 1
	searchDocumentBatchSize     = 256
	mainMigrationAdvisoryKey    = int64(0x4b4f4d47414d4149)
)

var mainMigrationGate = make(chan struct{}, 1)

// RunMigrations executes main database migrations before serving any searches.
func RunMigrations(db *DB, logger *slog.Logger) error {
	return RunMigrationsContext(context.Background(), db, logger)
}

// RunMigrationsContext keeps schema, resumable backfill, and GIN creation
// behind one database-wide startup lock.
func RunMigrationsContext(ctx context.Context, db *DB, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}

	select {
	case mainMigrationGate <- struct{}{}:
		defer func() { <-mainMigrationGate }()
	case <-ctx.Done():
		return fmt.Errorf("wait for main migration coordinator: %w", ctx.Err())
	}

	sqlDB := db.DB.DB
	lockConn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("reserve main migration lock connection: %w", err)
	}
	defer lockConn.Close()
	if _, err := lockConn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, mainMigrationAdvisoryKey); err != nil {
		return fmt.Errorf("lock main database migrations: %w", err)
	}
	defer func() {
		if _, err := lockConn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, mainMigrationAdvisoryKey); err != nil {
			logger.Error("unlock main database migrations", "error", err)
		}
	}()
	return runMainMigrationStages(ctx, db, sqlDB, logger)
}

func runMainMigrationStages(ctx context.Context, db *DB, sqlDB *sql.DB, logger *slog.Logger) error {
	logger.Info("running main database migrations with goose")
	goose.SetBaseFS(migrations.MainMigrations)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}
	if err := ensureMainSchemaVersionCompatible(ctx, db, sqlDB); err != nil {
		return err
	}
	if err := goose.UpToContext(ctx, sqlDB, "main", searchDocumentSchemaVersion); err != nil {
		return fmt.Errorf("migrate main database through search document schema: %w", err)
	}
	if err := prepareSearchDocuments(ctx, db, logger); err != nil {
		return err
	}
	if err := goose.UpContext(ctx, sqlDB, "main"); err != nil {
		return fmt.Errorf("finish main database migrations: %w", err)
	}
	if err := verifySearchDocumentCoverage(ctx, db); err != nil {
		return err
	}
	if err := ValidateSearchDocumentIndexes(ctx, db); err != nil {
		return err
	}

	logger.Info("main database migrations completed successfully")
	return nil
}

func prepareSearchDocuments(ctx context.Context, db *DB, logger *slog.Logger) error {
	if err := backfillSearchDocuments(ctx, db, logger); err != nil {
		return err
	}
	if err := verifySearchDocumentCoverage(ctx, db); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `ANALYZE public.book_search_document`); err != nil {
		return fmt.Errorf("analyze book search documents: %w", err)
	}
	if _, err := db.ExecContext(ctx, `ANALYZE public.series_search_document`); err != nil {
		return fmt.Errorf("analyze series search documents: %w", err)
	}
	if err := createSearchDocumentIndexes(ctx, db); err != nil {
		return err
	}
	if err := ValidateSearchDocumentIndexes(ctx, db); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `DROP INDEX IF EXISTS public.idx_book_metadata_search`); err != nil {
		return fmt.Errorf("drop obsolete book metadata search index: %w", err)
	}
	if _, err := db.ExecContext(ctx, `DROP INDEX IF EXISTS public.idx_series_metadata_search`); err != nil {
		return fmt.Errorf("drop obsolete series metadata search index: %w", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO public.search_document_activation(singleton) VALUES (true)
		ON CONFLICT (singleton) DO NOTHING
	`); err != nil {
		return fmt.Errorf("activate search documents: %w", err)
	}
	return nil
}

func createSearchDocumentIndexes(ctx context.Context, db *DB) error {
	for _, definition := range []struct{ name, table string }{
		{name: "idx_book_search_document_gin", table: "book_search_document"},
		{name: "idx_series_search_document_gin", table: "series_search_document"},
	} {
		query := fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s ON public.%s USING GIN (document)`, definition.name, definition.table)
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("create search index %s: %w", definition.name, err)
		}
	}
	return nil
}

// ensureMainSchemaVersionCompatible rejects databases this binary cannot manage:
//   - tables exist but goose has no applied version (an unmanaged/legacy schema);
//   - goose recorded a version newer than the embedded migration chain.
//
// Both cases would otherwise surface as confusing "relation already exists" errors
// or silent no-ops.
func ensureMainSchemaVersionCompatible(ctx context.Context, db *DB, sqlDB *sql.DB) error {
	currentVersion, err := goose.GetDBVersionContext(ctx, sqlDB)
	if err != nil {
		return fmt.Errorf("read goose main database version: %w", err)
	}
	available, err := goose.CollectMigrations("main", 0, goose.MaxVersion)
	if err != nil {
		return fmt.Errorf("collect embedded main migrations: %w", err)
	}
	latest, err := available.Last()
	if err != nil {
		return fmt.Errorf("embedded main migrations are empty: %w", err)
	}
	if currentVersion > latest.Version {
		return fmt.Errorf("database goose version %d is newer than the latest migration %d known to this binary; "+
			"use a komga-next release that supports this database version",
			currentVersion, latest.Version)
	}
	if currentVersion == 0 {
		var exists bool
		if err := db.GetContext(ctx, &exists, `
			SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'public' AND tablename IN ('library', 'series', 'book'))
		`); err != nil {
			return fmt.Errorf("check unmanaged main schema: %w", err)
		}
		if exists {
			return fmt.Errorf("database already contains komga tables but has no goose_db_version record; " +
				"refusing to guess its schema. Use an empty database, or migrate data with `komga-next migrate-sqlite`")
		}
	}
	return nil
}

type searchDocumentBackfill struct {
	entityTable   string
	documentTable string
	idColumn      string
	compute       string
}

var searchDocumentBackfills = []searchDocumentBackfill{
	{entityTable: "public.book", documentTable: "public.book_search_document", idColumn: "book_id", compute: "public.compute_book_search_document"},
	{entityTable: "public.series", documentTable: "public.series_search_document", idColumn: "series_id", compute: "public.compute_series_search_document"},
}

func backfillSearchDocuments(ctx context.Context, db *DB, logger *slog.Logger) error {
	for _, target := range searchDocumentBackfills {
		var lastID *string
		var filled int64
		for {
			// Each batch commits independently. A failed run resumes from the
			// smallest missing ID on the next startup.
			tx, err := db.BeginTxx(ctx, nil)
			if err != nil {
				return fmt.Errorf("begin %s backfill batch: %w", target.documentTable, err)
			}
			ids := make([]string, 0, searchDocumentBatchSize)
			selectSQL := fmt.Sprintf(`
				SELECT entity.id
				FROM %s AS entity
				LEFT JOIN %s AS doc ON doc.%s = entity.id
				WHERE doc.%s IS NULL AND ($1::text IS NULL OR entity.id > $1)
				ORDER BY entity.id LIMIT $2
			`, target.entityTable, target.documentTable, target.idColumn, target.idColumn)
			if err := tx.SelectContext(ctx, &ids, selectSQL, lastID, searchDocumentBatchSize); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("select missing %s documents: %w", target.entityTable, err)
			}
			if len(ids) == 0 {
				_ = tx.Rollback()
				break
			}

			insertSQL := fmt.Sprintf(`
				INSERT INTO %s (%s, document)
				SELECT entity.id, %s(entity.id)
				FROM %s AS entity
				WHERE entity.id = ANY($1)
				ORDER BY entity.id
			`, target.documentTable, target.idColumn, target.compute, target.entityTable)
			result, err := tx.ExecContext(ctx, insertSQL, ids)
			if err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("backfill %s documents after %d rows: %w", target.entityTable, filled, err)
			}
			inserted, err := result.RowsAffected()
			if err != nil || inserted != int64(len(ids)) {
				_ = tx.Rollback()
				return fmt.Errorf("backfill %s documents: inserted %d of %d selected rows: %w", target.entityTable, inserted, len(ids), err)
			}
			if err := tx.Commit(); err != nil {
				return fmt.Errorf("commit %s backfill batch: %w", target.entityTable, err)
			}
			filled += inserted
			lastID = &ids[len(ids)-1]
			if len(ids) < searchDocumentBatchSize {
				break
			}
		}
		if filled > 0 {
			logger.Info("backfilled search documents", "table", target.documentTable, "rows", filled)
		}
	}
	return nil
}

func verifySearchDocumentCoverage(ctx context.Context, db *DB) error {
	for _, target := range searchDocumentBackfills {
		query := fmt.Sprintf(`
			SELECT EXISTS (
				SELECT 1 FROM %s AS entity
				LEFT JOIN %s AS doc ON doc.%s = entity.id
				WHERE doc.%s IS NULL
			)
		`, target.entityTable, target.documentTable, target.idColumn, target.idColumn)
		var missing bool
		if err := db.GetContext(ctx, &missing, query); err != nil {
			return fmt.Errorf("verify %s search document coverage: %w", target.entityTable, err)
		}
		if missing {
			return fmt.Errorf("search document backfill incomplete for %s", target.entityTable)
		}
	}
	return nil
}

// ValidateSearchDocumentIndexes is the startup gate for both full-text indexes.
func ValidateSearchDocumentIndexes(ctx context.Context, db *DB) error {
	for _, target := range []struct{ index, table string }{
		{index: "idx_book_search_document_gin", table: "book_search_document"},
		{index: "idx_series_search_document_gin", table: "series_search_document"},
	} {
		var valid bool
		err := db.GetContext(ctx, &valid, `
			SELECT EXISTS (
				SELECT 1
				FROM pg_class AS idx
				JOIN pg_namespace AS idx_ns ON idx_ns.oid = idx.relnamespace
				JOIN pg_index AS pi ON pi.indexrelid = idx.oid
				JOIN pg_class AS tbl ON tbl.oid = pi.indrelid
				JOIN pg_namespace AS tbl_ns ON tbl_ns.oid = tbl.relnamespace
				JOIN pg_am AS am ON am.oid = idx.relam
				JOIN pg_opclass AS opclass ON opclass.oid = pi.indclass[0]
				JOIN pg_attribute AS att ON att.attrelid = tbl.oid AND att.attnum = pi.indkey[0]
				WHERE idx_ns.nspname = 'public' AND tbl_ns.nspname = 'public'
				  AND idx.relname = $1 AND tbl.relname = $2
				  AND idx.relkind = 'i' AND am.amname = 'gin'
				  AND opclass.opcname = 'tsvector_ops'
				  AND pi.indnatts = 1 AND pi.indnkeyatts = 1
				  AND pi.indexprs IS NULL AND pi.indpred IS NULL
				  AND att.attname = 'document'
				  AND pi.indisvalid AND pi.indisready AND pi.indislive
			)
		`, target.index, target.table)
		if err != nil {
			return fmt.Errorf("validate search index %s: %w", target.index, err)
		}
		if !valid {
			return fmt.Errorf("search index %s is missing, invalid, or has the wrong definition", target.index)
		}
	}
	return nil
}
