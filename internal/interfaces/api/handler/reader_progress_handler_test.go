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
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/stretchr/testify/require"
)

type readerProgressHTTPStub struct {
	*MockReadProgressService
	state         *model.ReadProgressState
	stateErr      error
	result        *model.ReadProgressWriteResult
	writeErr      error
	invalidateErr error
	stateReads    int
	writes        int
	invalidated   []string
	lastUpdate    model.ReadProgressUpdate
	lastContext   context.Context
	lastBookID    string
	lastUserID    string
}

func newReaderProgressHTTPStub() *readerProgressHTTPStub {
	return &readerProgressHTTPStub{MockReadProgressService: new(MockReadProgressService)}
}

func (s *readerProgressHTTPStub) GetProgressState(ctx context.Context, bookID, userID string) (*model.ReadProgressState, error) {
	s.stateReads++
	s.lastContext, s.lastBookID, s.lastUserID = ctx, bookID, userID
	return s.state, s.stateErr
}

func (s *readerProgressHTTPStub) MarkReaderProgress(ctx context.Context, bookID, userID string, update model.ReadProgressUpdate) (*model.ReadProgressWriteResult, error) {
	s.writes++
	s.lastContext, s.lastBookID, s.lastUserID, s.lastUpdate = ctx, bookID, userID, update
	return s.result, s.writeErr
}

func (s *readerProgressHTTPStub) InvalidateProgress(ctx context.Context, bookID, userID string) error {
	s.invalidated = append(s.invalidated, bookID)
	s.lastContext, s.lastUserID = ctx, userID
	return s.invalidateErr
}

type readerHTTPUnknownOutcome struct{ err error }

func (e readerHTTPUnknownOutcome) Error() string                   { return e.err.Error() }
func (e readerHTTPUnknownOutcome) Unwrap() error                   { return e.err }
func (e readerHTTPUnknownOutcome) TransactionOutcomeUnknown() bool { return true }

func TestReaderProgressHTTP_StateSnapshot(t *testing.T) {
	readDate := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	position, fraction, before := 3, 0.25, "before"
	progress := &model.ReadProgress{
		BookID: "visible-a", UserID: "reader", Page: 3, ReadDate: readDate,
		UpdatedAt: readDate.AddDate(20, 0, 0), DeviceID: "device", DeviceName: "reader device",
		Locator: buildModelLocator(&dto.R2LocatorDTO{
			HREF: "Text/3.xhtml", Type: "application/xhtml+xml", Title: "Chapter 3",
			Locations: &dto.R2LocationsDTO{Position: &position, Progression: &fraction, Fragment: dto.R2FragmentDTO{"one", "two"}},
			Text:      &dto.R2TextDTO{Before: &before},
		}),
	}
	for _, tc := range []struct {
		name  string
		state *model.ReadProgressState
		err   error
		code  int
	}{
		{"absent", &model.ReadProgressState{}, nil, 200},
		{"tombstone", &model.ReadProgressState{Revision: 4, Deleted: true}, nil, 200},
		{"saved", &model.ReadProgressState{Revision: 9007199254740993, Progress: progress}, nil, 200},
		{"unavailable", nil, model.ErrProgressVersionUnavailable, 503},
		{"storage error", nil, errors.New("private database error"), 500},
		{"missing snapshot", nil, nil, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			reader := newReaderProgressHTTPStub()
			reader.state, reader.stateErr = tc.state, tc.err
			client := registerBookProgressRoutes(t, f, reader, "reader")
			w := f.request(t, http.MethodGet, "/api/v1/books/visible-a/read-progress/state", "reader", "")
			require.Equal(t, tc.code, w.Code, w.Body.String())
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			require.Equal(t, 1, reader.stateReads)
			require.Equal(t, "visible-a", reader.lastBookID)
			require.Equal(t, "reader", reader.lastUserID)
			require.Equal(t, "http-boundary", reader.lastContext.Value(contentAuthorizationRequestKey{}))
			require.Empty(t, reader.Calls, "state must not issue a second progress lookup")
			require.Empty(t, client.Send)
			require.NotContains(t, w.Body.String(), "private database error")
			if tc.code != http.StatusOK {
				return
			}
			var wire map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &wire))
			require.Len(t, wire, 4)
			require.Equal(t, fmt.Sprintf(`"%d"`, tc.state.Revision), string(wire["revision"]))
			var snapshot dto.ReadProgressStateDTO
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &snapshot))
			require.Equal(t, tc.state.Deleted, snapshot.Deleted)
			if tc.state.Progress == nil {
				require.Equal(t, "null", string(wire["progress"]))
				require.Equal(t, "null", string(wire["progression"]))
			} else {
				require.Equal(t, 3, snapshot.Progress.Page)
				require.True(t, readDate.Equal(snapshot.Progression.Modified))
				require.Equal(t, "device", snapshot.Progression.Device.ID)
				require.Equal(t, "Chapter 3", snapshot.Progression.Locator.Title)
				require.Equal(t, dto.R2FragmentDTO{"one", "two"}, snapshot.Progression.Locator.Locations.Fragment)
				require.Equal(t, "before", *snapshot.Progression.Locator.Text.Before)
			}
		})
	}
}

