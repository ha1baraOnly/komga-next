package service

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// SettingsKey 设置键
type SettingsKey string

const (
	SettingsThumbnailSize          SettingsKey = "thumbnail.size"
	SettingsTaskPoolSize           SettingsKey = "task.pool.size"
	SettingsRememberMeDays         SettingsKey = "security.remember-me.days"
	SettingsDeleteEmptyCollections SettingsKey = "library.delete-empty-collections"
	SettingsDeleteEmptyReadLists   SettingsKey = "library.delete-empty-read-lists"
	SettingsServerPort             SettingsKey = "server.port"
)

// Settings 系统设置
type Settings struct {
	ThumbnailSize          int  `json:"thumbnailSize"`
	TaskPoolSize           int  `json:"taskPoolSize"`
	RememberMeDays         int  `json:"rememberMeDays"`
	DeleteEmptyCollections bool `json:"deleteEmptyCollections"`
	DeleteEmptyReadLists   bool `json:"deleteEmptyReadLists"`
	ServerPort             int  `json:"serverPort"`
}

// DefaultSettings 默认设置
var DefaultSettings = Settings{
	ThumbnailSize:          300,
	TaskPoolSize:           1,
	RememberMeDays:         365,
	DeleteEmptyCollections: true,
	DeleteEmptyReadLists:   true,
	ServerPort:             8080,
}

// TaskResizer 任务池大小调整接口
type TaskResizer interface {
	Resize(ctx context.Context, size int)
}

// SettingsService 设置服务
type SettingsService struct {
	settings    Settings
	repo        repository.ServerSettingsRepository
	taskResizer TaskResizer
	mu          sync.RWMutex
}

// NewSettingsService 创建设置服务
func NewSettingsService(repo repository.ServerSettingsRepository, taskResizer TaskResizer) *SettingsService {
	s := &SettingsService{
		settings:    DefaultSettings,
		repo:        repo,
		taskResizer: taskResizer,
	}
	s.loadSettings()
	return s
}

// loadSettings 从数据库加载设置
func (s *SettingsService) loadSettings() {
	ctx := context.Background()

	// 忽略错误，使用默认值
	if val, err := s.repo.GetIntSetting(ctx, string(SettingsThumbnailSize), DefaultSettings.ThumbnailSize); err == nil {
		s.settings.ThumbnailSize = val
	}
	if val, err := s.repo.GetIntSetting(ctx, string(SettingsTaskPoolSize), DefaultSettings.TaskPoolSize); err == nil {
		s.settings.TaskPoolSize = val
	}
	if val, err := s.repo.GetIntSetting(ctx, string(SettingsRememberMeDays), DefaultSettings.RememberMeDays); err == nil {
		s.settings.RememberMeDays = val
	}
	if val, err := s.repo.GetBoolSetting(ctx, string(SettingsDeleteEmptyCollections), DefaultSettings.DeleteEmptyCollections); err == nil {
		s.settings.DeleteEmptyCollections = val
	}
	if val, err := s.repo.GetBoolSetting(ctx, string(SettingsDeleteEmptyReadLists), DefaultSettings.DeleteEmptyReadLists); err == nil {
		s.settings.DeleteEmptyReadLists = val
	}
	if val, err := s.repo.GetIntSetting(ctx, string(SettingsServerPort), DefaultSettings.ServerPort); err == nil {
		s.settings.ServerPort = val
	}
}

