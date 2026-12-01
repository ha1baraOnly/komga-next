package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

type thumbnailAccessRow struct {
	Kind, Owner, Path string
	Selected          bool
}

type thumbnailAccessUpload struct {
	Kind, Owner, MediaType string
	Bytes                  []byte
	Selected, Argument     bool
	Size                   int64
}

// This fake implements the owner-required service contract and records actual
// file I/O so a transport regression cannot return or mutate another owner.
type thumbnailAccessService struct {
	service.ThumbnailService
	t              *testing.T
	dir            string
	rows           map[string]thumbnailAccessRow
	calls          int
	reads          int
	writes         int
	deletes        int
	selections     int
	atomicDeletes  int
	events         int
	uploads        []thumbnailAccessUpload
	err            error
	coverMemberIDs []string
	coverUser      string
}

func newThumbnailAccessService(t *testing.T) *thumbnailAccessService {
	t.Helper()
	s := &thumbnailAccessService{t: t, dir: t.TempDir(), rows: map[string]thumbnailAccessRow{}}
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		for _, owner := range []string{"owner-a", "owner-b"} {
			for _, suffix := range []string{"selected", "other"} {
				id := kind + "-" + owner + "-" + suffix
				path := filepath.Join(s.dir, id+".png")
				if err := os.WriteFile(path, []byte("bytes-"+id), 0o600); err != nil {
					t.Fatal(err)
				}
				s.rows[id] = thumbnailAccessRow{Kind: kind, Owner: owner, Path: path, Selected: suffix == "selected"}
			}
		}
	}
	return s
}

func (s *thumbnailAccessService) read(kind, owner, id string) ([]byte, string, error) {
	s.calls++
	if s.err != nil {
		return nil, "", s.err
	}
	row, exists := s.rows[id]
	if !exists || row.Kind != kind || row.Owner != owner {
		return nil, "", model.ErrThumbnailNotFound
	}
	s.reads++
	data, err := os.ReadFile(row.Path)
	return data, "image/png", err
}

func (s *thumbnailAccessService) selected(kind, owner string) ([]byte, string, error) {
	for id, row := range s.rows {
		if row.Kind == kind && row.Owner == owner && row.Selected {
			return s.read(kind, owner, id)
		}
	}
	s.calls++
	return nil, "", model.ErrThumbnailNotFound
}

