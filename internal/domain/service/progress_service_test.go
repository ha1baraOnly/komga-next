package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestReadProgressService_MarkProgress_AutoComplete(t *testing.T) {
	mockBookRepo := new(MockBookRepository)
	mockProgressRepo := new(MockReadProgressRepository)
	mockMediaRepo := new(MockMediaRepository)

	// Create service without event bus (nil) as it complicates testing and isn't core to this logic check
	service := NewReadProgressService(mockProgressRepo, mockBookRepo, mockMediaRepo)

	bookID := "book1"
	userID := "user1"
	media := &model.Media{
		Status:    model.MediaStatusReady,
		PageCount: 10,
	}

	// Expect FindByBookID to be called for Media
	mockMediaRepo.On("FindByBookID", mock.Anything, bookID).Return(media, nil)

	// Expect Upsert to be called with Completed=true because page(10) == PageCount(10)
	mockProgressRepo.On("Upsert", mock.Anything, mock.MatchedBy(func(p *model.ReadProgress) bool {
		return p.BookID == bookID && p.UserID == userID && p.Page == 10 && p.Completed == true
	})).Return(nil)

	err := service.MarkProgress(context.Background(), bookID, userID, 10, false, nil)
	assert.NoError(t, err)

	mockMediaRepo.AssertExpectations(t)
	mockProgressRepo.AssertExpectations(t)
}

func TestReadProgressService_MarkProgressAt(t *testing.T) {
	modified := time.Date(2026, 1, 2, 8, 0, 0, 0, time.FixedZone("device", 8*60*60))
	writeErr := errors.New("progress write failed")
	for _, tc := range []struct {
		name    string
		applied bool
		err     error
	}{
		{name: "applied", applied: true},
		{name: "stale"},
		{name: "failure", err: writeErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			progressRepo := new(MockReadProgressRepository)
			mediaRepo := new(MockMediaRepository)
			mediaRepo.On("FindByBookID", mock.Anything, "book-1").Return(&model.Media{Status: model.MediaStatusReady, PageCount: 10}, nil).Once()
			progressRepo.On("UpsertIfNewer", mock.Anything, mock.MatchedBy(func(p *model.ReadProgress) bool {
				return p.BookID == "book-1" && p.UserID == "user-1" && p.Page == 3 && !p.Completed &&
					p.UpdatedAt.Equal(modified) && p.UpdatedAt.Location() == time.UTC && p.ReadDate.After(modified)
			})).Return(tc.applied, tc.err).Once()
			bus := events.NewEventBus(&events.EventBusConfig{WorkerPoolSize: 1, QueueSize: 4})
			defer bus.Stop()
			updates := make(chan string, 2)
			bus.Subscribe(model.DomainEventReadProgressChanged, func(_ context.Context, event model.DomainEvent) {
				updates <- event.Payload["bookId"].(string)
			})
			service := NewReadProgressServiceWithEventBus(progressRepo, new(MockBookRepository), mediaRepo, bus)
			applied, err := service.MarkProgressAt(context.Background(), "book-1", "user-1", 3, false, nil, modified)
			require.Equal(t, tc.applied, applied)
			require.ErrorIs(t, err, tc.err)
			bus.Publish(context.Background(), model.ReadProgressChangedEvent(&model.ReadProgress{BookID: "barrier"}))
			want := []string{"barrier"}
			if tc.applied {
				want = []string{"book-1", "barrier"}
			}
			for _, bookID := range want {
				select {
				case got := <-updates:
					require.Equal(t, bookID, got)
				case <-time.After(time.Second):
					t.Fatal("timed out waiting for event barrier")
				}
			}
			progressRepo.AssertExpectations(t)
			mediaRepo.AssertExpectations(t)
		})
	}
}

func TestReadProgressService_MarkProgress_NotCompleted(t *testing.T) {
	mockBookRepo := new(MockBookRepository)
	mockProgressRepo := new(MockReadProgressRepository)
	mockMediaRepo := new(MockMediaRepository)

	service := NewReadProgressService(mockProgressRepo, mockBookRepo, mockMediaRepo)

	bookID := "book1"
	userID := "user1"
	media := &model.Media{
		Status:    model.MediaStatusReady,
		PageCount: 10,
	}

	mockMediaRepo.On("FindByBookID", mock.Anything, bookID).Return(media, nil)

	// Expect Upsert to be called with Completed=false (as passed)
	mockProgressRepo.On("Upsert", mock.Anything, mock.MatchedBy(func(p *model.ReadProgress) bool {
		return p.Page == 5 && p.Completed == false
	})).Return(nil)

	err := service.MarkProgress(context.Background(), bookID, userID, 5, false, nil)
	assert.NoError(t, err)

	mockMediaRepo.AssertExpectations(t)
	mockProgressRepo.AssertExpectations(t)
}
