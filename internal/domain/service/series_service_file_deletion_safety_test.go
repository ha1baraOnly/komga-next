package service

import (
	"context"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/require"
)

func TestSeriesService_SoftDeleteForFileDeletionMarksBooksBeforeSeries(t *testing.T) {
	ctx := context.Background()
	seriesID := "series-delete"
	bookRepo := new(MockBookRepository)
	seriesRepo := new(MockSeriesRepository)
	series := &model.Series{ID: seriesID, LibraryID: "lib-1"}
	books := []*model.Book{{ID: "book-1", SeriesID: seriesID}}

	seriesRepo.On("FindByID", ctx, seriesID).Return(series, nil).Once()
	bookRepo.On("FindAllBySeriesID", ctx, seriesID).Return(books, nil).Once()
	markPending := bookRepo.On("SoftDeleteBySeriesID", ctx, seriesID).Return(nil).Once()
	seriesRepo.On("SoftDelete", ctx, seriesID).Return(nil).Once().NotBefore(markPending)

	service := &SeriesServiceImpl{
		seriesRepo: seriesRepo,
		bookRepo:   bookRepo,
	}
	require.NoError(t, service.SoftDeleteForFileDeletion(ctx, seriesID))
	bookRepo.AssertExpectations(t)
	seriesRepo.AssertExpectations(t)
}
