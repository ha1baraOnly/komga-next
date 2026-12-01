package model

import (
	"reflect"
	"testing"
)

func TestNewSearchCondition(t *testing.T) {
	got := NewSearchCondition(SearchConditionTitle, SearchOperatorContains, "batman")
	want := SearchCondition{
		Type:     SearchConditionTitle,
		Operator: SearchOperatorContains,
		Value:    "batman",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NewSearchCondition() = %#v, want %#v", got, want)
	}
}

func TestNewSearchConditionWithValues(t *testing.T) {
	got := NewSearchConditionWithValues(
		SearchConditionLibraryID,
		SearchOperatorIs,
		"lib-1",
		"lib-2",
	)

	if got.Type != SearchConditionLibraryID || got.Operator != SearchOperatorIs {
		t.Fatalf("Type/Operator = %q/%q, want %q/%q", got.Type, got.Operator, SearchConditionLibraryID, SearchOperatorIs)
	}
	if !reflect.DeepEqual(got.Values, []interface{}{"lib-1", "lib-2"}) {
		t.Fatalf("Values = %#v", got.Values)
	}
}

func TestAllOfAndAnyOf(t *testing.T) {
	cond1 := NewSearchCondition(SearchConditionTitle, SearchOperatorContains, "one")
	cond2 := NewSearchCondition(SearchConditionTag, SearchOperatorIs, "tag")

	all := AllOf(cond1, cond2)
	if len(all.AllOf) != 2 || len(all.AnyOf) != 0 {
		t.Fatalf("AllOf() = %#v, want AllOf len 2 and AnyOf len 0", all)
	}

	any := AnyOf(cond1, cond2)
	if len(any.AnyOf) != 2 || len(any.AllOf) != 0 {
		t.Fatalf("AnyOf() = %#v, want AnyOf len 2 and AllOf len 0", any)
	}
}

