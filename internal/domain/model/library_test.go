package model

import "testing"

func TestScanIntervalValueAndScan(t *testing.T) {
	t.Run("Value", func(t *testing.T) {
		v, err := ScanIntervalHourly.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}
		if got, ok := v.(string); !ok || got != string(ScanIntervalHourly) {
			t.Fatalf("Value() = %#v (%T), want %q (string)", v, v, ScanIntervalHourly)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		want      ScanInterval
		wantError bool
	}{
		{name: "nil", in: nil, want: ""},
		{name: "bytes", in: []byte("DAILY"), want: ScanIntervalDaily},
		{name: "string", in: "WEEKLY", want: ScanIntervalWeekly},
		{name: "invalid type", in: 42, wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got ScanInterval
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
				t.Fatalf("Scan() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSeriesCoverValueAndScan(t *testing.T) {
	t.Run("Value", func(t *testing.T) {
		v, err := SeriesCoverLast.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}
		if got, ok := v.(string); !ok || got != string(SeriesCoverLast) {
			t.Fatalf("Value() = %#v (%T), want %q (string)", v, v, SeriesCoverLast)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		want      SeriesCover
		wantError bool
	}{
		{name: "nil", in: nil, want: ""},
		{name: "bytes", in: []byte("FIRST"), want: SeriesCoverFirst},
		{name: "string", in: "FIRST_UNREAD_OR_LAST", want: SeriesCoverFirstUnreadLast},
		{name: "invalid type", in: true, wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got SeriesCover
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
				t.Fatalf("Scan() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHashTypeValueAndScan(t *testing.T) {
	t.Run("Value", func(t *testing.T) {
		v, err := HashTypeSHA256.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}
		if got, ok := v.(string); !ok || got != string(HashTypeSHA256) {
			t.Fatalf("Value() = %#v (%T), want %q (string)", v, v, HashTypeSHA256)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		want      HashType
		wantError bool
	}{
		{name: "nil", in: nil, want: ""},
		{name: "bytes", in: []byte("MD5"), want: HashTypeMD5},
		{name: "string", in: "SHA256", want: HashTypeSHA256},
		{name: "invalid type", in: 3.14, wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got HashType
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
				t.Fatalf("Scan() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLibraryValidate(t *testing.T) {
	tests := []struct {
		name string
		in   Library
		want error
	}{
		{name: "missing name", in: Library{Root: "/data"}, want: ErrLibraryNameRequired},
		{name: "missing root", in: Library{Name: "main"}, want: ErrLibraryRootRequired},
		{name: "valid", in: Library{Name: "main", Root: "/data"}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.in.Validate()
			if err != tt.want {
				t.Fatalf("Validate() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLibraryPath(t *testing.T) {
	tests := []struct {
		name string
		root string
		want string
	}{
		{name: "empty root", root: "", want: ""},
		{name: "plain path", root: "/data/library", want: "/data/library"},
		{name: "file url unchanged", root: "file:///data/library", want: "file:///data/library"},
		{name: "non-file url", root: "smb://server/share", want: "smb://server/share"},
		{name: "invalid url", root: "%gh&%ij", want: "%gh&%ij"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := Library{Root: tt.root}
			if got := l.Path(); got != tt.want {
				t.Fatalf("Path() = %q, want %q", got, tt.want)
			}
		})
	}
}
