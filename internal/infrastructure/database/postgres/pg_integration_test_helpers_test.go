package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/config"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

type postgresTestEnv struct {
	Container *tcpostgres.PostgresContainer
	DB        *dbinfra.DB
	Cfg       *config.DatabaseConfig
}

var (
	postgresEnv     *postgresTestEnv
	postgresInitErr error
	postgresOnce    sync.Once
)

func TestMain(m *testing.M) {
	code := m.Run()

	if postgresEnv != nil {
		if postgresEnv.DB != nil {
			_ = postgresEnv.DB.Close()
		}
		if postgresEnv.Container != nil {
			_ = postgresEnv.Container.Terminate(context.Background())
		}
	}

	os.Exit(code)
}

func initPostgresTestEnv() error {
	ctx := context.Background()
	postgresImage := os.Getenv("KOMGA_TEST_POSTGRES_IMAGE")
	if postgresImage == "" {
		postgresImage = "postgres:18-alpine"
	}

	container, err := tcpostgres.Run(ctx,
		postgresImage,
		tcpostgres.WithDatabase("komga_pg_repo_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		return fmt.Errorf("start postgres container: %w", err)
	}

	host, err := container.Host(ctx)
	if err != nil {
		_ = container.Terminate(ctx)
		return fmt.Errorf("resolve postgres host: %w", err)
	}

	port, err := container.MappedPort(ctx, "5432")
	if err != nil {
		_ = container.Terminate(ctx)
		return fmt.Errorf("resolve postgres port: %w", err)
	}

	cfg := &config.DatabaseConfig{
		Host:            host,
		Port:            port.Int(),
		Name:            "komga_pg_repo_test",
		User:            "testuser",
		Password:        "testpass",
		SSLMode:         "disable",
		MaxIdleConns:    5,
		MaxOpenConns:    10,
		ConnMaxLifetime: time.Hour,
	}

	db, err := dbinfra.NewDB(cfg.DSN())
	if err != nil {
		_ = container.Terminate(ctx)
		return fmt.Errorf("connect postgres db: %w", err)
	}

	if err := dbinfra.RunMigrations(db, slog.Default()); err != nil {
		_ = db.Close()
		_ = container.Terminate(ctx)
		return fmt.Errorf("run main migrations: %w", err)
	}

	postgresEnv = &postgresTestEnv{
		Container: container,
		DB:        db,
		Cfg:       cfg,
	}
	return nil
}

func setupPostgresTestEnv(t *testing.T) *postgresTestEnv {
	t.Helper()
	postgresOnce.Do(func() {
		postgresInitErr = initPostgresTestEnv()
	})

	if postgresInitErr != nil {
		t.Fatalf("failed to init postgres test env: %v", postgresInitErr)
	}
	return postgresEnv
}

func setupPostgresTestDB(t *testing.T) *dbinfra.DB {
	t.Helper()
	return setupPostgresTestEnv(t).DB
}

func truncateTables(t *testing.T, db *dbinfra.DB, tables ...string) {
	t.Helper()
	if len(tables) == 0 {
		return
	}

	query := "TRUNCATE TABLE " + strings.Join(tables, ", ") + " RESTART IDENTITY CASCADE"
	if _, err := db.ExecContext(context.Background(), query); err != nil {
		t.Fatalf("truncate tables failed (%v): %v", tables, err)
	}
}
