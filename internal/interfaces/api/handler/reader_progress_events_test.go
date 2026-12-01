package handler

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/stretchr/testify/require"
)

type readerProgressSSERepository struct {
	repository.ReadProgressRepository
	repository.ReadProgressStateRepository
	writes int
}

func (r *readerProgressSSERepository) UpsertConditional(ctx context.Context, progress *model.ReadProgress, baseRevision int64, operationID, payloadHash string) (*model.ReadProgressWriteResult, error) {
	r.writes++
	return &model.ReadProgressWriteResult{Revision: baseRevision + 1, Applied: true}, nil
}

func (r *readerProgressSSERepository) UpsertProgressionIfNewer(ctx context.Context, progress *model.ReadProgress) (bool, error) {
	r.writes++
	return true, nil
}

func TestReaderProgressHTTP_ServiceAndHandlerDeliverOneEvent(t *testing.T) {
	for _, route := range []struct {
		name, method, suffix, body string
		status                     int
	}{
		{"comic conditional", http.MethodPatch, "/read-progress", `{"page":3` + readerConditionalFields + `}`, 200},
		{"Readium conditional", http.MethodPut, "/progression", `{` + readerReadiumFields + readerConditionalFields + `}`, 200},
		{"Readium legacy", http.MethodPut, "/progression", `{` + readerReadiumFields + `}`, 204},
	} {
		for _, withBus := range []bool{false, true} {
			t.Run(route.name+"/eventbus="+stringBool(withBus), func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				repo := &readerProgressSSERepository{}
				var bus *events.EventBus
				if withBus {
					bus = events.NewEventBus(&events.EventBusConfig{WorkerPoolSize: 1})
					t.Cleanup(bus.Stop)
				}
				progress := service.NewReadProgressServiceWithEventBus(repo, nil, nil, bus)
				var broker *sse.Broker
				client := registerBookProgressRoutes(t, f, progress, "reader", func(h *BookHandler) { broker = h.sseBroker })
				forwarded := make(chan model.DomainEvent, 1)
				if bus != nil {
					bus.Subscribe(model.DomainEventReadProgressChanged, func(ctx context.Context, event model.DomainEvent) {
						userID, _ := event.Payload["userId"].(string)
						broker.BroadcastToUser(userID, sse.NewEvent(sse.EventTypeReadProgressChanged, event.Payload))
						forwarded <- event
					})
				}
				w := f.request(t, route.method, "/api/v1/books/visible-a"+route.suffix, "reader", route.body)
				require.Equal(t, route.status, w.Code, w.Body.String())
				require.Equal(t, 1, repo.writes)
				if bus != nil {
					select {
					case event := <-forwarded:
						require.Equal(t, "visible-a", event.Payload["bookId"])
						require.Equal(t, "reader", event.Payload["userId"])
					case <-time.After(time.Second):
						t.Fatal("applied service write did not forward its domain event")
					}
				}
				require.Len(t, client.Send, 1, "service event forwarding and handler fallback must deliver exactly one SSE")
			})
		}
	}
}