const readerConditionalFields = `,"baseRevision":"9007199254740993","operationId":"operation-1","readerUserId":"reader"`
const readerReadiumFields = `"modified":"2001-02-03T04:05:06+01:00","device":{"id":"device","name":"reader device"},"locator":{"href":"Text/3.xhtml","type":"application/xhtml+xml","title":"Chapter 3","locations":{"fragment":["one","two"],"position":3,"progression":0.25,"totalProgression":0.5},"text":{"before":"before","highlight":"highlight","after":"after"}}`

func TestReaderProgressHTTP_ConditionalWrites(t *testing.T) {
	for _, method := range []string{http.MethodPatch, http.MethodPut} {
		for _, tc := range []struct {
			name    string
			applied bool
			err     error
			status  int
			events  int
		}{
			{"applied", true, nil, 200, 1},
			{"replay", false, nil, 200, 0},
			{"conflict", false, model.ErrProgressConflict, 409, 0},
			{"unavailable", false, model.ErrProgressVersionUnavailable, 503, 0},
			{"storage error", false, errors.New("private database error"), 500, 0},
			{"unknown conflict outcome", false, readerHTTPUnknownOutcome{model.ErrProgressConflict}, 500, 0},
		} {
			t.Run(method+tc.name, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				reader := newReaderProgressHTTPStub()
				reader.result = &model.ReadProgressWriteResult{Revision: 9007199254740994, Applied: tc.applied}
				reader.writeErr = tc.err
				client := registerBookProgressRoutes(t, f, reader, "reader")
				path := "/api/v1/books/visible-a/read-progress"
				body := `{"page":3,"completed":false,"deviceId":"device","deviceName":"reader device","modified":"2001-02-03T04:05:06+01:00"` + readerConditionalFields + `}`
				if method == http.MethodPut {
					path = "/api/v1/books/visible-a/progression"
					body = `{` + readerReadiumFields + readerConditionalFields + `}`
				}
				w := f.request(t, method, path, "reader", body)
				require.Equal(t, tc.status, w.Code, w.Body.String())
				require.Equal(t, 1, reader.writes)
				require.Equal(t, "visible-a", reader.lastBookID)
				require.Equal(t, "reader", reader.lastUserID)
				require.Equal(t, "http-boundary", reader.lastContext.Value(contentAuthorizationRequestKey{}))
				require.Equal(t, int64(9007199254740993), *reader.lastUpdate.BaseRevision)
				require.Equal(t, "operation-1", reader.lastUpdate.OperationID)
				require.Equal(t, 3, reader.lastUpdate.Page)
				require.False(t, reader.lastUpdate.Completed)
				require.Equal(t, &model.R2Device{ID: "device", Name: "reader device"}, reader.lastUpdate.Device)
				modified, err := time.Parse(time.RFC3339, "2001-02-03T04:05:06+01:00")
				require.NoError(t, err)
				require.True(t, modified.Equal(*reader.lastUpdate.Modified))
				require.Empty(t, reader.Calls)
				require.Len(t, client.Send, tc.events)
				require.NotContains(t, w.Body.String(), "private database error")
				if method == http.MethodPut {
					require.Equal(t, "Chapter 3", reader.lastUpdate.Locator.Title)
					require.Equal(t, model.StringSlice{"one", "two"}, reader.lastUpdate.Locator.Locations.Fragments)
					require.Equal(t, &model.R2LocatorText{Before: "before", Highlight: "highlight", After: "after"}, reader.lastUpdate.Locator.Text)
				}
				if tc.status == http.StatusOK {
					require.JSONEq(t, fmt.Sprintf(`{"revision":"9007199254740994","applied":%t}`, tc.applied), w.Body.String())
				}
			})
		}
	}
}

