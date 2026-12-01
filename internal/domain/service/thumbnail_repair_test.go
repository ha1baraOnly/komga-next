package service

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"strings"
	"sync"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	imageprocessor "github.com/ha1baraOnly/komga-next/internal/infrastructure/image"
	"github.com/stretchr/testify/require"
)

type repairStubRepo struct {
	mu         sync.Mutex
	rows       []*model.ThumbnailBook
	contents   map[string][]byte
	mediaTypes map[string]string
	dimensions map[string]model.Dimension
	fileSizes  map[string]int64
}

func newRepairStubRepo() *repairStubRepo {
	return &repairStubRepo{
		contents:   make(map[string][]byte),
		mediaTypes: make(map[string]string),
		dimensions: make(map[string]model.Dimension),
		fileSizes:  make(map[string]int64),
	}
}

func (r *repairStubRepo) add(row *model.ThumbnailBook) {
	r.rows = append(r.rows, row)
}

func (r *repairStubRepo) FindGeneratedRepairBatch(_ context.Context, afterID string, limit int) ([]*model.ThumbnailBook, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []*model.ThumbnailBook
	for _, row := range r.rows {
		if row.ID <= afterID {
			continue
		}
		if row.Type != "" && row.Type != model.ThumbnailBookTypeGenerated {
			continue
		}
		if row.Dimension.Width != 0 || row.Dimension.Height != 0 {
			continue
		}
		out = append(out, row)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (r *repairStubRepo) RepairGeneratedContent(_ context.Context, bookID, thumbnailID string, content []byte, mediaType string, dimension model.Dimension) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, row := range r.rows {
		if row.ID == thumbnailID && row.BookID == bookID {
			if row.Type != "" && row.Type != model.ThumbnailBookTypeGenerated {
				return model.ErrThumbnailNotFound
			}
			r.contents[thumbnailID] = append([]byte(nil), content...)
			r.mediaTypes[thumbnailID] = mediaType
			row.Dimension = dimension
			row.FileSize = int64(len(content))
			return nil
		}
	}
	return model.ErrThumbnailNotFound
}

func (r *repairStubRepo) RepairGeneratedMetadata(_ context.Context, bookID, thumbnailID string, fileSize int64, dimension model.Dimension) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, row := range r.rows {
		if row.ID == thumbnailID && row.BookID == bookID {
			if row.Type != "" && row.Type != model.ThumbnailBookTypeGenerated {
				return model.ErrThumbnailNotFound
			}
			row.Dimension = dimension
			row.FileSize = fileSize
			return nil
		}
	}
	return model.ErrThumbnailNotFound
}

type repairStubStorage struct {
	files map[string][]byte
}

func (s *repairStubStorage) Save(entityType, id string, data []byte, mediaType string) (string, error) {
	return "", fmt.Errorf("not implemented")
}
func (s *repairStubStorage) Load(path string) ([]byte, error) {
	data, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("open %s: no such file", path)
	}
	return data, nil
}
func (s *repairStubStorage) Delete(path string) error { delete(s.files, path); return nil }
func (s *repairStubStorage) Exists(path string) bool  { _, ok := s.files[path]; return ok }
func (s *repairStubStorage) Owns(entityType, id, path, mediaType string) bool {
	return strings.HasPrefix(path, "/testroot/")
}

func encodePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, height))))
	return buf.Bytes()
}

func repairFixture(t *testing.T) (*repairStubRepo, *repairStubStorage) {
	t.Helper()
	return newRepairStubRepo(), &repairStubStorage{files: make(map[string][]byte)}
}

func inlineRow(bookID, id, mediaType string, data []byte) *model.ThumbnailBook {
	return &model.ThumbnailBook{ID: id, BookID: bookID, Type: model.ThumbnailBookTypeGenerated, MediaType: mediaType, Thumbnail: data, Selected: true}
}

func TestThumbnailRepair_ResizesOversizedRows(t *testing.T) {
	repo, st := repairFixture(t)
	huge := encodePNG(t, 1200, 2400)
	repo.add(inlineRow("book-1", "tb-1", "image/png", huge))
	repair := NewThumbnailGeneratedRepair(repo, st, imageprocessor.NewImageService(), 300)

	stats, err := repair.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.Scanned)
	require.Equal(t, int64(1), stats.Resized)
	require.Zero(t, stats.Failed)

	resized := repo.contents["tb-1"]
	require.NotEmpty(t, resized)
	require.Equal(t, "image/jpeg", repo.mediaTypes["tb-1"])
	config, format, err := image.DecodeConfig(bytes.NewReader(resized))
	require.NoError(t, err)
	require.Equal(t, "jpeg", format)
	require.Equal(t, 300, config.Height)
	require.Equal(t, 150, config.Width)
	require.Equal(t, model.Dimension{Width: 150, Height: 300}, repo.rows[0].Dimension)
	require.Less(t, len(resized), len(huge), "resized content must shrink")
}

