package database

import (
	"log/slog"
)

// IndexDefinition 索引定义
type IndexDefinition struct {
	Name      string
	Table     string
	Columns   string
	Condition string // WHERE 条件（用于部分索引）
	IndexType string // 索引类型（如 GIN）
}

// GetCoreIndexes 返回所有核心索引定义
func GetCoreIndexes() []IndexDefinition {
	return []IndexDefinition{
		// ===== 核心外键索引 =====
		{Name: "idx_book_series_id", Table: "book", Columns: "series_id"},
		{Name: "idx_book_library_id", Table: "book", Columns: "library_id"},
		{Name: "idx_series_library_id", Table: "series", Columns: "library_id"},

		// ===== 书籍元数据索引 =====
		{Name: "idx_book_metadata_book_id", Table: "book_metadata", Columns: "book_id"},

		// ===== 媒体索引 =====
		{Name: "idx_media_book_id", Table: "media", Columns: "book_id"},

		// ===== 阅读进度索引（热点查询优化） =====
		{Name: "idx_read_progress_book_id", Table: "read_progress", Columns: "book_id"},
		{Name: "idx_read_progress_user_id", Table: "read_progress", Columns: "user_id"},
		{Name: "idx_read_progress_composite", Table: "read_progress", Columns: "book_id, user_id"},

		// ===== 排序字段索引 =====
		{Name: "idx_book_created_at", Table: "book", Columns: "created_at"},
		{Name: "idx_book_updated_at", Table: "book", Columns: "updated_at"},
		{Name: "idx_series_created_at", Table: "series", Columns: "created_at"},
		{Name: "idx_series_updated_at", Table: "series", Columns: "updated_at"},

		// ===== 聚合表索引 =====
		{Name: "idx_bma_author_series_id", Table: "book_metadata_aggregation_author", Columns: "series_id"},
		{Name: "idx_bma_tag_series_id", Table: "book_metadata_aggregation_tag", Columns: "series_id"},

		// ===== 系列元数据索引 =====
		{Name: "idx_series_metadata_series_id", Table: "series_metadata", Columns: "series_id"},

		// ===== Readlist 关联索引 =====
		{Name: "idx_readlist_book_readlist_id", Table: "readlist_book", Columns: "read_list_id"},
		{Name: "idx_readlist_book_book_id", Table: "readlist_book", Columns: "book_id"},

		// ===== 缩略图索引 =====
		{Name: "idx_thumbnail_book_book_id", Table: "thumbnail_book", Columns: "book_id"},
		{Name: "idx_thumbnail_series_series_id", Table: "thumbnail_series", Columns: "series_id"},
		{Name: "idx_thumbnail_collection_collection_id", Table: "thumbnail_collection", Columns: "collection_id"},
		{Name: "idx_thumbnail_readlist_read_list_id", Table: "thumbnail_readlist", Columns: "read_list_id"},

		// ===== 同步点索引 =====
		{Name: "idx_sync_point_user_id", Table: "sync_point", Columns: "user_id"},
		{Name: "idx_sync_point_book_sync_point_id", Table: "sync_point_book", Columns: "sync_point_id"},
		{Name: "idx_sync_point_readlist_sync_point_id", Table: "sync_point_readlist", Columns: "sync_point_id"},

		// ===== 任务队列索引 =====
		{Name: "idx_task_status", Table: "task", Columns: "status"},
		{Name: "idx_task_type", Table: "task", Columns: "type"},
		{Name: "idx_task_claim_order", Table: "task", Columns: "status, priority DESC, created_at ASC"},
		{Name: "idx_task_type_status_unique_id", Table: "task", Columns: "type, status, unique_id"},

		// ===== API 密钥索引 =====
		{Name: "idx_api_key_user_id", Table: "user_api_key", Columns: "user_id"},
	}
}

// GetPartialIndexes 返回部分索引定义（带 WHERE 条件）
func GetPartialIndexes() []IndexDefinition {
	return []IndexDefinition{
		// 软删除查询优化
		{Name: "idx_book_deleted", Table: "book", Columns: "deleted_date", Condition: "deleted_date IS NOT NULL"},
		{Name: "idx_series_deleted", Table: "series", Columns: "deleted_date", Condition: "deleted_date IS NOT NULL"},
	}
}

// GetGINIndexes 返回持久搜索文档的 GIN 索引定义。
func GetGINIndexes() []IndexDefinition {
	return []IndexDefinition{
		{Name: "idx_book_search_document_gin", Table: "book_search_document", Columns: "document", IndexType: "GIN"},
		{Name: "idx_series_search_document_gin", Table: "series_search_document", Columns: "document", IndexType: "GIN"},
	}
}

// CreateIndexes 创建所有数据库索引
func CreateIndexes(db *DB) error {
	logger := slog.Default()
	var errors []error

	// 创建核心索引
	for _, idx := range GetCoreIndexes() {
		if err := createIndex(db, idx); err != nil {
			logger.Warn("failed to create index", "name", idx.Name, "error", err)
			errors = append(errors, err)
		}
	}

	// 创建部分索引
	for _, idx := range GetPartialIndexes() {
		if err := createPartialIndex(db, idx); err != nil {
			logger.Warn("failed to create partial index", "name", idx.Name, "error", err)
			errors = append(errors, err)
		}
	}

	// 创建 GIN 索引
	for _, idx := range GetGINIndexes() {
		if err := createGINIndex(db, idx); err != nil {
			logger.Warn("failed to create GIN index", "name", idx.Name, "error", err)
			errors = append(errors, err)
		}
	}

	if len(errors) > 0 {
		logger.Info("index creation completed with some errors", "total_errors", len(errors))
	} else {
		logger.Info("all indexes created successfully")
	}

	return nil // 索引创建失败不应阻止应用启动
}

// createIndex 创建普通 B-tree 索引
func createIndex(db *DB, idx IndexDefinition) error {
	sql := "CREATE INDEX IF NOT EXISTS " + idx.Name + " ON " + idx.Table + " (" + idx.Columns + ")"
	_, err := db.Exec(sql)
	return err
}

// createPartialIndex 创建部分索引
func createPartialIndex(db *DB, idx IndexDefinition) error {
	sql := "CREATE INDEX IF NOT EXISTS " + idx.Name + " ON " + idx.Table + " (" + idx.Columns + ") WHERE " + idx.Condition
	_, err := db.Exec(sql)
	return err
}

// createGINIndex 创建 GIN 索引
func createGINIndex(db *DB, idx IndexDefinition) error {
	sql := "CREATE INDEX IF NOT EXISTS " + idx.Name + " ON " + idx.Table + " USING GIN (" + idx.Columns + ")"
	_, err := db.Exec(sql)
	return err
}
