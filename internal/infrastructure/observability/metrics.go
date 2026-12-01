package observability

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/task"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	promexporter "go.opentelemetry.io/otel/exporters/prometheus"
	otelmetric "go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

// MetricsProvider 提供 metrics 服务
type MetricsProvider struct {
	Registry      *prometheus.Registry
	MeterProvider *sdkmetric.MeterProvider
	meter         otelmetric.Meter
	startTime     time.Time
	business      businessSnapshotState

	// 内置 metrics
	httpRequestsTotal      otelmetric.Int64Counter
	httpRequestDuration    otelmetric.Float64Histogram
	httpResponseSize       otelmetric.Int64Histogram
	bookPageStreamTotal    otelmetric.Int64Counter
	bookPageStreamDuration otelmetric.Float64Histogram
	bookPageStreamBytes    otelmetric.Int64Counter
	tasksTotal             otelmetric.Int64Counter
	tasksInProgress        otelmetric.Int64UpDownCounter
	taskQueueDepth         otelmetric.Int64ObservableGauge
	sseClients             otelmetric.Int64ObservableGauge
	dbOpenConnections      otelmetric.Int64ObservableGauge
	dbInUseConnections     otelmetric.Int64ObservableGauge
	dbIdleConnections      otelmetric.Int64ObservableGauge
	dbWaitDuration         otelmetric.Int64ObservableGauge
	businessRefreshErrors  otelmetric.Int64Counter

	// Dependencies (Latent binding)
	db        *database.DB
	taskPool  *task.Pool
	sseBroker *sse.Broker

	// Repositories for business metrics
	seriesRepo     repository.SeriesRepository
	bookRepo       repository.BookRepository
	collectionRepo repository.CollectionRepository
	readListRepo   repository.ReadListRepository
	sidecarRepo    repository.SidecarRepository
}

// NewMetricsProvider 创建 metrics 提供者
func NewMetricsProvider(
	seriesRepo repository.SeriesRepository,
	bookRepo repository.BookRepository,
	collectionRepo repository.CollectionRepository,
	readListRepo repository.ReadListRepository,
	sidecarRepo repository.SidecarRepository,
) (*MetricsProvider, error) {
	// 创建 Prometheus registry
	registry := prometheus.NewRegistry()

	// Add default Go runtime metrics.
	//
	// NOTE:
	// - go_goroutines = current goroutine count (runtime.NumGoroutine).
	// - go_threads = runtime thread-create profile count (runtime.ThreadCreateProfile),
	//   which may diverge from goroutine count and can grow under blocking syscall/IO pressure.
	registry.MustRegister(collectors.NewGoCollector())
	registry.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	// 创建 OTel Prometheus exporter
	exporter, err := promexporter.New(
		promexporter.WithRegisterer(registry),
		promexporter.WithoutScopeInfo(),
	)
	if err != nil {
		return nil, err
	}

	// 创建 MeterProvider
	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(exporter),
	)

	// 设置全局 MeterProvider
	otel.SetMeterProvider(meterProvider)

	// 创建 Meter
	meter := meterProvider.Meter("komga-next")

	p := &MetricsProvider{
		Registry:       registry,
		MeterProvider:  meterProvider,
		meter:          meter,
		startTime:      time.Now(),
		business:       newBusinessSnapshotState(),
		seriesRepo:     seriesRepo,
		bookRepo:       bookRepo,
		collectionRepo: collectionRepo,
		readListRepo:   readListRepo,
		sidecarRepo:    sidecarRepo,
	}

	// 初始化内置 metrics
	if err := p.initMetrics(); err != nil {
		return nil, err
	}

	return p, nil
}

// RegisterDB 注册 DB 实例以启用 DB metrics
func (p *MetricsProvider) RegisterDB(db *database.DB) {
	p.db = db
}

// RegisterTaskPool 注册任务池以启用任务队列 metrics
func (p *MetricsProvider) RegisterTaskPool(pool *task.Pool) {
	p.taskPool = pool
}

