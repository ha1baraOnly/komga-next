package model

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestBookMetadataPatch(t *testing.T) {
	oldDate := time.Date(2023, 1, 2, 3, 4, 5, 0, time.UTC)
	newDate := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)

	existing := BookMetadata{
		Title:           "old-title",
		TitleLock:       false,
		Summary:         "old-summary",
		SummaryLock:     true,
		Number:          "01",
		NumberLock:      true,
		NumberSort:      1.5,
		NumberSortLock:  true,
		ReleaseDate:     &oldDate,
		ReleaseDateLock: true,
		Authors:         Authors{{Name: "old", Role: "writer"}},
		AuthorsLock:     true,
		Tags:            StringSlice{"old-tag"},
		TagsLock:        true,
		ISBN:            "old-isbn",
		ISBNLock:        true,
		Links:           WebLinks{{Label: "old", URL: "https://old.example"}},
		LinksLock:       true,
	}

	patch := &BookMetadata{
		Title:           "new-title",
		TitleLock:       true,
		Summary:         "",
		SummaryLock:     false,
		Number:          "",
		NumberLock:      false,
		NumberSort:      0,
		NumberSortLock:  false,
		ReleaseDate:     &newDate,
		ReleaseDateLock: false,
		Authors:         Authors{{Name: "new", Role: "inker"}},
		AuthorsLock:     false,
		Tags:            StringSlice{"new-tag"},
		TagsLock:        false,
		ISBN:            "",
		ISBNLock:        false,
		Links:           WebLinks{{Label: "new", URL: "https://new.example"}},
		LinksLock:       false,
	}

	existing.Patch(patch)

	if existing.Title != "new-title" {
		t.Fatalf("Title = %q, want %q", existing.Title, "new-title")
	}
	if existing.Summary != "old-summary" {
		t.Fatalf("Summary = %q, want %q", existing.Summary, "old-summary")
	}
	if existing.Number != "01" {
		t.Fatalf("Number = %q, want %q", existing.Number, "01")
	}
	if existing.NumberSort != 1.5 {
		t.Fatalf("NumberSort = %v, want 1.5", existing.NumberSort)
	}
	if existing.ReleaseDate == nil || !existing.ReleaseDate.Equal(newDate) {
		t.Fatalf("ReleaseDate = %#v, want %v", existing.ReleaseDate, newDate)
	}
	if !reflect.DeepEqual(existing.Authors, Authors{{Name: "new", Role: "inker"}}) {
		t.Fatalf("Authors = %#v", existing.Authors)
	}
	if !reflect.DeepEqual(existing.Tags, StringSlice{"new-tag"}) {
		t.Fatalf("Tags = %#v", existing.Tags)
	}
	if existing.ISBN != "old-isbn" {
		t.Fatalf("ISBN = %q, want %q", existing.ISBN, "old-isbn")
	}
	if !reflect.DeepEqual(existing.Links, WebLinks{{Label: "new", URL: "https://new.example"}}) {
		t.Fatalf("Links = %#v", existing.Links)
	}

	if existing.TitleLock != true {
		t.Fatalf("TitleLock = %v, want true", existing.TitleLock)
	}
	if existing.SummaryLock != true {
		t.Fatalf("SummaryLock = %v, want true (Patch cannot write false)", existing.SummaryLock)
	}
	if existing.NumberLock != true {
		t.Fatalf("NumberLock = %v, want true (Patch cannot write false)", existing.NumberLock)
	}
	if existing.NumberSortLock != true {
		t.Fatalf("NumberSortLock = %v, want true (Patch cannot write false)", existing.NumberSortLock)
	}
	if existing.ReleaseDateLock != true {
		t.Fatalf("ReleaseDateLock = %v, want true (Patch cannot write false)", existing.ReleaseDateLock)
	}
	if existing.AuthorsLock != true {
		t.Fatalf("AuthorsLock = %v, want true (Patch cannot write false)", existing.AuthorsLock)
	}
	if existing.TagsLock != true {
		t.Fatalf("TagsLock = %v, want true (Patch cannot write false)", existing.TagsLock)
	}
	if existing.ISBNLock != true {
		t.Fatalf("ISBNLock = %v, want true (Patch cannot write false)", existing.ISBNLock)
	}
	if existing.LinksLock != true {
		t.Fatalf("LinksLock = %v, want true (Patch cannot write false)", existing.LinksLock)
	}
}

