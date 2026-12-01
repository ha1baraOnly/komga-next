package webpub

import (
	"encoding/json"
	"testing"
)

func TestNewWebPubGenerator(t *testing.T) {
	gen := NewWebPubGenerator()
	if gen == nil {
		t.Fatal("Expected non-nil generator")
	}
}

func TestWebPubGenerator_GenerateDIVINAManifest(t *testing.T) {
	gen := NewWebPubGenerator()

	pages := []PageInfo{
		{URL: "/page/1", MediaType: "image/jpeg", Width: 1024, Height: 1536},
		{URL: "/page/2", MediaType: "image/jpeg", Width: 1024, Height: 1536},
	}

	manifest := gen.GenerateDIVINAManifest("book1", "Test Comic", pages)

	if manifest.Metadata.Title != "Test Comic" {
		t.Errorf("Expected 'Test Comic', got %s", manifest.Metadata.Title)
	}
	if len(manifest.ReadingOrder) != 2 {
		t.Errorf("Expected 2 items in readingOrder, got %d", len(manifest.ReadingOrder))
	}
	if manifest.Metadata.NumberOfPages != 2 {
		t.Errorf("Expected 2 pages, got %d", manifest.Metadata.NumberOfPages)
	}
}

func TestWebPubGenerator_GenerateEPUBManifest(t *testing.T) {
	gen := NewWebPubGenerator()

	chapters := []ChapterInfo{
		{URL: "/chapter/1", Title: "Chapter 1"},
		{URL: "/chapter/2", Title: "Chapter 2"},
	}

	resources := []ResourceInfo{
		{URL: "/style.css", MediaType: "text/css"},
	}

	manifest := gen.GenerateEPUBManifest("book2", "Test Book", chapters, resources)

	if manifest.Metadata.Title != "Test Book" {
		t.Errorf("Expected 'Test Book', got %s", manifest.Metadata.Title)
	}
	if len(manifest.ReadingOrder) != 2 {
		t.Errorf("Expected 2 chapters, got %d", len(manifest.ReadingOrder))
	}
	if len(manifest.Resources) != 1 {
		t.Errorf("Expected 1 resource, got %d", len(manifest.Resources))
	}
}

func TestWebPubGenerator_ToJSON(t *testing.T) {
	gen := NewWebPubGenerator()

	manifest := gen.GenerateDIVINAManifest("book1", "Test", []PageInfo{
		{URL: "/page/1", MediaType: "image/jpeg"},
	})

	jsonBytes, err := gen.ToJSON(manifest)
	if err != nil {
		t.Fatalf("ToJSON failed: %v", err)
	}

	// 验证是有效的 JSON
	var result map[string]interface{}
	if err := json.Unmarshal(jsonBytes, &result); err != nil {
		t.Errorf("Invalid JSON: %v", err)
	}
}

func TestWebPubGenerator_AddLinks(t *testing.T) {
	gen := NewWebPubGenerator()

	manifest := &WebPubManifest{
		Metadata: WebPubMetadata{Title: "Test"},
	}

	gen.AddSelfLink(manifest, "/manifest.json")
	gen.AddCoverLink(manifest, "/cover.jpg", "image/jpeg", 600, 800)

	if len(manifest.Links) != 2 {
		t.Errorf("Expected 2 links, got %d", len(manifest.Links))
	}
}

func TestWebPubGenerator_ValidateManifest(t *testing.T) {
	gen := NewWebPubGenerator()

	// 有效清单
	valid := &WebPubManifest{
		Metadata:     WebPubMetadata{Title: "Test"},
		ReadingOrder: []WebPubLink{{Href: "/page/1"}},
	}
	if err := gen.ValidateManifest(valid); err != nil {
		t.Errorf("Valid manifest should pass: %v", err)
	}

	// 缺少标题
	noTitle := &WebPubManifest{
		ReadingOrder: []WebPubLink{{Href: "/page/1"}},
	}
	if err := gen.ValidateManifest(noTitle); err == nil {
		t.Error("Should fail without title")
	}

	// 缺少阅读顺序
	noOrder := &WebPubManifest{
		Metadata: WebPubMetadata{Title: "Test"},
	}
	if err := gen.ValidateManifest(noOrder); err == nil {
		t.Error("Should fail without readingOrder")
	}
}

func TestWebPubGenerator_GenerateTOC(t *testing.T) {
	gen := NewWebPubGenerator()

	chapters := []ChapterInfo{
		{URL: "/ch1", Title: "Chapter 1"},
		{URL: "/ch2", Title: "Chapter 2"},
	}

	toc := gen.GenerateTOC(chapters)

	if len(toc) != 2 {
		t.Errorf("Expected 2 TOC items, got %d", len(toc))
	}
	if toc[0].Title != "Chapter 1" {
		t.Errorf("Expected 'Chapter 1', got %s", toc[0].Title)
	}
}