func (s *thumbnailAccessService) list(kind, owner string) []string {
	s.calls++
	var ids []string
	for id, row := range s.rows {
		if row.Kind == kind && row.Owner == owner {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s *thumbnailAccessService) remove(kind, owner, id string) error {
	s.calls++
	if s.err != nil {
		return s.err
	}
	row, exists := s.rows[id]
	if !exists || row.Kind != kind || row.Owner != owner {
		return model.ErrThumbnailNotFound
	}
	if err := os.Remove(row.Path); err != nil {
		return err
	}
	delete(s.rows, id)
	s.deletes++
	s.events++
	return nil
}

func (s *thumbnailAccessService) selectID(kind, owner, id string) error {
	s.calls++
	if s.err != nil {
		return s.err
	}
	row, exists := s.rows[id]
	if !exists || row.Kind != kind || row.Owner != owner {
		return model.ErrThumbnailNotFound
	}
	for key, candidate := range s.rows {
		if candidate.Kind == kind && candidate.Owner == owner {
			candidate.Selected = key == id
			s.rows[key] = candidate
		}
	}
	s.selections++
	s.events++
	return nil
}

func (s *thumbnailAccessService) add(upload thumbnailAccessUpload) (string, error) {
	s.calls++
	s.uploads = append(s.uploads, upload)
	if s.err != nil {
		return "", s.err
	}
	id := fmt.Sprintf("%s-%s-upload-%d", upload.Kind, upload.Owner, len(s.uploads))
	path := filepath.Join(s.dir, id+".png")
	if err := os.WriteFile(path, upload.Bytes, 0o600); err != nil {
		return "", err
	}
	s.rows[id] = thumbnailAccessRow{Kind: upload.Kind, Owner: upload.Owner, Path: path, Selected: upload.Selected}
	s.writes++
	s.events++
	return id, nil
}

func (s *thumbnailAccessService) GetBookThumbnail(ctx context.Context, owner string) ([]byte, string, error) {
	return s.selected("books", owner)
}

func (s *thumbnailAccessService) GetSeriesThumbnail(ctx context.Context, owner, userID string) ([]byte, string, error) {
	s.coverUser = userID
	return s.selected("series", owner)
}

func (s *thumbnailAccessService) GetCollectionThumbnail(ctx context.Context, visible *model.SeriesCollection, userID string) ([]byte, string, error) {
	s.coverMemberIDs, s.coverUser = visible.SeriesIDs, userID
	return s.selected("collections", visible.ID)
}

func (s *thumbnailAccessService) GetReadListThumbnail(ctx context.Context, visible *model.ReadList) ([]byte, string, error) {
	s.coverMemberIDs = visible.BookIDs
	return s.selected("readlists", visible.ID)
}

func (s *thumbnailAccessService) GetBookThumbnailByID(ctx context.Context, owner, id string) ([]byte, string, error) {
	return s.read("books", owner, id)
}

func (s *thumbnailAccessService) GetSeriesThumbnailByID(ctx context.Context, owner, id string) ([]byte, string, error) {
	return s.read("series", owner, id)
}

func (s *thumbnailAccessService) GetCollectionThumbnailByID(ctx context.Context, owner, id string) ([]byte, string, error) {
	return s.read("collections", owner, id)
}

func (s *thumbnailAccessService) GetReadListThumbnailByID(ctx context.Context, owner, id string) ([]byte, string, error) {
	return s.read("readlists", owner, id)
}

func (s *thumbnailAccessService) GetBookThumbnails(ctx context.Context, owner string) ([]*model.ThumbnailBook, error) {
	result := []*model.ThumbnailBook{}
	for _, id := range s.list("books", owner) {
		result = append(result, &model.ThumbnailBook{ID: id, BookID: owner, Selected: s.rows[id].Selected})
	}
	return result, s.err
}

func (s *thumbnailAccessService) GetSeriesThumbnails(ctx context.Context, owner string) ([]*model.ThumbnailSeries, error) {
	result := []*model.ThumbnailSeries{}
	for _, id := range s.list("series", owner) {
		result = append(result, &model.ThumbnailSeries{ID: id, SeriesID: owner, Selected: s.rows[id].Selected})
	}
	return result, s.err
}

func (s *thumbnailAccessService) GetCollectionThumbnails(ctx context.Context, owner string) ([]*model.ThumbnailCollection, error) {
	result := []*model.ThumbnailCollection{}
	for _, id := range s.list("collections", owner) {
		result = append(result, &model.ThumbnailCollection{ID: id, CollectionID: owner, Selected: s.rows[id].Selected})
	}
	return result, s.err
}

func (s *thumbnailAccessService) GetReadListThumbnails(ctx context.Context, owner string) ([]*model.ThumbnailReadList, error) {
	result := []*model.ThumbnailReadList{}
	for _, id := range s.list("readlists", owner) {
		result = append(result, &model.ThumbnailReadList{ID: id, ReadListID: owner, Selected: s.rows[id].Selected})
	}
	return result, s.err
}

func (s *thumbnailAccessService) DeleteBookThumbnail(ctx context.Context, owner, id string) error {
	return s.remove("books", owner, id)
}

func (s *thumbnailAccessService) DeleteSeriesThumbnail(ctx context.Context, owner, id string) error {
	return s.remove("series", owner, id)
}

func (s *thumbnailAccessService) DeleteCollectionThumbnail(ctx context.Context, owner, id string) error {
	return s.remove("collections", owner, id)
}

func (s *thumbnailAccessService) DeleteReadListThumbnail(ctx context.Context, owner, id string) error {
	return s.remove("readlists", owner, id)
}

func (s *thumbnailAccessService) deleteSelectedKind(kind, owner string) error {
	s.atomicDeletes++
	for id, row := range s.rows {
		if row.Kind == kind && row.Owner == owner && row.Selected {
			return s.remove(kind, owner, id)
		}
	}
	return model.ErrThumbnailNotFound
}

func (s *thumbnailAccessService) DeleteSelectedSeriesThumbnail(ctx context.Context, owner string) error {
	return s.deleteSelectedKind("series", owner)
}

func (s *thumbnailAccessService) DeleteSelectedBookThumbnail(ctx context.Context, owner string) error {
	return s.deleteSelectedKind("books", owner)
}

func (s *thumbnailAccessService) DeleteSelectedCollectionThumbnail(ctx context.Context, owner string) error {
	return s.deleteSelectedKind("collections", owner)
}

func (s *thumbnailAccessService) DeleteSelectedReadListThumbnail(ctx context.Context, owner string) error {
	return s.deleteSelectedKind("readlists", owner)
}

func (s *thumbnailAccessService) SetBookThumbnailSelected(ctx context.Context, owner, id string) error {
	return s.selectID("books", owner, id)
}

func (s *thumbnailAccessService) SetSeriesThumbnailSelected(ctx context.Context, owner, id string) error {
	return s.selectID("series", owner, id)
}

func (s *thumbnailAccessService) SetCollectionThumbnailSelected(ctx context.Context, owner, id string) error {
	return s.selectID("collections", owner, id)
}

func (s *thumbnailAccessService) SetReadListThumbnailSelected(ctx context.Context, owner, id string) error {
	return s.selectID("readlists", owner, id)
}

func (s *thumbnailAccessService) AddBookThumbnail(ctx context.Context, item *model.ThumbnailBook, selected bool) (*model.ThumbnailBook, error) {
	id, err := s.add(thumbnailAccessUpload{"books", item.BookID, item.MediaType, append([]byte(nil), item.Thumbnail...), item.Selected, selected, item.FileSize})
	if err != nil {
		return nil, err
	}
	copy := *item
	copy.ID = id
	return &copy, nil
}

func (s *thumbnailAccessService) AddSeriesThumbnail(ctx context.Context, item *model.ThumbnailSeries, selected bool) (*model.ThumbnailSeries, error) {
	id, err := s.add(thumbnailAccessUpload{"series", item.SeriesID, item.MediaType, append([]byte(nil), item.Thumbnail...), item.Selected, selected, item.FileSize})
	if err != nil {
		return nil, err
	}
	copy := *item
	copy.ID = id
	return &copy, nil
}

func (s *thumbnailAccessService) AddCollectionThumbnail(ctx context.Context, item *model.ThumbnailCollection, selected bool) (*model.ThumbnailCollection, error) {
	id, err := s.add(thumbnailAccessUpload{"collections", item.CollectionID, item.MediaType, append([]byte(nil), item.Thumbnail...), item.Selected, selected, item.FileSize})
	if err != nil {
		return nil, err
	}
	copy := *item
	copy.ID = id
	return &copy, nil
}

func (s *thumbnailAccessService) AddReadListThumbnail(ctx context.Context, item *model.ThumbnailReadList, selected bool) (*model.ThumbnailReadList, error) {
	id, err := s.add(thumbnailAccessUpload{"readlists", item.ReadListID, item.MediaType, append([]byte(nil), item.Thumbnail...), item.Selected, selected, item.FileSize})
	if err != nil {
		return nil, err
	}
	copy := *item
	copy.ID = id
	return &copy, nil
}

func (s *thumbnailAccessService) AddBookThumbnailSidecar(ctx context.Context, item *model.ThumbnailBook) error {
	_, err := s.add(thumbnailAccessUpload{"books", item.BookID, item.MediaType, append([]byte(nil), item.Thumbnail...), item.Selected, item.Selected, item.FileSize})
	return err
}

func (s *thumbnailAccessService) snapshot(t *testing.T) map[string]string {
	t.Helper()
	result := map[string]string{}
	for id, row := range s.rows {
		data, err := os.ReadFile(row.Path)
		if err != nil {
			t.Fatal(err)
		}
		result[id] = fmt.Sprintf("%s:%s:%t:%s:%s", row.Kind, row.Owner, row.Selected, row.Path, data)
	}
	return result
}

func TestThumbnailAccessRoutesCrossOwnerAndMissing(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		for _, operation := range []struct{ method, suffix string }{{http.MethodGet, ""}, {http.MethodDelete, ""}, {http.MethodPut, "/selected"}} {
			for _, id := range []string{kind + "-owner-b-other", "missing-thumbnail"} {
				t.Run(kind+"/"+operation.method+"/"+id, func(t *testing.T) {
					f := newContentAuthorizationFixture(t)
					s := newThumbnailAccessService(t)
					f.register(t, s)
					before := s.snapshot(t)
					w := f.request(t, operation.method, "/api/v1/"+kind+"/owner-a/thumbnails/"+id+operation.suffix, "admin", "")
					requireContentStatus(t, w, http.StatusNotFound)
					if !reflect.DeepEqual(s.snapshot(t), before) {
						t.Fatal("cross-owner or missing request changed thumbnail rows, selection, or bytes")
					}
					if s.reads+s.writes+s.deletes+s.selections+s.events != 0 {
						t.Fatalf("rejected request had side effects: reads=%d writes=%d deletes=%d selections=%d events=%d", s.reads, s.writes, s.deletes, s.selections, s.events)
					}
				})
			}
		}
	}
}

func TestThumbnailAccessRoutesOwnedMutations(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		t.Run(kind, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			s := newThumbnailAccessService(t)
			f.register(t, s)
			before := s.snapshot(t)
			id := kind + "-owner-a-other"
			path := s.rows[id].Path
			w := f.request(t, http.MethodPut, "/api/v1/"+kind+"/owner-a/thumbnails/"+id+"/selected", "admin", "")
			requireContentStatus(t, w, http.StatusAccepted)
			if s.selections != 1 || !s.rows[id].Selected || s.rows[kind+"-owner-a-selected"].Selected {
				t.Fatal("owned selection did not carry the owner and thumbnail IDs")
			}
			if s.reads+s.writes+s.deletes != 0 {
				t.Fatal("selection unexpectedly touched file bytes")
			}
			w = f.request(t, http.MethodDelete, "/api/v1/"+kind+"/owner-a/thumbnails/"+id, "admin", "")
			requireContentStatus(t, w, http.StatusAccepted)
			if s.deletes != 1 {
				t.Fatal("owned deletion did not reach the correct service operation")
			}
			if _, exists := s.rows[id]; exists {
				t.Fatal("owned thumbnail record survived successful deletion")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("owned thumbnail bytes survived deletion: %v", err)
			}
			after := s.snapshot(t)
			for otherID, value := range before {
				if strings.Contains(otherID, "-owner-b-") && after[otherID] != value {
					t.Fatalf("owned mutation changed another owner's thumbnail: %s", otherID)
				}
			}
		})
	}
}

