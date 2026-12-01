package postgres

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// HistoricalEventRepositoryImpl 历史事件仓库 SQLX 实现
type HistoricalEventRepositoryImpl struct {
	db *database.DB
}

// NewHistoricalEventRepository 创建历史事件仓库实例
func NewHistoricalEventRepository(db *database.DB) repository.HistoricalEventRepository {
	return &HistoricalEventRepositoryImpl{db: db}
}

func (r *HistoricalEventRepositoryImpl) Create(ctx context.Context, event *model.HistoricalEvent) error {
	query := `
		INSERT INTO historical_event (type, book_id, series_id, timestamp)
		VALUES ($1, $2, $3, $4)
	`
	_, err := r.db.ExecContext(ctx, query,
		event.Type, event.BookID, event.SeriesID, event.Timestamp,
	)
	return err
}

func (r *HistoricalEventRepositoryImpl) FindByBookID(ctx context.Context, bookID string) ([]*model.HistoricalEvent, error) {
	query := `
		SELECT type, book_id, series_id, timestamp
		FROM historical_event
		WHERE book_id = $1
		ORDER BY timestamp DESC
	`
	var events []*model.HistoricalEvent
	err := r.db.SelectContext(ctx, &events, query, bookID)
	return events, err
}

func (r *HistoricalEventRepositoryImpl) FindBySeriesID(ctx context.Context, seriesID string) ([]*model.HistoricalEvent, error) {
	query := `
		SELECT type, book_id, series_id, timestamp
		FROM historical_event
		WHERE series_id = $1
		ORDER BY timestamp DESC
	`
	var events []*model.HistoricalEvent
	err := r.db.SelectContext(ctx, &events, query, seriesID)
	return events, err
}

func (r *HistoricalEventRepositoryImpl) FindRecent(ctx context.Context, limit int) ([]*model.HistoricalEvent, error) {
	query := `
		SELECT type, book_id, series_id, timestamp
		FROM historical_event
		ORDER BY timestamp DESC
		LIMIT $1
	`
	var events []*model.HistoricalEvent
	err := r.db.SelectContext(ctx, &events, query, limit)
	return events, err
}