func TestThumbnailRepair_MetadataOnlyForCompliantRows(t *testing.T) {
	repo, st := repairFixture(t)
	small := encodePNG(t, 150, 300)
	repo.add(inlineRow("book-1", "tb-1", "image/jpeg", small))
	repair := NewThumbnailGeneratedRepair(repo, st, imageprocessor.NewImageService(), 300)

	stats, err := repair.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.MetadataOnly)
	require.Zero(t, stats.Resized)
	require.Empty(t, repo.contents["tb-1"], "compliant content must not be re-encoded")
	require.Equal(t, model.Dimension{Width: 150, Height: 300}, repo.rows[0].Dimension)
	require.Equal(t, int64(len(small)), repo.rows[0].FileSize)
}

func TestThumbnailRepair_SkipsUndecodableAndUnloadable(t *testing.T) {
	repo, st := repairFixture(t)
	repo.add(inlineRow("book-1", "tb-corrupt", "image/webp", []byte("not an image at all")))
	repo.add(&model.ThumbnailBook{ID: "tb-missing", BookID: "book-1", Type: model.ThumbnailBookTypeGenerated, MediaType: "image/webp"})
	repair := NewThumbnailGeneratedRepair(repo, st, imageprocessor.NewImageService(), 300)

	stats, err := repair.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.SkippedUndecodable)
	require.Equal(t, int64(1), stats.SkippedUnloadable)
	require.Zero(t, stats.Resized)
	require.Zero(t, stats.Failed)
}

func TestThumbnailRepair_SkipsPassthroughFormats(t *testing.T) {
	repo, st := repairFixture(t)
	huge := encodePNG(t, 1200, 2400)
	// Declared AVIF content passes through the processor unchanged; persisting
	// it would keep the oversized bytes, so the row must stay untouched.
	repo.add(inlineRow("book-1", "tb-avif", "image/avif", huge))
	repair := NewThumbnailGeneratedRepair(repo, st, imageprocessor.NewImageService(), 300)

	stats, err := repair.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.SkippedUndecodable)
	require.Zero(t, stats.Resized)
	require.Zero(t, repo.rows[0].Dimension.Width)
}

func TestThumbnailRepair_ResumeConverges(t *testing.T) {
	repo, st := repairFixture(t)
	repo.add(inlineRow("book-1", "tb-1", "image/png", encodePNG(t, 1200, 2400)))
	repo.add(inlineRow("book-2", "tb-2", "image/png", encodePNG(t, 100, 200)))
	repair := NewThumbnailGeneratedRepair(repo, st, imageprocessor.NewImageService(), 300)

	first, err := repair.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(2), first.Scanned)

	second, err := repair.Run(context.Background())
	require.NoError(t, err)
	require.Zero(t, second.Scanned, "repaired rows must not reappear in later runs")
}

func TestThumbnailRepair_DryRunWritesNothing(t *testing.T) {
	repo, st := repairFixture(t)
	repo.add(inlineRow("book-1", "tb-1", "image/png", encodePNG(t, 1200, 2400)))
	repair := NewThumbnailGeneratedRepair(repo, st, imageprocessor.NewImageService(), 300, WithRepairDryRun(true))

	stats, err := repair.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.Resized)
	require.Zero(t, repo.rows[0].Dimension.Width, "dry-run must not mutate rows")
	require.Empty(t, repo.contents)
	require.Positive(t, stats.BytesBefore)
	require.Less(t, stats.BytesAfter, stats.BytesBefore)
}

func TestThumbnailRepair_LoadsThroughOwnedStorage(t *testing.T) {
	repo, st := repairFixture(t)
	huge := encodePNG(t, 1200, 2400)
	url := "/testroot/books/tb/tb-f/tb-file.webp"
	st.files[url] = huge
	repo.add(&model.ThumbnailBook{ID: "tb-file", BookID: "book-1", Type: model.ThumbnailBookTypeGenerated, MediaType: "image/webp", URL: &url})
	// Rows outside the managed tree must be skipped: unloadable, never read.
	foreign := "/etc/passwd-like-outside"
	st.files[foreign] = huge
	repo.add(&model.ThumbnailBook{ID: "tb-foreign", BookID: "book-1", Type: model.ThumbnailBookTypeGenerated, MediaType: "image/webp", URL: &foreign})

	repair := NewThumbnailGeneratedRepair(repo, st, imageprocessor.NewImageService(), 300)
	stats, err := repair.Run(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.Resized)
	require.Equal(t, int64(1), stats.SkippedUnloadable)
	require.Empty(t, repo.contents["tb-foreign"])
}
