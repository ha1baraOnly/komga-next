package model

import (
	"time"
)

// BookFileDeleteStatus records the durable physical file deletion state for a book.
type BookFileDeleteStatus string

const (
	BookFileDeleteStatusNone      BookFileDeleteStatus = ""
	BookFileDeleteStatusPending   BookFileDeleteStatus = "PENDING"
	BookFileDeleteStatusCompleted BookFileDeleteStatus = "COMPLETED"
	BookFileDeleteStatusFailed    BookFileDeleteStatus = "FAILED"
)

// Book 书籍实体
type Book struct {
	ID                    string               `json:"id" db:"id"`
	SeriesID              string               `json:"seriesId" db:"series_id"`
	LibraryID             string               `json:"libraryId" db:"library_id"`
	Name                  string               `json:"name" db:"name"`
	URL                   string               `json:"url" db:"url"`
	Number                float64              `json:"number" db:"number"`
	FileLastModified      time.Time            `json:"fileLastModified" db:"file_last_modified"`
	FileSize              int64                `json:"fileSize" db:"file_size"`
	FileHash              string               `json:"fileHash" db:"file_hash"`
	FileHashKoreader      string               `json:"fileHashKoreader" db:"file_hash_koreader"`
	DeletedDate           *time.Time           `json:"deletedDate,omitempty" db:"deleted_date"`
	LastSeenScanID        *string              `json:"lastSeenScanId,omitempty" db:"last_seen_scan_id"`
	FileDeleteStatus      BookFileDeleteStatus `json:"fileDeleteStatus,omitempty" db:"file_delete_status"`
	FileDeleteRequestedAt *time.Time           `json:"fileDeleteRequestedAt,omitempty" db:"file_delete_requested_at"`
	FileDeletedAt         *time.Time           `json:"fileDeletedAt,omitempty" db:"file_deleted_at"`
	FileDeleteError       string               `json:"fileDeleteError,omitempty" db:"file_delete_error"`
	OneShot               bool                 `json:"oneShot" db:"one_shot"`

	// 关联
	Series   *Series       `json:"series,omitempty"`
	Library  *Library      `json:"library,omitempty"`
	Metadata *BookMetadata `json:"metadata,omitempty"`
	Media    *Media        `json:"media,omitempty"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// Path 获取书籍本地路径（必须是绝对路径）
func (b *Book) Path() string {
	return b.URL
}
