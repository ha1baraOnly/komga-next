package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

var referentialV2StringRoutes = []struct {
	path     string
	contains string
}{
	{"/api/v2/authors/roles", "writer"},
	{"/api/v2/authors/names", "Author A"},
	{"/api/v2/genres", "Action"},
	{"/api/v2/sharing-labels", "label-a"},
	{"/api/v2/languages", "en"},
	{"/api/v2/publishers", "publisher-a"},
	{"/api/v2/tags", "tag-a"},
	{"/api/v2/series/release-years", "2024"},
}

func TestReferentialHandlerV2_PagedStringEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newReferentialRouter(&stubReferentialService{})

	for _, tt := range referentialV2StringRoutes {
		t.Run(tt.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
			}
			var page struct {
				Content       []string `json:"content"`
				TotalElements int64    `json:"totalElements"`
				Number        int      `json:"number"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
				t.Fatalf("expected page response: %v body=%s", err, w.Body.String())
			}
			if len(page.Content) == 0 || !strings.Contains(w.Body.String(), tt.contains) {
				t.Fatalf("expected content containing %q, got %s", tt.contains, w.Body.String())
			}
		})
	}

	t.Run("age ratings page of integers", func(t *testing.T) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v2/age-ratings", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
		}
		var page struct {
			Content []int `json:"content"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatalf("expected integer page: %v body=%s", err, w.Body.String())
		}
		if len(page.Content) != 2 || page.Content[0] != 12 {
			t.Fatalf("unexpected age ratings: %s", w.Body.String())
		}
	})
}

