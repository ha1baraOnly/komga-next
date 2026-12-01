package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// BookMetadataRepositoryImpl 书籍元数据仓库 database 实现
type BookMetadataRepositoryImpl struct {
	db *database.DB
}

// NewBookMetadataRepository 创建书籍元数据仓库实例
func NewBookMetadataRepository(db *database.DB) repository.BookMetadataRepository {
	return &BookMetadataRepositoryImpl{db: db}
}

func (r *BookMetadataRepositoryImpl) EnsureDefaults(ctx context.Context, metadata *model.BookMetadata) error {
	return r.EnsureDefaultsBatch(ctx, []*model.BookMetadata{metadata})
}

const scanMetadataBatchSize = 2000

func (r *BookMetadataRepositoryImpl) EnsureDefaultsBatch(ctx context.Context, metadatas []*model.BookMetadata) error {
	now := time.Now().UTC()
	for start := 0; start < len(metadatas); start += scanMetadataBatchSize {
		end := min(start+scanMetadataBatchSize, len(metadatas))
		if err := r.ensureDefaultsBatch(ctx, metadatas[start:end], now); err != nil {
			return err
		}
	}
	return nil
}

func (r *BookMetadataRepositoryImpl) ensureDefaultsBatch(ctx context.Context, metadatas []*model.BookMetadata, now time.Time) error {
	if len(metadatas) == 0 {
		return nil
	}

	query := fmt.Sprintf(`
		INSERT INTO %s (
			book_id, title, number, number_sort, summary, release_date, isbn,
			title_lock, number_lock, number_sort_lock, summary_lock, release_date_lock,
			authors_lock, tags_lock, isbn_lock, links_lock,
			authors, tags, links, created_at, updated_at
		) VALUES (
			:book_id, :title, :number, :number_sort, :summary, :release_date, :isbn,
			:title_lock, :number_lock, :number_sort_lock, :summary_lock, :release_date_lock,
			:authors_lock, :tags_lock, :isbn_lock, :links_lock,
			:authors, :tags, :links, :created_at, :updated_at
		)
		ON CONFLICT (book_id) DO NOTHING
	`, database.TableBookMetadata)

	defaults := make([]model.BookMetadata, len(metadatas))
	for i, metadata := range metadatas {
		defaults[i] = *metadata
		if defaults[i].CreatedAt.IsZero() {
			defaults[i].CreatedAt = now
		}
		defaults[i].UpdatedAt = now
	}

	if _, err := r.db.NamedExecContext(ctx, query, defaults); err != nil {
		return fmt.Errorf("ensure book metadata defaults: %w", err)
	}
	return nil
}

func (r *BookMetadataRepositoryImpl) UpdateAutoNumberingBatch(ctx context.Context, metadatas []*model.BookMetadata) error {
	now := time.Now().UTC()
	for start := 0; start < len(metadatas); start += scanMetadataBatchSize {
		end := min(start+scanMetadataBatchSize, len(metadatas))
		if err := r.updateAutoNumberingBatch(ctx, metadatas[start:end], now); err != nil {
			return err
		}
	}
	return nil
}

func (r *BookMetadataRepositoryImpl) updateAutoNumberingBatch(ctx context.Context, metadatas []*model.BookMetadata, now time.Time) error {
	if len(metadatas) == 0 {
		return nil
	}

	values := make([]string, len(metadatas))
	args := make([]any, 0, 1+len(metadatas)*3)
	args = append(args, now)
	for i, metadata := range metadatas {
		position := len(args) + 1
		values[i] = fmt.Sprintf("($%d::text, $%d::text, $%d::numeric)", position, position+1, position+2)
		args = append(args, metadata.BookID, metadata.Number, metadata.NumberSort)
	}

	query := fmt.Sprintf(`
		UPDATE %s AS metadata SET
			number = CASE WHEN COALESCE(metadata.number_lock, FALSE) THEN metadata.number ELSE incoming.number END,
			number_sort = CASE WHEN COALESCE(metadata.number_sort_lock, FALSE) THEN metadata.number_sort ELSE incoming.number_sort END,
			updated_at = $1
		FROM (VALUES %s) AS incoming(book_id, number, number_sort)
		WHERE metadata.book_id = incoming.book_id AND (
			(NOT COALESCE(metadata.number_lock, FALSE) AND metadata.number IS DISTINCT FROM incoming.number) OR
			(NOT COALESCE(metadata.number_sort_lock, FALSE) AND metadata.number_sort IS DISTINCT FROM incoming.number_sort)
		)
	`, database.TableBookMetadata, strings.Join(values, ", "))

	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("update automatic book numbering: %w", err)
	}
	return nil
}

