package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config 应用程序配置 (对应 KomgaProperties)
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Tasks    TasksConfig
	JWT      JWTConfig
	OIDC     OIDCProviderConfig
	Log      LogConfig
	Storage  StorageConfig
	Cors     CorsConfig
	Kobo     KoboConfig
	Fonts    FontsConfig
	Scan     ScanConfig

	// 全局配置
	EpubDivinaLetterCountThreshold int
	OAuth2AccountCreation          bool
	OIDCEmailVerification          bool
	MaxUploadFileSizeBytes         int64
}

// ServerConfig 服务器配置
type ServerConfig struct {
	Port       int
	Host       string
	StaticPath string
}

// TasksConfig 任务配置
type TasksConfig struct {
	PoolSize          int
	PollingInterval   time.Duration
	HeartbeatInterval time.Duration // 心跳间隔
	StaleTimeout      time.Duration // 超时阈值
	RecoveryInterval  time.Duration // 回收检查间隔
}

// DatabaseConfig 数据库配置 (对应 KomgaProperties.Database)
type DatabaseConfig struct {
	Host            string
	Port            int
	Name            string
	User            string
	Password        string
	SSLMode         string
	MaxIdleConns    int
	MaxOpenConns    int
	ConnMaxLifetime time.Duration
	BatchChunkSize  int
	Debug           bool
}

// JWTConfig JWT配置
type JWTConfig struct {
	Secret     string
	Expiration time.Duration
}

// OIDCProviderConfig OIDC 提供商配置（当前单提供商模式）
type OIDCProviderConfig struct {
	Name           string
	RegistrationID string
	IssuerURI      string
	ClientID       string
	ClientSecret   string
	RedirectURI    string
	Scopes         []string
	UseUserInfo    bool
}

// Enabled 返回 OIDC 提供商是否已完整配置
func (c OIDCProviderConfig) Enabled() bool {
	return c.IssuerURI != "" &&
		c.ClientID != "" &&
		c.ClientSecret != "" &&
		c.RedirectURI != ""
}

// LogConfig 日志配置
type LogConfig struct {
	Level  string
	Format string
}

// StorageConfig 存储配置
type StorageConfig struct {
	ThumbnailsDir string
	DataDir       string
}

// CorsConfig CORS配置 (对应 KomgaProperties.Cors)
type CorsConfig struct {
	AllowedOrigins []string
}

// KoboConfig Kobo设备配置 (对应 KomgaProperties.Kobo)
type KoboConfig struct {
	SyncItemLimit int
	KepubifyPath  string
}

// FontsConfig 字体配置 (对应 KomgaProperties.Fonts)
type FontsConfig struct {
	DataDirectory string
}

// ScanConfig 扫描配置
type ScanConfig struct {
	// SkipUnchanged 如果为 true，跳过文件修改时间未变化且已分析的书籍
	SkipUnchanged bool
}

func parseIntEnv(key, defaultValue string) (int, error) {
	value, err := strconv.Atoi(getEnv(key, defaultValue))
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", key, err)
	}
	return value, nil
}

func parseDurationEnv(key, defaultValue string) (time.Duration, error) {
	value, err := time.ParseDuration(getEnv(key, defaultValue))
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", key, err)
	}
	return value, nil
}

func loadEnvFile() {
	if err := godotenv.Overload(); err != nil {
		if !os.IsNotExist(err) {
			fmt.Printf("⚠️  Failed to load .env file: %v\n", err)
		}
		return
	}
	fmt.Println("✅  Loaded .env file (overloaded env vars)")
}

func loadServerConfig(cfg *Config) error {
	port, err := parseIntEnv("SERVER_PORT", "25600")
	if err != nil {
		return err
	}

	cfg.Server.Host = getEnv("SERVER_HOST", "0.0.0.0")
	cfg.Server.Port = port
	cfg.Server.StaticPath = getEnv("STATIC_PATH", "")
	return nil
}

