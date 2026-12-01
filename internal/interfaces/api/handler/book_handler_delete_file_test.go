package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestBookHandler_DeleteFile_RequestsDurableFileDeletion(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookSvc := new(MockBookService)
	h := NewBookHandler(bookSvc)

	bookSvc.On("RequestFileDeletion", mock.Anything, "book-1").Return(nil).Once()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequestWithContext(context.Background(), http.MethodDelete, "/api/v1/books/book-1/file", nil)
	c.Params = gin.Params{{Key: "id", Value: "book-1"}}

	h.DeleteFile(c)

	require.Equal(t, http.StatusAccepted, c.Writer.Status())
	bookSvc.AssertExpectations(t)
}

func TestBookHandler_DeleteFile_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookSvc := new(MockBookService)
	h := NewBookHandler(bookSvc)

	bookSvc.On("RequestFileDeletion", mock.Anything, "missing").Return(model.ErrBookNotFound).Once()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequestWithContext(context.Background(), http.MethodDelete, "/api/v1/books/missing/file", nil)
	c.Params = gin.Params{{Key: "id", Value: "missing"}}

	h.DeleteFile(c)

	assert.Equal(t, http.StatusNotFound, w.Code)
	bookSvc.AssertExpectations(t)
}

func TestBookHandler_DeleteFile_RequestFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)

	bookSvc := new(MockBookService)
	h := NewBookHandler(bookSvc)

	bookSvc.On("RequestFileDeletion", mock.Anything, "book-1").Return(errors.New("db down")).Once()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequestWithContext(context.Background(), http.MethodDelete, "/api/v1/books/book-1/file", nil)
	c.Params = gin.Params{{Key: "id", Value: "book-1"}}

	h.DeleteFile(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	bookSvc.AssertExpectations(t)
}