func TestThumbnailAccessRoutesHiddenOwner(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		for _, operation := range []struct{ method, suffix string }{
			{http.MethodGet, "/thumbnail"}, {http.MethodGet, "/thumbnails"}, {http.MethodGet, "/thumbnails/" + kind + "-owner-b-selected"},
			{http.MethodPost, "/thumbnails"}, {http.MethodPut, "/thumbnail"}, {http.MethodDelete, "/thumbnail"},
			{http.MethodDelete, "/thumbnails/" + kind + "-owner-b-other"}, {http.MethodPut, "/thumbnails/" + kind + "-owner-b-other/selected"},
		} {
			t.Run(kind+"/"+operation.method+operation.suffix, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				s := newThumbnailAccessService(t)
				f.register(t, s)
				before := s.snapshot(t)
				w := f.request(t, operation.method, "/api/v1/"+kind+"/hidden"+operation.suffix, "admin", "{")
				requireContentStatus(t, w, http.StatusNotFound)
				if s.calls != 0 || s.atomicDeletes != 0 {
					t.Fatal("hidden owner reached thumbnail service, storage, or generation")
				}
				if !reflect.DeepEqual(s.snapshot(t), before) {
					t.Fatal("hidden owner request changed thumbnail state")
				}
			})
		}
	}
}

