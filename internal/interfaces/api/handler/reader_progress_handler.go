package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sse"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/dto"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// GetReadProgressState returns progress and its revision from one snapshot.
// @Summary Get versioned reading progress
// @Tags Books
// @Produce json
// @Param id path string true "Book ID"
// @Success 200 {object} dto.ReadProgressStateDTO
// @Failure 404 {object} middleware.ErrorResponse
// @Failure 500 {object} middleware.ErrorResponse
// @Failure 503 {object} middleware.ErrorResponse
// @Router /api/v1/books/{id}/read-progress/state [get]
func (h *BookHandler) GetReadProgressState(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if _, ok := requireVisibleBook(c, h.userService, h.bookDtoRepo); !ok {
		return
	}
	reader, ok := h.requireReaderProgressService(c)
	if !ok {
		return
	}
	state, err := reader.GetProgressState(c.Request.Context(), c.Param("id"), middleware.GetUserID(c))
	if err != nil {
		abortReaderProgressError(c, err)
		return
	}
	if state == nil {
		abortReaderProgressError(c, fmt.Errorf("missing progress snapshot"))
		return
	}
	c.JSON(http.StatusOK, dto.ReadProgressStateDTO{
		Revision: strconv.FormatInt(state.Revision, 10), Deleted: state.Deleted,
		Progress: dto.ToReadProgressDTO(state.Progress), Progression: dto.ToR2ProgressionDTO(state.Progress),
	})
}

func (h *BookHandler) requireReaderProgressService(c *gin.Context) (service.ReaderProgressService, bool) {
	reader, ok := h.progressService.(service.ReaderProgressService)
	if !ok {
		abortReaderProgressError(c, model.ErrProgressVersionUnavailable)
	}
	return reader, ok
}

func parseReaderProgressCondition(c *gin.Context, condition dto.ReaderProgressConditionDTO) (*int64, string, bool) {
	if len(condition.BaseRevision) == 0 && len(condition.OperationID) == 0 && len(condition.ReaderUserID) == 0 {
		return nil, "", true
	}
	revision, validRevision := readerConditionString(condition.BaseRevision)
	operationID, validOperation := readerConditionString(condition.OperationID)
	readerUserID, validOwner := readerConditionString(condition.ReaderUserID)
	if !validRevision || !validOperation || !validOwner || !isDecimalRevision(revision) || !isReaderOperationID(operationID) || readerUserID == "" {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid reader progress condition")
		return nil, "", false
	}
	base, err := strconv.ParseInt(revision, 10, 64)
	if err != nil {
		middleware.AbortWithError(c, http.StatusBadRequest, "Invalid reader progress revision")
		return nil, "", false
	}
	if readerUserID != middleware.GetUserID(c) {
		middleware.AbortWithError(c, http.StatusForbidden, "Reader user does not match authenticated user")
		return nil, "", false
	}
	return &base, operationID, true
}

func readerConditionString(raw json.RawMessage) (string, bool) {
	var value *string
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil || value == nil {
		return "", false
	}
	return *value, true
}

func isDecimalRevision(value string) bool {
	if value == "" {
		return false
	}
	for i := range value {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func isReaderOperationID(value string) bool {
	if len(value) == 0 || len(value) > 128 {
		return false
	}
	for i := range value {
		if value[i] <= ' ' || value[i] >= 127 {
			return false
		}
	}
	return true
}

func comicProgressDevice(id, name *string) *model.R2Device {
	if id == nil && name == nil {
		return nil
	}
	device := &model.R2Device{}
	if id != nil {
		device.ID = *id
	}
	if name != nil {
		device.Name = *name
	}
	return device
}

func abortReaderProgressError(c *gin.Context, err error) {
	_ = c.Error(err)
	var outcome interface{ TransactionOutcomeUnknown() bool }
	switch {
	case errors.As(err, &outcome) && outcome.TransactionOutcomeUnknown():
		middleware.AbortWithError(c, http.StatusInternalServerError, "Unable to update reading progress")
	case errors.Is(err, model.ErrProgressConflict):
		middleware.AbortWithError(c, http.StatusConflict, "Reading progress conflict")
	case errors.Is(err, model.ErrProgressVersionUnavailable):
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "Versioned progress service not available")
	default:
		middleware.AbortWithError(c, http.StatusInternalServerError, "Unable to update reading progress")
	}
}

func (h *BookHandler) completeReaderProgressWrite(c *gin.Context, bookID, userID string, result *model.ReadProgressWriteResult, conditional bool) {
	if result == nil {
		abortReaderProgressError(c, fmt.Errorf("missing progress write result"))
		return
	}
	if result.Applied {
		h.broadcastProgressChanged(bookID, userID)
	}
	if conditional {
		c.JSON(http.StatusOK, dto.ReaderProgressWriteDTO{Revision: strconv.FormatInt(result.Revision, 10), Applied: result.Applied})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *BookHandler) broadcastProgressChanged(bookID, userID string) {
	if publisher, ok := h.progressService.(interface{ PublishesProgressEvents() bool }); ok && publisher.PublishesProgressEvents() {
		return
	}
	if h.sseBroker != nil {
		event := sse.NewEvent(sse.EventTypeReadProgressChanged, map[string]string{"bookId": bookID, "userId": userID})
		h.sseBroker.BroadcastToUser(userID, event)
	}
}
