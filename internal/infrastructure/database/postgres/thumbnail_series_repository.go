package postgres

import (
	"context"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

type ThumbnailSeriesRepositoryImpl struct {
	db      *database.DB
	storage repository.ThumbnailStorage
}

var _ repository.ThumbnailSeriesOwnershipRepository = (*ThumbnailSeriesRepositoryImpl)(nil)

func NewThumbnailSeriesRepository(db *database.DB, storage repository.ThumbnailStorage) repository.ThumbnailSeriesRepository {
	return &ThumbnailSeriesRepositoryImpl{db: db, storage: storage}
}

func (r *ThumbnailSeriesRepositoryImpl) persistence() thumbnailPersistence {
	return thumbnailPersistence{db: r.db, storage: r.storage, kind: "series", table: "thumbnail_series", ownerTable: "series", ownerColumn: "series_id"}
}

func seriesThumbnailRecord(t *model.ThumbnailSeries) *thumbnailRecord {
	return &thumbnailRecord{
		ID: t.ID, OwnerID: t.SeriesID, Thumbnail: t.Thumbnail, URL: t.URL,
		Selected: t.Selected, Type: string(t.Type), MediaType: t.MediaType,
		FileSize: t.FileSize, Dimension: t.Dimension, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func seriesThumbnail(row *thumbnailRecord) *model.ThumbnailSeries {
	if row == nil {
		return nil
	}
	return &model.ThumbnailSeries{
		ID: row.ID, SeriesID: row.OwnerID, Thumbnail: row.Thumbnail, URL: row.URL,
		Selected: row.Selected, Type: model.ThumbnailSeriesType(row.Type), MediaType: row.MediaType,
		FileSize: row.FileSize, Dimension: row.Dimension, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func (r *ThumbnailSeriesRepositoryImpl) Create(ctx context.Context, thumbnail *model.ThumbnailSeries) error {
	if thumbnail == nil {
		return model.ErrThumbnailNotFound
	}
	row := seriesThumbnailRecord(thumbnail)
	err := r.persistence().create(ctx, row, false)
	*thumbnail = *seriesThumbnail(row)
	return err
}

func (r *ThumbnailSeriesRepositoryImpl) FindByID(ctx context.Context, id string) (*model.ThumbnailSeries, error) {
	p := r.persistence()
	row, err := p.find(ctx, r.db, "id = $1", id)
	return seriesThumbnail(row), err
}

func (r *ThumbnailSeriesRepositoryImpl) FindByIDAndSeriesID(ctx context.Context, ownerID, thumbnailID string) (*model.ThumbnailSeries, error) {
	row, err := r.persistence().findOwned(ctx, ownerID, thumbnailID)
	return seriesThumbnail(row), err
}

func (r *ThumbnailSeriesRepositoryImpl) FindBySeriesID(ctx context.Context, ownerID string) ([]*model.ThumbnailSeries, error) {
	rows, err := r.persistence().findAll(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	thumbnails := make([]*model.ThumbnailSeries, 0, len(rows))
	for _, row := range rows {
		thumbnails = append(thumbnails, seriesThumbnail(row))
	}
	return thumbnails, nil
}

func (r *ThumbnailSeriesRepositoryImpl) FindSelectedBySeriesID(ctx context.Context, ownerID string) (*model.ThumbnailSeries, error) {
	p := r.persistence()
	row, err := p.find(ctx, r.db, p.ownerColumn+" = $1 AND selected = true ORDER BY created_at, id LIMIT 1", ownerID)
	return seriesThumbnail(row), err
}

func (r *ThumbnailSeriesRepositoryImpl) SetSelected(ctx context.Context, ownerID, thumbnailID string) error {
	return r.persistence().setSelected(ctx, ownerID, thumbnailID)
}

func (r *ThumbnailSeriesRepositoryImpl) DeleteByIDAndSeriesID(ctx context.Context, ownerID, thumbnailID string) (*model.ThumbnailSeries, error) {
	row, err := r.persistence().deleteOwned(ctx, ownerID, thumbnailID, false, true)
	return seriesThumbnail(row), err
}

func (r *ThumbnailSeriesRepositoryImpl) Delete(ctx context.Context, id string) error {
	thumbnail, err := r.FindByID(ctx, id)
	if err != nil || thumbnail == nil {
		return err
	}
	_, err = r.persistence().deleteOwned(ctx, thumbnail.SeriesID, id, false, false)
	return err
}

func (r *ThumbnailSeriesRepositoryImpl) DeleteBySeriesID(ctx context.Context, ownerID string) error {
	return r.persistence().deleteAll(ctx, ownerID)
}

func (r *ThumbnailSeriesRepositoryImpl) HasOtherURLReference(ctx context.Context, url, thumbnailID string) (bool, error) {
	return r.persistence().hasOtherURLReference(ctx, url, thumbnailID)
}

func (r *ThumbnailSeriesRepositoryImpl) DeleteSelectedBySeriesID(ctx context.Context, seriesID string) (*model.ThumbnailSeries, error) {
	row, err := r.persistence().deleteOwned(ctx, seriesID, "", true, true)
	return seriesThumbnail(row), err
}