func TestThumbnailAccessRoutesAuthenticationAndRoles(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		for _, operation := range []struct{ method, suffix string }{
			{http.MethodGet, "/thumbnails/" + kind + "-owner-b-other"},
			{http.MethodPost, "/thumbnails"}, {http.MethodPut, "/thumbnail"}, {http.MethodDelete, "/thumbnail"},
			{http.MethodDelete, "/thumbnails/missing"}, {http.MethodPut, "/thumbnails/missing/selected"},
		} {
			for _, user := range []string{"", "reader"} {
				if user == "reader" && operation.method == http.MethodGet {
					continue
				}
				t.Run(kind+"/"+operation.method+operation.suffix+"/"+user, func(t *testing.T) {
					f := newContentAuthorizationFixture(t)
					s := newThumbnailAccessService(t)
					f.register(t, s)
					w := f.request(t, operation.method, "/api/v1/"+kind+"/missing"+operation.suffix, user, "{")
					want := http.StatusForbidden
					if user == "" {
						want = http.StatusUnauthorized
					}
					requireContentStatus(t, w, want)
					if f.users.calls != 0 || f.probe.calls != 0 || s.calls != 0 {
						t.Fatal("authentication/role failure reached content or thumbnail service")
					}
				})
			}
		}
	}
}

