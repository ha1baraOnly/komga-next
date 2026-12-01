package dto

import (
	"encoding/json"
	"testing"
)

func TestR2FragmentDTO_UnmarshalSupportsStringAndArray(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		want    R2FragmentDTO
	}{
		{
			name:    "single string",
			payload: `{"fragment":"epubcfi(/6/2[chapter-1]!/4/2/6)"}`,
			want:    R2FragmentDTO{"epubcfi(/6/2[chapter-1]!/4/2/6)"},
		},
		{
			name:    "string array",
			payload: `{"fragment":["epubcfi(/6/2[chapter-1]!/4/2/6)","extra"]}`,
			want:    R2FragmentDTO{"epubcfi(/6/2[chapter-1]!/4/2/6)", "extra"},
		},
		{
			name:    "null fragment",
			payload: `{"fragment":null}`,
			want:    nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var locations R2LocationsDTO
			if err := json.Unmarshal([]byte(tc.payload), &locations); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if len(tc.want) != len(locations.Fragment) {
				t.Fatalf("fragment length = %d, want %d", len(locations.Fragment), len(tc.want))
			}
			for i := range tc.want {
				if locations.Fragment[i] != tc.want[i] {
					t.Fatalf("fragment[%d] = %q, want %q", i, locations.Fragment[i], tc.want[i])
				}
			}
		})
	}
}

func TestR2ProgressionDTO_UnmarshalAcceptsFragmentArrayPayload(t *testing.T) {
	payload := `{
		"modified":"2026-02-14T10:00:00Z",
		"device":{"id":"web","name":"Komga-webui"},
		"locator":{
			"href":"Text/10.htm",
			"type":"text/html",
			"locations":{
				"fragment":["pgfId-1029296"],
				"position":1,
				"progression":0.0,
				"totalProgression":0.1
			}
		}
	}`

	var progression R2ProgressionDTO
	if err := json.Unmarshal([]byte(payload), &progression); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if progression.Locator == nil || progression.Locator.Locations == nil {
		t.Fatalf("locator/locations should not be nil")
	}
	if len(progression.Locator.Locations.Fragment) != 1 {
		t.Fatalf("fragment length = %d, want 1", len(progression.Locator.Locations.Fragment))
	}
	if progression.Locator.Locations.Fragment[0] != "pgfId-1029296" {
		t.Fatalf("fragment[0] = %q, want %q", progression.Locator.Locations.Fragment[0], "pgfId-1029296")
	}
}
