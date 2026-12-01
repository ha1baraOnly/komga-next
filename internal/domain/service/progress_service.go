package service

import (
	"context"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// ReadProgressService 阅读进度服务接口
type ReadProgressService interface {
	// MarkProgress 标记阅读进度
	MarkProgress(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator) error

	// MarkProgressAt rejects older Modified times and reports whether progress changed.
	MarkProgressAt(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator, modified time.Time) (bool, error)

	// GetProgress 获取阅读进度
	GetProgress(ctx context.Context, bookID, userID string) (*model.ReadProgress, error)

	// GetProgressByUser 获取用户的所有阅读进度
	GetProgressByUser(ctx context.Context, userID string, page, size int) ([]*model.ReadProgress, int64, error)

	// DeleteProgress 删除阅读进度
	DeleteProgress(ctx context.Context, bookID, userID string) error

	// MarkSeriesAsRead 标记系列为已读
	MarkSeriesAsRead(ctx context.Context, seriesID, userID string) error

	// MarkSeriesAsUnread 标记系列为未读
	MarkSeriesAsUnread(ctx context.Context, seriesID, userID string) error
}

// ReadProgressServiceImpl 阅读进度服务实现
type ReadProgressServiceImpl struct {
	progressRepo repository.ReadProgressRepository
	bookRepo     repository.BookRepository
	mediaRepo    repository.MediaRepository
	eventBus     *events.EventBus
}

// NewReadProgressService 创建阅读进度服务实例
func NewReadProgressService(
	progressRepo repository.ReadProgressRepository,
	bookRepo repository.BookRepository,
	mediaRepo repository.MediaRepository,
) ReadProgressService {
	return &ReadProgressServiceImpl{
		progressRepo: progressRepo,
		bookRepo:     bookRepo,
		mediaRepo:    mediaRepo,
	}
}

// NewReadProgressServiceWithEventBus 创建阅读进度服务实例（带事件总线）
func NewReadProgressServiceWithEventBus(
	progressRepo repository.ReadProgressRepository,
	bookRepo repository.BookRepository,
	mediaRepo repository.MediaRepository,
	eventBus *events.EventBus,
) ReadProgressService {
	return &ReadProgressServiceImpl{
		progressRepo: progressRepo,
		bookRepo:     bookRepo,
		mediaRepo:    mediaRepo,
		eventBus:     eventBus,
	}
}

func (s *ReadProgressServiceImpl) MarkProgress(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator) error {
	_, err := s.markProgress(ctx, bookID, userID, page, completed, locator, nil)
	return err
}

func (s *ReadProgressServiceImpl) MarkProgressAt(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator, modified time.Time) (bool, error) {
	return s.markProgress(ctx, bookID, userID, page, completed, locator, &modified)
}

func (s *ReadProgressServiceImpl) markProgress(ctx context.Context, bookID, userID string, page int, completed bool, locator *model.R2Locator, modified *time.Time) (bool, error) {
	// 检查是否需要自动标记为已完成
	// 注意：bookRepo.FindByID 不会加载 Media 关联，所以需要单独查询 Media
	if media, err := s.mediaRepo.FindByBookID(ctx, bookID); err == nil && media != nil && media.Status == model.MediaStatusReady && media.PageCount > 0 {
		if page >= media.PageCount {
			completed = true
		}
	}

	now := time.Now()
	progress := &model.ReadProgress{
		BookID:    bookID,
		UserID:    userID,
		Page:      page,
		Completed: completed,
		ReadDate:  now,
		CreatedAt: now,
		UpdatedAt: now,
		Locator:   locator,
	}

	if modified != nil {
		progress.UpdatedAt = modified.UTC()
		applied, err := s.progressRepo.UpsertIfNewer(ctx, progress)
		if err != nil || !applied {
			return false, err
		}
	} else if err := s.progressRepo.Upsert(ctx, progress); err != nil {
		return false, err
	}

	// 发布 ReadProgressChanged 事件
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.ReadProgressChangedEvent(progress))
	}

	return true, nil
}

