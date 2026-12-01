package database

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// CommitError means the caller cannot infer whether COMMIT reached the server.
// Files which may be referenced by this transaction must be retained.
type CommitError struct {
	Err error
}

func (e *CommitError) Error() string                   { return fmt.Sprintf("commit transaction: %v", e.Err) }
func (e *CommitError) Unwrap() error                   { return e.Err }
func (e *CommitError) TransactionOutcomeUnknown() bool { return true }

// RollbackError preserves the operation error without claiming rollback succeeded.
type RollbackError struct {
	Err         error
	RollbackErr error
}

func (e *RollbackError) Error() string {
	return fmt.Sprintf("transaction failed: %v; rollback failed: %v", e.Err, e.RollbackErr)
}
func (e *RollbackError) Unwrap() []error                 { return []error{e.Err, e.RollbackErr} }
func (e *RollbackError) TransactionOutcomeUnknown() bool { return true }

type TxManager struct {
	db *DB
}

func NewTxManager(db *DB) *TxManager { return &TxManager{db: db} }

func (tm *TxManager) WithTx(ctx context.Context, fn func(tx *sqlx.Tx) error) error {
	tx, err := tm.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return &RollbackError{Err: err, RollbackErr: rollbackErr}
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return &CommitError{Err: err}
	}
	return nil
}