// RegisterSSEBroker 注册 SSE broker 以启用 SSE metrics
func (p *MetricsProvider) RegisterSSEBroker(broker *sse.Broker) {
	p.sseBroker = broker
}

func (p *MetricsProvider) observeTaskQueueDepth(_ context.Context, o otelmetric.Int64Observer) error {
	if p.taskPool != nil {
		o.Observe(int64(p.taskPool.PendingCount()))
	}
	return nil
}

func (p *MetricsProvider) observeSSEClients(_ context.Context, o otelmetric.Int64Observer) error {
	if p.sseBroker != nil {
		o.Observe(int64(p.sseBroker.ClientCount()))
	}
	return nil
}

func (p *MetricsProvider) initHTTPMetrics() error {
	var err error
	p.httpRequestsTotal, err = p.meter.Int64Counter(
		"http_requests_total",
		otelmetric.WithDescription("Total number of HTTP requests"),
	)
	if err != nil {
		return err
	}

	p.httpRequestDuration, err = p.meter.Float64Histogram(
		"http_request_duration_seconds",
		otelmetric.WithDescription("HTTP request duration in seconds"),
		otelmetric.WithUnit("s"),
	)
	if err != nil {
		return err
	}

	p.httpResponseSize, err = p.meter.Int64Histogram(
		"http_response_size_bytes",
		otelmetric.WithDescription("HTTP response content length in bytes"),
		otelmetric.WithUnit("By"),
	)
	return err
}

func (p *MetricsProvider) initBookPageMetrics() error {
	var err error
	p.bookPageStreamTotal, err = p.meter.Int64Counter(
		"book_page_stream_total",
		otelmetric.WithDescription("Total number of streamed book page responses"),
	)
	if err != nil {
		return err
	}

	p.bookPageStreamDuration, err = p.meter.Float64Histogram(
		"book_page_stream_duration_seconds",
		otelmetric.WithDescription("Book page stream duration in seconds"),
		otelmetric.WithUnit("s"),
	)
	if err != nil {
		return err
	}

	p.bookPageStreamBytes, err = p.meter.Int64Counter(
		"book_page_stream_bytes_total",
		otelmetric.WithDescription("Total bytes streamed for book pages"),
		otelmetric.WithUnit("By"),
	)
	return err
}

func (p *MetricsProvider) initTaskMetrics() error {
	var err error
	p.tasksTotal, err = p.meter.Int64Counter(
		"komga_tasks_total",
		otelmetric.WithDescription("Total number of tasks processed"),
	)
	if err != nil {
		return err
	}

	p.tasksInProgress, err = p.meter.Int64UpDownCounter(
		"komga_tasks_in_progress",
		otelmetric.WithDescription("Number of tasks currently in progress"),
	)
	if err != nil {
		return err
	}

	p.taskQueueDepth, err = p.meter.Int64ObservableGauge(
		"komga_task_queue_depth",
		otelmetric.WithDescription("Number of tasks waiting in the queue"),
		otelmetric.WithInt64Callback(p.observeTaskQueueDepth),
	)
	if err != nil {
		return err
	}

	p.sseClients, err = p.meter.Int64ObservableGauge(
		"komga_sse_clients_connected",
		otelmetric.WithDescription("Number of connected SSE clients"),
		otelmetric.WithInt64Callback(p.observeSSEClients),
	)
	return err
}

