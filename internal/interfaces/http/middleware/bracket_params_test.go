package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestBracketParamsMiddleware_Basic(t *testing.T) {
	router := gin.New()
	router.Use(BracketParamsMiddleware())

	var capturedValues []string

	router.GET("/test", func(c *gin.Context) {
		capturedValues = c.QueryArray("ids")
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test?ids[]=1&ids[]=2&ids[]=3", nil)
	router.ServeHTTP(w, req)

	if len(capturedValues) != 3 {
		t.Fatalf("Expected 3 values, got %d: %v", len(capturedValues), capturedValues)
	}
	if capturedValues[0] != "1" || capturedValues[1] != "2" || capturedValues[2] != "3" {
		t.Errorf("Unexpected values: %v", capturedValues)
	}
}

func TestBracketParamsMiddleware_MixedFormats(t *testing.T) {
	router := gin.New()
	router.Use(BracketParamsMiddleware())

	var capturedValues []string

	router.GET("/test", func(c *gin.Context) {
		capturedValues = c.QueryArray("ids")
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	// 混合使用带括号和不带括号的参数
	req := httptest.NewRequest("GET", "/test?ids=a&ids[]=b&ids[]=c", nil)
	router.ServeHTTP(w, req)

	if len(capturedValues) != 3 {
		t.Fatalf("Expected 3 values, got %d: %v", len(capturedValues), capturedValues)
	}
}

func TestBracketParamsMiddleware_NoBrackets(t *testing.T) {
	router := gin.New()
	router.Use(BracketParamsMiddleware())

	var capturedValues []string

	router.GET("/test", func(c *gin.Context) {
		capturedValues = c.QueryArray("ids")
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test?ids=1&ids=2", nil)
	router.ServeHTTP(w, req)

	if len(capturedValues) != 2 {
		t.Fatalf("Expected 2 values, got %d", len(capturedValues))
	}
}

func TestBracketParamsMiddleware_EmptyQuery(t *testing.T) {
	router := gin.New()
	router.Use(BracketParamsMiddleware())

	called := false

	router.GET("/test", func(c *gin.Context) {
		called = true
		c.String(http.StatusOK, "ok")
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	router.ServeHTTP(w, req)

	if !called {
		t.Error("Handler should have been called")
	}
}

func TestMergeBracketParams(t *testing.T) {
	tests := []struct {
		name     string
		input    url.Values
		expected map[string][]string
	}{
		{
			name: "bracket params only",
			input: url.Values{
				"ids[]": []string{"1", "2", "3"},
			},
			expected: map[string][]string{
				"ids": {"1", "2", "3"},
			},
		},
		{
			name: "regular params only",
			input: url.Values{
				"ids": []string{"1", "2"},
			},
			expected: map[string][]string{
				"ids": {"1", "2"},
			},
		},
		{
			name: "mixed params",
			input: url.Values{
				"ids":   []string{"a"},
				"ids[]": []string{"b", "c"},
			},
			expected: map[string][]string{
				"ids": {"a", "b", "c"},
			},
		},
		{
			name: "multiple different params",
			input: url.Values{
				"ids[]":   []string{"1"},
				"names[]": []string{"john"},
				"regular": []string{"value"},
				"mixed":   []string{"a"},
				"mixed[]": []string{"b"},
			},
			expected: map[string][]string{
				"ids":     {"1"},
				"names":   {"john"},
				"regular": {"value"},
				"mixed":   {"a", "b"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MergeBracketParams(tt.input)

			for key, expectedVals := range tt.expected {
				gotVals := result[key]
				if len(gotVals) != len(expectedVals) {
					t.Errorf("Key %q: expected %d values, got %d", key, len(expectedVals), len(gotVals))
					continue
				}
				// 值可能顺序不同，检查是否包含所有期望的值
				for _, expected := range expectedVals {
					found := false
					for _, got := range gotVals {
						if got == expected {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("Key %q: expected value %q not found in %v", key, expected, gotVals)
					}
				}
			}
		})
	}
}

func TestNormalizeBracketParam(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"ids[]", "ids"},
		{"ids", "ids"},
		{"names[]", "names"},
		{"[]", ""},
		{"", ""},
		{"a[][]", "a[]"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := NormalizeBracketParam(tt.input)
			if result != tt.expected {
				t.Errorf("NormalizeBracketParam(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestGetQueryArrayMerged(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// 模拟请求
	req := httptest.NewRequest("GET", "/?ids=a&ids[]=b&ids[]=c", nil)
	c.Request = req

	result := GetQueryArrayMerged(c, "ids")

	if len(result) != 3 {
		t.Fatalf("Expected 3 values, got %d: %v", len(result), result)
	}
}

func TestGetQueryMerged(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	req := httptest.NewRequest("GET", "/?tag=a&tag[]=b", nil)
	c.Request = req

	result := GetQueryMerged(c, "tag")

	if result != "a,b" {
		t.Errorf("Expected 'a,b', got %q", result)
	}
}

func TestBracketParamsWrapper_Get(t *testing.T) {
	values := url.Values{
		"regular":   []string{"value1"},
		"bracket[]": []string{"value2"},
	}

	wrapper := NewBracketParamsWrapper(values)

	if got := wrapper.Get("regular"); got != "value1" {
		t.Errorf("Get('regular') = %q, want %q", got, "value1")
	}

	if got := wrapper.Get("bracket"); got != "value2" {
		t.Errorf("Get('bracket') = %q, want %q", got, "value2")
	}

	if got := wrapper.Get("bracket[]"); got != "value2" {
		t.Errorf("Get('bracket[]') = %q, want %q", got, "value2")
	}

	if got := wrapper.Get("missing"); got != "" {
		t.Errorf("Get('missing') = %q, want empty", got)
	}
}

func TestBracketParamsWrapper_GetArray(t *testing.T) {
	values := url.Values{
		"ids":   []string{"a"},
		"ids[]": []string{"b", "c"},
	}

	wrapper := NewBracketParamsWrapper(values)

	result := wrapper.GetArray("ids")
	if len(result) != 3 {
		t.Fatalf("Expected 3 values, got %d", len(result))
	}

	// 使用 bracket 形式也应该工作
	result2 := wrapper.GetArray("ids[]")
	if len(result2) != 3 {
		t.Fatalf("Expected 3 values for ids[], got %d", len(result2))
	}
}

func TestBracketParamsWrapper_GetParameterNames(t *testing.T) {
	values := url.Values{
		"ids":     []string{"1"},
		"ids[]":   []string{"2"},
		"names[]": []string{"john"},
		"regular": []string{"value"},
	}

	wrapper := NewBracketParamsWrapper(values)
	names := wrapper.GetParameterNames()

	if len(names) != 3 {
		t.Errorf("Expected 3 unique names, got %d: %v", len(names), names)
	}

	// 检查是否包含预期的名称
	nameSet := make(map[string]bool)
	for _, name := range names {
		nameSet[name] = true
	}

	if !nameSet["ids"] {
		t.Error("Missing 'ids' in names")
	}
	if !nameSet["names"] {
		t.Error("Missing 'names' in names")
	}
	if !nameSet["regular"] {
		t.Error("Missing 'regular' in names")
	}
}

func TestBracketParamsWrapper_GetMergedValues(t *testing.T) {
	values := url.Values{
		"ids":   []string{"a"},
		"ids[]": []string{"b"},
	}

	wrapper := NewBracketParamsWrapper(values)
	merged := wrapper.GetMergedValues()

	if _, ok := merged["ids[]"]; ok {
		t.Error("Merged values should not contain bracket key")
	}

	if len(merged["ids"]) != 2 {
		t.Errorf("Expected 2 values for 'ids', got %d", len(merged["ids"]))
	}
}
