package model

import (
	"time"
)

// SeriesCollection 系列合集
type SeriesCollection struct {
	ID       string `json:"id" db:"id"`
	Name     string `json:"name" db:"name"`
	Ordered  bool   `json:"ordered" db:"ordered"`
	Filtered bool   `json:"filtered" db:"filtered"` // 表示seriesIds已被过滤，不是完整列表

	// 关联系列
	SeriesIDs StringSlice `json:"seriesIds" db:"series_ids"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// ReadListRequest 阅读列表请求
type ReadListRequest struct {
	ID         string  `json:"id" db:"id"`
	Name       string  `json:"name" db:"name"`
	ReadListID *string `json:"readListId,omitempty" db:"readlist_id"`
	MatchCount int     `json:"matchCount" db:"match_count"`
	ErrorCount int     `json:"errorCount" db:"error_count"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
}

// ComicRackReadListRequest represents a parsed ComicRack CBL import request.
type ComicRackReadListRequest struct {
	Name  string                `json:"name"`
	Books []ReadListRequestBook `json:"books"`
}

// ReadListRequestBook is one requested book from an import/match flow.
type ReadListRequestBook struct {
	Series []string `json:"series"`
	Number string   `json:"number"`
}

// ReadListRequestMatch is the read-list import matching result.
type ReadListRequestMatch struct {
	ReadListMatch ReadListMatch                `json:"readListMatch"`
	Requests      []ReadListRequestBookMatches `json:"requests"`
	ErrorCode     string                       `json:"errorCode"`
}

// ReadListMatch describes whether the target read list itself can be created.
type ReadListMatch struct {
	Name      string `json:"name"`
	ErrorCode string `json:"errorCode"`
}

// ReadListRequestBookMatches contains candidate matches for one requested book.
type ReadListRequestBookMatches struct {
	Request ReadListRequestBook        `json:"request"`
	Matches []ReadListRequestBookMatch `json:"matches"`
}

// ReadListRequestBookMatch groups candidate books by matching series.
type ReadListRequestBookMatch struct {
	Series ReadListRequestBookMatchSeries `json:"series"`
	Books  []ReadListRequestBookMatchBook `json:"books"`
}

// ReadListRequestBookMatchSeries is a matching series candidate.
type ReadListRequestBookMatchSeries struct {
	ID          string     `json:"seriesId"`
	Title       string     `json:"title"`
	ReleaseDate *time.Time `json:"releaseDate"`
}

// ReadListRequestBookMatchBook is a matching book candidate.
type ReadListRequestBookMatchBook struct {
	ID     string `json:"bookId"`
	Number string `json:"number"`
	Title  string `json:"title"`
}
