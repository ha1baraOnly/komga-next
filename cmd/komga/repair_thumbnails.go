package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"os/signal"
	"strings"
	"syscall"

	"github.com/ha1baraOnly/komga-next/internal/config"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database/postgres"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/image"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/storage"
)

// repairThumbnailsCmd re-encodes oversized generated book thumbnails in place.
// It runs once per deployment against either the live container layout (paths
// identical to the database URLs) or a network-mounted view of the same tree
// (database URL prefix remapped onto the mount). The scan is resumable: rows
// that finish no longer match the zero-dimension filter, so interrupting and
// rerunning continues where the last run stopped.
func repairThumbnailsCmd(args []string) error {
	flags := flag.NewFlagSet("repair-thumbnails", flag.ExitOnError)
	workers := flags.Int("workers", 8, "parallel decode/resize workers")
	batchSize := flags.Int("batch-size", 256, "rows scanned per database batch")
	maxEdge := flags.Int("max-edge", service.DefaultSettings.ThumbnailSize, "target maximum thumbnail edge in pixels")
	thumbnailsDir := flags.String("thumbnails-dir", "", "local path of the thumbnails tree (default: THUMBNAILS_DIR or DATA_DIR/thumbnails env resolution)")
	dbURLPrefix := flags.String("db-url-prefix", "", "absolute path prefix of thumbnail URLs as stored in the database (default: infer from a sample row)")
	dbName := flags.String("db-name", "", "database name override (multi-instance deployments share one .env otherwise)")
	dryRun := flags.Bool("dry-run", false, "scan and measure only; write nothing")
	if err := flags.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if name := strings.TrimSpace(*dbName); name != "" {
		cfg.Database.Name = name
	}
	localDir := strings.TrimSpace(*thumbnailsDir)
	if localDir == "" {
		localDir = cfg.Storage.ThumbnailsDir
	}
	if localDir == "" {
		return fmt.Errorf("thumbnails directory is empty; pass -thumbnails-dir or configure THUMBNAILS_DIR")
	}

	sqlxDB, err := database.NewDB(cfg.Database.DSN(), database.PoolConfig{
		MaxIdleConns:    cfg.Database.MaxIdleConns,
		MaxOpenConns:    cfg.Database.MaxOpenConns,
		ConnMaxLifetime: cfg.Database.ConnMaxLifetime,
	})
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer func() {
		if err := sqlxDB.Close(); err != nil {
			log.Printf("Error closing repair database connection: %v", err)
		}
	}()

	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	prefix := strings.TrimSpace(*dbURLPrefix)
	if prefix == "" {
		prefix, err = inferThumbnailDBURLPrefix(ctx, sqlxDB)
		if err != nil {
			return fmt.Errorf("infer thumbnail database URL prefix: %w", err)
		}
	}
	base := storage.NewFilesystemThumbnailStorage(localDir)
	mapped := storage.NewPrefixMappingThumbnailStorage(base, prefix, localDir)
	if prefix != "" && prefix != strings.TrimRight(localDir, "/") {
		log.Printf("mapping database thumbnail URLs %s/... onto local tree %s", prefix, localDir)
	} else {
		log.Printf("using deployment-local thumbnail tree %s", localDir)
	}

	repo, ok := postgres.NewThumbnailBookRepository(sqlxDB, mapped).(repository.ThumbnailBookGeneratedRepairRepository)
	if !ok {
		return fmt.Errorf("thumbnail book repository lacks generated repair capability")
	}
	repair := service.NewThumbnailGeneratedRepair(repo, mapped, image.NewImageService(), *maxEdge,
		service.WithRepairBatchSize(*batchSize),
		service.WithRepairWorkers(*workers),
		service.WithRepairDryRun(*dryRun),
	)
	if *dryRun {
		log.Printf("dry-run: measuring only, nothing will be written")
	}
	stats, err := repair.Run(ctx)
	log.Printf("thumbnail repair finished: scanned=%d resized=%d metadata-only=%d unloadable=%d undecodable=%d failed=%d bytes-before=%d bytes-after=%d",
		stats.Scanned, stats.Resized, stats.MetadataOnly, stats.SkippedUnloadable, stats.SkippedUndecodable, stats.Failed, stats.BytesBefore, stats.BytesAfter)
	if err != nil {
		return fmt.Errorf("run thumbnail repair (rerun resumes): %w", err)
	}
	if stats.Failed > 0 {
		return fmt.Errorf("thumbnail repair completed with %d failed rows; rerun resumes", stats.Failed)
	}
	return nil
}

// inferThumbnailDBURLPrefix derives the deployment absolute base of managed
// thumbnail URLs from a stored row, so the command works both inside the
// deployment and against a network mount without extra flags.
func inferThumbnailDBURLPrefix(ctx context.Context, db *database.DB) (string, error) {
	var url string
	err := db.GetContext(ctx, &url, "SELECT url FROM thumbnail_book WHERE url IS NOT NULL AND url <> '' AND url LIKE '%/books/%' ORDER BY id LIMIT 1")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	index := strings.Index(url, "/books/")
	if index <= 0 {
		return "", nil
	}
	return url[:index], nil
}
