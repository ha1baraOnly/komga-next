package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func registerBookProgressRoutes(t *testing.T, f *contentAuthorizationFixture, progress service.ReadProgressService, userID string, options ...BookHandlerOption) *sse.Client {
	t.Helper()
	broker := sse.NewBroker()
	t.Cleanup(broker.Stop)
	client := &sse.Client{ID: "progress-client", UserID: userID, Send: make(chan sse.Event, 4)}
	require.True(t, broker.Register(client))
	f.router = gin.New()
	f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
	h := NewBookHandler(nil, WithBookUserService(f.users), WithBookDtoRepo(f.books), WithProgressService(progress), WithSSEBroker(broker))
	for _, option := range options {
		option(h)
	}
	h.RegisterRoutes(f.router.Group("/api/v1"))
	return client
}

func TestBookHandler_UpdateReadProgress_Modified(t *testing.T) {
	modified := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		body       string
		timed      bool
		applied    bool
		err        error
		status     int
		eventCount int
	}{
		{name: "modified write", body: `{"page":3,"modified":"2026-01-02T00:00:00Z"}`, timed: true, applied: true, status: 204, eventCount: 1},
		{name: "stale no-op", body: `{"page":3,"modified":"2026-01-02T00:00:00Z"}`, timed: true, status: 204},
		{name: "legacy write", body: `{"page":3}`, applied: true, status: 204, eventCount: 1},
		{name: "null modified", body: `{"page":3,"modified":null}`, applied: true, status: 204, eventCount: 1},
		{name: "invalid modified", body: `{"page":3,"modified":"invalid"}`, status: 400},
		{name: "numeric modified", body: `{"page":3,"modified":123}`, status: 400},
		{name: "write failure", body: `{"page":3,"modified":"2026-01-02T00:00:00Z"}`, timed: true, err: errors.New("write failed"), status: 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			progress := new(MockReadProgressService)
			requestContext := mock.MatchedBy(func(ctx context.Context) bool {
				return ctx.Value(contentAuthorizationRequestKey{}) == "http-boundary"
			})
			if tc.status != http.StatusBadRequest {
				if tc.timed {
					progress.On("MarkProgressAt", requestContext, "book-1", "reader", 3, false, (*model.R2Locator)(nil), modified).Return(tc.applied, tc.err).Once()
				} else {
					progress.On("MarkProgress", requestContext, "book-1", "reader", 3, false, (*model.R2Locator)(nil)).Return(tc.err).Once()
				}
			}
			client := registerBookProgressRoutes(t, f, progress, "reader")
			response := f.request(t, http.MethodPatch, "/api/v1/books/book-1/read-progress", "reader", tc.body)
			requireContentStatus(t, response, tc.status)
			require.Equal(t, 1, f.users.calls)
			require.Equal(t, 1, f.probe.calls)
			require.Zero(t, f.books.rawReads)
			require.Len(t, client.Send, tc.eventCount)
			if tc.eventCount != 0 {
				event := <-client.Send
				require.Equal(t, sse.EventTypeReadProgressChanged, event.Type)
				require.Equal(t, map[string]string{"bookId": "book-1", "userId": "reader"}, event.Data)
			}
			if tc.status == http.StatusBadRequest {
				require.Empty(t, progress.Calls)
			}
			progress.AssertExpectations(t)
		})
	}
}

type bookProgressRawRepository struct {
	repository.BookDtoRepository
	reads int
}

func (r *bookProgressRawRepository) FindByIDOrNull(ctx context.Context, id, userID string) (*repository.BookDTO, error) {
	r.reads++
	return nil, errors.New("unexpected unscoped book lookup")
}

func TestBookHandler_ReadProgress_Authorization(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			for _, tc := range []struct {
				name       string
				status     int
				message    string
				userCalls  int
				scopeCalls int
			}{
				{name: "unauthenticated", status: http.StatusUnauthorized, message: "Missing authentication token"},
				{name: "hidden", status: http.StatusNotFound, message: "Content not found", userCalls: 1, scopeCalls: 1},
				{name: "missing", status: http.StatusNotFound, message: "Content not found", userCalls: 1, scopeCalls: 1},
				{name: "empty libraries", status: http.StatusNotFound, message: "Content not found", userCalls: 1, scopeCalls: 1},
				{name: "missing user service", status: http.StatusServiceUnavailable, message: "User service unavailable"},
				{name: "missing book repository", status: http.StatusServiceUnavailable, message: "Content access service unavailable", userCalls: 1},
				{name: "missing scoped repository", status: http.StatusServiceUnavailable, message: "Content access service unavailable", userCalls: 1},
				{name: "user deleted", status: http.StatusUnauthorized, message: "Unauthorized", userCalls: 1},
				{name: "user lookup error", status: http.StatusInternalServerError, message: "Failed to load user authorization", userCalls: 1},
				{name: "missing progress service", status: http.StatusServiceUnavailable, message: "Progress service not available", userCalls: 1, scopeCalls: 1},
			} {
				t.Run(tc.name, func(t *testing.T) {
					f := newContentAuthorizationFixture(t)
					progress := new(MockReadProgressService)
					raw := &bookProgressRawRepository{}
					userID, bookID := "reader", "visible-a"
					var options []BookHandlerOption
					switch tc.name {
					case "unauthenticated":
						userID = ""
					case "hidden", "missing":
						bookID = tc.name
					case "empty libraries":
						userID = "empty"
					case "missing user service":
						options = append(options, WithBookUserService(nil))
					case "missing book repository":
						options = append(options, WithBookDtoRepo(nil))
					case "missing scoped repository":
						options = append(options, WithBookDtoRepo(raw))
					case "user deleted":
						f.users.err = model.ErrUserNotFound
					case "user lookup error":
						f.users.err = errors.New("private authorization database error")
					case "missing progress service":
						options = append(options, WithProgressService(nil))
					}
					client := registerBookProgressRoutes(t, f, progress, userID, options...)
					body := strings.NewReader("{")
					request := httptest.NewRequest(method, "/api/v1/books/"+bookID+"/read-progress", body)
					request.Header.Set("Content-Type", "application/json")
					response := f.serve(t, request, userID)
					requireContentStatus(t, response, tc.status)
					require.Contains(t, response.Body.String(), tc.message)
					require.NotContains(t, response.Body.String(), "private authorization database error")
					require.Equal(t, 1, body.Len(), "rejected request read the body")
					require.Equal(t, tc.userCalls, f.users.calls)
					require.Equal(t, tc.scopeCalls, f.probe.calls)
					require.Zero(t, f.books.rawReads+raw.reads)
					require.Empty(t, progress.Calls)
					require.Empty(t, client.Send)
				})
			}
		})
	}
}

