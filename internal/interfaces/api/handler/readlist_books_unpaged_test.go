package handler

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The edit-elements mode of the React webui relies on unpaged=true to reorder
// arbitrary positions of large read lists. Upstream supports the parameter on
// this endpoint; the Go service layer treats size<=0 as unpaged, so the handler
// must translate the query flag into the -1/-1 convention.
func TestReadListBooksUnpagedPagination(t *testing.T) {
	t.Run("unpaged=true reaches the service as -1/-1", func(t *testing.T) {
		f := newContentAuthorizationFixture(t)
		w := f.request(t, http.MethodGet, "/api/v1/readlists/mixed/books?unpaged=true", "reader", "")
		requireContentStatus(t, w, http.StatusOK)
		if !f.readLists.booksPagedSeen {
			t.Fatal("GetVisibleBooks was not called")
		}
		if f.readLists.booksPage != -1 || f.readLists.booksSize != -1 {
			t.Fatalf("unpaged flag not translated: page=%d size=%d", f.readLists.booksPage, f.readLists.booksSize)
		}

		var page struct {
			TotalElements int64 `json:"totalElements"`
			TotalPages    int   `json:"totalPages"`
			Size          int   `json:"size"`
			Pageable      struct {
				Paged   bool `json:"paged"`
				Unpaged bool `json:"unpaged"`
			} `json:"pageable"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if page.Pageable.Paged || !page.Pageable.Unpaged {
			t.Fatalf("unpaged response flags wrong: %+v", page.Pageable)
		}
		if page.TotalElements != 2 || page.TotalPages != 1 || page.Size != 2 {
			t.Fatalf("unpaged response metadata wrong: %+v", page)
		}
	})

	t.Run("default request stays paged", func(t *testing.T) {
		f := newContentAuthorizationFixture(t)
		w := f.request(t, http.MethodGet, "/api/v1/readlists/mixed/books", "reader", "")
		requireContentStatus(t, w, http.StatusOK)
		if f.readLists.booksSize != 20 || f.readLists.booksPage != 0 {
			t.Fatalf("default pagination changed: page=%d size=%d", f.readLists.booksPage, f.readLists.booksSize)
		}

		var page struct {
			Pageable struct {
				Paged   bool `json:"paged"`
				Unpaged bool `json:"unpaged"`
			} `json:"pageable"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if !page.Pageable.Paged || page.Pageable.Unpaged {
			t.Fatalf("paged response flags wrong: %+v", page.Pageable)
		}
	})
}
