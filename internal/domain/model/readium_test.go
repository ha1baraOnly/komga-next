package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestR2LocatorValueAndScan(t *testing.T) {
	position := 12
	progression := 0.5
	total := 0.25
	source := R2Locator{
		Href:  "chapter-1.xhtml",
		Type:  "application/xhtml+xml",
		Title: "Chapter 1",
		Locations: &R2LocatorLocations{
			Fragments:        StringSlice{"/4/2"},
			Position:         &position,
			Progression:      &progression,
			TotalProgression: &total,
		},
		Text: &R2LocatorText{
			Before:    "Before",
			Highlight: "Highlight",
			After:     "After",
		},
		KoboSpan: "kobo-span",
	}

	t.Run("Value", func(t *testing.T) {
		v, err := source.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded R2Locator
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, source) {
			t.Fatalf("decoded = %#v, want %#v", decoded, source)
		}
	})

	t.Run("Scan nil keeps existing value", func(t *testing.T) {
		got := source
		if err := (&got).Scan(nil); err != nil {
			t.Fatalf("Scan(nil) error = %v", err)
		}
		if !reflect.DeepEqual(got, source) {
			t.Fatalf("Scan(nil) changed value: got %#v, want %#v", got, source)
		}
	})

	t.Run("Scan valid bytes", func(t *testing.T) {
		v, err := source.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		var got R2Locator
		if err := (&got).Scan(v); err != nil {
			t.Fatalf("Scan() error = %v", err)
		}
		if !reflect.DeepEqual(got, source) {
			t.Fatalf("Scan() = %#v, want %#v", got, source)
		}
	})

	t.Run("Scan invalid type", func(t *testing.T) {
		var got R2Locator
		if err := (&got).Scan(1); err == nil {
			t.Fatal("Scan() error = nil, want non-nil")
		}
	})

	t.Run("Scan invalid json", func(t *testing.T) {
		var got R2Locator
		if err := (&got).Scan([]byte(`not-json`)); err == nil {
			t.Fatal("Scan() error = nil, want non-nil")
		}
	})
}

func TestR2LocatorsValueAndScan(t *testing.T) {
	t.Run("Value nil", func(t *testing.T) {
		var locators R2Locators
		v, err := locators.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded []R2Locator
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if len(decoded) != 0 {
			t.Fatalf("decoded = %#v, want empty", decoded)
		}
	})

	t.Run("Value non-empty", func(t *testing.T) {
		locators := R2Locators{{Href: "c1.xhtml", Type: "application/xhtml+xml"}}
		v, err := locators.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded []R2Locator
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, []R2Locator{{Href: "c1.xhtml", Type: "application/xhtml+xml"}}) {
			t.Fatalf("decoded = %#v", decoded)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		want      R2Locators
		wantError bool
	}{
		{name: "Scan nil", in: nil, want: R2Locators{}},
		{name: "Scan valid bytes", in: []byte(`[{"href":"c1.xhtml","type":"application/xhtml+xml"}]`), want: R2Locators{{Href: "c1.xhtml", Type: "application/xhtml+xml"}}},
		{name: "Scan invalid type", in: true, wantError: true},
		{name: "Scan invalid json", in: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got R2Locators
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

func TestEpubTocEntriesValueAndScan(t *testing.T) {
	t.Run("Value nil", func(t *testing.T) {
		var entries EpubTocEntries
		v, err := entries.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded []EpubTocEntry
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if len(decoded) != 0 {
			t.Fatalf("decoded = %#v, want empty", decoded)
		}
	})

	t.Run("Value non-empty", func(t *testing.T) {
		entries := EpubTocEntries{{Title: "Chapter 1", Href: "c1.xhtml"}}
		v, err := entries.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded []EpubTocEntry
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, []EpubTocEntry{{Title: "Chapter 1", Href: "c1.xhtml"}}) {
			t.Fatalf("decoded = %#v", decoded)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		want      EpubTocEntries
		wantError bool
	}{
		{name: "Scan nil", in: nil, want: EpubTocEntries{}},
		{name: "Scan valid bytes", in: []byte(`[{"title":"Chapter 1","href":"c1.xhtml","children":[{"title":"Section","href":"s1.xhtml"}]}]`), want: EpubTocEntries{{Title: "Chapter 1", Href: "c1.xhtml", Children: EpubTocEntries{{Title: "Section", Href: "s1.xhtml"}}}}},
		{name: "Scan invalid type", in: 0.1, wantError: true},
		{name: "Scan invalid json", in: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got EpubTocEntries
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
