package postgres

import (
	"context"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"sort"
)

type ThumbnailBookRepositoryImpl struct {
	db      *database.DB
	storage repository.ThumbnailStorage
}

var _ repository.ThumbnailBookOwnershipRepository = (*ThumbnailBookRepositoryImpl)(nil)
var _ repository.ThumbnailBookGeneratedRepairRepository = (*ThumbnailBookRepositoryImpl)(nil)

func NewThumbnailBookRepository(db *database.DB, storage repository.ThumbnailStorage) repository.ThumbnailBookRepository {
	return &ThumbnailBookRepositoryImpl{db: db, storage: storage}
}

func (r *ThumbnailBookRepositoryImpl) persistence() thumbnailPersistence {
	return thumbnailPersistence{db: r.db, storage: r.storage, kind: "books", table: "thumbnail_book", ownerTable: "book", ownerColumn: "book_id"}
}

func bookThumbnailRecord(t *model.ThumbnailBook) *thumbnailRecord {
	return &thumbnailRecord{
		ID: t.ID, OwnerID: t.BookID, Thumbnail: t.Thumbnail, URL: t.URL,
		Selected: t.Selected, Type: string(t.Type), MediaType: t.MediaType,
		FileSize: t.FileSize, Dimension: t.Dimension, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func bookThumbnail(row *thumbnailRecord) *model.ThumbnailBook {
	if row == nil {
		return nil
	}
	return &model.ThumbnailBook{
		ID: row.ID, BookID: row.OwnerID, Thumbnail: row.Thumbnail, URL: row.URL,
		Selected: row.Selected, Type: model.ThumbnailBookType(row.Type), MediaType: row.MediaType,
		FileSize: row.FileSize, Dimension: row.Dimension, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func (r *ThumbnailBookRepositoryImpl) Create(ctx context.Context, thumbnail *model.ThumbnailBook) error {
	if thumbnail == nil {
		return model.ErrThumbnailNotFound
	}
	row := bookThumbnailRecord(thumbnail)
	err := r.persistence().create(ctx, row, false)
	*thumbnail = *bookThumbnail(row)
	return err
}

func (r *ThumbnailBookRepositoryImpl) FindByID(ctx context.Context, id string) (*model.ThumbnailBook, error) {
	p := r.persistence()
	row, err := p.find(ctx, r.db, "id = $1", id)
	return bookThumbnail(row), err
}

func (r *ThumbnailBookRepositoryImpl) FindByIDAndBookID(ctx context.Context, ownerID, thumbnailID string) (*model.ThumbnailBook, error) {
	row, err := r.persistence().findOwned(ctx, ownerID, thumbnailID)
	return bookThumbnail(row), err
}

func (r *ThumbnailBookRepositoryImpl) FindByBookID(ctx context.Context, ownerID string) ([]*model.ThumbnailBook, error) {
	rows, err := r.persistence().findAll(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	thumbnails := make([]*model.ThumbnailBook, 0, len(rows))
	for _, row := range rows {
		thumbnails = append(thumbnails, bookThumbnail(row))
	}
	return thumbnails, nil
}

func (r *ThumbnailBookRepositoryImpl) FindSelectedByBookID(ctx context.Context, ownerID string) (*model.ThumbnailBook, error) {
	p := r.persistence()
	row, err := p.find(ctx, r.db, p.ownerColumn+" = $1 AND selected = true ORDER BY created_at, id LIMIT 1", ownerID)
	return bookThumbnail(row), err
}

func (r *ThumbnailBookRepositoryImpl) SetSelected(ctx context.Context, ownerID, thumbnailID string) error {
	return r.persistence().setSelected(ctx, ownerID, thumbnailID)
}

func (r *ThumbnailBookRepositoryImpl) DeleteByIDAndBookID(ctx context.Context, ownerID, thumbnailID string) (*model.ThumbnailBook, error) {
	row, err := r.persistence().deleteOwned(ctx, ownerID, thumbnailID, false, true)
	return bookThumbnail(row), err
}

func (r *ThumbnailBookRepositoryImpl) DeleteSelectedByBookID(ctx context.Context, bookID string) (*model.ThumbnailBook, error) {
	row, err := r.persistence().deleteOwned(ctx, bookID, "", true, true)
	return bookThumbnail(row), err
}

func (r *ThumbnailBookRepositoryImpl) Delete(ctx context.Context, id string) error {
	thumbnail, err := r.FindByID(ctx, id)
	if err != nil || thumbnail == nil {
		return err
	}
	_, err = r.persistence().deleteOwned(ctx, thumbnail.BookID, id, false, false)
	return err
}

func (r *ThumbnailBookRepositoryImpl) DeleteByBookID(ctx context.Context, ownerID string) error {
	return r.persistence().deleteAll(ctx, ownerID)
}

func (r *ThumbnailBookRepositoryImpl) HasOtherURLReference(ctx context.Context, url, thumbnailID string) (bool, error) {
	return r.persistence().hasOtherURLReference(ctx, url, thumbnailID)
}

func (r *ThumbnailBookRepositoryImpl) ReplaceGenerated(ctx context.Context, thumbnail *model.ThumbnailBook) error {
	if thumbnail == nil {
		return model.ErrThumbnailNotFound
	}
	thumbnail.Type = model.ThumbnailBookTypeGenerated
	row := bookThumbnailRecord(thumbnail)
	err := r.persistence().create(ctx, row, true)
	*thumbnail = *bookThumbnail(row)
	return err
}

func (r *ThumbnailBookRepositoryImpl) FindGeneratedRepairBatch(ctx context.Context, afterID string, limit int) ([]*model.ThumbnailBook, error) {
	rows, err := r.persistence().findGeneratedRepairBatch(ctx, afterID, limit)
	if err != nil {
		return nil, err
	}
	thumbnails := make([]*model.ThumbnailBook, 0, len(rows))
	for _, row := range rows {
		thumbnails = append(thumbnails, bookThumbnail(row))
	}
	return thumbnails, nil
}

func (r *ThumbnailBookRepositoryImpl) RepairGeneratedContent(ctx context.Context, bookID, thumbnailID string, content []byte, mediaType string, dimension model.Dimension) error {
	return r.persistence().repairGeneratedContent(ctx, bookID, thumbnailID, content, mediaType, dimension)
}

func (r *ThumbnailBookRepositoryImpl) RepairGeneratedMetadata(ctx context.Context, bookID, thumbnailID string, fileSize int64, dimension model.Dimension) error {
	return r.persistence().repairGeneratedMetadata(ctx, bookID, thumbnailID, fileSize, dimension)
}

func (r *ThumbnailBookRepositoryImpl) DeleteByBookIDs(ctx context.Context, bookIDs []string) error {
	ids := append([]string(nil), bookIDs...)
	sort.Strings(ids)
	for i, id := range ids {
		if i > 0 && id == ids[i-1] {
			continue
		}
		if err := r.DeleteByBookID(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
