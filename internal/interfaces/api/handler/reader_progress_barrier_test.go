package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/require"
)

type completedProgressHTTPCall struct {
	ctx            context.Context
	bookID, userID string
	page           int
}

type completedProgressHTTPStub struct {
	*MockReadProgressService
	applied map[string]bool
	errors  map[string]error
	calls   []completedProgressHTTPCall
}

func newCompletedProgressHTTPStub() *completedProgressHTTPStub {
	return &completedProgressHTTPStub{
		MockReadProgressService: new(MockReadProgressService),
		applied:                 map[string]bool{}, errors: map[string]error{},
	}
}

func (s *completedProgressHTTPStub) MarkCompletedProgress(ctx context.Context, bookID, userID string, page int) (bool, error) {
	s.calls = append(s.calls, completedProgressHTTPCall{ctx: ctx, bookID: bookID, userID: userID, page: page})
	return s.applied[bookID], s.errors[bookID]
}

func registerReadListCompletionRoutes(f *contentAuthorizationFixture, progress service.ReadProgressService) {
	f.router = gin.New()
	f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
	NewReadListHandlerWithOptions(f.readLists, WithReadListUserService(f.users), WithReadListProgressService(progress)).RegisterRoutes(f.router.Group("/api/v1"))
}

func registerSeriesCompletionRoutes(t *testing.T, f *contentAuthorizationFixture, progress service.ReadProgressService, booksAvailable bool) (*mihonSeriesBooksStub, *SeriesV2Handler) {
	t.Helper()
	f.router = gin.New()
	f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
	books := &mihonSeriesBooksStub{t: t, probe: f.probe, books: []repository.BookDTO{
		{ID: "beyond-target", NumberSort: 30}, {ID: "visible-b", NumberSort: 20}, {ID: "visible-a", NumberSort: 10},
	}}
	options := []SeriesV2HandlerOption{WithV2ProgressService(progress), WithV2UserService(f.users), WithV2SeriesDtoRepo(f.series)}
	if booksAvailable {
		options = append(options, WithV2BookDtoRepo(books))
	}
	h := NewSeriesV2Handler(nil, options...)
	h.RegisterRoutes(f.router.Group("/api/v2"))
	return books, h
}

func requireCompletedHTTPCalls(t *testing.T, progress *completedProgressHTTPStub, ids ...string) {
	t.Helper()
	require.Len(t, progress.calls, len(ids))
	for i, id := range ids {
		call := progress.calls[i]
		require.Equal(t, id, call.bookID)
		require.Equal(t, "reader", call.userID)
		require.Equal(t, 1, call.page)
		require.Equal(t, "http-boundary", call.ctx.Value(contentAuthorizationRequestKey{}))
	}
	require.Empty(t, progress.Calls, "bulk completion must not read progress or use legacy mark/skip paths")
}

func TestReaderProgressBarrierHTTP_AllTargetsUseAtomicCompletion(t *testing.T) {
	for _, route := range []string{"readlist", "series-v2"} {
		for _, mixed := range []bool{false, true} {
			t.Run(route+"/mixed="+stringBool(mixed), func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				progress := newCompletedProgressHTTPStub()
				progress.applied["visible-b"] = mixed
				target, body := "/api/v1/readlists/mixed/read-progress/tachiyomi", `{"lastBookRead":2}`
				if route == "readlist" {
					registerReadListCompletionRoutes(f, progress)
				} else {
					books, _ := registerSeriesCompletionRoutes(t, f, progress, true)
					t.Cleanup(func() { require.Equal(t, 1, books.calls) })
					target, body = "/api/v2/series/series-1/read-progress/tachiyomi", `{"lastBookNumberSortRead":20}`
				}
				w := f.request(t, http.MethodPut, target, "reader", body)
				require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
				requireCompletedHTTPCalls(t, progress, "visible-a", "visible-b")
				require.Zero(t, f.readLists.rawReads)
			})
		}
	}
}

func TestReaderProgressBarrierHTTP_CompletionFailuresCannotReportSuccess(t *testing.T) {
	for _, route := range []string{"readlist", "series-v2"} {
		for _, tc := range []struct {
			name string
			err  error
			code int
		}{
			{"unavailable", model.ErrProgressVersionUnavailable, 503},
			{"storage failure", errors.New("private database diagnostic"), 500},
			{"unknown conflict outcome", readerHTTPUnknownOutcome{model.ErrProgressConflict}, 500},
		} {
			t.Run(route+"/"+tc.name, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				progress := newCompletedProgressHTTPStub()
				progress.errors["visible-a"] = tc.err
				target, body := "/api/v1/readlists/mixed/read-progress/tachiyomi", `{"lastBookRead":2}`
				if route == "readlist" {
					registerReadListCompletionRoutes(f, progress)
				} else {
					books, _ := registerSeriesCompletionRoutes(t, f, progress, true)
					t.Cleanup(func() { require.Equal(t, 1, books.calls) })
					target, body = "/api/v2/series/series-1/read-progress/tachiyomi", `{"lastBookNumberSortRead":20}`
				}
				w := f.request(t, http.MethodPut, target, "reader", body)
				require.Equal(t, tc.code, w.Code, w.Body.String())
				require.NotContains(t, w.Body.String(), "private database diagnostic")
				requireCompletedHTTPCalls(t, progress, "visible-a")
			})
		}
	}
}

func TestReaderProgressBarrierHTTP_MissingCompletionCapability(t *testing.T) {
	for _, route := range []string{"readlist", "series-v2"} {
		for _, dependency := range []string{"legacy progress", "nil progress", "nil book"} {
			if route == "readlist" && dependency == "nil book" {
				continue
			}
			t.Run(route+"/"+dependency, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				legacy := new(MockReadProgressService)
				var progress service.ReadProgressService = legacy
				if dependency == "nil progress" {
					progress = nil
				}
				target, body := "/api/v1/readlists/mixed/read-progress/tachiyomi", `{"lastBookRead":2}`
				if route == "readlist" {
					registerReadListCompletionRoutes(f, progress)
				} else {
					registerSeriesCompletionRoutes(t, f, progress, dependency != "nil book")
					target, body = "/api/v2/series/series-1/read-progress/tachiyomi", `{"lastBookNumberSortRead":20}`
				}
				w := f.request(t, http.MethodPut, target, "reader", body)
				require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
				require.Empty(t, legacy.Calls)
			})
		}
	}
}

func TestReadListCompletionHTTP_VisibilityBeforeBodyOrCompletion(t *testing.T) {
	for _, tc := range []struct {
		name, id, userID string
		code             int
	}{
		{"anonymous", "mixed", "", 401}, {"hidden", "hidden", "reader", 404},
		{"missing", "missing", "reader", 404}, {"empty scope", "mixed", "empty", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			progress := newCompletedProgressHTTPStub()
			registerReadListCompletionRoutes(f, progress)
			body := &miscParityBodyProbe{reader: strings.NewReader("{")}
			req := httptest.NewRequest(http.MethodPut, "/api/v1/readlists/"+tc.id+"/read-progress/tachiyomi", body)
			req.Header.Set("Content-Type", "application/json")
			w := f.serve(t, req, tc.userID)
			require.Equal(t, tc.code, w.Code, w.Body.String())
			require.Zero(t, body.reads)
			requireCompletedHTTPCalls(t, progress)
		})
	}
}
