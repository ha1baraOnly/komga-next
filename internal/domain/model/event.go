package model

// DomainEventType 域事件类型
type DomainEventType string

const (
	// Library 事件
	DomainEventLibraryAdded   DomainEventType = "LIBRARY_ADDED"
	DomainEventLibraryUpdated DomainEventType = "LIBRARY_UPDATED"
	DomainEventLibraryDeleted DomainEventType = "LIBRARY_DELETED"
	DomainEventLibraryScanned DomainEventType = "LIBRARY_SCANNED"

	// Series 事件
	DomainEventSeriesAdded   DomainEventType = "SERIES_ADDED"
	DomainEventSeriesUpdated DomainEventType = "SERIES_UPDATED"
	DomainEventSeriesDeleted DomainEventType = "SERIES_DELETED"

	// Book 事件
	DomainEventBookAdded           DomainEventType = "BOOK_ADDED"
	DomainEventBookUpdated         DomainEventType = "BOOK_UPDATED"
	DomainEventBookDeleted         DomainEventType = "BOOK_DELETED"
	DomainEventBookImported        DomainEventType = "BOOK_IMPORTED"
	DomainEventBookMetadataUpdated DomainEventType = "BOOK_METADATA_UPDATED"

	// Collection 事件
	DomainEventCollectionAdded   DomainEventType = "COLLECTION_ADDED"
	DomainEventCollectionUpdated DomainEventType = "COLLECTION_UPDATED"
	DomainEventCollectionDeleted DomainEventType = "COLLECTION_DELETED"

	// ReadList 事件
	DomainEventReadListAdded   DomainEventType = "READLIST_ADDED"
	DomainEventReadListUpdated DomainEventType = "READLIST_UPDATED"
	DomainEventReadListDeleted DomainEventType = "READLIST_DELETED"

	// ReadProgress 事件
	DomainEventReadProgressChanged       DomainEventType = "READ_PROGRESS_CHANGED"
	DomainEventReadProgressDeleted       DomainEventType = "READ_PROGRESS_DELETED"
	DomainEventReadProgressSeriesChanged DomainEventType = "READ_PROGRESS_SERIES_CHANGED"
	DomainEventReadProgressSeriesDeleted DomainEventType = "READ_PROGRESS_SERIES_DELETED"

	// Thumbnail 事件
	DomainEventThumbnailBookAdded         DomainEventType = "THUMBNAIL_BOOK_ADDED"
	DomainEventThumbnailBookDeleted       DomainEventType = "THUMBNAIL_BOOK_DELETED"
	DomainEventThumbnailSeriesAdded       DomainEventType = "THUMBNAIL_SERIES_ADDED"
	DomainEventThumbnailSeriesDeleted     DomainEventType = "THUMBNAIL_SERIES_DELETED"
	DomainEventThumbnailCollectionAdded   DomainEventType = "THUMBNAIL_COLLECTION_ADDED"
	DomainEventThumbnailCollectionDeleted DomainEventType = "THUMBNAIL_COLLECTION_DELETED"
	DomainEventThumbnailReadListAdded     DomainEventType = "THUMBNAIL_READLIST_ADDED"
	DomainEventThumbnailReadListDeleted   DomainEventType = "THUMBNAIL_READLIST_DELETED"

	// User 事件
	DomainEventUserAdded   DomainEventType = "USER_ADDED"
	DomainEventUserUpdated DomainEventType = "USER_UPDATED"
	DomainEventUserDeleted DomainEventType = "USER_DELETED"

	// Task 事件
	DomainEventTaskQueueStatus DomainEventType = "TASK_QUEUE_STATUS"

	// Session 事件
	DomainEventSessionExpired DomainEventType = "SESSION_EXPIRED"
)

// DomainEvent 域事件
type DomainEvent struct {
	Type    DomainEventType        `json:"type"`
	Payload map[string]interface{} `json:"payload,omitempty"`
}

// NewDomainEvent 创建域事件
func NewDomainEvent(eventType DomainEventType, payload map[string]interface{}) DomainEvent {
	return DomainEvent{
		Type:    eventType,
		Payload: payload,
	}
}

