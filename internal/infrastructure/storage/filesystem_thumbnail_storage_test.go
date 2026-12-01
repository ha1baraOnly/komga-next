package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFilesystemThumbnailStorage_ClassifiesManagedAndSidecarPaths(t *testing.T) {
	root := t.TempDir()
	s := &FilesystemThumbnailStorage{baseDir: root}
	cache, err := s.Save("books", "record", []byte("private cache"), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "cover.jpg")
	if err := os.WriteFile(source, []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	externalAlias := filepath.Join(t.TempDir(), "cover.jpg")
	if err := os.Symlink(cache, externalAlias); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(t.TempDir(), "missing.jpg")
	if err := os.Symlink(filepath.Join(root, "missing.jpg"), dangling); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, cache, filepath.Join(root, "books", ".jpg"), externalAlias, dangling, root + "/../" + filepath.Base(root) + "/books/record.jpg"} {
		managed, err := s.IsManaged(path)
		if err != nil || !managed {
			t.Fatalf("unsafe/cache path classified as source: %q, %v", path, err)
		}
	}
	managed, err := s.IsManaged(source)
	if err != nil || managed {
		t.Fatalf("source classified as cache: %v, %v", managed, err)
	}
	missing := filepath.Join(t.TempDir(), "missing.jpg")
	if _, err := s.IsManaged(missing); err == nil {
		t.Fatal("unresolved source was accepted")
	}

	rootAlias := filepath.Join(t.TempDir(), "cache-root")
	if err := os.Symlink(root, rootAlias); err != nil {
		t.Fatal(err)
	}
	aliasedStorage := &FilesystemThumbnailStorage{baseDir: rootAlias}
	managed, err = aliasedStorage.IsManaged(cache)
	if err != nil || !managed {
		t.Fatalf("resolved cache root was treated as source: %v, %v", managed, err)
	}
	if _, err := aliasedStorage.Save("series", "aliased", []byte("new"), "image/jpeg"); err == nil {
		t.Fatal("saved through symlink storage root")
	}
	if _, err := os.Stat(filepath.Join(root, "series")); !os.IsNotExist(err) {
		t.Fatalf("unsafe Save created directories outside its proven root: %v", err)
	}
}