func TestBookMetadataPatch_NumberSortNonZeroShouldOverwrite(t *testing.T) {
	existing := BookMetadata{
		NumberSort: 1.5,
	}

	patch := &BookMetadata{
		NumberSort: 2.5,
	}

	existing.Patch(patch)

	if existing.NumberSort != 2.5 {
		t.Fatalf("NumberSort = %v, want 2.5", existing.NumberSort)
	}
}

func TestBookMetadataPatchApply(t *testing.T) {
	existing := BookMetadata{
		Title:           "old-title",
		TitleLock:       true,
		Summary:         "old-summary",
		SummaryLock:     true,
		Number:          "01",
		NumberLock:      true,
		NumberSort:      1.5,
		NumberSortLock:  true,
		ReleaseDateLock: true,
		Authors:         Authors{{Name: "old", Role: "writer"}},
		AuthorsLock:     true,
		Tags:            StringSlice{"tag"},
		TagsLock:        true,
		ISBN:            "isbn",
		ISBNLock:        true,
		Links:           WebLinks{{Label: "ref", URL: "https://example.com"}},
		LinksLock:       true,
	}

	newDate := time.Date(2026, 2, 12, 0, 0, 0, 0, time.UTC)

	patch := &BookMetadataPatch{
		Title:           bmStringPtr(""),
		TitleLock:       bmBoolPtr(false),
		Summary:         bmStringPtr(""),
		SummaryLock:     bmBoolPtr(false),
		Number:          bmStringPtr(""),
		NumberLock:      bmBoolPtr(false),
		NumberSort:      bmFloat64Ptr(0),
		NumberSortLock:  bmBoolPtr(false),
		ReleaseDate:     &newDate,
		ReleaseDateLock: bmBoolPtr(false),
		Authors:         []Author{},
		AuthorsLock:     bmBoolPtr(false),
		Tags:            []string{},
		TagsLock:        bmBoolPtr(false),
		ISBN:            bmStringPtr(""),
		ISBNLock:        bmBoolPtr(false),
		Links:           []WebLink{},
		LinksLock:       bmBoolPtr(false),
	}

	patch.Apply(&existing)

	if existing.Title != "" || existing.Summary != "" || existing.Number != "" || existing.ISBN != "" {
		t.Fatalf("expected string fields to be overwritten by empty values, got %#v", existing)
	}
	if existing.TitleLock || existing.SummaryLock || existing.NumberLock || existing.NumberSortLock || existing.ReleaseDateLock || existing.AuthorsLock || existing.TagsLock || existing.ISBNLock || existing.LinksLock {
		t.Fatalf("expected lock fields to be overwritten to false, got %#v", existing)
	}
	if existing.NumberSort != 0 {
		t.Fatalf("NumberSort = %v, want 0", existing.NumberSort)
	}
	if existing.ReleaseDate == nil || !existing.ReleaseDate.Equal(newDate) {
		t.Fatalf("ReleaseDate = %#v, want %v", existing.ReleaseDate, newDate)
	}
	if len(existing.Authors) != 0 {
		t.Fatalf("Authors = %#v, want empty", existing.Authors)
	}
	if len(existing.Tags) != 0 {
		t.Fatalf("Tags = %#v, want empty", existing.Tags)
	}
	if len(existing.Links) != 0 {
		t.Fatalf("Links = %#v, want empty", existing.Links)
	}
}