func (p *MetricsProvider) initBusinessMetrics() error {
	valueNames := []string{
		"komga_series_count", "komga_books_count", "komga_collections_count",
		"komga_readlists_count", "komga_sidecars_count", "komga_books_filesize",
	}
	var values [6]otelmetric.Int64ObservableGauge
	instruments := make([]otelmetric.Observable, 0, 10)
	for i, name := range valueNames {
		gauge, err := p.meter.Int64ObservableGauge(name)
		if err != nil {
			return err
		}
		values[i] = gauge
		instruments = append(instruments, gauge)
	}
	statusNames := []string{
		"komga_business_snapshot_available", "komga_business_snapshot_stale",
		"komga_business_snapshot_age_seconds", "komga_business_snapshot_sample_timestamp_seconds",
	}
	var status [4]otelmetric.Int64ObservableGauge
	for i, name := range statusNames {
		gauge, err := p.meter.Int64ObservableGauge(name)
		if err != nil {
			return err
		}
		status[i] = gauge
		instruments = append(instruments, gauge)
	}
	var err error
	p.businessRefreshErrors, err = p.meter.Int64Counter("komga_business_refresh_errors_total")
	if err != nil {
		return err
	}
	_, err = p.meter.RegisterCallback(func(ctx context.Context, observer otelmetric.Observer) error {
		snapshot, _ := p.Snapshot(ctx)
		available, stale := int64(0), int64(0)
		if snapshot.Available {
			available = 1
		}
		if snapshot.Stale {
			stale = 1
		}
		observer.ObserveInt64(status[0], available)
		observer.ObserveInt64(status[1], stale)
		if !snapshot.Available {
			return nil
		}
		observer.ObserveInt64(status[2], int64(snapshot.Age.Seconds()))
		observer.ObserveInt64(status[3], snapshot.SampledAt.Unix())
		for i, value := range []int64{
			snapshot.SeriesCount, snapshot.BooksCount, snapshot.CollectionsCount,
			snapshot.ReadlistsCount, snapshot.SidecarsCount, snapshot.BooksFileSize,
		} {
			observer.ObserveInt64(values[i], value)
		}
		return nil
	}, instruments...)
	return err
}

// initMetrics 初始化内置 metrics
func (p *MetricsProvider) initMetrics() error {
	if err := p.initHTTPMetrics(); err != nil {
		return err
	}
	if err := p.initBookPageMetrics(); err != nil {
		return err
	}
	if err := p.initTaskMetrics(); err != nil {
		return err
	}
	if err := p.initDBMetrics(); err != nil {
		return err
	}
	return p.initBusinessMetrics()
}

// initDBMetrics 初始化数据库 metrics
func (p *MetricsProvider) initDBMetrics() error {
	var err error

	// 单独注册各个 gauge 以获得更清晰的指标名称，或者复用 callback
	// 这里为了简单和符合 Prometheus 习惯，我们分别注册

	p.dbOpenConnections, err = p.meter.Int64ObservableGauge(
		"go_sql_db_open_connections",
		otelmetric.WithDescription("The number of established database connections, both in use and idle."),
		otelmetric.WithInt64Callback(func(ctx context.Context, o otelmetric.Int64Observer) error {
			if p.db != nil {
				o.Observe(int64(p.db.Stats().OpenConnections))
			}
			return nil
		}),
	)
	if err != nil {
		return err
	}

	p.dbInUseConnections, err = p.meter.Int64ObservableGauge(
		"go_sql_db_in_use_connections",
		otelmetric.WithDescription("The number of connections currently in use."),
		otelmetric.WithInt64Callback(func(ctx context.Context, o otelmetric.Int64Observer) error {
			if p.db != nil {
				o.Observe(int64(p.db.Stats().InUse))
			}
			return nil
		}),
	)
	if err != nil {
		return err
	}

	p.dbIdleConnections, err = p.meter.Int64ObservableGauge(
		"go_sql_db_idle_connections",
		otelmetric.WithDescription("The number of idle connections."),
		otelmetric.WithInt64Callback(func(ctx context.Context, o otelmetric.Int64Observer) error {
			if p.db != nil {
				o.Observe(int64(p.db.Stats().Idle))
			}
			return nil
		}),
	)
	if err != nil {
		return err
	}

	p.dbWaitDuration, err = p.meter.Int64ObservableGauge(
		"go_sql_db_wait_duration_seconds",
		otelmetric.WithDescription("The total time blocked waiting for a new connection."),
		otelmetric.WithInt64Callback(func(ctx context.Context, o otelmetric.Int64Observer) error {
			if p.db != nil {
				o.Observe(int64(p.db.Stats().WaitDuration.Seconds()))
			}
			return nil
		}),
	)
	if err != nil {
		return err
	}

	return nil
}

