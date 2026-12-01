package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	// 设置测试环境变量
	os.Setenv("SERVER_HOST", "127.0.0.1")
	os.Setenv("SERVER_PORT", "8080")
	os.Setenv("DATABASE_HOST", "localhost")
	os.Setenv("DATABASE_PORT", "5432")
	os.Setenv("DATABASE_NAME", "komga_test")
	os.Setenv("DATABASE_USER", "testuser")
	os.Setenv("DATABASE_PASSWORD", "testpass")
	os.Setenv("DATABASE_SSLMODE", "disable")
	os.Setenv("JWT_SECRET", "test-secret-key")
	os.Setenv("JWT_EXPIRATION", "12h")
	os.Setenv("LOG_LEVEL", "debug")
	os.Setenv("LOG_FORMAT", "text")
	os.Setenv("THUMBNAILS_DIR", "/tmp/thumbnails")

	defer func() {
		// 清理环境变量
		os.Unsetenv("SERVER_HOST")
		os.Unsetenv("SERVER_PORT")
		os.Unsetenv("DATABASE_HOST")
		os.Unsetenv("DATABASE_PORT")
		os.Unsetenv("DATABASE_NAME")
		os.Unsetenv("DATABASE_USER")
		os.Unsetenv("DATABASE_PASSWORD")
		os.Unsetenv("DATABASE_SSLMODE")
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("JWT_EXPIRATION")
		os.Unsetenv("LOG_LEVEL")
		os.Unsetenv("LOG_FORMAT")
		os.Unsetenv("THUMBNAILS_DIR")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	// 验证服务器配置
	if cfg.Server.Host != "127.0.0.1" {
		t.Errorf("Server.Host = %s, want 127.0.0.1", cfg.Server.Host)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("Server.Port = %d, want 8080", cfg.Server.Port)
	}

	// 验证数据库配置
	if cfg.Database.Host != "localhost" {
		t.Errorf("Database.Host = %s, want localhost", cfg.Database.Host)
	}
	if cfg.Database.Port != 5432 {
		t.Errorf("Database.Port = %d, want 5432", cfg.Database.Port)
	}
	if cfg.Database.Name != "komga_test" {
		t.Errorf("Database.Name = %s, want komga_test", cfg.Database.Name)
	}
	if cfg.Database.User != "testuser" {
		t.Errorf("Database.User = %s, want testuser", cfg.Database.User)
	}
	if cfg.Database.Password != "testpass" {
		t.Errorf("Database.Password = %s, want testpass", cfg.Database.Password)
	}
	if cfg.Database.SSLMode != "disable" {
		t.Errorf("Database.SSLMode = %s, want disable", cfg.Database.SSLMode)
	}

	// 验证JWT配置
	if cfg.JWT.Secret != "test-secret-key" {
		t.Errorf("JWT.Secret = %s, want test-secret-key", cfg.JWT.Secret)
	}
	if cfg.JWT.Expiration != 12*time.Hour {
		t.Errorf("JWT.Expiration = %v, want 12h", cfg.JWT.Expiration)
	}

	// 验证日志配置
	if cfg.Log.Level != "debug" {
		t.Errorf("Log.Level = %s, want debug", cfg.Log.Level)
	}
	if cfg.Log.Format != "text" {
		t.Errorf("Log.Format = %s, want text", cfg.Log.Format)
	}

	// 验证存储配置
	if cfg.Storage.ThumbnailsDir != "/tmp/thumbnails" {
		t.Errorf("Storage.ThumbnailsDir = %s, want /tmp/thumbnails", cfg.Storage.ThumbnailsDir)
	}
}

func TestLoad_MissingJWTSecret(t *testing.T) {
	// 确保 JWT_SECRET 未设置
	os.Unsetenv("JWT_SECRET")

	_, err := Load()
	if err == nil {
		t.Error("Load() should fail when JWT_SECRET is missing")
	}
}

func TestLoad_InvalidPort(t *testing.T) {
	os.Setenv("SERVER_PORT", "invalid")
	os.Setenv("JWT_SECRET", "test")
	defer func() {
		os.Unsetenv("SERVER_PORT")
		os.Unsetenv("JWT_SECRET")
	}()

	_, err := Load()
	if err == nil {
		t.Error("Load() should fail when SERVER_PORT is invalid")
	}
}

