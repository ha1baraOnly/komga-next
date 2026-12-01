package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	imageprocessor "github.com/ha1baraOnly/komga-next/internal/infrastructure/image"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type MockReadProgressService struct {
	mock.Mock
}

func (m *MockReadProgressService) MarkProgress(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator) error {
	args := m.Called(ctx, bookID, userID, page, completed, locator)
	return args.Error(0)
}

func (m *MockReadProgressService) MarkProgressAt(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator, modified time.Time) (bool, error) {
	args := m.Called(ctx, bookID, userID, page, completed, locator, modified)
	return args.Bool(0), args.Error(1)
}

func (m *MockReadProgressService) GetProgress(ctx context.Context, bookID, userID string) (*model.ReadProgress, error) {
	args := m.Called(ctx, bookID, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ReadProgress), args.Error(1)
}

func (m *MockReadProgressService) GetProgressByUser(ctx context.Context, userID string, page, size int) ([]*model.ReadProgress, int64, error) {
	args := m.Called(ctx, userID, page, size)
	return args.Get(0).([]*model.ReadProgress), args.Get(1).(int64), args.Error(2)
}

func (m *MockReadProgressService) DeleteProgress(ctx context.Context, bookID, userID string) error {
	args := m.Called(ctx, bookID, userID)
	return args.Error(0)
}

func (m *MockReadProgressService) MarkSeriesAsRead(ctx context.Context, seriesID, userID string) error {
	args := m.Called(ctx, seriesID, userID)
	return args.Error(0)
}

func (m *MockReadProgressService) MarkSeriesAsUnread(ctx context.Context, seriesID, userID string) error {
	args := m.Called(ctx, seriesID, userID)
	return args.Error(0)
}

var _ service.ReadProgressService = (*MockReadProgressService)(nil)

type pageThumbnailVisibilityRepository struct {
	repository.BookDtoRepository
	book *repository.BookDTO
}

func visibleBookHandlerForTest(bookService service.BookService, bookID string, options ...BookHandlerOption) *BookHandler {
	users := &contentAuthorizationUsers{users: map[string]*model.KomgaUser{
		"user-1": {ID: "user-1", SharedLibraryIDs: []string{"lib1"}},
	}}
	visible := &pageThumbnailVisibilityRepository{book: &repository.BookDTO{ID: bookID, LibraryID: "lib1"}}
	h := NewBookHandler(bookService, WithBookUserService(users), WithBookDtoRepo(visible))
	for _, option := range options {
		option(h)
	}
	return h
}

func (s *pageThumbnailVisibilityRepository) FindVisibleByIDOrNull(ctx context.Context, id string, sc model.SearchContext) (*repository.BookDTO, error) {
	if s.book == nil || s.book.ID != id || sc.UserID != "user-1" || len(sc.LibraryIDs) != 1 || sc.LibraryIDs[0] != "lib1" {
		return nil, nil
	}
	return s.book, nil
}

func TestBookHandlerGetPage_PDFUsesPageContent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-pdf"
	bookService := new(MockBookService)
	bookService.On("FindByID", mock.Anything, bookID).Return(&model.Book{ID: bookID}, nil).Once()
	bookService.On("GetMedia", mock.Anything, bookID).Return(&model.Media{
		MediaType: string(model.MediaTypePDF),
		PageCount: 1,
	}, nil).Once()
	bookService.On("GetPageContent", mock.Anything, bookID, 0).Return([]byte("%PDF-1.4 page"), "application/pdf", nil).Once()

	h := visibleBookHandlerForTest(bookService, bookID)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{
		{Key: "id", Value: bookID},
		{Key: "pageNumber", Value: "1"},
	}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/pages/1", nil)
	c.Request.Header.Set("Accept", "application/pdf")
	c.Set("user_id", "user-1")

	h.GetPage(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Header().Get("Content-Type"), "application/pdf")
	require.Equal(t, "%PDF-1.4 page", w.Body.String())
	bookService.AssertExpectations(t)
}

