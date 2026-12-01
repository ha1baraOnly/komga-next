package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestAuthorQueryParam_ParseSingleAuthor(t *testing.T) {
	parser := DefaultAuthorQueryParam

	tests := []struct {
		name     string
		input    string
		wantName string
		wantRole string
		wantNil  bool
	}{
		{
			name:     "valid author",
			input:    "John Doe,Writer",
			wantName: "John Doe",
			wantRole: "Writer",
		},
		{
			name:     "name with comma",
			input:    "Smith, John,Artist",
			wantName: "Smith, John",
			wantRole: "Artist",
		},
		{
			name:     "with whitespace",
			input:    "  Jane Doe , Colorist  ",
			wantName: "Jane Doe",
			wantRole: "Colorist",
		},
		{
			name:    "no delimiter",
			input:   "John Doe",
			wantNil: true,
		},
		{
			name:    "empty string",
			input:   "",
			wantNil: true,
		},
		{
			name:    "only delimiter",
			input:   ",",
			wantNil: true,
		},
		{
			name:    "empty name",
			input:   ",Writer",
			wantNil: true,
		},
		{
			name:    "empty role",
			input:   "John Doe,",
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.ParseSingleAuthor(tt.input)
			if tt.wantNil {
				if result != nil {
					t.Errorf("Expected nil, got %+v", result)
				}
				return
			}
			if result == nil {
				t.Fatal("Expected non-nil result")
			}
			if result.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", result.Name, tt.wantName)
			}
			if result.Role != tt.wantRole {
				t.Errorf("Role = %q, want %q", result.Role, tt.wantRole)
			}
		})
	}
}

func TestAuthorQueryParam_ParseAuthors(t *testing.T) {
	parser := DefaultAuthorQueryParam

	t.Run("multiple authors", func(t *testing.T) {
		params := []string{"John,Writer", "Jane,Artist", "Bob,Colorist"}
		result := parser.ParseAuthors(params)

		if len(result) != 3 {
			t.Fatalf("Expected 3 authors, got %d", len(result))
		}
		if result[0].Name != "John" || result[0].Role != "Writer" {
			t.Errorf("First author mismatch: %+v", result[0])
		}
		if result[1].Name != "Jane" || result[1].Role != "Artist" {
			t.Errorf("Second author mismatch: %+v", result[1])
		}
		if result[2].Name != "Bob" || result[2].Role != "Colorist" {
			t.Errorf("Third author mismatch: %+v", result[2])
		}
	})

	t.Run("empty params", func(t *testing.T) {
		result := parser.ParseAuthors([]string{})
		if result != nil {
			t.Errorf("Expected nil for empty params, got %v", result)
		}
	})

	t.Run("single empty param", func(t *testing.T) {
		result := parser.ParseAuthors([]string{""})
		if result != nil {
			t.Errorf("Expected nil for single empty param, got %v", result)
		}
	})

	t.Run("mixed valid and invalid", func(t *testing.T) {
		params := []string{"John,Writer", "Invalid", "Jane,Artist"}
		result := parser.ParseAuthors(params)

		if len(result) != 2 {
			t.Fatalf("Expected 2 valid authors, got %d", len(result))
		}
		if result[0].Name != "John" {
			t.Errorf("First author should be John, got %s", result[0].Name)
		}
		if result[1].Name != "Jane" {
			t.Errorf("Second author should be Jane, got %s", result[1].Name)
		}
	})
}

func TestAuthorQueryParam_ParseFromContext(t *testing.T) {
	parser := DefaultAuthorQueryParam

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// 创建带有查询参数的请求
	req := httptest.NewRequest(http.MethodGet, "/?author=John,Writer&author=Jane,Artist", nil)
	c.Request = req

	result := parser.ParseFromContext(c)

	if len(result) != 2 {
		t.Fatalf("Expected 2 authors, got %d", len(result))
	}
	if result[0].Name != "John" || result[0].Role != "Writer" {
		t.Errorf("First author mismatch: %+v", result[0])
	}
	if result[1].Name != "Jane" || result[1].Role != "Artist" {
		t.Errorf("Second author mismatch: %+v", result[1])
	}
}

func TestNewAuthorQueryParam(t *testing.T) {
	t.Run("custom params", func(t *testing.T) {
		parser := NewAuthorQueryParam("writer", ":")
		if parser.ParamName != "writer" {
			t.Errorf("ParamName = %q, want %q", parser.ParamName, "writer")
		}
		if parser.Delimiter != ":" {
			t.Errorf("Delimiter = %q, want %q", parser.Delimiter, ":")
		}

		result := parser.ParseSingleAuthor("John Doe:Writer")
		if result == nil {
			t.Fatal("Expected non-nil result")
		}
		if result.Name != "John Doe" || result.Role != "Writer" {
			t.Errorf("Unexpected result: %+v", result)
		}
	})

	t.Run("default values", func(t *testing.T) {
		parser := NewAuthorQueryParam("", "")
		if parser.ParamName != "author" {
			t.Errorf("Expected default param name 'author', got %q", parser.ParamName)
		}
		if parser.Delimiter != "," {
			t.Errorf("Expected default delimiter ',', got %q", parser.Delimiter)
		}
	})
}

