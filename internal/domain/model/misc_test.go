package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestStringMapValueAndScan(t *testing.T) {
	t.Run("Value nil", func(t *testing.T) {
		var m StringMap
		v, err := m.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b, ok := v.([]byte)
		if !ok {
			t.Fatalf("Value() type = %T, want []byte", v)
		}
		var decoded map[string]string
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if len(decoded) != 0 {
			t.Fatalf("decoded = %#v, want empty", decoded)
		}
	})

	t.Run("Value non-empty", func(t *testing.T) {
		source := StringMap{"k": "v", "lang": "en"}
		v, err := source.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}
		b := v.([]byte)
		var decoded map[string]string
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, map[string]string{"k": "v", "lang": "en"}) {
			t.Fatalf("decoded = %#v", decoded)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		want      StringMap
		wantError bool
	}{
		{name: "Scan nil", in: nil, want: StringMap{}},
		{name: "Scan valid bytes", in: []byte(`{"k":"v","lang":"en"}`), want: StringMap{"k": "v", "lang": "en"}},
		{name: "Scan invalid type", in: 1, wantError: true},
		{name: "Scan invalid json", in: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got StringMap
			err := (&got).Scan(tt.in)
			if tt.wantError {
				if err == nil {
					t.Fatal("Scan() error = nil, want non-nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Scan() = %#v, want %#v", got, tt.want)
			}
			if got == nil {
				t.Fatal("Scan() map is nil, want non-nil")
			}
		})
	}
}
