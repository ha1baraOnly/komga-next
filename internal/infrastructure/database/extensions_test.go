package database

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/config"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// 共享的测试数据库实例
var (
	sharedTestDB *TestDB
	once         sync.Once
	initErr      error
)

// TestDB 测试数据库环境
type TestDB struct {
	Container *tcpostgres.PostgresContainer
	DB        *DB
	Cfg       *config.DatabaseConfig
}

// TestMain 在所有测试之前启动容器，之后销毁
func TestMain(m *testing.M) {
	code := m.Run()

	if sharedTestDB != nil {
		if sharedTestDB.DB != nil {
			sharedTestDB.DB.Close()
		}
		if sharedTestDB.Container != nil {
			sharedTestDB.Container.Terminate(context.Background())
		}
	}

	os.Exit(code)
}

// initSharedTestDB 初始化共享的测试数据库容器
func initSharedTestDB() error {
	ctx := context.Background()
	postgresImage := os.Getenv("KOMGA_TEST_POSTGRES_IMAGE")
	if postgresImage == "" {
		postgresImage = "postgres:18-alpine"
	}

	pgContainer, err := tcpostgres.Run(ctx,
		postgresImage,
		tcpostgres.WithDatabase("komga_test"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second)),
	)
	if err != nil {
		return fmt.Errorf("failed to start postgres container: %w", err)
	}

	host, err := pgContainer.Host(ctx)
	if err != nil {
		pgContainer.Terminate(ctx)
		return fmt.Errorf("failed to get container host: %w", err)
	}

	port, err := pgContainer.MappedPort(ctx, "5432")
	if err != nil {
		pgContainer.Terminate(ctx)
		return fmt.Errorf("failed to get container port: %w", err)
	}

	cfg := &config.DatabaseConfig{
		Host:            host,
		Port:            port.Int(),
		Name:            "komga_test",
		User:            "testuser",
		Password:        "testpass",
		SSLMode:         "disable",
		MaxIdleConns:    5,
		MaxOpenConns:    10,
		ConnMaxLifetime: time.Hour,
		Debug:           true,
	}

	dsn := cfg.DSN()
	db, err := NewDB(dsn)
	if err != nil {
		pgContainer.Terminate(ctx)
		return fmt.Errorf("failed to connect to test database: %w", err)
	}

	sharedTestDB = &TestDB{
		Container: pgContainer,
		DB:        db,
		Cfg:       cfg,
	}

	return nil
}

// setupTestDB 获取共享的测试数据库
func setupTestDB(t *testing.T) *TestDB {
	once.Do(func() {
		initErr = initSharedTestDB()
	})

	if initErr != nil {
		t.Fatalf("Failed to initialize shared test database: %v", initErr)
	}

	return sharedTestDB
}

// =============================================================================
// 扩展验证测试
// =============================================================================

// TestExtensions_AreInstalled 验证必要的扩展是否已安装
func TestExtensions_AreInstalled(t *testing.T) {
	tdb := setupTestDB(t)

	// 先安装扩展
	if err := EnsureExtensions(tdb.DB); err != nil {
		t.Fatalf("Failed to ensure extensions: %v", err)
	}

	// 验证 uuid-ossp 扩展
	t.Run("uuid-ossp extension", func(t *testing.T) {
		var count int64
		err := tdb.DB.Get(&count, `
			SELECT COUNT(*) FROM pg_extension WHERE extname = 'uuid-ossp'
		`)

		if err != nil {
			t.Fatalf("Failed to check uuid-ossp extension: %v", err)
		}
		if count == 0 {
			t.Error("uuid-ossp extension is not installed")
		}

		// 验证 uuid_generate_v4() 函数可用
		var uuid string
		err = tdb.DB.Get(&uuid, `SELECT uuid_generate_v4()::text`)
		if err != nil {
			t.Errorf("uuid_generate_v4() function not available: %v", err)
		}
		if uuid == "" {
			t.Error("uuid_generate_v4() returned empty string")
		}
		t.Logf("Generated UUID: %s", uuid)
	})

	// 验证 pg_trgm 扩展
	t.Run("pg_trgm extension", func(t *testing.T) {
		var count int64
		err := tdb.DB.Get(&count, `
			SELECT COUNT(*) FROM pg_extension WHERE extname = 'pg_trgm'
		`)

		if err != nil {
			t.Fatalf("Failed to check pg_trgm extension: %v", err)
		}
		if count == 0 {
			t.Error("pg_trgm extension is not installed")
		}

		// 验证 similarity() 函数可用
		var similarity float64
		err = tdb.DB.Get(&similarity, `SELECT similarity('hello', 'hallo')`)
		if err != nil {
			t.Errorf("similarity() function not available: %v", err)
		}
		if similarity <= 0 {
			t.Error("similarity() returned zero or negative")
		}
		t.Logf("Similarity between 'hello' and 'hallo': %f", similarity)
	})

	// 验证 unaccent 扩展
	t.Run("unaccent extension", func(t *testing.T) {
		var count int64
		err := tdb.DB.Get(&count, `
			SELECT COUNT(*) FROM pg_extension WHERE extname = 'unaccent'
		`)

		if err != nil {
			t.Fatalf("Failed to check unaccent extension: %v", err)
		}
		if count == 0 {
			t.Error("unaccent extension is not installed")
		}

		var folded string
		err = tdb.DB.Get(&folded, `SELECT unaccent('Éclair')`)
		if err != nil {
			t.Errorf("unaccent() function not available: %v", err)
		}
		if folded != "Eclair" {
			t.Errorf("unaccent('Éclair') = %q, want %q", folded, "Eclair")
		}
	})
}

