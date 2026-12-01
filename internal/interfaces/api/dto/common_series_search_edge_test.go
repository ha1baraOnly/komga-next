package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestCommonDTOEdgeCases(t *testing.T) {
	t.Run("utc and float unmarshal validation", func(t *testing.T) {
		var utc UTCTime
		if err := utc.UnmarshalJSON([]byte(`"null"`)); err != nil {
			t.Fatalf("quoted null should be accepted, err=%v", err)
		}
		if err := utc.UnmarshalJSON([]byte(`"bad-time"`)); err == nil {
			t.Fatal("invalid RFC3339 should return error")
		}

		var f FloatNumber
		if err := f.UnmarshalJSON([]byte(`"not-float"`)); err == nil {
			t.Fatal("invalid float payload should return error")
		}
	})

	t.Run("page and size boundaries", func(t *testing.T) {
		pr := PageRequest{Page: 2, Size: 200}
		if pr.GetPage() != 2 {
			t.Fatalf("GetPage positive branch failed, got=%d", pr.GetPage())
		}
		if pr.GetSize() != 100 {
			t.Fatalf("GetSize max clamp failed, got=%d", pr.GetSize())
		}

		resp := NewPageResponse([]int{}, 0, -1, 10)
		if resp.Number != 0 || !resp.First {
			t.Fatalf("negative page should clamp to 0, resp=%+v", resp)
		}
	})

	t.Run("byte count and date parsing edge paths", func(t *testing.T) {
		if got := ByteCountSI(2_500_000); got != "2.5 MB" {
			t.Fatalf("ByteCountSI should use MB suffix, got=%s", got)
		}

		invalid := "2026-02-31"
		if parsed := parseDate(&invalid); parsed != nil {
			t.Fatalf("invalid date should return nil, got=%v", parsed)
		}
	})
}

func TestSeriesSearchEdgeCases(t *testing.T) {
	t.Run("series condition parser handles oneShot alias and parse failures", func(t *testing.T) {
		var wrapper SeriesCondWrapper
		if err := json.Unmarshal([]byte(`{"oneShot":{"operator":"isTrue"}}`), &wrapper); err != nil {
			t.Fatalf("oneShot alias should parse, err=%v", err)
		}
		if _, ok := wrapper.Condition.(*model.OneShotCondition); !ok {
			t.Fatalf("expected oneShot alias to map to *OneShotCondition, got %T", wrapper.Condition)
		}

		if err := wrapper.UnmarshalJSON([]byte(`invalid-json`)); err == nil {
			t.Fatal("invalid JSON should return parse error")
		}
		if err := json.Unmarshal([]byte(`{"allOf":{"libraryId":{"operator":"is","value":"lib"}}}`), &wrapper); err == nil {
			t.Fatal("allOf object payload should fail because array is required")
		}
		if err := json.Unmarshal([]byte(`{"ageRating":{"operator":"greaterThan","value":"bad"}}`), &wrapper); err == nil {
			t.Fatal("typed payload with invalid value type should fail")
		}
	})

	t.Run("series condition parser reports unknown type", func(t *testing.T) {
		var wrapper SeriesCondWrapper
		if err := json.Unmarshal([]byte(`{"unknown":{"operator":"is","value":"x"}}`), &wrapper); err == nil {
			t.Fatal("unknown condition type should fail")
		}
	})

	t.Run("series request unmarshals oneShot alias in request payload", func(t *testing.T) {
		var req SeriesSearchRequest
		payload := `{"page":0,"size":20,"condition":{"oneShot":{"operator":"isTrue"}}}`
		if err := json.Unmarshal([]byte(payload), &req); err != nil {
			t.Fatalf("request with oneShot alias should unmarshal, err=%v", err)
		}
		if req.Condition == nil {
			t.Fatal("condition should not be nil")
		}
		if _, ok := req.Condition.Condition.(*model.OneShotCondition); !ok {
			t.Fatalf("request condition type mismatch: %T", req.Condition.Condition)
		}
	})

	t.Run("releaseDate duration payload remains supported", func(t *testing.T) {
		var wrapper SeriesCondWrapper
		if err := json.Unmarshal([]byte(`{"releaseDate":{"operator":"isNotInTheLast","duration":"P7D"}}`), &wrapper); err != nil {
			t.Fatalf("duration-based releaseDate should parse, err=%v", err)
		}
		cond, ok := wrapper.Condition.(*model.ReleaseDateCondition)
		if !ok {
			t.Fatalf("expected release date condition, got %T", wrapper.Condition)
		}
		if cond.Operator.Duration == nil || *cond.Operator.Duration != "P7D" {
			t.Fatalf("duration mismatch: %+v", cond.Operator)
		}
	})
}

func TestReferenceUTCTimeCompatibility(t *testing.T) {
	now := time.Date(2026, 2, 14, 15, 0, 0, 0, time.UTC)
	b, err := UTCTime(now).MarshalJSON()
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	if string(b) != `"2026-02-14T15:00:00Z"` {
		t.Fatalf("utc format mismatch: %s", string(b))
	}
}
