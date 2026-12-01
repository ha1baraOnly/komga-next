package dto

import (
	"encoding/json"
	"testing"
)

func TestMylarStatus_IsValid(t *testing.T) {
	tests := []struct {
		status MylarStatus
		want   bool
	}{
		{MylarStatusEnded, true},
		{MylarStatusContinuing, true},
		{"Unknown", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := tt.status.IsValid(); got != tt.want {
			t.Errorf("MylarStatus(%q).IsValid() = %v, want %v", tt.status, got, tt.want)
		}
	}
}

func TestMylarAgeRating_ToAgeRatingInt(t *testing.T) {
	tests := []struct {
		rating MylarAgeRating
		want   *int
	}{
		{MylarAgeRatingAll, intPtr(0)},
		{MylarAgeRatingNine, intPtr(9)},
		{MylarAgeRatingTwelve, intPtr(12)},
		{MylarAgeRatingFifteen, intPtr(15)},
		{MylarAgeRatingSeventeen, intPtr(17)},
		{MylarAgeRatingAdult, intPtr(18)},
		{"Unknown", nil},
	}

	for _, tt := range tests {
		got := tt.rating.ToAgeRatingInt()
		if tt.want == nil {
			if got != nil {
				t.Errorf("MylarAgeRating(%q).ToAgeRatingInt() = %v, want nil", tt.rating, *got)
			}
		} else if got == nil {
			t.Errorf("MylarAgeRating(%q).ToAgeRatingInt() = nil, want %d", tt.rating, *tt.want)
		} else if *got != *tt.want {
			t.Errorf("MylarAgeRating(%q).ToAgeRatingInt() = %d, want %d", tt.rating, *got, *tt.want)
		}
	}
}

func TestMylarAgeRating_IsValid(t *testing.T) {
	tests := []struct {
		rating MylarAgeRating
		want   bool
	}{
		{MylarAgeRatingAll, true},
		{MylarAgeRatingNine, true},
		{MylarAgeRatingTwelve, true},
		{MylarAgeRatingFifteen, true},
		{MylarAgeRatingSeventeen, true},
		{MylarAgeRatingAdult, true},
		{"Unknown", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := tt.rating.IsValid(); got != tt.want {
			t.Errorf("MylarAgeRating(%q).IsValid() = %v, want %v", tt.rating, got, tt.want)
		}
	}
}

func TestMylarMetadata_UnmarshalJSON(t *testing.T) {
	t.Run("standard fields", func(t *testing.T) {
		data := []byte(`{
			"type": "comicSeries",
			"publisher": "Marvel",
			"name": "Spider-Man",
			"comicid": "12345",
			"year": 2020,
			"description_text": "The amazing Spider-Man",
			"booktype": "Ongoing",
			"comic_image": "http://example.com/cover.jpg",
			"total_issues": 50,
			"publication_run": "2020 - Present",
			"status": "Continuing"
		}`)

		var metadata MylarMetadata
		err := json.Unmarshal(data, &metadata)
		if err != nil {
			t.Fatalf("Unmarshal failed: %v", err)
		}

		if metadata.Type != "comicSeries" {
			t.Errorf("Type = %q, want %q", metadata.Type, "comicSeries")
		}
		if metadata.Publisher != "Marvel" {
			t.Errorf("Publisher = %q, want %q", metadata.Publisher, "Marvel")
		}
		if metadata.Name != "Spider-Man" {
			t.Errorf("Name = %q, want %q", metadata.Name, "Spider-Man")
		}
		if metadata.ComicID != "12345" {
			t.Errorf("ComicID = %q, want %q", metadata.ComicID, "12345")
		}
		if metadata.Year != 2020 {
			t.Errorf("Year = %d, want %d", metadata.Year, 2020)
		}
		if metadata.Status != MylarStatusContinuing {
			t.Errorf("Status = %q, want %q", metadata.Status, MylarStatusContinuing)
		}
		if metadata.TotalIssues != 50 {
			t.Errorf("TotalIssues = %d, want %d", metadata.TotalIssues, 50)
		}
	})

	t.Run("cid alias", func(t *testing.T) {
		data := []byte(`{
			"type": "comicSeries",
			"publisher": "DC",
			"name": "Batman",
			"cid": "67890",
			"year": 2019,
			"booktype": "TPB",
			"comic_image": "http://example.com/batman.jpg",
			"total_issues": 12,
			"publication_run": "2019 - 2020",
			"status": "Ended"
		}`)

		var metadata MylarMetadata
		err := json.Unmarshal(data, &metadata)
		if err != nil {
			t.Fatalf("Unmarshal failed: %v", err)
		}

		if metadata.ComicID != "67890" {
			t.Errorf("ComicID (from cid) = %q, want %q", metadata.ComicID, "67890")
		}
	})

	t.Run("ComicImage uppercase alias", func(t *testing.T) {
		data := []byte(`{
			"type": "comicSeries",
			"publisher": "Image",
			"name": "Saga",
			"comicid": "11111",
			"year": 2012,
			"booktype": "Ongoing",
			"ComicImage": "http://example.com/saga.jpg",
			"total_issues": 54,
			"publication_run": "2012 - Present",
			"status": "Continuing"
		}`)

		var metadata MylarMetadata
		err := json.Unmarshal(data, &metadata)
		if err != nil {
			t.Fatalf("Unmarshal failed: %v", err)
		}

		if metadata.ComicImage != "http://example.com/saga.jpg" {
			t.Errorf("ComicImage = %q, want %q", metadata.ComicImage, "http://example.com/saga.jpg")
		}
	})

	t.Run("optional fields", func(t *testing.T) {
		data := []byte(`{
			"type": "comicSeries",
			"publisher": "Dark Horse",
			"imprint": "Berger Books",
			"name": "Test Comic",
			"comicid": "22222",
			"year": 2021,
			"description_text": "Plain text description",
			"description_formatted": "<p>HTML description</p>",
			"volume": 2,
			"booktype": "HC",
			"age_rating": "15+",
			"comic_image": "http://example.com/test.jpg",
			"total_issues": 6,
			"publication_run": "2021 - 2022",
			"status": "Ended"
		}`)

		var metadata MylarMetadata
		err := json.Unmarshal(data, &metadata)
		if err != nil {
			t.Fatalf("Unmarshal failed: %v", err)
		}

		if metadata.Imprint == nil || *metadata.Imprint != "Berger Books" {
			t.Errorf("Imprint = %v, want %q", metadata.Imprint, "Berger Books")
		}
		if metadata.DescriptionText == nil || *metadata.DescriptionText != "Plain text description" {
			t.Errorf("DescriptionText = %v", metadata.DescriptionText)
		}
		if metadata.DescriptionFormatted == nil || *metadata.DescriptionFormatted != "<p>HTML description</p>" {
			t.Errorf("DescriptionFormatted = %v", metadata.DescriptionFormatted)
		}
		if metadata.Volume == nil || *metadata.Volume != 2 {
			t.Errorf("Volume = %v, want 2", metadata.Volume)
		}
		if metadata.AgeRating == nil || *metadata.AgeRating != MylarAgeRatingFifteen {
			t.Errorf("AgeRating = %v, want %q", metadata.AgeRating, MylarAgeRatingFifteen)
		}
	})
}

func TestMylarMetadata_GetDescription(t *testing.T) {
	t.Run("prefer formatted", func(t *testing.T) {
		text := "Plain text"
		formatted := "Formatted text"
		m := MylarMetadata{
			DescriptionText:      &text,
			DescriptionFormatted: &formatted,
		}
		if got := m.GetDescription(); got != formatted {
			t.Errorf("GetDescription() = %q, want %q", got, formatted)
		}
	})

	t.Run("fallback to text", func(t *testing.T) {
		text := "Plain text"
		m := MylarMetadata{
			DescriptionText: &text,
		}
		if got := m.GetDescription(); got != text {
			t.Errorf("GetDescription() = %q, want %q", got, text)
		}
	})

	t.Run("empty formatted fallback to text", func(t *testing.T) {
		text := "Plain text"
		empty := ""
		m := MylarMetadata{
			DescriptionText:      &text,
			DescriptionFormatted: &empty,
		}
		if got := m.GetDescription(); got != text {
			t.Errorf("GetDescription() = %q, want %q", got, text)
		}
	})

	t.Run("both nil", func(t *testing.T) {
		m := MylarMetadata{}
		if got := m.GetDescription(); got != "" {
			t.Errorf("GetDescription() = %q, want empty string", got)
		}
	})
}

func TestMylarMetadata_GetEffectiveTitle(t *testing.T) {
	t.Run("no volume", func(t *testing.T) {
		m := MylarMetadata{Name: "Spider-Man", Year: 2020}
		if got := m.GetEffectiveTitle(); got != "Spider-Man" {
			t.Errorf("GetEffectiveTitle() = %q, want %q", got, "Spider-Man")
		}
	})

	t.Run("volume 1", func(t *testing.T) {
		v := 1
		m := MylarMetadata{Name: "Spider-Man", Year: 2020, Volume: &v}
		if got := m.GetEffectiveTitle(); got != "Spider-Man" {
			t.Errorf("GetEffectiveTitle() = %q, want %q", got, "Spider-Man")
		}
	})

	t.Run("volume greater than 1", func(t *testing.T) {
		v := 3
		m := MylarMetadata{Name: "Spider-Man", Year: 2020, Volume: &v}
		expected := "Spider-Man (2020)"
		if got := m.GetEffectiveTitle(); got != expected {
			t.Errorf("GetEffectiveTitle() = %q, want %q", got, expected)
		}
	})
}

func TestMylarSeries_UnmarshalJSON(t *testing.T) {
	data := []byte(`{
		"metadata": {
			"type": "comicSeries",
			"publisher": "Marvel",
			"name": "X-Men",
			"comicid": "33333",
			"year": 2019,
			"booktype": "Ongoing",
			"comic_image": "http://example.com/xmen.jpg",
			"total_issues": 100,
			"publication_run": "2019 - Present",
			"status": "Continuing"
		}
	}`)

	var series MylarSeries
	err := json.Unmarshal(data, &series)
	if err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if series.Metadata.Name != "X-Men" {
		t.Errorf("series.Metadata.Name = %q, want %q", series.Metadata.Name, "X-Men")
	}
	if series.Metadata.Publisher != "Marvel" {
		t.Errorf("series.Metadata.Publisher = %q, want %q", series.Metadata.Publisher, "Marvel")
	}
}

func TestParseMylarSeries(t *testing.T) {
	t.Run("valid json", func(t *testing.T) {
		data := []byte(`{
			"metadata": {
				"type": "comicSeries",
				"publisher": "DC",
				"name": "Superman",
				"comicid": "44444",
				"year": 2018,
				"booktype": "Ongoing",
				"comic_image": "http://example.com/superman.jpg",
				"total_issues": 75,
				"publication_run": "2018 - Present",
				"status": "Continuing"
			}
		}`)

		series, err := ParseMylarSeries(data)
		if err != nil {
			t.Fatalf("ParseMylarSeries failed: %v", err)
		}

		if series.Metadata.Name != "Superman" {
			t.Errorf("Name = %q, want %q", series.Metadata.Name, "Superman")
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		data := []byte(`{invalid json}`)

		_, err := ParseMylarSeries(data)
		if err == nil {
			t.Error("Expected error for invalid JSON")
		}
	})
}

func intPtr(i int) *int {
	return &i
}