func TestSearchQueryIsEmpty(t *testing.T) {
	tests := []struct {
		name string
		in   SearchQuery
		want bool
	}{
		{name: "zero value", in: SearchQuery{}, want: true},
		{name: "allOf set", in: SearchQuery{AllOf: []SearchCondition{{Type: SearchConditionTitle}}}, want: false},
		{name: "anyOf set", in: SearchQuery{AnyOf: []SearchCondition{{Type: SearchConditionTag}}}, want: false},
		{name: "both set", in: SearchQuery{AllOf: []SearchCondition{{Type: SearchConditionTitle}}, AnyOf: []SearchCondition{{Type: SearchConditionTag}}}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.IsEmpty(); got != tt.want {
				t.Fatalf("IsEmpty() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSearchContextConstructors(t *testing.T) {
	ageRestriction := &AgeRestriction{Age: 18, Restriction: AllowExcludeAllowOnly}
	restrictions := ContentRestrictions{AgeRestriction: ageRestriction, LabelsAllow: []string{"safe"}}
	libraryIDs := []string{"lib-1", "lib-2"}

	ctx := NewSearchContext("user-1", restrictions, libraryIDs)
	if ctx.UserID != "user-1" {
		t.Fatalf("UserID = %q, want %q", ctx.UserID, "user-1")
	}
	if !reflect.DeepEqual(ctx.Restrictions, restrictions) {
		t.Fatalf("Restrictions = %#v, want %#v", ctx.Restrictions, restrictions)
	}
	if !reflect.DeepEqual(ctx.LibraryIDs, libraryIDs) {
		t.Fatalf("LibraryIDs = %#v, want %#v", ctx.LibraryIDs, libraryIDs)
	}

	empty := EmptySearchContext()
	if empty.UserID != "" {
		t.Fatalf("EmptySearchContext().UserID = %q, want empty", empty.UserID)
	}
	if empty.Restrictions.AgeRestriction != nil || len(empty.Restrictions.LabelsAllow) != 0 || len(empty.Restrictions.LabelsExclude) != 0 {
		t.Fatalf("EmptySearchContext().Restrictions = %#v, want zero-value ContentRestrictions", empty.Restrictions)
	}

	anonymous := AnonymousSearchContext()
	if anonymous.UserID != "UNUSED" {
		t.Fatalf("AnonymousSearchContext().UserID = %q, want %q", anonymous.UserID, "UNUSED")
	}
	if anonymous.Restrictions.AgeRestriction != nil || len(anonymous.Restrictions.LabelsAllow) != 0 || len(anonymous.Restrictions.LabelsExclude) != 0 {
		t.Fatalf("AnonymousSearchContext().Restrictions = %#v, want zero-value ContentRestrictions", anonymous.Restrictions)
	}
}

func TestNewPageable(t *testing.T) {
	sorts := []Sort{{Property: "name", Direction: "ASC"}, {Property: "createdAt", Direction: "DESC"}}
	got := NewPageable(2, 50, sorts...)

	if got.Page != 2 || got.Size != 50 {
		t.Fatalf("Page/Size = %d/%d, want 2/50", got.Page, got.Size)
	}
	if !reflect.DeepEqual(got.Sort, sorts) {
		t.Fatalf("Sort = %#v, want %#v", got.Sort, sorts)
	}
}

func TestPageableUnpaged(t *testing.T) {
	tests := []struct {
		name string
		in   Pageable
		want bool
	}{
		{name: "negative page and zero size", in: Pageable{Page: -1, Size: 0}, want: true},
		{name: "negative page and negative size", in: Pageable{Page: -5, Size: -10}, want: true},
		{name: "negative page only", in: Pageable{Page: -1, Size: 20}, want: false},
		{name: "zero size only", in: Pageable{Page: 0, Size: 0}, want: false},
		{name: "regular paging", in: Pageable{Page: 0, Size: 20}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.Unpaged(); got != tt.want {
				t.Fatalf("Unpaged() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewPage(t *testing.T) {
	tests := []struct {
		name          string
		content       []int
		totalElements int64
		pageable      Pageable
		want          Page[int]
	}{
		{
			name:          "first page with remaining pages",
			content:       []int{1, 2},
			totalElements: 25,
			pageable:      Pageable{Page: 0, Size: 10},
			want: Page[int]{
				Content:          []int{1, 2},
				TotalElements:    25,
				TotalPages:       3,
				Size:             10,
				Number:           0,
				NumberOfElements: 2,
				First:            true,
				Last:             false,
				Empty:            false,
			},
		},
		{
			name:          "last page",
			content:       []int{21, 22, 23, 24, 25},
			totalElements: 25,
			pageable:      Pageable{Page: 2, Size: 10},
			want: Page[int]{
				Content:          []int{21, 22, 23, 24, 25},
				TotalElements:    25,
				TotalPages:       3,
				Size:             10,
				Number:           2,
				NumberOfElements: 5,
				First:            false,
				Last:             true,
				Empty:            false,
			},
		},
		{
			name:          "empty result",
			content:       []int{},
			totalElements: 0,
			pageable:      Pageable{Page: 0, Size: 10},
			want: Page[int]{
				Content:          []int{},
				TotalElements:    0,
				TotalPages:       0,
				Size:             10,
				Number:           0,
				NumberOfElements: 0,
				First:            true,
				Last:             true,
				Empty:            true,
			},
		},
		{
			name:          "unpaged-like request size zero",
			content:       []int{1, 2, 3},
			totalElements: 3,
			pageable:      Pageable{Page: -1, Size: 0},
			want: Page[int]{
				Content:          []int{1, 2, 3},
				TotalElements:    3,
				TotalPages:       0,
				Size:             0,
				Number:           -1,
				NumberOfElements: 3,
				First:            false,
				Last:             true,
				Empty:            false,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewPage(tt.content, tt.totalElements, tt.pageable)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("NewPage() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
