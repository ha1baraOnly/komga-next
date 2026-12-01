package listener

import (
	"context"
	"log"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
)

type bookLookup interface {
	FindByID(ctx context.Context, id string) (*model.Book, error)
}

// MetadataListener 元数据聚合监听器
type MetadataListener struct {
	seriesMetadataRefresher service.SeriesMetadataRefresher
	bookRepo                bookLookup
}

// NewMetadataListener 创建元数据聚合监听器
func NewMetadataListener(
	seriesMetadataRefresher service.SeriesMetadataRefresher,
	bookRepo bookLookup,
) *MetadataListener {
	return &MetadataListener{
		seriesMetadataRefresher: seriesMetadataRefresher,
		bookRepo:                bookRepo,
	}
}

// Handle 处理书籍相关事件
func (l *MetadataListener) Handle(ctx context.Context, event model.DomainEvent) {
	if l == nil || l.seriesMetadataRefresher == nil {
		return
	}

	seriesID := extractSeriesIDFromPayload(event.Payload)
	if seriesID == "" {
		bookID := extractBookIDFromPayload(event.Payload)
		if bookID != "" && l.bookRepo != nil {
			book, err := l.bookRepo.FindByID(ctx, bookID)
			if err == nil && book != nil {
				seriesID = book.SeriesID
			}
		}
	}

	if seriesID == "" {
		return
	}

	log.Printf("MetadataListener: triggering aggregation for series %s due to book event %s", seriesID, event.Type)
	if err := l.seriesMetadataRefresher.RefreshMetadata(ctx, seriesID); err != nil {
		log.Printf("MetadataListener: failed to refresh metadata for series %s: %v", seriesID, err)
	}
}

func extractSeriesIDFromPayload(payload map[string]interface{}) string {
	if seriesID, ok := payload["seriesId"].(string); ok && seriesID != "" {
		return seriesID
	}

	if book, ok := payload["book"].(*model.Book); ok && book != nil {
		return book.SeriesID
	}

	return ""
}

func extractBookIDFromPayload(payload map[string]interface{}) string {
	if bookID, ok := payload["bookId"].(string); ok && bookID != "" {
		return bookID
	}

	if book, ok := payload["book"].(*model.Book); ok && book != nil {
		return book.ID
	}

	return ""
}
