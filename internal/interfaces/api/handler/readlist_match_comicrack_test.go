package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
)

func TestReadListHandler_MatchComicRackMultipart(t *testing.T) {
	gin.SetMode(gin.TestMode)

	readListService := &stubReadListServiceForComicRackMatch{
		matchRequestFn: func(ctx context.Context, request *model.ComicRackReadListRequest) (*model.ReadListRequestMatch, error) {
			if request.Name != "Events" {
				t.Fatalf("unexpected read list name: %s", request.Name)
			}
			if len(request.Books) != 1 || len(request.Books[0].Series) != 2 || request.Books[0].Series[0] != "Alpha (2)" || request.Books[0].Series[1] != "Alpha" {
				t.Fatalf("unexpected parsed request: %+v", request)
			}

			return &model.ReadListRequestMatch{
				ReadListMatch: model.ReadListMatch{Name: "Events"},
				Requests: []model.ReadListRequestBookMatches{{
					Request: model.ReadListRequestBook{
						Series: []string{"Alpha (2)", "Alpha"},
						Number: "001",
					},
					Matches: []model.ReadListRequestBookMatch{{
						Series: model.ReadListRequestBookMatchSeries{ID: "series-1", Title: "Alpha (2)"},
						Books: []model.ReadListRequestBookMatchBook{{
							ID:     "book-1",
							Number: "001",
							Title:  "Issue One",
						}},
					}},
				}},
			}, nil
		},
	}

	handler := NewReadListHandler(readListService)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "events.cbl")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write([]byte(`<ReadingList Name="Events"><Books><Book Series="Alpha" Number="001" Volume="2"/></Books></ReadingList>`)); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/readlists/match/comicrack", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	handler.MatchComicRack(c)

	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status %d body=%s", w.Code, w.Body.String())
	}

	var response model.ReadListRequestMatch
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.ReadListMatch.Name != "Events" || len(response.Requests) != 1 {
		t.Fatalf("unexpected response: %+v", response)
	}
}

type stubReadListServiceForComicRackMatch struct {
	matchRequestFn func(context.Context, *model.ComicRackReadListRequest) (*model.ReadListRequestMatch, error)
}

func (s *stubReadListServiceForComicRackMatch) Create(ctx context.Context, name, summary string, bookIDs []string) (*model.ReadList, error) {
	return nil, nil
}

func (s *stubReadListServiceForComicRackMatch) Update(ctx context.Context, readList *model.ReadList) error {
	return nil
}

func (s *stubReadListServiceForComicRackMatch) Delete(ctx context.Context, id string) error {
	return nil
}

func (s *stubReadListServiceForComicRackMatch) FindByID(ctx context.Context, id string) (*model.ReadList, error) {
	return nil, nil
}

func (s *stubReadListServiceForComicRackMatch) FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	return nil, 0, nil
}

func (s *stubReadListServiceForComicRackMatch) Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	return nil, 0, nil
}

func (s *stubReadListServiceForComicRackMatch) AddBook(ctx context.Context, readListID, bookID string) error {
	return nil
}

func (s *stubReadListServiceForComicRackMatch) AddBookToReadList(ctx context.Context, readListName string, book *model.Book, numberInList *int) error {
	return nil
}

func (s *stubReadListServiceForComicRackMatch) RemoveBook(ctx context.Context, readListID, bookID string) error {
	return nil
}

func (s *stubReadListServiceForComicRackMatch) GetBooks(ctx context.Context, readListID string, page, size int) ([]*model.Book, int64, error) {
	return nil, 0, nil
}

func (s *stubReadListServiceForComicRackMatch) MatchComicRack(ctx context.Context, requests []service.ReadListMatchRequest) ([]service.ReadListMatchResult, error) {
	return nil, nil
}

func (s *stubReadListServiceForComicRackMatch) MatchComicRackRequest(ctx context.Context, request *model.ComicRackReadListRequest) (*model.ReadListRequestMatch, error) {
	if s.matchRequestFn == nil {
		return &model.ReadListRequestMatch{}, nil
	}
	return s.matchRequestFn(ctx, request)
}
