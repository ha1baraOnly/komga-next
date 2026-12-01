package http

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// AuthorQueryParam 作者查询参数解析器
// 解析格式: author=name,role (如: author=John Doe,Writer)
type AuthorQueryParam struct {
	ParamName string // 参数名称，默认为 "author"
	Delimiter string // 分隔符，默认为 ","
}

// DefaultAuthorQueryParam 默认作者查询参数解析器
var DefaultAuthorQueryParam = &AuthorQueryParam{
	ParamName: "author",
	Delimiter: ",",
}

// NewAuthorQueryParam 创建作者查询参数解析器
func NewAuthorQueryParam(paramName, delimiter string) *AuthorQueryParam {
	if paramName == "" {
		paramName = "author"
	}
	if delimiter == "" {
		delimiter = ","
	}
	return &AuthorQueryParam{
		ParamName: paramName,
		Delimiter: delimiter,
	}
}

// ParseFromContext 从 Gin 上下文解析作者列表
// 支持多个 author 参数: ?author=John,Writer&author=Jane,Artist
func (p *AuthorQueryParam) ParseFromContext(c *gin.Context) []model.Author {
	params := c.QueryArray(p.ParamName)
	return p.ParseAuthors(params)
}

// ParseAuthors 解析作者参数列表
func (p *AuthorQueryParam) ParseAuthors(params []string) []model.Author {
	if len(params) == 0 {
		return nil
	}

	// 过滤空参数
	if len(params) == 1 && strings.TrimSpace(params[0]) == "" {
		return nil
	}

	var authors []model.Author
	for _, param := range params {
		author := p.ParseSingleAuthor(param)
		if author != nil {
			authors = append(authors, *author)
		}
	}

	return authors
}

// ParseSingleAuthor 解析单个作者参数
// 格式: name,role
// 如果没有分隔符，返回 nil
func (p *AuthorQueryParam) ParseSingleAuthor(source string) *model.Author {
	source = strings.TrimSpace(source)
	if source == "" || !strings.Contains(source, p.Delimiter) {
		return nil
	}

	// 从最后一个分隔符拆分 (支持名称中包含分隔符)
	lastDelimIdx := strings.LastIndex(source, p.Delimiter)
	name := strings.TrimSpace(source[:lastDelimIdx])
	role := strings.TrimSpace(source[lastDelimIdx+len(p.Delimiter):])

	if name == "" || role == "" {
		return nil
	}

	return &model.Author{
		Name: name,
		Role: role,
	}
}

// ParseAuthorsFromQuery 快捷函数：从 Gin 上下文解析作者
func ParseAuthorsFromQuery(c *gin.Context) []model.Author {
	return DefaultAuthorQueryParam.ParseFromContext(c)
}

// ParseAuthorString 快捷函数：解析单个作者字符串
func ParseAuthorString(source string) *model.Author {
	return DefaultAuthorQueryParam.ParseSingleAuthor(source)
}

// ParseAuthorStrings 快捷函数：解析作者字符串列表
func ParseAuthorStrings(sources []string) []model.Author {
	return DefaultAuthorQueryParam.ParseAuthors(sources)
}

// FormatAuthor 将作者格式化为查询参数字符串
func FormatAuthor(author model.Author) string {
	return FormatAuthorWithDelimiter(author, ",")
}

// FormatAuthorWithDelimiter 使用指定分隔符格式化作者
func FormatAuthorWithDelimiter(author model.Author, delimiter string) string {
	return author.Name + delimiter + author.Role
}

// FormatAuthors 将作者列表格式化为查询参数值列表
func FormatAuthors(authors []model.Author) []string {
	result := make([]string, len(authors))
	for i, author := range authors {
		result[i] = FormatAuthor(author)
	}
	return result
}

// DelimitedPairParser 分隔符对解析器
// 解析格式: key,value (用于旧的 search_regex 参数，已废弃)
type DelimitedPairParser struct {
	ParamName string
	Delimiter string
}

// NewDelimitedPairParser 创建分隔符对解析器
func NewDelimitedPairParser(paramName, delimiter string) *DelimitedPairParser {
	if delimiter == "" {
		delimiter = ","
	}
	return &DelimitedPairParser{
		ParamName: paramName,
		Delimiter: delimiter,
	}
}

// ParseFromContext 从 Gin 上下文解析分隔符对
func (p *DelimitedPairParser) ParseFromContext(c *gin.Context) (string, string, bool) {
	param := c.Query(p.ParamName)
	return p.Parse(param)
}

// Parse 解析分隔符对
// 返回 (first, second, ok)
func (p *DelimitedPairParser) Parse(source string) (string, string, bool) {
	source = strings.TrimSpace(source)
	if source == "" || !strings.Contains(source, p.Delimiter) {
		return "", "", false
	}

	// 从最后一个分隔符拆分
	lastDelimIdx := strings.LastIndex(source, p.Delimiter)
	first := strings.TrimSpace(source[:lastDelimIdx])
	second := strings.TrimSpace(source[lastDelimIdx+len(p.Delimiter):])

	if first == "" && second == "" {
		return "", "", false
	}

	return first, second, true
}

// ParseDelimitedPair 快捷函数：解析分隔符对
func ParseDelimitedPair(source, delimiter string) (string, string, bool) {
	parser := NewDelimitedPairParser("", delimiter)
	return parser.Parse(source)
}
