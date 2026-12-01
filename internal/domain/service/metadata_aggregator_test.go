package service

import (
	"reflect"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestMetadataAggregator_AggregateFromBooks_ReleaseDate(t *testing.T) {
	aggregator := &MetadataAggregator{}

	date1 := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	date2 := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		books    []model.Book
		wantDate *time.Time
	}{
		{
			name: "single book with date",
			books: []model.Book{
				{Metadata: &model.BookMetadata{ReleaseDate: &date1}},
			},
			wantDate: &date1,
		},
		{
			name: "multiple books, one date",
			books: []model.Book{
				{Metadata: &model.BookMetadata{ReleaseDate: &date1}},
				{Metadata: &model.BookMetadata{ReleaseDate: nil}},
			},
			wantDate: &date1,
		},
		{
			name: "multiple books, mixed dates",
			books: []model.Book{
				{Metadata: &model.BookMetadata{ReleaseDate: &date2}},
				{Metadata: &model.BookMetadata{ReleaseDate: &date1}},
			},
			wantDate: &date1, // Expect earliest
		},
		{
			name: "no books with valid date",
			books: []model.Book{
				{Metadata: &model.BookMetadata{ReleaseDate: nil}},
				{Metadata: &model.BookMetadata{ReleaseDate: nil}},
			},
			wantDate: nil,
		},
		{
			name:     "empty books",
			books:    []model.Book{},
			wantDate: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := aggregator.AggregateFromBooks(tt.books)

			if tt.wantDate == nil {
				if got.ReleaseDate != nil {
					t.Errorf("AggregateFromBooks() ReleaseDate = %v, want nil", got.ReleaseDate)
				}
			} else {
				if got.ReleaseDate == nil {
					t.Errorf("AggregateFromBooks() ReleaseDate = nil, want %v", tt.wantDate)
				} else if !got.ReleaseDate.Equal(*tt.wantDate) {
					t.Errorf("AggregateFromBooks() ReleaseDate = %v, want %v", got.ReleaseDate, tt.wantDate)
				}
			}
		})
	}
}

func TestMetadataAggregator_AggregateFromBooks_SummaryByNumberSort(t *testing.T) {
	aggregator := &MetadataAggregator{}

	got := aggregator.AggregateFromBooks([]model.Book{
		{
			Metadata: &model.BookMetadata{
				Number:     "2",
				NumberSort: 2.0,
				Summary:    "summary-2",
			},
		},
		{
			Metadata: &model.BookMetadata{
				Number:     "1",
				NumberSort: 1.0,
				Summary:    "",
			},
		},
		{
			Metadata: &model.BookMetadata{
				Number:     "1.5",
				NumberSort: 1.5,
				Summary:    "summary-1.5",
			},
		},
	})

	if got.Summary != "summary-1.5" {
		t.Fatalf("Summary = %q, want %q", got.Summary, "summary-1.5")
	}
	if got.SummaryNumber != "1.5" {
		t.Fatalf("SummaryNumber = %q, want %q", got.SummaryNumber, "1.5")
	}
}

func TestMetadataAggregator_AggregateFromBooks_SummaryIgnoresBlank(t *testing.T) {
	aggregator := &MetadataAggregator{}

	got := aggregator.AggregateFromBooks([]model.Book{
		{
			Metadata: &model.BookMetadata{
				Number:     "1",
				NumberSort: 1.0,
				Summary:    "   ",
			},
		},
		{
			Metadata: &model.BookMetadata{
				Number:     "2",
				NumberSort: 2.0,
				Summary:    "summary-2",
			},
		},
	})

	if got.Summary != "summary-2" {
		t.Fatalf("Summary = %q, want %q", got.Summary, "summary-2")
	}
	if got.SummaryNumber != "2" {
		t.Fatalf("SummaryNumber = %q, want %q", got.SummaryNumber, "2")
	}
}

