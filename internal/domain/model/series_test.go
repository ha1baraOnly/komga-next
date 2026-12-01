package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSeriesPath(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "empty", url: "", want: ""},
		{name: "plain path", url: "/series/a", want: "/series/a"},
		{name: "file url unchanged", url: "file:///series/a", want: "file:///series/a"},
		{name: "non-file url", url: "s3://bucket/series/a", want: "s3://bucket/series/a"},
		{name: "invalid url", url: "%gh&%ij", want: "%gh&%ij"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Series{URL: tt.url}
			if got := s.Path(); got != tt.want {
				t.Fatalf("Path() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSeriesMetadataSanitize(t *testing.T) {
	m := &SeriesMetadata{
		Title:         "  My Series  ",
		TitleSort:     "  My Series Sort  ",
		Summary:       "  Summary Text  ",
		Publisher:     "  Publisher  ",
		Language:      "  EN-us  ",
		Genres:        StringSlice{" Action ", "", "action", "Drama", "  drama  "},
		Tags:          StringSlice{" Tag1 ", "tag1", "", "Tag2"},
		SharingLabels: StringSlice{" Public ", "", "PUBLIC", "Friends"},
	}

	m.Sanitize()

	if m.Title != "My Series" {
		t.Fatalf("Title = %q, want %q", m.Title, "My Series")
	}
	if m.TitleSort != "My Series Sort" {
		t.Fatalf("TitleSort = %q, want %q", m.TitleSort, "My Series Sort")
	}
	if m.Summary != "Summary Text" {
		t.Fatalf("Summary = %q, want %q", m.Summary, "Summary Text")
	}
	if m.Publisher != "Publisher" {
		t.Fatalf("Publisher = %q, want %q", m.Publisher, "Publisher")
	}
	if m.Language != "en-US" {
		t.Fatalf("Language = %q, want %q", m.Language, "en-US")
	}

	if !reflect.DeepEqual(m.Genres, StringSlice{"action", "drama"}) {
		t.Fatalf("Genres = %#v, want %#v", m.Genres, StringSlice{"action", "drama"})
	}
	if !reflect.DeepEqual(m.Tags, StringSlice{"tag1", "tag2"}) {
		t.Fatalf("Tags = %#v, want %#v", m.Tags, StringSlice{"tag1", "tag2"})
	}
	if !reflect.DeepEqual(m.SharingLabels, StringSlice{"public", "friends"}) {
		t.Fatalf("SharingLabels = %#v, want %#v", m.SharingLabels, StringSlice{"public", "friends"})
	}
}

func TestAlternateTitlesValue(t *testing.T) {
	t.Run("nil value", func(t *testing.T) {
		var titles AlternateTitles
		v, err := titles.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b, ok := v.([]byte)
		if !ok {
			t.Fatalf("Value() type = %T, want []byte", v)
		}
		var decoded []AlternateTitle
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if len(decoded) != 0 {
			t.Fatalf("decoded = %#v, want empty", decoded)
		}
	})

	t.Run("non-empty value", func(t *testing.T) {
		titles := AlternateTitles{{Label: "en", Title: "Title"}}
		v, err := titles.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded []AlternateTitle
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, []AlternateTitle{{Label: "en", Title: "Title"}}) {
			t.Fatalf("decoded = %#v", decoded)
		}
	})
}

func TestAlternateTitlesScan(t *testing.T) {
	tests := []struct {
		name      string
		in        interface{}
		want      AlternateTitles
		wantError bool
	}{
		{name: "nil", in: nil, want: AlternateTitles{}},
		{name: "valid bytes", in: []byte(`[{"label":"en","title":"Title"}]`), want: AlternateTitles{{Label: "en", Title: "Title"}}},
		{name: "invalid type", in: 1, wantError: true},
		{name: "invalid json", in: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got AlternateTitles
			err := (&got).Scan(tt.in)
			if tt.wantError {
				if err == nil {
					t.Fatal("Scan() error = nil, want non-nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Scan() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
