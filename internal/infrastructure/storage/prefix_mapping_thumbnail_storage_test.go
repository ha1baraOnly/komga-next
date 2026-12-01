package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrefixMappingThumbnailStorage_TranslatesBothDirections(t *testing.T) {
	root := t.TempDir()
	inner := NewFilesystemThumbnailStorage(root)
	mapped := NewPrefixMappingThumbnailStorage(inner, "/thumnails", root)

	path, err := mapped.Save("books", "record", []byte("data"), "image/webp")
	if err != nil {
		t.Fatal(err)
	}
	wantURL := "/thumnails/books/re/reco/record.webp"
	if path != wantURL {
		t.Fatalf("stored URL is not in database form: %q != %q", path, wantURL)
	}
	local := filepath.Join(root, "books", "re", "reco", "record.webp")
	if _, err := os.Stat(local); err != nil {
		t.Fatalf("content was not written to the local tree: %v", err)
	}
	data, err := mapped.Load(path)
	if err != nil || string(data) != "data" {
		t.Fatalf("load through mapping failed: %q, %v", data, err)
	}
	if !mapped.(interface {
		Owns(entityType, id, path, mediaType string) bool
	}).Owns("books", "record", path, "image/webp") {
		t.Fatalf("database-form path failed ownership proof")
	}
	if err := mapped.Delete(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(local); !os.IsNotExist(err) {
		t.Fatalf("delete through mapping did not remove local file: %v", err)
	}
}

func TestPrefixMappingThumbnailStorage_ReplaceReturnsDatabaseForm(t *testing.T) {
	root := t.TempDir()
	inner := NewFilesystemThumbnailStorage(root)
	mapped := NewPrefixMappingThumbnailStorage(inner, "/thumnails", root)
	path, err := mapped.(interface {
		Replace(entityType, id string, data []byte, mediaType string) (string, error)
	}).Replace("books", "record", []byte("resized"), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/thumnails/books/re/reco/record.jpg" {
		t.Fatalf("replace URL is not in database form: %q", path)
	}
	content, err := os.ReadFile(filepath.Join(root, "books", "re", "reco", "record.jpg"))
	if err != nil || string(content) != "resized" {
		t.Fatalf("replace content mismatch: %q, %v", content, err)
	}
}

func TestPrefixMappingThumbnailStorage_IdentityPassthrough(t *testing.T) {
	root := t.TempDir()
	inner := NewFilesystemThumbnailStorage(root)
	if got := NewPrefixMappingThumbnailStorage(inner, "/thumnails", "/thumnails"); got != inner {
		t.Fatalf("identity mapping was not unwrapped")
	}
	if got := NewPrefixMappingThumbnailStorage(inner, "", root); got != inner {
		t.Fatalf("empty prefix was not unwrapped")
	}
}
