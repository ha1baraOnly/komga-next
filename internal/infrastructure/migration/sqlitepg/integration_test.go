package sqlitepg

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database/migrations"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database/postgres"
	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

type pgTestHarness struct {
	container *tcpostgres.PostgresContainer
	admin     *sqlx.DB
	host      string
	port      int
}

var (
	sharedPG     *pgTestHarness
	sharedPGOnce sync.Once
	sharedPGErr  error
	dbSeq        atomic.Int64
)

func TestMain(m *testing.M) {
	code := m.Run()
	if sharedPG != nil {
		if sharedPG.admin != nil {
			_ = sharedPG.admin.Close()
		}
		if sharedPG.container != nil {
			_ = sharedPG.container.Terminate(context.Background())
		}
	}
	os.Exit(code)
}

func setupTestPG(t *testing.T) *pgTestHarness {
	t.Helper()
	sharedPGOnce.Do(func() {
		ctx := context.Background()
		postgresImage := os.Getenv("KOMGA_TEST_POSTGRES_IMAGE")
		if postgresImage == "" {
			postgresImage = "postgres:18-alpine"
		}
		c, err := tcpostgres.Run(ctx,
			postgresImage,
			tcpostgres.WithDatabase("postgres"),
			tcpostgres.WithUsername("testuser"),
			tcpostgres.WithPassword("testpass"),
			testcontainers.WithWaitStrategy(
				wait.ForLog("database system is ready to accept connections").
					WithOccurrence(2).
					WithStartupTimeout(60*time.Second),
			),
		)
		if err != nil {
			sharedPGErr = fmt.Errorf("start postgres container: %w", err)
			return
		}
		host, err := c.Host(ctx)
		if err != nil {
			_ = c.Terminate(ctx)
			sharedPGErr = err
			return
		}
		port, err := c.MappedPort(ctx, "5432")
		if err != nil {
			_ = c.Terminate(ctx)
			sharedPGErr = err
			return
		}
		dsn := fmt.Sprintf("host=%s port=%d user=testuser password=testpass dbname=postgres sslmode=disable", host, port.Int())
		admin, err := sqlx.Connect("pgx", dsn)
		if err != nil {
			_ = c.Terminate(ctx)
			sharedPGErr = err
			return
		}
		sharedPG = &pgTestHarness{container: c, admin: admin, host: host, port: port.Int()}
	})
	require.NoError(t, sharedPGErr)
	return sharedPG
}

func newIsolatedPGDB(t *testing.T) (string, *database.DB) {
	t.Helper()
	h := setupTestPG(t)
	dbName := fmt.Sprintf("sqlitepg_test_%d", dbSeq.Add(1))
	_, err := h.admin.ExecContext(t.Context(), "CREATE DATABASE "+dbName)
	require.NoError(t, err)
	dsn := fmt.Sprintf("host=%s port=%d user=testuser password=testpass dbname=%s sslmode=disable", h.host, h.port, dbName)
	db, err := database.NewDB(dsn)
	if err != nil {
		_, _ = h.admin.ExecContext(context.Background(), "DROP DATABASE "+dbName+" WITH (FORCE)")
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_, dropErr := h.admin.ExecContext(context.Background(), "DROP DATABASE "+dbName+" WITH (FORCE)")
		require.NoError(t, dropErr)
	})
	return dsn, db
}

func applyBaselineWithGoose(t *testing.T, db *database.DB) {
	t.Helper()
	sub, err := fs.Sub(migrations.MainMigrations, "main")
	require.NoError(t, err)
	provider, err := goose.NewProvider(goose.DialectPostgres, db.DB.DB, sub)
	require.NoError(t, err)
	_, err = provider.Up(t.Context())
	require.NoError(t, err)
}