func TestReaderProgressHTTP_InvalidConditionsDoNotWrite(t *testing.T) {
	for _, method := range []string{http.MethodPatch, http.MethodPut} {
		for _, tc := range []struct {
			name, fields string
			status       int
		}{
			{"revision only", `"baseRevision":"0"`, 400},
			{"operation only", `"operationId":"op"`, 400},
			{"owner only", `"readerUserId":"reader"`, 400},
			{"owner missing", `"baseRevision":"0","operationId":"op"`, 400},
			{"revision null", `"baseRevision":null,"operationId":"op","readerUserId":"reader"`, 400},
			{"revision number", `"baseRevision":0,"operationId":"op","readerUserId":"reader"`, 400},
			{"revision negative", `"baseRevision":"-1","operationId":"op","readerUserId":"reader"`, 400},
			{"revision overflow", `"baseRevision":"9223372036854775808","operationId":"op","readerUserId":"reader"`, 400},
			{"revision exponent", `"baseRevision":"1e3","operationId":"op","readerUserId":"reader"`, 400},
			{"revision whitespace", `"baseRevision":" 1","operationId":"op","readerUserId":"reader"`, 400},
			{"operation null", `"baseRevision":"0","operationId":null,"readerUserId":"reader"`, 400},
			{"operation empty", `"baseRevision":"0","operationId":"","readerUserId":"reader"`, 400},
			{"operation whitespace", `"baseRevision":"0","operationId":"bad op","readerUserId":"reader"`, 400},
			{"operation control", `"baseRevision":"0","operationId":"bad\n","readerUserId":"reader"`, 400},
			{"operation unicode", `"baseRevision":"0","operationId":"op\u00e9","readerUserId":"reader"`, 400},
			{"operation oversized", `"baseRevision":"0","operationId":"` + strings.Repeat("a", 129) + `","readerUserId":"reader"`, 400},
			{"owner null", `"baseRevision":"0","operationId":"op","readerUserId":null`, 400},
			{"owner empty", `"baseRevision":"0","operationId":"op","readerUserId":""`, 400},
			{"owner different", `"baseRevision":"0","operationId":"op","readerUserId":"other"`, 403},
		} {
			t.Run(method+tc.name, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				reader := newReaderProgressHTTPStub()
				client := registerBookProgressRoutes(t, f, reader, "reader")
				path := "/api/v1/books/visible-a/read-progress"
				if method == http.MethodPut {
					path = "/api/v1/books/visible-a/progression"
				}
				w := f.request(t, method, path, "reader", `{`+tc.fields+`}`)
				require.Equal(t, tc.status, w.Code, w.Body.String())
				require.Zero(t, reader.writes+reader.stateReads)
				require.Empty(t, reader.Calls)
				require.Empty(t, client.Send)
			})
		}
	}
}

func TestReaderProgressHTTP_LegacyReadium(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
	}{
		{"applied", nil, 204},
		{"equal or older read date", model.ErrProgressConflict, 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			reader := newReaderProgressHTTPStub()
			reader.result, reader.writeErr = &model.ReadProgressWriteResult{Applied: true}, tc.err
			client := registerBookProgressRoutes(t, f, reader, "reader")
			w := f.request(t, http.MethodPut, "/api/v1/books/visible-a/progression", "reader", `{`+readerReadiumFields+`}`)
			require.Equal(t, tc.code, w.Code, w.Body.String())
			require.Equal(t, 1, reader.writes)
			require.Nil(t, reader.lastUpdate.BaseRevision)
			require.Empty(t, reader.lastUpdate.OperationID)
			require.Equal(t, "device", reader.lastUpdate.Device.ID)
			require.NotNil(t, reader.lastUpdate.Modified)
			require.Equal(t, "Chapter 3", reader.lastUpdate.Locator.Title)
			if tc.err != nil {
				require.Empty(t, client.Send)
			} else {
				require.Empty(t, w.Body.String())
				require.Len(t, client.Send, 1)
			}
		})
	}
}

