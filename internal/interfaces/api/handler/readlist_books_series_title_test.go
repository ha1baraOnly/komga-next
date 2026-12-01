package handler

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// The read list jump menu of the webui renders "{seriesTitle} {number}: {title}" for
// each entry because a read list spans multiple series. Upstream fills seriesTitle on
// every book payload through the BookDtoDao join; the Go read list endpoints load bare
// entities, so the handler enriches the DTOs in a single batch series lookup.
func TestReadListBooksSeriesTitleEnrichment(t *testing.T) {
	t.Run("books payload carries series titles", func(t *testing.T) {
		f := newContentAuthorizationFixture(t)
		f.readLists.books[0].SeriesID = "series-a"
		f.readLists.books[1].SeriesID = "series-b"
		f.seriesSvc.series["series-a"] = &model.Series{ID: "series-a", Name: "Fallback A", Metadata: &model.SeriesMetadata{Title: "Series A"}}
		f.seriesSvc.series["series-b"] = &model.Series{ID: "series-b", Name: "Fallback B"}

		w := f.request(t, http.MethodGet, "/api/v1/readlists/mixed/books?unpaged=true", "reader", "")
		requireContentStatus(t, w, http.StatusOK)

		var page struct {
			Content []struct {
				ID          string `json:"id"`
				SeriesTitle string `json:"seriesTitle"`
			} `json:"content"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Content) != 2 {
			t.Fatalf("expected 2 books, got %+v", page.Content)
		}
		titles := map[string]string{}
		for _, b := range page.Content {
			titles[b.ID] = b.SeriesTitle
		}
		// series-a resolves through metadata title, series-b falls back to the series name.
		if titles["visible-a"] != "Series A" {
			t.Fatalf("visible-a seriesTitle wrong: %q", titles["visible-a"])
		}
		if titles["visible-b"] != "Fallback B" {
			t.Fatalf("visible-b seriesTitle wrong: %q", titles["visible-b"])
		}
	})

	t.Run("sibling payloads carry series titles", func(t *testing.T) {
		f := newContentAuthorizationFixture(t)
		f.readLists.books[0].SeriesID = "series-a"
		f.readLists.books[1].SeriesID = "series-a"
		f.seriesSvc.series["series-a"] = &model.Series{ID: "series-a", Name: "Fallback A", Metadata: &model.SeriesMetadata{Title: "Series A"}}

		for _, target := range []string{
			"/api/v1/readlists/mixed/books/visible-a/next",
			"/api/v1/readlists/mixed/books/visible-b/previous",
		} {
			w := f.request(t, http.MethodGet, target, "reader", "")
			requireContentStatus(t, w, http.StatusOK)
			var body struct {
				SeriesTitle string `json:"seriesTitle"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.SeriesTitle != "Series A" {
				t.Fatalf("%s seriesTitle wrong: %q", target, body.SeriesTitle)
			}
		}
	})
}
