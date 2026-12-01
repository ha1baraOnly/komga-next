package sqlitepg

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenSQLiteReadOnly_WALAndSpecialChars(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "sub dir #1 漫画 100%")
	require.NoError(t, ensureDir(dir))
	dbPath := filepath.Join(dir, "database.sqlite")

	uri := url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(dbPath),
		RawQuery: "_pragma=journal_mode(WAL)",
	}
	writer, err := sql.Open("sqlite", uri.String())
	require.NoError(t, err)
	defer writer.Close()

	_, err = writer.Exec(`CREATE TABLE item (id TEXT PRIMARY KEY, name TEXT NOT NULL)`)
	require.NoError(t, err)
	_, err = writer.Exec(`INSERT INTO item (id, name) VALUES ('1', 'from-wal')`)
	require.NoError(t, err)

	ro, err := openSQLiteReadOnly(dbPath)
	require.NoError(t, err)
	defer ro.Close()

	var name string
	require.NoError(t, ro.QueryRow(`SELECT name FROM item WHERE id = '1'`).Scan(&name))
	require.Equal(t, "from-wal", name)

	// Read-only enforcement must reject mutations.
	_, err = ro.Exec(`INSERT INTO item (id, name) VALUES ('2', 'blocked')`)
	require.Error(t, err)
}

func TestParseTimestampAndGunzip(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   any
		want time.Time
	}{
		{
			name: "komga localdatetime without tz",
			in:   "2026-05-01T12:34:56.789000",
			want: time.Date(2026, 5, 1, 12, 34, 56, 789000000, time.UTC),
		},
		{
			name: "komga localdatetime whole second",
			in:   "2026-05-01T12:34:56",
			want: time.Date(2026, 5, 1, 12, 34, 56, 0, time.UTC),
		},
		{
			name: "rfc3339",
			in:   "2026-05-01T12:34:56Z",
			want: time.Date(2026, 5, 1, 12, 34, 56, 0, time.UTC),
		},
		{
			name: "sqlite current_timestamp",
			in:   "2026-05-01 12:34:56",
			want: time.Date(2026, 5, 1, 12, 34, 56, 0, time.UTC),
		},
		{
			name: "date only",
			in:   "2026-05-01",
			want: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "epoch millis int64",
			in:   int64(1777638896789),
			want: time.UnixMilli(1777638896789).UTC(),
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := toTimestamp(tc.in)
			require.NoError(t, err)
			require.Equal(t, tc.want, got.(time.Time).UTC())
		})
	}

	plain := []byte(`{"href":"ch1.xhtml","type":"application/xhtml+xml"}`)
	out, err := gunzipIfNeeded(plain)
	require.NoError(t, err)
	require.Equal(t, plain, out)

	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	_, err = gz.Write(plain)
	require.NoError(t, err)
	require.NoError(t, gz.Close())

	out, err = gunzipIfNeeded(gzBuf.Bytes())
	require.NoError(t, err)
	require.Equal(t, plain, out)
}

func TestTargetDSNHintMasksPasswords(t *testing.T) {
	t.Parallel()

	require.Equal(t,
		"host=db port=5432 user=komga password=*** dbname=komga sslmode=disable",
		targetDSNHint("host=db port=5432 user=komga password=secret dbname=komga sslmode=disable"),
	)
	require.Equal(t,
		"postgres://komga:xxxxx@db:5432/komga?sslmode=disable",
		targetDSNHint("postgres://komga:secret@db:5432/komga?sslmode=disable"),
	)
}
