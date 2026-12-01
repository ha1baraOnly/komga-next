package model

import (
	"time"
)

// ReadList 阅读列表
type ReadList struct {
	ID       string      `json:"id" db:"id"`
	Name     string      `json:"name" db:"name"`
	Summary  string      `json:"summary" db:"summary"`
	Ordered  bool        `json:"ordered" db:"ordered"`
	Filtered bool        `json:"filtered" db:"filtered"`
	BookIDs  StringSlice `json:"bookIds" db:"book_ids"`
	// BookNumbers carries the readlist_book.number values aligned with BookIDs.
	// It is internal state used to preserve upstream sparse read list ordering.
	BookNumbers []int     `json:"-" db:"-"`
	CreatedAt   time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt   time.Time `json:"updatedAt" db:"updated_at"`
}

// ReadListCommand 创建/更新阅读列表命令
type ReadListCommand struct {
	Name    string   `json:"name"`
	Summary string   `json:"summary"`
	BookIDs []string `json:"bookIds"`
}

// ReadListBook 阅读列表与书籍的关联表
type ReadListBook struct {
	ReadListID string `json:"readListId" db:"read_list_id"`
	BookID     string `json:"bookId" db:"book_id"`
	Number     int    `json:"number" db:"number"`
}
