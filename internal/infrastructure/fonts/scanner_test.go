package fonts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScannerScan_ReadsSupportedFontFiles(t *testing.T) {
	root := t.TempDir()

	familyA := filepath.Join(root, "NotoSans")
	familyB := filepath.Join(root, "Roboto")
	if err := os.MkdirAll(familyA, 0o755); err != nil {
		t.Fatalf("mkdir familyA failed: %v", err)
	}
	if err := os.MkdirAll(familyB, 0o755); err != nil {
		t.Fatalf("mkdir familyB failed: %v", err)
	}

	mustWriteFile(t, filepath.Join(familyA, "regular.ttf"))
	mustWriteFile(t, filepath.Join(familyA, "italic.OTF"))
	mustWriteFile(t, filepath.Join(familyA, "ignored.txt"))
	mustWriteFile(t, filepath.Join(familyB, "thin.woff2"))
	mustWriteFile(t, filepath.Join(familyB, "bold.woff"))

	// 子目录应忽略
	if err := os.MkdirAll(filepath.Join(familyB, "nested"), 0o755); err != nil {
		t.Fatalf("mkdir nested failed: %v", err)
	}
	mustWriteFile(t, filepath.Join(familyB, "nested", "should-not-load.ttf"))

	// 根目录下普通文件应忽略
	mustWriteFile(t, filepath.Join(root, "README.md"))

	scanner := NewScanner(root)
	fonts, err := scanner.Scan()
	if err != nil {
		t.Fatalf("Scan returned error: %v", err)
	}

	if len(fonts["NotoSans"]) != 2 {
		t.Fatalf("NotoSans fonts = %d, want 2", len(fonts["NotoSans"]))
	}
	if len(fonts["Roboto"]) != 2 {
		t.Fatalf("Roboto fonts = %d, want 2", len(fonts["Roboto"]))
	}

	for _, fi := range fonts["Roboto"] {
		if filepath.Dir(fi.Path) != familyB {
			t.Fatalf("unexpected font path %s", fi.Path)
		}
	}
}

func TestScannerScan_MissingRootReturnsError(t *testing.T) {
	scanner := NewScanner(filepath.Join(t.TempDir(), "not-exist"))
	_, err := scanner.Scan()
	if err == nil {
		t.Fatal("expected error for missing directory")
	}
}

func TestContains(t *testing.T) {
	s := []string{".ttf", ".otf"}
	if !contains(s, ".otf") {
		t.Fatal("expected contains to return true")
	}
	if contains(s, ".woff") {
		t.Fatal("expected contains to return false")
	}
}

func mustWriteFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("write file %s failed: %v", path, err)
	}
}
