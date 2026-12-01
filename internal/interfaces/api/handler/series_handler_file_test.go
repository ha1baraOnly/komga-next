package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockBookService for testing
type MockBookService struct {
	mock.Mock
}

func (m *MockBookService) FindByID(ctx context.Context, id string) (*model.Book, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Book), args.Error(1)
}

func (m *MockBookService) FindBySeriesID(ctx context.Context, seriesID string, page, size int) ([]*model.Book, int64, error) {
	args := m.Called(ctx, seriesID, page, size)
	return args.Get(0).([]*model.Book), args.Get(1).(int64), args.Error(2)
}

func (m *MockBookService) FindAllBySeriesID(ctx context.Context, seriesID string) ([]*model.Book, error) {
	args := m.Called(ctx, seriesID)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookService) FindAllByLibraryID(ctx context.Context, libraryID string) ([]*model.Book, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).([]*model.Book), args.Error(1)
}

func (m *MockBookService) Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Book, int64, error) {
	args := m.Called(ctx, query, pageable)
	return args.Get(0).([]*model.Book), args.Get(1).(int64), args.Error(2)
}

func (m *MockBookService) Update(ctx context.Context, book *model.Book) error {
	return m.Called(ctx, book).Error(0)
}

func (m *MockBookService) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockBookService) UpdateMetadata(ctx context.Context, bookID string, metadata *model.BookMetadata) error {
	return m.Called(ctx, bookID, metadata).Error(0)
}

func (m *MockBookService) PatchMetadata(ctx context.Context, bookID string, patch *model.BookMetadataPatch) error {
	return m.Called(ctx, bookID, patch).Error(0)
}

func (m *MockBookService) GetMetadata(ctx context.Context, bookID string) (*model.BookMetadata, error) {
	args := m.Called(ctx, bookID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.BookMetadata), args.Error(1)
}

func (m *MockBookService) GetMedia(ctx context.Context, bookID string) (*model.Media, error) {
	args := m.Called(ctx, bookID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Media), args.Error(1)
}

func (m *MockBookService) Analyze(ctx context.Context, bookID string) error {
	return m.Called(ctx, bookID).Error(0)
}

func (m *MockBookService) RefreshMetadata(ctx context.Context, bookID string) error {
	return m.Called(ctx, bookID).Error(0)
}

func (m *MockBookService) GetPageContent(ctx context.Context, bookID string, pageIndex int) ([]byte, string, error) {
	args := m.Called(ctx, bookID, pageIndex)
	return args.Get(0).([]byte), args.String(1), args.Error(2)
}

func (m *MockBookService) GetPageImageContent(ctx context.Context, bookID string, pageIndex int, format string) ([]byte, string, error) {
	args := m.Called(ctx, bookID, pageIndex, format)
	return args.Get(0).([]byte), args.String(1), args.Error(2)
}

func (m *MockBookService) GetPageStream(ctx context.Context, bookID string, pageIndex int) (io.ReadCloser, string, int64, error) {
	args := m.Called(ctx, bookID, pageIndex)
	if args.Get(0) == nil {
		return nil, args.String(1), args.Get(2).(int64), args.Error(3)
	}
	return args.Get(0).(io.ReadCloser), args.String(1), args.Get(2).(int64), args.Error(3)
}

func (m *MockBookService) GetResourceContent(ctx context.Context, bookID string, resourcePath string) ([]byte, string, error) {
	args := m.Called(ctx, bookID, resourcePath)
	return args.Get(0).([]byte), args.String(1), args.Error(2)
}

func (m *MockBookService) DeleteBookFiles(ctx context.Context, bookID string) error {
	return m.Called(ctx, bookID).Error(0)
}

func (m *MockBookService) RequestFileDeletion(ctx context.Context, bookID string) error {
	return m.Called(ctx, bookID).Error(0)
}

func (m *MockBookService) RequeuePendingFileDeletions(ctx context.Context) (int, error) {
	args := m.Called(ctx)
	return args.Int(0), args.Error(1)
}

func (m *MockBookService) SoftDeleteForFileDeletion(ctx context.Context, bookID string) error {
	return m.Called(ctx, bookID).Error(0)
}

func (m *MockBookService) DeleteBySeriesID(ctx context.Context, seriesID string) error {
	return m.Called(ctx, seriesID).Error(0)
}

func (m *MockBookService) DeleteFilesBySeriesID(ctx context.Context, seriesID string) error {
	return m.Called(ctx, seriesID).Error(0)
}

// MockSeriesService for testing (minimal implementation)
type MockSeriesService struct {
	mock.Mock
}

func (m *MockSeriesService) FindByID(ctx context.Context, id string) (*model.Series, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Series), args.Error(1)
}

func (m *MockSeriesService) FindByIDs(ctx context.Context, ids []string) ([]*model.Series, error) {
	args := m.Called(ctx, ids)
	return args.Get(0).([]*model.Series), args.Error(1)
}

func (m *MockSeriesService) FindAllByLibraryID(ctx context.Context, libraryID string) ([]*model.Series, error) {
	args := m.Called(ctx, libraryID)
	return args.Get(0).([]*model.Series), args.Error(1)
}

