package sqlitepg

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type pathMapFlag []PathMap

func (f *pathMapFlag) String() string {
	parts := make([]string, len(*f))
	for i, m := range *f {
		parts[i] = m.Src + "=" + m.Dst
	}
	return strings.Join(parts, ",")
}

func (f *pathMapFlag) Set(raw string) error {
	pm, err := ParsePathMap(raw)
	if err != nil {
		return err
	}
	*f = append(*f, pm)
	return nil
}

// ParseCLIFlags parses CLI arguments into a validated Config. It returns
// flag.ErrHelp when the caller asked for usage output.
func ParseCLIFlags(program string, args []string, stderr io.Writer) (Config, error) {
	if isHelpRequest(args) {
		newCLIFlagSet(program, stderr, &flagValues{}).Usage()
		return Config{}, flag.ErrHelp
	}

	positionalMode, flagArgs, err := splitPositionalMode(program, args)
	if err != nil {
		return Config{}, err
	}

	var vals flagValues
	fs := newCLIFlagSet(program, stderr, &vals)
	if err := fs.Parse(flagArgs); err != nil {
		return Config{}, err
	}
	if fs.NArg() > 0 {
		return Config{}, fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " "))
	}

	explicit := explicitFlags(fs)
	mode, err := resolveCLIMode(positionalMode, vals.mode, explicit["mode"], program)
	if err != nil {
		return Config{}, err
	}

	cfg := buildCLIConfig(mode, &vals, explicit)
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func isHelpRequest(args []string) bool {
	return len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help")
}

func splitPositionalMode(program string, args []string) (Mode, []string, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", args, nil
	}
	parsed, err := ParseMode(args[0])
	if err != nil {
		return "", nil, fmt.Errorf("%w (usage: %s <dry-run|apply> [flags])", err, program)
	}
	return parsed, args[1:], nil
}

func explicitFlags(fs *flag.FlagSet) map[string]bool {
	explicit := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		explicit[f.Name] = true
	})
	return explicit
}

func buildCLIConfig(mode Mode, vals *flagValues, explicit map[string]bool) Config {
	outDir := strings.TrimSpace(vals.outDir)
	if outDir == "" {
		outDir = defaultOutDir(mode)
	}
	dsn := strings.TrimSpace(vals.pgDSN)
	if dsn == "" {
		dsn = DSNFromEnv()
	}
	initSchema := mode == ModeApply
	if explicit["init-schema"] {
		initSchema = vals.initSchema
	}
	return Config{
		Mode:            mode,
		SQLiteMainPath:  strings.TrimSpace(vals.sqliteMain),
		SQLiteTasksPath: strings.TrimSpace(vals.sqliteTasks),
		PostgresDSN:     dsn,
		OutDir:          outDir,
		BatchSize:       vals.batchSize,
		ResetTarget:     mode == ModeApply && !vals.skipReset,
		InitSchema:      initSchema,
		PathMaps:        append([]PathMap(nil), vals.pathMaps...),
	}
}

type flagValues struct {
	mode        string
	sqliteMain  string
	sqliteTasks string
	pgDSN       string
	outDir      string
	batchSize   int
	skipReset   bool
	initSchema  bool
	pathMaps    pathMapFlag
}

