package model

import "fmt"

// FilterByEntity mirrors upstream org.gotson.komga.domain.model.FilterByEntity.
type FilterByEntity string

const (
	FilterByLibrary    FilterByEntity = "LIBRARY"
	FilterByCollection FilterByEntity = "COLLECTION"
	FilterBySeries     FilterByEntity = "SERIES"
	FilterByReadList   FilterByEntity = "READLIST"
)

// FilterBy mirrors upstream FilterBy: a single entity filter with one or more IDs.
// Upstream resolves at most one filter per request with the priority
// library > collection > series > readlist; see ResolveReferentialFilter.
type FilterBy struct {
	Type FilterByEntity
	IDs  []string
}

// ResolveReferentialFilter applies the upstream V2 referential filter priority:
// the first non-empty ID set wins and the remaining params are ignored.
func ResolveReferentialFilter(libraryIDs, collectionIDs, seriesIDs, readListIDs []string) *FilterBy {
	switch {
	case len(libraryIDs) > 0:
		return &FilterBy{Type: FilterByLibrary, IDs: libraryIDs}
	case len(collectionIDs) > 0:
		return &FilterBy{Type: FilterByCollection, IDs: collectionIDs}
	case len(seriesIDs) > 0:
		return &FilterBy{Type: FilterBySeries, IDs: seriesIDs}
	case len(readListIDs) > 0:
		return &FilterBy{Type: FilterByReadList, IDs: readListIDs}
	}
	return nil
}

// FilterTags mirrors upstream FilterTags for GET /api/v2/tags.
type FilterTags string

const (
	FilterTagsBoth   FilterTags = "BOTH"
	FilterTagsSeries FilterTags = "SERIES"
	FilterTagsBook   FilterTags = "BOOK"
)

// ParseFilterTags parses the include query parameter; empty means BOTH, anything
// outside the upstream enum is rejected (Spring enum conversion fails with 400).
func ParseFilterTags(raw string) (FilterTags, error) {
	if raw == "" {
		return FilterTagsBoth, nil
	}
	switch FilterTags(raw) {
	case FilterTagsBoth, FilterTagsSeries, FilterTagsBook:
		return FilterTags(raw), nil
	}
	return "", fmt.Errorf("invalid include value %q: must be one of BOTH, SERIES, BOOK", raw)
}
