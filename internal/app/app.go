package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/ha1baraOnly/komga-next/docs"
	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/config"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/archive"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/cache"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/database/postgres"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/image"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/metadata"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/observability"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/scheduler"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/search"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/security"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/storage"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/task"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/handler"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/event/listener"
	koreaderapi "github.com/ha1baraOnly/komga-next/internal/interfaces/koreader"
	taskhandler "github.com/ha1baraOnly/komga-next/internal/interfaces/task"
	"github.com/ha1baraOnly/komga-next/webui"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

// App 应用程序
type App struct {
	Config                *config.Config
	SqlxDB                *database.DB // sqlx (新代码使用)
	Router                *gin.Engine
	TaskPool              *task.Pool
	SSEBroker             *sse.Broker
	Metrics               *observability.MetricsProvider
	EventBus              *events.EventBus
	TrashCleanupScheduler *scheduler.TrashCleanupScheduler
	ArchiverPool          *archive.ArchiverPool
	TransientBookCache    *cache.TransientBookCache
	server                *http.Server
	serveDone             chan struct{}
	started               chan struct{}
	stopDone              chan struct{}
	stopErr               error
	stopping              bool
	lifecycleMu           sync.Mutex
	taskStatusRun         func(context.Context)
	taskStatusCancel      context.CancelFunc
	taskStatusDone        chan struct{}
	seriesRefresh         *seriesRefreshCoordinator
}

// NewApp 创建应用程序
func NewApp(cfg *config.Config, sqlxDB *database.DB) *App {
	return &App{
		Config:   cfg,
		SqlxDB:   sqlxDB,
		started:  make(chan struct{}),
		stopDone: make(chan struct{}),
	}
}

