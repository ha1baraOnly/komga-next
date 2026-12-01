package opds

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestNewFeedGenerator(t *testing.T) {
	gen := NewFeedGenerator()
	if gen == nil {
		t.Fatal("Expected non-nil generator")
	}
}

func TestFeedGenerator_GenerateNavigationFeed(t *testing.T) {
	gen := NewFeedGenerator()

	entries := []NavigationEntry{
		{Title: "Libraries", ID: "nav:libraries", Href: "/opds/v1/libraries", Description: "Browse libraries"},
		{Title: "Series", ID: "nav:series", Href: "/opds/v1/series", Description: "Browse series"},
	}

	feed := gen.GenerateNavigationFeed("Komga OPDS", "komga:root", entries)

	if feed.Title != "Komga OPDS" {
		t.Errorf("Expected 'Komga OPDS', got %s", feed.Title)
	}
	if len(feed.Entries) != 2 {
		t.Errorf("Expected 2 entries, got %d", len(feed.Entries))
	}
	if feed.XMLNS != "http://www.w3.org/2005/Atom" {
		t.Error("XMLNS should be Atom namespace")
	}
}

func TestFeedGenerator_GenerateAcquisitionFeed(t *testing.T) {
	gen := NewFeedGenerator()

	books := []BookEntry{
		{
			ID:            "book1",
			Title:         "Test Book",
			Summary:       "A test book",
			Authors:       []string{"Author 1"},
			DownloadHref:  "/opds/v1/books/book1/file",
			ThumbnailHref: "/opds/v1/books/book1/thumbnail",
			MediaType:     "application/zip",
		},
	}

	feed := gen.GenerateAcquisitionFeed("All Books", "books:all", books)

	if feed.Title != "All Books" {
		t.Errorf("Expected 'All Books', got %s", feed.Title)
	}
	if len(feed.Entries) != 1 {
		t.Fatalf("Expected 1 entry, got %d", len(feed.Entries))
	}

	entry := feed.Entries[0]
	if entry.Title != "Test Book" {
		t.Errorf("Expected 'Test Book', got %s", entry.Title)
	}
	if len(entry.Authors) != 1 {
		t.Errorf("Expected 1 author, got %d", len(entry.Authors))
	}

	// 应该有 2 个链接（下载 + 缩略图）
	if len(entry.Links) != 2 {
		t.Errorf("Expected 2 links, got %d", len(entry.Links))
	}
}

func TestFeedGenerator_ToXML(t *testing.T) {
	gen := NewFeedGenerator()

	feed := gen.GenerateNavigationFeed("Test", "test:id", []NavigationEntry{})

	xmlBytes, err := gen.ToXML(feed)
	if err != nil {
		t.Fatalf("ToXML failed: %v", err)
	}

	// 验证是有效的 XML
	var result Feed
	if err := xml.Unmarshal(xmlBytes, &result); err != nil {
		t.Errorf("Invalid XML: %v", err)
	}

	xmlStr := string(xmlBytes)
	if !strings.Contains(xmlStr, "<feed") {
		t.Error("Should contain feed element")
	}
}

func TestFeedGenerator_GenerateSearchFeed(t *testing.T) {
	gen := NewFeedGenerator()

	books := []BookEntry{
		{ID: "book1", Title: "Result 1"},
	}

	feed := gen.GenerateSearchFeed("test query", books)

	if !strings.Contains(feed.Title, "Search:") {
		t.Error("Title should contain 'Search:'")
	}
	if !strings.Contains(feed.ID, "search:") {
		t.Error("ID should contain 'search:'")
	}
}

func TestFeedGenerator_AddPaginationLinks(t *testing.T) {
	gen := NewFeedGenerator()

	feed := &Feed{}

	// 第一页
	gen.AddPaginationLinks(feed, 1, 3, "/books")
	hasNext := false
	for _, link := range feed.Links {
		if link.Rel == "next" {
			hasNext = true
		}
	}
	if !hasNext {
		t.Error("First page should have next link")
	}

	// 中间页
	feed = &Feed{}
	gen.AddPaginationLinks(feed, 2, 3, "/books")
	hasPrev := false
	hasNext = false
	for _, link := range feed.Links {
		if link.Rel == "previous" {
			hasPrev = true
		}
		if link.Rel == "next" {
			hasNext = true
		}
	}
	if !hasPrev || !hasNext {
		t.Error("Middle page should have both links")
	}
}

func TestNewOPDSController(t *testing.T) {
	ctrl := NewOPDSController()
	if ctrl == nil {
		t.Fatal("Expected non-nil controller")
	}
	if ctrl.feedGenerator == nil {
		t.Error("Feed generator should be initialized")
	}
}