func loadDatabaseConfig(cfg *Config) error {
	dbPort, err := parseIntEnv("DATABASE_PORT", "5432")
	if err != nil {
		return err
	}
	maxIdleConns, err := parseIntEnv("DATABASE_MAX_IDLE_CONNS", "3")
	if err != nil {
		return err
	}
	maxOpenConns, err := parseIntEnv("DATABASE_MAX_OPEN_CONNS", "10")
	if err != nil {
		return err
	}
	connMaxLifetime, err := parseDurationEnv("DATABASE_CONN_MAX_LIFETIME", "5m")
	if err != nil {
		return err
	}
	batchChunkSize, err := parseIntEnv("DATABASE_BATCH_CHUNK_SIZE", "1000")
	if err != nil {
		return err
	}

	cfg.Database.Host = getEnv("DATABASE_HOST", "localhost")
	cfg.Database.Port = dbPort
	cfg.Database.Name = getEnv("DATABASE_NAME", "komga")
	cfg.Database.User = getEnv("DATABASE_USER", "postgres")
	cfg.Database.Password = getEnv("DATABASE_PASSWORD", "")
	cfg.Database.SSLMode = getEnv("DATABASE_SSLMODE", "disable")
	cfg.Database.MaxIdleConns = maxIdleConns
	cfg.Database.MaxOpenConns = maxOpenConns
	cfg.Database.ConnMaxLifetime = connMaxLifetime
	cfg.Database.Debug = getEnv("DATABASE_DEBUG", "false") == "true"
	cfg.Database.BatchChunkSize = batchChunkSize
	return nil
}

func clampTaskPoolSize(size int) int {
	if size < 1 {
		return 1
	}
	if size > 16 {
		return 16
	}
	return size
}

func loadTasksConfig(cfg *Config) error {
	poolSize, err := parseIntEnv("TASK_POOL_SIZE", "1")
	if err != nil {
		return err
	}
	pollingInterval, err := parseDurationEnv("TASK_POOL_POLLING_INTERVAL", "5s")
	if err != nil {
		return err
	}
	heartbeatInterval, err := parseDurationEnv("TASK_HEARTBEAT_INTERVAL", "30s")
	if err != nil {
		return err
	}
	staleTimeout, err := parseDurationEnv("TASK_STALE_TIMEOUT", "5m")
	if err != nil {
		return err
	}
	recoveryInterval, err := parseDurationEnv("TASK_RECOVERY_INTERVAL", "1m")
	if err != nil {
		return err
	}

	cfg.Tasks.PoolSize = clampTaskPoolSize(poolSize)
	cfg.Tasks.PollingInterval = pollingInterval
	cfg.Tasks.HeartbeatInterval = heartbeatInterval
	cfg.Tasks.StaleTimeout = staleTimeout
	cfg.Tasks.RecoveryInterval = recoveryInterval
	return nil
}

func loadJWTConfig(cfg *Config) error {
	cfg.JWT.Secret = getEnv("JWT_SECRET", "")
	if cfg.JWT.Secret == "" {
		return fmt.Errorf("JWT_SECRET is required")
	}

	expiration, err := parseDurationEnv("JWT_EXPIRATION", "24h")
	if err != nil {
		return err
	}
	cfg.JWT.Expiration = expiration
	return nil
}

func loadLogConfig(cfg *Config) error {
	cfg.Log.Level = getEnv("LOG_LEVEL", "info")
	cfg.Log.Format = getEnv("LOG_FORMAT", "json")
	return nil
}

func loadStorageConfig(cfg *Config) error {
	cfg.Storage.DataDir = getEnv("DATA_DIR", "./data")
	cfg.Storage.ThumbnailsDir = getEnv("THUMBNAILS_DIR", cfg.Storage.DataDir+"/thumbnails")
	return nil
}

func loadGlobalConfig(cfg *Config) error {
	epubThreshold, err := parseIntEnv("EPUB_DIVINA_LETTER_COUNT_THRESHOLD", "15")
	if err != nil {
		return err
	}
	if epubThreshold < 0 {
		return fmt.Errorf("EPUB_DIVINA_LETTER_COUNT_THRESHOLD must be nonnegative")
	}

	maxUploadBytes, err := parseIntEnv("MAX_UPLOAD_FILE_SIZE_BYTES", "10485760")
	if err != nil {
		return err
	}
	if maxUploadBytes <= 0 {
		return fmt.Errorf("MAX_UPLOAD_FILE_SIZE_BYTES must be positive")
	}

	cfg.EpubDivinaLetterCountThreshold = epubThreshold
	cfg.OAuth2AccountCreation = getEnv("OAUTH2_ACCOUNT_CREATION", "false") == "true"
	cfg.OIDCEmailVerification = getEnv("OIDC_EMAIL_VERIFICATION", "true") == "true"
	cfg.MaxUploadFileSizeBytes = int64(maxUploadBytes)
	return nil
}

