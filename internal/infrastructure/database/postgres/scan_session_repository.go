package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

type ScanSessionRepositoryImpl struct {
	db *database.DB
}

func NewScanSessionRepository(db *database.DB) repository.ScanSessionRepository {
	return &ScanSessionRepositoryImpl{db: db}
}

func (r *ScanSessionRepositoryImpl) Create(ctx context.Context, session *model.ScanSession) error {
	if session.ID == "" {
		session.ID = utils.GenerateTSID().String()
	}
	now := time.Now().UTC()
	if session.StartedAt.IsZero() {
		session.StartedAt = now
	}
	if session.CreatedAt.IsZero() {
		session.CreatedAt = now
	}
	session.UpdatedAt = now

	query := fmt.Sprintf(`
		INSERT INTO %s (
			id, library_id, root, status, phase, started_at, completed_at, error_message,
			visited_dirs, visited_files, accepted_books, created_books, updated_books,
			unchanged_books, missing_books, soft_deleted_books, current_path, successful,
			created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20
		)
	`, database.TableScanSession)
	_, err := r.db.ExecContext(ctx, query,
		session.ID, session.LibraryID, session.Root, session.Status, session.Phase, session.StartedAt,
		session.CompletedAt, session.ErrorMessage, session.VisitedDirs, session.VisitedFiles,
		session.AcceptedBooks, session.CreatedBooks, session.UpdatedBooks, session.UnchangedBooks,
		session.MissingBooks, session.SoftDeletedBooks, session.CurrentPath, session.Successful,
		session.CreatedAt, session.UpdatedAt,
	)
	return err
}

func (r *ScanSessionRepositoryImpl) Update(ctx context.Context, session *model.ScanSession) error {
	session.UpdatedAt = time.Now().UTC()
	query := fmt.Sprintf(`
		UPDATE %s
		SET status = $2,
		    phase = $3,
		    completed_at = $4,
		    error_message = $5,
		    visited_dirs = $6,
		    visited_files = $7,
		    accepted_books = $8,
		    created_books = $9,
		    updated_books = $10,
		    unchanged_books = $11,
		    missing_books = $12,
		    soft_deleted_books = $13,
		    current_path = $14,
		    successful = $15,
		    updated_at = $16
		WHERE id = $1
	`, database.TableScanSession)
	_, err := r.db.ExecContext(ctx, query,
		session.ID, session.Status, session.Phase, session.CompletedAt, session.ErrorMessage,
		session.VisitedDirs, session.VisitedFiles, session.AcceptedBooks, session.CreatedBooks,
		session.UpdatedBooks, session.UnchangedBooks, session.MissingBooks, session.SoftDeletedBooks,
		session.CurrentPath, session.Successful, session.UpdatedAt,
	)
	return err
}

func (r *ScanSessionRepositoryImpl) FindByID(ctx context.Context, id string) (*model.ScanSession, error) {
	query := fmt.Sprintf(`
		SELECT id, library_id, root, status, phase, started_at, completed_at, error_message,
		       visited_dirs, visited_files, accepted_books, created_books, updated_books,
		       unchanged_books, missing_books, soft_deleted_books, current_path, successful,
		       created_at, updated_at
		FROM %s
		WHERE id = $1
	`, database.TableScanSession)
	var session model.ScanSession
	err := r.db.GetContext(ctx, &session, query, id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}
