package postgres

import (
	"context"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

// SidecarRepositoryImpl 边车文件仓库 SQLX 实现
type SidecarRepositoryImpl struct {
	db *database.DB
}

// NewSidecarRepository 创建边车文件仓库实例
func NewSidecarRepository(db *database.DB) repository.SidecarRepository {
	return &SidecarRepositoryImpl{db: db}
}

func (r *SidecarRepositoryImpl) Upsert(ctx context.Context, sidecar *model.SidecarStored) error {
	query := `
		INSERT INTO sidecar (url, parent_url, library_id, last_modified_time)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (url) DO UPDATE SET
			parent_url = EXCLUDED.parent_url,
			library_id = EXCLUDED.library_id,
			last_modified_time = EXCLUDED.last_modified_time
	`
	_, err := r.db.ExecContext(ctx, query,
		sidecar.URL, sidecar.ParentURL, sidecar.LibraryID, sidecar.LastModifiedTime,
	)
	return err
}

func (r *SidecarRepositoryImpl) Delete(ctx context.Context, url string) error {
	query := `DELETE FROM sidecar WHERE url = $1`
	_, err := r.db.ExecContext(ctx, query, url)
	return err
}

func (r *SidecarRepositoryImpl) FindByURL(ctx context.Context, url string) (*model.SidecarStored, error) {
	query := `
		SELECT url, parent_url, library_id, last_modified_time
		FROM sidecar WHERE url = $1
	`
	var sidecar model.SidecarStored
	err := r.db.GetContext(ctx, &sidecar, query, url)
	if err != nil {
		return nil, nil
	}
	return &sidecar, nil
}

func (r *SidecarRepositoryImpl) FindByParentURL(ctx context.Context, parentURL string) ([]*model.SidecarStored, error) {
	query := `
		SELECT url, parent_url, library_id, last_modified_time
		FROM sidecar WHERE parent_url = $1
	`
	var sidecars []*model.SidecarStored
	err := r.db.SelectContext(ctx, &sidecars, query, parentURL)
	return sidecars, err
}

func (r *SidecarRepositoryImpl) FindByLibraryID(ctx context.Context, libraryID string) ([]*model.SidecarStored, error) {
	query := `
		SELECT url, parent_url, library_id, last_modified_time
		FROM sidecar WHERE library_id = $1
	`
	var sidecars []*model.SidecarStored
	err := r.db.SelectContext(ctx, &sidecars, query, libraryID)
	return sidecars, err
}

func (r *SidecarRepositoryImpl) DeleteByLibraryID(ctx context.Context, libraryID string) error {
	query := `DELETE FROM sidecar WHERE library_id = $1`
	_, err := r.db.ExecContext(ctx, query, libraryID)
	return err
}

func (r *SidecarRepositoryImpl) Count(ctx context.Context) (int64, error) {
	query := `SELECT COUNT(*) FROM sidecar`
	var count int64
	err := r.db.GetContext(ctx, &count, query)
	return count, err
}
