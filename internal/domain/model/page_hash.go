package model

import (
	"time"
)

// PageHashAction 页面哈希动作
type PageHashAction string

const (
	PageHashActionDeleteAuto   PageHashAction = "DELETE_AUTO"
	PageHashActionDeleteManual PageHashAction = "DELETE_MANUAL"
	PageHashActionIgnore       PageHashAction = "IGNORE"
)

// PageHash 页面哈希
type PageHash struct {
	Hash      string `json:"hash" db:"hash"`
	MediaType string `json:"mediaType" db:"media_type"`
	FileSize  int64  `json:"fileSize" db:"file_size"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
}

// PageHashKnown 已知页面哈希
type PageHashKnown struct {
	Hash      string         `json:"hash" db:"hash"`
	Action    PageHashAction `json:"action" db:"action"`
	Size      *int64         `json:"size,omitempty" db:"size"`
	MediaType string         `json:"mediaType" db:"media_type"`

	DeleteCount int `json:"deleteCount" db:"delete_count"`
	MatchCount  int `json:"matchCount" db:"match_count"`

	// 时间戳
	CreatedAt    time.Time  `json:"createdAt" db:"created_at"`
	LastModified *time.Time `json:"lastModified,omitempty" db:"last_modified"`
}

// PageHashUnknown 未知页面哈希
type PageHashUnknown struct {
	Hash       string `json:"hash" db:"hash"`
	MediaType  string `json:"mediaType" db:"media_type"`
	Size       int64  `json:"size" db:"size"`
	MatchCount int    `json:"matchCount" db:"match_count"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
}

// PageHashMatch 页面哈希匹配
type PageHashMatch struct {
	ID         string `json:"id" db:"id"`
	Hash       string `json:"hash" db:"hash"`
	BookID     string `json:"bookId" db:"book_id"`
	PageURL    string `json:"pageUrl" db:"page_url"`
	PageNumber int    `json:"pageNumber" db:"page_number"`
	FileName   string `json:"fileName" db:"file_name"`
	FileSize   int64  `json:"fileSize" db:"file_size"`
	MediaType  string `json:"mediaType" db:"media_type"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
}