func TestBookHandlerGetPage_PDFConvertJpegUsesImageContent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-pdf"
	bookService := new(MockBookService)
	bookService.On("FindByID", mock.Anything, bookID).Return(&model.Book{ID: bookID}, nil).Once()
	bookService.On("GetMedia", mock.Anything, bookID).Return(&model.Media{
		MediaType: string(model.MediaTypePDF),
		PageCount: 1,
	}, nil).Once()
	bookService.On("GetPageImageContent", mock.Anything, bookID, 0, "jpeg").Return([]byte{0xff, 0xd8, 0xff, 0xd9}, "image/jpeg", nil).Once()

	h := visibleBookHandlerForTest(bookService, bookID)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{
		{Key: "id", Value: bookID},
		{Key: "pageNumber", Value: "1"},
	}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/pages/1?convert=jpeg", nil)
	c.Set("user_id", "user-1")

	h.GetPage(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Header().Get("Content-Type"), "image/jpeg")
	require.Equal(t, []byte{0xff, 0xd8, 0xff, 0xd9}, w.Body.Bytes())
	bookService.AssertExpectations(t)
}

func TestBookHandlerGetPageThumbnail_PDFUsesImageContent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-pdf"
	bookService := new(MockBookService)
	bookService.On("FindByID", mock.Anything, bookID).Return(&model.Book{ID: bookID}, nil).Once()
	bookService.On("GetMedia", mock.Anything, bookID).Return(&model.Media{
		MediaType: string(model.MediaTypePDF),
		PageCount: 1,
	}, nil).Once()
	bookService.On("GetPageImageContent", mock.Anything, bookID, 0, "jpeg").
		Return(pageThumbnailPNG(t, 400, 800), "image/png", nil).
		Once()

	users := &contentAuthorizationUsers{users: map[string]*model.KomgaUser{
		"user-1": {ID: "user-1", SharedLibraryIDs: []string{"lib1"}},
	}}
	visible := &pageThumbnailVisibilityRepository{book: &repository.BookDTO{ID: bookID, LibraryID: "lib1"}}
	h := NewBookHandler(bookService, WithBookUserService(users), WithBookDtoRepo(visible), WithPageThumbnailProcessor(imageprocessor.NewImageService()))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user_id", "user-1")
	c.Params = gin.Params{
		{Key: "id", Value: bookID},
		{Key: "pageNumber", Value: "1"},
	}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/pages/1/thumbnail", nil)

	h.GetPageThumbnail(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Header().Get("Content-Type"), "image/jpeg")
	config, _, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
	require.NoError(t, err)
	require.Equal(t, 150, config.Width)
	require.Equal(t, 300, config.Height)
	bookService.AssertExpectations(t)
}

func TestBookHandlerGetPositions_EpubReturnsComputedPositions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-epub"
	bookService := new(MockBookService)
	bookService.On("FindByID", mock.Anything, bookID).Return(&model.Book{ID: bookID}, nil).Once()
	bookService.On("GetMedia", mock.Anything, bookID).Return(&model.Media{
		MediaType: string(model.MediaTypeEPUB),
		Files: model.MediaFiles{
			{
				FileName:  "chapter-1.xhtml",
				MediaType: "application/xhtml+xml",
				FileSize:  1024,
				SubType:   model.MediaFileSubTypeEpubPage,
			},
			{
				FileName:  "chapter-2.xhtml",
				MediaType: "application/xhtml+xml",
				FileSize:  2048,
				SubType:   model.MediaFileSubTypeEpubPage,
			},
			{
				FileName:  "style.css",
				MediaType: "text/css",
				FileSize:  128,
				SubType:   model.MediaFileSubTypeEpubAsset,
			},
		},
	}, nil).Once()

	h := visibleBookHandlerForTest(bookService, bookID)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: bookID}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/positions", nil)
	c.Set("user_id", "user-1")

	h.GetPositions(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body dto.R2PositionsDTO
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, 3, body.Total)
	require.Len(t, body.Positions, 3)
	require.Equal(t, "chapter-1.xhtml", body.Positions[0].HREF)
	require.NotNil(t, body.Positions[0].Locations)
	require.Equal(t, 1, *body.Positions[0].Locations.Position)
	require.Equal(t, "chapter-2.xhtml", body.Positions[2].HREF)
	require.NotNil(t, body.Positions[2].Locations.TotalProgression)
	require.Equal(t, 1.0, *body.Positions[2].Locations.TotalProgression)
	bookService.AssertExpectations(t)
}

