package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestBookCondWrapper_ToSearchQuery_CoversConditionFamilies(t *testing.T) {
	dt := time.Date(2026, 2, 14, 0, 0, 0, 0, time.UTC)
	authorName := "John"
	authorRole := "writer"
	selected := true

	wrapper := &BookCondWrapper{
		Condition: &model.BookAllOf{Conditions: []model.BookCond{
			&model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-1"}},
			&model.SeriesIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIsNot, Value: "series-1"}},
			&model.ReadListIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "list-1"}},
			&model.TitleCondition{Operator: model.StringOp{Operator: model.OpContains, Value: "manga"}},
			&model.TagCondition{Operator: model.EqualityNullableOp[string]{Operator: model.OpIsNull}},
			&model.AuthorCondition{Operator: model.EqualityOp[model.AuthorMatch]{Operator: model.OpIs, Value: model.AuthorMatch{Name: &authorName, Role: &authorRole}}},
			&model.ReleaseDateCondition{Operator: model.DateOp{Operator: model.OpBefore, DateTime: &dt}},
			&model.OneShotCondition{Operator: model.BooleanOp{Operator: model.OpIsTrue}},
			&model.DeletedCondition{Operator: model.BooleanOp{Operator: model.OpIsFalse}},
			&model.ReadStatusCondition{Operator: model.EqualityOp[model.ReadStatus]{Operator: model.OpIs, Value: model.ReadStatusRead}},
			&model.MediaStatusCondition{Operator: model.EqualityOp[model.MediaStatus]{Operator: model.OpIsNot, Value: model.MediaStatusReady}},
			&model.MediaProfileCondition{Operator: model.EqualityOp[model.MediaProfile]{Operator: model.OpIs, Value: model.MediaProfilePDF}},
			&model.PosterCondition{Operator: model.EqualityOp[model.PosterMatch]{Operator: model.OpIs, Value: model.PosterMatch{Selected: &selected}}},
			&model.NumberSortCondition{Operator: model.NumericOp[float32]{Operator: model.OpGreaterThan, Value: 5.5}},
			&model.BookAnyOf{Conditions: []model.BookCond{
				&model.LibraryIdCondition{Operator: model.EqualityOp[string]{Operator: model.OpIs, Value: "lib-2"}},
				&model.TitleCondition{Operator: model.StringOp{Operator: model.OpDoesNotContain, Value: "novel"}},
			}},
		}},
	}

	query := wrapper.ToSearchQuery()
	if query == nil {
		t.Fatal("ToSearchQuery returned nil")
	}
	if len(query.AllOf) < 10 {
		t.Fatalf("expected many allOf conditions, got %d", len(query.AllOf))
	}
	if len(query.AnyOf) != 2 {
		t.Fatalf("expected 2 anyOf conditions, got %d", len(query.AnyOf))
	}

	found := map[model.SearchConditionType]bool{}
	for _, c := range query.AllOf {
		found[c.Type] = true
	}
	if !found[model.SearchConditionLibraryID] || !found[model.SearchConditionSeriesID] || !found[model.SearchConditionReadListID] {
		t.Fatalf("missing id-related conditions: %+v", query.AllOf)
	}
	if !found[model.SearchConditionReadStatus] || !found[model.SearchConditionMediaStatus] || !found[model.SearchConditionMediaProfile] {
		t.Fatalf("missing state conditions: %+v", query.AllOf)
	}
	if !found[model.SearchConditionPoster] || !found[model.SearchConditionNumberSort] {
		t.Fatalf("missing special conditions: %+v", query.AllOf)
	}

	for _, c := range query.AllOf {
		if c.Type == model.SearchConditionDeleted {
			if c.Operator != model.SearchOperatorIs {
				t.Fatalf("deleted operator should be IS, got %s", c.Operator)
			}
			value, ok := c.Value.(bool)
			if !ok || value {
				t.Fatalf("deleted isFalse should map to bool false, got %#v", c.Value)
			}
		}
	}

	if (*BookCondWrapper)(nil).ToSearchQuery() != nil {
		t.Fatal("nil wrapper should return nil search query")
	}
	if (&BookCondWrapper{}).ToSearchQuery() != nil {
		t.Fatal("wrapper with nil condition should return nil search query")
	}
}