func TestDatabaseConfig_DSN(t *testing.T) {
	cfg := &DatabaseConfig{
		Host:     "localhost",
		Port:     5432,
		Name:     "komga",
		User:     "user",
		Password: "pass",
		SSLMode:  "disable",
	}

	expected := "host=localhost port=5432 user=user password=pass dbname=komga sslmode=disable"
	if dsn := cfg.DSN(); dsn != expected {
		t.Errorf("DSN() = %s, want %s", dsn, expected)
	}
}

func TestGetEnv_DefaultValue(t *testing.T) {
	// 确保环境变量未设置
	os.Unsetenv("TEST_NONEXISTENT_VAR")

	result := getEnv("TEST_NONEXISTENT_VAR", "default")
	if result != "default" {
		t.Errorf("getEnv() = %s, want default", result)
	}
}

func TestGetEnv_ExistingValue(t *testing.T) {
	os.Setenv("TEST_EXISTING_VAR", "actual")
	defer os.Unsetenv("TEST_EXISTING_VAR")

	result := getEnv("TEST_EXISTING_VAR", "default")
	if result != "actual" {
		t.Errorf("getEnv() = %s, want actual", result)
	}
}

func TestLoad_CorsConfig(t *testing.T) {
	os.Setenv("JWT_SECRET", "test-secret")
	os.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:8080,http://example.com")
	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("CORS_ALLOWED_ORIGINS")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if len(cfg.Cors.AllowedOrigins) != 2 {
		t.Errorf("Cors.AllowedOrigins length = %d, want 2", len(cfg.Cors.AllowedOrigins))
	}
	if cfg.Cors.AllowedOrigins[0] != "http://localhost:8080" {
		t.Errorf("Cors.AllowedOrigins[0] = %s, want http://localhost:8080", cfg.Cors.AllowedOrigins[0])
	}
}

func TestLoad_KoboConfig(t *testing.T) {
	os.Setenv("JWT_SECRET", "test-secret")
	os.Setenv("KOBO_SYNC_ITEM_LIMIT", "200")
	os.Setenv("KOBO_KEPUBIFY_PATH", "/usr/bin/kepubify")
	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("KOBO_SYNC_ITEM_LIMIT")
		os.Unsetenv("KOBO_KEPUBIFY_PATH")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if cfg.Kobo.SyncItemLimit != 200 {
		t.Errorf("Kobo.SyncItemLimit = %d, want 200", cfg.Kobo.SyncItemLimit)
	}
	if cfg.Kobo.KepubifyPath != "/usr/bin/kepubify" {
		t.Errorf("Kobo.KepubifyPath = %s, want /usr/bin/kepubify", cfg.Kobo.KepubifyPath)
	}
}

func TestLoad_GlobalConfig(t *testing.T) {
	os.Setenv("JWT_SECRET", "test-secret")
	os.Setenv("EPUB_DIVINA_LETTER_COUNT_THRESHOLD", "20")
	os.Setenv("OAUTH2_ACCOUNT_CREATION", "true")
	os.Setenv("OIDC_EMAIL_VERIFICATION", "false")
	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("EPUB_DIVINA_LETTER_COUNT_THRESHOLD")
		os.Unsetenv("OAUTH2_ACCOUNT_CREATION")
		os.Unsetenv("OIDC_EMAIL_VERIFICATION")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if cfg.EpubDivinaLetterCountThreshold != 20 {
		t.Errorf("EpubDivinaLetterCountThreshold = %d, want 20", cfg.EpubDivinaLetterCountThreshold)
	}
	if cfg.OAuth2AccountCreation != true {
		t.Errorf("OAuth2AccountCreation = %v, want true", cfg.OAuth2AccountCreation)
	}
	if cfg.OIDCEmailVerification != false {
		t.Errorf("OIDCEmailVerification = %v, want false", cfg.OIDCEmailVerification)
	}
}

