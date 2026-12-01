package metadata

import (
	"context"
	"errors"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestOneShotSeriesProvider_GetSeriesMetadata(t *testing.T) {
	ctx := context.Background()

	t.Run("returns nil for non-oneshot series", func(t *testing.T) {
		provider := NewOneShotSeriesProvider(
			func(ctx context.Context, seriesID string) ([]string, error) {
				return nil, nil
			},
			func(ctx context.Context, bookID string) (*model.BookMetadata, error) {
				return nil, nil
			},
		)

		series := &model.Series{
			ID:      "series-1",
			OneShot: false,
		}

		patch := provider.GetSeriesMetadata(ctx, series)
		if patch != nil {
			t.Error("Expected nil patch for non-oneshot series")
		}
	})

	t.Run("returns nil for nil series", func(t *testing.T) {
		provider := NewOneShotSeriesProvider(
			func(ctx context.Context, seriesID string) ([]string, error) {
				return nil, nil
			},
			func(ctx context.Context, bookID string) (*model.BookMetadata, error) {
				return nil, nil
			},
		)

		patch := provider.GetSeriesMetadata(ctx, nil)
		if patch != nil {
			t.Error("Expected nil patch for nil series")
		}
	})

	t.Run("returns nil when no books found", func(t *testing.T) {
		provider := NewOneShotSeriesProvider(
			func(ctx context.Context, seriesID string) ([]string, error) {
				return []string{}, nil
			},
			func(ctx context.Context, bookID string) (*model.BookMetadata, error) {
				return nil, nil
			},
		)

		series := &model.Series{
			ID:      "series-1",
			OneShot: true,
		}

		patch := provider.GetSeriesMetadata(ctx, series)
		if patch != nil {
			t.Error("Expected nil patch when no books found")
		}
	})

	t.Run("returns nil when book ID finder returns error", func(t *testing.T) {
		provider := NewOneShotSeriesProvider(
			func(ctx context.Context, seriesID string) ([]string, error) {
				return nil, errors.New("db error")
			},
			func(ctx context.Context, bookID string) (*model.BookMetadata, error) {
				return nil, nil
			},
		)

		series := &model.Series{
			ID:      "series-1",
			OneShot: true,
		}

		patch := provider.GetSeriesMetadata(ctx, series)
		if patch != nil {
			t.Error("Expected nil patch when book ID finder fails")
		}
	})

	t.Run("returns nil when metadata not found", func(t *testing.T) {
		provider := NewOneShotSeriesProvider(
			func(ctx context.Context, seriesID string) ([]string, error) {
				return []string{"book-1"}, nil
			},
			func(ctx context.Context, bookID string) (*model.BookMetadata, error) {
				return nil, nil
			},
		)

		series := &model.Series{
			ID:      "series-1",
			OneShot: true,
		}

		patch := provider.GetSeriesMetadata(ctx, series)
		if patch != nil {
			t.Error("Expected nil patch when metadata not found")
		}
	})

	t.Run("returns nil when metadata finder returns error", func(t *testing.T) {
		provider := NewOneShotSeriesProvider(
			func(ctx context.Context, seriesID string) ([]string, error) {
				return []string{"book-1"}, nil
			},
			func(ctx context.Context, bookID string) (*model.BookMetadata, error) {
				return nil, errors.New("db error")
			},
		)

		series := &model.Series{
			ID:      "series-1",
			OneShot: true,
		}

		patch := provider.GetSeriesMetadata(ctx, series)
		if patch != nil {
			t.Error("Expected nil patch when metadata finder fails")
		}
	})

	t.Run("returns correct patch for oneshot series", func(t *testing.T) {
		bookMetadata := &model.BookMetadata{
			BookID:  "book-1",
			Title:   "My Oneshot Comic",
			Summary: "This is a great oneshot story",
		}

		provider := NewOneShotSeriesProvider(
			func(ctx context.Context, seriesID string) ([]string, error) {
				if seriesID != "series-1" {
					t.Errorf("Unexpected series ID: %s", seriesID)
				}
				return []string{"book-1"}, nil
			},
			func(ctx context.Context, bookID string) (*model.BookMetadata, error) {
				if bookID != "book-1" {
					t.Errorf("Unexpected book ID: %s", bookID)
				}
				return bookMetadata, nil
			},
		)

		series := &model.Series{
			ID:      "series-1",
			Name:    "My Oneshot Comic",
			OneShot: true,
		}

		patch := provider.GetSeriesMetadata(ctx, series)
		if patch == nil {
			t.Fatal("Expected non-nil patch")
		}

		// 检查标题
		if patch.Title == nil || *patch.Title != "My Oneshot Comic" {
			t.Errorf("Expected title 'My Oneshot Comic', got %v", patch.Title)
		}

		// 检查排序标题
		if patch.TitleSort == nil || *patch.TitleSort != "My Oneshot Comic" {
			t.Errorf("Expected title sort 'My Oneshot Comic', got %v", patch.TitleSort)
		}

		// 检查状态
		if patch.Status == nil || *patch.Status != model.SeriesStatusEnded {
			t.Errorf("Expected status ENDED, got %v", patch.Status)
		}

		// 检查摘要
		if patch.Summary == nil || *patch.Summary != "This is a great oneshot story" {
			t.Errorf("Expected summary, got %v", patch.Summary)
		}

		// 检查总书籍数
		if patch.TotalBookCount == nil || *patch.TotalBookCount != 1 {
			t.Errorf("Expected total book count 1, got %v", patch.TotalBookCount)
		}
	})
}

func TestOneShotSeriesProvider_ShouldLibraryHandlePatch(t *testing.T) {
	provider := NewOneShotSeriesProvider(nil, nil)
	library := &model.Library{ID: "lib-1"}

	t.Run("returns true for SERIES target", func(t *testing.T) {
		if !provider.ShouldLibraryHandlePatch(library, MetadataPatchTargetSeries) {
			t.Error("Expected true for SERIES target")
		}
	})

	t.Run("returns false for BOOK target", func(t *testing.T) {
		if provider.ShouldLibraryHandlePatch(library, MetadataPatchTargetBook) {
			t.Error("Expected false for BOOK target")
		}
	})

	t.Run("returns false for unknown target", func(t *testing.T) {
		if provider.ShouldLibraryHandlePatch(library, MetadataPatchTarget("UNKNOWN")) {
			t.Error("Expected false for unknown target")
		}
	})
}

func TestMetadataPatchTarget_Constants(t *testing.T) {
	if MetadataPatchTargetSeries != "SERIES" {
		t.Errorf("MetadataPatchTargetSeries = %q, want %q", MetadataPatchTargetSeries, "SERIES")
	}
	if MetadataPatchTargetBook != "BOOK" {
		t.Errorf("MetadataPatchTargetBook = %q, want %q", MetadataPatchTargetBook, "BOOK")
	}
}

func TestOneShotSeriesMetadataPatch_Fields(t *testing.T) {
	title := "Test Title"
	titleSort := "Test Title Sort"
	status := model.SeriesStatusEnded
	summary := "Test Summary"
	totalBookCount := 1

	patch := OneShotSeriesMetadataPatch{
		Title:          &title,
		TitleSort:      &titleSort,
		Status:         &status,
		Summary:        &summary,
		TotalBookCount: &totalBookCount,
	}

	if *patch.Title != title {
		t.Errorf("Title = %q, want %q", *patch.Title, title)
	}
	if *patch.TitleSort != titleSort {
		t.Errorf("TitleSort = %q, want %q", *patch.TitleSort, titleSort)
	}
	if *patch.Status != status {
		t.Errorf("Status = %v, want %v", *patch.Status, status)
	}
	if *patch.Summary != summary {
		t.Errorf("Summary = %q, want %q", *patch.Summary, summary)
	}
	if *patch.TotalBookCount != totalBookCount {
		t.Errorf("TotalBookCount = %d, want %d", *patch.TotalBookCount, totalBookCount)
	}
}
