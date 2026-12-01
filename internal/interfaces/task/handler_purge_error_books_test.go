package task

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type purgeMediaServiceStub struct {
	service.MediaService
	byLibrary map[string][]*model.Media
	errByLib  map[string]error
	calls     []string
	statuses  [][]model.MediaStatus
}

func (s *purgeMediaServiceStub) FindByLibraryIDAndStatus(
	ctx context.Context,
	libraryID string,
	statuses []model.MediaStatus,
) ([]*model.Media, error) {
	s.calls = append(s.calls, libraryID)
	s.statuses = append(s.statuses, append([]model.MediaStatus(nil), statuses...))
	if err, ok := s.errByLib[libraryID]; ok {
		return nil, err
	}
	return s.byLibrary[libraryID], nil
}

type purgeCall struct {
	bookIDs     []string
	deleteFiles bool
}

type purgeLibraryServiceStub struct {
	service.LibraryService
	findAllResp      []*model.Library
	findAllErr       error
	libsByID         map[string]*model.Library
	findByIDErr      map[string]error
	findAllCalls     int
	findByIDCalls    []string
	purgeCalls       []purgeCall
	purgeSeriesByRun [][]string
	purgeErr         error
}

func (s *purgeLibraryServiceStub) FindAll(ctx context.Context) ([]*model.Library, error) {
	s.findAllCalls++
	if s.findAllErr != nil {
		return nil, s.findAllErr
	}
	return s.findAllResp, nil
}

func (s *purgeLibraryServiceStub) FindByID(ctx context.Context, id string) (*model.Library, error) {
	s.findByIDCalls = append(s.findByIDCalls, id)
	if err, ok := s.findByIDErr[id]; ok {
		return nil, err
	}
	return s.libsByID[id], nil
}

func (s *purgeLibraryServiceStub) PurgeBooksHard(
	ctx context.Context,
	bookIDs []string,
	deleteFiles bool,
) ([]string, error) {
	s.purgeCalls = append(s.purgeCalls, purgeCall{
		bookIDs:     append([]string(nil), bookIDs...),
		deleteFiles: deleteFiles,
	})
	if s.purgeErr != nil {
		return nil, s.purgeErr
	}
	run := len(s.purgeCalls) - 1
	if run < len(s.purgeSeriesByRun) {
		return append([]string(nil), s.purgeSeriesByRun[run]...), nil
	}
	return nil, nil
}

type purgeSeriesServiceStub struct {
	service.SeriesService
	seriesByID     map[string]*model.Series
	findByIDsErr   error
	findByIDsCalls [][]string
	deleteErrByID  map[string]error
	deletedIDs     []string
}

func (s *purgeSeriesServiceStub) FindByIDs(ctx context.Context, ids []string) ([]*model.Series, error) {
	s.findByIDsCalls = append(s.findByIDsCalls, append([]string(nil), ids...))
	if s.findByIDsErr != nil {
		return nil, s.findByIDsErr
	}
	result := make([]*model.Series, 0, len(ids))
	for _, id := range ids {
		if series, ok := s.seriesByID[id]; ok {
			result = append(result, series)
		}
	}
	return result, nil
}

func (s *purgeSeriesServiceStub) Delete(ctx context.Context, id string) error {
	if err, ok := s.deleteErrByID[id]; ok {
		return err
	}
	s.deletedIDs = append(s.deletedIDs, id)
	return nil
}

