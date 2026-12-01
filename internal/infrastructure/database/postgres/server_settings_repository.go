package postgres

import (
	"context"
	"database/sql"
	"sort"
	"strconv"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	db "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// ServerSettingsRepository PostgreSQL 服务器设置仓库实现
type ServerSettingsRepository struct {
	database *sqlx.DB
}

// NewServerSettingsRepository 创建服务器设置仓库
func NewServerSettingsRepository(database *sqlx.DB) *ServerSettingsRepository {
	return &ServerSettingsRepository{database: database}
}

// 确保实现接口
var _ repository.ServerSettingsRepository = (*ServerSettingsRepository)(nil)

// GetSettingByKey 根据键获取设置值
func (r *ServerSettingsRepository) GetSettingByKey(ctx context.Context, key string) (string, error) {
	var setting model.ServerSetting
	query := `SELECT * FROM ` + db.TableServerSettings + ` WHERE ` + db.ColServerSettingsKey + ` = $1`
	err := r.database.GetContext(ctx, &setting, query, key)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return setting.Value, nil
}

// GetSettingByKeyOrDefault 根据键获取设置值，如果不存在返回默认值
func (r *ServerSettingsRepository) GetSettingByKeyOrDefault(ctx context.Context, key string, defaultValue string) (string, error) {
	value, err := r.GetSettingByKey(ctx, key)
	if err != nil {
		return defaultValue, err
	}
	if value == "" {
		return defaultValue, nil
	}
	return value, nil
}

// GetBoolSetting 获取布尔类型设置
func (r *ServerSettingsRepository) GetBoolSetting(ctx context.Context, key string, defaultValue bool) (bool, error) {
	value, err := r.GetSettingByKey(ctx, key)
	if err != nil {
		return defaultValue, err
	}
	if value == "" {
		return defaultValue, nil
	}
	return value == "true", nil
}

// GetIntSetting 获取整数类型设置
func (r *ServerSettingsRepository) GetIntSetting(ctx context.Context, key string, defaultValue int) (int, error) {
	value, err := r.GetSettingByKey(ctx, key)
	if err != nil {
		return defaultValue, err
	}
	if value == "" {
		return defaultValue, nil
	}
	intValue, err := strconv.Atoi(value)
	if err != nil {
		return defaultValue, nil
	}
	return intValue, nil
}

// SaveSetting 保存设置
func (r *ServerSettingsRepository) SaveSetting(ctx context.Context, key, value string) error {
	query := `INSERT INTO ` + db.TableServerSettings + ` (` +
		db.ColServerSettingsKey + `, ` + db.ColServerSettingsValue +
		`) VALUES ($1, $2) ON CONFLICT (` + db.ColServerSettingsKey +
		`) DO UPDATE SET ` + db.ColServerSettingsValue + ` = EXCLUDED.` + db.ColServerSettingsValue
	_, err := r.database.ExecContext(ctx, query, key, value)
	return err
}

// SaveSettings 在单个事务中写入一组服务器设置，避免 PATCH 部分提交。
func (r *ServerSettingsRepository) SaveSettings(ctx context.Context, values map[string]string) error {
	tx, err := r.database.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	query := "INSERT INTO " + db.TableServerSettings + " (" + db.ColServerSettingsKey + ", " + db.ColServerSettingsValue + ") VALUES ($1, $2) ON CONFLICT (" + db.ColServerSettingsKey + ") DO UPDATE SET " + db.ColServerSettingsValue + " = EXCLUDED." + db.ColServerSettingsValue
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, err := tx.ExecContext(ctx, query, key, values[key]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveBoolSetting 保存布尔类型设置
func (r *ServerSettingsRepository) SaveBoolSetting(ctx context.Context, key string, value bool) error {
	return r.SaveSetting(ctx, key, strconv.FormatBool(value))
}

// SaveIntSetting 保存整数类型设置
func (r *ServerSettingsRepository) SaveIntSetting(ctx context.Context, key string, value int) error {
	return r.SaveSetting(ctx, key, strconv.Itoa(value))
}

// DeleteSetting 删除设置
func (r *ServerSettingsRepository) DeleteSetting(ctx context.Context, key string) error {
	query := `DELETE FROM ` + db.TableServerSettings + ` WHERE ` + db.ColServerSettingsKey + ` = $1`
	_, err := r.database.ExecContext(ctx, query, key)
	return err
}

// DeleteAll 删除所有设置
func (r *ServerSettingsRepository) DeleteAll(ctx context.Context) error {
	query := `DELETE FROM ` + db.TableServerSettings
	_, err := r.database.ExecContext(ctx, query)
	return err
}

// GetAll 获取所有设置
func (r *ServerSettingsRepository) GetAll(ctx context.Context) (map[string]string, error) {
	var settings []model.ServerSetting
	query := `SELECT * FROM ` + db.TableServerSettings
	if err := r.database.SelectContext(ctx, &settings, query); err != nil {
		return nil, err
	}

	result := make(map[string]string)
	for _, s := range settings {
		result[s.Key] = s.Value
	}
	return result, nil
}