func gzipBytes(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, err := gz.Write(raw)
	require.NoError(t, err)
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

type sqliteFixtures struct {
	mainPath  string
	tasksPath string
}

// buildKomgaSQLiteFixtures constructs realistic Komga 1.x main & tasks SQLite
// databases in WAL mode from the upstream Flyway schemas in testdata/.
func buildKomgaSQLiteFixtures(t *testing.T) sqliteFixtures {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Komga Snapshot #1")
	require.NoError(t, ensureDir(dir))
	mainPath := filepath.Join(dir, "database.sqlite")
	tasksPath := filepath.Join(dir, "tasks.sqlite")

	openRW := func(p, schemaFile string) *sql.DB {
		uri := url.URL{Scheme: "file", Path: filepath.ToSlash(p), RawQuery: "_pragma=journal_mode(WAL)"}
		db, err := sql.Open("sqlite", uri.String())
		require.NoError(t, err)
		schemaSQL, err := os.ReadFile(filepath.Join("testdata", schemaFile))
		require.NoError(t, err)
		_, err = db.Exec(string(schemaSQL))
		require.NoError(t, err)
		return db
	}

	mainDB := openRW(mainPath, "komga_main_schema.sql")
	defer mainDB.Close()
	tasksDB := openRW(tasksPath, "komga_tasks_schema.sql")
	defer tasksDB.Close()

	ts1 := "2026-04-01T10:20:30.123456"
	ts2 := "2026-04-02T11:22:33"

	// Flyway audit rows in BOTH databases to verify non-colliding archive filenames.
	_, err := mainDB.Exec(`
		INSERT INTO flyway_schema_history (installed_rank, version, description, type, script, checksum, installed_by, execution_time, success)
		VALUES (1, '20260921111319', 'book_projection', 'SQL', 'V20260921111319__book_projection.sql', 123, 'komga', 5, 1)
	`)
	require.NoError(t, err)
	_, err = tasksDB.Exec(`
		INSERT INTO flyway_schema_history (installed_rank, version, description, type, script, checksum, installed_by, execution_time, success)
		VALUES (1, '1', 'tasks_init', 'SQL', 'V1__tasks.sql', 456, 'komga', 2, 1)
	`)
	require.NoError(t, err)
	_, err = tasksDB.Exec(`
		INSERT INTO TASK (ID, PRIORITY, GROUP_ID, CLASS, SIMPLE_TYPE, PAYLOAD, OWNER, CREATED_DATE, LAST_MODIFIED_DATE)
		VALUES ('task-sqlite-1', 4, 'g1', 'org.gotson.komga.Refresh', 'REFRESH', '{}', 'node-1', ?, ?)
	`, ts1, ts2)
	require.NoError(t, err)

	// Library (including all 5 import_comicinfo_* columns + scan_startup + file:// URI)
	_, err = mainDB.Exec(`
		INSERT INTO LIBRARY (
			ID, CREATED_DATE, LAST_MODIFIED_DATE, NAME, ROOT,
			IMPORT_COMICINFO_BOOK, IMPORT_COMICINFO_SERIES, IMPORT_COMICINFO_COLLECTION,
			IMPORT_COMICINFO_READLIST, IMPORT_COMICINFO_SERIES_APPEND_VOLUME,
			SCAN_STARTUP, HASH_FILES, HASH_PAGES, ANALYZE_DIMENSIONS, SERIES_COVER, ONESHOTS_DIRECTORY
		) VALUES (
			'lib-1', ?, ?, 'Main Manga', 'file:///comics/%E6%BC%AB%E7%94%BB%20(Root)',
			0, 1, 0, 1, 0, 1, 1, 1, 1, 'FIRST_UNREAD_OR_FIRST', '_oneshots'
		)
	`, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO LIBRARY_EXCLUSIONS (LIBRARY_ID, EXCLUSION) VALUES ('lib-1', '@eaDir'), ('lib-1', '.DS_Store')`)
	require.NoError(t, err)

	// Users, roles, library sharing, label restrictions, API keys, auth activity
	_, err = mainDB.Exec(`
		INSERT INTO "USER" (ID, CREATED_DATE, LAST_MODIFIED_DATE, EMAIL, PASSWORD, SHARED_ALL_LIBRARIES, AGE_RESTRICTION, AGE_RESTRICTION_ALLOW_ONLY)
		VALUES ('user-1', ?, ?, 'reader@example.com', '$2a$10$hash', 0, 16, 1)
	`, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO USER_ROLE (USER_ID, ROLE) VALUES ('user-1', 'ADMIN'), ('user-1', 'PAGE_STREAMING')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO USER_LIBRARY_SHARING (USER_ID, LIBRARY_ID) VALUES ('user-1', 'lib-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO USER_SHARING (LABEL, ALLOW, USER_ID) VALUES ('Action', 1, 'user-1'), ('Gore', 0, 'user-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO USER_API_KEY (ID, USER_ID, CREATED_DATE, LAST_MODIFIED_DATE, API_KEY, COMMENT)
		VALUES ('key-1', 'user-1', ?, ?, 'secret-key-1', 'cli')
	`, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO AUTHENTICATION_ACTIVITY (USER_ID, EMAIL, IP, USER_AGENT, SUCCESS, DATE_TIME, SOURCE)
		VALUES ('user-1', 'reader@example.com', '127.0.0.1', 'Mozilla', 1, ?, 'PASSWORD')
	`, ts2)
	require.NoError(t, err)

	// Series + metadata + aggregation
	_, err = mainDB.Exec(`
		INSERT INTO SERIES (ID, CREATED_DATE, LAST_MODIFIED_DATE, FILE_LAST_MODIFIED, NAME, URL, LIBRARY_ID, BOOK_COUNT, oneshot)
		VALUES ('series-1', ?, ?, ?, 'Dragon Ball', 'file:///comics/%E6%BC%AB%E7%94%BB%20(Root)/Dragon%20Ball%20(1984)', 'lib-1', 2, 0)
	`, ts1, ts2, ts1)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO SERIES_METADATA (SERIES_ID, CREATED_DATE, LAST_MODIFIED_DATE, STATUS, TITLE, TITLE_SORT, SUMMARY, PUBLISHER, LANGUAGE, READING_DIRECTION)
		VALUES ('series-1', ?, ?, 'ENDED', 'Dragon Ball Title', 'Dragon Ball', 'Classic manga', 'Shueisha', 'ja', NULL)
	`, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO SERIES_METADATA_GENRE (GENRE, SERIES_ID) VALUES ('Action', 'series-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO SERIES_METADATA_TAG (TAG, SERIES_ID) VALUES ('shonen', 'series-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO SERIES_METADATA_SHARING (LABEL, SERIES_ID) VALUES ('action', 'series-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO SERIES_METADATA_LINK (LABEL, URL, SERIES_ID) VALUES ('MAL', 'https://myanimelist.net/manga/42', 'series-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO SERIES_METADATA_ALTERNATE_TITLE (LABEL, TITLE, SERIES_ID) VALUES ('ja', 'ドラゴンボール', 'series-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO BOOK_METADATA_AGGREGATION (SERIES_ID, CREATED_DATE, LAST_MODIFIED_DATE, RELEASE_DATE, SUMMARY, SUMMARY_NUMBER)
		VALUES ('series-1', ?, ?, '1984-11-20', 'Agg summary', '1')
	`, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO BOOK_METADATA_AGGREGATION_AUTHOR (NAME, ROLE, SERIES_ID) VALUES ('Akira Toriyama', 'writer', 'series-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO BOOK_METADATA_AGGREGATION_TAG (TAG, SERIES_ID) VALUES ('classic', 'series-1')`)
	require.NoError(t, err)

	// Books: book-1 (mapped file:// with %, spaces, parens, Chinese) & book-2 (oneshot unmapped path + empty authors)
	_, err = mainDB.Exec(`
		INSERT INTO BOOK (ID, CREATED_DATE, LAST_MODIFIED_DATE, FILE_LAST_MODIFIED, NAME, URL, SERIES_ID, FILE_SIZE, NUMBER, LIBRARY_ID, FILE_HASH, FILE_HASH_KOREADER, oneshot)
		VALUES
		('book-1', ?, ?, ?, 'Vol 01', 'file:///comics/%E6%BC%AB%E7%94%BB%20(Root)/Dragon%20Ball%20(1984)/Vol%20100%25%20%231.cbz', 'series-1', 1024, 1, 'lib-1', 'hash-b1', 'stale-koreader-hash-b1', 0),
		('book-2', ?, ?, ?, 'Oneshot EPUB', 'file:///unmapped/Oneshot%20(2025).epub', 'series-1', 2048, 2, 'lib-1', 'hash-b2', 'stale-koreader-hash-b2', 1)
	`, ts1, ts2, ts1, ts1, ts2, ts1)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO BOOK_METADATA (BOOK_ID, CREATED_DATE, LAST_MODIFIED_DATE, NUMBER, NUMBER_SORT, RELEASE_DATE, SUMMARY, TITLE, ISBN)
		VALUES
		('book-1', ?, ?, '1', 1.0, '1984-11-20', 'First volume', 'Son Goku', '978-4-08-851831-2'),
		('book-2', ?, ?, '2', 2.0, NULL, '', 'Oneshot Story', '')
	`, ts1, ts2, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO BOOK_METADATA_AUTHOR (NAME, ROLE, BOOK_ID) VALUES ('Akira Toriyama', 'writer', 'book-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO BOOK_METADATA_TAG (TAG, BOOK_ID) VALUES ('adventure', 'book-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO BOOK_METADATA_LINK (LABEL, URL, BOOK_ID) VALUES ('Wiki', 'https://example.com/db1', 'book-1')`)
	require.NoError(t, err)

	// Media, MediaPage (width/height), MediaFile, and gzipped Kotlin MediaExtensionEpub (fixedLayout: true)
	epubExtJSON := []byte(`{"toc":[{"title":"Chapter 1","href":"ch1.xhtml"}],"landmarks":[],"pageList":[],"fixedLayout":true,"positions":[{"href":"ch1.xhtml","type":"application/xhtml+xml","locations":{"position":1}}]}`)
	_, err = mainDB.Exec(`
		INSERT INTO MEDIA (BOOK_ID, MEDIA_TYPE, STATUS, CREATED_DATE, LAST_MODIFIED_DATE, COMMENT, PAGE_COUNT, EXTENSION_CLASS, EXTENSION_VALUE_BLOB, EPUB_DIVINA_COMPATIBLE, EPUB_IS_KEPUB)
		VALUES
		('book-1', 'application/zip', 'READY', ?, ?, '', 1, NULL, NULL, 0, 0),
		('book-2', 'application/epub+zip', 'READY', ?, ?, '', 2, 'org.gotson.komga.domain.model.MediaExtensionEpub', ?, 1, 0)
	`, ts1, ts2, ts1, ts2, gzipBytes(t, epubExtJSON))
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO MEDIA_PAGE (FILE_NAME, MEDIA_TYPE, NUMBER, BOOK_ID, width, height, FILE_HASH, FILE_SIZE)
		VALUES ('001.jpg', 'image/jpeg', 1, 'book-1', 1200, 1800, 'pagehash-1', 50000)
	`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO MEDIA_FILE (FILE_NAME, BOOK_ID, MEDIA_TYPE, SUB_TYPE, FILE_SIZE)
		VALUES ('ch1.xhtml', 'book-2', 'application/xhtml+xml', 'EPUB_PAGE', 1234)
	`)
	require.NoError(t, err)

	// Read progress: book-1 plain/NULL device fields, book-2 gzipped R2Locator + NULL read_date
	locatorJSON := []byte(`{"href":"ch1.xhtml","type":"application/xhtml+xml","title":"Ch 1","locations":{"position":1,"progression":0.5}}`)
	_, err = mainDB.Exec(`
		INSERT INTO READ_PROGRESS (BOOK_ID, USER_ID, CREATED_DATE, LAST_MODIFIED_DATE, PAGE, COMPLETED, READ_DATE, device_id, device_name, locator)
		VALUES
		('book-1', 'user-1', ?, ?, 1, 1, ?, NULL, NULL, NULL),
		('book-2', 'user-1', ?, ?, 2, 0, NULL, 'dev-1', 'Kobo', ?)
	`, ts1, ts2, ts2, ts1, ts2, gzipBytes(t, locatorJSON))
	require.NoError(t, err)

	// Collection & ReadList (including an empty readlist to verify JSON "[]" instead of "null")
	_, err = mainDB.Exec(`INSERT INTO COLLECTION (ID, NAME, ORDERED, SERIES_COUNT, CREATED_DATE, LAST_MODIFIED_DATE) VALUES ('col-1', 'Favorites', 1, 1, ?, ?)`, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO COLLECTION_SERIES (COLLECTION_ID, SERIES_ID, NUMBER) VALUES ('col-1', 'series-1', 0)`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO READLIST (ID, NAME, BOOK_COUNT, CREATED_DATE, LAST_MODIFIED_DATE, SUMMARY, ORDERED)
		VALUES ('rl-1', 'Reading Order', 2, ?, ?, 'Read in order', 1), ('rl-empty', 'Empty RL', 0, ?, ?, '', 0)
	`, ts1, ts2, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO READLIST_BOOK (READLIST_ID, BOOK_ID, NUMBER) VALUES ('rl-1', 'book-2', 0), ('rl-1', 'book-1', 5)`)
	require.NoError(t, err)

	// Thumbnails (generated bytes + sidecar file:// URL)
	_, err = mainDB.Exec(`
		INSERT INTO THUMBNAIL_BOOK (ID, THUMBNAIL, URL, SELECTED, TYPE, CREATED_DATE, LAST_MODIFIED_DATE, BOOK_ID, WIDTH, HEIGHT, MEDIA_TYPE, FILE_SIZE)
		VALUES
		('tb-1', ?, NULL, 1, 'GENERATED', ?, ?, 'book-1', 300, 450, 'image/webp', 4),
		('tb-2', NULL, 'file:///comics/%E6%BC%AB%E7%94%BB%20(Root)/cover.jpg', 0, 'SIDECAR', ?, ?, 'book-2', 400, 600, 'image/jpeg', 120)
	`, []byte("webp"), ts1, ts2, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO THUMBNAIL_SERIES (ID, URL, SELECTED, THUMBNAIL, TYPE, CREATED_DATE, LAST_MODIFIED_DATE, SERIES_ID, WIDTH, HEIGHT, MEDIA_TYPE, FILE_SIZE)
		VALUES ('ts-1', 'file:///comics/%E6%BC%AB%E7%94%BB%20(Root)/Dragon%20Ball%20(1984)/folder.jpg', 1, NULL, 'SIDECAR', ?, ?, 'series-1', 500, 700, 'image/jpeg', 200)
	`, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO THUMBNAIL_COLLECTION (ID, SELECTED, THUMBNAIL, TYPE, COLLECTION_ID, CREATED_DATE, LAST_MODIFIED_DATE, WIDTH, HEIGHT, MEDIA_TYPE, FILE_SIZE)
		VALUES ('tc-1', 1, ?, 'USER_UPLOADED', 'col-1', ?, ?, 200, 300, 'image/png', 3)
	`, []byte("png"), ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO THUMBNAIL_READLIST (ID, SELECTED, THUMBNAIL, TYPE, READLIST_ID, CREATED_DATE, LAST_MODIFIED_DATE, WIDTH, HEIGHT, MEDIA_TYPE, FILE_SIZE)
		VALUES ('tr-1', 1, ?, 'USER_UPLOADED', 'rl-1', ?, ?, 200, 300, 'image/png', 3)
	`, []byte("png"), ts1, ts2)
	require.NoError(t, err)

	// Sidecar, PageHash + PageHashThumbnail, HistoricalEvent, SyncPoint, Settings, and archive-only tables
	_, err = mainDB.Exec(`
		INSERT INTO SIDECAR (URL, PARENT_URL, LAST_MODIFIED_TIME, LIBRARY_ID)
		VALUES ('file:///comics/%E6%BC%AB%E7%94%BB%20(Root)/Dragon%20Ball%20(1984)/folder.jpg', 'file:///comics/%E6%BC%AB%E7%94%BB%20(Root)/Dragon%20Ball%20(1984)', ?, 'lib-1')
	`, ts1)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO PAGE_HASH (HASH, SIZE, ACTION, DELETE_COUNT, CREATED_DATE, LAST_MODIFIED_DATE)
		VALUES ('pagehash-1', 50000, 'DELETE_AUTO', 3, ?, ?)
	`, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO PAGE_HASH_THUMBNAIL (HASH, THUMBNAIL) VALUES ('pagehash-1', ?)`, []byte("phthumb"))
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO HISTORICAL_EVENT (ID, TYPE, BOOK_ID, SERIES_ID, TIMESTAMP) VALUES ('ev-1', 'BOOK_IMPORTED', 'book-1', 'series-1', ?)`, ts1)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO HISTORICAL_EVENT_PROPERTIES (ID, KEY, VALUE) VALUES ('ev-1', 'source', 'scan')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO SYNC_POINT (ID, CREATED_DATE, USER_ID, API_KEY_ID) VALUES ('sp-1', ?, 'user-1', 'key-1')`, ts1)
	require.NoError(t, err)
	_, err = mainDB.Exec(`
		INSERT INTO SYNC_POINT_BOOK (SYNC_POINT_ID, BOOK_ID, BOOK_CREATED_DATE, BOOK_LAST_MODIFIED_DATE, BOOK_FILE_LAST_MODIFIED, BOOK_FILE_SIZE, BOOK_FILE_HASH, BOOK_METADATA_LAST_MODIFIED_DATE, SYNCED, BOOK_THUMBNAIL_ID)
		VALUES ('sp-1', 'book-1', ?, ?, ?, 1024, 'hash-b1', ?, 1, 'tb-1')
	`, ts1, ts2, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO SYNC_POINT_READLIST (SYNC_POINT_ID, READLIST_ID, READLIST_NAME, READLIST_CREATED_DATE, READLIST_LAST_MODIFIED_DATE, SYNCED) VALUES ('sp-1', 'rl-1', 'Reading Order', ?, ?, 1)`, ts1, ts2)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO SYNC_POINT_READLIST_BOOK (SYNC_POINT_ID, READLIST_ID, BOOK_ID) VALUES ('sp-1', 'rl-1', 'book-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO SERVER_SETTINGS (KEY, VALUE) VALUES ('DELETE_EMPTY_COLLECTIONS', 'true'), ('NULL_SETTING', NULL)`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO CLIENT_SETTINGS_GLOBAL (KEY, VALUE, ALLOW_UNAUTHORIZED) VALUES ('theme', 'dark', 1)`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO CLIENT_SETTINGS_USER (USER_ID, KEY, VALUE) VALUES ('user-1', 'layout', 'grid')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO ANNOUNCEMENTS_READ (USER_ID, ANNOUNCEMENT_ID) VALUES ('user-1', 'ann-1')`)
	require.NoError(t, err)
	_, err = mainDB.Exec(`INSERT INTO BOOK_PROJECTION (BOOK_ID, PROFILE, FILE_SIZE, CREATED_DATE, LAST_MODIFIED_DATE) VALUES ('book-2', 'DIVINA', 999, ?, ?)`, ts1, ts2)
	require.NoError(t, err)

	return sqliteFixtures{mainPath: mainPath, tasksPath: tasksPath}
}

