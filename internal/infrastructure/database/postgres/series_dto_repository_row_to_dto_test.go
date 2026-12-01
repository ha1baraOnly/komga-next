package postgres

import (
	"testing"
	"time"
)

func strPtr(v string) *string {
	return &v
}

func TestSeriesDtoRepositoryRowToDTO_AssignsBooksMetadataSummaryFields(t *testing.T) {
	repo := &SeriesDtoRepository{}

	now := time.Date(2026, 2, 14, 12, 0, 0, 0, time.UTC)
	releaseDate := time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC)

	row := &seriesRow{
		ID:                         "series-1",
		Name:                       "Series Name",
		CreatedAt:                  now,
		UpdatedAt:                  now,
		FileLastModified:           now,
		BooksMetadataReleaseDate:   &releaseDate,
		BooksMetadataSummary:       strPtr("summary text"),
		BooksMetadataSummaryNumber: strPtr("12"),
	}

	dto := repo.rowToDTO(row)

	if dto.BooksMetadataSummary != "summary text" {
		t.Fatalf("BooksMetadataSummary = %q, want %q", dto.BooksMetadataSummary, "summary text")
	}
	if dto.BooksMetadataSummaryNumber != "12" {
		t.Fatalf("BooksMetadataSummaryNumber = %q, want %q", dto.BooksMetadataSummaryNumber, "12")
	}
	if dto.BooksMetadataReleaseDate != "2025-07-01" {
		t.Fatalf("BooksMetadataReleaseDate = %q, want %q", dto.BooksMetadataReleaseDate, "2025-07-01")
	}
}

func TestSeriesDtoRepositoryRowToDTO_BooksMetadataSummaryDefaultsEmpty(t *testing.T) {
	repo := &SeriesDtoRepository{}
	now := time.Date(2026, 2, 14, 12, 0, 0, 0, time.UTC)

	row := &seriesRow{
		ID:               "series-2",
		Name:             "Series Name",
		CreatedAt:        now,
		UpdatedAt:        now,
		FileLastModified: now,
	}

	dto := repo.rowToDTO(row)

	if dto.BooksMetadataSummary != "" {
		t.Fatalf("BooksMetadataSummary = %q, want empty", dto.BooksMetadataSummary)
	}
	if dto.BooksMetadataSummaryNumber != "" {
		t.Fatalf("BooksMetadataSummaryNumber = %q, want empty", dto.BooksMetadataSummaryNumber)
	}
}