func TestReferentialHandlerV1_AuthorsUnpagedListParity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// Upstream parity: the deprecated V1 endpoint returns List<AuthorDto>, not a page.
	svc := &stubReferentialService{}
	router := newReferentialRouter(svc)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/authors?search=au&page=1&size=5", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	var list []struct {
		Name string `json:"name"`
		Role string `json:"role"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("v1 authors must be a plain array: %v body=%s", err, w.Body.String())
	}
	if len(list) != 1 || list[0].Name != "Author A" {
		t.Fatalf("unexpected v1 authors list: %s", w.Body.String())
	}
	if svc.lastPage != -1 || svc.lastSize != -1 {
		t.Fatalf("v1 authors must query unpaged, got page=%d size=%d", svc.lastPage, svc.lastSize)
	}
}

func TestReferentialHandlerV2_FilterResolution(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name     string
		path     string
		wantType model.FilterByEntity
		wantIDs  []string
		wantNil  bool
		wantPage int
		wantSize int
	}{
		{name: "unscoped", path: "/api/v2/genres", wantNil: true, wantPage: 0, wantSize: 20},
		{name: "multi-value collection", path: "/api/v2/genres?collection_id=c1&collection_id=c2", wantType: model.FilterByCollection, wantIDs: []string{"c1", "c2"}},
		{name: "comma-split collection", path: "/api/v2/genres?collection_id=c1,c2", wantType: model.FilterByCollection, wantIDs: []string{"c1", "c2"}},
		{name: "library priority over collection", path: "/api/v2/genres?library_id=l1&collection_id=c1", wantType: model.FilterByLibrary, wantIDs: []string{"l1"}},
		{name: "collection priority over series", path: "/api/v2/tags?collection_id=c1&series_id=s1", wantType: model.FilterByCollection, wantIDs: []string{"c1"}},
		{name: "series priority over readlist", path: "/api/v2/tags?series_id=s1&readlist_id=r1", wantType: model.FilterBySeries, wantIDs: []string{"s1"}},
		{name: "readlist accepted on tags", path: "/api/v2/tags?readlist_id=r1&readlist_id=r2", wantType: model.FilterByReadList, wantIDs: []string{"r1", "r2"}},
		{name: "series accepted on authors", path: "/api/v2/authors?series_id=s1", wantType: model.FilterBySeries, wantIDs: []string{"s1"}},
		{name: "series ignored on genres", path: "/api/v2/genres?series_id=s1", wantNil: true},
		{name: "readlist ignored on publishers", path: "/api/v2/publishers?readlist_id=r1", wantNil: true},
		{name: "readlist ignored on age ratings", path: "/api/v2/age-ratings?readlist_id=r1", wantNil: true},
		{name: "series ignored on release years", path: "/api/v2/series/release-years?series_id=s1", wantNil: true},
		{name: "unpaged authors", path: "/api/v2/authors?unpaged=true", wantNil: true, wantPage: -1, wantSize: -1},
		{name: "paged authors", path: "/api/v2/authors?page=2&size=10", wantNil: true, wantPage: 2, wantSize: 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &stubReferentialService{}
			router := newReferentialRouter(svc)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
			}
			if tt.wantNil {
				if svc.lastFilterBy != nil {
					t.Fatalf("expected nil filter, got %+v", svc.lastFilterBy)
				}
			} else {
				if svc.lastFilterBy == nil {
					t.Fatal("expected filter, got nil")
				}
				if svc.lastFilterBy.Type != tt.wantType {
					t.Fatalf("filter type=%s want %s", svc.lastFilterBy.Type, tt.wantType)
				}
				if strings.Join(svc.lastFilterBy.IDs, ",") != strings.Join(tt.wantIDs, ",") {
					t.Fatalf("filter ids=%v want %v", svc.lastFilterBy.IDs, tt.wantIDs)
				}
			}
			if tt.wantPage != 0 || tt.wantSize != 0 {
				if svc.lastPage != tt.wantPage || svc.lastSize != tt.wantSize {
					t.Fatalf("pagination page=%d size=%d want %d/%d", svc.lastPage, svc.lastSize, tt.wantPage, tt.wantSize)
				}
			}
		})
	}
}

func TestReferentialHandlerV2_TagsIncludeValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("valid include values", func(t *testing.T) {
		for _, tc := range []struct {
			raw  string
			want model.FilterTags
		}{
			{"", model.FilterTagsBoth},
			{"BOTH", model.FilterTagsBoth},
			{"SERIES", model.FilterTagsSeries},
			{"BOOK", model.FilterTagsBook},
		} {
			svc := &stubReferentialService{}
			router := newReferentialRouter(svc)
			w := httptest.NewRecorder()
			path := "/api/v2/tags"
			if tc.raw != "" {
				path += "?include=" + tc.raw
			}
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("include=%q code=%d body=%s", tc.raw, w.Code, w.Body.String())
			}
			if svc.lastInclude != tc.want {
				t.Fatalf("include=%q parsed as %s, want %s", tc.raw, svc.lastInclude, tc.want)
			}
		}
	})

	t.Run("invalid include rejected with 400", func(t *testing.T) {
		svc := &stubReferentialService{}
		router := newReferentialRouter(svc)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v2/tags?include=both", nil))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
		}
		if svc.calls != 0 {
			t.Fatal("service must not be called for invalid include")
		}
	})
}

func TestReferentialHandlerV2_NilServiceFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newReferentialRouter(nil)
	for _, tt := range referentialV2StringRoutes {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s code=%d want 503", tt.path, w.Code)
		}
	}
	for _, path := range []string{"/api/v2/age-ratings"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s code=%d want 503", path, w.Code)
		}
	}
}

func TestReferentialHandlerV2_NilValuesBecomeEmptyPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newReferentialRouter(&stubReferentialService{nilStrings: true})
	for _, tt := range referentialV2StringRoutes {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s code=%d", tt.path, w.Code)
		}
		var page struct {
			Content []string `json:"content"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatalf("%s: %v", tt.path, err)
		}
		if page.Content == nil {
			t.Fatalf("%s content must be an empty array, not null: %s", tt.path, w.Body.String())
		}
	}
}
