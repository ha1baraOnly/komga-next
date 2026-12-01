package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestJsonMapValueAndScan(t *testing.T) {
	t.Run("Value nil", func(t *testing.T) {
		var m JsonMap
		v, err := m.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}

		b, ok := v.([]byte)
		if !ok {
			t.Fatalf("Value() type = %T, want []byte", v)
		}
		var decoded map[string]interface{}
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if len(decoded) != 0 {
			t.Fatalf("decoded = %#v, want empty", decoded)
		}
	})

	t.Run("Value non-empty", func(t *testing.T) {
		source := JsonMap{"name": "job", "ok": true}
		v, err := source.Value()
		if err != nil {
			t.Fatalf("Value() error = %v", err)
		}
		b := v.([]byte)
		var decoded map[string]interface{}
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !reflect.DeepEqual(decoded, map[string]interface{}{"name": "job", "ok": true}) {
			t.Fatalf("decoded = %#v", decoded)
		}
	})

	tests := []struct {
		name      string
		in        interface{}
		want      JsonMap
		wantError bool
	}{
		{name: "Scan nil", in: nil, want: JsonMap{}},
		{name: "Scan valid bytes", in: []byte(`{"name":"job","ok":true}`), want: JsonMap{"name": "job", "ok": true}},
		{name: "Scan invalid type", in: 1, wantError: true},
		{name: "Scan invalid json", in: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got JsonMap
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

func TestTaskIsComplete(t *testing.T) {
	tests := []struct {
		name   string
		status TaskStatus
		want   bool
	}{
		{name: "pending", status: TaskStatusPending, want: false},
		{name: "running", status: TaskStatusRunning, want: false},
		{name: "completed", status: TaskStatusCompleted, want: true},
		{name: "failed", status: TaskStatusFailed, want: true},
		{name: "cancelled", status: TaskStatusCancelled, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := Task{Status: tt.status}
			if got := task.IsComplete(); got != tt.want {
				t.Fatalf("IsComplete() = %v, want %v", got, tt.want)
			}
		})
	}
}
