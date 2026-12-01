package postgres

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// SyncPointRepositoryImpl 同步点仓库 SQLX 实现
type SyncPointRepositoryImpl struct {
	db *database.DB
}

// NewSyncPointRepository 创建同步点仓库实例
func NewSyncPointRepository(db *database.DB) repository.SyncPointRepository {
	return &SyncPointRepositoryImpl{db: db}
}

func (r *SyncPointRepositoryImpl) Create(ctx context.Context, syncPoint *model.SyncPoint) error {
	query := `
		INSERT INTO sync_point (id, user_id, api_key_id, created_date)
		VALUES ($1, $2, $3, $4)
	`
	_, err := r.db.ExecContext(ctx, query,
		syncPoint.ID, syncPoint.UserID, syncPoint.ApiKeyID, syncPoint.CreatedDate,
	)
	return err
}

func (r *SyncPointRepositoryImpl) FindByID(ctx context.Context, id string) (*model.SyncPoint, error) {
	query := `
		SELECT id, user_id, api_key_id, created_date
		FROM sync_point WHERE id = $1
	`
	var syncPoint model.SyncPoint
	err := r.db.GetContext(ctx, &syncPoint, query, id)
	if err != nil {
		return nil, nil
	}
	return &syncPoint, nil
}

func (r *SyncPointRepositoryImpl) FindByUserID(ctx context.Context, userID string) ([]*model.SyncPoint, error) {
	query := `
		SELECT id, user_id, api_key_id, created_date
		FROM sync_point WHERE user_id = $1
	`
	var syncPoints []*model.SyncPoint
	err := r.db.SelectContext(ctx, &syncPoints, query, userID)
	return syncPoints, err
}

func (r *SyncPointRepositoryImpl) FindLatestByUserID(ctx context.Context, userID string) (*model.SyncPoint, error) {
	query := `
		SELECT id, user_id, api_key_id, created_date
		FROM sync_point
		WHERE user_id = $1
		ORDER BY created_date DESC
		LIMIT 1
	`
	var syncPoint model.SyncPoint
	err := r.db.GetContext(ctx, &syncPoint, query, userID)
	if err != nil {
		return nil, nil
	}
	return &syncPoint, nil
}

func (r *SyncPointRepositoryImpl) DeleteByUserID(ctx context.Context, userID string) error {
	query := `DELETE FROM sync_point WHERE user_id = $1`
	_, err := r.db.ExecContext(ctx, query, userID)
	return err
}

func (r *SyncPointRepositoryImpl) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM sync_point WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}
