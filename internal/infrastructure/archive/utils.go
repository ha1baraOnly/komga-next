package archive

import (
	"archive/zip"
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

// DecodeName 解码归档文件名，支持多种 CJK 编码
// 支持的编码：UTF-8、GBK（简体中文）、Shift-JIS（日文）、Big5（繁体中文）
//
// 解码策略：
// 1. 对于 ZIP 文件，检查 UTF-8 flag (0x800)
// 2. 如果没有 UTF-8 flag，尝试从 CP437 反向转换获取原始字节
// 3. 依次尝试：UTF-8 → GBK → Shift-JIS → Big5
// 4. 返回第一个成功解码且无替换字符的结果
func DecodeName(f *zip.File) string {
	// 如果设置了 UTF-8 flag，文件名已经是 UTF-8
	if f.Flags&0x800 != 0 {
		return f.Name
	}

	// Go 的 zip reader 默认将非 UTF-8 文件名解释为 CP437
	// 需要反向转换以获取原始字节，然后尝试不同的编码
	rawBytes, err := charmap.CodePage437.NewEncoder().Bytes([]byte(f.Name))
	if err != nil {
		// CP437 编码失败（例如字符不在 CP437 字符集中）
		// 文件名可能已经是混合状态，直接使用 f.Name 的字节
		rawBytes = []byte(f.Name)
	}

	// 1. 尝试将原始字节作为 UTF-8（某些 ZIP 缺少 flag 但使用 UTF-8）
	if isNonAsciiValidUtf8(rawBytes) {
		return string(rawBytes)
	}

	// 2. 尝试 GBK/GB18030（简体中文 - 最常见）
	if decoded, ok := tryDecodeGBK(rawBytes); ok {
		return decoded
	}

	// 3. 尝试 Shift-JIS（日文）
	if decoded, ok := tryDecodeShiftJIS(rawBytes); ok {
		return decoded
	}

	// 4. 尝试 Big5（繁体中文）
	if decoded, ok := tryDecodeBig5(rawBytes); ok {
		return decoded
	}

	// 回退到原始文件名
	return f.Name
}

// DecodeNameString 解码字符串形式的文件名（用于非 ZIP 格式）
// 适用于 RAR、7z 等格式，这些格式通常已经正确处理了编码
func DecodeNameString(name string) string {
	// 如果已经是有效的 UTF-8，直接返回
	if utf8.ValidString(name) {
		return name
	}

	// 尝试各种编码
	rawBytes := []byte(name)

	if decoded, ok := tryDecodeGBK(rawBytes); ok {
		return decoded
	}

	if decoded, ok := tryDecodeShiftJIS(rawBytes); ok {
		return decoded
	}

	if decoded, ok := tryDecodeBig5(rawBytes); ok {
		return decoded
	}

	return name
}

// tryDecodeGBK 尝试将字节解码为 GBK/GB18030
func tryDecodeGBK(b []byte) (string, bool) {
	decoder := simplifiedchinese.GBK.NewDecoder()
	decoded, _, err := transform.Bytes(decoder, b)
	if err != nil {
		return "", false
	}
	return validateDecoded(string(decoded))
}

// tryDecodeShiftJIS 尝试将字节解码为 Shift-JIS
func tryDecodeShiftJIS(b []byte) (string, bool) {
	decoder := japanese.ShiftJIS.NewDecoder()
	decoded, _, err := transform.Bytes(decoder, b)
	if err != nil {
		return "", false
	}
	return validateDecoded(string(decoded))
}

// tryDecodeBig5 尝试将字节解码为 Big5
func tryDecodeBig5(b []byte) (string, bool) {
	decoder := traditionalchinese.Big5.NewDecoder()
	decoded, _, err := transform.Bytes(decoder, b)
	if err != nil {
		return "", false
	}
	return validateDecoded(string(decoded))
}

// validateDecoded 验证解码后的字符串是否有效
// 检查是否为有效的 UTF-8 且不包含替换字符
func validateDecoded(s string) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	// 检查替换字符，如果有说明解码有问题
	if strings.ContainsRune(s, '\uFFFD') {
		return "", false
	}
	return s, true
}