func loadOIDCConfig(cfg *Config) error {
	cfg.OIDC.Name = getEnv("OIDC_PROVIDER_NAME", "Authelia")
	cfg.OIDC.RegistrationID = getEnv("OIDC_REGISTRATION_ID", "authelia")
	cfg.OIDC.IssuerURI = getEnv("OIDC_ISSUER_URI", "")
	cfg.OIDC.ClientID = getEnv("OIDC_CLIENT_ID", "")
	cfg.OIDC.ClientSecret = getEnv("OIDC_CLIENT_SECRET", "")
	cfg.OIDC.RedirectURI = getEnv("OIDC_REDIRECT_URI", "")
	cfg.OIDC.UseUserInfo = getEnv("OIDC_USE_USERINFO", "true") == "true"
	cfg.OIDC.Scopes = splitAndTrim(getEnv("OIDC_SCOPES", "openid,profile,email"), ",")
	if len(cfg.OIDC.Scopes) == 0 {
		cfg.OIDC.Scopes = []string{"openid", "profile", "email"}
	}
	return nil
}

func loadCorsConfig(cfg *Config) error {
	corsOrigins := getEnv("CORS_ALLOWED_ORIGINS", "")
	if corsOrigins != "" {
		cfg.Cors.AllowedOrigins = splitAndTrim(corsOrigins, ",")
	}
	return nil
}

func loadKoboConfig(cfg *Config) error {
	syncLimit, err := parseIntEnv("KOBO_SYNC_ITEM_LIMIT", "100")
	if err != nil {
		return err
	}
	cfg.Kobo.SyncItemLimit = syncLimit
	cfg.Kobo.KepubifyPath = getEnv("KOBO_KEPUBIFY_PATH", "")
	return nil
}

func loadFontsConfig(cfg *Config) error {
	cfg.Fonts.DataDirectory = getEnv("FONTS_DATA_DIRECTORY", cfg.Storage.DataDir+"/fonts")
	return nil
}

func loadScanConfig(cfg *Config) error {
	cfg.Scan.SkipUnchanged = getEnv("SCAN_SKIP_UNCHANGED", "false") == "true"
	return nil
}

func loadRuntimeConfig(cfg *Config) error {
	loaders := []func(*Config) error{
		loadLogConfig,
		loadStorageConfig,
		loadGlobalConfig,
		loadOIDCConfig,
		loadCorsConfig,
		loadKoboConfig,
		loadFontsConfig,
		loadScanConfig,
	}

	for _, loader := range loaders {
		if err := loader(cfg); err != nil {
			return err
		}
	}
	return nil
}

// Load 从环境变量加载配置
func Load() (*Config, error) {
	loadEnvFile()
	cfg := &Config{}
	loaders := []func(*Config) error{
		loadServerConfig,
		loadDatabaseConfig,
		loadTasksConfig,
		loadJWTConfig,
		loadRuntimeConfig,
	}

	for _, loader := range loaders {
		if err := loader(cfg); err != nil {
			return nil, err
		}
	}

	return cfg, nil
}

// DSN 返回数据库连接字符串
func (c *DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		c.Host, c.Port, c.User, c.Password, c.Name, c.SSLMode,
	)
}

// getEnv 获取环境变量，如果不存在则返回默认值
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// splitAndTrim 分割字符串并去除空白
func splitAndTrim(s, sep string) []string {
	parts := make([]string, 0)
	for _, p := range splitString(s, sep) {
		trimmed := trimSpace(p)
		if trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return parts
}

// splitString 分割字符串
func splitString(s, sep string) []string {
	if s == "" {
		return nil
	}
	result := make([]string, 0)
	start := 0
	for i := 0; i <= len(s)-len(sep); i++ {
		if s[i:i+len(sep)] == sep {
			result = append(result, s[start:i])
			start = i + len(sep)
			i += len(sep) - 1
		}
	}
	result = append(result, s[start:])
	return result
}

// trimSpace 去除首尾空白
func trimSpace(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}
