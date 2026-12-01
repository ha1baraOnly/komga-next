package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// AuthenticationActivity 认证活动
type AuthenticationActivity struct {
	ID            string    `json:"id" db:"id"`
	UserID        *string   `json:"userId,omitempty" db:"user_id"`
	Email         *string   `json:"email,omitempty" db:"email"`
	ApiKeyID      *string   `json:"apiKeyId,omitempty" db:"api_key_id"`
	ApiKeyComment *string   `json:"apiKeyComment,omitempty" db:"api_key_comment"`
	IP            *string   `json:"ip,omitempty" db:"ip"`
	UserAgent     *string   `json:"userAgent,omitempty" db:"user_agent"`
	Success       bool      `json:"success" db:"success"`
	Source        *string   `json:"source,omitempty" db:"source"`
	Error         *string   `json:"error,omitempty" db:"error"`
	DateTime      time.Time `json:"dateTime" db:"date_time"`
}

// HistoricalEvent 历史事件
type HistoricalEvent struct {
	ID         string    `json:"id" db:"id"`
	Type       string    `json:"type" db:"type"`
	BookID     *string   `json:"bookId,omitempty" db:"book_id"`
	SeriesID   *string   `json:"seriesId,omitempty" db:"series_id"`
	Properties StringMap `json:"properties" db:"properties"`
	Timestamp  time.Time `json:"timestamp" db:"timestamp"`
}

// StringMap 用于 JSON 序列化 map[string]string
type StringMap map[string]string

// Value implements driver.Valuer
func (m StringMap) Value() (driver.Value, error) {
	if m == nil {
		return json.Marshal(map[string]string{})
	}
	return json.Marshal(m)
}

// Scan implements sql.Scanner
func (m *StringMap) Scan(value interface{}) error {
	if value == nil {
		*m = make(map[string]string)
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &m)
}

// SidecarType 边车文件类型
type SidecarType string

const (
	SidecarTypeArtwork  SidecarType = "ARTWORK"
	SidecarTypeMetadata SidecarType = "METADATA"
)

// SidecarSource 边车文件来源
type SidecarSource string

const (
	SidecarSourceSeries SidecarSource = "SERIES"
	SidecarSourceBook   SidecarSource = "BOOK"
)

// Sidecar 边车文件 (运行时)
type Sidecar struct {
	URL              string        `json:"url"`
	ParentURL        string        `json:"parentUrl"`
	LastModifiedTime time.Time     `json:"lastModifiedTime"`
	Type             SidecarType   `json:"type"`
	Source           SidecarSource `json:"source"`
}

// SidecarStored 存储的边车文件
type SidecarStored struct {
	URL              string    `json:"url" db:"url"`
	ParentURL        string    `json:"parentUrl" db:"parent_url"`
	LastModifiedTime time.Time `json:"lastModifiedTime" db:"last_modified_time"`
	LibraryID        string    `json:"libraryId" db:"library_id"`
}

// SyncPoint 同步点
type SyncPoint struct {
	ID          string    `json:"id" db:"id"`
	UserID      string    `json:"userId" db:"user_id"`
	ApiKeyID    *string   `json:"apiKeyId,omitempty" db:"api_key_id"`
	CreatedDate time.Time `json:"createdDate" db:"created_date"`
}

// SyncPointBook 同步点书籍
type SyncPointBook struct {
	SyncPointID              string    `json:"syncPointId" db:"sync_point_id"`
	BookID                   string    `json:"bookId" db:"book_id"`
	CreatedDate              time.Time `json:"createdDate" db:"created_date"`
	LastModifiedDate         time.Time `json:"lastModifiedDate" db:"last_modified_date"`
	FileLastModified         time.Time `json:"fileLastModified" db:"file_last_modified"`
	FileSize                 int64     `json:"fileSize" db:"file_size"`
	FileHash                 string    `json:"fileHash" db:"file_hash"`
	MetadataLastModifiedDate time.Time `json:"metadataLastModifiedDate" db:"metadata_last_modified_date"`
	ThumbnailID              *string   `json:"thumbnailId,omitempty" db:"thumbnail_id"`
	Synced                   bool      `json:"synced" db:"synced"`
}

// SyncPointReadList 同步点阅读列表
type SyncPointReadList struct {
	SyncPointID      string    `json:"syncPointId" db:"sync_point_id"`
	ReadListID       string    `json:"readListId" db:"readlist_id"`
	ReadListName     string    `json:"readListName" db:"readlist_name"`
	CreatedDate      time.Time `json:"createdDate" db:"created_date"`
	LastModifiedDate time.Time `json:"lastModifiedDate" db:"last_modified_date"`
	Synced           bool      `json:"synced" db:"synced"`
}

// OnDeckSyncPointID 用于标识on-deck同步点
const OnDeckSyncPointID = "KOMGA-ONDECK"

// SyncPointReadListBook 同步点阅读列表书籍
type SyncPointReadListBook struct {
	SyncPointID string `json:"syncPointId" db:"sync_point_id"`
	ReadListID  string `json:"readListId" db:"readlist_id"`
	BookID      string `json:"bookId" db:"book_id"`
}

// ApiKey API 密钥
type ApiKey struct {
	ID      string `json:"id" db:"id"`
	UserID  string `json:"userId" db:"user_id"`
	Key     string `json:"key" db:"key"`
	Comment string `json:"comment" db:"comment"`

	// 时间戳
	CreatedAt        time.Time `json:"createdAt" db:"created_at"`
	LastModifiedDate time.Time `json:"lastModifiedDate" db:"last_modified_date"`
}

// LocalArtwork 本地封面信息
type LocalArtwork struct {
	Path      string
	MediaType string
}