func TestFormatAuthor(t *testing.T) {
	author := model.Author{Name: "John Doe", Role: "Writer"}
	result := FormatAuthor(author)
	expected := "John Doe,Writer"
	if result != expected {
		t.Errorf("FormatAuthor() = %q, want %q", result, expected)
	}
}

func TestFormatAuthorWithDelimiter(t *testing.T) {
	author := model.Author{Name: "John Doe", Role: "Writer"}
	result := FormatAuthorWithDelimiter(author, ":")
	expected := "John Doe:Writer"
	if result != expected {
		t.Errorf("FormatAuthorWithDelimiter() = %q, want %q", result, expected)
	}
}

func TestFormatAuthors(t *testing.T) {
	authors := []model.Author{
		{Name: "John", Role: "Writer"},
		{Name: "Jane", Role: "Artist"},
	}
	result := FormatAuthors(authors)
	if len(result) != 2 {
		t.Fatalf("Expected 2 results, got %d", len(result))
	}
	if result[0] != "John,Writer" {
		t.Errorf("First = %q, want %q", result[0], "John,Writer")
	}
	if result[1] != "Jane,Artist" {
		t.Errorf("Second = %q, want %q", result[1], "Jane,Artist")
	}
}

func TestParseAuthorsFromQuery(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/?author=Test,Role", nil)
	c.Request = req

	result := ParseAuthorsFromQuery(c)
	if len(result) != 1 {
		t.Fatalf("Expected 1 author, got %d", len(result))
	}
	if result[0].Name != "Test" || result[0].Role != "Role" {
		t.Errorf("Unexpected author: %+v", result[0])
	}
}

func TestParseAuthorString(t *testing.T) {
	result := ParseAuthorString("Test Author,Writer")
	if result == nil {
		t.Fatal("Expected non-nil result")
	}
	if result.Name != "Test Author" || result.Role != "Writer" {
		t.Errorf("Unexpected author: %+v", result)
	}
}

func TestParseAuthorStrings(t *testing.T) {
	result := ParseAuthorStrings([]string{"A,R1", "B,R2"})
	if len(result) != 2 {
		t.Fatalf("Expected 2 authors, got %d", len(result))
	}
}

func TestDelimitedPairParser_Parse(t *testing.T) {
	parser := NewDelimitedPairParser("search", ",")

	tests := []struct {
		name       string
		input      string
		wantFirst  string
		wantSecond string
		wantOk     bool
	}{
		{
			name:       "valid pair",
			input:      "value1,value2",
			wantFirst:  "value1",
			wantSecond: "value2",
			wantOk:     true,
		},
		{
			name:       "pair with spaces",
			input:      "  value1 , value2  ",
			wantFirst:  "value1",
			wantSecond: "value2",
			wantOk:     true,
		},
		{
			name:       "multiple delimiters",
			input:      "a,b,c",
			wantFirst:  "a,b",
			wantSecond: "c",
			wantOk:     true,
		},
		{
			name:   "no delimiter",
			input:  "value",
			wantOk: false,
		},
		{
			name:   "empty",
			input:  "",
			wantOk: false,
		},
		{
			name:   "only delimiter with empty values",
			input:  ",",
			wantOk: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first, second, ok := parser.Parse(tt.input)
			if ok != tt.wantOk {
				t.Errorf("ok = %v, want %v", ok, tt.wantOk)
			}
			if tt.wantOk {
				if first != tt.wantFirst {
					t.Errorf("first = %q, want %q", first, tt.wantFirst)
				}
				if second != tt.wantSecond {
					t.Errorf("second = %q, want %q", second, tt.wantSecond)
				}
			}
		})
	}
}

func TestDelimitedPairParser_ParseFromContext(t *testing.T) {
	parser := NewDelimitedPairParser("search_regex", ",")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/?search_regex=pattern,replacement", nil)
	c.Request = req

	first, second, ok := parser.ParseFromContext(c)
	if !ok {
		t.Fatal("Expected ok = true")
	}
	if first != "pattern" {
		t.Errorf("first = %q, want %q", first, "pattern")
	}
	if second != "replacement" {
		t.Errorf("second = %q, want %q", second, "replacement")
	}
}

func TestParseDelimitedPair(t *testing.T) {
	first, second, ok := ParseDelimitedPair("key:value", ":")
	if !ok {
		t.Fatal("Expected ok = true")
	}
	if first != "key" {
		t.Errorf("first = %q, want %q", first, "key")
	}
	if second != "value" {
		t.Errorf("second = %q, want %q", second, "value")
	}
}