func thumbnailAccessPNG(t *testing.T, pixel color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, pixel)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestThumbnailAccessRoutesUploadsPassBytesOwnerAndSelection(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		for _, operation := range []struct {
			method, suffix, selected string
			wantSelected             bool
		}{
			{http.MethodPost, "/thumbnails", "false", false},
			{http.MethodPost, "/thumbnails", "", true},
			{http.MethodPut, "/thumbnail", "false", true},
		} {
			t.Run(kind+"/"+operation.method+"/selected="+operation.selected, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				s := newThumbnailAccessService(t)
				f.register(t, s)
				payloads := [][]byte{thumbnailAccessPNG(t, color.RGBA{R: 255, A: 255}), thumbnailAccessPNG(t, color.RGBA{B: 255, A: 255})}
				for i, owner := range []string{"owner-a", "owner-b"} {
					values := map[string]string{}
					if operation.selected != "" {
						values["selected"] = operation.selected
					}
					c, _ := newMultipartHandlerContext(t, operation.method, "/api/v1/"+kind+"/"+owner+operation.suffix, "file", payloads[i], "image/png", values)
					w := f.serve(t, c.Request, "admin")
					requireContentStatus(t, w, http.StatusOK)
					if len(s.uploads) != i+1 {
						t.Fatalf("upload service calls = %d, want %d", len(s.uploads), i+1)
					}
					upload := s.uploads[i]
					if upload.Owner != owner || !bytes.Equal(upload.Bytes, payloads[i]) || upload.Selected != operation.wantSelected || upload.Argument != operation.wantSelected || upload.Size != int64(len(payloads[i])) || upload.MediaType != "image/png" {
						t.Fatalf("upload lost owner/bytes/selection: %+v", upload)
					}
				}
				paths := map[string]string{}
				for id, row := range s.rows {
					if strings.Contains(id, "-upload-") {
						paths[row.Owner] = row.Path
					}
				}
				if paths["owner-a"] == "" || paths["owner-b"] == "" || paths["owner-a"] == paths["owner-b"] {
					t.Fatalf("uploads did not preserve separate files: %v", paths)
				}
				for i, owner := range []string{"owner-a", "owner-b"} {
					stored, err := os.ReadFile(paths[owner])
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(stored, payloads[i]) {
						t.Fatalf("stored wrong upload for %s", owner)
					}
				}
			})
		}
	}
}