func TestTargetResetTablesCoverSchema(t *testing.T) {
	_, db := newIsolatedPGDB(t)
	applyBaselineWithGoose(t, db)

	var tables []string
	require.NoError(t, db.SelectContext(t.Context(), &tables,
		`SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename`))

	covered := map[string]bool{
		"goose_db_version": true,
	}
	for _, tbl := range targetResetTables {
		covered[tbl] = true
	}
	for _, tbl := range tables {
		require.True(t, covered[tbl], "schema table %q must be listed in targetResetTables or targetPreservedTables", tbl)
	}
}

func TestDryRun_EmptyTargetIsStrictlyReadOnly(t *testing.T) {
	fixtures := buildKomgaSQLiteFixtures(t)
	dsn, db := newIsolatedPGDB(t)
	outDir := filepath.Join(t.TempDir(), "dry-run")

	pm, err := ParsePathMap("/comics=/mnt/library")
	require.NoError(t, err)

	runner, err := NewRunner(Config{
		Mode:            ModeDryRun,
		SQLiteMainPath:  fixtures.mainPath,
		SQLiteTasksPath: fixtures.tasksPath,
		PostgresDSN:     dsn,
		OutDir:          outDir,
		BatchSize:       100,
		PathMaps:        []PathMap{pm},
	})
	require.NoError(t, err)
	defer runner.Close()

	summary, err := runner.Run(t.Context())
	require.NoError(t, err)
	require.Empty(t, summary.Failures)
	require.Equal(t, "uninitialized", summary.TargetSchema)

	// Target database must remain completely untouched (zero tables, no goose_db_version).
	var tableCount int
	require.NoError(t, db.GetContext(t.Context(), &tableCount,
		`SELECT count(*) FROM pg_tables WHERE schemaname = 'public'`))
	require.Zero(t, tableCount, "dry-run must not create schema tables in an empty database")

	// Main and tasks flyway_schema_history must produce distinct archive files.
	require.Contains(t, summary.Archives, "main_flyway_schema_history")
	require.Contains(t, summary.Archives, "tasks_flyway_schema_history")
	require.Contains(t, summary.Archives, "tasks_task")
	require.Contains(t, summary.Archives, "book_projection")
	require.NotContains(t, summary.Archives, "page_hash_thumbnail")

	mainArchive, err := os.ReadFile(filepath.Join(outDir, "archive", "main_flyway_schema_history.ndjson"))
	require.NoError(t, err)
	tasksArchive, err := os.ReadFile(filepath.Join(outDir, "archive", "tasks_flyway_schema_history.ndjson"))
	require.NoError(t, err)
	require.Contains(t, string(mainArchive), "V20260921111319__book_projection.sql")
	require.Contains(t, string(tasksArchive), "V1__tasks.sql")

	// Reusing the same outDir must refuse to overwrite existing archives.
	runner2, err := NewRunner(Config{
		Mode:            ModeDryRun,
		SQLiteMainPath:  fixtures.mainPath,
		SQLiteTasksPath: fixtures.tasksPath,
		PostgresDSN:     dsn,
		OutDir:          outDir,
		BatchSize:       100,
	})
	require.NoError(t, err)
	defer runner2.Close()
	_, err = runner2.Run(t.Context())
	require.ErrorContains(t, err, "already exists")
}

