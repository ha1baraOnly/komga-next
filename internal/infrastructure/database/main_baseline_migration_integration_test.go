package database

import (
	"io/fs"
	"log/slog"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database/migrations"
	"github.com/stretchr/testify/require"
)

func baselineFS(t *testing.T) fs.FS {
	t.Helper()
	sub, err := fs.Sub(migrations.MainMigrations, "main")
	require.NoError(t, err)
	return sub
}

func TestMainBaseline_IsSingleCleanMigration(t *testing.T) {
	entries, err := fs.ReadDir(baselineFS(t), ".")
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	require.Equal(t, []string{"00001_initial_schema.sql"}, names)
}

func TestMainBaseline_FreshDatabaseStartsAtVersionOne(t *testing.T) {
	db := newSearchMigrationTestDB(t)
	require.NoError(t, RunMigrationsContext(t.Context(), db, slog.Default()))
	require.NoError(t, RunMigrationsContext(t.Context(), db, slog.Default()), "startup migration is idempotent")
	var version int64
	require.NoError(t, db.GetContext(t.Context(), &version, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`))
	require.EqualValues(t, 1, version)
	require.NoError(t, ValidateSearchDocumentIndexes(t.Context(), db))
	var activated bool
	require.NoError(t, db.GetContext(t.Context(), &activated, `SELECT public.search_documents_active()`))
	require.True(t, activated)
}

func TestMainBaseline_RejectsUnmanagedSchema(t *testing.T) {
	db := newSearchMigrationTestDB(t)
	_, err := db.ExecContext(t.Context(), `CREATE TABLE public.series (id text PRIMARY KEY)`)
	require.NoError(t, err)
	err = RunMigrationsContext(t.Context(), db, slog.Default())
	require.ErrorContains(t, err, "no goose_db_version record")
}

func TestMainBaseline_RejectsNewerVersion(t *testing.T) {
	db := newSearchMigrationTestDB(t)
	require.NoError(t, RunMigrationsContext(t.Context(), db, slog.Default()))
	_, err := db.ExecContext(t.Context(), `INSERT INTO public.goose_db_version (version_id, is_applied) VALUES (2, true)`)
	require.NoError(t, err)
	err = RunMigrationsContext(t.Context(), db, slog.Default())
	require.ErrorContains(t, err, "database goose version 2 is newer than the latest migration 1")
}
