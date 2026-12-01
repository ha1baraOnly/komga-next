package fonts

import (
	"strings"
	"testing"
)

func TestGenerateCSS_GroupsByStyleAndWeight(t *testing.T) {
	fonts := []FontInfo{
		{Family: "Noto", Filename: "Noto-Regular.ttf"},
		{Family: "Noto", Filename: "Noto-Italic.ttf"},
		{Family: "Noto", Filename: "Noto-Bold.otf"},
		{Family: "Noto", Filename: "Noto-BoldItalic.woff2"},
	}

	css := GenerateCSS("Noto Sans", fonts)

	if count := strings.Count(css, "@font-face"); count != 4 {
		t.Fatalf("font-face blocks = %d, want 4", count)
	}
	if !strings.Contains(css, "font-family: 'Noto Sans';") {
		t.Fatalf("css missing font-family: %s", css)
	}
	if !strings.Contains(css, "format('truetype')") {
		t.Fatalf("css missing ttf->truetype conversion: %s", css)
	}
	if !strings.Contains(css, "format('opentype')") {
		t.Fatalf("css missing otf->opentype conversion: %s", css)
	}
	if !strings.Contains(css, "font-style: italic;") {
		t.Fatalf("css missing italic style: %s", css)
	}
	if !strings.Contains(css, "font-weight: bold;") {
		t.Fatalf("css missing bold weight: %s", css)
	}
}

func TestBuildFontFaceBlock_MultipleSources(t *testing.T) {
	char := FontCharacteristics{Style: "normal", Weight: "normal"}
	block := buildFontFaceBlock("Demo", char, []FontInfo{
		{Filename: "a.ttf"},
		{Filename: "b.woff2"},
	})

	if !strings.Contains(block, "url('a.ttf') format('truetype')") {
		t.Fatalf("missing first source: %s", block)
	}
	if !strings.Contains(block, "url('b.woff2') format('woff2')") {
		t.Fatalf("missing second source: %s", block)
	}
	if !strings.Contains(block, "font-style: normal;") || !strings.Contains(block, "font-weight: normal;") {
		t.Fatalf("missing style/weight declarations: %s", block)
	}
}

func TestGetFontCharacteristics(t *testing.T) {
	tests := []struct {
		filename string
		style    string
		weight   string
	}{
		{filename: "MyFont.ttf", style: "normal", weight: "normal"},
		{filename: "MyFont-Italic.ttf", style: "italic", weight: "normal"},
		{filename: "MyFont-Bold.ttf", style: "normal", weight: "bold"},
		{filename: "MyFont-BoldItalic.ttf", style: "italic", weight: "bold"},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			got := getFontCharacteristics(tt.filename)
			if got.Style != tt.style || got.Weight != tt.weight {
				t.Fatalf("got %#v, want style=%q weight=%q", got, tt.style, tt.weight)
			}
		})
	}
}
