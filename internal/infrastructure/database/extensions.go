package database

import (
	"fmt"
)

// EnsureExtensions 确保所需的数据库扩展已安装
// 适用于外部数据库服务（非 docker-compose 启动的情况）
func EnsureExtensions(db *DB) error {
	extensions := []string{"uuid-ossp", "pg_trgm", "unaccent"}

	for _, ext := range extensions {
		// CREATE EXTENSION IF NOT EXISTS is safe to run multiple times
		if _, err := db.Exec(fmt.Sprintf(`CREATE EXTENSION IF NOT EXISTS "%s"`, ext)); err != nil {
			return fmt.Errorf("failed to create extension %s: %w", ext, err)
		}
	}

	return nil
}
