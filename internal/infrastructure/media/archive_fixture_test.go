package media

import (
	"os"
	"path/filepath"
	"testing"
)

func resolveArchiveFixturePath(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "archive", "testdata", name)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("fixture not found: %s (%v)", path, err)
	}
	return path
}