// Shutdown 关闭 metrics 提供者
func (p *MetricsProvider) Shutdown(ctx context.Context) error {
	return errors.Join(p.stopBusinessSnapshot(ctx), p.MeterProvider.Shutdown(ctx))
}

// Handler 返回 Prometheus HTTP handler
func (p *MetricsProvider) Handler() http.Handler {
	return promhttp.HandlerFor(p.Registry, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	})
}

// RecordHTTPRequest 记录 HTTP 请求
func (p *MetricsProvider) RecordHTTPRequest(ctx context.Context, method, path, status string, duration time.Duration) {
	p.httpRequestsTotal.Add(ctx, 1,
		otelmetric.WithAttributes(
			attribute.String("method", method),
			attribute.String("path", path),
			attribute.String("status", status),
		),
	)
	p.httpRequestDuration.Record(ctx, duration.Seconds(),
		otelmetric.WithAttributes(
			attribute.String("method", method),
			attribute.String("path", path),
		),
	)
}

// RecordHTTPResponseSize 记录 HTTP 响应大小
func (p *MetricsProvider) RecordHTTPResponseSize(ctx context.Context, method, path, status string, size int64) {
	p.httpResponseSize.Record(ctx, size,
		otelmetric.WithAttributes(
			attribute.String("method", method),
			attribute.String("path", path),
		),
	)
}

// RecordBookPageStream 记录书页流式传输指标
func (p *MetricsProvider) RecordBookPageStream(ctx context.Context, endpoint, result string, bytes int64, duration time.Duration) {
	attrs := []attribute.KeyValue{
		attribute.String("endpoint", endpoint),
		attribute.String("result", result),
	}

	p.bookPageStreamTotal.Add(ctx, 1, otelmetric.WithAttributes(attrs...))
	p.bookPageStreamDuration.Record(ctx, duration.Seconds(), otelmetric.WithAttributes(attrs...))
	if bytes > 0 {
		p.bookPageStreamBytes.Add(ctx, bytes, otelmetric.WithAttributes(attrs...))
	}
}

// RecordTask 记录任务处理
func (p *MetricsProvider) RecordTask(ctx context.Context, taskType, status string) {
	p.tasksTotal.Add(ctx, 1,
		otelmetric.WithAttributes(
			attribute.String("type", taskType),
			attribute.String("status", status),
		),
	)
}

// IncrementTasksInProgress 增加进行中的任务数
func (p *MetricsProvider) IncrementTasksInProgress(ctx context.Context, taskType string) {
	p.tasksInProgress.Add(ctx, 1,
		otelmetric.WithAttributes(
			attribute.String("type", taskType),
		),
	)
}

// DecrementTasksInProgress 减少进行中的任务数
func (p *MetricsProvider) DecrementTasksInProgress(ctx context.Context, taskType string) {
	p.tasksInProgress.Add(ctx, -1,
		otelmetric.WithAttributes(
			attribute.String("type", taskType),
		),
	)
}

// GetMeter 获取 meter 用于自定义 metrics
func (p *MetricsProvider) GetMeter() otelmetric.Meter {
	return p.meter
}

// GetUptime 获取服务运行时间(秒)
func (p *MetricsProvider) GetUptime() float64 {
	return time.Since(p.startTime).Seconds()
}

// ActuatorMetricsDTO actuator metrics 响应
type ActuatorMetricsDTO struct {
	Names []string `json:"names"`
}

