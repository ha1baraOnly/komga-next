package utils

import (
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// ToIndexedMap 将切片转换为索引映射
func ToIndexedMap[T any](items []T) map[int]T {
	result := make(map[int]T, len(items))
	for i, item := range items {
		result[i] = item
	}
	return result
}

// ToKeyValueMap 将切片转换为键值映射
func ToKeyValueMap[T any, K comparable](items []T, keyFunc func(T) K) map[K]T {
	result := make(map[K]T, len(items))
	for _, item := range items {
		result[keyFunc(item)] = item
	}
	return result
}

// LowerNotBlank 如果字符串非空，则转换为小写
func LowerNotBlank(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return strings.ToLower(s)
}

// IsBlank 检查字符串是否为空白
func IsBlank(s string) bool {
	return strings.TrimSpace(s) == ""
}

// IsNotBlank 检查字符串是否非空白
func IsNotBlank(s string) bool {
	return strings.TrimSpace(s) != ""
}

// StripAccents 移除字符串中的重音符号
func StripAccents(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	result, _, _ := transform.String(t, s)
	return result
}

// ToUTC 将时间转换为 UTC
func ToUTC(t time.Time) time.Time {
	return t.UTC()
}

// NowUTC 获取当前 UTC 时间
func NowUTC() time.Time {
	return time.Now().UTC()
}

// TruncateToDay 将时间截断到天
func TruncateToDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// CoalesceString 返回第一个非空字符串
func CoalesceString(values ...string) string {
	for _, v := range values {
		if IsNotBlank(v) {
			return v
		}
	}
	return ""
}

// CoalesceInt 返回第一个非零整数
func CoalesceInt(values ...int) int {
	for _, v := range values {
		if v != 0 {
			return v
		}
	}
	return 0
}

// Chunk 将切片分割成指定大小的块
func Chunk[T any](items []T, size int) [][]T {
	if size <= 0 {
		return nil
	}

	var result [][]T
	for i := 0; i < len(items); i += size {
		end := i + size
		if end > len(items) {
			end = len(items)
		}
		result = append(result, items[i:end])
	}
	return result
}

// Contains 检查切片是否包含指定元素
func Contains[T comparable](items []T, item T) bool {
	for _, v := range items {
		if v == item {
			return true
		}
	}
	return false
}

// Filter 过滤切片
func Filter[T any](items []T, predicate func(T) bool) []T {
	result := make([]T, 0)
	for _, item := range items {
		if predicate(item) {
			result = append(result, item)
		}
	}
	return result
}

// Map 映射切片
func Map[T any, R any](items []T, mapper func(T) R) []R {
	result := make([]R, len(items))
	for i, item := range items {
		result[i] = mapper(item)
	}
	return result
}

// Unique 去除切片中的重复元素
func Unique[T comparable](items []T) []T {
	seen := make(map[T]bool)
	result := make([]T, 0)
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	return result
}

// Reverse 反转切片
func Reverse[T any](items []T) []T {
	result := make([]T, len(items))
	for i, j := 0, len(items)-1; i < len(items); i, j = i+1, j-1 {
		result[i] = items[j]
	}
	return result
}

// FirstOrDefault 返回切片的第一个元素，如果为空则返回默认值
func FirstOrDefault[T any](items []T, defaultValue T) T {
	if len(items) > 0 {
		return items[0]
	}
	return defaultValue
}

// LastOrDefault 返回切片的最后一个元素，如果为空则返回默认值
func LastOrDefault[T any](items []T, defaultValue T) T {
	if len(items) > 0 {
		return items[len(items)-1]
	}
	return defaultValue
}

// StringPtr 返回字符串的指针
func StringPtr(s string) *string {
	return &s
}

// IntPtr 返回整数的指针
func IntPtr(i int) *int {
	return &i
}

// BoolPtr 返回布尔值的指针
func BoolPtr(b bool) *bool {
	return &b
}

// DereferenceString 解引用字符串指针，如果为 nil 则返回空字符串
func DereferenceString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// DereferenceInt 解引用整数指针，如果为 nil 则返回 0
func DereferenceInt(i *int) int {
	if i == nil {
		return 0
	}
	return *i
}

// DereferenceBool 解引用布尔值指针，如果为 nil 则返回 false
func DereferenceBool(b *bool) bool {
	if b == nil {
		return false
	}
	return *b
}

// RemoveExtension 移除文件扩展名
func RemoveExtension(filename string) string {
	ext := filepath.Ext(filename)
	if ext == "" {
		return filename
	}
	return strings.TrimSuffix(filename, ext)
}