func (s *ReadProgressServiceImpl) GetProgress(ctx context.Context, bookID, userID string) (*model.ReadProgress, error) {
	return s.progressRepo.FindByBookIDAndUserID(ctx, bookID, userID)
}

func (s *ReadProgressServiceImpl) GetProgressByUser(ctx context.Context, userID string, page, size int) ([]*model.ReadProgress, int64, error) {
	return s.progressRepo.FindByUserID(ctx, userID, page, size)
}

func (s *ReadProgressServiceImpl) DeleteProgress(ctx context.Context, bookID, userID string) error {
	// 先获取进度用于发布事件
	progress, _ := s.progressRepo.FindByBookIDAndUserID(ctx, bookID, userID)

	if err := s.progressRepo.Delete(ctx, bookID, userID); err != nil {
		return err
	}

	// 发布 ReadProgressDeleted 事件
	if s.eventBus != nil && progress != nil {
		s.eventBus.Publish(ctx, model.ReadProgressDeletedEvent(progress))
	}

	return nil
}

func (s *ReadProgressServiceImpl) MarkSeriesAsRead(ctx context.Context, seriesID, userID string) error {
	books, err := s.bookRepo.FindAllBySeriesID(ctx, seriesID)
	if err != nil {
		return err
	}

	// 批量加载现有进度
	bookIDs := make([]string, len(books))
	for i, book := range books {
		bookIDs[i] = book.ID
	}

	existingList, _ := s.progressRepo.FindByBookIDsAndUserID(ctx, bookIDs, userID)
	existingMap := make(map[string]*model.ReadProgress)
	for _, p := range existingList {
		existingMap[p.BookID] = p
	}

	// 批量加载媒体信息
	mediaList, err := s.mediaRepo.FindAllByBookIDs(ctx, bookIDs)
	if err != nil {
		return err
	}
	mediaMap := make(map[string]*model.Media)
	for _, m := range mediaList {
		mediaMap[m.BookID] = m
	}

	// 处理每本书
	now := time.Now()
	var progresses []*model.ReadProgress
	for _, book := range books {
		page, ok := seriesCompletionPage(existingMap[book.ID], mediaMap[book.ID])
		if !ok {
			continue
		}

		progress := &model.ReadProgress{
			BookID:    book.ID,
			UserID:    userID,
			Page:      page,
			Completed: true,
			ReadDate:  now,
			CreatedAt: now,
			UpdatedAt: now,
		}
		applied, err := s.upsertCompletedProgress(ctx, progress)
		if err != nil {
			return err
		}
		if applied {
			progresses = append(progresses, progress)
		}
	}

	// 发布事件：为每本书发布 ReadProgressChanged，最后发布 ReadProgressSeriesChanged
	if s.eventBus != nil {
		for _, progress := range progresses {
			s.eventBus.Publish(ctx, model.ReadProgressChangedEvent(progress))
		}
		s.eventBus.Publish(ctx, model.ReadProgressSeriesChangedEvent(seriesID, userID))
	}

	return nil
}

func seriesCompletionPage(existing *model.ReadProgress, media *model.Media) (int, bool) {
	if media != nil {
		return media.PageCount, true
	}
	if existing != nil && existing.Completed {
		return existing.Page, true
	}
	return 0, false
}

func (s *ReadProgressServiceImpl) MarkSeriesAsUnread(ctx context.Context, seriesID, userID string) error {
	progresses, err := s.progressRepo.FindBySeriesIDAndUserID(ctx, seriesID, userID)
	if err != nil {
		return err
	}

	books, err := s.bookRepo.FindAllBySeriesID(ctx, seriesID)
	if err != nil {
		return err
	}
	for _, book := range books {
		if err := s.progressRepo.Delete(ctx, book.ID, userID); err != nil {
			return err
		}
	}

	// 发布事件：为每本书发布 ReadProgressDeleted，最后发布 ReadProgressSeriesDeleted
	if s.eventBus != nil {
		for _, progress := range progresses {
			s.eventBus.Publish(ctx, model.ReadProgressDeletedEvent(progress))
		}
		s.eventBus.Publish(ctx, model.ReadProgressSeriesDeletedEvent(seriesID, userID))
	}

	return nil
}
