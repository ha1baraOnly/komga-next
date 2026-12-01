package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
	"github.com/stretchr/testify/require"
)

type mihonSeriesBooksStub struct {
	repository.BookDtoRepository
	t     *testing.T
	probe *contentAuthorizationScopeProbe
	books []repository.BookDTO
	calls int
	err   error
}

func (s *mihonSeriesBooksStub) FindAllWithSearch(ctx context.Context, search model.BookSearch, sc model.SearchContext, pageable model.Pageable) (*model.Page[repository.BookDTO], error) {
	s.calls++
	s.probe.record(ctx, sc)
	condition, ok := search.BookCondition.(*model.SeriesIdCondition)
	require.True(s.t, ok)
	require.Equal(s.t, "series-1", condition.Operator.Value)
	require.Equal(s.t, model.OpIs, condition.Operator.Operator)
	require.True(s.t, pageable.Unpaged(), "chapter writes must not truncate at a default page size")
	require.Equal(s.t, []model.Sort{{Property: "metadata.numberSort", Direction: "ASC"}}, pageable.Sort)
	if s.err != nil {
		return nil, s.err
	}
	return &model.Page[repository.BookDTO]{Content: append([]repository.BookDTO(nil), s.books...), TotalElements: int64(len(s.books))}, nil
}

type mihonSeriesProgressStub struct {
	repository.ReadProgressDtoRepository
	t     *testing.T
	value *repository.TachiyomiReadProgressV2DTO
	calls int
	err   error
}

func (s *mihonSeriesProgressStub) FindProgressV2BySeries(ctx context.Context, seriesID, userID string) (*repository.TachiyomiReadProgressV2DTO, error) {
	s.calls++
	require.Equal(s.t, "series-1", seriesID)
	require.Equal(s.t, "reader", userID)
	require.Equal(s.t, "http-boundary", ctx.Value(contentAuthorizationRequestKey{}))
	return s.value, s.err
}

func newMihonSeriesFixture(t *testing.T) (*contentAuthorizationFixture, *mihonSeriesBooksStub, *completedProgressHTTPStub, *mihonSeriesProgressStub, *SeriesV2Handler) {
	t.Helper()
	f := newContentAuthorizationFixture(t)
	books := &mihonSeriesBooksStub{t: t, probe: f.probe}
	progress := newCompletedProgressHTTPStub()
	read := &mihonSeriesProgressStub{t: t}
	h := NewSeriesV2Handler(nil, WithV2UserService(f.users), WithV2SeriesDtoRepo(f.series), WithV2BookDtoRepo(books), WithV2ProgressService(progress), WithV2ReadProgressDtoRepo(read))
	f.router = gin.New()
	f.router.Use(middleware.AuthMiddleware(middleware.AuthConfig{JWTService: f.jwt}))
	h.RegisterRoutes(f.router.Group("/api/v2"))
	return f, books, progress, read, h
}

func TestMihonSeriesHTTPVisibilityBeforeReadsAndBody(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, tc := range []struct {
			id, user string
			status   int
		}{
			{"series-1", "", 401}, {"hidden", "reader", 404}, {"missing", "reader", 404}, {"series-1", "empty", 404},
		} {
			t.Run(method+"/"+tc.id+"/"+tc.user, func(t *testing.T) {
				f, books, progress, read, _ := newMihonSeriesFixture(t)
				body := &miscParityBodyProbe{reader: strings.NewReader("{")}
				req := httptest.NewRequest(method, "/api/v2/series/"+tc.id+"/read-progress/tachiyomi", body)
				req.Header.Set("Content-Type", "application/json")
				w := f.serve(t, req, tc.user)
				require.Equal(t, tc.status, w.Code, w.Body.String())
				require.Zero(t, body.reads)
				require.Zero(t, books.calls+read.calls)
				require.Empty(t, progress.calls)
			})
		}
	}
}