// ActuatorMetricDTO 单个 metric 响应
type ActuatorMetricDTO struct {
	Name          string                     `json:"name"`
	Description   string                     `json:"description,omitempty"`
	BaseUnit      string                     `json:"baseUnit,omitempty"`
	Measurements  []MetricMeasurement        `json:"measurements"`
	AvailableTags []MetricTag                `json:"availableTags,omitempty"`
	Snapshot      *BusinessMetricSnapshotDTO `json:"snapshot,omitempty"`
}

type BusinessMetricSnapshotDTO struct {
	SampledAt  string  `json:"sampledAt,omitempty"`
	AgeSeconds float64 `json:"ageSeconds"`
	Stale      bool    `json:"stale"`
	Available  bool    `json:"available"`
	Error      string  `json:"error,omitempty"`
}

func businessMetricSnapshotDTO(snapshot BusinessSnapshot) *BusinessMetricSnapshotDTO {
	status := &BusinessMetricSnapshotDTO{
		AgeSeconds: snapshot.Age.Seconds(),
		Stale:      snapshot.Stale,
		Available:  snapshot.Available,
		Error:      snapshot.Error,
	}
	if snapshot.Available {
		status.SampledAt = snapshot.SampledAt.UTC().Format(time.RFC3339Nano)
	}
	return status
}

func businessMetricValue(name string, snapshot BusinessSnapshot) (int64, string, bool) {
	switch name {
	case "komga.series":
		return snapshot.SeriesCount, "", true
	case "komga.books":
		return snapshot.BooksCount, "", true
	case "komga.collections":
		return snapshot.CollectionsCount, "", true
	case "komga.readlists":
		return snapshot.ReadlistsCount, "", true
	case "komga.sidecars":
		return snapshot.SidecarsCount, "", true
	case "komga.books.filesize":
		return snapshot.BooksFileSize, "bytes", true
	default:
		return 0, "", false
	}
}

// MetricMeasurement metric 测量值
type MetricMeasurement struct {
	Statistic string  `json:"statistic"`
	Value     float64 `json:"value"`
}

// MetricTag metric 标签
type MetricTag struct {
	Tag    string   `json:"tag"`
	Values []string `json:"values"`
}

// MetricsHandler Actuator metrics handler
type MetricsHandler struct {
	provider *MetricsProvider
}

// NewMetricsHandler 创建 metrics handler
func NewMetricsHandler(provider *MetricsProvider) *MetricsHandler {
	return &MetricsHandler{provider: provider}
}

// RegisterRoutes 注册路由
func (h *MetricsHandler) RegisterRoutes(r *gin.Engine) {
	r.GET("/actuator/metrics", h.ListMetrics)
	r.GET("/actuator/metrics/:name", h.GetMetric)
	r.GET("/metrics", gin.WrapH(h.provider.Handler()))
}

// ListMetrics 列出所有 metrics
// @Summary 列出所有可用的 metrics 名称
// @Tags Management
// @Produce json
// @Success 200 {object} ActuatorMetricsDTO
// @Router /actuator/metrics [get]
func (h *MetricsHandler) ListMetrics(c *gin.Context) {
	// 收集可用的 metric 名称
	names := []string{
		"http.server.requests",
		"jvm.memory.used",
		"jvm.memory.max",
		"jvm.gc.pause",
		"process.uptime",
		"system.cpu.usage",
		"process.uptime",
		"system.cpu.usage",
		"komga.tasks.execution",
		"komga.series",
		"komga.books",
		"komga.collections",
		"komga.readlists",
		"komga.sidecars",
		"komga.books.filesize",
	}

	c.JSON(200, ActuatorMetricsDTO{
		Names: names,
	})
}

