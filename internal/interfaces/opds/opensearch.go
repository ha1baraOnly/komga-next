package opds

import (
	"encoding/xml"
)

// OpenSearchDescription OpenSearch 搜索描述
type OpenSearchDescription struct {
	XMLName        xml.Name   `xml:"OpenSearchDescription"`
	XMLNS          string     `xml:"xmlns,attr"`
	ShortName      string     `xml:"ShortName"`
	Description    string     `xml:"Description"`
	InputEncoding  string     `xml:"InputEncoding"`
	OutputEncoding string     `xml:"OutputEncoding"`
	URL            *SearchURL `xml:"Url"`
}

// SearchURL 搜索 URL 模板
type SearchURL struct {
	Type     string `xml:"type,attr"`
	Template string `xml:"template,attr"`
}

// NewOpenSearchDescription 创建 OpenSearch 描述
func NewOpenSearchDescription(shortName, description, searchTemplate string) *OpenSearchDescription {
	return &OpenSearchDescription{
		XMLNS:          "http://a9.com/-/spec/opensearch/1.1/",
		ShortName:      shortName,
		Description:    description,
		InputEncoding:  "UTF-8",
		OutputEncoding: "UTF-8",
		URL: &SearchURL{
			Type:     "application/atom+xml;profile=opds-catalog;kind=acquisition",
			Template: searchTemplate,
		},
	}
}

// ToXML 转换为 XML
func (o *OpenSearchDescription) ToXML() ([]byte, error) {
	return xml.MarshalIndent(o, "", "  ")
}

// GenerateOPDSSearchDescription 生成 OPDS 搜索描述
func GenerateOPDSSearchDescription(baseURL string) *OpenSearchDescription {
	return NewOpenSearchDescription(
		"Komga",
		"Search for books in Komga",
		baseURL+"/opds/v2/search?q={searchTerms}",
	)
}
