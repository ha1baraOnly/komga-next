package task

import (
	"context"
	"errors"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type seriesScanScannerStub struct {
	service.ScannerService
	err          error
	seriesCalls  []string
	libraryCalls []string
	ctx          context.Context
}

func (s *seriesScanScannerStub) ScanSeries(ctx context.Context, seriesID string) error {
	s.seriesCalls = append(s.seriesCalls, seriesID)
	s.ctx = ctx
	return s.err
}

func (s *seriesScanScannerStub) ScanLibrary(ctx context.Context, libraryID string) error {
	s.libraryCalls = append(s.libraryCalls, libraryID)
	return nil
}

type seriesScanLibraryStub struct {
	service.LibraryService
	err                      error
	seriesCalls              []string
	libraryCalls             []string
	analyzeCalls             []string
	setAllMediaOutdatedCalls []string
	ctx                      context.Context
}

func (s *seriesScanLibraryStub) AnalyzeUnknownAndOutdatedBooksInSeries(ctx context.Context, seriesID string) error {
	s.seriesCalls = append(s.seriesCalls, seriesID)
	s.ctx = ctx
	return s.err
}

func (s *seriesScanLibraryStub) AnalyzeUnknownAndOutdatedBooks(ctx context.Context, libraryID string) error {
	s.libraryCalls = append(s.libraryCalls, libraryID)
	return nil
}

func (s *seriesScanLibraryStub) Analyze(ctx context.Context, libraryID string, force bool) error {
	s.analyzeCalls = append(s.analyzeCalls, libraryID)
	return nil
}

func (s *seriesScanLibraryStub) SetAllMediaOutdated(ctx context.Context, libraryID string) error {
	s.setAllMediaOutdatedCalls = append(s.setAllMediaOutdatedCalls, libraryID)
	return nil
}

func TestHandler_ScanSeriesUsesScopedAnalysis(t *testing.T) {
	for _, setting := range []string{"", "true", "1", "false", "0"} {
		t.Run("autoAnalyze="+setting, func(t *testing.T) {
			t.Setenv("KOMGA_AUTO_ANALYZE_AFTER_SCAN", setting)
			t.Setenv("KOMGA_DEEP_SCAN_FORCE_ANALYZE", "true")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			scanner := &seriesScanScannerStub{}
			library := &seriesScanLibraryStub{}
			h := &Handler{scannerService: scanner, libraryService: library}
			task := &model.Task{Type: model.TaskTypeScanSeries, Data: model.JsonMap{
				"seriesId": "target", "libraryId": "library", "deep": true, "forceAnalyze": true,
			}}

			require.NoError(t, h.Handle(ctx, task))
			assert.Equal(t, []string{"target"}, scanner.seriesCalls)
			assert.Same(t, ctx, scanner.ctx)
			if setting == "" || setting == "true" || setting == "1" {
				assert.Equal(t, []string{"target"}, library.seriesCalls)
				assert.Same(t, ctx, library.ctx)
			} else {
				assert.Empty(t, library.seriesCalls)
			}
			assert.Empty(t, scanner.libraryCalls)
			assert.Empty(t, library.libraryCalls)
			assert.Empty(t, library.analyzeCalls)
			assert.Empty(t, library.setAllMediaOutdatedCalls)
		})
	}
}

func TestHandler_ScanSeriesInvalidScope(t *testing.T) {
	for _, data := range []model.JsonMap{
		nil,
		{"seriesId": "", "libraryId": "library"},
		{"seriesId": " ", "libraryId": "library"},
		{"seriesId": 123, "libraryId": "library"},
		{"seriesId": "target"},
		{"seriesId": "target", "libraryId": ""},
		{"seriesId": "target", "libraryId": " "},
		{"seriesId": "target", "libraryId": 123},
	} {
		scanner := &seriesScanScannerStub{}
		library := &seriesScanLibraryStub{}
		h := &Handler{scannerService: scanner, libraryService: library}
		require.Error(t, h.Handle(context.Background(), &model.Task{Type: model.TaskTypeScanSeries, Data: data}))
		assert.Empty(t, scanner.seriesCalls)
		assert.Empty(t, library.seriesCalls)
	}
}

func TestHandler_ScanSeriesFailurePropagation(t *testing.T) {
	t.Setenv("KOMGA_AUTO_ANALYZE_AFTER_SCAN", "true")
	failure := errors.New("scan pipeline failure")
	task := &model.Task{Type: model.TaskTypeScanSeries, Data: model.JsonMap{"seriesId": "target", "libraryId": "library"}}
	t.Run("scanner failure", func(t *testing.T) {
		scanner := &seriesScanScannerStub{err: failure}
		library := &seriesScanLibraryStub{}
		h := &Handler{scannerService: scanner, libraryService: library}
		require.ErrorIs(t, h.Handle(context.Background(), task), failure)
		assert.Empty(t, library.seriesCalls)
	})
	t.Run("analysis queue failure", func(t *testing.T) {
		h := &Handler{scannerService: &seriesScanScannerStub{}, libraryService: &seriesScanLibraryStub{err: failure}}
		require.ErrorIs(t, h.Handle(context.Background(), task), failure)
	})
	t.Run("missing scanner", func(t *testing.T) {
		h := &Handler{libraryService: &seriesScanLibraryStub{}}
		require.Error(t, h.Handle(context.Background(), task))
	})
	t.Run("missing library service", func(t *testing.T) {
		h := &Handler{scannerService: &seriesScanScannerStub{}}
		require.Error(t, h.Handle(context.Background(), task))
	})
}