func TestApply_RejectsSchemaMismatchesAndNonEmptySkipReset(t *testing.T) {
	fixtures := buildKomgaSQLiteFixtures(t)

	t.Run("unmanaged tables without goose_db_version", func(t *testing.T) {
		dsn, db := newIsolatedPGDB(t)
		_, err := db.ExecContext(t.Context(), `CREATE TABLE public.library (id text PRIMARY KEY)`)
		require.NoError(t, err)

		runner, err := NewRunner(Config{
			Mode: ModeApply, SQLiteMainPath: fixtures.mainPath, SQLiteTasksPath: fixtures.tasksPath,
			PostgresDSN: dsn, OutDir: t.TempDir(), BatchSize: 100, InitSchema: true, ResetTarget: true,
		})
		require.NoError(t, err)
		defer runner.Close()
		_, err = runner.Run(t.Context())
		require.ErrorContains(t, err, "no applied goose_db_version")
	})

	t.Run("mismatched goose version", func(t *testing.T) {
		dsn, db := newIsolatedPGDB(t)
		applyBaselineWithGoose(t, db)
		_, err := db.ExecContext(t.Context(), `INSERT INTO goose_db_version (version_id, is_applied) VALUES (9, true)`)
		require.NoError(t, err)

		runner, err := NewRunner(Config{
			Mode: ModeApply, SQLiteMainPath: fixtures.mainPath, SQLiteTasksPath: fixtures.tasksPath,
			PostgresDSN: dsn, OutDir: t.TempDir(), BatchSize: 100, InitSchema: true, ResetTarget: true,
		})
		require.NoError(t, err)
		defer runner.Close()
		_, err = runner.Run(t.Context())
		require.ErrorContains(t, err, "target schema version mismatch")
	})

	t.Run("empty target with init-schema disabled", func(t *testing.T) {
		dsn, _ := newIsolatedPGDB(t)
		runner, err := NewRunner(Config{
			Mode: ModeApply, SQLiteMainPath: fixtures.mainPath, SQLiteTasksPath: fixtures.tasksPath,
			PostgresDSN: dsn, OutDir: t.TempDir(), BatchSize: 100, InitSchema: false, ResetTarget: true,
		})
		require.NoError(t, err)
		defer runner.Close()
		_, err = runner.Run(t.Context())
		require.ErrorContains(t, err, "target database is empty")
	})

	t.Run("skip-reset-target refuses non-empty tables including task and search activation", func(t *testing.T) {
		dsn, db := newIsolatedPGDB(t)
		applyBaselineWithGoose(t, db)
		_, err := db.ExecContext(t.Context(), `INSERT INTO public.task (id, type, status) VALUES ('stale-task', 'SCAN', 'PENDING')`)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), `INSERT INTO public.search_document_activation (singleton) VALUES (true)`)
		require.NoError(t, err)

		runner, err := NewRunner(Config{
			Mode: ModeApply, SQLiteMainPath: fixtures.mainPath, SQLiteTasksPath: fixtures.tasksPath,
			PostgresDSN: dsn, OutDir: t.TempDir(), BatchSize: 100, InitSchema: true, ResetTarget: false,
		})
		require.NoError(t, err)
		defer runner.Close()
		_, err = runner.Run(t.Context())
		require.ErrorContains(t, err, "--skip-reset-target requires empty target tables")
		require.ErrorContains(t, err, "task")
		require.ErrorContains(t, err, "search_document_activation")
	})
}