func TestThumbnailAccessRoutesVisibleReadsAndFallbackScope(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		for _, suffix := range []string{"/thumbnail", "/thumbnails", "/thumbnails/" + kind + "-owner-a-selected"} {
			t.Run(kind+suffix, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				s := newThumbnailAccessService(t)
				f.register(t, s)
				w := f.request(t, http.MethodGet, "/api/v1/"+kind+"/owner-a"+suffix, "reader", "")
				requireContentStatus(t, w, http.StatusOK)
				if suffix != "/thumbnails" && w.Body.String() != "bytes-"+kind+"-owner-a-selected" {
					t.Fatalf("wrong thumbnail bytes: %s", w.Body.String())
				}
				if strings.Contains(w.Body.String(), "owner-b") {
					t.Fatal("thumbnail list/read exposed another owner")
				}
				if suffix == "/thumbnail" && (kind == "collections" || kind == "readlists") && !reflect.DeepEqual(s.coverMemberIDs, []string{"visible-a", "visible-b"}) {
					t.Fatalf("cover fallback did not receive visible members: %v", s.coverMemberIDs)
				}
				if suffix == "/thumbnail" && (kind == "series" || kind == "collections") && s.coverUser != "reader" {
					t.Fatalf("cover policy lost current user: %q", s.coverUser)
				}
			})
		}
	}
}

func TestThumbnailAccessRoutesCacheControl(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		for _, suffix := range []string{"/thumbnail", "/thumbnails/" + kind + "-owner-a-selected"} {
			t.Run(kind+suffix, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				s := newThumbnailAccessService(t)
				f.register(t, s)
				w := f.request(t, http.MethodGet, "/api/v1/"+kind+"/owner-a"+suffix, "reader", "")
				requireContentStatus(t, w, http.StatusOK)
				wantCache := "private, max-age=3600"
				if kind == "books" && suffix == "/thumbnail" {
					// The selected cover is mutable and shares the public media
					// contract: revalidate its representation on each request.
					wantCache = "private, max-age=0, must-revalidate"
					etag := w.Header().Get("ETag")
					if etag == "" {
						t.Fatal("selected book cover is missing a revalidation ETag")
					}
					req := httptest.NewRequest(http.MethodGet, "/api/v1/books/owner-a/thumbnail", nil)
					req.Header.Set("If-None-Match", etag)
					cached := f.serve(t, req, "reader")
					requireContentStatus(t, cached, http.StatusNotModified)
					if cached.Body.Len() != 0 || cached.Header().Get("Cache-Control") != wantCache {
						t.Fatal("matching selected cover must revalidate without a cacheable response body")
					}
				}
				if got := w.Header().Get("Cache-Control"); got != wantCache {
					t.Fatalf("thumbnail cache header = %q, want %q", got, wantCache)
				}
			})
		}
	}
}

func TestThumbnailAccessRoutesErrorResponsesHaveNoCacheableBody(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		t.Run(kind, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			s := newThumbnailAccessService(t)
			f.register(t, s)
			w := f.request(t, http.MethodGet, "/api/v1/"+kind+"/owner-a/thumbnails/missing-thumbnail", "reader", "")
			requireContentStatus(t, w, http.StatusNotFound)
			if got := w.Header().Get("Cache-Control"); strings.Contains(got, "max-age=3600") {
				t.Fatalf("error response unexpectedly cacheable: %q", got)
			}
		})
	}
}

func TestThumbnailAccessRoutesSingularDeleteContract(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		t.Run(kind, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			s := newThumbnailAccessService(t)
			f.register(t, s)
			w := f.request(t, http.MethodDelete, "/api/v1/"+kind+"/owner-a/thumbnail", "admin", "")
			requireContentStatus(t, w, http.StatusAccepted)
			if s.atomicDeletes != 1 || s.calls != 1 || s.deletes != 1 || s.reads != 0 {
				t.Fatal("singular DELETE must call one atomic selected-thumbnail delete")
			}
			if _, exists := s.rows[kind+"-owner-a-selected"]; exists {
				t.Fatal("selected thumbnail was not deleted")
			}
			if !s.rows[kind+"-owner-b-selected"].Selected {
				t.Fatal("singular DELETE changed another owner")
			}
		})
	}
}

