package archive

import (
	"archive/zip"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDecodeName_AdditionalBranches(t *testing.T) {
	t.Run("cp437 encode error falls back to raw utf8 bytes", func(t *testing.T) {
		f := &zip.File{
			FileHeader: zip.FileHeader{
				Name:  "测试.txt",
				Flags: 0,
			},
		}

		assert.Equal(t, "测试.txt", DecodeName(f))
	})

	t.Run("decode via gbk path", func(t *testing.T) {
		// bytes: 81 ad -> gbk-only in current decoder behavior
		raw := string([]byte{0x81, 0xad})
		f := &zip.File{FileHeader: zip.FileHeader{Name: raw, Flags: 0}}
		assert.Equal(t, "伃", DecodeName(f))
	})

	t.Run("decode via shift-jis path", func(t *testing.T) {
		// bytes: 00 a1 -> shift-jis-only in current decoder behavior
		raw := string([]byte{0x00, 0xa1})
		f := &zip.File{FileHeader: zip.FileHeader{Name: raw, Flags: 0}}
		assert.Equal(t, "\x00｡", DecodeName(f))
	})

	t.Run("decode via big5 path", func(t *testing.T) {
		// bytes: a2 e4 -> big5-only in current decoder behavior
		raw := string([]byte{0xa2, 0xe4})
		f := &zip.File{FileHeader: zip.FileHeader{Name: raw, Flags: 0}}
		assert.Equal(t, "Ｖ", DecodeName(f))
	})

	t.Run("fallback to original name when all decoders fail", func(t *testing.T) {
		// bytes: 00 81 -> fail GBK/Shift-JIS/Big5 decode+validate
		raw := string([]byte{0x00, 0x81})
		f := &zip.File{FileHeader: zip.FileHeader{Name: raw, Flags: 0}}
		assert.Equal(t, raw, DecodeName(f))
	})
}

func TestDecodeNameString_AdditionalBranches(t *testing.T) {
	t.Run("decode gbk invalid utf8 string", func(t *testing.T) {
		assert.Equal(t, "伃", DecodeNameString(string([]byte{0x81, 0xad})))
	})

	t.Run("decode shift-jis invalid utf8 string", func(t *testing.T) {
		assert.Equal(t, "\x00｡", DecodeNameString(string([]byte{0x00, 0xa1})))
	})

	t.Run("decode big5 invalid utf8 string", func(t *testing.T) {
		assert.Equal(t, "Ｖ", DecodeNameString(string([]byte{0xa2, 0xe4})))
	})

	t.Run("all decoders fail returns original", func(t *testing.T) {
		raw := string([]byte{0x00, 0x81})
		assert.Equal(t, raw, DecodeNameString(raw))
	})
}

func TestDecodeHelpers_ErrorPaths(t *testing.T) {
	_, ok := tryDecodeGBK([]byte{0x81})
	assert.False(t, ok)

	_, ok = tryDecodeShiftJIS([]byte{0x81})
	assert.False(t, ok)

	_, ok = tryDecodeBig5([]byte{0x81})
	assert.False(t, ok)

	_, ok = validateDecoded(string([]byte{0xff, 0xfe}))
	assert.False(t, ok)
}

func TestNaturalSortInternalHelpers(t *testing.T) {
	assert.Nil(t, tokenizeNatural(""))

	assert.Equal(t, []naturalToken{
		{value: "ab", isDigit: false},
		{value: "12", isDigit: true},
		{value: "cd", isDigit: false},
	}, tokenizeNatural("ab12cd"))

	assert.Less(t, naturalCompare("1a", "a1"), 0, "digit token should sort before non-digit token when token text equal")
	assert.Less(t, naturalCompare("abc", "abc1"), 0, "shorter token sequence first")
	assert.Equal(t, 0, naturalCompare("same", "same"))

	assert.Less(t, compareNumericToken("9", "10"), 0)
	assert.Greater(t, compareNumericToken("11", "2"), 0)
	assert.Less(t, compareNumericToken("01", "001"), 0)
	assert.Equal(t, 0, compareNumericToken("001", "001"))

	assert.Equal(t, []rune{'0'}, trimLeadingZeros([]rune("0000")))
	assert.Equal(t, []rune("12"), trimLeadingZeros([]rune("0012")))

	assert.Equal(t, 1, min(1, 2))
	assert.Equal(t, 2, min(4, 2))
}