func TestApply_EndToEndMigrationAndAppStartup(t *testing.T) {
	fixtures := buildKomgaSQLiteFixtures(t)
	dsn, db := newIsolatedPGDB(t)

	pm, err := ParsePathMap("/comics=/mnt/library")
	require.NoError(t, err)

	// Run 1: empty target initialized via InitSchema=true, applying all entities and --path-map.
	outDir1 := filepath.Join(t.TempDir(), "apply-1")
	runner1, err := NewRunner(Config{
		Mode:            ModeApply,
		SQLiteMainPath:  fixtures.mainPath,
		SQLiteTasksPath: fixtures.tasksPath,
		PostgresDSN:     dsn,
		OutDir:          outDir1,
		BatchSize:       100,
		InitSchema:      true,
		ResetTarget:     true,
		PathMaps:        []PathMap{pm},
	})
	require.NoError(t, err)
	defer runner1.Close()

	summary1, err := runner1.Run(t.Context())
	require.NoError(t, err)
	require.Empty(t, summary1.Failures)
	require.Equal(t, "goose version 1", summary1.TargetSchema)

	// Verify stale operational tables are truncated when re-running apply with ResetTarget=true.
	_, err = db.ExecContext(t.Context(), `INSERT INTO public.task (id, type, status) VALUES ('stale-task', 'SCAN', 'PENDING')`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO public.search_document_activation (singleton) VALUES (true)`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `INSERT INTO public.read_progress_state (book_id, user_id, revision) VALUES ('book-1', 'user-1', 99)`)
	require.NoError(t, err)

	outDir2 := filepath.Join(t.TempDir(), "apply-2")
	runner2, err := NewRunner(Config{
		Mode:            ModeApply,
		SQLiteMainPath:  fixtures.mainPath,
		SQLiteTasksPath: fixtures.tasksPath,
		PostgresDSN:     dsn,
		OutDir:          outDir2,
		BatchSize:       100,
		InitSchema:      true,
		ResetTarget:     true,
		PathMaps:        []PathMap{pm},
	})
	require.NoError(t, err)
	defer runner2.Close()

	summary2, err := runner2.Run(t.Context())
	require.NoError(t, err)
	require.Empty(t, summary2.Failures)

	// Stale operational tables must have been reset.
	for _, tbl := range []string{"task", "search_document_activation", "read_progress_state"} {
		var cnt int
		require.NoError(t, db.GetContext(t.Context(), &cnt, "SELECT count(*) FROM "+tbl), tbl)
		require.Zero(t, cnt, "resetTargetTables must clear %s", tbl)
	}

	// Verify SQL invariants from the migration guide.
	for _, q := range []string{
		`SELECT count(*) FROM book WHERE one_shot IS NULL`,
		`SELECT count(*) FROM book WHERE file_hash_koreader IS NULL OR file_hash_koreader <> ''`,
		`SELECT count(*) FROM book WHERE url LIKE 'file://%'`,
		`SELECT count(*) FROM library WHERE root LIKE 'file://%'`,
		`SELECT count(*) FROM series WHERE url LIKE 'file://%'`,
		`SELECT count(*) FROM sidecar WHERE url LIKE 'file://%' OR parent_url LIKE 'file://%'`,
		`SELECT count(*) FROM thumbnail_book WHERE url LIKE 'file://%'`,
		`SELECT count(*) FROM thumbnail_series WHERE url LIKE 'file://%'`,
	} {
		var cnt int
		require.NoError(t, db.GetContext(t.Context(), &cnt, q), q)
		require.Zero(t, cnt, q)
	}

	// Verify authorless book_metadata.authors is JSON "[]" (never "null").
	var rawAuthors []byte
	require.NoError(t, db.GetContext(t.Context(), &rawAuthors, `SELECT authors FROM book_metadata WHERE book_id = 'book-2'`))
	require.Equal(t, "[]", string(rawAuthors))

	// Verify unmapped book warning is emitted cleanly.
	require.True(t, strings.Contains(strings.Join(summary2.Warnings, "\n"), "book.url"))

	// Now boot komga-next startup migrations: must backfill/verify search docs, build GIN, activate search.
	require.NoError(t, database.RunMigrationsContext(t.Context(), db, slog.Default()))
	require.NoError(t, database.ValidateSearchDocumentIndexes(t.Context(), db))

	var active bool
	require.NoError(t, db.GetContext(t.Context(), &active, `SELECT public.search_documents_active()`))
	require.True(t, active)

	var searchMatches int
	require.NoError(t, db.GetContext(t.Context(), &searchMatches,
		`SELECT count(*) FROM public.book_search_document WHERE document @@ websearch_to_tsquery('simple', 'Goku Toriyama')`))
	require.Equal(t, 1, searchMatches)

	// Exercise real PostgreSQL repositories on migrated data.
	libRepo := postgres.NewLibraryRepository(db.DB)
	lib, err := libRepo.FindByID(t.Context(), "lib-1")
	require.NoError(t, err)
	require.Equal(t, "/mnt/library/漫画 (Root)", lib.Root)
	require.NotNil(t, lib.ImportComicInfoBook)
	require.False(t, *lib.ImportComicInfoBook)
	require.NotNil(t, lib.ImportComicInfoSeries)
	require.True(t, *lib.ImportComicInfoSeries)
	require.NotNil(t, lib.ImportComicInfoReadList)
	require.True(t, *lib.ImportComicInfoReadList)
	require.NotNil(t, lib.ScanOnStartup)
	require.True(t, *lib.ScanOnStartup)

	bookRepo := postgres.NewBookRepository(db)
	b1, err := bookRepo.FindByID(t.Context(), "book-1")
	require.NoError(t, err)
	require.Equal(t, "/mnt/library/漫画 (Root)/Dragon Ball (1984)/Vol 100% #1.cbz", b1.URL)
	require.False(t, b1.OneShot)

	b2, err := bookRepo.FindByID(t.Context(), "book-2")
	require.NoError(t, err)
	require.Equal(t, "/unmapped/Oneshot (2025).epub", b2.URL)
	require.True(t, b2.OneShot)

	mediaRepo := postgres.NewMediaRepository(db)
	m1, err := mediaRepo.FindByBookID(t.Context(), "book-1")
	require.NoError(t, err)
	require.Len(t, m1.Pages, 1)
	require.Equal(t, 1200, m1.Pages[0].Width)
	require.Equal(t, 1800, m1.Pages[0].Height)
	m2, err := mediaRepo.FindByBookID(t.Context(), "book-2")
	require.NoError(t, err)
	require.NotNil(t, m2.Extension)
	require.True(t, m2.Extension.IsFixedLayout)
	require.Len(t, m2.Extension.TOC, 1)

	thumbBookRepo := postgres.NewThumbnailBookRepository(db, nil)
	thumbs, err := thumbBookRepo.FindByBookID(t.Context(), "book-2")
	require.NoError(t, err)
	require.Len(t, thumbs, 1)
	require.NotNil(t, thumbs[0].URL)
	require.Equal(t, "/mnt/library/漫画 (Root)/cover.jpg", *thumbs[0].URL)
	require.Equal(t, 400, thumbs[0].Dimension.Width)
	require.Equal(t, 600, thumbs[0].Dimension.Height)

	phRepo := postgres.NewPageHashRepository(db)
	known, totalKnown, err := phRepo.FindAllKnown(t.Context(), nil, nil, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, totalKnown)
	require.Equal(t, 3, known[0].DeleteCount)
	require.NotNil(t, known[0].LastModified)
	phThumb, err := phRepo.GetKnownThumbnail(t.Context(), "pagehash-1")
	require.NoError(t, err)
	require.Equal(t, []byte("phthumb"), phThumb)

	rlRepo := postgres.NewReadListRepository(db.DB)
	rl, err := rlRepo.FindByID(t.Context(), "rl-1")
	require.NoError(t, err)
	require.Equal(t, model.StringSlice{"book-2", "book-1"}, rl.BookIDs)

	// Verify migrated read_progress + gunzipped R2Locator + on-demand read_progress_state CAS.
	rpRepo := postgres.NewReadProgressRepository(db.DB)
	rp2, err := rpRepo.FindByBookIDAndUserID(t.Context(), "book-2", "user-1")
	require.NoError(t, err)
	require.NotNil(t, rp2)
	require.NotNil(t, rp2.Locator)
	require.Equal(t, "ch1.xhtml", rp2.Locator.Href)

	state, err := rpRepo.(*postgres.ReadProgressRepositoryImpl).FindState(t.Context(), "book-2", "user-1")
	require.NoError(t, err)
	require.EqualValues(t, 0, state.Revision)
	res, err := rpRepo.(*postgres.ReadProgressRepositoryImpl).UpsertConditional(t.Context(), &model.ReadProgress{
		BookID: "book-2", UserID: "user-1", Page: 3, ReadDate: time.Now().UTC(),
	}, 0, "op-after-migrate", "hash-1")
	require.NoError(t, err)
	require.True(t, res.Applied)
	require.EqualValues(t, 1, res.Revision)
	_, err = rpRepo.(*postgres.ReadProgressRepositoryImpl).UpsertConditional(t.Context(), &model.ReadProgress{
		BookID: "book-2", UserID: "user-1", Page: 4, ReadDate: time.Now().UTC(),
	}, 0, "op-stale-base", "hash-2")
	require.ErrorIs(t, err, model.ErrProgressConflict)

	// Exercise BookDtoRepository & SeriesDtoRepository full-text search on migrated data.
	userRepo := postgres.NewUserRepository(db.DB)
	u, err := userRepo.FindByID(t.Context(), "user-1")
	require.NoError(t, err)
	require.True(t, u.IsAdmin())

	searchCtx := model.SearchContext{UserID: u.ID}
	bookDtoRepo := postgres.NewBookDtoRepository(db)
	bookPage, err := bookDtoRepo.FindAllWithSearch(t.Context(), model.BookSearch{FullTextSearch: "Goku"}, searchCtx, model.NewPageable(0, 10))
	require.NoError(t, err)
	require.EqualValues(t, 1, bookPage.TotalElements)
	require.Equal(t, "book-1", bookPage.Content[0].ID)

	seriesDtoRepo := postgres.NewSeriesDtoRepository(db)
	seriesPage, err := seriesDtoRepo.FindAllWithSearch(t.Context(), model.SeriesSearch{FullTextSearch: "Toriyama"}, searchCtx, model.NewPageable(0, 10))
	require.NoError(t, err)
	require.EqualValues(t, 1, seriesPage.TotalElements)
	require.Equal(t, "series-1", seriesPage.Content[0].ID)

	colRepo := postgres.NewCollectionRepository(db.DB)
	col, err := colRepo.FindByID(t.Context(), "col-1")
	require.NoError(t, err)
	require.Equal(t, model.StringSlice{"series-1"}, col.SeriesIDs)

	sidecarRepo := postgres.NewSidecarRepository(db)
	sidecars, err := sidecarRepo.FindByLibraryID(t.Context(), "lib-1")
	require.NoError(t, err)
	require.Len(t, sidecars, 1)
	require.Equal(t, "/mnt/library/漫画 (Root)/Dragon Ball (1984)/folder.jpg", sidecars[0].URL)
	require.Equal(t, "/mnt/library/漫画 (Root)/Dragon Ball (1984)", sidecars[0].ParentURL)

	apiKeyRepo := postgres.NewApiKeyRepository(db.DB)
	key, err := apiKeyRepo.FindByKey(t.Context(), "secret-key-1")
	require.NoError(t, err)
	require.NotNil(t, key)
	require.Equal(t, "user-1", key.UserID)

	settingsRepo := postgres.NewServerSettingsRepository(db.DB)
	allSettings, err := settingsRepo.GetAll(t.Context())
	require.NoError(t, err)
	require.Equal(t, "true", allSettings["DELETE_EMPTY_COLLECTIONS"])
	require.Equal(t, "", allSettings["NULL_SETTING"])

	clientSettingsRepo := postgres.NewClientSettingsRepository(db.DB)
	globalCS, err := clientSettingsRepo.FindAllGlobal(t.Context(), true)
	require.NoError(t, err)
	require.Equal(t, "dark", globalCS["theme"].Value)

	// Verify summary.json round-trips cleanly.
	summaryRaw, err := os.ReadFile(filepath.Join(outDir2, "summary.json"))
	require.NoError(t, err)
	var decoded Summary
	require.NoError(t, json.Unmarshal(summaryRaw, &decoded))
	require.Equal(t, ModeApply, decoded.Mode)
	require.Equal(t, []string{"/comics=/mnt/library"}, decoded.PathMaps)
}

func TestRunCLI_EndToEndDryRunAndApply(t *testing.T) {
	fixtures := buildKomgaSQLiteFixtures(t)
	dsn, db := newIsolatedPGDB(t)

	dryOut := filepath.Join(t.TempDir(), "cli-dry")
	var outBuf bytes.Buffer
	err := RunCLI("komga-next migrate-sqlite", []string{
		"dry-run",
		"--sqlite-main", fixtures.mainPath,
		"--sqlite-tasks", fixtures.tasksPath,
		"--pg-dsn", dsn,
		"--out-dir", dryOut,
		"--path-map", "/comics=/srv/media",
	}, &outBuf, io.Discard)
	require.NoError(t, err)
	require.Contains(t, outBuf.String(), "Mode=dry-run")

	var tableCount int
	require.NoError(t, db.GetContext(t.Context(), &tableCount,
		`SELECT count(*) FROM pg_tables WHERE schemaname = 'public'`))
	require.Zero(t, tableCount)

	applyOut := filepath.Join(t.TempDir(), "cli-apply")
	outBuf.Reset()
	err = RunCLI("komga-next migrate-sqlite", []string{
		"apply",
		"--sqlite-main", fixtures.mainPath,
		"--sqlite-tasks", fixtures.tasksPath,
		"--pg-dsn", dsn,
		"--out-dir", applyOut,
		"--path-map", "/comics=/srv/media",
	}, &outBuf, io.Discard)
	require.NoError(t, err)
	require.Contains(t, outBuf.String(), "Mode=apply")

	var root string
	require.NoError(t, db.GetContext(t.Context(), &root, `SELECT root FROM library WHERE id = 'lib-1'`))
	require.Equal(t, "/srv/media/漫画 (Root)", root)
}
