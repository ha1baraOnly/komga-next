package service

import (
	"context"
	"fmt"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// ReferentialScope narrows referential queries to a containing entity.
// Fields are mutually exclusive in practice; when several are set the most
// specific one wins (series/readlist before collection). Scopes that are
// meaningless for a given value kind fall back to the unscoped query, which
// returns a wider but still correct value set.
type ReferentialScope struct {
	CollectionID string
	SeriesID     string
	ReadListID   string
}

type ReferentialService struct {
	referentialRepo repository.ScopedReferentialRepository
}

func NewReferentialService(referentialRepo repository.ReferentialRepository) *ReferentialService {
	scopedRepo, _ := referentialRepo.(repository.ScopedReferentialRepository)
	return &ReferentialService{referentialRepo: scopedRepo}
}

func (s *ReferentialService) unavailable() bool {
	return s.referentialRepo == nil
}

func (s *ReferentialService) GetAllAgeRatings(ctx context.Context, searchCtx model.SearchContext, scope ReferentialScope) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	var ratings []*int
	var err error
	if scope.CollectionID != "" {
		ratings, err = s.referentialRepo.FindAllAgeRatingsByCollectionWithContext(ctx, scope.CollectionID, searchCtx)
	} else {
		ratings, err = s.referentialRepo.FindAllAgeRatingsWithContext(ctx, searchCtx)
	}
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(ratings))
	for _, r := range ratings {
		if r != nil {
			result = append(result, fmt.Sprintf("%d", *r))
		}
	}
	return result, nil
}

func (s *ReferentialService) GetAllGenres(ctx context.Context, searchCtx model.SearchContext, scope ReferentialScope) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	if scope.CollectionID != "" {
		return s.referentialRepo.FindAllGenresByCollectionWithContext(ctx, scope.CollectionID, searchCtx)
	}
	return s.referentialRepo.FindAllGenresWithContext(ctx, searchCtx)
}

func (s *ReferentialService) GetAllTags(ctx context.Context, searchCtx model.SearchContext, scope ReferentialScope) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	if scope.CollectionID != "" {
		return s.referentialRepo.FindAllSeriesAndBookTagsByCollectionWithContext(ctx, scope.CollectionID, searchCtx)
	}
	return s.referentialRepo.FindAllSeriesAndBookTagsWithContext(ctx, searchCtx)
}

func (s *ReferentialService) GetAllBookTags(ctx context.Context, searchCtx model.SearchContext, scope ReferentialScope) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	switch {
	case scope.SeriesID != "":
		return s.referentialRepo.FindAllBookTagsBySeriesWithContext(ctx, scope.SeriesID, searchCtx)
	case scope.ReadListID != "":
		return s.referentialRepo.FindAllBookTagsByReadListWithContext(ctx, scope.ReadListID, searchCtx)
	case scope.CollectionID != "":
		return s.referentialRepo.FindAllBookTagsByCollectionWithContext(ctx, scope.CollectionID, searchCtx)
	}
	return s.referentialRepo.FindAllBookTagsWithContext(ctx, searchCtx)
}

func (s *ReferentialService) GetAllSeriesTags(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindAllSeriesTagsWithContext(ctx, searchCtx)
}

func (s *ReferentialService) GetAllLanguages(ctx context.Context, searchCtx model.SearchContext, scope ReferentialScope) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	if scope.CollectionID != "" {
		return s.referentialRepo.FindAllLanguagesByCollectionWithContext(ctx, scope.CollectionID, searchCtx)
	}
	return s.referentialRepo.FindAllLanguagesWithContext(ctx, searchCtx)
}

func (s *ReferentialService) GetAllPublishers(ctx context.Context, searchCtx model.SearchContext, scope ReferentialScope) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	if scope.CollectionID != "" {
		return s.referentialRepo.FindAllPublishersByCollectionWithContext(ctx, scope.CollectionID, searchCtx)
	}
	return s.referentialRepo.FindAllPublishersWithContext(ctx, searchCtx)
}

