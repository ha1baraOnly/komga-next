package dto

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestToMediaDTO_MediaProfileMapping(t *testing.T) {
	tests := []struct {
		name      string
		mediaType string
		want      string
	}{
		{name: "zip", mediaType: "application/zip", want: "DIVINA"},
		{name: "comicbook zip", mediaType: "application/vnd.comicbook+zip", want: "DIVINA"},
		{name: "rar", mediaType: "application/x-rar-compressed", want: "DIVINA"},
		{name: "comicbook rar", mediaType: "application/vnd.comicbook+rar", want: "DIVINA"},
		{name: "7z", mediaType: "application/x-7z-compressed", want: "DIVINA"},
		{name: "cb7", mediaType: "application/x-cb7-compressed", want: "DIVINA"},
		{name: "epub", mediaType: "application/epub+zip", want: "EPUB"},
		{name: "pdf", mediaType: "application/pdf", want: "PDF"},
		{name: "other", mediaType: "image/jpeg", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ToMediaDTO(&model.Media{
				Status:    model.MediaStatusReady,
				MediaType: tt.mediaType,
				PageCount: 9,
			})
			if got.MediaProfile != tt.want {
				t.Fatalf("MediaProfile=%q, want=%q", got.MediaProfile, tt.want)
			}
		})
	}
}

func TestToMediaDTO_NilMedia(t *testing.T) {
	got := ToMediaDTO(nil)
	if got.Status != string(model.MediaStatusUnknown) {
		t.Fatalf("Status=%q, want=%q", got.Status, model.MediaStatusUnknown)
	}
	if got.PagesCount != 0 {
		t.Fatalf("PagesCount=%d, want=0", got.PagesCount)
	}
}
