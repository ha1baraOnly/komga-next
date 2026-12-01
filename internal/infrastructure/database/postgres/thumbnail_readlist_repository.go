package postgres

import (
	"context"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

type ThumbnailReadListRepositoryImpl struct {
	db      *database.DB
	storage repository.ThumbnailStorage
}

var _ repository.ThumbnailReadListOwnershipRepository = (*ThumbnailReadListRepositoryImpl)(nil)

func NewThumbnailReadListRepository(db *database.DB, storage repository.ThumbnailStorage) repository.ThumbnailReadListRepository {
	return &ThumbnailReadListRepositoryImpl{db: db, storage: storage}
}

func (r *ThumbnailReadListRepositoryImpl) persistence() thumbnailPersistence {
	return thumbnailPersistence{db: r.db, storage: r.storage, kind: "readlists", table: "thumbnail_readlist", ownerTable: "readlist", ownerColumn: "read_list_id"}
}

func readListThumbnailRecord(t *model.ThumbnailReadList) *thumbnailRecord {
	return &thumbnailRecord{
		ID: t.ID, OwnerID: t.ReadListID, Thumbnail: t.Thumbnail, URL: t.URL,
		Selected: t.Selected, Type: string(t.Type), MediaType: t.MediaType,
		FileSize: t.FileSize, Dimension: t.Dimension, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func readListThumbnail(row *thumbnailRecord) *model.ThumbnailReadList {
	if row == nil {
		return nil
	}
	return &model.ThumbnailReadList{
		ID: row.ID, ReadListID: row.OwnerID, Thumbnail: row.Thumbnail, URL: row.URL,
		Selected: row.Selected, Type: model.ThumbnailReadListType(row.Type), MediaType: row.MediaType,
		FileSize: row.FileSize, Dimension: row.Dimension, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func (r *ThumbnailReadListRepositoryImpl) Create(ctx context.Context, thumbnail *model.ThumbnailReadList) error {
	if thumbnail == nil {
		return model.ErrThumbnailNotFound
	}
	row := readListThumbnailRecord(thumbnail)
	err := r.persistence().create(ctx, row, false)
	*thumbnail = *readListThumbnail(row)
	return err
}

func (r *ThumbnailReadListRepositoryImpl) FindByID(ctx context.Context, id string) (*model.ThumbnailReadList, error) {
	p := r.persistence()
	row, err := p.find(ctx, r.db, "id = $1", id)
	return readListThumbnail(row), err
}

func (r *ThumbnailReadListRepositoryImpl) FindByIDAndReadListID(ctx context.Context, ownerID, thumbnailID string) (*model.ThumbnailReadList, error) {
	row, err := r.persistence().findOwned(ctx, ownerID, thumbnailID)
	return readListThumbnail(row), err
}

func (r *ThumbnailReadListRepositoryImpl) FindByReadListID(ctx context.Context, ownerID string) ([]*model.ThumbnailReadList, error) {
	rows, err := r.persistence().findAll(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	thumbnails := make([]*model.ThumbnailReadList, 0, len(rows))
	for _, row := range rows {
		thumbnails = append(thumbnails, readListThumbnail(row))
	}
	return thumbnails, nil
}

func (r *ThumbnailReadListRepositoryImpl) FindSelectedByReadListID(ctx context.Context, ownerID string) (*model.ThumbnailReadList, error) {
	p := r.persistence()
	row, err := p.find(ctx, r.db, p.ownerColumn+" = $1 AND selected = true ORDER BY created_at, id LIMIT 1", ownerID)
	return readListThumbnail(row), err
}

func (r *ThumbnailReadListRepositoryImpl) SetSelected(ctx context.Context, ownerID, thumbnailID string) error {
	return r.persistence().setSelected(ctx, ownerID, thumbnailID)
}

func (r *ThumbnailReadListRepositoryImpl) DeleteByIDAndReadListID(ctx context.Context, ownerID, thumbnailID string) (*model.ThumbnailReadList, error) {
	row, err := r.persistence().deleteOwned(ctx, ownerID, thumbnailID, false, true)
	return readListThumbnail(row), err
}

func (r *ThumbnailReadListRepositoryImpl) DeleteSelectedByReadListID(ctx context.Context, readListID string) (*model.ThumbnailReadList, error) {
	row, err := r.persistence().deleteOwned(ctx, readListID, "", true, true)
	return readListThumbnail(row), err
}

func (r *ThumbnailReadListRepositoryImpl) Delete(ctx context.Context, id string) error {
	thumbnail, err := r.FindByID(ctx, id)
	if err != nil || thumbnail == nil {
		return err
	}
	_, err = r.persistence().deleteOwned(ctx, thumbnail.ReadListID, id, false, false)
	return err
}

func (r *ThumbnailReadListRepositoryImpl) DeleteByReadListID(ctx context.Context, ownerID string) error {
	return r.persistence().deleteAll(ctx, ownerID)
}

func (r *ThumbnailReadListRepositoryImpl) HasOtherURLReference(ctx context.Context, url, thumbnailID string) (bool, error) {
	return r.persistence().hasOtherURLReference(ctx, url, thumbnailID)
}
