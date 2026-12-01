package model

import "time"

type ScanSessionStatus string

const (
	ScanSessionStatusRunning   ScanSessionStatus = "RUNNING"
	ScanSessionStatusCompleted ScanSessionStatus = "COMPLETED"
	ScanSessionStatusFailed    ScanSessionStatus = "FAILED"
	ScanSessionStatusCancelled ScanSessionStatus = "CANCELLED"
)

const (
	ScanSessionPhaseWalking     = "WALKING"
	ScanSessionPhaseProcessing  = "PROCESSING"
	ScanSessionPhaseReconciling = "RECONCILING"
	ScanSessionPhaseCompleted   = "COMPLETED"
	ScanSessionPhaseFailed      = "FAILED"
)

type ScanSession struct {
	ID               string            `json:"id" db:"id"`
	LibraryID        string            `json:"libraryId" db:"library_id"`
	Root             string            `json:"root" db:"root"`
	Status           ScanSessionStatus `json:"status" db:"status"`
	Phase            string            `json:"phase" db:"phase"`
	StartedAt        time.Time         `json:"startedAt" db:"started_at"`
	CompletedAt      *time.Time        `json:"completedAt,omitempty" db:"completed_at"`
	ErrorMessage     string            `json:"errorMessage,omitempty" db:"error_message"`
	VisitedDirs      int64             `json:"visitedDirs" db:"visited_dirs"`
	VisitedFiles     int64             `json:"visitedFiles" db:"visited_files"`
	AcceptedBooks    int64             `json:"acceptedBooks" db:"accepted_books"`
	CreatedBooks     int64             `json:"createdBooks" db:"created_books"`
	UpdatedBooks     int64             `json:"updatedBooks" db:"updated_books"`
	UnchangedBooks   int64             `json:"unchangedBooks" db:"unchanged_books"`
	MissingBooks     int64             `json:"missingBooks" db:"missing_books"`
	SoftDeletedBooks int64             `json:"softDeletedBooks" db:"soft_deleted_books"`
	CurrentPath      string            `json:"currentPath,omitempty" db:"current_path"`
	Successful       bool              `json:"successful" db:"successful"`
	CreatedAt        time.Time         `json:"createdAt" db:"created_at"`
	UpdatedAt        time.Time         `json:"updatedAt" db:"updated_at"`
}