func (s *ReferentialService) GetAllSharingLabels(ctx context.Context, searchCtx model.SearchContext, scope ReferentialScope) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	if scope.CollectionID != "" {
		return s.referentialRepo.FindAllSharingLabelsByCollectionWithContext(ctx, scope.CollectionID, searchCtx)
	}
	return s.referentialRepo.FindAllSharingLabelsWithContext(ctx, searchCtx)
}

func (s *ReferentialService) GetAuthorNames(ctx context.Context, searchCtx model.SearchContext, search string) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindAllAuthorNamesWithContext(ctx, search, searchCtx)
}

func (s *ReferentialService) GetAuthorRoles(ctx context.Context, searchCtx model.SearchContext) ([]string, error) {
	if s.unavailable() {
		return nil, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindAllAuthorRolesWithContext(ctx, searchCtx)
}

func (s *ReferentialService) GetAuthors(ctx context.Context, searchCtx model.SearchContext, search, role string, scope ReferentialScope, page, size int) ([]model.Author, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	switch {
	case scope.SeriesID != "":
		return s.referentialRepo.FindAllAuthorsBySeriesWithContext(ctx, search, role, scope.SeriesID, searchCtx, page, size)
	case scope.ReadListID != "":
		return s.referentialRepo.FindAllAuthorsByReadListWithContext(ctx, search, role, scope.ReadListID, searchCtx, page, size)
	case scope.CollectionID != "":
		return s.referentialRepo.FindAllAuthorsByCollectionWithContext(ctx, search, role, scope.CollectionID, searchCtx, page, size)
	}
	return s.referentialRepo.FindAllAuthorsWithContext(ctx, search, role, searchCtx, page, size)
}

// ---------------------------------------------------------------------------
// V2 paged queries (upstream FilterBy semantics)
// ---------------------------------------------------------------------------

func (s *ReferentialService) GetAuthorsV2(ctx context.Context, searchCtx model.SearchContext, search, role string, filterBy *model.FilterBy, page, size int) ([]model.Author, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindAuthorsPagedWithContext(ctx, search, role, filterBy, searchCtx, page, size)
}

func (s *ReferentialService) GetAuthorRolesV2(ctx context.Context, searchCtx model.SearchContext, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindAuthorRolesPagedWithContext(ctx, filterBy, searchCtx, page, size)
}

func (s *ReferentialService) GetAuthorNamesV2(ctx context.Context, searchCtx model.SearchContext, search, role string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindAuthorNamesPagedWithContext(ctx, search, role, filterBy, searchCtx, page, size)
}

func (s *ReferentialService) GetGenresV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindGenresPagedWithContext(ctx, search, filterBy, searchCtx, page, size)
}

func (s *ReferentialService) GetSharingLabelsV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindSharingLabelsPagedWithContext(ctx, search, filterBy, searchCtx, page, size)
}

func (s *ReferentialService) GetLanguagesV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindLanguagesPagedWithContext(ctx, search, filterBy, searchCtx, page, size)
}

func (s *ReferentialService) GetPublishersV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindPublishersPagedWithContext(ctx, search, filterBy, searchCtx, page, size)
}

func (s *ReferentialService) GetTagsV2(ctx context.Context, searchCtx model.SearchContext, search string, filterBy *model.FilterBy, include model.FilterTags, page, size int) ([]string, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindTagsPagedWithContext(ctx, search, filterBy, include, searchCtx, page, size)
}

func (s *ReferentialService) GetSeriesReleaseYearsV2(ctx context.Context, searchCtx model.SearchContext, filterBy *model.FilterBy, page, size int) ([]string, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindSeriesReleaseYearsPagedWithContext(ctx, filterBy, searchCtx, page, size)
}

func (s *ReferentialService) GetAgeRatingsV2(ctx context.Context, searchCtx model.SearchContext, filterBy *model.FilterBy, page, size int) ([]int, int64, error) {
	if s.unavailable() {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	return s.referentialRepo.FindAgeRatingsPagedWithContext(ctx, filterBy, searchCtx, page, size)
}
