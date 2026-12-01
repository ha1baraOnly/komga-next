package service

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubServerSettingsRepo struct {
	intValues       map[string]int
	boolValues      map[string]bool
	intErrors       map[string]error
	boolErrors      map[string]error
	saveIntErrors   map[string]error
	saveBoolErrors  map[string]error
	savedIntValues  map[string]int
	savedBoolValues map[string]bool
}

func newStubServerSettingsRepo() *stubServerSettingsRepo {
	return &stubServerSettingsRepo{
		intValues:       map[string]int{},
		boolValues:      map[string]bool{},
		intErrors:       map[string]error{},
		boolErrors:      map[string]error{},
		saveIntErrors:   map[string]error{},
		saveBoolErrors:  map[string]error{},
		savedIntValues:  map[string]int{},
		savedBoolValues: map[string]bool{},
	}
}

func (s *stubServerSettingsRepo) GetSettingByKey(ctx context.Context, key string) (string, error) {
	if v, ok := s.savedIntValues[key]; ok {
		return strconv.Itoa(v), nil
	}
	return "", nil
}

func (s *stubServerSettingsRepo) GetSettingByKeyOrDefault(ctx context.Context, key string, defaultValue string) (string, error) {
	return defaultValue, nil
}

func (s *stubServerSettingsRepo) GetBoolSetting(ctx context.Context, key string, defaultValue bool) (bool, error) {
	if err := s.boolErrors[key]; err != nil {
		return defaultValue, err
	}
	if v, ok := s.boolValues[key]; ok {
		return v, nil
	}
	return defaultValue, nil
}

func (s *stubServerSettingsRepo) GetIntSetting(ctx context.Context, key string, defaultValue int) (int, error) {
	if err := s.intErrors[key]; err != nil {
		return defaultValue, err
	}
	if v, ok := s.intValues[key]; ok {
		return v, nil
	}
	return defaultValue, nil
}

func (s *stubServerSettingsRepo) SaveSetting(ctx context.Context, key, value string) error {
	return nil
}

func (s *stubServerSettingsRepo) SaveBoolSetting(ctx context.Context, key string, value bool) error {
	if err := s.saveBoolErrors[key]; err != nil {
		return err
	}
	s.savedBoolValues[key] = value
	return nil
}

func (s *stubServerSettingsRepo) SaveIntSetting(ctx context.Context, key string, value int) error {
	if err := s.saveIntErrors[key]; err != nil {
		return err
	}
	s.savedIntValues[key] = value
	return nil
}

func (s *stubServerSettingsRepo) DeleteSetting(ctx context.Context, key string) error {
	return nil
}

func (s *stubServerSettingsRepo) DeleteAll(ctx context.Context) error {
	return nil
}

func (s *stubServerSettingsRepo) GetAll(ctx context.Context) (map[string]string, error) {
	return map[string]string{}, nil
}

var _ repository.ServerSettingsRepository = (*stubServerSettingsRepo)(nil)

type stubTaskResizer struct {
	mu    sync.Mutex
	sizes []int
	ch    chan int
}

func (s *stubTaskResizer) Resize(ctx context.Context, size int) {
	s.mu.Lock()
	s.sizes = append(s.sizes, size)
	s.mu.Unlock()
	if s.ch != nil {
		s.ch <- size
	}
}

func TestSettingsService_LoadAndGetters(t *testing.T) {
	repo := newStubServerSettingsRepo()
	repo.intValues[string(SettingsThumbnailSize)] = 420
	repo.intValues[string(SettingsTaskPoolSize)] = 3
	repo.intValues[string(SettingsRememberMeDays)] = 30
	repo.boolValues[string(SettingsDeleteEmptyCollections)] = false
	repo.boolValues[string(SettingsDeleteEmptyReadLists)] = false
	repo.intValues[string(SettingsServerPort)] = 9090

	svc := NewSettingsService(repo, nil)
	settings := svc.GetSettings(context.Background())
	assert.Equal(t, 420, settings.ThumbnailSize)
	assert.Equal(t, 3, settings.TaskPoolSize)
	assert.Equal(t, 30, settings.RememberMeDays)
	assert.False(t, settings.DeleteEmptyCollections)
	assert.False(t, settings.DeleteEmptyReadLists)
	assert.Equal(t, 9090, settings.ServerPort)
	assert.Equal(t, 420, svc.GetThumbnailSize(context.Background()))
	assert.Equal(t, 3, svc.GetTaskPoolSize(context.Background()))
}