// SetupRouter 设置路由
func (app *App) SetupRouter() {
	// 初始化日志
	middleware.InitLogger(app.Config.Log.Level, app.Config.Log.Format)

	// 创建 Storage
	thumbnailStorage := storage.NewFilesystemThumbnailStorage(app.Config.Storage.ThumbnailsDir)

	// 创建 Repository
	libraryRepo := postgres.NewLibraryRepository(app.SqlxDB.DB)
	scanSessionRepo := postgres.NewScanSessionRepository(app.SqlxDB)
	seriesRepo := postgres.NewSeriesRepository(app.SqlxDB)
	seriesMetadataRepo := postgres.NewSeriesMetadataRepository(app.SqlxDB)
	bookRepo := postgres.NewBookRepository(app.SqlxDB)
	bookMetadataRepo := postgres.NewBookMetadataRepository(app.SqlxDB)
	mediaRepo := postgres.NewMediaRepository(app.SqlxDB)
	userRepo := postgres.NewUserRepository(app.SqlxDB.DB)
	apiKeyRepo := postgres.NewApiKeyRepository(app.SqlxDB.DB)
	taskRepo := postgres.NewTaskRepository(app.SqlxDB)
	seriesRefreshIntent := postgres.NewSeriesMetadataRefreshIntentRepository(app.SqlxDB)
	app.seriesRefresh = newSeriesRefreshCoordinator(seriesRefreshIntent)
	readListRepo := postgres.NewReadListRepository(app.SqlxDB.DB)
	readListRequestRepo := postgres.NewReadListRequestRepository(app.SqlxDB)
	collectionRepo := postgres.NewCollectionRepository(app.SqlxDB.DB)
	readProgressRepo := postgres.NewReadProgressRepository(app.SqlxDB.DB)
	sidecarRepo := postgres.NewSidecarRepository(app.SqlxDB)
	serverSettingsRepo := postgres.NewServerSettingsRepository(app.SqlxDB.DB)
	clientSettingsRepo := postgres.NewClientSettingsRepository(app.SqlxDB.DB)
	bookMetadataAggregationRepo := postgres.NewBookMetadataAggregationRepository(app.SqlxDB)
	thumbnailSeriesRepo := postgres.NewThumbnailSeriesRepository(app.SqlxDB, thumbnailStorage)
	thumbnailCollectionRepo := postgres.NewThumbnailCollectionRepository(app.SqlxDB, thumbnailStorage)
	thumbnailReadListRepo := postgres.NewThumbnailReadListRepository(app.SqlxDB, thumbnailStorage)
	seriesDtoRepo := postgres.NewSeriesDtoRepository(app.SqlxDB)
	bookDtoRepo := postgres.NewBookDtoRepository(app.SqlxDB)
	referentialRepo := postgres.NewReferentialRepository(app.SqlxDB)
	historicalEventDtoRepo := postgres.NewHistoricalEventDtoRepository(app.SqlxDB.DB)
	readProgressDtoRepo := postgres.NewReadProgressDtoRepository(app.SqlxDB.DB)
	transientBookRepo := cache.NewTransientBookCache()
	app.TransientBookCache = transientBookRepo

	// 初始化 Metrics Provider (需要 Repository)
	metricsProvider, err := observability.NewMetricsProvider(
		seriesRepo,
		bookRepo,
		collectionRepo,
		readListRepo,
		sidecarRepo,
	)
	if err != nil {
		log.Printf("Failed to initialize metrics provider: %v", err)
	} else {
		app.Metrics = metricsProvider
	}

	// 创建 Gin 引擎
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()

	// 添加中间件
	router.Use(middleware.LoggerMiddleware())
	router.Use(middleware.RecoveryMiddleware())
	router.Use(middleware.CORSMiddlewareWithOrigins(app.Config.Cors.AllowedOrigins))
	router.Use(middleware.MaxUploadFileSizeBytesMiddleware(app.Config.MaxUploadFileSizeBytes))

	// 添加 Metrics 中间件
	if app.Metrics != nil {
		router.Use(middleware.MetricsMiddleware(app.Metrics))
	}

	// 创建 EventBus
	eventBus := events.NewEventBus(nil)
	app.EventBus = eventBus

	// 创建 JWT 服务
	jwtService := security.NewJWTService(security.JWTConfig{
		Secret:     app.Config.JWT.Secret,
		Expiration: app.Config.JWT.Expiration,
		Issuer:     "komga-next",
	})
	oidcManager := security.NewOIDCManager(app.Config.OIDC, app.Config.JWT.Secret, nil)

	// 创建工具
	archiverPool := archive.NewArchiverPool(30 * time.Second)
	app.ArchiverPool = archiverPool
	bookAnalyzer := media.NewBookAnalyzerWithPool(archiverPool, media.WithEpubDivinaLetterCountThreshold(app.Config.EpubDivinaLetterCountThreshold))
	bookConverter := service.NewBookConverter()
	taskService := service.NewTaskService(taskRepo)
	imageService := image.NewImageService()
	var settingsService *service.SettingsService

	// 创建 ThumbnailBook Repository (需要在 LibraryService 之前创建)
	thumbnailRepo := postgres.NewThumbnailBookRepository(app.SqlxDB, thumbnailStorage)

	// 创建 Service
	libraryService := service.NewLibraryService(
		libraryRepo, seriesRepo, bookRepo, mediaRepo, bookMetadataRepo, seriesMetadataRepo, thumbnailRepo, readProgressRepo, taskRepo, eventBus, app.Config.Scan.SkipUnchanged,
	)
	userService := service.NewUserService(userRepo, apiKeyRepo)
	bookService := service.NewBookServiceWithTaskRepo(bookRepo, bookMetadataRepo, mediaRepo, taskRepo, bookAnalyzer, eventBus, libraryRepo)
	seriesService := service.NewSeriesService(
		seriesRepo,
		libraryRepo,
		seriesMetadataRepo,
		bookRepo,
		bookMetadataAggregationRepo,
		readProgressRepo,
		collectionRepo,
		thumbnailSeriesRepo,
		mediaRepo,
		bookService,
		taskRepo,
		eventBus,
	)
	mediaService := service.NewMediaService(bookRepo, mediaRepo, bookMetadataRepo, bookAnalyzer, eventBus)
	readListService := service.NewReadListService(
		readListRepo,
		bookRepo,
		seriesRepo,
		eventBus,
		service.WithReadListRequestRepository(readListRequestRepo),
		service.WithReadListBookMetadataRepository(bookMetadataRepo),
		service.WithReadListMediaRepository(mediaRepo),
	)
	collectionService := service.NewCollectionService(collectionRepo, seriesRepo, eventBus)
	readProgressService := service.NewReadProgressServiceWithEventBus(readProgressRepo, bookRepo, mediaRepo, eventBus)

	// 创建 ThumbnailService (使用上面已创建的 thumbnailRepo)
	thumbnailService := service.NewThumbnailServiceWithStorage(
		bookRepo,
		seriesRepo,
		mediaRepo,
		thumbnailRepo,
		thumbnailSeriesRepo,
		thumbnailCollectionRepo,
		thumbnailReadListRepo,
		collectionRepo,
		readListRepo,
		bookAnalyzer,
		eventBus,
		thumbnailStorage,
		service.WithThumbnailLibraryRepository(libraryRepo),
		service.WithThumbnailImageProcessor(imageService),
		service.WithThumbnailSizeProvider(func(ctx context.Context) int {
			if settingsService == nil {
				return service.DefaultSettings.ThumbnailSize
			}
			return settingsService.GetThumbnailSize(ctx)
		}),
	)

	// 创建 Lifecycle Services
	metadataApplier := service.NewMetadataApplier()
	metadataAggregator := service.NewMetadataAggregator()
	localArtworkProvider := metadata.NewLocalArtworkProviderAdapter()
	localArtworkLifecycle := service.NewLocalArtworkLifecycle(localArtworkProvider)
	searchIndexLifecycle := search.NewSearchIndexLifecycle(app.SqlxDB)

	// 初始化 ScannerService (依赖 ThumbnailService 和 LocalArtworkLifecycle)
	scannerService := service.NewScannerService(libraryRepo, scanSessionRepo, seriesRepo, bookRepo, seriesMetadataRepo, bookMetadataRepo, mediaRepo, localArtworkLifecycle, thumbnailService, bookConverter, taskService, eventBus)
	transientBookLifecycle := service.NewTransientBookLifecycle(transientBookRepo, libraryRepo, service.WithTransientBookAnalyzer(bookAnalyzer))

	bookMetadataLifecycle := service.NewBookMetadataLifecycle(
		bookRepo,
		mediaRepo,
		bookMetadataRepo,
		libraryRepo,
		metadataApplier,
		eventBus,
		service.WithBookMetadataReadListAdder(readListService),
		service.WithBarcodeISBNProvider(metadata.NewBarcodeISBNProvider(bookAnalyzer)),
	)

	seriesMetadataLifecycle := service.NewSeriesMetadataLifecycle(
		seriesRepo,
		bookMetadataRepo,
		bookRepo,
		metadataAggregator,
		eventBus,
		service.WithSeriesMetadataProviderRepositories(libraryRepo, mediaRepo),
	)

	if svc, ok := libraryService.(interface {
		SetSeriesMetadataRefresher(service.SeriesMetadataRefresher)
	}); ok {
		svc.SetSeriesMetadataRefresher(&seriesRefreshRequester{intent: seriesRefreshIntent, coordinator: app.seriesRefresh})
	}

	// 创建 SSE Broker (需要在 Handler 之前创建以便注入)
	sseBroker := sse.NewBroker()
	app.SSEBroker = sseBroker

	// 创建 Task 处理
	taskHandler := taskhandler.NewHandler(
		scannerService,
		libraryService,
		mediaService,
		bookService,
		seriesService,
		bookMetadataLifecycle,
		seriesMetadataLifecycle,
		localArtworkLifecycle,
		searchIndexLifecycle,
		app.Metrics,
		sseBroker,
		thumbnailService,
		bookConverter,
		taskService,
	)
	taskHandler.SetSeriesMetadataRefresh(seriesRefreshIntent, postgres.NewSeriesMetadataRefreshWriter(app.SqlxDB))

	// 创建并注册 MetadataListener
	metadataListener := listener.NewMetadataListener(seriesRefreshWakeOnly{coordinator: app.seriesRefresh}, bookRepo)
	setupMetadataEventListeners(eventBus, metadataListener)

	// Determine initial pool size
	// 使用配置文件中的设置
	initialPoolSize := app.Config.Tasks.PoolSize

	// Determine polling interval
	pollingInterval := app.Config.Tasks.PollingInterval

	// 创建并启动 Task Pool（包含横向扩展配置）
	taskPool := task.NewPool(
		initialPoolSize,
		pollingInterval,
		taskRepo,
		taskHandler,
		task.WithHeartbeatInterval(app.Config.Tasks.HeartbeatInterval),
		task.WithStaleTimeout(app.Config.Tasks.StaleTimeout),
		task.WithRecoveryInterval(app.Config.Tasks.RecoveryInterval),
	)
	app.TaskPool = taskPool
	if queued, err := bookService.RequeuePendingFileDeletions(context.Background()); err != nil {
		log.Printf("Failed to requeue pending book file deletion tasks: %v", err)
	} else if queued > 0 {
		log.Printf("Requeued %d pending book file deletion tasks", queued)
	}

	// 创建 SettingsService
	settingsService = service.NewSettingsService(serverSettingsRepo, taskPool)

	// 注册 Metrics 依赖
	if app.Metrics != nil {
		app.Metrics.RegisterDB(app.SqlxDB)
		app.Metrics.RegisterTaskPool(taskPool)
		app.Metrics.RegisterSSEBroker(sseBroker)
	}

	// 注册 SSE 事件监听 - 统一映射所有领域事件到 SSE
	setupSSEEventListeners(eventBus, sseBroker)
	app.taskStatusRun = func(ctx context.Context) { broadcastTaskQueueStatus(ctx, sseBroker, taskRepo) }

	// 创建 Handler
	authHandler := handler.NewAuthHandler(userService, jwtService, nil, nil)
	libraryHandler := handler.NewLibraryHandler(libraryService)
	authActivityRepo := postgres.NewAuthenticationActivityRepository(app.SqlxDB)
	userHandler := handler.NewUserHandler(userService, jwtService, nil, authActivityRepo)
	oauth2Handler := handler.NewOAuth2HandlerWithDependencies(
		userService,
		jwtService,
		oidcManager,
		nil,
		app.Config.OAuth2AccountCreation,
		app.Config.OIDCEmailVerification,
		authActivityRepo,
	)
	seriesHandler := handler.NewSeriesHandler(seriesService, bookService,
		handler.WithSeriesThumbnailService(thumbnailService),
		handler.WithSeriesTaskRepo(taskRepo),
		handler.WithSeriesProgressService(readProgressService),
		handler.WithSeriesCollectionService(collectionService),
		handler.WithSeriesUserService(userService),
		handler.WithSeriesDtoRepo(seriesDtoRepo),
		handler.WithSeriesBookDtoRepo(bookDtoRepo),
		handler.WithSeriesReferentialRepo(referentialRepo),
	)
	bookHandler := handler.NewBookHandler(bookService,
		handler.WithMediaService(mediaService),
		handler.WithThumbnailService(thumbnailService),
		handler.WithProgressService(readProgressService),
		handler.WithSSEBroker(sseBroker),
		handler.WithTaskRepo(taskRepo),
		handler.WithSeriesService(seriesService),
		handler.WithBookUserService(userService),
		handler.WithBookDtoRepo(bookDtoRepo),
		handler.WithReadListRepo(readListRepo),
		handler.WithMetricsProvider(app.Metrics),
		handler.WithPageThumbnailProcessor(imageService),
	)
	readListHandler := handler.NewReadListHandlerWithOptions(readListService,
		handler.WithReadListUserService(userService),
		handler.WithReadListThumbnailService(thumbnailService),
		handler.WithReadListReadProgressDtoRepo(readProgressDtoRepo),
		handler.WithReadListBookService(bookService),
		handler.WithReadListProgressService(readProgressService),
		handler.WithReadListSeriesService(seriesService),
	)
	collectionHandler := handler.NewCollectionHandlerWithThumbnail(collectionService, seriesService, thumbnailService,
		handler.WithCollectionUserService(userService),
	)
	seriesV2Handler := handler.NewSeriesV2Handler(seriesService,
		handler.WithV2UserService(userService),
		handler.WithV2SeriesDtoRepo(seriesDtoRepo),
		handler.WithV2BookDtoRepo(bookDtoRepo),
		handler.WithV2BookService(bookService),
		handler.WithV2ProgressService(readProgressService),
		handler.WithV2ReadProgressDtoRepo(readProgressDtoRepo),
	)
	fileSystemHandler := handler.NewFileSystemHandler()
	referentialService := service.NewReferentialService(referentialRepo)
	referentialHandler := handler.NewReferentialHandler(seriesRepo, bookRepo, referentialService,
		handler.WithReferentialUserService(userService),
	)
	// 上报端口三源语义：显式 SERVER_PORT 环境变量为 configurationSource，实际绑定值为 effectiveValue
	var configServerPort *int
	if raw, explicitlySet := os.LookupEnv("SERVER_PORT"); explicitlySet {
		if parsed, convErr := strconv.Atoi(raw); convErr == nil {
			configServerPort = &parsed
		}
	}
	settingsHandler := handler.NewSettingsHandler(settingsService,
		handler.WithSettingsMaxUploadFileSizeBytes(app.Config.MaxUploadFileSizeBytes),
		handler.WithSettingsServerPortResolution(app.Config.Server.Port, configServerPort),
	)
	koboHandler := handler.NewKoboHandlerWithOptions(
		libraryService,
		seriesService,
		bookService,
		handler.WithKoboProgressService(readProgressService),
		handler.WithKoboReadListService(readListService),
	)
	transientBooksHandler := handler.NewTransientBooksHandler(transientBookLifecycle, transientBookRepo)
	syncPointHandler := handler.NewSyncPointHandler()
	koreaderHandler := koreaderapi.NewKoreaderSyncController(bookRepo, mediaRepo, readProgressService, userService)

	// 验证注入
	log.Printf("✅ ThumbnailService created and injected into handlers")

	// 创建 SSE Handler
	sseHandler := handler.NewSSEHandler(sseBroker)

	// 创建 Metrics Handler
	var metricsHandler *observability.MetricsHandler
	if app.Metrics != nil {
		metricsHandler = observability.NewMetricsHandler(app.Metrics)
	}

	// 创建健康检查和其他misc handler
	healthHandler := handler.NewHealthHandler()
	clientSettingsHandler := handler.NewClientSettingsHandler(clientSettingsRepo)
	announcementHandler := handler.NewAnnouncementHandler()
	releaseHandler := handler.NewReleaseHandler()
	taskHandlerAPI := handler.NewTaskHandler(taskRepo)
	historyHandler := handler.NewHistoryHandler(historicalEventDtoRepo)
	_ = handler.NewClaimInfoHandler(userService)

	// 创建 PageHash Handler
	pageHashRepo := postgres.NewPageHashRepository(app.SqlxDB)
	pageHashHandler := handler.NewPageHashHandler(pageHashRepo, bookService, taskService, imageService)
	taskHandler.SetPageHashRepository(pageHashRepo)

	// 创建 Fonts Handler
	fontsHandler := handler.NewFontsHandler(app.Config.Fonts.DataDirectory)

	// 公开路由
	publicAPI := router.Group("/api/v1")
	baseAuthConfig := middleware.AuthConfig{
		JWTService:       jwtService,
		UserService:      userService,
		AuthActivityRepo: authActivityRepo,
	}

	// 需要认证的路由
	authAPI := router.Group("/api/v1")
	authAPI.Use(middleware.AuthMiddleware(middleware.AuthConfig{
		JWTService:       baseAuthConfig.JWTService,
		UserService:      baseAuthConfig.UserService,
		AuthActivityRepo: baseAuthConfig.AuthActivityRepo,
		SkipPaths: []string{
			"/api/v1/login",
		},
	}))

	// V2 API
	authAPIV2 := router.Group("/api/v2")
	authAPIV2.Use(middleware.AuthMiddleware(baseAuthConfig))

	// 注册路由
	authHandler.RegisterRoutes(authAPI, publicAPI)
	oauth2Handler.RegisterRoutes(publicAPI, router)
	userHandler.RegisterRoutes(authAPI, publicAPI)
	userHandler.RegisterRoutesV2(authAPIV2)
	seriesV2Handler.RegisterRoutes(authAPIV2)
	libraryHandler.RegisterRoutes(authAPI)
	seriesHandler.RegisterRoutes(authAPI)
	bookHandler.RegisterRoutes(authAPI)

	readListHandler.RegisterRoutes(authAPI)
	collectionHandler.RegisterRoutes(authAPI)
	fileSystemHandler.RegisterRoutes(authAPI)
	referentialHandler.RegisterRoutes(authAPI)
	referentialHandler.RegisterRoutesV2(authAPIV2)
	settingsHandler.RegisterRoutes(authAPI) // Admin only check is inside handler implementation
	taskHandlerAPI.RegisterRoutes(authAPI)
	historyHandler.RegisterRoutes(authAPI)
	pageHashHandler.RegisterRoutes(authAPI)
	fontsHandler.RegisterRoutes(authAPI)
	transientBooksHandler.RegisterRoutes(authAPI)
	syncPointHandler.RegisterRoutes(authAPI)

	koboAPI := router.Group("")
	koboAPI.Use(
		middleware.InjectAPIKeyFromPathParam("authToken"),
		middleware.AuthMiddleware(baseAuthConfig),
		middleware.RequireRole(string(model.UserRoleKoboSync)),
	)
	koboHandler.RegisterRoutes(koboAPI)

	koreaderPublicAPI := router.Group("/koreader")
	koreaderHandler.RegisterPublicRoutes(koreaderPublicAPI)

	koreaderProtectedAPI := router.Group("/koreader")
	koreaderProtectedAPI.Use(
		middleware.InjectAPIKeyFromHeader("X-Auth-User"),
		middleware.AuthMiddleware(baseAuthConfig),
		middleware.RequireRole(string(model.UserRoleKoreaderSync)),
	)
	koreaderHandler.RegisterProtectedRoutes(koreaderProtectedAPI)

	// 注册健康检查和actuator路由（公开访问）
	healthHandler.RegisterRoutes(router)

	// 注册 OPDS 路由（Basic Auth + JWT + API Key 均支持，独立 group）
	opsHandler := handler.NewOPDSHandler(
		libraryService,
		seriesService,
		bookService,
		handler.WithOPDSUserService(userService),
		handler.WithOPDSOnDeckRepository(bookDtoRepo),
		handler.WithOPDSSeriesRepository(seriesDtoRepo),
		handler.WithOPDSCollectionService(collectionService),
		handler.WithOPDSReadListService(readListService),
		handler.WithOPDSReferentialRepository(referentialRepo),
		handler.WithOPDSBookHandler(bookHandler),
	)
	opdsAuthConfig := baseAuthConfig
	opdsAuthConfig.SkipPaths = append([]string{}, baseAuthConfig.SkipPaths...)
	opdsAuthConfig.SkipPaths = append(opdsAuthConfig.SkipPaths, "/opds/v2/auth")
	opdsGroup := router.Group("")
	opdsGroup.Use(middleware.OPDSAuthMiddleware(opdsAuthConfig))
	opsHandler.RegisterRoutes(opdsGroup)

	// Swagger 文档路由
	// 兼容 Java 版 Komga 的路径
	router.GET("/swagger-ui/index.html", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/swagger/index.html")
	})
	// router.GET("/swagger-ui", func(c *gin.Context) {
	// 	c.Redirect(http.StatusMovedPermanently, "/swagger/index.html")
	// })
	// 兼容常用的 /swagger 路径
	router.GET("/swagger", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/swagger/index.html")
	})
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.URL("/swagger/doc.json")))

	// 注册 Metrics 路由
	if metricsHandler != nil {
		metricsHandler.RegisterRoutes(router)
	}

	// 注册SSE路由（需认证）
	sseGroup := router.Group("")
	sseGroup.Use(middleware.AuthMiddleware(baseAuthConfig))
	sseHandler.RegisterRoutes(sseGroup)

	// 注册客户端设置路由（global/list 允许匿名读取 allowUnauthorized 设置）
	clientSettingsAuthConfig := baseAuthConfig
	clientSettingsHandler.RegisterRoutes(
		publicAPI,
		authAPI,
		middleware.AuthMiddleware(clientSettingsAuthConfig),
		middleware.OptionalAuthMiddleware(clientSettingsAuthConfig),
	)

	// 注册 announcements 和 releases 路由（公开访问）
	announcementHandler.RegisterRoutes(publicAPI)
	releaseHandler.RegisterRoutes(publicAPI)

	app.setupStaticFileServing(router)

	// 创建定时清理垃圾调度器 (每天凌晨 4 点执行)
	app.TrashCleanupScheduler = scheduler.NewTrashCleanupScheduler(libraryRepo, taskRepo, 4)

	app.Router = router
}

