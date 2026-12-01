package model

import (
	"reflect"
	"testing"
)

func TestNewDomainEvent(t *testing.T) {
	payload := map[string]interface{}{"k": "v"}
	got := NewDomainEvent(DomainEventLibraryAdded, payload)

	if got.Type != DomainEventLibraryAdded {
		t.Fatalf("Type = %v, want %v", got.Type, DomainEventLibraryAdded)
	}
	if !reflect.DeepEqual(got.Payload, payload) {
		t.Fatalf("Payload = %#v, want %#v", got.Payload, payload)
	}
}

func TestDomainEventFactories(t *testing.T) {
	library := &Library{ID: "lib-1", Name: "Library"}
	series := &Series{ID: "series-1", LibraryID: library.ID, Name: "Series"}
	book := &Book{ID: "book-1", SeriesID: series.ID, LibraryID: library.ID, Name: "Book"}
	user := &KomgaUser{ID: "user-1", Email: "user@example.com"}
	progress := &ReadProgress{BookID: book.ID, UserID: user.ID, Page: 12, Completed: true}
	readList := &ReadList{ID: "readlist-1", Name: "ReadList", BookIDs: StringSlice{book.ID}}
	thumbBook := &ThumbnailBook{BookID: book.ID, Selected: true}

	tests := []struct {
		name        string
		event       DomainEvent
		wantType    DomainEventType
		wantPayload map[string]interface{}
	}{
		{
			name:     "LibraryAddedEvent",
			event:    LibraryAddedEvent(library),
			wantType: DomainEventLibraryAdded,
			wantPayload: map[string]interface{}{
				"libraryId": library.ID,
				"name":      library.Name,
			},
		},
		{
			name:     "SeriesAddedEvent",
			event:    SeriesAddedEvent(series),
			wantType: DomainEventSeriesAdded,
			wantPayload: map[string]interface{}{
				"seriesId":  series.ID,
				"libraryId": series.LibraryID,
				"name":      series.Name,
			},
		},
		{
			name:     "BookAddedEvent",
			event:    BookAddedEvent(book),
			wantType: DomainEventBookAdded,
			wantPayload: map[string]interface{}{
				"bookId":    book.ID,
				"seriesId":  book.SeriesID,
				"libraryId": book.LibraryID,
				"name":      book.Name,
			},
		},
		{
			name:     "UserAddedEvent",
			event:    UserAddedEvent(user),
			wantType: DomainEventUserAdded,
			wantPayload: map[string]interface{}{
				"userId": user.ID,
				"email":  user.Email,
			},
		},
		{
			name:     "ReadProgressChangedEvent",
			event:    ReadProgressChangedEvent(progress),
			wantType: DomainEventReadProgressChanged,
			wantPayload: map[string]interface{}{
				"bookId":    progress.BookID,
				"userId":    progress.UserID,
				"page":      progress.Page,
				"completed": progress.Completed,
			},
		},
		{
			name:     "ReadListAddedEvent",
			event:    ReadListAddedEvent(readList),
			wantType: DomainEventReadListAdded,
			wantPayload: map[string]interface{}{
				"readListId": readList.ID,
				"name":       readList.Name,
				"bookIds":    readList.BookIDs,
			},
		},
		{
			name:     "ThumbnailBookAddedEvent",
			event:    ThumbnailBookAddedEvent(thumbBook, series.ID),
			wantType: DomainEventThumbnailBookAdded,
			wantPayload: map[string]interface{}{
				"bookId":   thumbBook.BookID,
				"seriesId": series.ID,
				"selected": thumbBook.Selected,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.event.Type != tt.wantType {
				t.Fatalf("Type = %v, want %v", tt.event.Type, tt.wantType)
			}
			if !reflect.DeepEqual(tt.event.Payload, tt.wantPayload) {
				t.Fatalf("Payload = %#v, want %#v", tt.event.Payload, tt.wantPayload)
			}
		})
	}
}
