package service

import (
	"archive/zip"
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	analyzer "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
)

func writeBackfillCBZ(t *testing.T, path string) {
	t.Helper()
	file, err := os.Create(path)
	require.NoError(t, err)
	writer := zip.NewWriter(file)
	img := image.NewRGBA(image.Rect(0, 0, 640, 960))
	entry, err := writer.Create("page01.jpg")
	require.NoError(t, err)
	require.NoError(t, jpeg.Encode(entry, img, nil))
	require.NoError(t, writer.Close())
	require.NoError(t, file.Close())
}

func TestMediaService_EnsurePageDimensionsBackfillsOncePerProcess(t *testing.T) {
	ctx := context.Background()
	bookPath := filepath.Join(t.TempDir(), "book.cbz")
	writeBackfillCBZ(t, bookPath)

	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	metadataRepo := new(MockBookMetadataRepository)
	book := &model.Book{ID: "book-1", Name: "Book 1", URL: bookPath}

	var findByIDCalls atomic.Int32
	bookRepo.On("FindByID", mock.Anything, book.ID).
		Run(func(mock.Arguments) { findByIDCalls.Add(1) }).
		Return(book, nil)

	upserted := make(chan *model.Media, 1)
	mediaRepo.On("Upsert", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			media := args.Get(1).(*model.Media)
			select {
			case upserted <- media:
			default:
			}
		}).
		Return(nil)
	metadataRepo.On("EnsureDefaults", mock.Anything, mock.Anything).Return(nil)

	svc := NewMediaService(bookRepo, mediaRepo, metadataRepo, analyzer.NewBookAnalyzer(), nil)

	// 连续触发两次:都应立即返回,且后台只执行一次分析
	svc.EnsurePageDimensions(ctx, book.ID)
	svc.EnsurePageDimensions(ctx, book.ID)

	select {
	case media := <-upserted:
		require.Len(t, media.Pages, 1)
		require.Equal(t, 640, media.Pages[0].Width)
		require.Equal(t, 960, media.Pages[0].Height)
	case <-time.After(10 * time.Second):
		t.Fatal("backfill did not complete in time")
	}

	// 等待第二次触发(若存在)有机会执行,确认去重生效
	time.Sleep(200 * time.Millisecond)
	require.Equal(t, int32(1), findByIDCalls.Load(), "second trigger must be deduplicated")
}

func TestMediaService_EnsurePageDimensionsIgnoresEmptyID(t *testing.T) {
	svc := NewMediaService(new(MockBookRepository), new(MockMediaRepository), new(MockBookMetadataRepository), analyzer.NewBookAnalyzer(), nil)
	// 不应 panic 也不应触发任何仓库调用
	svc.EnsurePageDimensions(context.Background(), "")
	time.Sleep(50 * time.Millisecond)
}