// LibraryAddedEvent 图书馆添加事件
func LibraryAddedEvent(library *Library) DomainEvent {
	return NewDomainEvent(DomainEventLibraryAdded, map[string]interface{}{
		"libraryId": library.ID,
		"name":      library.Name,
	})
}

// LibraryUpdatedEvent 图书馆更新事件
func LibraryUpdatedEvent(library *Library) DomainEvent {
	return NewDomainEvent(DomainEventLibraryUpdated, map[string]interface{}{
		"libraryId": library.ID,
		"name":      library.Name,
	})
}

// LibraryDeletedEvent 图书馆删除事件
func LibraryDeletedEvent(library *Library) DomainEvent {
	return NewDomainEvent(DomainEventLibraryDeleted, map[string]interface{}{
		"libraryId": library.ID,
		"name":      library.Name,
	})
}

// SeriesAddedEvent 系列添加事件
func SeriesAddedEvent(series *Series) DomainEvent {
	return NewDomainEvent(DomainEventSeriesAdded, map[string]interface{}{
		"seriesId":  series.ID,
		"libraryId": series.LibraryID,
		"name":      series.Name,
	})
}

// SeriesUpdatedEvent 系列更新事件
func SeriesUpdatedEvent(series *Series) DomainEvent {
	return NewDomainEvent(DomainEventSeriesUpdated, map[string]interface{}{
		"seriesId":  series.ID,
		"libraryId": series.LibraryID,
		"name":      series.Name,
	})
}

// SeriesDeletedEvent 系列删除事件
func SeriesDeletedEvent(series *Series) DomainEvent {
	return NewDomainEvent(DomainEventSeriesDeleted, map[string]interface{}{
		"seriesId":  series.ID,
		"libraryId": series.LibraryID,
		"name":      series.Name,
	})
}

// BookAddedEvent 书籍添加事件
func BookAddedEvent(book *Book) DomainEvent {
	return NewDomainEvent(DomainEventBookAdded, map[string]interface{}{
		"bookId":    book.ID,
		"seriesId":  book.SeriesID,
		"libraryId": book.LibraryID,
		"name":      book.Name,
	})
}

// BookUpdatedEvent 书籍更新事件（包括软删除）
func BookUpdatedEvent(book *Book) DomainEvent {
	return NewDomainEvent(DomainEventBookUpdated, map[string]interface{}{
		"bookId":    book.ID,
		"seriesId":  book.SeriesID,
		"libraryId": book.LibraryID,
		"name":      book.Name,
	})
}

// BookDeletedEvent 书籍删除事件
func BookDeletedEvent(book *Book) DomainEvent {
	return NewDomainEvent(DomainEventBookDeleted, map[string]interface{}{
		"bookId":    book.ID,
		"seriesId":  book.SeriesID,
		"libraryId": book.LibraryID,
		"name":      book.Name,
	})
}

// BookMetadataUpdatedEvent 书籍元数据更新事件
func BookMetadataUpdatedEvent(book *Book) DomainEvent {
	return NewDomainEvent(DomainEventBookMetadataUpdated, map[string]interface{}{
		"bookId":    book.ID,
		"seriesId":  book.SeriesID,
		"libraryId": book.LibraryID,
		"name":      book.Name,
	})
}

// UserAddedEvent 用户添加事件
func UserAddedEvent(user *KomgaUser) DomainEvent {
	return NewDomainEvent(DomainEventUserAdded, map[string]interface{}{
		"userId": user.ID,
		"email":  user.Email,
	})
}

// ReadProgressChangedEvent 阅读进度变更事件
func ReadProgressChangedEvent(progress *ReadProgress) DomainEvent {
	return NewDomainEvent(DomainEventReadProgressChanged, map[string]interface{}{
		"bookId":    progress.BookID,
		"userId":    progress.UserID,
		"page":      progress.Page,
		"completed": progress.Completed,
	})
}

// ReadListAddedEvent 阅读列表添加事件
func ReadListAddedEvent(readList *ReadList) DomainEvent {
	return NewDomainEvent(DomainEventReadListAdded, map[string]interface{}{
		"readListId": readList.ID,
		"name":       readList.Name,
		"bookIds":    readList.BookIDs,
	})
}

