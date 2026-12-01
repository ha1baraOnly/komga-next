package postgres

import (
	"context"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

type ThumbnailCollectionRepositoryImpl struct {
	db      *database.DB
	storage repository.ThumbnailStorage
}

var _ repository.ThumbnailCollectionOwnershipRepository = (*ThumbnailCollectionRepositoryImpl)(nil)

func NewThumbnailCollectionRepository(db *database.DB, storage repository.ThumbnailStorage) repository.ThumbnailCollectionRepository {
	return &ThumbnailCollectionRepositoryImpl{db: db, storage: storage}
}

func (r *ThumbnailCollectionRepositoryImpl) persistence() thumbnailPersistence {
	return thumbnailPersistence{db: r.db, storage: r.storage, kind: "collections", table: "thumbnail_collection", ownerTable: "collection", ownerColumn: "collection_id"}
}

func collectionThumbnailRecord(t *model.ThumbnailCollection) *thumbnailRecord {
	return &thumbnailRecord{
		ID: t.ID, OwnerID: t.CollectionID, Thumbnail: t.Thumbnail, URL: t.URL,
		Selected: t.Selected, Type: string(t.Type), MediaType: t.MediaType,
		FileSize: t.FileSize, Dimension: t.Dimension, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func collectionThumbnail(row *thumbnailRecord) *model.ThumbnailCollection {
	if row == nil {
		return nil
	}
	return &model.ThumbnailCollection{
		ID: row.ID, CollectionID: row.OwnerID, Thumbnail: row.Thumbnail, URL: row.URL,
		Selected: row.Selected, Type: model.ThumbnailCollectionType(row.Type), MediaType: row.MediaType,
		FileSize: row.FileSize, Dimension: row.Dimension, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func (r *ThumbnailCollectionRepositoryImpl) Create(ctx context.Context, thumbnail *model.ThumbnailCollection) error {
	if thumbnail == nil {
		return model.ErrThumbnailNotFound
	}
	row := collectionThumbnailRecord(thumbnail)
	err := r.persistence().create(ctx, row, false)
	*thumbnail = *collectionThumbnail(row)
	return err
}

func (r *ThumbnailCollectionRepositoryImpl) FindByID(ctx context.Context, id string) (*model.ThumbnailCollection, error) {
	p := r.persistence()
	row, err := p.find(ctx, r.db, "id = $1", id)
	return collectionThumbnail(row), err
}

func (r *ThumbnailCollectionRepositoryImpl) FindByIDAndCollectionID(ctx context.Context, ownerID, thumbnailID string) (*model.ThumbnailCollection, error) {
	row, err := r.persistence().findOwned(ctx, ownerID, thumbnailID)
	return collectionThumbnail(row), err
}

func (r *ThumbnailCollectionRepositoryImpl) FindByCollectionID(ctx context.Context, ownerID string) ([]*model.ThumbnailCollection, error) {
	rows, err := r.persistence().findAll(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	thumbnails := make([]*model.ThumbnailCollection, 0, len(rows))
	for _, row := range rows {
		thumbnails = append(thumbnails, collectionThumbnail(row))
	}
	return thumbnails, nil
}

func (r *ThumbnailCollectionRepositoryImpl) FindSelectedByCollectionID(ctx context.Context, ownerID string) (*model.ThumbnailCollection, error) {
	p := r.persistence()
	row, err := p.find(ctx, r.db, p.ownerColumn+" = $1 AND selected = true ORDER BY created_at, id LIMIT 1", ownerID)
	return collectionThumbnail(row), err
}

func (r *ThumbnailCollectionRepositoryImpl) SetSelected(ctx context.Context, ownerID, thumbnailID string) error {
	return r.persistence().setSelected(ctx, ownerID, thumbnailID)
}

func (r *ThumbnailCollectionRepositoryImpl) DeleteByIDAndCollectionID(ctx context.Context, ownerID, thumbnailID string) (*model.ThumbnailCollection, error) {
	row, err := r.persistence().deleteOwned(ctx, ownerID, thumbnailID, false, true)
	return collectionThumbnail(row), err
}

func (r *ThumbnailCollectionRepositoryImpl) DeleteSelectedByCollectionID(ctx context.Context, collectionID string) (*model.ThumbnailCollection, error) {
	row, err := r.persistence().deleteOwned(ctx, collectionID, "", true, true)
	return collectionThumbnail(row), err
}

func (r *ThumbnailCollectionRepositoryImpl) Delete(ctx context.Context, id string) error {
	thumbnail, err := r.FindByID(ctx, id)
	if err != nil || thumbnail == nil {
		return err
	}
	_, err = r.persistence().deleteOwned(ctx, thumbnail.CollectionID, id, false, false)
	return err
}

func (r *ThumbnailCollectionRepositoryImpl) DeleteByCollectionID(ctx context.Context, ownerID string) error {
	return r.persistence().deleteAll(ctx, ownerID)
}

func (r *ThumbnailCollectionRepositoryImpl) HasOtherURLReference(ctx context.Context, url, thumbnailID string) (bool, error) {
	return r.persistence().hasOtherURLReference(ctx, url, thumbnailID)
}
