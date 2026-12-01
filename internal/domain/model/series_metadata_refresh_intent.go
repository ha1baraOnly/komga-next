package model

import "time"

// SeriesMetadataRefreshIntent is the durable source of truth for a series refresh.
// Task rows are replaceable execution attempts for its unapplied generations.
type SeriesMetadataRefreshIntent struct {
	SeriesID          string     `db:"series_id"`
	DesiredGeneration int64      `db:"desired_generation"`
	AppliedGeneration int64      `db:"applied_generation"`
	RetryCount        int        `db:"retry_count"`
	FirstRequestedAt  time.Time  `db:"first_requested_at"`
	RequestedAt       time.Time  `db:"requested_at"`
	NextAttemptAt     time.Time  `db:"next_attempt_at"`
	AppliedAt         *time.Time `db:"applied_at"`
	LastError         string     `db:"last_error"`
}
