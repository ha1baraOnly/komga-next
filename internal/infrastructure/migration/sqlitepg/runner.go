package sqlitepg

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database/migrations"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
)

// targetResetTables lists every komga-next table that a clean import owns. apply
// TRUNCATEs all of them (CASCADE) unless --skip-reset-target is used, in which case
// all of them must already be empty.
//
// The list intentionally includes derived and operational state that must not
// survive an import: search documents and their activation marker, the task queue,
// scan sessions, refresh intents and read-progress CAS state. Stale rows in those
// tables would describe data that no longer exists (dirty search index, ghost tasks)
// or skip the post-import backfill. TestTargetResetTablesCoverSchema keeps this list
// in sync with the baseline schema.
var targetResetTables = []string{
	"readlist_book",
	"sync_point_readlist_book",
	"sync_point_readlist",
	"sync_point_book",
	"thumbnail_book",
	"thumbnail_series",
	"thumbnail_collection",
	"thumbnail_readlist",
	"book_metadata_aggregation_author",
	"book_metadata_aggregation_tag",
	"book_metadata_aggregation",
	"book_metadata",
	"series_metadata",
	"media",
	"media_extension_epub",
	"read_progress_state",
	"read_progress",
	"historical_event",
	"user_api_key",
	"authentication_activity",
	"collection",
	"readlist",
	"readlist_request",
	"sync_point",
	"sidecar",
	"page_hash_match",
	"page_hash_unknown",
	"page_hash_known",
	"page_hash_thumbnail",
	"book_search_document",
	"series_search_document",
	"search_document_activation",
	"series_metadata_refresh_intent",
	"scan_session",
	"book_random_cycle",
	"task",
	"book",
	"series",
	"client_settings_user",
	"client_settings_global",
	"server_settings",
	"user",
	"library",
}

// Runner orchestrates SQLite -> PostgreSQL migration.
type Runner struct {
	cfg Config

	mainSQLite  *sql.DB
	tasksSQLite *sql.DB
	pg          *sqlx.DB

	mainTables  map[string]string
	tasksTables map[string]string
	targetCols  map[string]map[string]ColumnDef

	inserter *pgInserter
	summary  *Summary

	unmappedPaths map[string]*unmappedPathStat
}

type unmappedPathStat struct {
	count   int64
	example string
}