func TestLoad_OIDCConfig(t *testing.T) {
	os.Setenv("JWT_SECRET", "test-secret")
	os.Setenv("OIDC_PROVIDER_NAME", "Authelia")
	os.Setenv("OIDC_REGISTRATION_ID", "authelia")
	os.Setenv("OIDC_ISSUER_URI", "https://auth.example.com")
	os.Setenv("OIDC_CLIENT_ID", "komga")
	os.Setenv("OIDC_CLIENT_SECRET", "super-secret")
	os.Setenv("OIDC_REDIRECT_URI", "https://komga.example.com/login/oauth2/code/authelia")
	os.Setenv("OIDC_SCOPES", "openid,profile,email")
	os.Setenv("OIDC_USE_USERINFO", "false")
	defer func() {
		os.Unsetenv("JWT_SECRET")
		os.Unsetenv("OIDC_PROVIDER_NAME")
		os.Unsetenv("OIDC_REGISTRATION_ID")
		os.Unsetenv("OIDC_ISSUER_URI")
		os.Unsetenv("OIDC_CLIENT_ID")
		os.Unsetenv("OIDC_CLIENT_SECRET")
		os.Unsetenv("OIDC_REDIRECT_URI")
		os.Unsetenv("OIDC_SCOPES")
		os.Unsetenv("OIDC_USE_USERINFO")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if !cfg.OIDC.Enabled() {
		t.Fatal("OIDC should be enabled with full config")
	}
	if cfg.OIDC.Name != "Authelia" {
		t.Errorf("OIDC.Name = %s, want Authelia", cfg.OIDC.Name)
	}
	if cfg.OIDC.RegistrationID != "authelia" {
		t.Errorf("OIDC.RegistrationID = %s, want authelia", cfg.OIDC.RegistrationID)
	}
	if cfg.OIDC.IssuerURI != "https://auth.example.com" {
		t.Errorf("OIDC.IssuerURI = %s", cfg.OIDC.IssuerURI)
	}
	if cfg.OIDC.ClientID != "komga" {
		t.Errorf("OIDC.ClientID = %s", cfg.OIDC.ClientID)
	}
	if cfg.OIDC.ClientSecret != "super-secret" {
		t.Errorf("OIDC.ClientSecret = %s", cfg.OIDC.ClientSecret)
	}
	if cfg.OIDC.RedirectURI != "https://komga.example.com/login/oauth2/code/authelia" {
		t.Errorf("OIDC.RedirectURI = %s", cfg.OIDC.RedirectURI)
	}
	if cfg.OIDC.UseUserInfo {
		t.Errorf("OIDC.UseUserInfo = %v, want false", cfg.OIDC.UseUserInfo)
	}
	if len(cfg.OIDC.Scopes) != 3 || cfg.OIDC.Scopes[0] != "openid" || cfg.OIDC.Scopes[2] != "email" {
		t.Errorf("OIDC.Scopes = %#v", cfg.OIDC.Scopes)
	}
}

func TestSplitAndTrim(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		sep      string
		expected []string
	}{
		{"empty", "", ",", nil},
		{"single", "hello", ",", []string{"hello"}},
		{"multiple", "a,b,c", ",", []string{"a", "b", "c"}},
		{"with spaces", " a , b , c ", ",", []string{"a", "b", "c"}},
		{"empty parts", "a,,b", ",", []string{"a", "b"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := splitAndTrim(tt.input, tt.sep)
			if len(result) != len(tt.expected) {
				t.Errorf("splitAndTrim(%q, %q) = %v, want %v", tt.input, tt.sep, result, tt.expected)
				return
			}
			for i := range result {
				if result[i] != tt.expected[i] {
					t.Errorf("splitAndTrim(%q, %q)[%d] = %q, want %q", tt.input, tt.sep, i, result[i], tt.expected[i])
				}
			}
		})
	}
}

func TestParseDurationEnv_Invalid(t *testing.T) {
	t.Setenv("TEST_DURATION_ENV", "invalid")

	if _, err := parseDurationEnv("TEST_DURATION_ENV", "1s"); err == nil {
		t.Fatal("parseDurationEnv should fail for invalid duration")
	}
}

