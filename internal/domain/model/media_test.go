package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

var _ MediaExtension = MediaExtensionEpub{}

func TestMediaExtensionEpubMarkerMethod(t *testing.T) {
	// Ensure marker method is callable inside package and covered.
	MediaExtensionEpub{}.isMediaExtension()
}

func TestMediaPagesValueAndScan(t *testing.T) {
	t.Run("Value nil", func(t *testing.T) {
		var pages MediaPages
		v, err := pages.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b, ok := v.([]byte)
		if !ok {
			t.Fatalf("Value() type = %T, want []byte", v)
		}
		var decoded []MediaPage
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if len(decoded) != 0 {
			t.Fatalf("decoded = %#v, want empty", decoded)
		}
	})

	t.Run("Value non-empty", func(t *testing.T) {
		pages := MediaPages{{FileName: "1.jpg", MediaType: "image/jpeg", Width: 800, Height: 1200, FileSize: 123}}
		v, err := pages.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded []MediaPage
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, []MediaPage{{FileName: "1.jpg", MediaType: "image/jpeg", Width: 800, Height: 1200, FileSize: 123}}) {
			t.Fatalf("decoded = %#v", decoded)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		want      MediaPages
		wantError bool
	}{
		{name: "Scan nil", in: nil, want: MediaPages{}},
		{name: "Scan valid bytes", in: []byte(`[{"fileName":"1.jpg","mediaType":"image/jpeg","width":800,"height":1200,"fileSize":123}]`), want: MediaPages{{FileName: "1.jpg", MediaType: "image/jpeg", Width: 800, Height: 1200, FileSize: 123}}},
		{name: "Scan invalid type", in: 1, wantError: true},
		{name: "Scan invalid json", in: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got MediaPages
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

func TestMediaFilesValueAndScan(t *testing.T) {
	t.Run("Value nil", func(t *testing.T) {
		var files MediaFiles
		v, err := files.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded []MediaFile
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if len(decoded) != 0 {
			t.Fatalf("decoded = %#v, want empty", decoded)
		}
	})

	t.Run("Value non-empty", func(t *testing.T) {
		files := MediaFiles{{FileName: "book.opf", MediaType: "application/oebps-package+xml", FileSize: 999, SubType: "opf"}}
		v, err := files.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded []MediaFile
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, []MediaFile{{FileName: "book.opf", MediaType: "application/oebps-package+xml", FileSize: 999, SubType: "opf"}}) {
			t.Fatalf("decoded = %#v", decoded)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		want      MediaFiles
		wantError bool
	}{
		{name: "Scan nil", in: nil, want: MediaFiles{}},
		{name: "Scan valid bytes", in: []byte(`[{"fileName":"book.opf","mediaType":"application/oebps-package+xml","fileSize":999,"subType":"opf"}]`), want: MediaFiles{{FileName: "book.opf", MediaType: "application/oebps-package+xml", FileSize: 999, SubType: "opf"}}},
		{name: "Scan invalid type", in: true, wantError: true},
		{name: "Scan invalid json", in: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got MediaFiles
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

func TestDimensionValueAndScan(t *testing.T) {
	t.Run("Value", func(t *testing.T) {
		d := Dimension{Width: 1080, Height: 1920}
		v, err := d.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded Dimension
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if decoded != d {
			t.Fatalf("decoded = %#v, want %#v", decoded, d)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		initial   Dimension
		want      Dimension
		wantError bool
	}{
		{name: "Scan nil resets to zero", in: nil, initial: Dimension{Width: 1, Height: 2}, want: Dimension{}},
		{name: "Scan valid bytes", in: []byte(`{"width":800,"height":600}`), want: Dimension{Width: 800, Height: 600}},
		{name: "Scan invalid type", in: 123, wantError: true},
		{name: "Scan invalid json", in: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.initial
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
			if got != tt.want {
				t.Fatalf("Scan() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestMediaExtensionEpubValueAndScan(t *testing.T) {
	source := MediaExtensionEpub{
		BookID:        "book-1",
		TOC:           EpubTocEntries{{Title: "ch1", Href: "chapter1.xhtml"}},
		Landmarks:     EpubTocEntries{{Title: "start", Href: "start.xhtml"}},
		PageList:      EpubTocEntries{{Title: "p1", Href: "page1.xhtml"}},
		IsFixedLayout: true,
		Positions: R2Locators{{
			Href: "chapter1.xhtml",
			Type: "application/xhtml+xml",
		}},
	}

	t.Run("Value", func(t *testing.T) {
		v, err := source.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b := v.([]byte)
		var decoded MediaExtensionEpub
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

		var got MediaExtensionEpub
		if err := (&got).Scan(v); err != nil {
			t.Fatalf("Scan() error = %v", err)
		}
		if !reflect.DeepEqual(got, source) {
			t.Fatalf("Scan() = %#v, want %#v", got, source)
		}
	})

	t.Run("Scan invalid type", func(t *testing.T) {
		var got MediaExtensionEpub
		if err := (&got).Scan(1); err == nil {
			t.Fatal("Scan() error = nil, want non-nil")
		}
	})

	t.Run("Scan invalid json", func(t *testing.T) {
		var got MediaExtensionEpub
		if err := (&got).Scan([]byte(`not-json`)); err == nil {
			t.Fatal("Scan() error = nil, want non-nil")
		}
	})
}
