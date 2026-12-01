package archive

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewArchiver_ByExtension(t *testing.T) {
	tmpDir := t.TempDir()
	zipPath := filepath.Join(tmpDir, "book.zip")
	require.NoError(t, CreateZip(zipPath, map[string][]byte{"page.jpg": []byte("img")}))

	cbzPath := filepath.Join(tmpDir, "book.cbz")
	copyFile(t, zipPath, cbzPath)
	epubPath := filepath.Join(tmpDir, "book.epub")
	copyFile(t, zipPath, epubPath)

	sevenZipPath := createTest7z(t)
	cb7Path := filepath.Join(tmpDir, "book.cb7")
	copyFile(t, sevenZipPath, cb7Path)

	tests := []struct {
		name string
		path string
		want any
	}{
		{name: "zip", path: zipPath, want: &ZipArchiver{}},
		{name: "cbz", path: cbzPath, want: &ZipArchiver{}},
		{name: "epub", path: epubPath, want: &ZipArchiver{}},
		{name: "rar", path: filepath.Join(tmpDir, "missing.rar"), want: &RarArchiver{}},
		{name: "cbr", path: filepath.Join(tmpDir, "missing.cbr"), want: &RarArchiver{}},
		{name: "cb7", path: cb7Path, want: &SevenZipArchiver{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := NewArchiver(tt.path)
			require.NoError(t, err)
			assert.IsType(t, tt.want, a)
			require.NoError(t, a.Close())
		})
	}
}

func TestNewArchiver_Unsupported(t *testing.T) {
	_, err := NewArchiver("/tmp/unsupported.txt")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported archive format")
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	s, err := os.Open(src)
	require.NoError(t, err)
	defer s.Close()

	d, err := os.Create(dst)
	require.NoError(t, err)
	defer d.Close()

	_, err = io.Copy(d, s)
	require.NoError(t, err)
}