func TestClampTaskPoolSize(t *testing.T) {
	tests := []struct {
		input int
		want  int
	}{
		{input: -1, want: 1},
		{input: 0, want: 1},
		{input: 8, want: 8},
		{input: 99, want: 16},
	}

	for _, tt := range tests {
		if got := clampTaskPoolSize(tt.input); got != tt.want {
			t.Fatalf("clampTaskPoolSize(%d) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestLoadTasksConfig(t *testing.T) {
	t.Run("clamps pool size and derives tasks DB name", func(t *testing.T) {
		t.Setenv("TASK_POOL_SIZE", "99")
		t.Setenv("TASK_POOL_POLLING_INTERVAL", "6s")
		t.Setenv("TASK_HEARTBEAT_INTERVAL", "40s")
		t.Setenv("TASK_STALE_TIMEOUT", "6m")
		t.Setenv("TASK_RECOVERY_INTERVAL", "2m")

		cfg := &Config{Database: DatabaseConfig{Name: "komga"}}
		if err := loadTasksConfig(cfg); err != nil {
			t.Fatalf("loadTasksConfig failed: %v", err)
		}

		if cfg.Tasks.PoolSize != 16 {
			t.Fatalf("Tasks.PoolSize = %d, want 16", cfg.Tasks.PoolSize)
		}
		if cfg.Tasks.PollingInterval != 6*time.Second {
			t.Fatalf("Tasks.PollingInterval = %v, want 6s", cfg.Tasks.PollingInterval)
		}
	})

	t.Run("invalid pool size returns error", func(t *testing.T) {
		t.Setenv("TASK_POOL_SIZE", "invalid")
		cfg := &Config{Database: DatabaseConfig{Name: "komga"}}
		if err := loadTasksConfig(cfg); err == nil {
			t.Fatal("loadTasksConfig should fail for invalid TASK_POOL_SIZE")
		}
	})
}

func TestLoadRuntimeConfig(t *testing.T) {
	t.Run("success path populates runtime config", func(t *testing.T) {
		t.Setenv("DATA_DIR", "/tmp/data-root")
		t.Setenv("EPUB_DIVINA_LETTER_COUNT_THRESHOLD", "21")
		t.Setenv("KOBO_SYNC_ITEM_LIMIT", "120")
		t.Setenv("SCAN_SKIP_UNCHANGED", "true")
		t.Setenv("FONTS_DATA_DIRECTORY", "/tmp/fonts")

		cfg := &Config{}
		if err := loadRuntimeConfig(cfg); err != nil {
			t.Fatalf("loadRuntimeConfig failed: %v", err)
		}

		if cfg.Scan.SkipUnchanged != true {
			t.Fatalf("Scan.SkipUnchanged = %v, want true", cfg.Scan.SkipUnchanged)
		}
		if cfg.Kobo.SyncItemLimit != 120 {
			t.Fatalf("Kobo.SyncItemLimit = %d, want 120", cfg.Kobo.SyncItemLimit)
		}
		if cfg.Fonts.DataDirectory != "/tmp/fonts" {
			t.Fatalf("Fonts.DataDirectory = %q, want /tmp/fonts", cfg.Fonts.DataDirectory)
		}
	})

	t.Run("error path bubbles up loader error", func(t *testing.T) {
		t.Setenv("EPUB_DIVINA_LETTER_COUNT_THRESHOLD", "not-a-number")
		cfg := &Config{}
		if err := loadRuntimeConfig(cfg); err == nil {
			t.Fatal("loadRuntimeConfig should fail when EPUB_DIVINA_LETTER_COUNT_THRESHOLD is invalid")
		}
	})
}

func TestLoadEnvFile(t *testing.T) {
	t.Run("loads .env from current directory", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)
		envPath := filepath.Join(dir, ".env")
		if err := os.WriteFile(envPath, []byte("LOAD_ENV_FILE_TEST=from-file\n"), 0o644); err != nil {
			t.Fatalf("write .env failed: %v", err)
		}
		t.Setenv("LOAD_ENV_FILE_TEST", "")

		loadEnvFile()

		if got := os.Getenv("LOAD_ENV_FILE_TEST"); got != "from-file" {
			t.Fatalf("LOAD_ENV_FILE_TEST = %q, want %q", got, "from-file")
		}
	})

	t.Run("invalid .env does not panic", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)
		envPath := filepath.Join(dir, ".env")
		if err := os.WriteFile(envPath, []byte("INVALID_LINE\n"), 0o644); err != nil {
			t.Fatalf("write invalid .env failed: %v", err)
		}

		loadEnvFile()
	})
}
