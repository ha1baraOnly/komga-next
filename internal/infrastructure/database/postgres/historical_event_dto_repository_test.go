package postgres

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestBuildHistoricalEventOrderBy(t *testing.T) {
	tests := []struct {
		name  string
		sorts []model.Sort
		wants string
	}{
		{
			name:  "default when sorts empty",
			sorts: nil,
			wants: `he."timestamp" DESC`,
		},
		{
			name: "single known field asc",
			sorts: []model.Sort{
				{Property: "bookId", Direction: "ASC"},
			},
			wants: "he.book_id ASC",
		},
		{
			name: "mixed known and unknown fields",
			sorts: []model.Sort{
				{Property: "unknownField", Direction: "ASC"},
				{Property: "timestamp", Direction: "DESC"},
				{Property: "bookId", Direction: "ASC"},
			},
			wants: `he."timestamp" DESC, he.book_id ASC`,
		},
		{
			name: "all unknown fallback to default",
			sorts: []model.Sort{
				{Property: "unknownField", Direction: "ASC"},
			},
			wants: `he."timestamp" DESC`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildHistoricalEventOrderBy(tt.sorts)
			if got != tt.wants {
				t.Fatalf("unexpected order by clause: got %q, want %q", got, tt.wants)
			}
		})
	}
}
