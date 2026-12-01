package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// Task 优先级常量 (与原版对应)
const (
	TaskPriorityHighestValue = 8
	TaskPriorityHighValue    = 6
	TaskPriorityDefaultValue = 4
	TaskPriorityLowValue     = 2
	TaskPriorityLowestValue  = 0
)

// TaskType 任务类型
type TaskType string

const (
	TaskTypeScanLibrary                    TaskType = "SCAN_LIBRARY"
	TaskTypeScanSeries                     TaskType = "SCAN_SERIES"
	TaskTypeFindBooksToConvert             TaskType = "FIND_BOOKS_TO_CONVERT"
	TaskTypeFindBooksWithMissingPageHash   TaskType = "FIND_BOOKS_WITH_MISSING_PAGE_HASH"
	TaskTypeFindDuplicatePagesToDelete     TaskType = "FIND_DUPLICATE_PAGES_TO_DELETE"
	TaskTypeEmptyTrash                     TaskType = "EMPTY_TRASH"
	TaskTypeCleanSinglePageBooks           TaskType = "CLEAN_SINGLE_PAGE_BOOKS"
	TaskTypeAnalyzeBook                    TaskType = "ANALYZE_BOOK"
	TaskTypeGenerateBookThumbnail          TaskType = "GENERATE_BOOK_THUMBNAIL"
	TaskTypeGenerateThumbnailBook          TaskType = "GENERATE_THUMBNAIL_BOOK"
	TaskTypeGenerateThumbnailSeries        TaskType = "GENERATE_THUMBNAIL_SERIES"
	TaskTypeRefreshBookMetadata            TaskType = "REFRESH_BOOK_METADATA"
	TaskTypeHashBook                       TaskType = "HASH_BOOK"
	TaskTypeHashBookPages                  TaskType = "HASH_BOOK_PAGES"
	TaskTypeHashBookKoreader               TaskType = "HASH_BOOK_KOREADER"
	TaskTypeRefreshSeriesMetadata          TaskType = "REFRESH_SERIES_METADATA"
	TaskTypeAggregateSeriesMetadata        TaskType = "AGGREGATE_SERIES_METADATA"
	TaskTypeRefreshBookLocalArtwork        TaskType = "REFRESH_BOOK_LOCAL_ARTWORK"
	TaskTypeRefreshSeriesLocalArtwork      TaskType = "REFRESH_SERIES_LOCAL_ARTWORK"
	TaskTypeImportBook                     TaskType = "IMPORT_BOOK"
	TaskTypeConvertBook                    TaskType = "CONVERT_BOOK"
	TaskTypeRepairExtension                TaskType = "REPAIR_EXTENSION"
	TaskTypeRemoveHashedPages              TaskType = "REMOVE_HASHED_PAGES"
	TaskTypeRebuildIndex                   TaskType = "REBUILD_INDEX"
	TaskTypeUpgradeIndex                   TaskType = "UPGRADE_INDEX"
	TaskTypeDeleteBook                     TaskType = "DELETE_BOOK"
	TaskTypeDeleteSeries                   TaskType = "DELETE_SERIES"
	TaskTypePurgeErrorBooks                TaskType = "PURGE_ERROR_BOOKS"
	TaskTypeFindBookThumbnailsToRegenerate TaskType = "FIND_BOOK_THUMBNAILS_TO_REGENERATE"
)

// TaskPriority 任务优先级
// TaskStatus 任务状态
type TaskStatus string

const (
	TaskStatusPending   TaskStatus = "PENDING"
	TaskStatusRunning   TaskStatus = "RUNNING"
	TaskStatusCompleted TaskStatus = "COMPLETED"
	TaskStatusFailed    TaskStatus = "FAILED"
	TaskStatusCancelled TaskStatus = "CANCELLED"
)

// JsonMap 通用 JSON Map
type JsonMap map[string]interface{}

// Value implements driver.Valuer
func (m JsonMap) Value() (driver.Value, error) {
	if m == nil {
		return json.Marshal(map[string]interface{}{})
	}
	return json.Marshal(m)
}

// Scan implements sql.Scanner
func (m *JsonMap) Scan(value interface{}) error {
	if value == nil {
		*m = make(map[string]interface{})
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &m)
}

// Task 后台任务
type Task struct {
	ID       string     `json:"id" db:"id"`
	Type     TaskType   `json:"type" db:"type"`
	UniqueID string     `json:"uniqueId" db:"unique_id"`
	Priority int        `json:"priority" db:"priority"`
	GroupID  *string    `json:"groupId,omitempty" db:"group_id"`
	Status   TaskStatus `json:"status" db:"status"`

	// 任务数据
	Data    JsonMap `json:"data" db:"data"`
	Message string  `json:"message" db:"message"`

	// 时间戳
	CreatedAt   time.Time  `json:"createdAt" db:"created_at"`
	StartedAt   *time.Time `json:"startedAt,omitempty" db:"started_at"`
	CompletedAt *time.Time `json:"completedAt,omitempty" db:"completed_at"`

	// 横向扩展支持
	OwnerID         string     `json:"ownerId,omitempty" db:"owner_id"`             // 执行实例标识
	LastHeartbeat   *time.Time `json:"lastHeartbeat,omitempty" db:"last_heartbeat"` // 最后心跳时间
	LeaseGeneration int64      `json:"-" db:"lease_generation"`
}

// TaskLease identifies one claim attempt. A later claim of the same row has a different generation.
type TaskLease struct {
	ID         string
	OwnerID    string
	Generation int64
}

func (t *Task) Lease() TaskLease {
	return TaskLease{ID: t.ID, OwnerID: t.OwnerID, Generation: t.LeaseGeneration}
}

// IsComplete 检查任务是否完成
func (t *Task) IsComplete() bool {
	return t.Status == TaskStatusCompleted ||
		t.Status == TaskStatusFailed ||
		t.Status == TaskStatusCancelled
}