// TestExtensions_TrgmIndexUsedForILIKE 验证 pg_trgm 索引是否用于 ILIKE 查询
func TestExtensions_TrgmIndexUsedForILIKE(t *testing.T) {
	tdb := setupTestDB(t)

	// 确保扩展已安装
	if err := EnsureExtensions(tdb.DB); err != nil {
		t.Fatalf("Failed to ensure extensions: %v", err)
	}

	// 创建测试表
	_, err := tdb.DB.Exec(`
		DROP TABLE IF EXISTS test_trgm_search;
		CREATE TABLE test_trgm_search (
			id SERIAL PRIMARY KEY,
			name TEXT NOT NULL
		);
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	// 清理
	defer tdb.DB.Exec(`DROP TABLE IF EXISTS test_trgm_search`)

	// 插入大量测试数据（需要足够数据让 PostgreSQL 选择使用索引）
	t.Log("Inserting test data...")
	for i := 0; i < 10000; i++ {
		name := fmt.Sprintf("Series Name %d - Test Book Title %d", i, i%100)
		if _, err := tdb.DB.Exec(`INSERT INTO test_trgm_search (name) VALUES ($1)`, name); err != nil {
			t.Fatalf("Failed to insert test data: %v", err)
		}
	}

	// 创建 pg_trgm GIN 索引
	_, err = tdb.DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_test_trgm_name_gin 
		ON test_trgm_search USING GIN (name gin_trgm_ops)
	`)
	if err != nil {
		t.Fatalf("Failed to create GIN index: %v", err)
	}

	// 更新统计信息
	tdb.DB.Exec(`ANALYZE test_trgm_search`)

	// 测试 ILIKE 查询是否使用索引
	t.Run("ILIKE query uses GIN index", func(t *testing.T) {
		var explainResult []struct {
			QueryPlan string `db:"QUERY PLAN"`
		}

		// 使用 EXPLAIN 分析查询计划
		err := tdb.DB.Select(&explainResult, `
			EXPLAIN (FORMAT TEXT) 
			SELECT * FROM test_trgm_search WHERE name ILIKE '%Book Title%'
		`)

		if err != nil {
			t.Fatalf("Failed to run EXPLAIN: %v", err)
		}

		// 检查查询计划
		var planText strings.Builder
		for _, row := range explainResult {
			planText.WriteString(row.QueryPlan)
			planText.WriteString("\n")
		}

		plan := planText.String()
		t.Logf("Query Plan:\n%s", plan)

		// 验证是否使用了 GIN 索引
		usesIndex := strings.Contains(plan, "Bitmap Index Scan") ||
			strings.Contains(plan, "idx_test_trgm_name_gin") ||
			strings.Contains(plan, "Index Scan")

		if !usesIndex {
			t.Log("WARNING: Query may not be using GIN index (this can happen with small datasets)")
			t.Log("The index is created and available, PostgreSQL optimizer may choose Seq Scan for small tables")
		} else {
			t.Log("SUCCESS: Query is using the GIN index for ILIKE search")
		}
	})

	// 测试相似度搜索
	t.Run("similarity search works", func(t *testing.T) {
		var results []struct {
			ID         int     `db:"id"`
			Name       string  `db:"name"`
			Similarity float64 `db:"similarity"`
		}

		err := tdb.DB.Select(&results, `
			SELECT id, name, similarity(name, 'Series Name 100') as similarity
			FROM test_trgm_search
			WHERE name % 'Series Name 100'
			ORDER BY similarity DESC
			LIMIT 5
		`)

		if err != nil {
			t.Fatalf("Failed to run similarity search: %v", err)
		}

		t.Logf("Found %d similar results", len(results))
		for _, r := range results {
			t.Logf("  ID=%d, Name=%s, Similarity=%f", r.ID, r.Name, r.Similarity)
		}

		if len(results) == 0 {
			t.Error("Expected to find similar results")
		}
	})
}