func newCLIFlagSet(program string, stderr io.Writer, vals *flagValues) *flag.FlagSet {
	fs := flag.NewFlagSet(program, flag.ContinueOnError)
	if stderr != nil {
		fs.SetOutput(stderr)
	}
	fs.StringVar(&vals.mode, "mode", "", "migration mode: dry-run or apply (can also be passed as the first positional argument)")
	fs.StringVar(&vals.sqliteMain, "sqlite-main", "", "path to Komga SQLite main database.sqlite")
	fs.StringVar(&vals.sqliteTasks, "sqlite-tasks", "", "path to Komga SQLite tasks.sqlite")
	fs.StringVar(&vals.pgDSN, "pg-dsn", "", "PostgreSQL DSN (defaults to PG_DSN, DATABASE_URL, or DATABASE_* env vars)")
	fs.StringVar(&vals.outDir, "out-dir", "", "output directory for reports and archived tables (default: temp/migration/<mode>-<timestamp>)")
	fs.IntVar(&vals.batchSize, "batch-size", 1000, "batch size hint")
	fs.BoolVar(&vals.skipReset, "skip-reset-target", false, "skip TRUNCATE before apply (requires all target tables to already be empty)")
	fs.BoolVar(&vals.initSchema, "init-schema", false, "initialize an empty target database schema via goose (default: true in apply, disallowed in dry-run)")
	fs.Var(&vals.pathMaps, "path-map", "repeatable path prefix rewrite <src_prefix>=<dst_prefix> for library/series/book/sidecar/thumbnail paths")
	fs.Usage = func() {
		out := fs.Output()
		fmt.Fprintf(out, "Usage: %s <dry-run|apply> [flags]\n\n", program)
		fmt.Fprintf(out, "Offline one-shot migration from Komga SQLite (database.sqlite + tasks.sqlite) to PostgreSQL.\n\nFlags:\n")
		fs.PrintDefaults()
	}
	return fs
}

func resolveCLIMode(positional Mode, flagMode string, flagSet bool, program string) (Mode, error) {
	if !flagSet {
		if positional == "" {
			return "", fmt.Errorf("mode is required (usage: %s <dry-run|apply> [flags])", program)
		}
		return positional, nil
	}
	parsedFlag, err := ParseMode(flagMode)
	if err != nil {
		return "", err
	}
	if positional != "" && positional != parsedFlag {
		return "", fmt.Errorf("conflicting modes: positional %q vs --mode %q", positional, parsedFlag)
	}
	return parsedFlag, nil
}

// RunCLI parses flags, runs the SQLite -> PostgreSQL migration with signal handling,
// and prints a human-readable summary location.
func RunCLI(program string, args []string, stdout, stderr io.Writer) error {
	cfg, err := ParseCLIFlags(program, args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}

	runner, err := NewRunner(cfg)
	if err != nil {
		return err
	}
	defer runner.Close()

	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	summary, err := runner.Run(ctx)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "Migration finished. Mode=%s\n", summary.Mode)
	fmt.Fprintf(stdout, "Summary: %s\n", filepath.Join(cfg.OutDir, "summary.json"))
	if len(summary.Failures) > 0 {
		fmt.Fprintf(stdout, "Failures: %d (see %s)\n", len(summary.Failures), filepath.Join(cfg.OutDir, "failures.ndjson"))
		return fmt.Errorf("migration completed with %d row failure(s); inspect %s",
			len(summary.Failures), filepath.Join(cfg.OutDir, "failures.ndjson"))
	}
	return nil
}

func defaultOutDir(mode Mode) string {
	stamp := time.Now().UTC().Format("20060102-150405")
	return filepath.Join("temp", "migration", fmt.Sprintf("%s-%s", mode, stamp))
}

// DSNFromEnv resolves a PostgreSQL DSN from PG_DSN, DATABASE_URL, or DATABASE_* vars.
func DSNFromEnv() string {
	for _, key := range []string{"PG_DSN", "DATABASE_URL"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}

	host := strings.TrimSpace(os.Getenv("DATABASE_HOST"))
	port := strings.TrimSpace(os.Getenv("DATABASE_PORT"))
	name := strings.TrimSpace(os.Getenv("DATABASE_NAME"))
	user := strings.TrimSpace(os.Getenv("DATABASE_USER"))
	password := os.Getenv("DATABASE_PASSWORD")
	sslmode := strings.TrimSpace(os.Getenv("DATABASE_SSLMODE"))

	if host == "" || name == "" || user == "" {
		return ""
	}
	if port == "" {
		port = "5432"
	}
	if sslmode == "" {
		sslmode = "disable"
	}

	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s", host, port, user, password, name, sslmode)
}