func TestBookHandlerGetPositions_NonEpubReturnsEmpty(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-pdf"
	bookService := new(MockBookService)
	bookService.On("FindByID", mock.Anything, bookID).Return(&model.Book{ID: bookID}, nil).Once()
	bookService.On("GetMedia", mock.Anything, bookID).Return(&model.Media{
		MediaType: string(model.MediaTypePDF),
	}, nil).Once()

	h := visibleBookHandlerForTest(bookService, bookID)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: bookID}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/positions", nil)
	c.Set("user_id", "user-1")

	h.GetPositions(c)

	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, strings.Contains(w.Body.String(), "\"total\":0"))
	bookService.AssertExpectations(t)
}

func TestBuildModelLocator_UsesFragmentArray(t *testing.T) {
	position := 12
	progression := 0.5
	totalProgression := 0.8
	locatorDTO := &dto.R2LocatorDTO{
		HREF: "Text/10.htm",
		Type: "text/html",
		Locations: &dto.R2LocationsDTO{
			Fragment:         dto.R2FragmentDTO{"pgfId-1029296"},
			Position:         &position,
			Progression:      &progression,
			TotalProgression: &totalProgression,
		},
	}

	locator := buildModelLocator(locatorDTO)
	require.NotNil(t, locator)
	require.NotNil(t, locator.Locations)
	require.Equal(t, model.StringSlice{"pgfId-1029296"}, locator.Locations.Fragments)
	require.Equal(t, &position, locator.Locations.Position)
	require.Equal(t, &progression, locator.Locations.Progression)
	require.Equal(t, &totalProgression, locator.Locations.TotalProgression)
}

func TestBookHandlerGetProgression_ServiceErrorReturns500(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-epub"
	userID := "user-1"

	bookService := new(MockBookService)
	progressService := new(MockReadProgressService)
	progressService.On("GetProgress", mock.Anything, bookID, userID).
		Return((*model.ReadProgress)(nil), errors.New("db unavailable")).
		Once()

	h := visibleBookHandlerForTest(bookService, bookID, WithProgressService(progressService))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: bookID}}
	c.Set("user_id", userID)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/progression", nil)

	h.GetProgression(c)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.Contains(t, w.Body.String(), "Failed to load progression")
	progressService.AssertExpectations(t)
}

func TestBookHandlerGetProgression_ReturnsLocatorFragments(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookID := "book-epub"
	userID := "user-1"
	position := 2
	progression := 0.3
	totalProgression := 0.5
	updatedAt := time.Now()

	bookService := new(MockBookService)
	progressService := new(MockReadProgressService)
	progressService.On("GetProgress", mock.Anything, bookID, userID).
		Return(&model.ReadProgress{
			UpdatedAt: updatedAt,
			ReadDate:  updatedAt.Add(-time.Hour),
			Locator: &model.R2Locator{
				Href: "OEBPS/Text/01.xhtml",
				Locations: &model.R2LocatorLocations{
					Fragments:        model.StringSlice{"pgfId-1016351"},
					Position:         &position,
					Progression:      &progression,
					TotalProgression: &totalProgression,
				},
			},
		}, nil).
		Once()

	h := visibleBookHandlerForTest(bookService, bookID, WithProgressService(progressService))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: bookID}}
	c.Set("user_id", userID)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookID+"/progression", nil)

	h.GetProgression(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body dto.R2ProgressionDTO
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.True(t, updatedAt.Add(-time.Hour).Equal(body.Modified))
	require.NotNil(t, body.Locator)
	require.NotNil(t, body.Locator.Locations)
	require.Len(t, body.Locator.Locations.Fragment, 1)
	require.Equal(t, "pgfId-1016351", body.Locator.Locations.Fragment[0])
	progressService.AssertExpectations(t)
}