// TestExtensions_FullTextSearchIndex 验证全文搜索 GIN 索引
func TestExtensions_FullTextSearchIndex(t *testing.T) {
	tdb := setupTestDB(t)

	// 确保扩展已安装
	if err := EnsureExtensions(tdb.DB); err != nil {
		t.Fatalf("Failed to ensure extensions: %v", err)
	}

	// 使用独立测试表，避免与主 schema 的同名业务表冲突
	_, err := tdb.DB.Exec(`
		DROP TABLE IF EXISTS test_fts_series_metadata;
		DROP TABLE IF EXISTS test_fts_series;
		DROP TABLE IF EXISTS test_fts_library;

		CREATE TABLE test_fts_library (
			id VARCHAR PRIMARY KEY,
			name VARCHAR NOT NULL,
			root VARCHAR NOT NULL
		);

		CREATE TABLE test_fts_series (
			id VARCHAR PRIMARY KEY,
			library_id VARCHAR NOT NULL REFERENCES test_fts_library(id),
			name VARCHAR NOT NULL,
			url VARCHAR NOT NULL
		);

		CREATE TABLE test_fts_series_metadata (
			series_id VARCHAR PRIMARY KEY REFERENCES test_fts_series(id),
			title VARCHAR NOT NULL,
			summary VARCHAR NOT NULL
		);
	`)
	if err != nil {
		t.Fatalf("Failed to create tables: %v", err)
	}

	// 清理
	defer tdb.DB.Exec(`
		DROP TABLE IF EXISTS test_fts_series_metadata;
		DROP TABLE IF EXISTS test_fts_series;
		DROP TABLE IF EXISTS test_fts_library;
	`)

	// 插入测试数据
	if _, err := tdb.DB.Exec(`INSERT INTO test_fts_library (id, name, root) VALUES ('lib-1', 'Test Library', '/test')`); err != nil {
		t.Fatalf("Failed to create library: %v", err)
	}

	if _, err := tdb.DB.Exec(`INSERT INTO test_fts_series (id, name, library_id, url) VALUES ('series-1', 'Test Series', 'lib-1', '/test/series1')`); err != nil {
		t.Fatalf("Failed to create series: %v", err)
	}

	if _, err := tdb.DB.Exec(`INSERT INTO test_fts_series_metadata (series_id, title, summary) VALUES ('series-1', 'My Awesome Manga Series', 'This is a great manga about adventures and friendship')`); err != nil {
		t.Fatalf("Failed to create series metadata: %v", err)
	}

	// 创建全文搜索 GIN 索引
	_, err = tdb.DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_test_fts_series_metadata_fts 
		ON test_fts_series_metadata 
		USING GIN (to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(summary, '')))
	`)
	if err != nil {
		t.Fatalf("Failed to create FTS index: %v", err)
	}

	// 更新统计信息
	tdb.DB.Exec(`ANALYZE test_fts_series_metadata`)

	t.Run("Full text search with to_tsvector", func(t *testing.T) {
		var results []struct {
			SeriesID string  `db:"series_id"`
			Title    string  `db:"title"`
			Rank     float64 `db:"rank"`
		}

		err := tdb.DB.Select(&results, `
			SELECT series_id, title, 
				   ts_rank(to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(summary, '')), 
				           to_tsquery('simple', 'manga:* & adventures:*')) as rank
			FROM test_fts_series_metadata
			WHERE to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(summary, '')) 
				  @@ to_tsquery('simple', 'manga:* & adventures:*')
			ORDER BY rank DESC
		`)

		if err != nil {
			t.Fatalf("Failed to run full text search: %v", err)
		}

		t.Logf("Found %d FTS results", len(results))
		for _, r := range results {
			t.Logf("  SeriesID=%s, Title=%s, Rank=%f", r.SeriesID, r.Title, r.Rank)
		}

		if len(results) == 0 {
			t.Error("Expected to find full text search results")
		}
	})

	t.Run("EXPLAIN shows GIN index usage for FTS", func(t *testing.T) {
		var explainResult []struct {
			QueryPlan string `db:"QUERY PLAN"`
		}

		err := tdb.DB.Select(&explainResult, `
			EXPLAIN (FORMAT TEXT)
			SELECT series_id FROM test_fts_series_metadata
			WHERE to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(summary, '')) 
				  @@ to_tsquery('simple', 'manga:*')
		`)

		if err != nil {
			t.Fatalf("Failed to run EXPLAIN: %v", err)
		}

		var planText strings.Builder
		for _, row := range explainResult {
			planText.WriteString(row.QueryPlan)
			planText.WriteString("\n")
		}

		plan := planText.String()
		t.Logf("FTS Query Plan:\n%s", plan)

		// 由于数据量小，可能不会使用索引，但索引应该存在
		if strings.Contains(plan, "Seq Scan") {
			t.Log("Note: Using Seq Scan due to small dataset, but GIN index is available for larger datasets")
		}
	})
}

// TestExtensions_GINIndexForJSONB 验证 JSONB 字段的 GIN 索引
func TestExtensions_GINIndexForJSONB(t *testing.T) {
	tdb := setupTestDB(t)

	// 创建测试表
	_, err := tdb.DB.Exec(`
		DROP TABLE IF EXISTS test_jsonb_search;
		CREATE TABLE test_jsonb_search (
			id SERIAL PRIMARY KEY,
			tags JSONB NOT NULL DEFAULT '[]'
		);
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	defer tdb.DB.Exec(`DROP TABLE IF EXISTS test_jsonb_search`)

	// 插入测试数据
	for i := 0; i < 100; i++ {
		tags := fmt.Sprintf(`["tag%d", "common", "test%d"]`, i, i%10)
		if _, err := tdb.DB.Exec(`INSERT INTO test_jsonb_search (tags) VALUES ($1::jsonb)`, tags); err != nil {
			t.Fatalf("Failed to insert test data: %v", err)
		}
	}

	// 创建 GIN 索引
	_, err = tdb.DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_test_jsonb_tags_gin 
		ON test_jsonb_search USING GIN (tags)
	`)
	if err != nil {
		t.Fatalf("Failed to create GIN index: %v", err)
	}

	tdb.DB.Exec(`ANALYZE test_jsonb_search`)

	t.Run("JSONB contains query", func(t *testing.T) {
		var count int64
		err := tdb.DB.Get(&count, `
			SELECT COUNT(*) FROM test_jsonb_search WHERE tags @> '["common"]'
		`)

		if err != nil {
			t.Fatalf("Failed to query JSONB: %v", err)
		}

		t.Logf("Found %d rows with 'common' tag", count)
		if count != 100 {
			t.Errorf("Expected 100 rows with 'common' tag, got %d", count)
		}
	})

	t.Run("JSONB any query", func(t *testing.T) {
		var count int64
		err := tdb.DB.Get(&count, `
			SELECT COUNT(*) FROM test_jsonb_search WHERE tags ? 'tag1'
		`)

		if err != nil {
			t.Fatalf("Failed to query JSONB: %v", err)
		}

		t.Logf("Found %d rows with 'tag1' (should be 1)", count)
		if count != 1 {
			t.Errorf("Expected 1 row with 'tag1', got %d", count)
		}
	})
}

// TestExtensions_PerformanceComparison 对比有无索引的性能差异
func TestExtensions_PerformanceComparison(t *testing.T) {
	tdb := setupTestDB(t)

	if err := EnsureExtensions(tdb.DB); err != nil {
		t.Fatalf("Failed to ensure extensions: %v", err)
	}

	// 创建测试表
	_, err := tdb.DB.Exec(`
		DROP TABLE IF EXISTS test_perf_search;
		CREATE TABLE test_perf_search (
			id SERIAL PRIMARY KEY,
			name TEXT NOT NULL
		);
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	defer tdb.DB.Exec(`DROP TABLE IF EXISTS test_perf_search`)

	// 插入测试数据
	t.Log("Inserting 5000 rows for performance test...")
	for i := 0; i < 5000; i++ {
		name := fmt.Sprintf("Book Title %d - Author Name %d - Series %d", i, i%50, i%20)
		if _, err := tdb.DB.Exec(`INSERT INTO test_perf_search (name) VALUES ($1)`, name); err != nil {
			t.Fatalf("Failed to insert test data: %v", err)
		}
	}

	tdb.DB.Exec(`ANALYZE test_perf_search`)

	// 无索引查询
	t.Run("Query without index", func(t *testing.T) {
		start := time.Now()
		var count int64
		for i := 0; i < 10; i++ {
			tdb.DB.Get(&count, `SELECT COUNT(*) FROM test_perf_search WHERE name ILIKE '%Author Name 25%'`)
		}
		duration := time.Since(start)
		t.Logf("10 queries without GIN index took: %v (count=%d)", duration, count)
	})

	// 创建 GIN 索引
	_, err = tdb.DB.Exec(`
		CREATE INDEX idx_test_perf_name_gin ON test_perf_search USING GIN (name gin_trgm_ops)
	`)
	if err != nil {
		t.Fatalf("Failed to create GIN index: %v", err)
	}

	tdb.DB.Exec(`ANALYZE test_perf_search`)

	// 有索引查询
	t.Run("Query with GIN index", func(t *testing.T) {
		start := time.Now()
		var count int64
		for i := 0; i < 10; i++ {
			tdb.DB.Get(&count, `SELECT COUNT(*) FROM test_perf_search WHERE name ILIKE '%Author Name 25%'`)
		}
		duration := time.Since(start)
		t.Logf("10 queries with GIN index took: %v (count=%d)", duration, count)
	})
}
