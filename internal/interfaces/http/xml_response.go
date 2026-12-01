package http

import (
	"encoding/xml"
	"net/http"

	"github.com/gin-gonic/gin"
)

// XMLDeclaration XML 声明
const XMLDeclaration = `<?xml version="1.0" encoding="UTF-8"?>`

// XMLResponse XML 响应辅助工具
type XMLResponse struct {
	ContentType string
}

// DefaultXMLResponse 默认 XML 响应工具
var DefaultXMLResponse = &XMLResponse{
	ContentType: "application/xml; charset=utf-8",
}

// AtomXMLResponse Atom Feed XML 响应工具
var AtomXMLResponse = &XMLResponse{
	ContentType: "application/atom+xml; charset=utf-8",
}

// OpenSearchXMLResponse OpenSearch XML 响应工具
var OpenSearchXMLResponse = &XMLResponse{
	ContentType: "application/opensearchdescription+xml; charset=utf-8",
}

// Render 响应 XML 内容
func (r *XMLResponse) Render(c *gin.Context, code int, data interface{}) {
	c.Header("Content-Type", r.ContentType)

	// 获取 XML 数据
	var xmlData []byte
	var err error

	// 先序列化为带缩进的 XML
	xmlData, err = xml.MarshalIndent(data, "", "  ")
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	// 添加 XML 声明
	fullXML := XMLDeclaration + "\n" + string(xmlData)

	c.String(code, fullXML)
}

// RenderWithDeclaration 响应带 XML 声明的内容
func (r *XMLResponse) RenderWithDeclaration(c *gin.Context, code int, data interface{}) {
	r.Render(c, code, data)
}

// RenderRaw 响应原始 XML 字符串（用于已经序列化的数据）
func (r *XMLResponse) RenderRaw(c *gin.Context, code int, xmlData string) {
	c.Header("Content-Type", r.ContentType)
	c.String(code, xmlData)
}

// RenderBytes 响应原始 XML 字节（用于已经序列化的数据）
func (r *XMLResponse) RenderBytes(c *gin.Context, code int, xmlData []byte) {
	c.Header("Content-Type", r.ContentType)
	c.Data(code, r.ContentType, xmlData)
}

// MarshalXML 将数据序列化为 XML 字节（不包含声明）
func MarshalXML(data interface{}) ([]byte, error) {
	return xml.MarshalIndent(data, "", "  ")
}

// MarshalXMLWithDeclaration 将数据序列化为带 XML 声明的字节
func MarshalXMLWithDeclaration(data interface{}) ([]byte, error) {
	xmlData, err := xml.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil, err
	}

	return []byte(XMLDeclaration + "\n" + string(xmlData)), nil
}

// UnmarshalXML 将 XML 字节反序列化为结构体
func UnmarshalXML(data []byte, v interface{}) error {
	return xml.Unmarshal(data, v)
}

// ResponseXML 快捷方法：响应 XML（使用默认配置）
func ResponseXML(c *gin.Context, code int, data interface{}) {
	DefaultXMLResponse.Render(c, code, data)
}

// ResponseAtomXML 快捷方法：响应 Atom XML
func ResponseAtomXML(c *gin.Context, code int, data interface{}) {
	AtomXMLResponse.Render(c, code, data)
}

// ResponseOpenSearchXML 快捷方法：响应 OpenSearch XML
func ResponseOpenSearchXML(c *gin.Context, code int, data interface{}) {
	OpenSearchXMLResponse.Render(c, code, data)
}

// XMLContentTypes 常用 XML 内容类型
var XMLContentTypes = struct {
	XML        string
	Atom       string
	OpenSearch string
	RSS        string
}{
	XML:        "application/xml; charset=utf-8",
	Atom:       "application/atom+xml; charset=utf-8",
	OpenSearch: "application/opensearchdescription+xml; charset=utf-8",
	RSS:        "application/rss+xml; charset=utf-8",
}

// NewXMLResponse 创建自定义 XML 响应工具
func NewXMLResponse(contentType string) *XMLResponse {
	return &XMLResponse{
		ContentType: contentType,
	}
}

// XMLRenderer Gin render.Render 接口实现
// 用于 c.Render() 方法
type XMLRenderer struct {
	Data interface{}
}

// Render 实现 render.Render 接口
func (r XMLRenderer) Render(w http.ResponseWriter) error {
	r.WriteContentType(w)

	xmlData, err := MarshalXMLWithDeclaration(r.Data)
	if err != nil {
		return err
	}

	_, err = w.Write(xmlData)
	return err
}

// WriteContentType 实现 render.Render 接口
func (r XMLRenderer) WriteContentType(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
}

// AtomXMLRenderer Atom Feed 专用渲染器
type AtomXMLRenderer struct {
	Data interface{}
}

// Render 实现 render.Render 接口
func (r AtomXMLRenderer) Render(w http.ResponseWriter) error {
	r.WriteContentType(w)

	xmlData, err := MarshalXMLWithDeclaration(r.Data)
	if err != nil {
		return err
	}

	_, err = w.Write(xmlData)
	return err
}

// WriteContentType 实现 render.Render 接口
func (r AtomXMLRenderer) WriteContentType(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
}