func TestFilesystemThumbnailStorage_RelativeRootProducesCanonicalURL(t *testing.T) {
	root := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(cwd, root)
	if err != nil {
		t.Fatal(err)
	}
	s := &FilesystemThumbnailStorage{baseDir: relative}
	path, err := s.Save("books", "record", []byte("safe"), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(path) || !s.Owns("books", "record", path, "image/jpeg") {
		t.Fatalf("new upload URL is not canonical and owned: %s", path)
	}
	legacyURL, err := filepath.Rel(cwd, path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Owns("books", "record", legacyURL, "image/jpeg") {
		t.Fatal("accepted historical relative URL without proving alias references")
	}
}

func TestFilesystemThumbnailStorage_InvalidRootFailsClosed(t *testing.T) {
	source := filepath.Join(t.TempDir(), "source.jpg")
	if err := os.WriteFile(source, []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"", "/", source} {
		s := &FilesystemThumbnailStorage{baseDir: root}
		if _, err := s.IsManaged(source); err == nil {
			t.Fatalf("accepted invalid root %q", root)
		}
		if _, err := s.Save("books", "record", []byte("new"), "image/jpeg"); err == nil {
			t.Fatalf("saved with invalid root %q", root)
		}
	}
	loop := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	s := &FilesystemThumbnailStorage{baseDir: loop}
	if _, err := s.IsManaged(source); err == nil {
		t.Fatal("unresolvable root was accepted")
	}
}

func TestFilesystemThumbnailStorage_SaveLoadDeleteLifecycle(t *testing.T) {
	baseDir := t.TempDir()
	storage := NewFilesystemThumbnailStorage(baseDir)

	payload := []byte("thumbnail-data")
	path, err := storage.Save("book", "abcdef123456", payload, "image/jpeg")
	if err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	expectedPath := filepath.Join(baseDir, "book", "ab", "abcd", "abcdef123456.jpg")
	if path != expectedPath {
		t.Fatalf("saved path = %q, want %q", path, expectedPath)
	}

	if !storage.Exists(path) {
		t.Fatalf("expected saved file to exist at %s", path)
	}

	loaded, err := storage.Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if string(loaded) != string(payload) {
		t.Fatalf("loaded data = %q, want %q", string(loaded), string(payload))
	}

	if err := storage.Delete(path); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	if storage.Exists(path) {
		t.Fatalf("expected file to be deleted")
	}
}

func TestFilesystemThumbnailStorage_SaveUsesMediaTypeExtension(t *testing.T) {
	baseDir := t.TempDir()
	concrete := &FilesystemThumbnailStorage{baseDir: baseDir}

	tests := []struct {
		mediaType string
		ext       string
	}{
		{mediaType: "image/png", ext: ".png"},
		{mediaType: "image/webp", ext: ".webp"},
		{mediaType: "image/gif", ext: ".gif"},
		{mediaType: "application/octet-stream", ext: ".jpg"},
	}

	for _, tt := range tests {
		t.Run(tt.mediaType, func(t *testing.T) {
			path := concrete.getPath("series", "1234567890", tt.mediaType)
			if filepath.Ext(path) != tt.ext {
				t.Fatalf("extension = %q, want %q", filepath.Ext(path), tt.ext)
			}
		})
	}
}

func TestFilesystemThumbnailStorage_DeleteMissingFile(t *testing.T) {
	storage := NewFilesystemThumbnailStorage(t.TempDir())
	missing := filepath.Join(t.TempDir(), "missing.jpg")
	if err := storage.Delete(missing); err != nil {
		t.Fatalf("Delete on missing file should be nil, got %v", err)
	}
}

func TestFilesystemThumbnailStorage_GetPathShortID(t *testing.T) {
	baseDir := t.TempDir()
	concrete := &FilesystemThumbnailStorage{baseDir: baseDir}

	path := concrete.getPath("book", "ab", "image/jpeg")
	expected := filepath.Join(baseDir, "book", "ab", "ab", "ab.jpg")
	if path != expected {
		t.Fatalf("path for short id = %q, want %q", path, expected)
	}
}

func TestFilesystemThumbnailStorage_GetBaseDir(t *testing.T) {
	baseDir := t.TempDir()
	concrete := &FilesystemThumbnailStorage{baseDir: baseDir}
	if concrete.GetBaseDir() != baseDir {
		t.Fatalf("GetBaseDir() = %q, want %q", concrete.GetBaseDir(), baseDir)
	}
}

func TestFilesystemThumbnailStorage_SaveRejectsEmptyAndUnsafeIDs(t *testing.T) {
	storage := NewFilesystemThumbnailStorage(t.TempDir())
	for _, id := range []string{"", ".", "..", "../other", "a/b", `a\b`} {
		t.Run(id, func(t *testing.T) {
			if _, err := storage.Save("books", id, []byte("private"), "image/jpeg"); err == nil {
				t.Fatal("unsafe thumbnail ID was accepted")
			}
		})
	}
}

func TestFilesystemThumbnailStorage_OwnsRequiresKindIDAndSafePath(t *testing.T) {
	concrete := &FilesystemThumbnailStorage{baseDir: t.TempDir()}
	path, err := concrete.Save("books", "abcdef", []byte("private"), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	if !concrete.Owns("books", "abcdef", path, "image/jpeg") {
		t.Fatal("record cannot claim its own cache path")
	}
	for _, tt := range []struct{ kind, id, path, mediaType string }{
		{kind: "series", id: "abcdef", path: path, mediaType: "image/jpeg"},
		{kind: "books", id: "other", path: path, mediaType: "image/jpeg"},
		{kind: "books", id: "", path: path, mediaType: "image/jpeg"},
		{kind: "books", id: "abcdef", path: path, mediaType: "image/png"},
		{kind: "books", id: "abcdef", path: filepath.Join(t.TempDir(), "abcdef.jpg"), mediaType: "image/jpeg"},
	} {
		if concrete.Owns(tt.kind, tt.id, tt.path, tt.mediaType) {
			t.Fatalf("accepted an unowned path: %+v", tt)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "private.jpg")
	if err := os.WriteFile(outside, []byte("outside"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if concrete.Owns("books", "abcdef", path, "image/jpeg") {
		t.Fatal("accepted a symlink as an owned cache")
	}
	if _, err := concrete.Save("books", "abcdef", []byte("overwrite"), "image/jpeg"); err == nil {
		t.Fatal("saved through an existing symlink")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "outside" {
		t.Fatalf("sidecar source changed: %q, %v", data, err)
	}
}

func TestFilesystemThumbnailStorage_SaveDoesNotOverwriteExistingID(t *testing.T) {
	storage := NewFilesystemThumbnailStorage(t.TempDir())
	path, err := storage.Save("books", "same-ID", []byte("old"), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Save("books", "same-ID", []byte("new"), "image/jpeg"); err == nil {
		t.Fatal("overwrote bytes before duplicate-record failure could roll back")
	}
	data, err := storage.Load(path)
	if err != nil || string(data) != "old" {
		t.Fatalf("old bytes changed: %q, %v", data, err)
	}
}

func TestFilesystemThumbnailStorage_ReplaceOverwritesAtomically(t *testing.T) {
	root := t.TempDir()
	s := &FilesystemThumbnailStorage{baseDir: root}
	path, err := s.Save("books", "record", []byte("original"), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	replaced, err := s.Replace("books", "record", []byte("resized"), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	if replaced != path {
		t.Fatalf("replace did not target the canonical path: %q != %q", replaced, path)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "resized" {
		t.Fatalf("replace content mismatch: %q", content)
	}
	if !s.Owns("books", "record", replaced, "image/jpeg") {
		t.Fatalf("replaced path is not owned: %s", replaced)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != filepath.Base(path) {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestFilesystemThumbnailStorage_ReplaceCreatesMissingTarget(t *testing.T) {
	root := t.TempDir()
	s := &FilesystemThumbnailStorage{baseDir: root}
	path, err := s.Replace("books", "fresh", []byte("content"), "image/webp")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(path) != ".webp" {
		t.Fatalf("replace derived wrong extension: %s", path)
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "content" {
		t.Fatalf("replace content mismatch: %q, %v", content, err)
	}
}

func TestFilesystemThumbnailStorage_ReplaceRejectsUnsafePaths(t *testing.T) {
	root := t.TempDir()
	s := &FilesystemThumbnailStorage{baseDir: root}
	if _, err := s.Replace("../escape", "record", []byte("x"), "image/jpeg"); err == nil {
		t.Fatal("replace accepted traversal entity type")
	}
	if _, err := s.Replace("books", "../record", []byte("x"), "image/jpeg"); err == nil {
		t.Fatal("replace accepted traversal id")
	}
	alias := filepath.Join(t.TempDir(), "alias-root")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	aliased := &FilesystemThumbnailStorage{baseDir: alias}
	if _, err := aliased.Replace("books", "record", []byte("x"), "image/jpeg"); err == nil {
		t.Fatal("replace wrote through symlink storage root")
	}
}