func TestHandlePurgeErrorBooks_BatchesAndCleansSeries(t *testing.T) {
	ctx := context.Background()

	rootDir := t.TempDir()
	emptySeriesDir := filepath.Join(rootDir, "series-empty")
	require.NoError(t, os.MkdirAll(emptySeriesDir, 0o755))
	nonEmptySeriesDir := filepath.Join(rootDir, "series-non-empty")
	require.NoError(t, os.MkdirAll(nonEmptySeriesDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(nonEmptySeriesDir, "keep.cbz"), []byte("keep"), 0o644))

	medias := make([]*model.Media, 0, 501)
	for i := 0; i < 501; i++ {
		medias = append(medias, &model.Media{BookID: fmt.Sprintf("book-%03d", i)})
	}

	libraryService := &purgeLibraryServiceStub{
		libsByID: map[string]*model.Library{
			"lib-1": {ID: "lib-1", Root: rootDir, EmptyTrashAfterScan: boolPtr(true)},
		},
		purgeSeriesByRun: [][]string{
			{"series-2", "series-1", "series-1"},
			{"series-2"},
		},
	}
	mediaService := &purgeMediaServiceStub{
		byLibrary: map[string][]*model.Media{
			"lib-1": medias,
		},
	}
	seriesService := &purgeSeriesServiceStub{
		seriesByID: map[string]*model.Series{
			"series-1": {
				ID:        "series-1",
				LibraryID: "lib-1",
				BookCount: 0,
				URL:       emptySeriesDir,
			},
			"series-2": {
				ID:        "series-2",
				LibraryID: "lib-1",
				BookCount: 3,
				URL:       nonEmptySeriesDir,
			},
		},
	}

	h := &Handler{
		libraryService: libraryService,
		mediaService:   mediaService,
		seriesService:  seriesService,
	}

	task := &model.Task{
		Data: model.JsonMap{
			"libraryIds":  []interface{}{"lib-1"},
			"deleteFiles": true,
		},
	}

	err := h.handlePurgeErrorBooks(ctx, task)
	require.NoError(t, err)

	require.Len(t, libraryService.purgeCalls, 2)
	assert.Len(t, libraryService.purgeCalls[0].bookIDs, 500)
	assert.Len(t, libraryService.purgeCalls[1].bookIDs, 1)
	assert.True(t, libraryService.purgeCalls[0].deleteFiles)
	assert.True(t, libraryService.purgeCalls[1].deleteFiles)

	require.Len(t, mediaService.calls, 1)
	assert.Equal(t, "lib-1", mediaService.calls[0])
	require.Len(t, mediaService.statuses, 1)
	assert.Equal(t, []model.MediaStatus{model.MediaStatusError, model.MediaStatusUnsupported}, mediaService.statuses[0])

	require.Len(t, seriesService.findByIDsCalls, 1)
	assert.Equal(t, []string{"series-1", "series-2"}, seriesService.findByIDsCalls[0])
	assert.Equal(t, []string{"series-1"}, seriesService.deletedIDs)

	_, statErr := os.Stat(emptySeriesDir)
	assert.True(t, os.IsNotExist(statErr))
}

func TestHandlePurgeErrorBooks_UsesAllLibrariesAndRespectsEmptyTrashFlag(t *testing.T) {
	ctx := context.Background()

	enabledRoot := t.TempDir()
	disabledRoot := t.TempDir()
	deleteEnabledDir := filepath.Join(enabledRoot, "series-enabled")
	deleteDisabledDir := filepath.Join(disabledRoot, "series-disabled")
	require.NoError(t, os.MkdirAll(deleteEnabledDir, 0o755))
	require.NoError(t, os.MkdirAll(deleteDisabledDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(deleteDisabledDir, "keep.txt"), []byte("keep"), 0o644))

	libraryService := &purgeLibraryServiceStub{
		findAllResp: []*model.Library{
			{ID: "lib-enabled"},
			{ID: "lib-disabled"},
		},
		libsByID: map[string]*model.Library{
			"lib-enabled":  {ID: "lib-enabled", Root: enabledRoot, EmptyTrashAfterScan: boolPtr(true)},
			"lib-disabled": {ID: "lib-disabled", Root: disabledRoot, EmptyTrashAfterScan: boolPtr(false)},
		},
		purgeSeriesByRun: [][]string{
			{"series-enabled"},
			{"series-disabled"},
		},
	}
	mediaService := &purgeMediaServiceStub{
		byLibrary: map[string][]*model.Media{
			"lib-enabled":  {&model.Media{BookID: "book-enabled"}},
			"lib-disabled": {&model.Media{BookID: "book-disabled"}},
		},
	}
	seriesService := &purgeSeriesServiceStub{
		seriesByID: map[string]*model.Series{
			"series-enabled": {
				ID:        "series-enabled",
				LibraryID: "lib-enabled",
				BookCount: 0,
				URL:       deleteEnabledDir,
			},
			"series-disabled": {
				ID:        "series-disabled",
				LibraryID: "lib-disabled",
				BookCount: 0,
				URL:       deleteDisabledDir,
			},
		},
	}

	h := &Handler{
		libraryService: libraryService,
		mediaService:   mediaService,
		seriesService:  seriesService,
	}

	err := h.handlePurgeErrorBooks(ctx, &model.Task{Data: model.JsonMap{}})
	require.NoError(t, err)

	assert.Equal(t, 1, libraryService.findAllCalls)
	require.Len(t, libraryService.purgeCalls, 2)
	assert.True(t, libraryService.purgeCalls[0].deleteFiles)
	assert.True(t, libraryService.purgeCalls[1].deleteFiles)
	assert.Equal(t, []string{"series-enabled"}, seriesService.deletedIDs)

	_, enabledErr := os.Stat(deleteEnabledDir)
	assert.True(t, os.IsNotExist(enabledErr))

	_, disabledErr := os.Stat(deleteDisabledDir)
	assert.NoError(t, disabledErr)
}

