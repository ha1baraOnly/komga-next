package utils

import (
	"errors"
	"testing"
)

func TestNormalizeLocalPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "empty", input: "", want: ""},
		{name: "absolute path", input: "/mnt/a/b.cbz", want: "/mnt/a/b.cbz"},
		{name: "file url rejected", input: "file:///mnt/a/b.cbz", wantErr: ErrUnsupportedPathScheme},
		{name: "unsupported scheme", input: "https://example.com/a.cbz", wantErr: ErrUnsupportedPathScheme},
		{name: "relative path", input: "data/a.cbz", wantErr: ErrPathNotAbsolute},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NormalizeLocalPath(tt.input)
			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeLocalPath(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("NormalizeLocalPath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestValidateDeletePath(t *testing.T) {
	t.Parallel()

	root := "/library/root"

	tests := []struct {
		name    string
		target  string
		want    string
		wantErr bool
	}{
		{name: "valid child file", target: "/library/root/series/a.cbz", want: "/library/root/series/a.cbz"},
		{name: "file url rejected", target: "file:///library/root/series", wantErr: true},
		{name: "reject empty", target: "", wantErr: true},
		{name: "reject fs root", target: "/", wantErr: true},
		{name: "reject library root", target: "/library/root", wantErr: true},
		{name: "reject outside", target: "/library/other/series", wantErr: true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ValidateDeletePath(tt.target, root)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if !errors.Is(err, ErrUnsafeDeletePath) {
					t.Fatalf("expected unsafe delete error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateDeletePath(%q) error = %v", tt.target, err)
			}
			if got != tt.want {
				t.Fatalf("ValidateDeletePath(%q) = %q, want %q", tt.target, got, tt.want)
			}
		})
	}
}