func (r *BookMetadataRepositoryImpl) Upsert(ctx context.Context, metadata *model.BookMetadata) error {
	query := fmt.Sprintf(`
		INSERT INTO %s (
			book_id, title, number, number_sort, summary, release_date, isbn,
			title_lock, number_lock, number_sort_lock, summary_lock, release_date_lock,
			authors_lock, tags_lock, isbn_lock, links_lock,
			authors, tags, links, created_at, updated_at
		) VALUES (
			:book_id, :title, :number, :number_sort, :summary, :release_date, :isbn,
			:title_lock, :number_lock, :number_sort_lock, :summary_lock, :release_date_lock,
			:authors_lock, :tags_lock, :isbn_lock, :links_lock,
			:authors, :tags, :links, :created_at, :updated_at
		)
		ON CONFLICT (book_id) DO UPDATE SET
			title = EXCLUDED.title,
			number = EXCLUDED.number,
			number_sort = EXCLUDED.number_sort,
			summary = EXCLUDED.summary,
			release_date = EXCLUDED.release_date,
			isbn = EXCLUDED.isbn,
			title_lock = EXCLUDED.title_lock,
			number_lock = EXCLUDED.number_lock,
			number_sort_lock = EXCLUDED.number_sort_lock,
			summary_lock = EXCLUDED.summary_lock,
			release_date_lock = EXCLUDED.release_date_lock,
			authors_lock = EXCLUDED.authors_lock,
			tags_lock = EXCLUDED.tags_lock,
			isbn_lock = EXCLUDED.isbn_lock,
			links_lock = EXCLUDED.links_lock,
			authors = EXCLUDED.authors,
			tags = EXCLUDED.tags,
			links = EXCLUDED.links,
			updated_at = EXCLUDED.updated_at
	`, database.TableBookMetadata)

	now := time.Now().UTC()
	if metadata.CreatedAt.IsZero() {
		metadata.CreatedAt = now
	}
	metadata.UpdatedAt = now

	_, err := r.db.NamedExecContext(ctx, query, metadata)
	return err
}

func (r *BookMetadataRepositoryImpl) UpsertBatch(ctx context.Context, metadatas []*model.BookMetadata) error {
	if len(metadatas) == 0 {
		return nil
	}

	query := fmt.Sprintf(`
		INSERT INTO %s (
			book_id, title, number, number_sort, summary, release_date, isbn,
			title_lock, number_lock, number_sort_lock, summary_lock, release_date_lock,
			authors_lock, tags_lock, isbn_lock, links_lock,
			authors, tags, links, created_at, updated_at
		) VALUES (
			:book_id, :title, :number, :number_sort, :summary, :release_date, :isbn,
			:title_lock, :number_lock, :number_sort_lock, :summary_lock, :release_date_lock,
			:authors_lock, :tags_lock, :isbn_lock, :links_lock,
			:authors, :tags, :links, :created_at, :updated_at
		)
		ON CONFLICT (book_id) DO UPDATE SET
			title = EXCLUDED.title,
			number = EXCLUDED.number,
			number_sort = EXCLUDED.number_sort,
			summary = EXCLUDED.summary,
			release_date = EXCLUDED.release_date,
			isbn = EXCLUDED.isbn,
			title_lock = EXCLUDED.title_lock,
			number_lock = EXCLUDED.number_lock,
			number_sort_lock = EXCLUDED.number_sort_lock,
			summary_lock = EXCLUDED.summary_lock,
			release_date_lock = EXCLUDED.release_date_lock,
			authors_lock = EXCLUDED.authors_lock,
			tags_lock = EXCLUDED.tags_lock,
			isbn_lock = EXCLUDED.isbn_lock,
			links_lock = EXCLUDED.links_lock,
			authors = EXCLUDED.authors,
			tags = EXCLUDED.tags,
			links = EXCLUDED.links,
			updated_at = EXCLUDED.updated_at
	`, database.TableBookMetadata)

	now := time.Now().UTC()
	for _, m := range metadatas {
		if m.CreatedAt.IsZero() {
			m.CreatedAt = now
		}
		m.UpdatedAt = now
	}

	_, err := r.db.NamedExecContext(ctx, query, metadatas)
	return err
}

func (r *BookMetadataRepositoryImpl) FindByBookID(ctx context.Context, bookID string) (*model.BookMetadata, error) {
	query := fmt.Sprintf(`SELECT * FROM %s WHERE book_id = $1`, database.TableBookMetadata)
	var metadata model.BookMetadata
	err := r.db.GetContext(ctx, &metadata, query, bookID)
	if err == sql.ErrNoRows {
		return nil, nil // Return nil if not found, consistent with GORM implementation behavior for optional 1:1
	}
	if err != nil {
		return nil, err
	}
	return &metadata, nil
}

func (r *BookMetadataRepositoryImpl) Delete(ctx context.Context, bookID string) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE book_id = $1`, database.TableBookMetadata)
	_, err := r.db.ExecContext(ctx, query, bookID)
	return err
}

func (r *BookMetadataRepositoryImpl) FindAllByBookIDs(ctx context.Context, bookIDs []string) ([]*model.BookMetadata, error) {
	if len(bookIDs) == 0 {
		return []*model.BookMetadata{}, nil
	}
	query, args, err := sqlx.In(fmt.Sprintf(`SELECT * FROM %s WHERE book_id IN (?)`, database.TableBookMetadata), bookIDs)
	if err != nil {
		return nil, err
	}
	query = r.db.Rebind(query)

	var list []*model.BookMetadata
	err = r.db.SelectContext(ctx, &list, query, args...)
	return list, err
}

func (r *BookMetadataRepositoryImpl) DeleteByBookIDs(ctx context.Context, bookIDs []string) error {
	if len(bookIDs) == 0 {
		return nil
	}
	query, args, err := sqlx.In(fmt.Sprintf(`DELETE FROM %s WHERE book_id IN (?)`, database.TableBookMetadata), bookIDs)
	if err != nil {
		return err
	}
	query = r.db.Rebind(query)

	_, err = r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *BookMetadataRepositoryImpl) Count(ctx context.Context) (int64, error) {
	var count int64
	query := fmt.Sprintf(`SELECT count(*) FROM %s`, database.TableBookMetadata)
	err := r.db.GetContext(ctx, &count, query)
	return count, err
}
