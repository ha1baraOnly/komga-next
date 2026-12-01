package model

import (
	"reflect"
	"testing"
)

func TestBookMediaTypeFromMediaType(t *testing.T) {
	tests := []struct {
		name      string
		mediaType string
		wantNil   bool
		wantType  string
		wantProf  MediaProfile
	}{
		{
			name:      "known type pdf",
			mediaType: "application/pdf",
			wantNil:   false,
			wantType:  "application/pdf",
			wantProf:  MediaProfilePDF,
		},
		{
			name:      "unknown type",
			mediaType: "application/x-unknown",
			wantNil:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BookMediaTypeFromMediaType(tt.mediaType)
			if tt.wantNil {
				if got != nil {
					t.Fatalf("BookMediaTypeFromMediaType() = %#v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("BookMediaTypeFromMediaType() = nil, want non-nil")
			}
			if got.Type != tt.wantType || got.Profile != tt.wantProf {
				t.Fatalf("got = %#v, want Type=%q Profile=%q", *got, tt.wantType, tt.wantProf)
			}
		})
	}
}

func TestMatchingMediaProfile(t *testing.T) {
	tests := []struct {
		name    string
		profile MediaProfile
		want    []BookMediaType
	}{
		{
			name:    "divina",
			profile: MediaProfileDivina,
			want:    []BookMediaType{BookMediaTypeZIP, BookMediaTypeRARGeneric, BookMediaTypeRAR4, BookMediaTypeRAR5, BookMediaType7Z},
		},
		{
			name:    "pdf",
			profile: MediaProfilePDF,
			want:    []BookMediaType{BookMediaTypePDF},
		},
		{
			name:    "epub",
			profile: MediaProfileEPUB,
			want:    []BookMediaType{BookMediaTypeEPUB},
		},
		{
			name:    "unknown",
			profile: MediaProfile("UNKNOWN"),
			want:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MatchingMediaProfile(tt.profile)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("MatchingMediaProfile() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestMediaProfileForMediaType(t *testing.T) {
	tests := []struct {
		mediaType string
		want      MediaProfile
		wantOK    bool
	}{
		{mediaType: "application/pdf", want: MediaProfilePDF, wantOK: true},
		{mediaType: "application/epub+zip", want: MediaProfileEPUB, wantOK: true},
		{mediaType: "application/epub", want: MediaProfileEPUB, wantOK: true},
		{mediaType: "application/zip", want: MediaProfileDivina, wantOK: true},
		{mediaType: "application/vnd.comicbook+zip", want: MediaProfileDivina, wantOK: true},
		{mediaType: "application/vnd.rar", want: MediaProfileDivina, wantOK: true},
		{mediaType: "application/vnd.comicbook-rar", want: MediaProfileDivina, wantOK: true},
		{mediaType: "application/x-rar-compressed; version=5", want: MediaProfileDivina, wantOK: true},
		{mediaType: "application/x-7z-compressed", want: MediaProfileDivina, wantOK: true},
		{mediaType: "application/x-cb7", want: MediaProfileDivina, wantOK: true},
		{mediaType: "text/plain", wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.mediaType, func(t *testing.T) {
			got, ok := MediaProfileForMediaType(tt.mediaType)
			if ok != tt.wantOK || got != tt.want {
				t.Fatalf("MediaProfileForMediaType() = %q,%v want %q,%v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestMediaTypeKindChecks(t *testing.T) {
	tests := []struct {
		name      string
		mediaType MediaType
		isImage   bool
		isArchive bool
		isEbook   bool
	}{
		{name: "jpeg image", mediaType: MediaTypeJPEG, isImage: true, isArchive: false, isEbook: false},
		{name: "cbz archive", mediaType: MediaTypeCBZ, isImage: false, isArchive: true, isEbook: false},
		{name: "epub ebook", mediaType: MediaTypeEPUB, isImage: false, isArchive: false, isEbook: true},
		{name: "pdf ebook", mediaType: MediaTypePDF, isImage: false, isArchive: false, isEbook: true},
		{name: "unknown", mediaType: MediaType("application/unknown"), isImage: false, isArchive: false, isEbook: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.mediaType.IsImage(); got != tt.isImage {
				t.Fatalf("IsImage() = %v, want %v", got, tt.isImage)
			}
			if got := tt.mediaType.IsArchive(); got != tt.isArchive {
				t.Fatalf("IsArchive() = %v, want %v", got, tt.isArchive)
			}
			if got := tt.mediaType.IsEbook(); got != tt.isEbook {
				t.Fatalf("IsEbook() = %v, want %v", got, tt.isEbook)
			}
		})
	}
}

func TestMediaTypeExtension(t *testing.T) {
	tests := []struct {
		name      string
		mediaType MediaType
		want      string
	}{
		{name: "zip", mediaType: MediaTypeZIP, want: ".zip"},
		{name: "cbz", mediaType: MediaTypeCBZ, want: ".cbz"},
		{name: "rar", mediaType: MediaTypeRAR, want: ".rar"},
		{name: "rar5", mediaType: MediaTypeRAR5, want: ".rar"},
		{name: "epub", mediaType: MediaTypeEPUB, want: ".epub"},
		{name: "jpeg", mediaType: MediaTypeJPEG, want: ".jpg"},
		{name: "svg", mediaType: MediaTypeSVG, want: ".svg"},
		{name: "unknown", mediaType: MediaType("application/unknown"), want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.mediaType.Extension(); got != tt.want {
				t.Fatalf("Extension() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMediaTypeFromExtension(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     MediaType
	}{
		{name: "uppercase extension", filename: "/tmp/book.CBZ", want: MediaTypeCBZ},
		{name: "cbr maps to rar", filename: "book.cbr", want: MediaTypeRAR},
		{name: "jpeg", filename: "cover.jpeg", want: MediaTypeJPEG},
		{name: "heic", filename: "cover.heic", want: MediaTypeHEIF},
		{name: "svg", filename: "cover.svg", want: MediaTypeSVG},
		{name: "unknown", filename: "book.unknown", want: ""},
		{name: "no extension", filename: "book", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MediaTypeFromExtension(tt.filename); got != tt.want {
				t.Fatalf("MediaTypeFromExtension() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMediaTypeExtensionRoundTripForStableCases(t *testing.T) {
	types := []MediaType{
		MediaTypeZIP,
		MediaTypeCBZ,
		MediaType7Z,
		MediaTypeCB7,
		MediaTypeEPUB,
		MediaTypePDF,
		MediaTypeJPEG,
		MediaTypePNG,
		MediaTypeGIF,
		MediaTypeWEBP,
		MediaTypeAVIF,
		MediaTypeHEIF,
		MediaTypeJXL,
		MediaTypeBMP,
		MediaTypeSVG,
	}

	for _, mediaType := range types {
		t.Run(string(mediaType), func(t *testing.T) {
			ext := mediaType.Extension()
			if ext == "" {
				t.Fatalf("Extension() = empty for mediaType %q", mediaType)
			}
			got := MediaTypeFromExtension("file" + ext)
			if got != mediaType {
				t.Fatalf("MediaTypeFromExtension(file+Extension()) = %q, want %q", got, mediaType)
			}
		})
	}
}
