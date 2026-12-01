package service

import (
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/pkg/utils"
)

// SyncPointLifecycle 同步点生命周期服务
// 用于管理 Kobo/KOReader 同步状态
type SyncPointLifecycle struct{}

// NewSyncPointLifecycle 创建同步点生命周期服务
func NewSyncPointLifecycle() *SyncPointLifecycle {
	return &SyncPointLifecycle{}
}

// SyncPointType 同步点类型
type SyncPointType string

const (
	SyncPointTypeKobo     SyncPointType = "KOBO"
	SyncPointTypeKOReader SyncPointType = "KOREADER"
)

// SyncPoint 同步点
type SyncPoint struct {
	ID        string
	UserID    string
	Type      SyncPointType
	BookID    string
	Progress  float64 // 0-1
	Position  string  // 书签位置 (如页码或 CFI)
	Timestamp time.Time
}

// CreateSyncPoint 创建同步点
func (s *SyncPointLifecycle) CreateSyncPoint(userID string, syncType SyncPointType, bookID string, progress float64, position string) *SyncPoint {
	return &SyncPoint{
		ID:        utils.GenerateTSID().String(),
		UserID:    userID,
		Type:      syncType,
		BookID:    bookID,
		Progress:  progress,
		Position:  position,
		Timestamp: time.Now(),
	}
}

// UpdateProgress 更新阅读进度
func (s *SyncPointLifecycle) UpdateProgress(syncPoint *SyncPoint, progress float64, position string) {
	syncPoint.Progress = progress
	syncPoint.Position = position
	syncPoint.Timestamp = time.Now()
}

// MergeSyncPoints 合并冲突的同步点 (最新时间戳优先)
func (s *SyncPointLifecycle) MergeSyncPoints(local, remote *SyncPoint) *SyncPoint {
	if local == nil {
		return remote
	}
	if remote == nil {
		return local
	}

	if remote.Timestamp.After(local.Timestamp) {
		return remote
	}
	return local
}

// GetLatestSyncPoint 获取最新同步点
func (s *SyncPointLifecycle) GetLatestSyncPoint(points []*SyncPoint) *SyncPoint {
	if len(points) == 0 {
		return nil
	}

	latest := points[0]
	for _, p := range points[1:] {
		if p.Timestamp.After(latest.Timestamp) {
			latest = p
		}
	}
	return latest
}

// ConvertToReadProgress 转换为阅读进度模型
func (s *SyncPointLifecycle) ConvertToReadProgress(syncPoint *SyncPoint) model.ReadProgress {
	completed := syncPoint.Progress >= 1.0
	return model.ReadProgress{
		BookID:    syncPoint.BookID,
		UserID:    syncPoint.UserID,
		Page:      int(syncPoint.Progress * 100), // 简化处理
		Completed: completed,
		ReadDate:  syncPoint.Timestamp,
	}
}

// FilterByUser 按用户筛选同步点
func (s *SyncPointLifecycle) FilterByUser(points []*SyncPoint, userID string) []*SyncPoint {
	var result []*SyncPoint
	for _, p := range points {
		if p.UserID == userID {
			result = append(result, p)
		}
	}
	return result
}

// FilterByBook 按书籍筛选同步点
func (s *SyncPointLifecycle) FilterByBook(points []*SyncPoint, bookID string) []*SyncPoint {
	var result []*SyncPoint
	for _, p := range points {
		if p.BookID == bookID {
			result = append(result, p)
		}
	}
	return result
}

// FilterByType 按类型筛选同步点
func (s *SyncPointLifecycle) FilterByType(points []*SyncPoint, syncType SyncPointType) []*SyncPoint {
	var result []*SyncPoint
	for _, p := range points {
		if p.Type == syncType {
			result = append(result, p)
		}
	}
	return result
}

// GetStats 获取同步统计
func (s *SyncPointLifecycle) GetStats(points []*SyncPoint) map[string]int {
	stats := map[string]int{
		"total":    len(points),
		"kobo":     0,
		"koreader": 0,
	}

	for _, p := range points {
		switch p.Type {
		case SyncPointTypeKobo:
			stats["kobo"]++
		case SyncPointTypeKOReader:
			stats["koreader"]++
		}
	}

	return stats
}

// CleanupOldSyncPoints 清理过期同步点
func (s *SyncPointLifecycle) CleanupOldSyncPoints(points []*SyncPoint, maxAge time.Duration) []*SyncPoint {
	cutoff := time.Now().Add(-maxAge)
	var result []*SyncPoint
	for _, p := range points {
		if p.Timestamp.After(cutoff) {
			result = append(result, p)
		}
	}
	return result
}