func TestSettingsService_UpdateSettings_ValidationPersistenceAndResize(t *testing.T) {
	repo := newStubServerSettingsRepo()
	resizer := &stubTaskResizer{ch: make(chan int, 1)}
	svc := NewSettingsService(repo, resizer)

	err := svc.UpdateSettings(context.Background(), Settings{
		ThumbnailSize:          10,    // clamp to 100
		TaskPoolSize:           100,   // clamp to 16
		RememberMeDays:         0,     // clamp to 1
		DeleteEmptyCollections: false, // keep
		DeleteEmptyReadLists:   false, // keep
		ServerPort:             70000, // clamp to 8080
	})
	require.NoError(t, err)

	select {
	case size := <-resizer.ch:
		assert.Equal(t, 16, size)
	case <-time.After(time.Second):
		t.Fatal("expected task resizer to be called")
	}

	settings := svc.GetSettings(context.Background())
	assert.Equal(t, 100, settings.ThumbnailSize)
	assert.Equal(t, 16, settings.TaskPoolSize)
	assert.Equal(t, 1, settings.RememberMeDays)
	assert.Equal(t, 8080, settings.ServerPort)
	assert.False(t, settings.DeleteEmptyCollections)
	assert.False(t, settings.DeleteEmptyReadLists)

	assert.Equal(t, 100, repo.savedIntValues[string(SettingsThumbnailSize)])
	assert.Equal(t, 16, repo.savedIntValues[string(SettingsTaskPoolSize)])
	assert.Equal(t, 1, repo.savedIntValues[string(SettingsRememberMeDays)])
	// serverPort 不随通用 UpdateSettings 落库（仅 UpdateServerPort 显式写入），
	// 避免无关 PATCH 把端口意外持久化并在重启后改变绑定
	_, serverPortPersisted := repo.savedIntValues[string(SettingsServerPort)]
	assert.False(t, serverPortPersisted)
	assert.Equal(t, false, repo.savedBoolValues[string(SettingsDeleteEmptyCollections)])
	assert.Equal(t, false, repo.savedBoolValues[string(SettingsDeleteEmptyReadLists)])
}

func TestSettingsService_UpdateSettings_ErrorAndSetters(t *testing.T) {
	repo := newStubServerSettingsRepo()
	repo.saveIntErrors[string(SettingsTaskPoolSize)] = errors.New("save failed")
	svc := NewSettingsService(repo, nil)

	err := svc.UpdateSettings(context.Background(), Settings{
		ThumbnailSize:          300,
		TaskPoolSize:           4,
		RememberMeDays:         10,
		DeleteEmptyCollections: true,
		DeleteEmptyReadLists:   true,
		ServerPort:             8080,
	})
	require.Error(t, err)

	original := svc.GetSettings(context.Background())
	svc.SetThumbnailSize(context.Background(), 999)
	svc.SetTaskPoolSize(context.Background(), 8)
	updated := svc.GetSettings(context.Background())
	assert.Equal(t, 999, updated.ThumbnailSize)
	assert.Equal(t, 8, updated.TaskPoolSize)

	svc.SetThumbnailSize(context.Background(), 99) // ignored (<100)
	svc.SetTaskPoolSize(context.Background(), 0)   // ignored (<1)
	afterIgnored := svc.GetSettings(context.Background())
	assert.Equal(t, 999, afterIgnored.ThumbnailSize)
	assert.Equal(t, 8, afterIgnored.TaskPoolSize)
	assert.NotEqual(t, original.TaskPoolSize, 8)
}

func TestSettingsService_UpdateServerPortValidationAndPersistence(t *testing.T) {
	repo := newStubServerSettingsRepo()
	svc := NewSettingsService(repo, nil)

	for _, invalid := range []int{0, -1, 65536, 70000} {
		if err := svc.UpdateServerPort(context.Background(), invalid); err == nil {
			t.Fatalf("port %d should be rejected", invalid)
		}
	}

	require.NoError(t, svc.UpdateServerPort(context.Background(), 9090))
	assert.Equal(t, 9090, repo.savedIntValues[string(SettingsServerPort)])
	assert.Equal(t, 9090, svc.GetSettings(context.Background()).ServerPort)
}

func TestSettingsService_GetServerPortOrNull(t *testing.T) {
	repo := newStubServerSettingsRepo()
	svc := NewSettingsService(repo, nil)

	// 未落库时为 nil
	assert.Nil(t, svc.GetServerPortOrNull(context.Background()))

	// 落库后可读
	require.NoError(t, svc.UpdateServerPort(context.Background(), 9090))
	got := svc.GetServerPortOrNull(context.Background())
	require.NotNil(t, got)
	assert.Equal(t, 9090, *got)
}
