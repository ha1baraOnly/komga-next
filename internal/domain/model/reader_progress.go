package model

import (
	"errors"
	"time"
)

var (
	ErrProgressConflict           = errors.New("reading progress conflict")
	ErrProgressVersionUnavailable = errors.New("versioned progress is unavailable")
)

// ReadProgressState keeps an ordering revision even when visible progress is absent.
type ReadProgressState struct {
	Revision int64
	Deleted  bool
	Progress *ReadProgress
}

type ReadProgressUpdate struct {
	Page         int
	Completed    bool
	Locator      *R2Locator
	Modified     *time.Time
	Device       *R2Device
	BaseRevision *int64
	OperationID  string
}

type ReadProgressWriteResult struct {
	Revision int64
	Applied  bool
}
