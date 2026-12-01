package sqlitepg

import (
	"bytes"
	"flag"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseCLIFlags(t *testing.T) {
	baseArgs := []string{
		"--sqlite-main", "/tmp/database.sqlite",
		"--sqlite-tasks", "/tmp/tasks.sqlite",
		"--pg-dsn", "host=localhost port=5432 user=komga password=pw dbname=komga sslmode=disable",
	}

	t.Run("dry-run defaults read-only", func(t *testing.T) {
		cfg, err := ParseCLIFlags("komga-next migrate-sqlite", append([]string{"dry-run"}, baseArgs...), io.Discard)
		require.NoError(t, err)
		require.Equal(t, ModeDryRun, cfg.Mode)
		require.False(t, cfg.InitSchema)
		require.False(t, cfg.ResetTarget)
	})

	t.Run("apply defaults init-schema and reset-target", func(t *testing.T) {
		cfg, err := ParseCLIFlags("komga-next migrate-sqlite", append([]string{"apply"}, baseArgs...), io.Discard)
		require.NoError(t, err)
		require.Equal(t, ModeApply, cfg.Mode)
		require.True(t, cfg.InitSchema)
		require.True(t, cfg.ResetTarget)
	})

	t.Run("repeatable path-map and flag overrides", func(t *testing.T) {
		args := append([]string{
			"--mode", "apply",
			"--skip-reset-target",
			"--init-schema=false",
			"--path-map", "/comics=/mnt/comics",
			"--path-map", `C:\Manga=/mnt/manga`,
		}, baseArgs...)
		cfg, err := ParseCLIFlags("komga-next migrate-sqlite", args, io.Discard)
		require.NoError(t, err)
		require.Equal(t, ModeApply, cfg.Mode)
		require.False(t, cfg.ResetTarget)
		require.False(t, cfg.InitSchema)
		require.Equal(t, []PathMap{
			{Src: "/comics", Dst: "/mnt/comics"},
			{Src: "C:/Manga", Dst: "/mnt/manga"},
		}, cfg.PathMaps)
	})

	t.Run("rejects init-schema in dry-run", func(t *testing.T) {
		args := append([]string{"dry-run", "--init-schema"}, baseArgs...)
		_, err := ParseCLIFlags("komga-next migrate-sqlite", args, io.Discard)
		require.ErrorContains(t, err, "dry-run")
	})

	t.Run("rejects removed include flag", func(t *testing.T) {
		args := append([]string{"dry-run", "--include", "books"}, baseArgs...)
		_, err := ParseCLIFlags("komga-next migrate-sqlite", args, io.Discard)
		require.Error(t, err)
		require.Contains(t, err.Error(), "include")
	})

	t.Run("help returns ErrHelp and writes usage", func(t *testing.T) {
		var buf bytes.Buffer
		_, err := ParseCLIFlags("komga-next migrate-sqlite", []string{"--help"}, &buf)
		require.ErrorIs(t, err, flag.ErrHelp)
		require.Contains(t, buf.String(), "-path-map")
		require.NotContains(t, buf.String(), "-include")
	})
}

func TestDSNFromEnv(t *testing.T) {
	t.Setenv("PG_DSN", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DATABASE_HOST", "pg.local")
	t.Setenv("DATABASE_PORT", "")
	t.Setenv("DATABASE_NAME", "komga")
	t.Setenv("DATABASE_USER", "komga")
	t.Setenv("DATABASE_PASSWORD", "secret")
	t.Setenv("DATABASE_SSLMODE", "")

	require.Equal(t, "host=pg.local port=5432 user=komga password=secret dbname=komga sslmode=disable", DSNFromEnv())

	t.Setenv("DATABASE_URL", "postgres://u:p@h:5432/db")
	require.Equal(t, "postgres://u:p@h:5432/db", DSNFromEnv())

	t.Setenv("PG_DSN", "host=override")
	require.Equal(t, "host=override", DSNFromEnv())
}
