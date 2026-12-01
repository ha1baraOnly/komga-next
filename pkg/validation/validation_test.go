package validation

import (
	"testing"
)

func TestIsValidBCP47(t *testing.T) {
	tests := []struct {
		name     string
		tag      string
		expected bool
	}{
		{"empty", "", false},
		{"en", "en", true},
		{"en-US", "en-US", true},
		{"zh-CN", "zh-CN", true},
		{"zh-Hans", "zh-Hans", true},
		{"zh-Hans-CN", "zh-Hans-CN", true},
		{"invalid", "invalid-tag-too-long", false},
		{"ja", "ja", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsValidBCP47(tt.tag)
			if result != tt.expected {
				t.Errorf("IsValidBCP47(%q) = %v, expected %v", tt.tag, result, tt.expected)
			}
		})
	}
}

func TestNormalizeBCP47(t *testing.T) {
	tests := []struct {
		name     string
		tag      string
		expected string
	}{
		{"empty", "", ""},
		{"lowercase", "en", "en"},
		{"uppercase lang", "EN", "en"},
		{"mixed case", "EN-us", "en-US"},
		{"with script", "zh-hans-cn", "zh-Hans-CN"},
		{"with numeric region", "es-latn-419", "es-Latn-419"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NormalizeBCP47(tt.tag)
			if result != tt.expected {
				t.Errorf("NormalizeBCP47(%q) = %q, expected %q", tt.tag, result, tt.expected)
			}
		})
	}
}

func TestParseBCP47(t *testing.T) {
	tests := []struct {
		name         string
		tag          string
		wantLanguage string
		wantScript   string
		wantRegion   string
	}{
		{
			name:         "language script region",
			tag:          "zh-hans-cn",
			wantLanguage: "zh",
			wantScript:   "Hans",
			wantRegion:   "CN",
		},
		{
			name:         "language and numeric region",
			tag:          "es-419",
			wantLanguage: "es",
			wantScript:   "",
			wantRegion:   "419",
		},
		{
			name:         "mixed case language region",
			tag:          "EN-us",
			wantLanguage: "en",
			wantScript:   "",
			wantRegion:   "US",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lang, script, region := ParseBCP47(tt.tag)
			if lang != tt.wantLanguage || script != tt.wantScript || region != tt.wantRegion {
				t.Fatalf(
					"ParseBCP47(%q) = (%q, %q, %q), want (%q, %q, %q)",
					tt.tag,
					lang,
					script,
					region,
					tt.wantLanguage,
					tt.wantScript,
					tt.wantRegion,
				)
			}
		})
	}
}

func TestIsValidISBN(t *testing.T) {
	tests := []struct {
		name     string
		isbn     string
		expected bool
	}{
		{"empty", "", false},
		{"isbn13 valid", "9780306406157", true},
		{"isbn13 with dashes", "978-0-306-40615-7", true},
		{"isbn10 valid", "0306406152", true},
		{"isbn10 with X", "080442957X", true},
		{"isbn13 bad checksum", "9780306406158", false},
		{"isbn10 bad checksum", "0306406153", false},
		{"invalid", "invalid", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsValidISBN(tt.isbn)
			if result != tt.expected {
				t.Errorf("IsValidISBN(%q) = %v, expected %v", tt.isbn, result, tt.expected)
			}
		})
	}
}

func TestIsBlank(t *testing.T) {
	tests := []struct {
		s        string
		expected bool
	}{
		{"", true},
		{"  ", true},
		{"\t\n", true},
		{"hello", false},
		{" hello ", false},
	}

	for _, tt := range tests {
		if IsBlank(tt.s) != tt.expected {
			t.Errorf("IsBlank(%q) = %v, expected %v", tt.s, !tt.expected, tt.expected)
		}
	}
}

func TestGetLanguageName(t *testing.T) {
	tests := []struct {
		tag  string
		want string
	}{
		{tag: "zh-cn", want: "Chinese (Simplified)"},
		{tag: "fr-CA", want: "French"},
		{tag: "xx-YY", want: "xx-YY"},
	}

	for _, tt := range tests {
		if got := GetLanguageName(tt.tag); got != tt.want {
			t.Fatalf("GetLanguageName(%q) = %q, want %q", tt.tag, got, tt.want)
		}
	}
}

func TestCommonLanguages_ReturnsCopy(t *testing.T) {
	langs := CommonLanguages()
	langs["en"] = "mutated"

	langs2 := CommonLanguages()
	if langs2["en"] != "English" {
		t.Fatalf("CommonLanguages should return a copy, got en=%q", langs2["en"])
	}
}

func TestIsNotBlank(t *testing.T) {
	if !IsNotBlank("hello") {
		t.Fatal("IsNotBlank should return true for non-empty string")
	}
	if IsNotBlank("  ") {
		t.Fatal("IsNotBlank should return false for whitespace-only string")
	}
}

func TestNullOrNotBlank(t *testing.T) {
	blank := "   "
	value := "value"
	empty := ""

	if !NullOrNotBlank(nil) {
		t.Fatal("NullOrNotBlank(nil) should be true")
	}
	if !NullOrNotBlank(&empty) {
		t.Fatal("NullOrNotBlank(empty) should be true")
	}
	if NullOrNotBlank(&blank) {
		t.Fatal("NullOrNotBlank(whitespace) should be false")
	}
	if !NullOrNotBlank(&value) {
		t.Fatal("NullOrNotBlank(non-empty) should be true")
	}
}

func TestNullOrBCP47(t *testing.T) {
	empty := ""
	valid := "en-US"
	invalid := "invalid-tag-too-long"

	if !NullOrBCP47(nil) {
		t.Fatal("NullOrBCP47(nil) should be true")
	}
	if !NullOrBCP47(&empty) {
		t.Fatal("NullOrBCP47(empty) should be true")
	}
	if !NullOrBCP47(&valid) {
		t.Fatal("NullOrBCP47(valid) should be true")
	}
	if NullOrBCP47(&invalid) {
		t.Fatal("NullOrBCP47(invalid) should be false")
	}
}

func TestNormalizeISBNAndNullOrISBN(t *testing.T) {
	if got := NormalizeISBN("978-0-306 40615-7"); got != "9780306406157" {
		t.Fatalf("NormalizeISBN() = %q, want %q", got, "9780306406157")
	}
	if got := NormalizeISBN("012345678x"); got != "012345678X" {
		t.Fatalf("NormalizeISBN() should uppercase ISBN-10 suffix, got %q", got)
	}

	empty := ""
	valid := "978-0-306-40615-7"
	invalid := "123"

	if !NullOrISBN(nil) {
		t.Fatal("NullOrISBN(nil) should be true")
	}
	if !NullOrISBN(&empty) {
		t.Fatal("NullOrISBN(empty) should be true")
	}
	if !NullOrISBN(&valid) {
		t.Fatal("NullOrISBN(valid) should be true")
	}
	if NullOrISBN(&invalid) {
		t.Fatal("NullOrISBN(invalid) should be false")
	}
}