func (m *MockSeriesService) FindByLibraryID(ctx context.Context, libraryID string, page, size int) ([]*model.Series, int64, error) {
	args := m.Called(ctx, libraryID, page, size)
	return args.Get(0).([]*model.Series), args.Get(1).(int64), args.Error(2)
}

func (m *MockSeriesService) Search(ctx context.Context, query model.SearchQuery, pageable model.Pageable) ([]*model.Series, int64, error) {
	args := m.Called(ctx, query, pageable)
	return args.Get(0).([]*model.Series), args.Get(1).(int64), args.Error(2)
}

func (m *MockSeriesService) Create(ctx context.Context, series *model.Series) error {
	return m.Called(ctx, series).Error(0)
}

func (m *MockSeriesService) Update(ctx context.Context, series *model.Series) error {
	return m.Called(ctx, series).Error(0)
}

func (m *MockSeriesService) UpdateMetadata(ctx context.Context, seriesID string, update *model.SeriesMetadataUpdate) error {
	return m.Called(ctx, seriesID, update).Error(0)
}

func (m *MockSeriesService) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockSeriesService) DeleteFiles(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockSeriesService) SoftDeleteForFileDeletion(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

func (m *MockSeriesService) GetMetadata(ctx context.Context, seriesID string) (*model.SeriesMetadata, error) {
	args := m.Called(ctx, seriesID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.SeriesMetadata), args.Error(1)
}

func (m *MockSeriesService) Analyze(ctx context.Context, seriesID string) error {
	return m.Called(ctx, seriesID).Error(0)
}

func (m *MockSeriesService) Scan(ctx context.Context, seriesID string) error {
	return m.Called(ctx, seriesID).Error(0)
}

func (m *MockSeriesService) RefreshMetadata(ctx context.Context, seriesID string) error {
	return m.Called(ctx, seriesID).Error(0)
}

func TestRefreshSeriesMetadataRoute_AcceptsDurableRequestWithoutTaskID(t *testing.T) {
	seriesService := new(MockSeriesService)
	seriesService.On("RefreshMetadata", mock.Anything, "series-id").Return(nil).Once()
	handler := NewSeriesHandler(seriesService, nil)
	c, response := newHandlerTestContext(http.MethodPost, "/api/v1/series/series-id/metadata/refresh", "")
	c.Params = gin.Params{{Key: "id", Value: "series-id"}}
	handler.RefreshMetadata(c)
	c.Writer.WriteHeaderNow()
	assert.Equal(t, http.StatusAccepted, response.Code)
	assert.Empty(t, response.Body.String())
	seriesService.AssertExpectations(t)
}

func TestGetSeriesFile_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockBookService := new(MockBookService)
	mockSeriesService := new(MockSeriesService)

	h := NewSeriesHandler(mockSeriesService, mockBookService)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// Create a temporary file to simulate a book
	tmpFile, err := os.CreateTemp("", "book-*.cbz")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.WriteString("dummy content")
	tmpFile.Close()

	seriesID := "series1"
	series := &model.Series{ID: seriesID, Name: "Test Series"}
	books := []*model.Book{
		{ID: "book1", SeriesID: seriesID, URL: tmpFile.Name(), Name: "Book 1"},
	}

	// Mock expectations
	mockSeriesService.On("FindByID", mock.Anything, seriesID).Return(series, nil)
	// Verify that FindBySeriesID is called with page=0 (fix validation)
	mockBookService.On("FindBySeriesID", mock.Anything, seriesID, 0, 10000).Return(books, int64(1), nil)

	c.Request, _ = http.NewRequest("GET", "/api/v1/series/"+seriesID+"/file", nil)
	c.Params = gin.Params{{Key: "id", Value: seriesID}}

	h.GetSeriesFile(c)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/zip", w.Header().Get("Content-Type"))
	assert.Contains(t, w.Header().Get("Content-Disposition"), "Test%20Series.zip")

	// Verify zip content
	zipReader, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	assert.NoError(t, err)
	assert.Equal(t, 1, len(zipReader.File))

	mockSeriesService.AssertExpectations(t)
	mockBookService.AssertExpectations(t)
}

func TestGetSeriesFile_NoBooks(t *testing.T) {
	gin.SetMode(gin.TestMode)

	mockBookService := new(MockBookService)
	mockSeriesService := new(MockSeriesService)

	h := NewSeriesHandler(mockSeriesService, mockBookService)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	seriesID := "series1"
	series := &model.Series{ID: seriesID, Name: "Test Series"}

	// Mock expectations
	mockSeriesService.On("FindByID", mock.Anything, seriesID).Return(series, nil)
	// Return empty list
	mockBookService.On("FindBySeriesID", mock.Anything, seriesID, 0, 10000).Return([]*model.Book{}, int64(0), nil)

	c.Request, _ = http.NewRequest("GET", "/api/v1/series/"+seriesID+"/file", nil)
	c.Params = gin.Params{{Key: "id", Value: seriesID}}

	h.GetSeriesFile(c)

	assert.Equal(t, http.StatusNotFound, w.Code)
	mockSeriesService.AssertExpectations(t)
	mockBookService.AssertExpectations(t)
}
