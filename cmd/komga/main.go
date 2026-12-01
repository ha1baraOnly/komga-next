package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"strconv"

	"github.com/ha1baraOnly/komga-next/internal/app"
	"github.com/ha1baraOnly/komga-next/internal/config"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database/postgres"
)

// @title Komga Next API
// @version 1.0
// @description Komga Next API documentation.
// @license.name MIT
// @license.url https://opensource.org/licenses/MIT

// @BasePath /

// @securityDefinitions.basic BasicAuth

// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-Auth-Token

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "repair-thumbnails":
			if err := repairThumbnailsCmd(os.Args[2:]); err != nil {
				log.Printf("repair-thumbnails exited with error: %v", err)
				os.Exit(1)
			}
			return
		case "migrate-sqlite":
			if err := migrateSQLiteCmd(os.Args[2:]); err != nil {
				log.Printf("migrate-sqlite exited with error: %v", err)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(); err != nil {
		log.Printf("Server exited with error: %v", err)
		os.Exit(1)
	}
}

func run() error {
	// 加载配置
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// 连接数据库 (sqlx)
	sqlxDB, err := database.NewDB(cfg.Database.DSN(), database.PoolConfig{
		MaxIdleConns:    cfg.Database.MaxIdleConns,
		MaxOpenConns:    cfg.Database.MaxOpenConns,
		ConnMaxLifetime: cfg.Database.ConnMaxLifetime,
	})
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	var closeOnce sync.Once
	closeDatabase := func() {
		closeOnce.Do(func() {
			if err := sqlxDB.Close(); err != nil {
				log.Printf("Error closing sqlx database: %v", err)
			}
		})
	}
	closeOnReturn := true
	defer func() {
		if closeOnReturn {
			closeDatabase()
		}
	}()

	signalCtx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	// 执行 goose 迁移 (Schema Migration)
	if err := database.RunMigrationsContext(signalCtx, sqlxDB, nil); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	// 创建数据库索引
	if err := database.CreateIndexes(sqlxDB); err != nil {
		log.Printf("Warning: Failed to create some indexes: %v", err)
		// 索引创建失败不应阻止应用启动
	}

	// 解析生效端口：显式 SERVER_PORT 环境变量优先；否则使用数据库中的 serverPort 覆盖（若已落库）。
	// 对齐上游 SettingMultiSource(configuration > database) 的 effectiveValue 语义。
	if _, explicitlySet := os.LookupEnv("SERVER_PORT"); !explicitlySet {
		settingsRepo := postgres.NewServerSettingsRepository(sqlxDB.DB)
		if raw, err := settingsRepo.GetSettingByKey(signalCtx, "serverPort"); err == nil && raw != "" {
			if dbPort, convErr := strconv.Atoi(raw); convErr == nil && dbPort >= 1 && dbPort <= 65535 {
				cfg.Server.Port = dbPort
			}
		}
	}

	// 创建应用
	application := app.NewApp(cfg, sqlxDB)
	application.SetupRouter()

	log.Printf("Starting server on %s:%d", cfg.Server.Host, cfg.Server.Port)
	closeOnReturn = false
	return serveApplication(signalCtx, application, closeDatabase)
}

type managedApp interface {
	Run() error
	Started() <-chan struct{}
	Stop(context.Context) error
}

func serveApplication(signalCtx context.Context, application managedApp, closeDatabase func()) error {
	serveResult := make(chan error, 1)
	go func() {
		serveResult <- application.Run()
	}()
	select {
	case err := <-serveResult:
		stopErr := stopApplication(application)
		if stopErr == nil {
			closeDatabase()
		}
		return errors.Join(err, stopErr)
	case <-application.Started():
	}
	select {
	case err := <-serveResult:
		stopErr := stopApplication(application)
		if stopErr == nil {
			closeDatabase()
		}
		return errors.Join(err, stopErr)
	case <-signalCtx.Done():
	}
	log.Println("Shutting down server...")
	stopCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	stopErr := application.Stop(stopCtx)
	select {
	case serveErr := <-serveResult:
		if stopErr == nil {
			closeDatabase()
		}
		return errors.Join(stopErr, serveErr)
	case <-stopCtx.Done():
		return errors.Join(stopErr, stopCtx.Err())
	}
}

func stopApplication(application managedApp) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return application.Stop(ctx)
}
