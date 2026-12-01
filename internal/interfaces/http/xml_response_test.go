package http

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// 测试用结构体
type TestXMLData struct {
	XMLName xml.Name `xml:"testData"`
	Name    string   `xml:"name"`
	Value   int      `xml:"value"`
}

func TestXMLResponse_Render(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	data := TestXMLData{Name: "test", Value: 123}
	DefaultXMLResponse.Render(c, http.StatusOK, data)

	// 检查状态码
	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}

	// 检查 Content-Type
	contentType := w.Header().Get("Content-Type")
	if contentType != "application/xml; charset=utf-8" {
		t.Errorf("Expected Content-Type 'application/xml; charset=utf-8', got %q", contentType)
	}

	// 检查 XML 声明
	body := w.Body.String()
	if !strings.HasPrefix(body, XMLDeclaration) {
		t.Errorf("Expected XML declaration at start, got: %s", body[:50])
	}

	// 检查 XML 内容包含数据
	if !strings.Contains(body, "<name>test</name>") {
		t.Errorf("Expected <name>test</name> in body, got: %s", body)
	}
	if !strings.Contains(body, "<value>123</value>") {
		t.Errorf("Expected <value>123</value> in body, got: %s", body)
	}
}

func TestAtomXMLResponse_Render(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	data := TestXMLData{Name: "atom", Value: 456}
	AtomXMLResponse.Render(c, http.StatusOK, data)

	// 检查 Content-Type
	contentType := w.Header().Get("Content-Type")
	if contentType != "application/atom+xml; charset=utf-8" {
		t.Errorf("Expected Content-Type 'application/atom+xml; charset=utf-8', got %q", contentType)
	}
}

func TestOpenSearchXMLResponse_Render(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	data := TestXMLData{Name: "opensearch", Value: 789}
	OpenSearchXMLResponse.Render(c, http.StatusOK, data)

	// 检查 Content-Type
	contentType := w.Header().Get("Content-Type")
	if contentType != "application/opensearchdescription+xml; charset=utf-8" {
		t.Errorf("Expected Content-Type 'application/opensearchdescription+xml; charset=utf-8', got %q", contentType)
	}
}

func TestXMLResponse_RenderRaw(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	rawXML := `<?xml version="1.0"?><data>raw content</data>`
	DefaultXMLResponse.RenderRaw(c, http.StatusOK, rawXML)

	// 检查 Content-Type
	contentType := w.Header().Get("Content-Type")
	if contentType != "application/xml; charset=utf-8" {
		t.Errorf("Expected Content-Type 'application/xml; charset=utf-8', got %q", contentType)
	}

	// 检查 body
	body := w.Body.String()
	if body != rawXML {
		t.Errorf("Expected raw XML, got: %s", body)
	}
}

func TestXMLResponse_RenderBytes(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	rawXML := []byte(`<?xml version="1.0"?><data>bytes content</data>`)
	DefaultXMLResponse.RenderBytes(c, http.StatusOK, rawXML)

	// 检查 body
	body := w.Body.Bytes()
	if string(body) != string(rawXML) {
		t.Errorf("Expected raw XML bytes, got: %s", body)
	}
}

func TestMarshalXML(t *testing.T) {
	data := TestXMLData{Name: "marshal", Value: 42}

	xmlBytes, err := MarshalXML(data)
	if err != nil {
		t.Fatalf("MarshalXML failed: %v", err)
	}

	result := string(xmlBytes)
	if strings.HasPrefix(result, XMLDeclaration) {
		t.Error("MarshalXML should not include XML declaration")
	}
	if !strings.Contains(result, "<testData>") {
		t.Errorf("Expected <testData> element, got: %s", result)
	}
}

func TestMarshalXMLWithDeclaration(t *testing.T) {
	data := TestXMLData{Name: "declare", Value: 99}

	xmlBytes, err := MarshalXMLWithDeclaration(data)
	if err != nil {
		t.Fatalf("MarshalXMLWithDeclaration failed: %v", err)
	}

	result := string(xmlBytes)
	if !strings.HasPrefix(result, XMLDeclaration) {
		t.Error("MarshalXMLWithDeclaration should include XML declaration")
	}
}

