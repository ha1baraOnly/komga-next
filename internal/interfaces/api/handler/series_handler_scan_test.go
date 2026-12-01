package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type seriesScanHTTPRepo struct {
	repository.SeriesRepository
	series *model.Series
	err    error
	ids    []string
	ctx    context.Context
}

func (r *seriesScanHTTPRepo) FindByID(ctx context.Context, id string) (*model.Series, error) {
	r.ids = append(r.ids, id)
	r.ctx = ctx
	return r.series, r.err
}

type seriesScanHTTPTaskRepo struct {
	repository.TaskRepository
	err   error
	tasks []*model.Task
}

func (r *seriesScanHTTPTaskRepo) Create(ctx context.Context, task *model.Task) error {
	r.tasks = append(r.tasks, task)
	return r.err
}

func TestSeriesHandler_ScanRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name        string
		roles       []string
		anonymous   bool
		lookupErr   error
		queueErr    error
		noSeries    bool
		noQueue     bool
		wantStatus  int
		wantMessage string
		wantLookup  bool
		wantQueued  bool
	}{
		{name: "anonymous", anonymous: true, wantStatus: http.StatusUnauthorized},
		{name: "reader", roles: []string{"USER"}, wantStatus: http.StatusForbidden},
		{name: "administrator", roles: []string{"ADMIN"}, wantStatus: http.StatusAccepted, wantLookup: true, wantQueued: true},
		{name: "unknown series", roles: []string{"ADMIN"}, lookupErr: model.ErrSeriesNotFound, wantStatus: http.StatusNotFound, wantMessage: "Series not found", wantLookup: true},
		{name: "wrapped not found", roles: []string{"ADMIN"}, lookupErr: fmt.Errorf("load series: %w", model.ErrSeriesNotFound), wantStatus: http.StatusNotFound, wantMessage: "Series not found", wantLookup: true},
		{name: "nil series", roles: []string{"ADMIN"}, noSeries: true, wantStatus: http.StatusNotFound, wantMessage: "Series not found", wantLookup: true},
		{name: "lookup failure", roles: []string{"ADMIN"}, lookupErr: errors.New("SELECT series failed: secret SQL details"), wantStatus: http.StatusInternalServerError, wantMessage: "Failed to scan series", wantLookup: true},
		{name: "queue failure", roles: []string{"ADMIN"}, queueErr: errors.New("INSERT task failed: secret SQL details"), wantStatus: http.StatusInternalServerError, wantMessage: "Failed to scan series", wantLookup: true, wantQueued: true},
		{name: "queue unavailable", roles: []string{"ADMIN"}, noQueue: true, wantStatus: http.StatusInternalServerError, wantMessage: "Failed to scan series", wantLookup: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seriesRepo := &seriesScanHTTPRepo{series: &model.Series{ID: "series", LibraryID: "library"}, err: tt.lookupErr}
			if tt.noSeries {
				seriesRepo.series = nil
			}
			taskRepo := &seriesScanHTTPTaskRepo{err: tt.queueErr}
			var queue repository.TaskRepository = taskRepo
			if tt.noQueue {
				queue = nil
			}
			svc := service.NewSeriesServiceWithTaskRepo(seriesRepo, nil, nil, queue)
			jwt := security.NewJWTService(security.JWTConfig{Secret: "series-scan-test", Expiration: time.Hour})
			router := gin.New()
			router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: jwt}))
			NewSeriesHandler(svc, nil).RegisterRoutes(router.Group("/api/v1"))
			req := httptest.NewRequest(http.MethodPost, "/api/v1/series/series/scan", nil)
			ctx, cancel := context.WithCancel(req.Context())
			defer cancel()
			req = req.WithContext(ctx)
			if !tt.anonymous {
				token, err := jwt.GenerateToken("user", "scan@example.invalid", tt.roles)
				require.NoError(t, err)
				req.Header.Set("Authorization", "Bearer "+token)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)

			assert.Equal(t, tt.wantStatus, response.Code)
			if tt.wantMessage != "" {
				assert.Contains(t, response.Body.String(), tt.wantMessage)
			}
			assert.NotContains(t, response.Body.String(), "secret SQL details")
			if tt.wantLookup {
				assert.Equal(t, []string{"series"}, seriesRepo.ids)
				assert.Same(t, req.Context(), seriesRepo.ctx)
			} else {
				assert.Empty(t, seriesRepo.ids)
			}
			if tt.wantQueued {
				require.Len(t, taskRepo.tasks, 1)
				assert.Equal(t, model.TaskTypeScanSeries, taskRepo.tasks[0].Type)
				assert.Equal(t, model.JsonMap{"seriesId": "series", "libraryId": "library"}, taskRepo.tasks[0].Data)
			} else {
				assert.Empty(t, taskRepo.tasks)
			}
		})
	}
}