func TestBookHandler_ReadProgress_VisibleRead(t *testing.T) {
	for _, tc := range []struct {
		name     string
		progress *model.ReadProgress
		err      error
	}{
		{name: "saved progress", progress: &model.ReadProgress{BookID: "visible-a", UserID: "reader", Page: 8, Completed: true}},
		{name: "no progress"},
		{name: "missing progress", err: errors.New("progress not found")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			progress := new(MockReadProgressService)
			requestContext := mock.MatchedBy(func(ctx context.Context) bool {
				return ctx.Value(contentAuthorizationRequestKey{}) == "http-boundary"
			})
			progress.On("GetProgress", requestContext, "visible-a", "reader").Return(tc.progress, tc.err).Once()
			client := registerBookProgressRoutes(t, f, progress, "reader")
			response := f.request(t, http.MethodGet, "/api/v1/books/visible-a/read-progress", "reader", "")
			requireContentStatus(t, response, http.StatusOK)
			if tc.progress == nil {
				require.Equal(t, "null", response.Body.String())
			} else {
				require.Contains(t, response.Body.String(), `"page":8`)
				require.Contains(t, response.Body.String(), `"completed":true`)
			}
			require.Equal(t, 1, f.users.calls)
			require.Equal(t, 1, f.probe.calls)
			require.Zero(t, f.books.rawReads)
			require.Empty(t, client.Send)
			progress.AssertExpectations(t)
		})
	}
}

func TestBookHandler_ReadProgress_ManualAndBatchOperations(t *testing.T) {
	for _, tc := range []struct {
		name    string
		method  string
		bookIDs []string
	}{
		{name: "manual mark read", method: http.MethodPatch, bookIDs: []string{"visible-a"}},
		{name: "batch mark read", method: http.MethodPatch, bookIDs: []string{"visible-a", "visible-b"}},
		{name: "manual mark unread", method: http.MethodDelete, bookIDs: []string{"visible-a"}},
		{name: "batch mark unread", method: http.MethodDelete, bookIDs: []string{"visible-a", "visible-b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			progress := new(MockReadProgressService)
			requestContext := mock.MatchedBy(func(ctx context.Context) bool {
				return ctx.Value(contentAuthorizationRequestKey{}) == "http-boundary"
			})
			for _, bookID := range tc.bookIDs {
				if tc.method == http.MethodPatch {
					progress.On("MarkProgress", requestContext, bookID, "reader", 1, true, (*model.R2Locator)(nil)).Return(nil).Once()
				} else {
					progress.On("DeleteProgress", requestContext, bookID, "reader").Return(nil).Once()
				}
			}
			client := registerBookProgressRoutes(t, f, progress, "reader")
			body, eventType := "", sse.EventTypeReadProgressDeleted
			if tc.method == http.MethodPatch {
				body, eventType = `{"completed":true}`, sse.EventTypeReadProgressChanged
			}
			for _, bookID := range tc.bookIDs {
				response := f.request(t, tc.method, "/api/v1/books/"+bookID+"/read-progress", "reader", body)
				requireContentStatus(t, response, http.StatusNoContent)
				require.Zero(t, response.Body.Len())
			}
			require.Equal(t, len(tc.bookIDs), f.users.calls)
			require.Equal(t, len(tc.bookIDs), f.probe.calls)
			require.Zero(t, f.books.rawReads)
			require.Len(t, progress.Calls, len(tc.bookIDs))
			require.Len(t, client.Send, len(tc.bookIDs))
			for _, bookID := range tc.bookIDs {
				event := <-client.Send
				require.Equal(t, eventType, event.Type)
				require.Equal(t, map[string]string{"bookId": bookID, "userId": "reader"}, event.Data)
			}
			progress.AssertExpectations(t)
		})
	}
}
