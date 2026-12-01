package service

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestBuildMissingFileCleanupPayload_UsesAbsoluteBookPath(t *testing.T) {
	books := []*model.Book{
		{ID: "book-1", URL: "/library/root/series/a.cbz", SeriesID: "series-1"},
	}
	existing := map[string]bool{
		"/library/root/series/a.cbz": true,
	}
	affected := make(map[string]struct{})

	missing, mediaUpdates, invalid := buildMissingFileCleanupPayload(books, existing, affected)
	if len(missing) != 0 {
		t.Fatalf("expected no missing books, got %v", missing)
	}
	if len(mediaUpdates) != 0 {
		t.Fatalf("expected no media updates, got %v", mediaUpdates)
	}
	if len(invalid) != 0 {
		t.Fatalf("expected no invalid paths, got %v", invalid)
	}
}

func TestBuildMissingFileCleanupPayload_SkipsInvalidPath(t *testing.T) {
	books := []*model.Book{
		{ID: "book-1", URL: "file:///library/root/series/a.cbz", SeriesID: "series-1"},
	}
	existing := map[string]bool{}
	affected := make(map[string]struct{})

	missing, mediaUpdates, invalid := buildMissingFileCleanupPayload(books, existing, affected)
	if len(missing) != 0 {
		t.Fatalf("expected no missing books for invalid path, got %v", missing)
	}
	if len(mediaUpdates) != 0 {
		t.Fatalf("expected no media updates for invalid path, got %v", mediaUpdates)
	}
	if len(invalid) != 1 || invalid[0] != "book-1" {
		t.Fatalf("expected invalid book id [book-1], got %v", invalid)
	}
	if len(affected) != 0 {
		t.Fatalf("expected no affected series for invalid path, got %v", affected)
	}
}

func TestBuildMissingFileCleanupPayload_SkipsInFlightFileDeletion(t *testing.T) {
	books := []*model.Book{
		{
			ID:               "book-pending",
			URL:              "/library/root/series/pending.cbz",
			SeriesID:         "series-1",
			FileDeleteStatus: model.BookFileDeleteStatusPending,
		},
		{
			ID:               "book-failed",
			URL:              "/library/root/series/failed.cbz",
			SeriesID:         "series-1",
			FileDeleteStatus: model.BookFileDeleteStatusFailed,
		},
		{
			ID:               "book-ready",
			URL:              "/library/root/series/ready.cbz",
			SeriesID:         "series-2",
			FileDeleteStatus: model.BookFileDeleteStatusNone,
		},
		{
			ID:               "book-completed",
			URL:              "/library/root/series/completed.cbz",
			SeriesID:         "series-2",
			FileDeleteStatus: model.BookFileDeleteStatusCompleted,
		},
	}
	existing := map[string]bool{} // all files missing
	affected := make(map[string]struct{})

	missing, mediaUpdates, invalid := buildMissingFileCleanupPayload(books, existing, affected)
	if len(invalid) != 0 {
		t.Fatalf("expected no invalid paths, got %v", invalid)
	}
	if len(missing) != 2 {
		t.Fatalf("expected ready+completed missing books, got %v", missing)
	}
	if missing[0] != "book-ready" || missing[1] != "book-completed" {
		t.Fatalf("unexpected missing order/ids: %v", missing)
	}
	if len(mediaUpdates) != 2 {
		t.Fatalf("expected 2 media updates, got %d", len(mediaUpdates))
	}
	if _, ok := affected["series-1"]; ok {
		t.Fatalf("in-flight series should not be marked affected: %v", affected)
	}
	if _, ok := affected["series-2"]; !ok {
		t.Fatalf("expected series-2 affected, got %v", affected)
	}
}
