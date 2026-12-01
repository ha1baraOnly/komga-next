package archive

import (
	"archive/zip"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

func TestDecodeName(t *testing.T) {
	tests := []struct {
		name  string
		flags uint16
		input string
		want  string
	}{
		{
			name:  "UTF-8 with flag",
			flags: 0x800,
			input: "测试文件.txt",
			want:  "测试文件.txt",
		},
		{
			name:  "ASCII",
			flags: 0,
			input: "test.txt",
			want:  "test.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 创建简单的 zip.File
			zipFile := &zip.File{
				FileHeader: zip.FileHeader{
					Name:  tt.input,
					Flags: tt.flags,
				},
			}

			got := DecodeName(zipFile)
			if got != tt.want {
				t.Errorf("DecodeName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDecodeNameString(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		encoding string
		want     string
	}{
		{
			name:     "Valid UTF-8",
			input:    "测试文件.txt",
			encoding: "utf8",
			want:     "测试文件.txt",
		},
		{
			name:     "ASCII",
			input:    "test.txt",
			encoding: "utf8",
			want:     "test.txt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DecodeNameString(tt.input)
			if got != tt.want {
				t.Errorf("DecodeNameString() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTryDecodeGBK(t *testing.T) {
	// 将 "测试" 编码为 GBK
	input := "测试"
	encoded, _, err := transform.Bytes(simplifiedchinese.GBK.NewEncoder(), []byte(input))
	if err != nil {
		t.Fatalf("Failed to encode: %v", err)
	}

	got, ok := tryDecodeGBK(encoded)
	if !ok {
		t.Error("tryDecodeGBK() failed")
	}
	if got != input {
		t.Errorf("tryDecodeGBK() = %q, want %q", got, input)
	}
}

func TestTryDecodeShiftJIS(t *testing.T) {
	// 将 "テスト" 编码为 Shift-JIS
	input := "テスト"
	encoded, _, err := transform.Bytes(japanese.ShiftJIS.NewEncoder(), []byte(input))
	if err != nil {
		t.Fatalf("Failed to encode: %v", err)
	}

	got, ok := tryDecodeShiftJIS(encoded)
	if !ok {
		t.Error("tryDecodeShiftJIS() failed")
	}
	if got != input {
		t.Errorf("tryDecodeShiftJIS() = %q, want %q", got, input)
	}
}

func TestTryDecodeBig5(t *testing.T) {
	// 将 "測試" 编码为 Big5
	input := "測試"
	encoded, _, err := transform.Bytes(traditionalchinese.Big5.NewEncoder(), []byte(input))
	if err != nil {
		t.Fatalf("Failed to encode: %v", err)
	}

	got, ok := tryDecodeBig5(encoded)
	if !ok {
		t.Error("tryDecodeBig5() failed")
	}
	if got != input {
		t.Errorf("tryDecodeBig5() = %q, want %q", got, input)
	}
}

func TestValidateDecoded(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{
			name:  "Valid UTF-8",
			input: "测试",
			want:  true,
		},
		{
			name:  "With replacement character",
			input: "test\uFFFD",
			want:  false,
		},
		{
			name:  "ASCII",
			input: "test",
			want:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := validateDecoded(tt.input)
			if ok != tt.want {
				t.Errorf("validateDecoded() = %v, want %v", ok, tt.want)
			}
		})
	}
}

func TestIsNonAsciiValidUtf8(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		want  bool
	}{
		{
			name:  "Pure ASCII",
			input: []byte("test"),
			want:  false,
		},
		{
			name:  "Valid UTF-8 with non-ASCII",
			input: []byte("测试"),
			want:  true,
		},
		{
			name:  "Invalid UTF-8",
			input: []byte{0xFF, 0xFE},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isNonAsciiValidUtf8(tt.input)
			if got != tt.want {
				t.Errorf("isNonAsciiValidUtf8() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNaturalSort(t *testing.T) {
	tests := []struct {
		name string
		a    string
		b    string
		want bool
	}{
		{
			name: "Case insensitive",
			a:    "Apple",
			b:    "banana",
			want: true,
		},
		{
			name: "Numeric compare",
			a:    "page-2.jpg",
			b:    "page-10.jpg",
			want: true,
		},
		{
			name: "Reverse numeric compare",
			a:    "page-10.jpg",
			b:    "page-2.jpg",
			want: false,
		},
		{
			name: "Leading zeros",
			a:    "page-1.jpg",
			b:    "page-001.jpg",
			want: true,
		},
		{
			name: "Directory and numeric",
			a:    "chapter/9.png",
			b:    "chapter/12.png",
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NaturalSort(tt.a, tt.b)
			if got != tt.want {
				t.Errorf("NaturalSort(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}
