package dto

import (
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestJsonFeedDTOBehavior(t *testing.T) {
	home := "https://example.test"
	desc := "updates"
	feed := NewJsonFeedDTO("Komga", &home, &desc)
	if feed.Version != "https://jsonfeed.org/version/1.1" {
		t.Fatalf("unexpected feed version: %s", feed.Version)
	}
	if len(feed.Items) != 0 {
		t.Fatalf("new feed should start empty")
	}

	now := time.Date(2026, 2, 14, 12, 0, 0, 0, time.UTC)
	title := "Chapter 1"
	url := "https://example.test/ch1"
	item := NewJsonFeedItemDTO("id-1", &title, &url, &now)
	if item.Tags == nil || len(item.Tags) != 0 {
		t.Fatalf("new item should initialize tags")
	}

	item = item.WithSummary("summary").WithContentHTML("<p>content</p>").WithAuthor(&title, &url).WithKomgaExtension(true)
	if item.Summary == nil || *item.Summary != "summary" {
		t.Fatalf("summary not set")
	}
	if item.ContentHTML == nil || *item.ContentHTML != "<p>content</p>" {
		t.Fatalf("content html not set")
	}
	if item.Author == nil || item.Author.Name == nil || *item.Author.Name != title {
		t.Fatalf("author not set: %+v", item.Author)
	}
	if item.KomgaExtension == nil || !item.KomgaExtension.Read {
		t.Fatalf("komga extension not set")
	}

	feed.AddItem(item)
	if len(feed.Items) != 1 || feed.Items[0].ID != "id-1" {
		t.Fatalf("feed add item failed: %+v", feed.Items)
	}
}

func TestMiscDTOConversions(t *testing.T) {
	t.Run("book metadata update dto to patch maps optional fields", func(t *testing.T) {
		title := "new title"
		summary := "new summary"
		number := "3"
		numberSort := 3.5
		releaseDateRFC3339 := "2026-02-14T00:00:00Z"
		flag := true
		isbn := "isbn"

		req := &BookMetadataUpdateDTO{
			Title:           &title,
			TitleLock:       &flag,
			Summary:         &summary,
			SummaryLock:     &flag,
			Number:          &number,
			NumberLock:      &flag,
			NumberSort:      &numberSort,
			NumberSortLock:  &flag,
			ReleaseDate:     &releaseDateRFC3339,
			ReleaseDateLock: &flag,
			Authors:         []Author{{Name: "A", Role: "writer"}},
			AuthorsLock:     &flag,
			Tags:            []string{"tag-1"},
			TagsLock:        &flag,
			ISBN:            &isbn,
			ISBNLock:        &flag,
			Links:           []LinkDTO{{Label: "Official", URL: "https://example.test"}},
			LinksLock:       &flag,
		}

		patch := req.ToPatch()
		if patch.Title == nil || *patch.Title != "new title" || patch.NumberSort == nil || *patch.NumberSort != 3.5 {
			t.Fatalf("patch scalar fields mismatch: %+v", patch)
		}
		if patch.ReleaseDate == nil || !patch.ReleaseDate.Equal(time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("release date parse mismatch: %v", patch.ReleaseDate)
		}
		if len(patch.Authors) != 1 || patch.Authors[0].Name != "A" {
			t.Fatalf("author mapping mismatch: %+v", patch.Authors)
		}
		if len(patch.Links) != 1 || patch.Links[0].URL != "https://example.test" {
			t.Fatalf("link mapping mismatch: %+v", patch.Links)
		}

		invalidDate := "bad-date"
		req.ReleaseDate = &invalidDate
		if got := req.ToPatch(); got.ReleaseDate != nil {
			t.Fatalf("invalid date should keep releaseDate nil")
		}

		req.Authors = nil
		req.Links = nil
		got := req.ToPatch()
		if got.Authors != nil || got.Links != nil {
			t.Fatalf("nil inputs should keep optional arrays nil: %+v", got)
		}
	})

	t.Run("transient book dto conversion keeps reading-related fields", func(t *testing.T) {
		modified := time.Date(2026, 2, 14, 13, 0, 0, 0, time.UTC)
		transient := &model.TransientBook{
			ID:        "tb-1",
			Name:      "Transient",
			URL:       "/tmp/transient.cbz",
			FileSize:  3 * 1024,
			MediaType: "application/zip",
			Pages: []model.MediaPage{
				{FileName: "1.jpg", MediaType: "image/jpeg", Width: 800, Height: 1200, FileSize: 1024},
				{FileName: "2.jpg", MediaType: "image/jpeg", Width: 0, Height: 0, FileSize: 0},
			},
			Metadata: &model.TransientMetadata{Number: "2.5"},
		}

		dto := ToTransientBookDTO(transient, modified)
		if dto.Status != "READY" || dto.MediaType != "application/zip" {
			t.Fatalf("transient defaults mismatch: %+v", dto)
		}
		if len(dto.Pages) != 2 || dto.Pages[0].Number != 1 || dto.Pages[1].Number != 2 {
			t.Fatalf("page numbering mismatch: %+v", dto.Pages)
		}
		if dto.Pages[0].Width == nil || dto.Pages[0].Height == nil || dto.Pages[0].SizeBytes == nil {
			t.Fatalf("first page dimensions should be present: %+v", dto.Pages[0])
		}
		if dto.Pages[1].Width != nil || dto.Pages[1].Height != nil || dto.Pages[1].SizeBytes != nil {
			t.Fatalf("second page optional dimensions should be nil: %+v", dto.Pages[1])
		}
		if dto.Number == nil || *dto.Number != 2.5 {
			t.Fatalf("metadata number parse mismatch: %v", dto.Number)
		}
		if dto.Size == "" || dto.Pages[0].Size == "" {
			t.Fatalf("size fields should be formatted")
		}

		transient.Metadata.Number = "not-number"
		dto = ToTransientBookDTO(transient, modified)
		if dto.Number != nil {
			t.Fatalf("invalid transient number should not set Number")
		}
	})

	t.Run("format bytes boundaries", func(t *testing.T) {
		if got := formatBytes(12); got != "12 B" {
			t.Fatalf("formatBytes(12)=%s", got)
		}
		if got := formatBytes(1536); got != "1.5 KiB" {
			t.Fatalf("formatBytes(1536)=%s", got)
		}
		if got := formatBytes(5 * 1024 * 1024); got != "5.0 MiB" {
			t.Fatalf("formatBytes(5MiB)=%s", got)
		}
	})
}
