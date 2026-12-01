package middleware

import (
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// BracketParamsMiddleware 方括号参数过滤器中间件
// 将 ids[]=1&ids[]=2 格式的参数转换为 ids 参数
// 使得 c.QueryArray("ids") 可以同时获取 ids 和 ids[] 的值
func BracketParamsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 解析原始查询字符串
		rawQuery := c.Request.URL.RawQuery
		if rawQuery == "" {
			c.Next()
			return
		}

		// 解析查询参数
		originalValues, err := url.ParseQuery(rawQuery)
		if err != nil {
			c.Next()
			return
		}

		// 检查是否有方括号参数
		hasBracketParams := false
		for key := range originalValues {
			if strings.HasSuffix(key, "[]") {
				hasBracketParams = true
				break
			}
		}

		if !hasBracketParams {
			c.Next()
			return
		}

		// 合并方括号参数和非方括号参数
		mergedValues := MergeBracketParams(originalValues)

		// 重建查询字符串
		c.Request.URL.RawQuery = mergedValues.Encode()

		c.Next()
	}
}

// MergeBracketParams 合并方括号参数
// 将 key[] 的值合并到 key
func MergeBracketParams(values url.Values) url.Values {
	merged := make(url.Values)

	// 按照无方括号的名称分组
	grouped := make(map[string][]string)
	for key, vals := range values {
		normalizedKey := strings.TrimSuffix(key, "[]")
		grouped[normalizedKey] = append(grouped[normalizedKey], vals...)
	}

	// 添加到结果
	for key, vals := range grouped {
		merged[key] = vals
	}

	return merged
}

// NormalizeBracketParam 规范化单个参数名
// 移除末尾的 []
func NormalizeBracketParam(paramName string) string {
	return strings.TrimSuffix(paramName, "[]")
}

// GetQueryArrayMerged 获取合并后的查询参数数组
// 同时支持 key 和 key[] 格式
func GetQueryArrayMerged(c *gin.Context, key string) []string {
	normalizedKey := NormalizeBracketParam(key)

	// 获取两种格式的值
	regularValues := c.QueryArray(normalizedKey)
	bracketValues := c.QueryArray(normalizedKey + "[]")

	// 合并结果
	if len(regularValues) == 0 && len(bracketValues) == 0 {
		return nil
	}

	result := make([]string, 0, len(regularValues)+len(bracketValues))
	result = append(result, regularValues...)
	result = append(result, bracketValues...)

	return result
}

// GetQueryMerged 获取合并后的单个查询参数
// 如果有多个值，以逗号连接
func GetQueryMerged(c *gin.Context, key string) string {
	values := GetQueryArrayMerged(c, key)
	if len(values) == 0 {
		return ""
	}
	return strings.Join(values, ",")
}

// BracketParamsWrapper 为 url.Values 提供方括号参数处理的包装器
type BracketParamsWrapper struct {
	values url.Values
}

// NewBracketParamsWrapper 创建包装器
func NewBracketParamsWrapper(values url.Values) *BracketParamsWrapper {
	return &BracketParamsWrapper{values: values}
}

// Get 获取参数值
// 同时检查 key 和 key[]
func (w *BracketParamsWrapper) Get(key string) string {
	normalizedKey := NormalizeBracketParam(key)

	// 先检查普通形式
	if val := w.values.Get(normalizedKey); val != "" {
		return val
	}

	// 再检查方括号形式
	if val := w.values.Get(normalizedKey + "[]"); val != "" {
		return val
	}

	return ""
}

// GetArray 获取参数数组
// 合并 key 和 key[] 的值
func (w *BracketParamsWrapper) GetArray(key string) []string {
	normalizedKey := NormalizeBracketParam(key)

	regularValues := w.values[normalizedKey]
	bracketValues := w.values[normalizedKey+"[]"]

	if len(regularValues) == 0 && len(bracketValues) == 0 {
		return nil
	}

	result := make([]string, 0, len(regularValues)+len(bracketValues))
	result = append(result, regularValues...)
	result = append(result, bracketValues...)

	return result
}

// GetParameterNames 获取所有参数名（规范化后，去重）
func (w *BracketParamsWrapper) GetParameterNames() []string {
	nameSet := make(map[string]struct{})
	for key := range w.values {
		normalizedKey := NormalizeBracketParam(key)
		nameSet[normalizedKey] = struct{}{}
	}

	names := make([]string, 0, len(nameSet))
	for name := range nameSet {
		names = append(names, name)
	}

	return names
}

// GetMergedValues 获取所有合并后的参数
func (w *BracketParamsWrapper) GetMergedValues() url.Values {
	return MergeBracketParams(w.values)
}