// ReadListUpdatedEvent 阅读列表更新事件
func ReadListUpdatedEvent(readList *ReadList) DomainEvent {
	return NewDomainEvent(DomainEventReadListUpdated, map[string]interface{}{
		"readListId": readList.ID,
		"name":       readList.Name,
		"bookIds":    readList.BookIDs,
	})
}

// ReadListDeletedEvent 阅读列表删除事件
func ReadListDeletedEvent(readList *ReadList) DomainEvent {
	return NewDomainEvent(DomainEventReadListDeleted, map[string]interface{}{
		"readListId": readList.ID,
		"name":       readList.Name,
		"bookIds":    readList.BookIDs,
	})
}

// ReadProgressDeletedEvent 阅读进度删除事件
func ReadProgressDeletedEvent(progress *ReadProgress) DomainEvent {
	return NewDomainEvent(DomainEventReadProgressDeleted, map[string]interface{}{
		"bookId": progress.BookID,
		"userId": progress.UserID,
	})
}

// ReadProgressSeriesChangedEvent 系列阅读进度变更事件
func ReadProgressSeriesChangedEvent(seriesID, userID string) DomainEvent {
	return NewDomainEvent(DomainEventReadProgressSeriesChanged, map[string]interface{}{
		"seriesId": seriesID,
		"userId":   userID,
	})
}

// ReadProgressSeriesDeletedEvent 系列阅读进度删除事件
func ReadProgressSeriesDeletedEvent(seriesID, userID string) DomainEvent {
	return NewDomainEvent(DomainEventReadProgressSeriesDeleted, map[string]interface{}{
		"seriesId": seriesID,
		"userId":   userID,
	})
}

// ThumbnailSeriesAddedEvent 系列缩略图添加事件
func ThumbnailSeriesAddedEvent(thumbnail *ThumbnailSeries) DomainEvent {
	return NewDomainEvent(DomainEventThumbnailSeriesAdded, map[string]interface{}{
		"seriesId": thumbnail.SeriesID,
		"selected": thumbnail.Selected,
	})
}

// ThumbnailSeriesDeletedEvent 系列缩略图删除事件
func ThumbnailSeriesDeletedEvent(thumbnail *ThumbnailSeries) DomainEvent {
	return NewDomainEvent(DomainEventThumbnailSeriesDeleted, map[string]interface{}{
		"seriesId": thumbnail.SeriesID,
		"selected": thumbnail.Selected,
	})
}

// ThumbnailBookAddedEvent 书籍缩略图添加事件
func ThumbnailBookAddedEvent(thumbnail *ThumbnailBook, seriesID string) DomainEvent {
	return NewDomainEvent(DomainEventThumbnailBookAdded, map[string]interface{}{
		"bookId":   thumbnail.BookID,
		"seriesId": seriesID,
		"selected": thumbnail.Selected,
	})
}

// ThumbnailBookDeletedEvent 书籍缩略图删除事件
func ThumbnailBookDeletedEvent(thumbnail *ThumbnailBook, seriesID string) DomainEvent {
	return NewDomainEvent(DomainEventThumbnailBookDeleted, map[string]interface{}{
		"bookId":   thumbnail.BookID,
		"seriesId": seriesID,
		"selected": thumbnail.Selected,
	})
}

// HistoricalEventDto 历史事件 DTO
//
// BookTitle/SeriesTitle 为本地扩展的内联实体名称字段（上游 DTO 不包含），
// 供前端历史视图消除逐行 N+1 名称解析请求；附加字段不破坏上游客户端兼容。
// 事件引用的书籍/系列已被删除时为 null，前端回退为显示原始 ID。
type HistoricalEventDto struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Timestamp   string            `json:"timestamp"`
	BookID      *string           `json:"bookId,omitempty"`
	SeriesID    *string           `json:"seriesId,omitempty"`
	BookTitle   *string           `json:"bookTitle,omitempty"`
	SeriesTitle *string           `json:"seriesTitle,omitempty"`
	Properties  map[string]string `json:"properties"`
}
