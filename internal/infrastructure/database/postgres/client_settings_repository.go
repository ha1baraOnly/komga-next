package postgres

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	db "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// clientSettingsRepository 客户端设置仓库实现
type clientSettingsRepository struct {
	database *sqlx.DB
}

// NewClientSettingsRepository 创建客户端设置仓库实例
func NewClientSettingsRepository(database *sqlx.DB) repository.ClientSettingsRepository {
	return &clientSettingsRepository{database: database}
}

// FindAllGlobal 获取所有全局设置
func (r *clientSettingsRepository) FindAllGlobal(ctx context.Context, onlyUnauthorized bool) (map[string]model.ClientSettingDto, error) {
	var settings []model.ClientSettingGlobal
	query := `SELECT * FROM ` + db.TableClientSettingsGlobal
	args := []interface{}{}

	if onlyUnauthorized {
		query += ` WHERE ` + db.ColClientSettingsAllowUnauthorized + ` = $1`
		args = append(args, true)
	}

	if err := r.database.SelectContext(ctx, &settings, query, args...); err != nil {
		return nil, err
	}

	result := make(map[string]model.ClientSettingDto)
	for _, s := range settings {
		allowUnauthorized := s.AllowUnauthorized
		result[s.Key] = model.ClientSettingDto{
			Value:             s.Value,
			AllowUnauthorized: &allowUnauthorized,
		}
	}

	return result, nil
}

// FindAllUser 获取用户的所有设置
func (r *clientSettingsRepository) FindAllUser(ctx context.Context, userID string) (map[string]model.ClientSettingDto, error) {
	var settings []model.ClientSettingUser
	query := `SELECT * FROM ` + db.TableClientSettingsUser + ` WHERE ` + db.ColUserID + ` = $1`

	if err := r.database.SelectContext(ctx, &settings, query, userID); err != nil {
		return nil, err
	}

	result := make(map[string]model.ClientSettingDto)
	for _, s := range settings {
		result[s.Key] = model.ClientSettingDto{
			Value:             s.Value,
			AllowUnauthorized: nil,
		}
	}

	return result, nil
}

// SaveGlobal 保存全局设置
func (r *clientSettingsRepository) SaveGlobal(ctx context.Context, key, value string, allowUnauthorized bool) error {
	deleteQuery := `DELETE FROM ` + db.TableClientSettingsGlobal + ` WHERE ` + db.ColClientSettingsKey + ` = $1`
	insertQuery := `INSERT INTO ` + db.TableClientSettingsGlobal + ` (` + db.ColClientSettingsKey + `, ` + db.ColClientSettingsValue + `, ` + db.ColClientSettingsAllowUnauthorized + `) VALUES ($1, $2, $3)`

	if _, err := r.database.ExecContext(ctx, deleteQuery, key); err != nil {
		return err
	}
	_, err := r.database.ExecContext(ctx, insertQuery, key, value, allowUnauthorized)
	return err
}

// SaveForUser 保存用户设置
func (r *clientSettingsRepository) SaveForUser(ctx context.Context, userID, key, value string) error {
	deleteQuery := `DELETE FROM ` + db.TableClientSettingsUser + ` WHERE ` + db.ColUserID + ` = $1 AND ` + db.ColClientSettingsKey + ` = $2`
	insertQuery := `INSERT INTO ` + db.TableClientSettingsUser + ` (` + db.ColUserID + `, ` + db.ColClientSettingsKey + `, ` + db.ColClientSettingsValue + `) VALUES ($1, $2, $3)`

	if _, err := r.database.ExecContext(ctx, deleteQuery, userID, key); err != nil {
		return err
	}
	_, err := r.database.ExecContext(ctx, insertQuery, userID, key, value)
	return err
}

// DeleteAll 删除所有设置（全局和用户）
func (r *clientSettingsRepository) DeleteAll(ctx context.Context) error {
	// 先删除用户设置
	query1 := `DELETE FROM ` + db.TableClientSettingsUser
	if _, err := r.database.ExecContext(ctx, query1); err != nil {
		return err
	}

	// 再删除全局设置
	query2 := `DELETE FROM ` + db.TableClientSettingsGlobal
	_, err := r.database.ExecContext(ctx, query2)
	return err
}

// DeleteGlobalByKeys 根据键列表删除全局设置
func (r *clientSettingsRepository) DeleteGlobalByKeys(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}

	query, args, err := sqlx.In(`DELETE FROM `+db.TableClientSettingsGlobal+` WHERE `+db.ColClientSettingsKey+` IN (?)`, keys)
	if err != nil {
		return err
	}
	query = r.database.Rebind(query)
	_, err = r.database.ExecContext(ctx, query, args...)
	return err
}

// DeleteByUserIDAndKeys 根据用户ID和键列表删除用户设置
func (r *clientSettingsRepository) DeleteByUserIDAndKeys(ctx context.Context, userID string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}

	query, args, err := sqlx.In(`DELETE FROM `+db.TableClientSettingsUser+` WHERE `+db.ColUserID+` = ? AND `+db.ColClientSettingsKey+` IN (?)`, userID, keys)
	if err != nil {
		return err
	}
	query = r.database.Rebind(query)
	_, err = r.database.ExecContext(ctx, query, args...)
	return err
}

// DeleteByUserID 删除用户的所有设置
func (r *clientSettingsRepository) DeleteByUserID(ctx context.Context, userID string) error {
	query := `DELETE FROM ` + db.TableClientSettingsUser + ` WHERE ` + db.ColUserID + ` = $1`
	_, err := r.database.ExecContext(ctx, query, userID)
	return err
}