func TestMetadataAggregator_AggregateFromBooks_SummarySkipsNilMetadata(t *testing.T) {
	aggregator := &MetadataAggregator{}

	got := aggregator.AggregateFromBooks([]model.Book{
		{Metadata: nil},
		{
			Metadata: &model.BookMetadata{
				Number:     "3",
				NumberSort: 3.0,
				Summary:    "summary-3",
			},
		},
		{
			Metadata: &model.BookMetadata{
				Number:     "2",
				NumberSort: 2.0,
				Summary:    "summary-2",
			},
		},
	})

	if got.Summary != "summary-2" {
		t.Fatalf("Summary = %q, want %q", got.Summary, "summary-2")
	}
	if got.SummaryNumber != "2" {
		t.Fatalf("SummaryNumber = %q, want %q", got.SummaryNumber, "2")
	}
}

func TestMetadataAggregator_AggregateFromBooks_DeduplicatesAuthorsAndTagsCaseInsensitive(t *testing.T) {
	aggregator := &MetadataAggregator{}

	got := aggregator.AggregateFromBooks([]model.Book{
		{
			Metadata: &model.BookMetadata{
				NumberSort: 1,
				Authors: []model.Author{
					{Name: "Alpha", Role: "Writer"},
				},
				Tags: []string{"mystery", "action"},
			},
		},
		{
			Metadata: &model.BookMetadata{
				NumberSort: 2,
				Authors: []model.Author{
					{Name: "alpha", Role: "writer"}, // duplicate by normalized key
					{Name: "Gamma", Role: "Penciller"},
				},
				Tags: []string{"ACTION", "drama"},
			},
		},
	})

	if len(got.Authors) != 2 {
		t.Fatalf("Authors length = %d, want 2", len(got.Authors))
	}
	if got.Authors[0].Name != "Alpha" || got.Authors[1].Name != "Gamma" {
		t.Fatalf("Authors = %#v, want [Alpha, Gamma]", got.Authors)
	}
	if !reflect.DeepEqual(got.Tags, []string{"action", "drama", "mystery"}) {
		t.Fatalf("Tags = %#v, want %#v", got.Tags, []string{"action", "drama", "mystery"})
	}
}

func TestMetadataAggregator_MergeAuthors_DeduplicatesByNameAndRole(t *testing.T) {
	aggregator := &MetadataAggregator{}

	got := aggregator.MergeAuthors(
		[]model.Author{
			{Name: "Charlie", Role: "Writer"},
			{Name: "Alice", Role: "Colorist"},
		},
		[]model.Author{
			{Name: "alice", Role: "colorist"}, // duplicate
			{Name: "Bob", Role: "Writer"},
		},
	)

	if len(got) != 3 {
		t.Fatalf("MergeAuthors length = %d, want 3", len(got))
	}
	if !reflect.DeepEqual(
		[]string{got[0].Name, got[1].Name, got[2].Name},
		[]string{"Alice", "Bob", "Charlie"},
	) {
		t.Fatalf("MergeAuthors names = %#v, want %#v", got, []string{"Alice", "Bob", "Charlie"})
	}
}

func TestMetadataAggregator_MergeTags_DeduplicatesCaseInsensitive(t *testing.T) {
	aggregator := &MetadataAggregator{}

	got := aggregator.MergeTags(
		[]string{"zeta", "alpha"},
		[]string{"ALPHA", "beta"},
	)

	if !reflect.DeepEqual(got, []string{"alpha", "beta", "zeta"}) {
		t.Fatalf("MergeTags = %#v, want %#v", got, []string{"alpha", "beta", "zeta"})
	}
}

func TestMetadataAggregator_GetHighestAgeRating(t *testing.T) {
	aggregator := &MetadataAggregator{}

	age12 := 12
	age16 := 16
	age18 := 18

	got := aggregator.GetHighestAgeRating([]*int{nil, &age12, &age18, &age16})
	if got == nil || *got != 18 {
		t.Fatalf("GetHighestAgeRating = %v, want 18", got)
	}

	got = aggregator.GetHighestAgeRating([]*int{nil, nil})
	if got != nil {
		t.Fatalf("GetHighestAgeRating with nils = %v, want nil", got)
	}
}