// NewRunner creates a migration runner.
func NewRunner(cfg Config) (*Runner, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	mainDB, err := openSQLiteReadOnly(cfg.SQLiteMainPath)
	if err != nil {
		return nil, err
	}

	tasksDB, err := openSQLiteReadOnly(cfg.SQLiteTasksPath)
	if err != nil {
		_ = mainDB.Close()
		return nil, err
	}

	pgDB, err := sqlx.Connect("pgx", cfg.PostgresDSN)
	if err != nil {
		_ = mainDB.Close()
		_ = tasksDB.Close()
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	summary := newSummary(cfg.Mode, cfg.SQLiteMainPath, cfg.SQLiteTasksPath, targetDSNHint(cfg.PostgresDSN))
	for _, pm := range cfg.PathMaps {
		summary.PathMaps = append(summary.PathMaps, pm.Src+"="+pm.Dst)
	}

	return &Runner{
		cfg:           cfg,
		mainSQLite:    mainDB,
		tasksSQLite:   tasksDB,
		pg:            pgDB,
		summary:       summary,
		unmappedPaths: make(map[string]*unmappedPathStat),
	}, nil
}

// Close releases DB resources.
func (r *Runner) Close() error {
	var errs []string
	if r.mainSQLite != nil {
		if err := r.mainSQLite.Close(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if r.tasksSQLite != nil {
		if err := r.tasksSQLite.Close(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if r.pg != nil {
		if err := r.pg.Close(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// Run executes migration and writes summary files.
func (r *Runner) Run(ctx context.Context) (*Summary, error) {
	if err := ensureDir(r.cfg.OutDir); err != nil {
		return nil, fmt.Errorf("ensure out dir: %w", err)
	}
	archiveDir := filepath.Join(r.cfg.OutDir, "archive")
	if err := ensureDir(archiveDir); err != nil {
		return nil, fmt.Errorf("ensure archive dir: %w", err)
	}
	if err := ensureArchiveDirEmpty(archiveDir); err != nil {
		return nil, err
	}

	if err := r.preflight(ctx); err != nil {
		return nil, err
	}

	if r.cfg.Mode == ModeApply {
		if r.cfg.ResetTarget {
			if err := r.resetTargetTables(ctx); err != nil {
				return nil, err
			}
		} else if err := r.ensureTargetTablesEmpty(ctx); err != nil {
			return nil, err
		}
	}

	if err := r.runMigration(ctx); err != nil {
		return nil, err
	}
	if err := r.archiveUnsupportedTables(ctx); err != nil {
		return nil, err
	}
	r.flushPathMapWarnings()

	r.summary.finish()
	if err := r.summary.WriteFiles(r.cfg.OutDir); err != nil {
		return nil, err
	}
	return r.summary, nil
}

// ensureArchiveDirEmpty refuses to reuse an output directory that already holds
// archives, so a rerun can never silently overwrite earlier audit data.
func ensureArchiveDirEmpty(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read archive dir: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".ndjson") {
			return fmt.Errorf("archive file %s already exists in %s; use a fresh --out-dir so earlier archives are never overwritten",
				entry.Name(), dir)
		}
	}
	return nil
}

func (r *Runner) preflight(ctx context.Context) error {
	if _, err := os.Stat(r.cfg.SQLiteMainPath); err != nil {
		return fmt.Errorf("stat sqlite main: %w", err)
	}
	if _, err := os.Stat(r.cfg.SQLiteTasksPath); err != nil {
		return fmt.Errorf("stat sqlite tasks: %w", err)
	}

	mainTables, err := listSQLiteTables(ctx, r.mainSQLite)
	if err != nil {
		return err
	}
	tasksTables, err := listSQLiteTables(ctx, r.tasksSQLite)
	if err != nil {
		return err
	}
	r.mainTables = mainTables
	r.tasksTables = tasksTables
	r.validateRequiredSourceTables()

	state, err := r.inspectTarget(ctx)
	if err != nil {
		return err
	}
	switch state {
	case targetUninitialized:
		if r.cfg.Mode == ModeDryRun {
			// dry-run must be read-only: never create the schema. Source reading and
			// mapping are still fully exercised; only target-side conversion is skipped.
			r.targetCols = map[string]map[string]ColumnDef{}
			r.inserter = newPGInserter(r.pg, r.targetCols)
			r.summary.TargetSchema = "uninitialized"
			r.summary.addWarning("target database is empty and dry-run is read-only: the schema was NOT created, " +
				"so only source reading and mapping were validated (no target column checks). apply initializes the schema.")
			return nil
		}
		if !r.cfg.InitSchema {
			return errors.New("target database is empty (no schema initialized); enable --init-schema (default in apply) or start komga-next once first")
		}
		if err := r.initTargetSchema(ctx); err != nil {
			return fmt.Errorf("initialize target schema: %w", err)
		}
	}

	targetCols, err := loadTargetColumns(ctx, r.pg)
	if err != nil {
		return err
	}
	r.targetCols = targetCols
	r.inserter = newPGInserter(r.pg, targetCols)
	if _, ok := r.targetCols["library"]; !ok {
		return errors.New("target schema missing required table: library")
	}
	expected, err := latestMainMigrationVersion()
	if err != nil {
		return err
	}
	r.summary.TargetSchema = fmt.Sprintf("goose version %d", expected)
	return nil
}

func (r *Runner) validateRequiredSourceTables() {
	required := []string{"library", "user", "series", "series_metadata", "book", "book_metadata", "media"}
	for _, tbl := range required {
		if _, ok := resolveSQLiteTable(r.mainTables, tbl); !ok {
			r.summary.addWarning(fmt.Sprintf("source main table missing: %s", tbl))
		}
	}
	if _, ok := resolveSQLiteTable(r.tasksTables, "task"); !ok {
		r.summary.addWarning("source tasks table missing: TASK")
	}
}

type targetState int

const (
	// targetUninitialized is a database with no komga tables and no applied goose version.
	targetUninitialized targetState = iota
	// targetReady is a database whose goose version equals the embedded baseline.
	targetReady
)

var mainMigrationFileName = regexp.MustCompile(`^(\d+)_.+\.sql$`)

// latestMainMigrationVersion returns the highest embedded main migration version
// (the squashed baseline plus any future migrations).
func latestMainMigrationVersion() (int64, error) {
	entries, err := fs.ReadDir(migrations.MainMigrations, "main")
	if err != nil {
		return 0, fmt.Errorf("read embedded main migrations: %w", err)
	}
	var latest int64
	for _, entry := range entries {
		match := mainMigrationFileName.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		version, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parse migration version %q: %w", entry.Name(), err)
		}
		if version > latest {
			latest = version
		}
	}
	if latest == 0 {
		return 0, errors.New("no embedded main migrations found")
	}
	return latest, nil
}

// inspectTarget classifies the target database using read-only queries only. It
// replaces the previous permissive behavior (skip goose when `library` exists, accept
// any version >= 1, downgrade version lookup failures to warnings).
func (r *Runner) inspectTarget(ctx context.Context) (targetState, error) {
	expected, err := latestMainMigrationVersion()
	if err != nil {
		return 0, err
	}

	var hasVersionTable bool
	if err := r.pg.GetContext(ctx, &hasVersionTable, `SELECT to_regclass('public.goose_db_version') IS NOT NULL`); err != nil {
		return 0, fmt.Errorf("check goose_db_version table: %w", err)
	}
	var version int64
	if hasVersionTable {
		if err := r.pg.GetContext(ctx, &version,
			`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied`); err != nil {
			return 0, fmt.Errorf("read goose_db_version: %w", err)
		}
	}
	var hasTables bool
	if err := r.pg.GetContext(ctx, &hasTables, `
		SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version')`); err != nil {
		return 0, fmt.Errorf("check target tables: %w", err)
	}

	switch {
	case version == 0 && !hasTables:
		return targetUninitialized, nil
	case version == 0 && hasTables:
		return 0, errors.New("target database contains tables but no applied goose_db_version record; " +
			"refusing to guess its schema. Use an empty database, or one whose schema was created by komga-next")
	case version != expected:
		return 0, fmt.Errorf("target schema version mismatch: database is at goose version %d but this binary expects exactly %d. "+
			"If the database is older, start komga-next once against it to upgrade (or migrate into an empty database); "+
			"if it is newer, use a komga-next build that matches it", version, expected)
	}
	return targetReady, nil
}

// initTargetSchema applies the embedded goose migrations to an empty database. It is
// only ever called in apply mode.
func (r *Runner) initTargetSchema(ctx context.Context) error {
	sub, err := fs.Sub(migrations.MainMigrations, "main")
	if err != nil {
		return fmt.Errorf("open embedded main migrations: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, r.pg.DB, sub)
	if err != nil {
		return fmt.Errorf("create goose provider: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	r.summary.addWarning(fmt.Sprintf("target schema was empty: applied %d goose migration(s)", len(results)))
	state, err := r.inspectTarget(ctx)
	if err != nil {
		return err
	}
	if state != targetReady {
		return errors.New("target schema is still uninitialized after goose up")
	}
	return nil
}

func (r *Runner) existingResetTables() []string {
	tables := make([]string, 0, len(targetResetTables))
	for _, table := range targetResetTables {
		if _, ok := r.targetCols[table]; ok {
			tables = append(tables, table)
		}
	}
	return tables
}

// ensureTargetTablesEmpty is the protection behind --skip-reset-target: skipping the
// TRUNCATE is only valid when there is nothing to clear, otherwise imported rows would
// mix with (or collide against) existing data and stale derived state.
func (r *Runner) ensureTargetTablesEmpty(ctx context.Context) error {
	var nonEmpty []string
	for _, table := range r.existingResetTables() {
		var has bool
		if err := r.pg.GetContext(ctx, &has, fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s)", quoteIdent(table))); err != nil {
			return fmt.Errorf("check target table %s is empty: %w", table, err)
		}
		if has {
			nonEmpty = append(nonEmpty, table)
		}
	}
	if len(nonEmpty) > 0 {
		return fmt.Errorf("--skip-reset-target requires empty target tables, but these contain rows: %s. "+
			"Remove --skip-reset-target to TRUNCATE them, or use a fresh database", strings.Join(nonEmpty, ", "))
	}
	return nil
}

func (r *Runner) resetTargetTables(ctx context.Context) error {
	quoted := make([]string, 0, len(targetResetTables))
	for _, table := range r.existingResetTables() {
		var count int64
		if err := r.pg.GetContext(ctx, &count, fmt.Sprintf("SELECT count(*) FROM (SELECT 1 FROM %s LIMIT 1000000) t", quoteIdent(table))); err == nil && count > 0 {
			r.summary.addWarning(fmt.Sprintf("reset: cleared existing rows in target table %s (>= %d)", table, count))
		}
		quoted = append(quoted, quoteIdent(table))
	}
	if len(quoted) == 0 {
		return nil
	}

	query := fmt.Sprintf("TRUNCATE TABLE %s CASCADE", strings.Join(quoted, ", "))
	if _, err := r.pg.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("truncate target tables: %w", err)
	}
	return nil
}

func (r *Runner) runMigration(ctx context.Context) error {
	steps := []struct {
		name string
		fn   func(context.Context) error
	}{
		{"library", r.migrateLibrary},
		{"user", r.migrateUser},
		{"series", r.migrateSeries},
		{"series_metadata", r.migrateSeriesMetadata},
		{"book", r.migrateBook},
		{"book_metadata", r.migrateBookMetadata},
		{"book_metadata_aggregation", r.migrateBookMetadataAggregation},
		{"media", r.migrateMedia},
		{"read_progress", r.migrateReadProgress},
		{"collection", r.migrateCollection},
		{"readlist", r.migrateReadList},
		{"authentication_activity", r.migrateAuthenticationActivity},
		{"user_api_key", r.migrateUserAPIKey},
		{"sync_point", r.migrateSyncPoint},
		{"sync_point_book", r.migrateSyncPointBook},
		{"sync_point_readlist", r.migrateSyncPointReadList},
		{"sync_point_readlist_book", r.migrateSyncPointReadListBook},
		{"thumbnail_book", r.migrateThumbnailBook},
		{"thumbnail_series", r.migrateThumbnailSeries},
		{"thumbnail_collection", r.migrateThumbnailCollection},
		{"thumbnail_readlist", r.migrateThumbnailReadList},
		{"server_settings", r.migrateServerSettings},
		{"client_settings_global", r.migrateClientSettingsGlobal},
		{"client_settings_user", r.migrateClientSettingsUser},
		{"historical_event", r.migrateHistoricalEvent},
		{"sidecar", r.migrateSidecar},
		{"page_hash_known", r.migratePageHashKnown},
		{"page_hash_thumbnail", r.migratePageHashThumbnail},
	}

	for _, step := range steps {
		if err := step.fn(ctx); err != nil {
			return fmt.Errorf("migrate %s: %w", step.name, err)
		}
	}
	return nil
}

// archiveItem describes one source table preserved as NDJSON instead of imported.
type archiveItem struct {
	db     *sql.DB
	tables map[string]string
	source string
	// file is the archive file stem; main and tasks databases both carry a
	// flyway_schema_history table, so the stem must be distinct per database.
	file   string
	reason string
}

func (r *Runner) archivePlan() []archiveItem {
	return []archiveItem{
		{r.mainSQLite, r.mainTables, "announcements_read", "announcements_read", "not represented in target schema"},
		{r.mainSQLite, r.mainTables, "read_progress_series", "read_progress_series", "no direct target model"},
		{r.mainSQLite, r.mainTables, "sync_point_book_removed_synced", "sync_point_book_removed_synced", "no direct target model"},
		{r.mainSQLite, r.mainTables, "sync_point_readlist_removed_synced", "sync_point_readlist_removed_synced", "no direct target model"},
		{r.mainSQLite, r.mainTables, "book_projection", "book_projection", "no direct target model"},
		{r.mainSQLite, r.mainTables, "flyway_schema_history", "main_flyway_schema_history", "audit metadata only"},
		{r.tasksSQLite, r.tasksTables, "task", "tasks_task", "task model semantics differ; not migrated by default"},
		{r.tasksSQLite, r.tasksTables, "flyway_schema_history", "tasks_flyway_schema_history", "audit metadata only"},
	}
}

func (r *Runner) archiveUnsupportedTables(ctx context.Context) error {
	for _, item := range r.archivePlan() {
		table, ok := resolveSQLiteTable(item.tables, item.source)
		if !ok {
			continue
		}
		if _, err := r.archiveSourceTable(ctx, item.db, table, item.file, item.reason); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) archiveSourceTable(ctx context.Context, db *sql.DB, sourceTable, fileStem, reason string) (int64, error) {
	query := fmt.Sprintf("SELECT * FROM %s", quoteIdent(sourceTable))
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("query source table for archive %s: %w", sourceTable, err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return 0, fmt.Errorf("columns for archive %s: %w", sourceTable, err)
	}

	path := filepath.Join(r.cfg.OutDir, "archive", strings.ToLower(fileStem)+".ndjson")
	// O_EXCL: an archive is audit data and must never be overwritten.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, fmt.Errorf("create archive file %s: %w", path, err)
	}
	defer file.Close()

	enc := json.NewEncoder(file)
	var count int64
	for rows.Next() {
		values, scanErr := scanRowValues(rows, len(columns))
		if scanErr != nil {
			return 0, fmt.Errorf("scan archive row %s: %w", sourceTable, scanErr)
		}
		payload := mapFromRow(columns, values)
		payload["_source_table"] = sourceTable
		payload["_reason"] = reason
		if err := enc.Encode(payload); err != nil {
			return 0, fmt.Errorf("encode archive row %s: %w", sourceTable, err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate archive rows %s: %w", sourceTable, err)
	}

	if count == 0 {
		_ = file.Close()
		_ = os.Remove(path)
		return 0, nil
	}

	r.summary.Archives[strings.ToLower(fileStem)] = &ArchiveStats{
		SourceTable: sourceTable,
		Rows:        count,
		Reason:      reason,
		Path:        path,
	}
	return count, nil
}

// resolveSourcePath converts a path column as stored by Komga (usually a file: URI)
// into the path komga-next should store, then applies the longest matching --path-map.
// Without any map the decoded source path is preserved verbatim (no host-dependent
// Abs/Clean), so cross-host and cross-container imports do not silently rewrite it.
func (r *Runner) resolveSourcePath(field string, value any, required bool) (string, error) {
	raw := strings.TrimSpace(asString(value))
	if raw == "" {
		if required {
			return "", fmt.Errorf("%s is required", field)
		}
		return "", nil
	}
	canonical, err := canonicalSourcePath(raw)
	if err != nil {
		return "", fmt.Errorf("invalid %s path %q: %w", field, raw, err)
	}
	return r.mapPath(field, canonical), nil
}

// resolveOptionalPathLike handles columns that may hold a file: URI, a plain absolute
// path, or something else entirely (for example a thumbnail URL). Only values that
// are file URIs or absolute paths are decoded and mapped; anything else is kept.
func (r *Runner) resolveOptionalPathLike(field string, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	raw := strings.TrimSpace(asString(value))
	if raw == "" {
		return value, nil
	}
	if hasScheme(raw) && !hasFileScheme(raw) {
		return value, nil
	}
	canonical, err := canonicalSourcePath(raw)
	if err != nil {
		if hasFileScheme(raw) {
			return nil, fmt.Errorf("invalid %s path %q: %w", field, raw, err)
		}
		return value, nil
	}
	return r.mapPath(field, canonical), nil
}

func hasFileScheme(raw string) bool {
	return len(raw) >= 5 && strings.EqualFold(raw[:5], "file:")
}

func (r *Runner) mapPath(field, canonical string) string {
	if len(r.cfg.PathMaps) == 0 {
		return canonical
	}
	mapped, ok := applyPathMaps(canonical, r.cfg.PathMaps)
	if ok {
		return mapped
	}
	stat := r.unmappedPaths[field]
	if stat == nil {
		stat = &unmappedPathStat{example: canonical}
		r.unmappedPaths[field] = stat
	}
	stat.count++
	return canonical
}

func (r *Runner) flushPathMapWarnings() {
	fields := make([]string, 0, len(r.unmappedPaths))
	for field := range r.unmappedPaths {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	for _, field := range fields {
		stat := r.unmappedPaths[field]
		r.summary.addWarning(fmt.Sprintf("path-map: %d %s value(s) matched no --path-map rule and were kept as-is (first: %s)",
			stat.count, field, stat.example))
	}
}

// DirectOptions configures direct source->target row copy.
type DirectOptions struct {
	SourceCandidates []string
	TargetTable      string
	SourceDB         *sql.DB
	SourceTables     map[string]string
	Renames          map[string]string
	Defaults         map[string]any
	Transform        func(row map[string]any) (map[string]any, error)
}

func (r *Runner) migrateDirect(ctx context.Context, opts DirectOptions) error {
	sourceTable, ok := resolveSQLiteTable(opts.SourceTables, opts.SourceCandidates...)
	if !ok {
		r.summary.addWarning(fmt.Sprintf("skip %s: source table not found (%s)", opts.TargetTable, strings.Join(opts.SourceCandidates, ", ")))
		return nil
	}

	finalRenames := defaultColumnRenames()
	for k, v := range opts.Renames {
		finalRenames[normalizeKey(k)] = normalizeKey(v)
	}

	finish := r.summary.beginTable(sourceTable, opts.TargetTable)
	defer finish()
	stats := r.summary.Tables[strings.ToLower(opts.TargetTable)]

	query := fmt.Sprintf("SELECT * FROM %s", quoteIdent(sourceTable))
	rows, err := opts.SourceDB.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("query source %s: %w", sourceTable, err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return fmt.Errorf("columns source %s: %w", sourceTable, err)
	}

	for rows.Next() {
		values, scanErr := scanRowValues(rows, len(columns))
		if scanErr != nil {
			stats.Failed++
			r.summary.addFailure(FailedRecord{TargetTable: opts.TargetTable, SourceTable: sourceTable, Error: scanErr.Error()})
			continue
		}

		row := mapFromRow(columns, values)
		row = applyRenames(row, finalRenames)
		if opts.Transform != nil {
			row, err = opts.Transform(row)
			if err != nil {
				stats.Read++
				stats.Failed++
				r.summary.addFailure(FailedRecord{TargetTable: opts.TargetTable, SourceTable: sourceTable, Error: err.Error(), Payload: clipPayload(row)})
				continue
			}
		}
		for k, v := range opts.Defaults {
			key := normalizeKey(k)
			if _, exists := row[key]; !exists {
				row[key] = v
			}
		}

		stats.Read++
		if r.cfg.Mode == ModeDryRun {
			stats.Written++
			continue
		}
		if err := r.inserter.insert(ctx, opts.TargetTable, row); err != nil {
			stats.Failed++
			r.summary.addFailure(FailedRecord{
				TargetTable: opts.TargetTable,
				SourceTable: sourceTable,
				PrimaryHint: inferPrimaryHint(row),
				Error:       err.Error(),
				Payload:     clipPayload(row),
			})
			continue
		}
		stats.Written++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate source %s: %w", sourceTable, err)
	}
	return nil
}

func applyRenames(row map[string]any, renames map[string]string) map[string]any {
	mapped := make(map[string]any, len(row)+len(renames))
	for k, v := range row {
		if target, ok := renames[k]; ok {
			mapped[target] = v
			continue
		}
		mapped[k] = v
	}
	return mapped
}

func defaultColumnRenames() map[string]string {
	return map[string]string{
		"created_date":       "created_at",
		"last_modified_date": "updated_at",
		"oneshot":            "one_shot",
	}
}

func inferPrimaryHint(row map[string]any) string {
	candidates := []string{"id", "book_id", "series_id", "user_id", "readlist_id", "read_list_id", "sync_point_id", "hash"}
	parts := make([]string, 0, len(candidates))
	for _, key := range candidates {
		if value, ok := row[key]; ok && value != nil {
			parts = append(parts, fmt.Sprintf("%s=%v", key, value))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

func clipPayload(row map[string]any) map[string]any {
	if len(row) == 0 {
		return nil
	}
	keys := sortedMapKeys(row)
	if len(keys) > 20 {
		keys = keys[:20]
	}
	result := make(map[string]any, len(keys))
	for _, key := range keys {
		result[key] = row[key]
	}
	return result
}

func marshalJSONBytes(value any) []byte {
	if value == nil {
		return []byte("[]")
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		if rv.IsNil() {
			return []byte("[]")
		}
	case reflect.Map:
		if rv.IsNil() {
			return []byte("{}")
		}
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return []byte("[]")
	}
	return payload
}

func dedupeAndSort(values []string) []string {
	set := make(map[string]struct{}, len(values))
	for _, v := range values {
		n := strings.TrimSpace(v)
		if n == "" {
			continue
		}
		set[n] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func (r *Runner) fetchRowsAsMaps(ctx context.Context, db *sql.DB, query string, args ...any) ([]map[string]any, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	result := make([]map[string]any, 0)
	for rows.Next() {
		vals, scanErr := scanRowValues(rows, len(cols))
		if scanErr != nil {
			return nil, scanErr
		}
		result = append(result, mapFromRow(cols, vals))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func asString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return fmt.Sprint(v)
	}
}

func asInt64(value any) int64 {
	parsed, err := toInt64(value)
	if err != nil {
		return 0
	}
	return parsed
}

func asBool(value any) bool {
	parsed, err := toBool(value)
	if err != nil {
		return false
	}
	return parsed
}
