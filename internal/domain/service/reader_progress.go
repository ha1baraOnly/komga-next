package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

type ReaderProgressService interface {
	GetProgressState(ctx context.Context, bookID, userID string) (*model.ReadProgressState, error)
	MarkReaderProgress(ctx context.Context, bookID, userID string, update model.ReadProgressUpdate) (*model.ReadProgressWriteResult, error)
	InvalidateProgress(ctx context.Context, bookID, userID string) error
}

type CompletedProgressService interface {
	MarkCompletedProgress(ctx context.Context, bookID, userID string, page int) (bool, error)
}

func (s *ReadProgressServiceImpl) PublishesProgressEvents() bool {
	return s.eventBus != nil
}

func (s *ReadProgressServiceImpl) MarkCompletedProgress(ctx context.Context, bookID, userID string, page int) (bool, error) {
	progress := s.newReaderProgress(ctx, bookID, userID, model.ReadProgressUpdate{Page: page, Completed: true})
	applied, err := s.upsertCompletedProgress(ctx, progress)
	if err != nil {
		return false, err
	}
	if applied && s.eventBus != nil {
		s.eventBus.Publish(ctx, model.ReadProgressChangedEvent(progress))
	}
	return applied, nil
}

func (s *ReadProgressServiceImpl) upsertCompletedProgress(ctx context.Context, progress *model.ReadProgress) (bool, error) {
	repo, ok := s.progressRepo.(repository.ReadProgressCompletionRepository)
	if !ok {
		return false, model.ErrProgressVersionUnavailable
	}
	return repo.UpsertCompleted(ctx, progress)
}

func (s *ReadProgressServiceImpl) GetProgressState(ctx context.Context, bookID, userID string) (*model.ReadProgressState, error) {
	repo, ok := s.progressRepo.(repository.ReadProgressStateRepository)
	if !ok {
		return nil, model.ErrProgressVersionUnavailable
	}
	return repo.FindState(ctx, bookID, userID)
}

func (s *ReadProgressServiceImpl) InvalidateProgress(ctx context.Context, bookID, userID string) error {
	repo, ok := s.progressRepo.(repository.ReadProgressStateRepository)
	if !ok {
		return model.ErrProgressVersionUnavailable
	}
	return repo.Invalidate(ctx, bookID, userID)
}

func (s *ReadProgressServiceImpl) MarkReaderProgress(ctx context.Context, bookID, userID string, update model.ReadProgressUpdate) (*model.ReadProgressWriteResult, error) {
	repo, ok := s.progressRepo.(repository.ReadProgressStateRepository)
	if !ok {
		return nil, model.ErrProgressVersionUnavailable
	}
	payloadHash, err := readerProgressHash(update)
	if err != nil {
		return nil, err
	}
	progress := s.newReaderProgress(ctx, bookID, userID, update)
	var result *model.ReadProgressWriteResult
	if update.BaseRevision != nil {
		result, err = repo.UpsertConditional(ctx, progress, *update.BaseRevision, update.OperationID, payloadHash)
	} else {
		var applied bool
		applied, err = repo.UpsertProgressionIfNewer(ctx, progress)
		if err == nil && !applied {
			return nil, model.ErrProgressConflict
		}
		result = &model.ReadProgressWriteResult{Applied: applied}
	}
	if err != nil {
		return nil, err
	}
	if result.Applied && s.eventBus != nil {
		s.eventBus.Publish(ctx, model.ReadProgressChangedEvent(progress))
	}
	return result, nil
}

func (s *ReadProgressServiceImpl) newReaderProgress(ctx context.Context, bookID, userID string, update model.ReadProgressUpdate) *model.ReadProgress {
	now := time.Now().UTC()
	progress := &model.ReadProgress{
		BookID: bookID, UserID: userID, Page: update.Page, Completed: update.Completed,
		Locator: update.Locator, ReadDate: now, CreatedAt: now, UpdatedAt: now,
	}
	if update.Modified != nil {
		progress.ReadDate = update.Modified.UTC()
	}
	if update.Device != nil {
		progress.DeviceID, progress.DeviceName = update.Device.ID, update.Device.Name
	}
	if s.mediaRepo != nil {
		if media, err := s.mediaRepo.FindByBookID(ctx, bookID); err == nil && media != nil && media.Status == model.MediaStatusReady && media.PageCount > 0 && update.Page >= media.PageCount {
			progress.Completed = true
		}
	}
	return progress
}

func readerProgressHash(update model.ReadProgressUpdate) (string, error) {
	// Audit times and media-derived completion are deliberately outside the receipt.
	update.BaseRevision, update.OperationID = nil, ""
	if update.Modified != nil {
		modified := update.Modified.UTC()
		update.Modified = &modified
	}
	payload, err := json.Marshal(update)
	if err != nil {
		return "", fmt.Errorf("encode progress receipt: %w", err)
	}
	hash := sha256.Sum256(payload)
	return hex.EncodeToString(hash[:]), nil
}
