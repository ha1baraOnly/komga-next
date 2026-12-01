package opds

import (
	"strings"
	"testing"
)

func TestNewOpenSearchDescription(t *testing.T) {
	osd := NewOpenSearchDescription("Test", "Test Search", "/search?q={searchTerms}")

	if osd.ShortName != "Test" {
		t.Errorf("Expected 'Test', got %s", osd.ShortName)
	}
	if osd.Description != "Test Search" {
		t.Errorf("Expected 'Test Search', got %s", osd.Description)
	}
	if osd.InputEncoding != "UTF-8" {
		t.Error("Input encoding should be UTF-8")
	}
}

func TestOpenSearchDescription_ToXML(t *testing.T) {
	osd := NewOpenSearchDescription("Komga", "Search Komga", "/opds/v1/search?query={searchTerms}")

	xmlBytes, err := osd.ToXML()
	if err != nil {
		t.Fatalf("ToXML failed: %v", err)
	}

	xmlStr := string(xmlBytes)

	if !strings.Contains(xmlStr, "OpenSearchDescription") {
		t.Error("Should contain OpenSearchDescription")
	}
	if !strings.Contains(xmlStr, "Komga") {
		t.Error("Should contain short name")
	}
	if !strings.Contains(xmlStr, "{searchTerms}") {
		t.Error("Should contain search template")
	}
}

func TestGenerateOPDSSearchDescription(t *testing.T) {
	osd := GenerateOPDSSearchDescription("http://localhost:8080")

	if osd.ShortName != "Komga" {
		t.Errorf("Expected 'Komga', got %s", osd.ShortName)
	}
	if !strings.Contains(osd.URL.Template, "http://localhost:8080") {
		t.Error("Template should contain base URL")
	}
	if osd.URL.Template != "http://localhost:8080/opds/v2/search?q={searchTerms}" {
		t.Fatalf("Template = %q", osd.URL.Template)
	}
}
