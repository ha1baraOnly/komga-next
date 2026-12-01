package observability

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/task"
)

type stubSeriesRepo struct {
	repository.SeriesRepository
	count int64
}

func (s stubSeriesRepo) Count(ctx context.Context) (int64, error) {
	return s.count, nil
}

type stubBookRepo struct {
	repository.BookRepository
	count    int64
	fileSize int64
}

func (s stubBookRepo) Count(ctx context.Context) (int64, error) {
	return s.count, nil
}

func (s stubBookRepo) SumFileSize(ctx context.Context) (int64, error) {
	return s.fileSize, nil
}

type stubCollectionRepo struct {
	repository.CollectionRepository
	count int64
}

func (s stubCollectionRepo) Count(ctx context.Context) (int64, error) {
	return s.count, nil
}

type stubReadListRepo struct {
	repository.ReadListRepository
	count int64
}

func (s stubReadListRepo) Count(ctx context.Context) (int64, error) {
	return s.count, nil
}

type stubSidecarRepo struct {
	repository.SidecarRepository
	count int64
}

func (s stubSidecarRepo) Count(ctx context.Context) (int64, error) {
	return s.count, nil
}

func newMetricsProviderForTests(t *testing.T) *MetricsProvider {
	t.Helper()
	provider, err := NewMetricsProvider(
		stubSeriesRepo{count: 11},
		stubBookRepo{count: 22, fileSize: 333},
		stubCollectionRepo{count: 44},
		stubReadListRepo{count: 55},
		stubSidecarRepo{count: 66},
	)
	if err != nil {
		t.Fatalf("NewMetricsProvider returned error: %v", err)
	}
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	return provider
}

func TestMetricsProvider_CreateAndRecord(t *testing.T) {
	provider := newMetricsProviderForTests(t)

	provider.RegisterDB(nil)
	provider.RegisterTaskPool(task.NewPool(1, time.Second, nil, nil))
	provider.RegisterSSEBroker(sse.NewBroker())

	ctx := context.Background()
	provider.RecordHTTPRequest(ctx, "GET", "/api/v1/books", "200", 50*time.Millisecond)
	provider.RecordHTTPResponseSize(ctx, "GET", "/api/v1/books", "200", 1024)
	provider.RecordBookPageStream(ctx, "/books/{id}/pages/{num}", "ok", 2048, 30*time.Millisecond)
	provider.RecordBookPageStream(ctx, "/books/{id}/pages/{num}", "empty", 0, 10*time.Millisecond) // bytes=0 分支
	provider.RecordTask(ctx, "SCAN_LIBRARY", "COMPLETED")
	provider.IncrementTasksInProgress(ctx, "SCAN_LIBRARY")
	provider.DecrementTasksInProgress(ctx, "SCAN_LIBRARY")

	if provider.GetMeter() == nil {
		t.Fatal("GetMeter returned nil")
	}

	uptime1 := provider.GetUptime()
	time.Sleep(5 * time.Millisecond)
	uptime2 := provider.GetUptime()
	if uptime2 < uptime1 {
		t.Fatalf("uptime should be monotonic, got %f then %f", uptime1, uptime2)
	}

	handler := provider.Handler()
	if handler == nil {
		t.Fatal("Handler returned nil")
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /metrics status = %d, want 200", w.Code)
	}
	if w.Body.Len() == 0 {
		t.Fatal("expected /metrics body to be non-empty")
	}
}

func TestMetricsHandler_ListMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	provider := newMetricsProviderForTests(t)

	handler := NewMetricsHandler(provider)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/actuator/metrics", nil)

	handler.ListMetrics(c)

	if w.Code != http.StatusOK {
		t.Fatalf("ListMetrics status = %d, want 200", w.Code)
	}

	var dto ActuatorMetricsDTO
	if err := json.Unmarshal(w.Body.Bytes(), &dto); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(dto.Names) == 0 {
		t.Fatal("expected non-empty metrics names list")
	}
}

func TestMetricsHandler_GetMetric(t *testing.T) {
	gin.SetMode(gin.TestMode)
	provider := newMetricsProviderForTests(t)

	handler := NewMetricsHandler(provider)

	known := []string{
		"jvm.memory.used",
		"jvm.memory.max",
		"process.uptime",
		"system.cpu.usage",
		"http.server.requests",
		"jvm.gc.pause",
		"komga.tasks.execution",
		"komga.series",
		"komga.books",
		"komga.collections",
		"komga.readlists",
		"komga.sidecars",
		"komga.books.filesize",
	}

	for _, name := range known {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/actuator/metrics/"+name, nil)
			c.Params = gin.Params{{Key: "name", Value: name}}

			handler.GetMetric(c)

			if w.Code != http.StatusOK {
				t.Fatalf("GetMetric(%s) status = %d, want 200", name, w.Code)
			}
			if w.Body.Len() == 0 {
				t.Fatalf("GetMetric(%s) should return body", name)
			}
		})
	}

	t.Run("unknown metric", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/actuator/metrics/unknown.metric", nil)
		c.Params = gin.Params{{Key: "name", Value: "unknown.metric"}}

		handler.GetMetric(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("GetMetric unknown status = %d, want 404", w.Code)
		}
	})
}

func TestMetricsHandler_RegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	provider := newMetricsProviderForTests(t)

	handler := NewMetricsHandler(provider)
	r := gin.New()
	handler.RegisterRoutes(r)

	for _, tc := range []struct {
		path       string
		statusCode int
	}{
		{path: "/actuator/metrics", statusCode: http.StatusOK},
		{path: "/actuator/metrics/unknown", statusCode: http.StatusNotFound},
		{path: "/metrics", statusCode: http.StatusOK},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.statusCode {
				t.Fatalf("GET %s status = %d, want %d", tc.path, w.Code, tc.statusCode)
			}
		})
	}
}