func TestReaderProgressHTTP_AuthorizationBeforeBodyOrService(t *testing.T) {
	for _, route := range []struct{ method, suffix string }{
		{http.MethodGet, "/read-progress/state"}, {http.MethodGet, "/progression"}, {http.MethodPut, "/progression"},
	} {
		for _, tc := range []struct {
			name string
			code int
		}{
			{"anonymous", 401}, {"hidden", 404}, {"missing", 404}, {"empty scope", 404},
			{"missing user service", 503}, {"missing visible repository", 503}, {"missing progress", 503},
		} {
			t.Run(route.method+route.suffix+tc.name, func(t *testing.T) {
				f := newContentAuthorizationFixture(t)
				reader := newReaderProgressHTTPStub()
				userID, bookID := "reader", "visible-a"
				var options []BookHandlerOption
				switch tc.name {
				case "anonymous":
					userID = ""
				case "hidden", "missing":
					bookID = tc.name
				case "empty scope":
					userID = "empty"
				case "missing user service":
					options = append(options, WithBookUserService(nil))
				case "missing visible repository":
					options = append(options, WithBookDtoRepo(nil))
				case "missing progress":
					options = append(options, WithProgressService(nil))
				}
				client := registerBookProgressRoutes(t, f, reader, userID, options...)
				body := &miscParityBodyProbe{reader: strings.NewReader("{")}
				req := httptest.NewRequest(route.method, "/api/v1/books/"+bookID+route.suffix, body)
				req.Header.Set("Content-Type", "application/json")
				w := f.serve(t, req, userID)
				require.Equal(t, tc.code, w.Code, w.Body.String())
				require.Zero(t, body.reads)
				require.Zero(t, reader.stateReads+reader.writes)
				require.Empty(t, reader.Calls)
				require.Empty(t, client.Send)
				require.Zero(t, f.books.rawReads)
			})
		}
	}
}

func TestReaderProgressHTTP_MissingCapability(t *testing.T) {
	for _, route := range []struct{ method, suffix, body string }{
		{http.MethodGet, "/read-progress/state", ""},
		{http.MethodPut, "/progression", `{` + readerReadiumFields + `}`},
		{http.MethodPatch, "/read-progress", `{"page":3` + readerConditionalFields + `}`},
	} {
		f := newContentAuthorizationFixture(t)
		legacy := new(MockReadProgressService)
		client := registerBookProgressRoutes(t, f, legacy, "reader")
		w := f.request(t, route.method, "/api/v1/books/visible-a"+route.suffix, "reader", route.body)
		require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
		require.Empty(t, legacy.Calls)
		require.Empty(t, client.Send)
	}
}

func TestReaderProgressHTTP_ConditionalRevisionBoundaries(t *testing.T) {
	for _, revision := range []string{"0", "9223372036854775807"} {
		t.Run(revision, func(t *testing.T) {
			f := newContentAuthorizationFixture(t)
			reader := newReaderProgressHTTPStub()
			reader.result = &model.ReadProgressWriteResult{Revision: 7, Applied: false}
			client := registerBookProgressRoutes(t, f, reader, "reader")
			body := fmt.Sprintf(`{"page":3,"baseRevision":%q,"operationId":%q,"readerUserId":"reader"}`, revision, strings.Repeat("x", 128))
			w := f.request(t, http.MethodPatch, "/api/v1/books/visible-a/read-progress", "reader", body)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Equal(t, revision, fmt.Sprintf("%d", *reader.lastUpdate.BaseRevision))
			require.Len(t, reader.lastUpdate.OperationID, 128)
			require.Empty(t, client.Send)
		})
	}
}

func TestReaderProgressHTTP_ReadiumRoundTrip(t *testing.T) {
	f := newContentAuthorizationFixture(t)
	reader := newReaderProgressHTTPStub()
	reader.result = &model.ReadProgressWriteResult{Revision: 3, Applied: true}
	client := registerBookProgressRoutes(t, f, reader, "reader")
	w := f.request(t, http.MethodPut, "/api/v1/books/visible-a/progression", "reader", `{`+readerReadiumFields+readerConditionalFields+`}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	update := reader.lastUpdate
	reader.On("GetProgress", reader.lastContext, "visible-a", "reader").Return(&model.ReadProgress{
		BookID: "visible-a", UserID: "reader", Locator: update.Locator,
		ReadDate: *update.Modified, UpdatedAt: update.Modified.AddDate(20, 0, 0),
		DeviceID: update.Device.ID, DeviceName: update.Device.Name,
	}, nil).Once()
	w = f.request(t, http.MethodGet, "/api/v1/books/visible-a/progression", "reader", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var want, got dto.R2ProgressionDTO
	require.NoError(t, json.Unmarshal([]byte(`{`+readerReadiumFields+`}`), &want))
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.True(t, want.Modified.Equal(got.Modified))
	require.Equal(t, want.Device, got.Device)
	require.Equal(t, want.Locator, got.Locator)
	require.Empty(t, got.BaseRevision)
	require.Empty(t, got.OperationID)
	require.Empty(t, got.ReaderUserID)
	require.Len(t, client.Send, 1)
	reader.AssertExpectations(t)
}