// GetMetric 获取单个 metric
// @Summary 获取指定 metric 的详细信息
// @Tags Management
// @Produce json
// @Param name path string true "Metric name"
// @Success 200 {object} ActuatorMetricDTO
// @Failure 404 {object} map[string]string
// @Router /actuator/metrics/{name} [get]
func (h *MetricsHandler) GetMetric(c *gin.Context) {
	name := c.Param("name")
	if _, _, ok := businessMetricValue(name, BusinessSnapshot{}); ok {
		snapshot, err := h.provider.Snapshot(c.Request.Context())
		status := businessMetricSnapshotDTO(snapshot)
		if err != nil && !snapshot.Available {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"error":    "Business metrics unavailable",
				"snapshot": status,
			})
			return
		}
		value, unit, _ := businessMetricValue(name, snapshot)
		c.JSON(http.StatusOK, ActuatorMetricDTO{
			Name: name, BaseUnit: unit,
			Measurements: []MetricMeasurement{{Statistic: "VALUE", Value: float64(value)}},
			Snapshot:     status,
		})
		return
	}

	var metric ActuatorMetricDTO

	switch name {
	case "jvm.memory.used":
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		metric = ActuatorMetricDTO{
			Name:     name,
			BaseUnit: "bytes",
			Measurements: []MetricMeasurement{
				{Statistic: "VALUE", Value: float64(m.Alloc)},
			},
			AvailableTags: []MetricTag{
				{Tag: "area", Values: []string{"heap"}},
				{Tag: "id", Values: []string{"Go-Heap"}},
			},
		}
	case "jvm.memory.max":
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		metric = ActuatorMetricDTO{
			Name:     name,
			BaseUnit: "bytes",
			Measurements: []MetricMeasurement{
				{Statistic: "VALUE", Value: float64(m.Sys)},
			},
			AvailableTags: []MetricTag{
				{Tag: "area", Values: []string{"heap"}},
				{Tag: "id", Values: []string{"Go-Heap"}},
			},
		}
	case "process.uptime":
		metric = ActuatorMetricDTO{
			Name:     name,
			BaseUnit: "seconds",
			Measurements: []MetricMeasurement{
				{Statistic: "VALUE", Value: h.provider.GetUptime()},
			},
		}
	case "system.cpu.usage":
		// 简化实现，返回 0
		metric = ActuatorMetricDTO{
			Name: name,
			Measurements: []MetricMeasurement{
				{Statistic: "VALUE", Value: 0},
			},
		}
	case "http.server.requests":
		metric = ActuatorMetricDTO{
			Name:     name,
			BaseUnit: "seconds",
			Measurements: []MetricMeasurement{
				{Statistic: "COUNT", Value: 0},
				{Statistic: "TOTAL_TIME", Value: 0},
				{Statistic: "MAX", Value: 0},
			},
			AvailableTags: []MetricTag{
				{Tag: "method", Values: []string{"GET", "POST", "PUT", "DELETE"}},
				{Tag: "status", Values: []string{"200", "201", "400", "401", "403", "404", "500"}},
				{Tag: "uri", Values: []string{"/api/v1/**"}},
			},
		}
	case "jvm.gc.pause":
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		metric = ActuatorMetricDTO{
			Name:     name,
			BaseUnit: "seconds",
			Measurements: []MetricMeasurement{
				{Statistic: "COUNT", Value: float64(m.NumGC)},
				{Statistic: "TOTAL_TIME", Value: float64(m.PauseTotalNs) / 1e9},
				{Statistic: "MAX", Value: 0},
			},
		}
	case "komga.tasks.execution":
		metric = ActuatorMetricDTO{
			Name:     name,
			BaseUnit: "seconds",
			Measurements: []MetricMeasurement{
				{Statistic: "COUNT", Value: 0},
				{Statistic: "TOTAL_TIME", Value: 0},
			},
			AvailableTags: []MetricTag{
				{Tag: "name", Values: []string{"SCAN_LIBRARY", "SCAN_SERIES", "ANALYZE_BOOK", "REFRESH_BOOK_METADATA"}},
			},
		}
	default:
		c.JSON(404, gin.H{"error": "Metric not found: " + name})
		return
	}

	c.JSON(200, metric)
}