func TestHandlePurgeErrorBooks_RejectsUnsafeSeriesCleanupPath(t *testing.T) {
	ctx := context.Background()

	rootDir := t.TempDir()
	libraryService := &purgeLibraryServiceStub{
		libsByID: map[string]*model.Library{
			"lib-unsafe": {ID: "lib-unsafe", Root: rootDir, EmptyTrashAfterScan: boolPtr(true)},
		},
		purgeSeriesByRun: [][]string{
			{"series-unsafe"},
		},
	}
	mediaService := &purgeMediaServiceStub{
		byLibrary: map[string][]*model.Media{
			"lib-unsafe": {&model.Media{BookID: "book-1"}},
		},
	}
	seriesService := &purgeSeriesServiceStub{
		seriesByID: map[string]*model.Series{
			"series-unsafe": {
				ID:        "series-unsafe",
				LibraryID: "lib-unsafe",
				BookCount: 0,
				URL:       rootDir, // deleting library root must be blocked
			},
		},
	}

	h := &Handler{
		libraryService: libraryService,
		mediaService:   mediaService,
		seriesService:  seriesService,
	}

	err := h.handlePurgeErrorBooks(ctx, &model.Task{Data: model.JsonMap{
		"libraryIds": []interface{}{"lib-unsafe"},
	}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsafe")
	assert.Empty(t, seriesService.deletedIDs)
}

func TestParseTaskHelpers(t *testing.T) {
	assert.Equal(t, []string{"a", "b"}, parseTaskStringSlice(model.JsonMap{
		"libraryIds": []string{"a", "", "b"},
	}, "libraryIds"))
	assert.Equal(t, []string{"a", "b"}, parseTaskStringSlice(model.JsonMap{
		"libraryIds": []interface{}{"a", "", 1, "b"},
	}, "libraryIds"))
	assert.Equal(t, []string{"only-one"}, parseTaskStringSlice(model.JsonMap{
		"libraryIds": "only-one",
	}, "libraryIds"))
	assert.Nil(t, parseTaskStringSlice(model.JsonMap{"libraryIds": ""}, "libraryIds"))
	assert.Nil(t, parseTaskStringSlice(model.JsonMap{}, "libraryIds"))

	assert.True(t, parseTaskBool(model.JsonMap{"deleteFiles": true}, "deleteFiles", false))
	assert.False(t, parseTaskBool(model.JsonMap{"deleteFiles": false}, "deleteFiles", true))
	assert.True(t, parseTaskBool(model.JsonMap{"deleteFiles": "invalid"}, "deleteFiles", true))
}

func boolPtr(v bool) *bool {
	return &v
}
