package sqlitepg

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseMode(t *testing.T) {
	t.Parallel()

	mode, err := ParseMode("dry-run")
	require.NoError(t, err)
	require.Equal(t, ModeDryRun, mode)

	mode, err = ParseMode("APPLY")
	require.NoError(t, err)
	require.Equal(t, ModeApply, mode)

	_, err = ParseMode("unknown")
	require.Error(t, err)
}

func TestConfigValidate(t *testing.T) {
	t.Parallel()

	base := func() Config {
		return Config{
			Mode:            ModeDryRun,
			SQLiteMainPath:  "/tmp/main.sqlite",
			SQLiteTasksPath: "/tmp/tasks.sqlite",
			PostgresDSN:     "host=localhost port=5432 user=postgres password=postgres dbname=komga sslmode=disable",
			OutDir:          "temp/migration/test",
			BatchSize:       1000,
		}
	}

	require.NoError(t, base().Validate())

	cfg := base()
	cfg.BatchSize = 0
	require.Error(t, cfg.Validate())

	cfg = base()
	cfg.InitSchema = true
	require.ErrorContains(t, cfg.Validate(), "dry-run")

	cfg = base()
	cfg.Mode = ModeApply
	cfg.InitSchema = true
	require.NoError(t, cfg.Validate())

	cfg = base()
	cfg.PathMaps = []PathMap{
		{Src: "/data/comics", Dst: "/mnt/a"},
		{Src: "/data/comics", Dst: "/mnt/b"},
	}
	require.ErrorContains(t, cfg.Validate(), "conflicting --path-map")
}
