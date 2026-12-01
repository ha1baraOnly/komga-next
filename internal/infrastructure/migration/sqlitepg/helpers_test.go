package sqlitepg

import (
	"encoding/json"
	"testing"
)

func TestApplyRenames(t *testing.T) {
	t.Parallel()

	input := map[string]any{
		"created_date":       "2026-01-01",
		"last_modified_date": "2026-01-02",
		"oneshot":            int64(1),
		"name":               "n",
	}
	renamed := applyRenames(input, map[string]string{
		"created_date":       "created_at",
		"last_modified_date": "updated_at",
		"oneshot":            "one_shot",
	})

	if _, ok := renamed["created_date"]; ok {
		t.Fatal("created_date should be renamed")
	}
	if _, ok := renamed["last_modified_date"]; ok {
		t.Fatal("last_modified_date should be renamed")
	}
	if _, ok := renamed["oneshot"]; ok {
		t.Fatal("oneshot should be renamed")
	}
	if renamed["created_at"] != "2026-01-01" {
		t.Fatalf("created_at=%v", renamed["created_at"])
	}
	if renamed["updated_at"] != "2026-01-02" {
		t.Fatalf("updated_at=%v", renamed["updated_at"])
	}
	if renamed["one_shot"] != int64(1) {
		t.Fatalf("one_shot=%v", renamed["one_shot"])
	}
}

func TestBuildActivityIDDeterministic(t *testing.T) {
	t.Parallel()
	row := map[string]any{
		"__rowid":    int64(1),
		"user_id":    "u1",
		"email":      "u@example.com",
		"ip":         "127.0.0.1",
		"user_agent": "ua",
		"date_time":  "2026-01-01",
		"source":     "PASSWORD",
		"api_key_id": "k1",
	}
	id1 := buildActivityID(row)
	id2 := buildActivityID(row)
	if id1 != id2 {
		t.Fatalf("ids not deterministic: %s vs %s", id1, id2)
	}
}

func TestDedupeAndSort(t *testing.T) {
	t.Parallel()
	values := []string{"b", "a", "b", "", "  ", "c"}
	got := dedupeAndSort(values)
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("len=%d want=%d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("index %d got=%q want=%q", i, got[i], want[i])
		}
	}
}

func TestDefaultColumnRenamesIncludesOneshot(t *testing.T) {
	t.Parallel()

	renames := defaultColumnRenames()
	if renames["oneshot"] != "one_shot" {
		t.Fatalf("defaultColumnRenames oneshot=%q", renames["oneshot"])
	}
}

func TestNormalizeMigratedMediaRow_FillsNullableScalars(t *testing.T) {
	t.Parallel()

	row := map[string]any{
		"status":                 nil,
		"media_type":             nil,
		"comment":                nil,
		"epub_divina_compatible": nil,
		"epub_is_kepub":          nil,
		"page_count":             nil,
		"pages":                  nil,
		"files":                  nil,
	}

	got := normalizeMigratedMediaRow(row)

	if got["status"] != "UNKNOWN" {
		t.Fatalf("status=%v", got["status"])
	}
	if got["media_type"] != "" {
		t.Fatalf("media_type=%v", got["media_type"])
	}
	if got["comment"] != "" {
		t.Fatalf("comment=%v", got["comment"])
	}
	if got["epub_divina_compatible"] != false {
		t.Fatalf("epub_divina_compatible=%v", got["epub_divina_compatible"])
	}
	if got["epub_is_kepub"] != false {
		t.Fatalf("epub_is_kepub=%v", got["epub_is_kepub"])
	}
	if got["page_count"] != int64(0) {
		t.Fatalf("page_count=%v", got["page_count"])
	}
	if string(got["pages"].([]byte)) != "[]" {
		t.Fatalf("pages=%q", string(got["pages"].([]byte)))
	}
	if string(got["files"].([]byte)) != "[]" {
		t.Fatalf("files=%q", string(got["files"].([]byte)))
	}
}

func TestNormalizeMigratedMediaRow_BackfillsPageCountFromPagesPayload(t *testing.T) {
	t.Parallel()

	pagesBytes, err := json.Marshal([]map[string]any{
		{"fileName": "p1.jpg"},
		{"fileName": "p2.jpg"},
	})
	if err != nil {
		t.Fatalf("marshal pages: %v", err)
	}

	row := map[string]any{
		"status":     "READY",
		"media_type": "application/zip",
		"page_count": int64(0),
		"pages":      pagesBytes,
		"files":      []byte("[]"),
	}

	got := normalizeMigratedMediaRow(row)
	if got["page_count"] != int64(2) {
		t.Fatalf("page_count=%v", got["page_count"])
	}
}

func TestResolveSourcePath(t *testing.T) {
	t.Parallel()

	r := &Runner{unmappedPaths: make(map[string]*unmappedPathStat)}
	tests := []struct {
		name     string
		field    string
		in       any
		required bool
		want     string
		wantErr  bool
	}{
		{name: "plain absolute path", field: "book.url", in: "/comics/J/Vol.01.cbz", required: true, want: "/comics/J/Vol.01.cbz"},
		{name: "file url encoded path", field: "book.url", in: "file:/Yuri/%5B%E6%B8%AC%E8%A9%A6%5D/Vol.01.cbz", required: true, want: "/Yuri/[測試]/Vol.01.cbz"},
		{name: "file url triple slash", field: "book.url", in: "file:///data/books/Vol.01.cbz", required: true, want: "/data/books/Vol.01.cbz"},
		{name: "file url host unc path", field: "book.url", in: "file://server/share/a.cbz", required: true, want: "//server/share/a.cbz"},
		{name: "file url windows drive", field: "book.url", in: "file:///C:/Comics/%E6%BC%AB%E7%94%BB/Vol%20(1).cbz", required: true, want: "C:/Comics/漫画/Vol (1).cbz"},
		{name: "empty optional", field: "sidecar.parent_url", in: "", required: false, want: ""},
		{name: "empty required", field: "library.root", in: "", required: true, wantErr: true},
		{name: "http url rejected", field: "book.url", in: "https://example.com/a.cbz", required: true, wantErr: true},
		{name: "relative path rejected", field: "book.url", in: "books/a.cbz", required: true, wantErr: true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.resolveSourcePath(tt.field, tt.in, tt.required)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("resolveSourcePath(%v) expected error, got nil", tt.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveSourcePath(%v) error=%v", tt.in, err)
			}
			if got != tt.want {
				t.Fatalf("resolveSourcePath(%v)=%q want=%q", tt.in, got, tt.want)
			}
		})
	}
}

func TestMarshalJSONBytesTypedNils(t *testing.T) {
	t.Parallel()

	var nilSlice []string
	if got := string(marshalJSONBytes(nilSlice)); got != "[]" {
		t.Fatalf("nil slice marshaled as %q, want []", got)
	}
	var nilMap map[string]string
	if got := string(marshalJSONBytes(nilMap)); got != "{}" {
		t.Fatalf("nil map marshaled as %q, want {}", got)
	}
}