// GetSettings 获取所有设置
func (s *SettingsService) GetSettings(ctx context.Context) Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func clampInt(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func normalizeSettings(settings Settings) Settings {
	settings.ThumbnailSize = clampInt(settings.ThumbnailSize, 100, 1000)
	settings.TaskPoolSize = clampInt(settings.TaskPoolSize, 1, 16)
	settings.RememberMeDays = clampInt(settings.RememberMeDays, 1, settings.RememberMeDays)
	if settings.ServerPort < 1 || settings.ServerPort > 65535 {
		settings.ServerPort = 8080
	}
	return settings
}

func (s *SettingsService) persistSettings(ctx context.Context, settings Settings) error {
	if err := s.repo.SaveIntSetting(ctx, string(SettingsThumbnailSize), settings.ThumbnailSize); err != nil {
		return err
	}
	if err := s.repo.SaveIntSetting(ctx, string(SettingsTaskPoolSize), settings.TaskPoolSize); err != nil {
		return err
	}
	if err := s.repo.SaveIntSetting(ctx, string(SettingsRememberMeDays), settings.RememberMeDays); err != nil {
		return err
	}
	if err := s.repo.SaveBoolSetting(ctx, string(SettingsDeleteEmptyCollections), settings.DeleteEmptyCollections); err != nil {
		return err
	}
	if err := s.repo.SaveBoolSetting(ctx, string(SettingsDeleteEmptyReadLists), settings.DeleteEmptyReadLists); err != nil {
		return err
	}
	// serverPort 不在通用 PATCH 路径持久化：仅在显式更新时写入（UpdateServerPort），
	// 避免无关设置 PATCH 把默认端口意外落库并在重启后改变绑定端口。
	return nil
}

func (s *SettingsService) resizeTaskPoolIfNeeded(settings Settings) {
	if s.settings.TaskPoolSize != settings.TaskPoolSize && s.taskResizer != nil {
		s.taskResizer.Resize(context.Background(), settings.TaskPoolSize)
	}
}

// UpdateSettings 更新设置
func (s *SettingsService) UpdateSettings(ctx context.Context, settings Settings) error {
	return s.UpdateSettingsWithServerPort(ctx, settings, nil)
}

// UpdateSettingsWithServerPort 原子更新常规设置与可选的显式 serverPort。
// PostgreSQL 仓库通过事务一次性持久化；非事务型测试/替身仓库使用兼容回退。
func (s *SettingsService) UpdateSettingsWithServerPort(ctx context.Context, settings Settings, serverPort *int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 必须在任何持久化操作之前校验所有显式字段，避免非法端口导致其他设置已部分提交。
	if serverPort != nil && (*serverPort < 1 || *serverPort > 65535) {
		return fmt.Errorf("serverPort must be between 1 and 65535")
	}

	settings = normalizeSettings(settings)
	if serverPort != nil {
		settings.ServerPort = *serverPort
	}

	values := map[string]string{
		string(SettingsThumbnailSize):          strconv.Itoa(settings.ThumbnailSize),
		string(SettingsTaskPoolSize):           strconv.Itoa(settings.TaskPoolSize),
		string(SettingsRememberMeDays):         strconv.Itoa(settings.RememberMeDays),
		string(SettingsDeleteEmptyCollections): strconv.FormatBool(settings.DeleteEmptyCollections),
		string(SettingsDeleteEmptyReadLists):   strconv.FormatBool(settings.DeleteEmptyReadLists),
	}
	if serverPort != nil {
		values[string(SettingsServerPort)] = strconv.Itoa(*serverPort)
	}

	if atomicRepo, ok := s.repo.(interface {
		SaveSettings(context.Context, map[string]string) error
	}); ok {
		if err := atomicRepo.SaveSettings(ctx, values); err != nil {
			return err
		}
	} else {
		if err := s.persistSettings(ctx, settings); err != nil {
			return err
		}
		if serverPort != nil {
			if err := s.repo.SaveIntSetting(ctx, string(SettingsServerPort), *serverPort); err != nil {
				return err
			}
		}
	}

	s.resizeTaskPoolIfNeeded(settings)
	s.settings = settings
	return nil
}

// UpdateServerPort 显式持久化服务器端口（重启后生效，对齐上游 databaseSource 语义）。
func (s *SettingsService) UpdateServerPort(ctx context.Context, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("serverPort must be between 1 and 65535")
	}
	if err := s.repo.SaveIntSetting(ctx, string(SettingsServerPort), port); err != nil {
		return err
	}
	s.mu.Lock()
	s.settings.ServerPort = port
	s.mu.Unlock()
	return nil
}

// GetServerPortOrNull 实时读取数据库中的 serverPort 覆盖；未落库或值非法时返回 nil。
func (s *SettingsService) GetServerPortOrNull(ctx context.Context) *int {
	raw, err := s.repo.GetSettingByKey(ctx, string(SettingsServerPort))
	if err != nil || raw == "" {
		return nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return nil
	}
	return &port
}

// GetThumbnailSize 获取缩略图大小
func (s *SettingsService) GetThumbnailSize(ctx context.Context) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings.ThumbnailSize
}

// GetTaskPoolSize 获取任务池大小
func (s *SettingsService) GetTaskPoolSize(ctx context.Context) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings.TaskPoolSize
}

// SetThumbnailSize 设置缩略图大小 (仅内存更新，用于测试或临时覆盖)
func (s *SettingsService) SetThumbnailSize(ctx context.Context, size int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if size >= 100 && size <= 1000 {
		s.settings.ThumbnailSize = size
	}
}

// SetTaskPoolSize 设置任务池大小 (仅内存更新)
func (s *SettingsService) SetTaskPoolSize(ctx context.Context, size int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if size >= 1 && size <= 16 {
		s.settings.TaskPoolSize = size
	}
}
