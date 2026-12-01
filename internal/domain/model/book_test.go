package model

import "testing"

func TestBookPath(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "empty url", url: "", want: ""},
		{name: "plain path", url: "/books/one.cbz", want: "/books/one.cbz"},
		{name: "file url unchanged", url: "file:///books/one.cbz", want: "file:///books/one.cbz"},
		{name: "http url", url: "https://example.com/book.cbz", want: "https://example.com/book.cbz"},
		{name: "invalid url", url: "%gh&%ij", want: "%gh&%ij"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := Book{URL: tt.url}
			if got := b.Path(); got != tt.want {
				t.Fatalf("Path() = %q, want %q", got, tt.want)
			}
		})
	}
}