// isNonAsciiValidUtf8 检查字节是否为非 ASCII 的有效 UTF-8
func isNonAsciiValidUtf8(b []byte) bool {
	// 如果是纯 ASCII，返回 false（不需要特殊处理）
	hasNonAscii := false
	for _, ch := range b {
		if ch > 127 {
			hasNonAscii = true
			break
		}
	}
	if !hasNonAscii {
		return false
	}
	// 检查是否为有效的 UTF-8
	return utf8.Valid(b)
}

// NaturalSort 自然排序比较函数
// 用于对文件名进行排序，不区分大小写，并将连续数字按数值比较。
//
// 示例：
//   - 1.jpg < 2.jpg < 10.jpg
//   - page-1 < page-02 < page-10
func NaturalSort(a, b string) bool {
	return naturalCompare(strings.ToLower(a), strings.ToLower(b)) < 0
}

// naturalCompare 比较两个字符串的自然排序顺序。
// 返回值：
//   - < 0: a < b
//   - = 0: a == b
//   - > 0: a > b
func naturalCompare(a, b string) int {
	aTokens := tokenizeNatural(a)
	bTokens := tokenizeNatural(b)

	for i := 0; i < min(len(aTokens), len(bTokens)); i++ {
		aTok := aTokens[i]
		bTok := bTokens[i]

		// 数字段优先按数值比较
		if aTok.isDigit && bTok.isDigit {
			if cmp := compareNumericToken(aTok.value, bTok.value); cmp != 0 {
				return cmp
			}
			continue
		}

		// 非数字段，按字符串比较
		if cmp := strings.Compare(aTok.value, bTok.value); cmp != 0 {
			return cmp
		}

		// 同文本但 token 类型不同，数字优先
		if aTok.isDigit != bTok.isDigit {
			if aTok.isDigit {
				return -1
			}
			return 1
		}
	}

	// 前缀相同，短者优先
	if cmp := cmp.Compare(len(aTokens), len(bTokens)); cmp != 0 {
		return cmp
	}

	// token 完全一致时，按原字符串比较确保稳定
	return strings.Compare(a, b)
}

type naturalToken struct {
	value   string
	isDigit bool
}

func tokenizeNatural(s string) []naturalToken {
	if s == "" {
		return nil
	}

	r := []rune(s)
	tokens := make([]naturalToken, 0, len(r))

	start := 0
	currentIsDigit := unicode.IsDigit(r[0])

	for i := 1; i < len(r); i++ {
		isDigit := unicode.IsDigit(r[i])
		if isDigit == currentIsDigit {
			continue
		}

		tokens = append(tokens, naturalToken{value: string(r[start:i]), isDigit: currentIsDigit})
		start = i
		currentIsDigit = isDigit
	}

	tokens = append(tokens, naturalToken{value: string(r[start:]), isDigit: currentIsDigit})
	return tokens
}

func compareNumericToken(a, b string) int {
	aRunes := []rune(a)
	bRunes := []rune(b)

	aTrim := trimLeadingZeros(aRunes)
	bTrim := trimLeadingZeros(bRunes)

	// 先比较有效位长度
	if cmp := cmp.Compare(len(aTrim), len(bTrim)); cmp != 0 {
		return cmp
	}

	// 长度一致按字典序比较（等价于数值比较）
	if cmp := slices.Compare(aTrim, bTrim); cmp != 0 {
		return cmp
	}

	// 数值相同，保留前导零少的在前，保证 1 < 01 < 001
	if cmp := cmp.Compare(len(aRunes), len(bRunes)); cmp != 0 {
		return cmp
	}

	// 完全一致
	return 0
}

func trimLeadingZeros(r []rune) []rune {
	i := 0
	for i < len(r) && r[i] == '0' {
		i++
	}
	if i == len(r) {
		return []rune{'0'}
	}
	return r[i:]
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
