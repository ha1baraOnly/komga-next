package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/service"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

func requireSearchContext(c *gin.Context, userService service.UserService, requestedLibraryIDs []string) (model.SearchContext, bool) {
	userID := c.GetString("user_id")
	if userID == "" {
		middleware.AbortWithError(c, http.StatusUnauthorized, "Unauthorized")
		return model.SearchContext{}, false
	}
	if userService == nil {
		middleware.AbortWithError(c, http.StatusServiceUnavailable, "User service unavailable")
		return model.SearchContext{}, false
	}

	searchCtx, err := buildSearchContextForUser(c.Request.Context(), userService, userID, requestedLibraryIDs)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			middleware.AbortWithError(c, http.StatusUnauthorized, "Unauthorized")
		} else {
			_ = c.Error(err)
			middleware.AbortWithError(c, http.StatusInternalServerError, "Failed to load user authorization")
		}
		return model.SearchContext{}, false
	}
	return searchCtx, true
}

func buildSearchContextForUser(
	ctx context.Context,
	userService service.UserService,
	userID string,
	requestedLibraryIDs []string,
) (model.SearchContext, error) {
	normalizedLibraryIDs := normalizeRequestedLibraryIDs(requestedLibraryIDs)
	searchCtx := model.SearchContext{
		UserID:     userID,
		LibraryIDs: normalizedLibraryIDs,
	}

	if userID == "" || userService == nil {
		return searchCtx, nil
	}

	user, err := userService.FindByID(ctx, userID)
	if err != nil {
		return model.SearchContext{}, fmt.Errorf("load user for search context: %w", err)
	}
	if user == nil {
		return model.SearchContext{}, model.ErrUserNotFound
	}

	searchCtx.Restrictions = user.GetContentRestrictions()
	searchCtx.LibraryIDs = user.GetAuthorizedLibraryIDs(normalizedLibraryIDs)
	return searchCtx, nil
}

func normalizeRequestedLibraryIDs(raw []string) []string {
	if raw == nil {
		return nil
	}

	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			id := strings.TrimSpace(part)
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}

	if len(out) == 0 {
		return []string{}
	}
	return out
}