func TestBookMetadataPatchApplyNilFieldsDoNotChange(t *testing.T) {
	date := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	existing := BookMetadata{
		Title:          "unchanged",
		NumberSort:     9.9,
		ReleaseDate:    &date,
		Authors:        Authors{{Name: "a", Role: "r"}},
		Tags:           StringSlice{"x"},
		ISBN:           "isbn",
		Links:          WebLinks{{Label: "l", URL: "u"}},
		TitleLock:      true,
		NumberSortLock: true,
	}
	before := existing

	patch := &BookMetadataPatch{}
	patch.Apply(&existing)

	if !reflect.DeepEqual(existing, before) {
		t.Fatalf("Apply() changed metadata with nil patch fields\n got: %#v\nwant: %#v", existing, before)
	}
}

func TestNewAuthor(t *testing.T) {
	got := NewAuthor("  Jane Doe  ", "  WRITER ")
	want := Author{Name: "Jane Doe", Role: "writer"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NewAuthor() = %#v, want %#v", got, want)
	}
}

func TestAuthorsValueAndScan(t *testing.T) {
	t.Run("Value nil", func(t *testing.T) {
		var a Authors
		v, err := a.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b, ok := v.([]byte)
		if !ok {
			t.Fatalf("Value() type = %T, want []byte", v)
		}
		var decoded []Author
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if len(decoded) != 0 {
			t.Fatalf("decoded = %#v, want empty", decoded)
		}
	})

	t.Run("Value non-empty", func(t *testing.T) {
		a := Authors{{Name: "a", Role: "writer"}}
		v, err := a.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}
		b := v.([]byte)
		var decoded []Author
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, []Author{{Name: "a", Role: "writer"}}) {
			t.Fatalf("decoded = %#v", decoded)
		}
	})

	tests := []struct {
		name      string
		input     interface{}
		want      Authors
		wantError bool
	}{
		{name: "Scan nil", input: nil, want: Authors{}},
		{name: "Scan valid bytes", input: []byte(`[{"name":"a","role":"writer"}]`), want: Authors{{Name: "a", Role: "writer"}}},
		{name: "Scan invalid type", input: 1, wantError: true},
		{name: "Scan invalid json", input: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var a Authors
			err := a.Scan(tt.input)
			if tt.wantError {
				if err == nil {
					t.Fatal("Scan() error = nil, want non-nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			if !reflect.DeepEqual(a, tt.want) {
				t.Fatalf("Scan() = %#v, want %#v", a, tt.want)
			}
		})
	}
}

func TestWebLinksValueAndScan(t *testing.T) {
	t.Run("Value nil", func(t *testing.T) {
		var links WebLinks
		v, err := links.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}
		b := v.([]byte)
		var decoded []WebLink
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if len(decoded) != 0 {
			t.Fatalf("decoded = %#v, want empty", decoded)
		}
	})

	t.Run("Value non-empty", func(t *testing.T) {
		links := WebLinks{{Label: "wiki", URL: "https://example.com"}}
		v, err := links.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}
		b := v.([]byte)
		var decoded []WebLink
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, []WebLink{{Label: "wiki", URL: "https://example.com"}}) {
			t.Fatalf("decoded = %#v", decoded)
		}
	})

	tests := []struct {
		name      string
		input     interface{}
		want      WebLinks
		wantError bool
	}{
		{name: "Scan nil", input: nil, want: WebLinks{}},
		{name: "Scan valid bytes", input: []byte(`[{"label":"wiki","url":"https://example.com"}]`), want: WebLinks{{Label: "wiki", URL: "https://example.com"}}},
		{name: "Scan invalid type", input: 1, wantError: true},
		{name: "Scan invalid json", input: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var links WebLinks
			err := links.Scan(tt.input)
			if tt.wantError {
				if err == nil {
					t.Fatal("Scan() error = nil, want non-nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			if !reflect.DeepEqual(links, tt.want) {
				t.Fatalf("Scan() = %#v, want %#v", links, tt.want)
			}
		})
	}
}

func bmStringPtr(v string) *string {
	return &v
}

func bmBoolPtr(v bool) *bool {
	return &v
}

func bmFloat64Ptr(v float64) *float64 {
	return &v
}
