package app

import (
	"context"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/event/listener"
	"github.com/stretchr/testify/require"
)

type metadataRefreshRecorder struct {
	seriesIDs []string
}

func (r *metadataRefreshRecorder) RefreshMetadata(_ context.Context, seriesID string) error {
	r.seriesIDs = append(r.seriesIDs, seriesID)
	return nil
}

func TestMetadataEventRegistrationRefreshesOnceForBookUpdate(t *testing.T) {
	bus := events.NewEventBus(nil)
	t.Cleanup(bus.Stop)
	refresher := &metadataRefreshRecorder{}
	setupMetadataEventListeners(bus, listener.NewMetadataListener(refresher, nil))

	for _, eventType := range []model.DomainEventType{
		model.DomainEventBookUpdated,
		model.DomainEventBookMetadataUpdated,
	} {
		bus.PublishSync(context.Background(), model.DomainEvent{
			Type: eventType, Payload: map[string]interface{}{"seriesId": "series-1"},
		})
	}

	require.Equal(t, []string{"series-1"}, refresher.seriesIDs)
}

func TestMetadataEventRegistrationRetainsBookSources(t *testing.T) {
	for _, eventType := range []model.DomainEventType{
		model.DomainEventBookAdded,
		model.DomainEventBookUpdated,
		model.DomainEventBookDeleted,
		model.DomainEventBookImported,
	} {
		t.Run(string(eventType), func(t *testing.T) {
			bus := events.NewEventBus(nil)
			t.Cleanup(bus.Stop)
			refresher := &metadataRefreshRecorder{}
			setupMetadataEventListeners(bus, listener.NewMetadataListener(refresher, nil))
			bus.PublishSync(context.Background(), model.DomainEvent{
				Type: eventType, Payload: map[string]interface{}{"seriesId": "series-1"},
			})
			require.Equal(t, []string{"series-1"}, refresher.seriesIDs)
		})
	}
}

func TestMetadataEventRegistrationPreservesBookChangedSSE(t *testing.T) {
	bus := events.NewEventBus(nil)
	t.Cleanup(bus.Stop)
	refresher := &metadataRefreshRecorder{}
	setupMetadataEventListeners(bus, listener.NewMetadataListener(refresher, nil))
	broker := sse.NewBroker()
	go broker.Run()
	client := &sse.Client{ID: "metadata-test", Send: make(chan sse.Event, 1)}
	broker.Register(client)
	t.Cleanup(func() { broker.Unregister(client) })
	setupSSEEventListeners(bus, broker)
	payload := map[string]interface{}{"seriesId": "series-1", "bookId": "book-1"}
	bus.PublishSync(context.Background(), model.DomainEvent{
		Type: model.DomainEventBookUpdated, Payload: payload,
	})

	select {
	case event := <-client.Send:
		require.Equal(t, sse.EventTypeBookChanged, event.Type)
		require.Equal(t, payload, event.Data)
	case <-time.After(time.Second):
		t.Fatal("BookUpdated did not reach the SSE client")
	}
	require.Equal(t, []string{"series-1"}, refresher.seriesIDs)
}