func TestMihonSeriesHTTPReadFloatContract(t *testing.T) {
	f, _, _, read, _ := newMihonSeriesFixture(t)
	read.value = &repository.TachiyomiReadProgressV2DTO{BooksCount: 5, BooksReadCount: 2, BooksUnreadCount: 2, BooksInProgressCount: 1, LastReadContinuousNumberSort: 1.3, MaxNumberSort: 10.5}
	w := f.request(t, http.MethodGet, "/api/v2/series/series-1/read-progress/tachiyomi", "reader", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var value dto.TachiyomiReadProgressV2DTO
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &value))
	require.Equal(t, float32(1.3), value.LastReadContinuousNumberSort)
	require.Equal(t, float32(10.5), value.MaxNumberSort)
	require.Equal(t, 5, value.BooksCount)
	require.Equal(t, 2, value.BooksReadCount)
	require.Equal(t, 1, read.calls)
}

func TestMihonSeriesHTTPFloatThresholdAndUnpagedWrite(t *testing.T) {
	for _, tc := range []struct {
		threshold string
		count     int
	}{{"1.3", 13}, {"59.3", 593}} {
		t.Run(tc.threshold, func(t *testing.T) {
			f, books, progress, _, _ := newMihonSeriesFixture(t)
			for i := 600; i >= 1; i-- {
				books.books = append(books.books, repository.BookDTO{ID: fmt.Sprintf("chapter-%03d", i), NumberSort: float64(i) / 10})
			}
			w := f.request(t, http.MethodPut, "/api/v2/series/series-1/read-progress/tachiyomi", "reader", fmt.Sprintf("{\"lastBookNumberSortRead\":%s}", tc.threshold))
			require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
			require.Equal(t, 1, books.calls)
			require.Len(t, progress.calls, tc.count)
			for i, call := range progress.calls {
				require.Equal(t, fmt.Sprintf("chapter-%03d", i+1), call.bookID)
				require.Equal(t, "reader", call.userID)
				require.Equal(t, 1, call.page)
			}
			require.Equal(t, fmt.Sprintf("chapter-%03d", tc.count), progress.calls[tc.count-1].bookID, "equal fractional last chapter must be included")
		})
	}
}

func TestMihonSeriesHTTPMissingDependenciesAndReadErrors(t *testing.T) {
	for _, tc := range []string{"users", "visibility", "books", "progress", "read repository", "read error", "nil read"} {
		t.Run(tc, func(t *testing.T) {
			f, books, progress, read, h := newMihonSeriesFixture(t)
			method, body, status := http.MethodPut, `{"lastBookNumberSortRead":1.3}`, http.StatusServiceUnavailable
			switch tc {
			case "users":
				h.userService = nil
			case "visibility":
				h.seriesDtoRepo = nil
			case "books":
				h.bookDtoRepo = nil
			case "progress":
				h.progressService = nil
			case "read repository":
				h.readProgressDtoRepo = nil
				method, body = http.MethodGet, ""
			case "read error":
				read.err = errors.New("private SQL diagnostic")
				method, body, status = http.MethodGet, "", 500
			case "nil read":
				method, body, status = http.MethodGet, "", 500
			}
			w := f.request(t, method, "/api/v2/series/series-1/read-progress/tachiyomi", "reader", body)
			require.Equal(t, status, w.Code, w.Body.String())
			require.NotContains(t, w.Body.String(), "private SQL diagnostic")
			require.Zero(t, books.calls)
			require.Empty(t, progress.calls)
		})
	}
}

func TestMihonReadListHTTPNonpositiveProgress(t *testing.T) {
	for _, tc := range []struct{ value, status int }{{0, http.StatusNoContent}, {-1, http.StatusBadRequest}} {
		t.Run(fmt.Sprint(tc.value), func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			progress := newCompletedProgressHTTPStub()
			registerReadListCompletionRoutes(f, progress)
			w := f.request(t, http.MethodPut, "/api/v1/readlists/mixed/read-progress/tachiyomi", "reader", fmt.Sprintf("{\"lastBookRead\":%d}", tc.value))
			require.Equal(t, tc.status, w.Code, w.Body.String())
			require.Empty(t, progress.calls)
			require.Zero(t, f.readLists.rawReads)
		})
	}
}
