package validation

import (
	"regexp"
	"strings"

	"golang.org/x/text/cases"
	xlanguage "golang.org/x/text/language"
)

// BCP47 常用语言代码
var commonLanguages = map[string]string{
	"en":      "English",
	"en-US":   "English (United States)",
	"en-GB":   "English (United Kingdom)",
	"zh":      "Chinese",
	"zh-CN":   "Chinese (Simplified)",
	"zh-TW":   "Chinese (Traditional)",
	"zh-Hans": "Chinese (Simplified)",
	"zh-Hant": "Chinese (Traditional)",
	"ja":      "Japanese",
	"ko":      "Korean",
	"fr":      "French",
	"de":      "German",
	"es":      "Spanish",
	"it":      "Italian",
	"pt":      "Portuguese",
	"pt-BR":   "Portuguese (Brazil)",
	"ru":      "Russian",
	"ar":      "Arabic",
	"hi":      "Hindi",
	"th":      "Thai",
	"vi":      "Vietnamese",
	"id":      "Indonesian",
	"ms":      "Malay",
	"nl":      "Dutch",
	"pl":      "Polish",
	"tr":      "Turkish",
	"sv":      "Swedish",
	"no":      "Norwegian",
	"da":      "Danish",
	"fi":      "Finnish",
	"cs":      "Czech",
	"hu":      "Hungarian",
	"el":      "Greek",
	"he":      "Hebrew",
	"uk":      "Ukrainian",
	"ro":      "Romanian",
}

// BCP47 语言标签正则表达式
// 格式: language[-script][-region]
var bcp47Regex = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z]{4})?(-[a-zA-Z]{2}|-[0-9]{3})?$`)

// IsValidBCP47 验证 BCP47 语言标签
func IsValidBCP47(tag string) bool {
	if tag == "" {
		return false
	}
	return bcp47Regex.MatchString(tag)
}

// NormalizeBCP47 标准化语言标签
// language 小写, script 首字母大写, region 大写
func NormalizeBCP47(tag string) string {
	if tag == "" {
		return ""
	}

	parts := strings.Split(tag, "-")
	if len(parts) == 0 {
		return ""
	}

	var result []string

	// 语言代码小写
	result = append(result, strings.ToLower(parts[0]))

	for i := 1; i < len(parts); i++ {
		part := parts[i]
		if len(part) == 4 {
			// 脚本代码: 首字母大写
			result = append(result, cases.Title(xlanguage.Und).String(strings.ToLower(part)))
		} else if len(part) == 2 {
			// 地区代码: 大写
			result = append(result, strings.ToUpper(part))
		} else if len(part) == 3 {
			// 数字地区代码: 保持不变
			result = append(result, part)
		}
	}

	return strings.Join(result, "-")
}

// ParseBCP47 解析语言标签
func ParseBCP47(tag string) (language, script, region string) {
	if tag == "" {
		return
	}

	parts := strings.Split(tag, "-")
	if len(parts) >= 1 {
		language = strings.ToLower(parts[0])
	}

	for i := 1; i < len(parts); i++ {
		part := parts[i]
		if len(part) == 4 && script == "" {
			script = cases.Title(xlanguage.Und).String(strings.ToLower(part))
		} else if len(part) == 2 || len(part) == 3 {
			region = strings.ToUpper(part)
		}
	}
	return
}

// GetLanguageName 获取语言名称
func GetLanguageName(tag string) string {
	normalized := NormalizeBCP47(tag)
	if name, ok := commonLanguages[normalized]; ok {
		return name
	}

	// 尝试只用语言部分
	parts := strings.Split(normalized, "-")
	if len(parts) > 0 {
		if name, ok := commonLanguages[parts[0]]; ok {
			return name
		}
	}

	return normalized
}

// CommonLanguages 返回常用语言列表
func CommonLanguages() map[string]string {
	result := make(map[string]string)
	for k, v := range commonLanguages {
		result[k] = v
	}
	return result
}

// IsBlank 检查字符串是否为空或仅包含空白
func IsBlank(s string) bool {
	return strings.TrimSpace(s) == ""
}

// IsNotBlank 检查字符串是否非空且不仅包含空白
func IsNotBlank(s string) bool {
	return strings.TrimSpace(s) != ""
}

// NullOrNotBlank 检查字符串是否为 nil/空 或非空
// 用于可选字段：允许为空，但如果有值则不能仅为空白
func NullOrNotBlank(s *string) bool {
	if s == nil || *s == "" {
		return true
	}
	return IsNotBlank(*s)
}

// NullOrBCP47 检查字符串是否为 nil/空 或有效的 BCP47
func NullOrBCP47(s *string) bool {
	if s == nil || *s == "" {
		return true
	}
	return IsValidBCP47(*s)
}

// ISBN13Regex ISBN-13 正则
var ISBN13Regex = regexp.MustCompile(`^(?:978|979)\d{10}$`)

// ISBN10Regex ISBN-10 正则
var ISBN10Regex = regexp.MustCompile(`^\d{9}[\dX]$`)

// IsValidISBN 验证 ISBN
func IsValidISBN(isbn string) bool {
	clean := NormalizeISBN(isbn)

	if len(clean) == 13 {
		return ISBN13Regex.MatchString(clean) && hasValidISBN13Checksum(clean)
	}
	if len(clean) == 10 {
		return ISBN10Regex.MatchString(clean) && hasValidISBN10Checksum(clean)
	}
	return false
}

func hasValidISBN13Checksum(clean string) bool {
	sum := 0
	for i := 0; i < 12; i++ {
		digit := int(clean[i] - '0')
		if i%2 == 0 {
			sum += digit
		} else {
			sum += digit * 3
		}
	}
	check := (10 - (sum % 10)) % 10
	return int(clean[12]-'0') == check
}

func hasValidISBN10Checksum(clean string) bool {
	sum := 0
	for i := 0; i < 10; i++ {
		digit := 10
		if clean[i] != 'X' {
			digit = int(clean[i] - '0')
		}
		sum += (10 - i) * digit
	}
	return sum%11 == 0
}

// NormalizeISBN 标准化 ISBN (移除分隔符)
func NormalizeISBN(isbn string) string {
	clean := strings.ReplaceAll(isbn, "-", "")
	clean = strings.ReplaceAll(clean, " ", "")
	return strings.ToUpper(clean)
}

// NullOrISBN 检查字符串是否为 nil/空 或有效的 ISBN
func NullOrISBN(s *string) bool {
	if s == nil || *s == "" {
		return true
	}
	return IsValidISBN(*s)
}