func TestUnmarshalXML(t *testing.T) {
	xmlData := []byte(`<testData><name>unmarshal</name><value>77</value></testData>`)

	var result TestXMLData
	err := UnmarshalXML(xmlData, &result)
	if err != nil {
		t.Fatalf("UnmarshalXML failed: %v", err)
	}

	if result.Name != "unmarshal" {
		t.Errorf("Expected name 'unmarshal', got %q", result.Name)
	}
	if result.Value != 77 {
		t.Errorf("Expected value 77, got %d", result.Value)
	}
}

func TestResponseXML(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	data := TestXMLData{Name: "shortcut", Value: 1}
	ResponseXML(c, http.StatusOK, data)

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/xml; charset=utf-8" {
		t.Errorf("Expected Content-Type 'application/xml; charset=utf-8', got %q", contentType)
	}
}

func TestResponseAtomXML(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	data := TestXMLData{Name: "atom-shortcut", Value: 2}
	ResponseAtomXML(c, http.StatusOK, data)

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/atom+xml; charset=utf-8" {
		t.Errorf("Expected Content-Type 'application/atom+xml; charset=utf-8', got %q", contentType)
	}
}

func TestResponseOpenSearchXML(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	data := TestXMLData{Name: "opensearch-shortcut", Value: 3}
	ResponseOpenSearchXML(c, http.StatusOK, data)

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/opensearchdescription+xml; charset=utf-8" {
		t.Errorf("Expected Content-Type 'application/opensearchdescription+xml; charset=utf-8', got %q", contentType)
	}
}

func TestNewXMLResponse(t *testing.T) {
	customType := "application/custom+xml"
	resp := NewXMLResponse(customType)

	if resp.ContentType != customType {
		t.Errorf("Expected ContentType %q, got %q", customType, resp.ContentType)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	data := TestXMLData{Name: "custom", Value: 10}
	resp.Render(c, http.StatusOK, data)

	contentType := w.Header().Get("Content-Type")
	if contentType != customType {
		t.Errorf("Expected Content-Type %q, got %q", customType, contentType)
	}
}

func TestXMLContentTypes(t *testing.T) {
	if XMLContentTypes.XML != "application/xml; charset=utf-8" {
		t.Error("XML content type mismatch")
	}
	if XMLContentTypes.Atom != "application/atom+xml; charset=utf-8" {
		t.Error("Atom content type mismatch")
	}
	if XMLContentTypes.OpenSearch != "application/opensearchdescription+xml; charset=utf-8" {
		t.Error("OpenSearch content type mismatch")
	}
	if XMLContentTypes.RSS != "application/rss+xml; charset=utf-8" {
		t.Error("RSS content type mismatch")
	}
}

func TestXMLRenderer_Render(t *testing.T) {
	data := TestXMLData{Name: "renderer", Value: 100}
	renderer := XMLRenderer{Data: data}

	w := httptest.NewRecorder()
	err := renderer.Render(w)
	if err != nil {
		t.Fatalf("XMLRenderer.Render failed: %v", err)
	}

	body := w.Body.String()
	if !strings.HasPrefix(body, XMLDeclaration) {
		t.Error("XMLRenderer should include XML declaration")
	}
	if !strings.Contains(body, "<name>renderer</name>") {
		t.Errorf("Expected <name>renderer</name> in body, got: %s", body)
	}
}

func TestXMLRenderer_WriteContentType(t *testing.T) {
	renderer := XMLRenderer{}
	w := httptest.NewRecorder()

	renderer.WriteContentType(w)

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/xml; charset=utf-8" {
		t.Errorf("Expected Content-Type 'application/xml; charset=utf-8', got %q", contentType)
	}
}

func TestAtomXMLRenderer_Render(t *testing.T) {
	data := TestXMLData{Name: "atom-renderer", Value: 200}
	renderer := AtomXMLRenderer{Data: data}

	w := httptest.NewRecorder()
	err := renderer.Render(w)
	if err != nil {
		t.Fatalf("AtomXMLRenderer.Render failed: %v", err)
	}

	body := w.Body.String()
	if !strings.HasPrefix(body, XMLDeclaration) {
		t.Error("AtomXMLRenderer should include XML declaration")
	}
}

func TestAtomXMLRenderer_WriteContentType(t *testing.T) {
	renderer := AtomXMLRenderer{}
	w := httptest.NewRecorder()

	renderer.WriteContentType(w)

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/atom+xml; charset=utf-8" {
		t.Errorf("Expected Content-Type 'application/atom+xml; charset=utf-8', got %q", contentType)
	}
}
