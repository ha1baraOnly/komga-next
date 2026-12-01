package postgres

import (
	"context"
	"database/sql"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	db "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// ApiKeyRepositoryImpl API 密钥仓库实现
type ApiKeyRepositoryImpl struct {
	db *sqlx.DB
}

// NewApiKeyRepository 创建 API 密钥仓库实例
func NewApiKeyRepository(database *sqlx.DB) repository.ApiKeyRepository {
	return &ApiKeyRepositoryImpl{db: database}
}

func (r *ApiKeyRepositoryImpl) Create(ctx context.Context, apiKey *model.ApiKey) error {
	query := `INSERT INTO ` + db.TableApiKey + ` (` +
		db.ColID + `, ` + db.ColUserID + `, ` + db.ColApiKeyKey + `, ` +
		db.ColApiKeyComment + `, ` + db.ColCreatedAt + `, ` + db.ColApiKeyLastModifiedDate +
		`) VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := r.db.ExecContext(ctx, query,
		apiKey.ID, apiKey.UserID, apiKey.Key, apiKey.Comment,
		apiKey.CreatedAt, apiKey.LastModifiedDate)
	return err
}

func (r *ApiKeyRepositoryImpl) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM ` + db.TableApiKey + ` WHERE ` + db.ColID + ` = $1`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *ApiKeyRepositoryImpl) FindByID(ctx context.Context, id string) (*model.ApiKey, error) {
	var apiKey model.ApiKey
	query := `SELECT * FROM ` + db.TableApiKey + ` WHERE ` + db.ColID + ` = $1`
	err := r.db.GetContext(ctx, &apiKey, query, id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &apiKey, nil
}

func (r *ApiKeyRepositoryImpl) FindByUserID(ctx context.Context, userID string) ([]*model.ApiKey, error) {
	var apiKeys []*model.ApiKey
	query := `SELECT * FROM ` + db.TableApiKey + ` WHERE ` + db.ColUserID + ` = $1`
	err := r.db.SelectContext(ctx, &apiKeys, query, userID)
	return apiKeys, err
}

func (r *ApiKeyRepositoryImpl) FindByKey(ctx context.Context, key string) (*model.ApiKey, error) {
	var apiKey model.ApiKey
	query := `SELECT * FROM ` + db.TableApiKey + ` WHERE ` + db.ColApiKeyKey + ` = $1`
	err := r.db.GetContext(ctx, &apiKey, query, key)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &apiKey, nil
}