func TestThumbnailAccessRoutesDependencyAndTechnicalErrors(t *testing.T) {
	for _, kind := range []string{"books", "series", "collections", "readlists"} {
		for _, technical := range []bool{false, true} {
			t.Run(kind+"/technical="+stringBool(technical), func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				want := http.StatusServiceUnavailable
				if technical {
					s := newThumbnailAccessService(t)
					s.err = errors.New("private storage SQL diagnostic")
					f.register(t, s)
					want = http.StatusInternalServerError
				}
				w := f.request(t, http.MethodGet, "/api/v1/"+kind+"/owner-a/thumbnails/"+kind+"-owner-a-other", "reader", "")
				requireContentStatus(t, w, want)
				if strings.Contains(w.Body.String(), "private storage") {
					t.Fatal("thumbnail failure exposed technical error")
				}
			})
		}
	}
}

type thumbnailAccessBookService struct {
	service.BookService
	finds      int
	mediaReads int
	streams    int
	analyzes   int
	path       string
}

// This gate-only test adapter leaves source bytes visible to the assertion.
type thumbnailAccessPageProcessor struct{}

func (thumbnailAccessPageProcessor) GenerateThumbnailMaxEdge(ctx context.Context, data []byte, mediaType string, _ int) ([]byte, string, error) {
	return data, mediaType, ctx.Err()
}

func (s *thumbnailAccessBookService) FindByID(ctx context.Context, id string) (*model.Book, error) {
	s.finds++
	return &model.Book{ID: id, URL: s.path}, nil
}

func (s *thumbnailAccessBookService) Analyze(ctx context.Context, id string) error {
	s.analyzes++
	return nil
}

func (s *thumbnailAccessBookService) GetMedia(ctx context.Context, id string) (*model.Media, error) {
	s.mediaReads++
	return &model.Media{
		BookID: id, Status: model.MediaStatusReady, MediaType: string(model.MediaTypeZIP), PageCount: 1,
		Pages: model.MediaPages{{FileName: "page-1.png", MediaType: "image/png", FileSize: int64(len("page-thumbnail-bytes"))}},
	}, nil
}

func (s *thumbnailAccessBookService) GetPageStream(ctx context.Context, id string, index int) (io.ReadCloser, string, int64, error) {
	s.streams++
	return io.NopCloser(strings.NewReader("page-thumbnail-bytes")), "image/png", int64(len("page-thumbnail-bytes")), nil
}

func TestThumbnailAccessRoutesBookPageThumbnailGate(t *testing.T) {
	for _, owner := range []string{"hidden", "missing", "owner-a"} {
		t.Run(owner, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			s := &thumbnailAccessBookService{}
			router := gin.New()
			router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
			NewBookHandler(s, WithBookUserService(f.users), WithBookDtoRepo(f.books), WithPageThumbnailProcessor(thumbnailAccessPageProcessor{})).RegisterRoutes(router.Group("/api/v1"))
			f.router = router
			w := f.request(t, http.MethodGet, "/api/v1/books/"+owner+"/pages/1/thumbnail", "reader", "")
			if owner == "owner-a" {
				requireContentStatus(t, w, http.StatusOK)
				if w.Body.String() != "page-thumbnail-bytes" || s.finds != 1 || s.mediaReads != 1 || s.streams != 1 {
					t.Fatal("visible page thumbnail did not preserve page stream")
				}
			} else {
				requireContentStatus(t, w, http.StatusNotFound)
				if s.finds != 0 || s.mediaReads != 0 || s.streams != 0 {
					t.Fatal("hidden page thumbnail reached raw book, media, or page stream")
				}
			}
		})
	}
}
