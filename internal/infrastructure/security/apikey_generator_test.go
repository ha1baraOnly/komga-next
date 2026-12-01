package security

import (
	"regexp"
	"testing"
)

func TestGenerateApiKey(t *testing.T) {
	key1, err := GenerateApiKey()
	if err != nil {
		t.Fatalf("GenerateApiKey returned error: %v", err)
	}
	key2, err := GenerateApiKey()
	if err != nil {
		t.Fatalf("GenerateApiKey second call returned error: %v", err)
	}

	if len(key1) != 64 {
		t.Fatalf("key length = %d, want 64", len(key1))
	}
	if len(key2) != 64 {
		t.Fatalf("key2 length = %d, want 64", len(key2))
	}

	hexPattern := regexp.MustCompile(`^[0-9a-f]{64}$`)
	if !hexPattern.MatchString(key1) {
		t.Fatalf("key is not lowercase hex: %q", key1)
	}
	if !hexPattern.MatchString(key2) {
		t.Fatalf("key2 is not lowercase hex: %q", key2)
	}

	if key1 == key2 {
		t.Fatalf("expected two generated keys to differ, got same key %q", key1)
	}
}
