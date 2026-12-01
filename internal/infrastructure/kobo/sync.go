package kobo

import (
	"encoding/json"
	"time"
)

// SyncToken Kobo 同步令牌
type SyncToken struct {
	Version       int       `json:"version"`
	Timestamp     time.Time `json:"timestamp"`
	LastCreated   time.Time `json:"lastCreated,omitempty"`
	LastModified  time.Time `json:"lastModified,omitempty"`
	BooksCount    int       `json:"booksCount"`
	BooksLastSync string    `json:"booksLastSync,omitempty"`
}

// NewSyncToken 创建新的同步令牌
func NewSyncToken() *SyncToken {
	return &SyncToken{
		Version:   1,
		Timestamp: time.Now().UTC(),
	}
}

// Encode 编码令牌
func (t *SyncToken) Encode() (string, error) {
	data, err := json.Marshal(t)
	if err != nil {
		return "", err
	}
	// 实际应该进行 Base64 编码
	return string(data), nil
}

// DecodeToken 解码令牌
func DecodeToken(encoded string) (*SyncToken, error) {
	var token SyncToken
	if err := json.Unmarshal([]byte(encoded), &token); err != nil {
		return nil, err
	}
	return &token, nil
}

// Book Kobo 书籍格式
type Book struct {
	CreatedAt           string `json:"CreatedAt"`
	EntitlementId       string `json:"EntitlementId"`
	IsHiddenFromArchive bool   `json:"IsHiddenFromArchive"`
	IsLocked            bool   `json:"IsLocked"`
	LastModified        string `json:"LastModified"`
	Priority            int    `json:"Priority"`
	PublicationId       string `json:"PublicationId"`
	RevisionId          string `json:"RevisionId"`
	ReadStatus          string `json:"ReadStatus,omitempty"`
	CurrentSpan         string `json:"CurrentSpan,omitempty"`
}

// ReadingState Kobo 阅读状态
type ReadingState struct {
	EntitlementId   string      `json:"EntitlementId"`
	CurrentBookmark *Bookmark   `json:"CurrentBookmark,omitempty"`
	Statistics      *Statistics `json:"Statistics,omitempty"`
	StatusInfo      *StatusInfo `json:"StatusInfo,omitempty"`
}

// Bookmark 书签
type Bookmark struct {
	ContentSourceProgressPercent float64 `json:"ContentSourceProgressPercent"`
	Location                     string  `json:"Location,omitempty"`
	ProgressPercent              float64 `json:"ProgressPercent,omitempty"`
}

// Statistics 统计信息
type Statistics struct {
	LastModified         string `json:"LastModified"`
	RemainingTimeMinutes int    `json:"RemainingTimeMinutes,omitempty"`
	SpentReadingMinutes  int    `json:"SpentReadingMinutes,omitempty"`
}

// StatusInfo 状态信息
type StatusInfo struct {
	LastModified string `json:"LastModified"`
	Status       string `json:"Status"` // ReadyToRead, Reading, Finished
}

// SyncResponse 同步响应
type SyncResponse struct {
	NewEntitlement []Book `json:"NewEntitlement,omitempty"`
	ChangedTag     []Tag  `json:"ChangedTag,omitempty"`
}

// Tag 标签
type Tag struct {
	Id           string   `json:"Id"`
	LastModified string   `json:"LastModified"`
	Name         string   `json:"Name"`
	Items        []string `json:"Items,omitempty"`
	Type         string   `json:"Type"`
}

// Shelf 书架
type Shelf struct {
	Id           string   `json:"Id"`
	InternalName string   `json:"InternalName"`
	LastModified string   `json:"LastModified"`
	Name         string   `json:"Name"`
	Items        []string `json:"Items,omitempty"`
	Type         string   `json:"Type"`
}

// DownloadUrl 下载URL
type DownloadUrl struct {
	Format   string `json:"Format"`
	Size     int64  `json:"Size"`
	Platform string `json:"Platform"`
	Url      string `json:"Url"`
	DrmType  string `json:"DrmType,omitempty"`
}

// Metadata 元数据
type Metadata struct {
	Authors           string        `json:"Authors,omitempty"`
	Categories        []string      `json:"Categories,omitempty"`
	Contributor       string        `json:"Contributor,omitempty"`
	CoverImageId      string        `json:"CoverImageId,omitempty"`
	Description       string        `json:"Description,omitempty"`
	DownloadUrls      []DownloadUrl `json:"DownloadUrls,omitempty"`
	EntitlementId     string        `json:"EntitlementId"`
	IsPreOrder        bool          `json:"IsPreOrder"`
	IsInternetArchive bool          `json:"IsInternetArchive"`
	Language          string        `json:"Language,omitempty"`
	NumberOfPages     int           `json:"NumberOfPages,omitempty"`
	Publisher         string        `json:"Publisher,omitempty"`
	ReleaseDate       string        `json:"ReleaseDate,omitempty"`
	Series            string        `json:"Series,omitempty"`
	SeriesNumber      string        `json:"SeriesNumber,omitempty"`
	Title             string        `json:"Title"`
	WorkId            string        `json:"WorkId"`
}

// FormatTimestamp 格式化时间戳
func FormatTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// ParseTimestamp 解析时间戳
func ParseTimestamp(s string) (time.Time, error) {
	return time.Parse("2006-01-02T15:04:05.000Z", s)
}
