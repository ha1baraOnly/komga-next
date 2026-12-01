package opds

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

func TestNewFeed_DefaultFields(t *testing.T) {
	feed := NewFeed("feed-id", "Feed Title")
	if feed == nil {
		t.Fatal("expected non-nil feed")
	}

	if feed.ID != "feed-id" {
		t.Fatalf("feed ID = %q, want %q", feed.ID, "feed-id")
	}
	if feed.Title != "Feed Title" {
		t.Fatalf("feed title = %q, want %q", feed.Title, "Feed Title")
	}
	if feed.Author == nil || feed.Author.Name != "Komga Next" {
		t.Fatalf("feed author = %#v, want Komga Next", feed.Author)
	}

	if _, err := time.Parse(time.RFC3339, feed.Updated); err != nil {
		t.Fatalf("feed updated is not RFC3339: %q (%v)", feed.Updated, err)
	}

	if feed.XMLNS == "" || feed.XMLNSPSE == "" || feed.XMLNSOPDS == "" {
		t.Fatalf("expected all namespaces to be populated, got %#v", feed)
	}
}

func TestFeedAndEntryAdders(t *testing.T) {
	feed := NewFeed("id", "title")
	feed.AddLink(RelSelf, "/self", MimeTypeOPDSNav)
	if len(feed.Links) != 1 {
		t.Fatalf("feed links len = %d, want 1", len(feed.Links))
	}

	entry := NewEntry("entry-id", "Entry Title")
	if _, err := time.Parse(time.RFC3339, entry.Updated); err != nil {
		t.Fatalf("entry updated is not RFC3339: %q (%v)", entry.Updated, err)
	}

	entry.AddLink(RelSubsection, "/entry", MimeTypeOPDSAcq)
	if len(entry.Links) != 1 {
		t.Fatalf("entry links len = %d, want 1", len(entry.Links))
	}

	feed.AddEntry(entry)
	if len(feed.Entries) != 1 {
		t.Fatalf("feed entries len = %d, want 1", len(feed.Entries))
	}
}

func TestBuildCatalogRoot(t *testing.T) {
	feed := BuildCatalogRoot("http://example.com")

	if feed.ID != "http://example.com/opds/v2/catalog" {
		t.Fatalf("feed ID = %q", feed.ID)
	}
	if feed.Title != "Komga OPDS" {
		t.Fatalf("feed title = %q", feed.Title)
	}

	if !hasFeedLink(feed.Links, RelSelf, "/opds/v2/catalog", MimeTypeOPDSNav) {
		t.Fatal("expected self link")
	}
	if !hasFeedLink(feed.Links, RelStart, "/opds/v2/catalog", MimeTypeOPDSNav) {
		t.Fatal("expected start link")
	}
	if !hasFeedLink(feed.Links, RelSearch, "/opds/v2/opensearch.xml", MimeTypeOpenSearch) {
		t.Fatal("expected search link")
	}

	if len(feed.Entries) != 3 {
		t.Fatalf("entries len = %d, want 3", len(feed.Entries))
	}

	expected := map[string]string{
		"libraries":    "/opds/v2/libraries",
		"latest":       "/opds/v2/books/latest",
		"keep-reading": "/opds/v2/books/keep-reading",
	}
	for _, entry := range feed.Entries {
		href, ok := expected[entry.ID]
		if !ok {
			t.Fatalf("unexpected entry id: %s", entry.ID)
		}
		if entry.Content == nil || entry.Content.Type != "text" {
			t.Fatalf("entry %s missing text content", entry.ID)
		}
		if !hasFeedLink(entry.Links, RelSubsection, href, "") {
			t.Fatalf("entry %s missing subsection link to %s", entry.ID, href)
		}
	}
}

func TestFeedToXML(t *testing.T) {
	feed := BuildCatalogRoot("http://example.com")
	xmlBytes, err := feed.ToXML()
	if err != nil {
		t.Fatalf("ToXML returned error: %v", err)
	}

	if !strings.Contains(string(xmlBytes), "<feed") {
		t.Fatalf("unexpected xml output: %s", string(xmlBytes))
	}

	var decoded Feed
	if err := xml.Unmarshal(xmlBytes, &decoded); err != nil {
		t.Fatalf("unmarshal xml failed: %v", err)
	}
	if decoded.ID != feed.ID {
		t.Fatalf("decoded ID = %q, want %q", decoded.ID, feed.ID)
	}
}

func hasFeedLink(links []Link, rel, href, mimeType string) bool {
	for _, l := range links {
		if l.Rel == rel && l.Href == href {
			if mimeType == "" || l.Type == mimeType {
				return true
			}
		}
	}
	return false
}
