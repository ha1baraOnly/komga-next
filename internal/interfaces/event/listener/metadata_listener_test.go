package listener

import (
	"context"
	"errors"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

type testSeriesMetadataRefresher struct {
	calls []string
	errBy map[string]error
}

func (r *testSeriesMetadataRefresher) RefreshMetadata(ctx context.Context, seriesID string) error {
	r.calls = append(r.calls, seriesID)
	if r.errBy != nil {
		if err, ok := r.errBy[seriesID]; ok {
			return err
		}
	}
	return nil
}

type testBookLookup struct {
	books map[string]*model.Book
	err   error
	calls []string
}

func (b *testBookLookup) FindByID(ctx context.Context, id string) (*model.Book, error) {
	b.calls = append(b.calls, id)
	if b.err != nil {
		return nil, b.err
	}
	if b.books == nil {
		return nil, nil
	}
	return b.books[id], nil
}

func TestMetadataListener_Handle_UsesSeriesIDFromPayload(t *testing.T) {
	ctx := context.Background()
	refresher := &testSeriesMetadataRefresher{}
	bookRepo := &testBookLookup{err: errors.New("should not be called")}
	listener := NewMetadataListener(refresher, bookRepo)

	listener.Handle(ctx, model.DomainEvent{
		Type: model.DomainEventBookDeleted,
		Payload: map[string]interface{}{
			"bookId":   "book-1",
			"seriesId": "series-from-payload",
		},
	})

	if len(refresher.calls) != 1 || refresher.calls[0] != "series-from-payload" {
		t.Fatalf("expected payload series refresh, got calls: %#v", refresher.calls)
	}
	if len(bookRepo.calls) != 0 {
		t.Fatalf("expected no book lookup, got calls: %#v", bookRepo.calls)
	}
}

func TestMetadataListener_Handle_FallbackToBookLookup(t *testing.T) {
	ctx := context.Background()
	refresher := &testSeriesMetadataRefresher{}
	bookRepo := &testBookLookup{
		books: map[string]*model.Book{
			"book-1": {ID: "book-1", SeriesID: "series-from-book"},
		},
	}
	listener := NewMetadataListener(refresher, bookRepo)

	listener.Handle(ctx, model.DomainEvent{
		Type: model.DomainEventBookUpdated,
		Payload: map[string]interface{}{
			"bookId": "book-1",
		},
	})

	if len(bookRepo.calls) != 1 || bookRepo.calls[0] != "book-1" {
		t.Fatalf("expected one lookup for book-1, got calls: %#v", bookRepo.calls)
	}
	if len(refresher.calls) != 1 || refresher.calls[0] != "series-from-book" {
		t.Fatalf("expected series-from-book refresh, got calls: %#v", refresher.calls)
	}
}

func TestMetadataListener_Handle_UsesBookFromPayloadWhenLookupFails(t *testing.T) {
	ctx := context.Background()
	refresher := &testSeriesMetadataRefresher{}
	bookRepo := &testBookLookup{err: errors.New("db down")}
	listener := NewMetadataListener(refresher, bookRepo)

	listener.Handle(ctx, model.DomainEvent{
		Type: model.DomainEventBookDeleted,
		Payload: map[string]interface{}{
			"book": &model.Book{ID: "book-1", SeriesID: "series-from-book-payload"},
		},
	})

	if len(refresher.calls) != 1 || refresher.calls[0] != "series-from-book-payload" {
		t.Fatalf("expected payload book series refresh, got calls: %#v", refresher.calls)
	}
	if len(bookRepo.calls) != 0 {
		t.Fatalf("expected no lookup when payload has book object, got calls: %#v", bookRepo.calls)
	}
}

func TestMetadataListener_Handle_NoSeriesIDAndLookupMissDoesNothing(t *testing.T) {
	ctx := context.Background()
	refresher := &testSeriesMetadataRefresher{}
	bookRepo := &testBookLookup{}
	listener := NewMetadataListener(refresher, bookRepo)

	listener.Handle(ctx, model.DomainEvent{
		Type: model.DomainEventBookDeleted,
		Payload: map[string]interface{}{
			"bookId": "missing-book",
		},
	})

	if len(bookRepo.calls) != 1 || bookRepo.calls[0] != "missing-book" {
		t.Fatalf("expected lookup for missing-book, got calls: %#v", bookRepo.calls)
	}
	if len(refresher.calls) != 0 {
		t.Fatalf("expected no metadata refresh call, got: %#v", refresher.calls)
	}
}

func TestMetadataListener_Handle_RefreshErrorIsIgnored(t *testing.T) {
	ctx := context.Background()
	refresher := &testSeriesMetadataRefresher{
		errBy: map[string]error{
			"series-1": errors.New("refresh failed"),
		},
	}
	listener := NewMetadataListener(refresher, nil)

	listener.Handle(ctx, model.DomainEvent{
		Type: model.DomainEventBookUpdated,
		Payload: map[string]interface{}{
			"seriesId": "series-1",
		},
	})

	if len(refresher.calls) != 1 || refresher.calls[0] != "series-1" {
		t.Fatalf("expected refresher to be called once, got: %#v", refresher.calls)
	}
}

func TestMetadataListener_Handle_NilListenerOrRefresherNoop(t *testing.T) {
	ctx := context.Background()
	event := model.DomainEvent{Type: model.DomainEventBookDeleted}

	var nilListener *MetadataListener
	nilListener.Handle(ctx, event)

	listenerWithNilRefresher := NewMetadataListener(nil, nil)
	listenerWithNilRefresher.Handle(ctx, event)
}

func TestExtractBookIDFromPayload(t *testing.T) {
	tests := []struct {
		name    string
		payload map[string]interface{}
		want    string
	}{
		{
			name: "bookId field",
			payload: map[string]interface{}{
				"bookId": "book-1",
			},
			want: "book-1",
		},
		{
			name: "book object field",
			payload: map[string]interface{}{
				"book": &model.Book{ID: "book-2"},
			},
			want: "book-2",
		},
		{
			name: "empty payload",
			payload: map[string]interface{}{
				"bookId": "",
			},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractBookIDFromPayload(tt.payload); got != tt.want {
				t.Fatalf("extractBookIDFromPayload() = %q, want %q", got, tt.want)
			}
		})
	}
}