func (app *App) setupStaticFileServing(router *gin.Engine) {
	if app.Config.Server.StaticPath != "" {
		app.setupLocalStaticFileServing(router, app.Config.Server.StaticPath)
		return
	}
	app.setupEmbeddedStaticFileServing(router)
}

func (app *App) setupLocalStaticFileServing(router *gin.Engine, staticPath string) {
	log.Printf("Serving static assets from local path: %s", staticPath)
	router.NoRoute(newStaticAssetServer(http.Dir(staticPath), false).serveSPA)
}

func (app *App) setupEmbeddedStaticFileServing(router *gin.Engine) {
	log.Printf("Serving static assets from embedded filesystem")
	router.NoRoute(newStaticAssetServer(webui.GetFileSystem(), true).serveSPA)
}

// Run listens on the configured address and serves until Stop closes the listener.
func (app *App) Run() error {
	addr := fmt.Sprintf("%s:%d", app.Config.Server.Host, app.Config.Server.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return app.Serve(listener)
}

// Serve allows lifecycle tests to use an isolated local listener.
func (app *App) Serve(listener net.Listener) error {
	app.lifecycleMu.Lock()
	if app.server != nil || app.stopping {
		app.lifecycleMu.Unlock()
		_ = listener.Close()
		return errors.New("app already serving or stopping")
	}
	app.server = &http.Server{Handler: app.Router}
	app.serveDone = make(chan struct{})

	// 启动SSE broker
	if app.SSEBroker != nil {
		go app.SSEBroker.Run()
	}

	// 启动任务池
	if app.seriesRefresh != nil {
		app.seriesRefresh.Start()
	}
	if app.TaskPool != nil {
		app.TaskPool.Start(context.Background())
	}

	// 启动定时清理调度器
	if app.TrashCleanupScheduler != nil {
		app.TrashCleanupScheduler.Start(context.Background())
	}
	if app.taskStatusRun != nil {
		var statusCtx context.Context
		statusCtx, app.taskStatusCancel = context.WithCancel(context.Background())
		app.taskStatusDone = make(chan struct{})
		statusDone := app.taskStatusDone
		go func() {
			defer close(statusDone)
			app.taskStatusRun(statusCtx)
		}()
	}
	close(app.started)
	app.lifecycleMu.Unlock()
	err := app.server.Serve(listener)
	close(app.serveDone)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (app *App) Started() <-chan struct{} { return app.started }

// Stop closes task dispatch first, then HTTP and producers, while tasks keep heartbeating.
func (app *App) Stop(ctx context.Context) error {
	app.lifecycleMu.Lock()
	if app.stopping {
		done := app.stopDone
		app.lifecycleMu.Unlock()
		select {
		case <-done:
			return app.stopErr
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	app.stopping = true
	server, serveDone := app.server, app.serveDone
	app.lifecycleMu.Unlock()
	stopErr := app.stopDetails(ctx, server, serveDone)
	app.lifecycleMu.Lock()
	app.stopErr = stopErr
	close(app.stopDone)
	app.lifecycleMu.Unlock()
	return stopErr
}

func (app *App) stopDetails(ctx context.Context, server *http.Server, serveDone <-chan struct{}) error {
	poolDone, schedulerDone := app.beginRuntimeDrain(ctx)
	var stopErr error
	if app.SSEBroker != nil {
		app.SSEBroker.Stop()
	}
	httpDrained, httpErr := shutdownHTTP(ctx, server, serveDone)
	statusErr := awaitTaskStatusStop(ctx, app.taskStatusDone)
	refreshErr := app.seriesRefresh.Stop(ctx)
	schedulerErr := awaitStopResult(ctx, schedulerDone)
	poolErr := awaitStopResult(ctx, poolDone)
	stopErr = errors.Join(stopErr, httpErr, statusErr, refreshErr, schedulerErr, poolErr)
	if httpDrained && statusErr == nil && refreshErr == nil && schedulerErr == nil && poolErr == nil && (app.TaskPool == nil || app.TaskPool.RunningCount() == 0) {
		stopErr = errors.Join(stopErr, app.shutdownShared(ctx))
	}
	return stopErr
}

func (app *App) beginRuntimeDrain(ctx context.Context) (<-chan error, <-chan error) {
	if app.taskStatusCancel != nil {
		app.taskStatusCancel()
	}
	if app.seriesRefresh != nil && app.seriesRefresh.cancel != nil {
		app.seriesRefresh.cancel()
	}
	if app.TaskPool != nil {
		app.TaskPool.BeginDrain()
	}
	if app.TrashCleanupScheduler != nil {
		app.TrashCleanupScheduler.BeginDrain()
	}
	poolDone := make(chan error, 1)
	if app.TaskPool != nil {
		go func() { poolDone <- app.TaskPool.Stop(ctx) }()
	} else {
		poolDone <- nil
	}
	schedulerDone := make(chan error, 1)
	if app.TrashCleanupScheduler != nil {
		go func() { schedulerDone <- app.TrashCleanupScheduler.Stop(ctx) }()
	} else {
		schedulerDone <- nil
	}
	return poolDone, schedulerDone
}

func shutdownHTTP(ctx context.Context, server *http.Server, serveDone <-chan struct{}) (bool, error) {
	if server == nil {
		return true, nil
	}
	if err := server.Shutdown(ctx); err != nil {
		_ = server.Close()
		return false, err
	}
	select {
	case <-serveDone:
		return true, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func awaitStopResult(ctx context.Context, result <-chan error) error {
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func awaitTaskStatusStop(ctx context.Context, done <-chan struct{}) error {
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (app *App) shutdownShared(ctx context.Context) error {
	var stopErr error
	if app.ArchiverPool != nil {
		stopErr = errors.Join(stopErr, app.ArchiverPool.Stop(ctx))
	}
	if app.EventBus != nil {
		busDone := make(chan struct{})
		go func() { app.EventBus.Stop(); close(busDone) }()
		select {
		case <-busDone:
		case <-ctx.Done():
			stopErr = errors.Join(stopErr, ctx.Err())
		}
	}
	if app.Metrics != nil {
		stopErr = errors.Join(stopErr, app.Metrics.Shutdown(ctx))
	}
	if app.TransientBookCache != nil {
		stopErr = errors.Join(stopErr, app.TransientBookCache.Stop(ctx))
	}
	return stopErr
}

func setupMetadataEventListeners(eventBus *events.EventBus, metadataListener *listener.MetadataListener) {
	eventBus.SubscribeMultiple([]model.DomainEventType{
		model.DomainEventBookAdded,
		model.DomainEventBookUpdated,
		model.DomainEventBookDeleted,
		model.DomainEventBookImported,
	}, metadataListener.Handle)
}

// setupSSEEventListeners 统一设置所有领域事件到 SSE 广播的映射
func setupSSEEventListeners(eventBus *events.EventBus, sseBroker *sse.Broker) {
	// 领域事件类型到 SSE 事件类型的映射
	eventMapping := map[model.DomainEventType]string{
		// Library 事件
		model.DomainEventLibraryAdded:   sse.EventTypeLibraryAdded,
		model.DomainEventLibraryUpdated: sse.EventTypeLibraryChanged,
		model.DomainEventLibraryDeleted: sse.EventTypeLibraryDeleted,
		model.DomainEventLibraryScanned: sse.EventTypeLibraryScanned,

		// Series 事件
		model.DomainEventSeriesAdded:   sse.EventTypeSeriesAdded,
		model.DomainEventSeriesUpdated: sse.EventTypeSeriesChanged,
		model.DomainEventSeriesDeleted: sse.EventTypeSeriesDeleted,

		// Book 事件
		model.DomainEventBookAdded:   sse.EventTypeBookAdded,
		model.DomainEventBookUpdated: sse.EventTypeBookChanged,
		model.DomainEventBookDeleted: sse.EventTypeBookDeleted,

		// Collection 事件
		model.DomainEventCollectionAdded:   sse.EventTypeCollectionAdded,
		model.DomainEventCollectionUpdated: sse.EventTypeCollectionChanged,
		model.DomainEventCollectionDeleted: sse.EventTypeCollectionDeleted,

		// ReadList 事件
		model.DomainEventReadListAdded:   sse.EventTypeReadListAdded,
		model.DomainEventReadListUpdated: sse.EventTypeReadListChanged,
		model.DomainEventReadListDeleted: sse.EventTypeReadListDeleted,

		// Thumbnail 事件
		model.DomainEventThumbnailBookAdded:         sse.EventTypeThumbnailBookAdded,
		model.DomainEventThumbnailBookDeleted:       sse.EventTypeThumbnailBookDeleted,
		model.DomainEventThumbnailSeriesAdded:       sse.EventTypeThumbnailSeriesAdded,
		model.DomainEventThumbnailSeriesDeleted:     sse.EventTypeThumbnailSeriesDeleted,
		model.DomainEventThumbnailCollectionAdded:   sse.EventTypeThumbnailSeriesCollectionAdded,
		model.DomainEventThumbnailCollectionDeleted: sse.EventTypeThumbnailCollectionDeleted,
		model.DomainEventThumbnailReadListAdded:     sse.EventTypeThumbnailReadListAdded,
		model.DomainEventThumbnailReadListDeleted:   sse.EventTypeThumbnailReadListDeleted,
	}

	// 提取所有需要监听的事件类型
	eventTypes := make([]model.DomainEventType, 0, len(eventMapping))
	for eventType := range eventMapping {
		eventTypes = append(eventTypes, eventType)
	}

	// 订阅所有普通广播事件
	eventBus.SubscribeMultiple(eventTypes, func(ctx context.Context, event model.DomainEvent) {
		if sseType, ok := eventMapping[event.Type]; ok {
			sseBroker.Broadcast(sse.NewEvent(sseType, event.Payload))
		}
	})

	// 订阅仅管理员接收的事件 (BookImported)
	eventBus.Subscribe(model.DomainEventBookImported, func(ctx context.Context, event model.DomainEvent) {
		sseBroker.BroadcastToAdmins(sse.NewEvent(sse.EventTypeBookImported, event.Payload))
	})

	// 订阅用户特定事件 (ReadProgress)
	eventBus.SubscribeMultiple([]model.DomainEventType{
		model.DomainEventReadProgressChanged,
		model.DomainEventReadProgressDeleted,
		model.DomainEventReadProgressSeriesChanged,
		model.DomainEventReadProgressSeriesDeleted,
	}, func(ctx context.Context, event model.DomainEvent) {
		userID, _ := event.Payload["userId"].(string)
		if userID == "" {
			return
		}
		var sseType string
		switch event.Type {
		case model.DomainEventReadProgressChanged:
			sseType = sse.EventTypeReadProgressChanged
		case model.DomainEventReadProgressDeleted:
			sseType = sse.EventTypeReadProgressDeleted
		case model.DomainEventReadProgressSeriesChanged:
			sseType = sse.EventTypeReadProgressSChanged
		case model.DomainEventReadProgressSeriesDeleted:
			sseType = sse.EventTypeReadProgressSDeleted
		}
		sseBroker.BroadcastToUser(userID, sse.NewEvent(sseType, event.Payload))
	})

	// 订阅 SessionExpired 事件 (仅向特定用户广播)
	eventBus.Subscribe(model.DomainEventSessionExpired, func(ctx context.Context, event model.DomainEvent) {
		userID, _ := event.Payload["userId"].(string)
		if userID != "" {
			sseBroker.BroadcastToUser(userID, sse.NewEvent(sse.EventTypeSessionExpired, event.Payload))
		}
	})

}

func broadcastTaskQueueStatus(ctx context.Context, broker *sse.Broker, taskRepo repository.TaskRepository) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("TaskQueueStatus broadcast panic recovered: %v", r)
		}
	}()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if broker.AdminClientCount() == 0 {
				continue
			}
			counts, err := taskRepo.CountByType(ctx)
			if err != nil || ctx.Err() != nil {
				continue
			}
			total := int64(0)
			for _, count := range counts {
				total += count
			}
			broker.BroadcastToAdmins(sse.NewEvent(sse.EventTypeTaskQueue, map[string]interface{}{
				"count": total, "countByType": counts,
			}))
		}
	}
}