func TestBookSearchHelperFunctions(t *testing.T) {
	t.Run("map operator covers known and fallback", func(t *testing.T) {
		cases := []struct {
			in   string
			want model.SearchOperator
		}{
			{model.OpIs, model.SearchOperatorIs},
			{model.OpIsNot, model.SearchOperatorIsNot},
			{model.OpIsNull, model.SearchOperatorIsNull},
			{model.OpIsNotNull, model.SearchOperatorIsNotNull},
			{model.OpContains, model.SearchOperatorContains},
			{model.OpDoesNotContain, model.SearchOperatorNotContains},
			{model.OpBefore, model.SearchOperatorBefore},
			{model.OpAfter, model.SearchOperatorAfter},
			{model.OpGreaterThan, model.SearchOperatorGreaterThan},
			{model.OpLessThan, model.SearchOperatorLessThan},
			{"unexpected", model.SearchOperatorIs},
		}
		for _, c := range cases {
			if got := mapOperator(c.in); got != c.want {
				t.Fatalf("mapOperator(%s)=%s want=%s", c.in, got, c.want)
			}
		}
	})

	t.Run("primitive conversion helpers keep semantic values", func(t *testing.T) {
		eq := convertEqualityToSearchCondition(model.SearchConditionLibraryID, model.EqualityOp[string]{Operator: model.OpIs, Value: "lib"})
		if eq.Type != model.SearchConditionLibraryID || eq.Operator != model.SearchOperatorIs || eq.Value != "lib" {
			t.Fatalf("convertEquality mismatch: %+v", eq)
		}

		v := "tag"
		eqNullable := convertEqualityNullableToSearchCondition(model.SearchConditionTag, model.EqualityNullableOp[string]{Operator: model.OpIs, Value: &v})
		if eqNullable.Value != "tag" {
			t.Fatalf("nullable equality value mismatch: %+v", eqNullable)
		}
		eqNullableNil := convertEqualityNullableToSearchCondition(model.SearchConditionTag, model.EqualityNullableOp[string]{Operator: model.OpIsNull})
		if eqNullableNil.Value != nil {
			t.Fatalf("isNull should keep nil value: %+v", eqNullableNil)
		}

		str := convertStringToSearchCondition(model.SearchConditionTitle, model.StringOp{Operator: model.OpContains, Value: "abc"})
		if str.Operator != model.SearchOperatorContains || str.Value != "abc" {
			t.Fatalf("string conversion mismatch: %+v", str)
		}

		now := time.Date(2026, 2, 14, 1, 2, 3, 0, time.UTC)
		date := convertDateToSearchCondition(model.SearchConditionReleaseDate, model.DateOp{Operator: model.OpBefore, DateTime: &now})
		if date.Operator != model.SearchOperatorBefore || date.Value != now {
			t.Fatalf("date conversion mismatch: %+v", date)
		}
		dateNoValue := convertDateToSearchCondition(model.SearchConditionReleaseDate, model.DateOp{Operator: model.OpIsNull})
		if dateNoValue.Value != nil {
			t.Fatalf("date null-check should not set value: %+v", dateNoValue)
		}

		bTrue := convertBooleanToSearchCondition(model.SearchConditionDeleted, model.BooleanOp{Operator: model.OpIsTrue})
		if bTrue.Value != true || bTrue.Operator != model.SearchOperatorIs {
			t.Fatalf("boolean true conversion mismatch: %+v", bTrue)
		}
		bFalse := convertBooleanToSearchCondition(model.SearchConditionDeleted, model.BooleanOp{Operator: model.OpIsFalse})
		if bFalse.Value != false || bFalse.Operator != model.SearchOperatorIs {
			t.Fatalf("boolean false conversion mismatch: %+v", bFalse)
		}
	})

	t.Run("append condition respects allOf and anyOf", func(t *testing.T) {
		q := &model.SearchQuery{}
		appendCondition(q, model.SearchCondition{Type: model.SearchConditionLibraryID}, true)
		appendCondition(q, model.SearchCondition{Type: model.SearchConditionTitle}, false)
		if len(q.AllOf) != 1 || len(q.AnyOf) != 1 {
			t.Fatalf("appendCondition mismatch: %+v", q)
		}

		convertBookCondToQuery(nil, q, true)
		if len(q.AllOf) != 1 || len(q.AnyOf) != 1 {
			t.Fatalf("nil cond should not mutate query: %+v", q)
		}
	})
}

func TestBookCondWrapper_ErrorCasesAndDateTimeValue(t *testing.T) {
	t.Run("invalid container and typed payloads return errors", func(t *testing.T) {
		var wrapper BookCondWrapper
		if err := json.Unmarshal([]byte(`{"allOf": {"libraryId": {"operator":"is","value":"x"}}}`), &wrapper); err == nil {
			t.Fatal("expected allOf object payload to fail, got nil error")
		}
		if err := json.Unmarshal([]byte(`{"libraryId": 123}`), &wrapper); err == nil {
			t.Fatal("expected invalid libraryId payload to fail")
		}
	})

	t.Run("datetime value supports several formats", func(t *testing.T) {
		formats := []string{
			`"2026-02-14T00:00:00Z"`,
			`"2026-02-14T00:00:00"`,
			`"2026-02-14"`,
		}
		for _, raw := range formats {
			var dt DateTimeValue
			if err := dt.UnmarshalJSON([]byte(raw)); err != nil {
				t.Fatalf("format %s should parse, err=%v", raw, err)
			}
		}

		var dt DateTimeValue
		if err := dt.UnmarshalJSON([]byte(`"not-a-date"`)); err == nil {
			t.Fatal("invalid date text should fail")
		}
		if err := dt.UnmarshalJSON([]byte(`123`)); err == nil {
			t.Fatal("non-string datetime payload should fail")
		}
	})
}
