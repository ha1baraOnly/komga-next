package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// AuthenticationActivityRepositoryImpl 认证活动仓库 SQLX 实现
type AuthenticationActivityRepositoryImpl struct {
	db *database.DB
}

// NewAuthenticationActivityRepository 创建认证活动仓库实例
func NewAuthenticationActivityRepository(db *database.DB) repository.AuthenticationActivityRepository {
	return &AuthenticationActivityRepositoryImpl{db: db}
}

func (r *AuthenticationActivityRepositoryImpl) Create(ctx context.Context, activity *model.AuthenticationActivity) error {
	if activity.ID == "" {
		activity.ID = uuid.New().String()
	}
	if activity.DateTime.IsZero() {
		activity.DateTime = time.Now()
	}
	query := `
		INSERT INTO authentication_activity (id, user_id, email, api_key_id, api_key_comment, ip, user_agent, success, source, error, date_time)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`
	_, err := r.db.ExecContext(ctx, query,
		activity.ID, activity.UserID, activity.Email, activity.ApiKeyID, activity.ApiKeyComment,
		activity.IP, activity.UserAgent, activity.Success, activity.Source, activity.Error, activity.DateTime,
	)
	return err
}

func (r *AuthenticationActivityRepositoryImpl) FindByUserID(ctx context.Context, userID string, page, size int) ([]*model.AuthenticationActivity, int64, error) {
	// Count
	countQuery := `SELECT COUNT(*) FROM authentication_activity WHERE user_id = $1`
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, userID); err != nil {
		return nil, 0, err
	}

	// Find
	query := `
		SELECT id, user_id, email, api_key_id, api_key_comment, ip, user_agent, success, source, error, date_time
		FROM authentication_activity
		WHERE user_id = $1
		ORDER BY date_time DESC
		LIMIT $2 OFFSET $3
	`
	var activities []*model.AuthenticationActivity
	err := r.db.SelectContext(ctx, &activities, query, userID, size, page*size)
	return activities, total, err
}

func (r *AuthenticationActivityRepositoryImpl) FindRecent(ctx context.Context, limit int) ([]*model.AuthenticationActivity, error) {
	query := `
		SELECT id, user_id, email, api_key_id, api_key_comment, ip, user_agent, success, source, error, date_time
		FROM authentication_activity
		ORDER BY date_time DESC
		LIMIT $1
	`
	var activities []*model.AuthenticationActivity
	err := r.db.SelectContext(ctx, &activities, query, limit)
	return activities, err
}

func (r *AuthenticationActivityRepositoryImpl) FindLatestByUserID(ctx context.Context, userID string) (*model.AuthenticationActivity, error) {
	query := `
		SELECT id, user_id, email, api_key_id, api_key_comment, ip, user_agent, success, source, error, date_time
		FROM authentication_activity
		WHERE user_id = $1
		ORDER BY date_time DESC
		LIMIT 1
	`
	var activity model.AuthenticationActivity
	err := r.db.GetContext(ctx, &activity, query, userID)
	if err != nil {
		return nil, nil
	}
	return &activity, nil
}

func (r *AuthenticationActivityRepositoryImpl) FindAll(ctx context.Context, page, size int) ([]*model.AuthenticationActivity, int64, error) {
	// Count
	countQuery := `SELECT COUNT(*) FROM authentication_activity`
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery); err != nil {
		return nil, 0, err
	}

	// Find
	query := `
		SELECT id, user_id, email, api_key_id, api_key_comment, ip, user_agent, success, source, error, date_time
		FROM authentication_activity
		ORDER BY date_time DESC
		LIMIT $1 OFFSET $2
	`
	var activities []*model.AuthenticationActivity
	err := r.db.SelectContext(ctx, &activities, query, size, page*size)
	return activities, total, err
}

func (r *AuthenticationActivityRepositoryImpl) DeleteOlderThan(ctx context.Context, days int) (int64, error) {
	query := fmt.Sprintf(`DELETE FROM authentication_activity WHERE date_time < NOW() - INTERVAL '%d days'`, days)
	result, err := r.db.ExecContext(ctx, query)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
