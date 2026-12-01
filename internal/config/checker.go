package config

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
)

// ConfigurationChecker 配置检查器
type ConfigurationChecker struct{}

// NewConfigurationChecker 创建配置检查器
func NewConfigurationChecker() *ConfigurationChecker {
	return &ConfigurationChecker{}
}

// CheckResult 检查结果
type CheckResult struct {
	Name    string `json:"name"`
	Status  string `json:"status"` // ok, warning, error
	Message string `json:"message,omitempty"`
}

// CheckAll 检查所有配置
func (c *ConfigurationChecker) CheckAll() []CheckResult {
	var results []CheckResult

	// 检查数据库连接
	results = append(results, c.checkDatabase())

	// 检查临时目录
	results = append(results, c.checkTempDirectory())

	// 检查数据目录
	results = append(results, c.checkDataDirectory())

	return results
}

// checkDatabase 检查数据库
func (c *ConfigurationChecker) checkDatabase() CheckResult {
	dbHost := os.Getenv("DB_HOST")
	if dbHost == "" {
		return CheckResult{
			Name:    "database",
			Status:  "warning",
			Message: "DB_HOST not configured, using default localhost",
		}
	}
	return CheckResult{
		Name:   "database",
		Status: "ok",
	}
}

// checkTempDirectory 检查临时目录
func (c *ConfigurationChecker) checkTempDirectory() CheckResult {
	tempDir := os.TempDir()

	// 检查是否可写
	testFile := filepath.Join(tempDir, ".komga-test")
	f, err := os.Create(testFile)
	if err != nil {
		return CheckResult{
			Name:    "temp_directory",
			Status:  "error",
			Message: fmt.Sprintf("Cannot write to temp directory: %s", tempDir),
		}
	}
	f.Close()
	os.Remove(testFile)

	return CheckResult{
		Name:   "temp_directory",
		Status: "ok",
	}
}

// checkDataDirectory 检查数据目录
func (c *ConfigurationChecker) checkDataDirectory() CheckResult {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "/data"
	}

	// 检查目录是否存在
	if _, err := os.Stat(dataDir); os.IsNotExist(err) {
		return CheckResult{
			Name:    "data_directory",
			Status:  "warning",
			Message: fmt.Sprintf("Data directory does not exist: %s", dataDir),
		}
	}

	return CheckResult{
		Name:   "data_directory",
		Status: "ok",
	}
}

// LogResults 记录检查结果
func (c *ConfigurationChecker) LogResults() {
	results := c.CheckAll()
	for _, r := range results {
		switch r.Status {
		case "ok":
			log.Printf("[OK] %s", r.Name)
		case "warning":
			log.Printf("[WARNING] %s: %s", r.Name, r.Message)
		case "error":
			log.Printf("[ERROR] %s: %s", r.Name, r.Message)
		}
	}
}
