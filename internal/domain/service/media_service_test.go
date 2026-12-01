package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	analyzer "github.com/ha1baraOnly/komga-next/internal/infrastructure/media"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestMediaService_AnalyzeBookEnsuresDefaultsAndReturnsPersistenceError(t *testing.T) {
	ctx := context.Background()
	bookRepo := new(MockBookRepository)
	mediaRepo := new(MockMediaRepository)
	metadataRepo := new(MockBookMetadataRepository)
	book := &model.Book{ID: "book-1", Name: "Book 1", Number: 2, URL: filepath.Join(t.TempDir(), "missing.cbz")}
	persistErr := errors.New("metadata persistence failed")
	bookRepo.On("FindByID", ctx, book.ID).Return(book, nil).Once()
	mediaRepo.On("Upsert", ctx, mock.MatchedBy(func(media *model.Media) bool {
		return media.BookID == book.ID && media.Status == model.MediaStatusError
	})).Return(nil).Once()
	metadataRepo.On("EnsureDefaults", ctx, mock.MatchedBy(func(metadata *model.BookMetadata) bool {
		return metadata.BookID == book.ID && metadata.Title == book.Name &&
			metadata.Number == "2" && metadata.NumberSort == book.Number
	})).Return(persistErr).Once()

	svc := NewMediaService(bookRepo, mediaRepo, metadataRepo, analyzer.NewBookAnalyzer(), nil)
	err := svc.AnalyzeBook(ctx, book.ID)

	require.ErrorIs(t, err, persistErr)
	require.ErrorContains(t, err, "ensure metadata defaults")
	bookRepo.AssertExpectations(t)
	mediaRepo.AssertExpectations(t)
	metadataRepo.AssertExpectations(t)
	metadataRepo.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
}
