package metadata

import (
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type artworkNameEntry struct {
	name      string
	directory bool
}

func (e artworkNameEntry) Name() string { return e.name }
func (e artworkNameEntry) IsDir() bool  { return e.directory }
func (e artworkNameEntry) Type() fs.FileMode {
	if e.directory {
		return fs.ModeDir
	}
	return 0
}
func (e artworkNameEntry) Info() (fs.FileInfo, error) {
	panic("artwork candidate matching must not read file information")
}

func nameEntries(names ...string) []fs.DirEntry {
	entries := make([]fs.DirEntry, len(names))
	for i, name := range names {
		entries[i] = artworkNameEntry{name: name}
	}
	return entries
}

func TestLocalArtworkProvider_FromEntriesPreservesNameExtensionAndCasePriority(t *testing.T) {
	p := NewLocalArtworkProvider()
	tests := []struct {
		name     string
		entries  []fs.DirEntry
		expected string
	}{
		{"cover before poster", nameEntries("poster.jpg", "cover.png"), "cover.png"},
		{"poster before default", nameEntries("default.jpg", "poster.avif"), "poster.avif"},
		{"default before folder", nameEntries("folder.jpg", "default.gif"), "default.gif"},
		{"extension priority", nameEntries("cover.png", "cover.jpeg", "COVER.jpg"), "COVER.jpg"},
		{"exact lower extension", nameEntries("cover.JPG", "COVER.jpg", "cover.jpg"), "cover.jpg"},
		{"upper extension before upper name", nameEntries("cover.JPG", "COVER.jpg"), "cover.JPG"},
		{"unsupported combined casing", nameEntries("COVER.JPG", "Cover.jpg"), ""},
		{"directory is not artwork", []fs.DirEntry{artworkNameEntry{name: "cover.jpg", directory: true}}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			artwork := p.FindSeriesArtworkFromEntries("/unused/no-filesystem-probe", test.entries)
			if test.expected == "" {
				assert.Nil(t, artwork)
				return
			}
			require.NotNil(t, artwork)
			assert.Equal(t, test.expected, artwork.FileName)
			assert.Equal(t, filepath.Join("/unused/no-filesystem-probe", test.expected), artwork.Path)
		})
	}
}

func TestLocalArtworkProvider_BookFromEntriesPreservesFourCaseCandidates(t *testing.T) {
	p := NewLocalArtworkProvider()
	for _, fileName := range []string{"MyBook.jpg", "MyBook.JPG", "mybook.jpg", "MYBOOK.jpg"} {
		t.Run(fileName, func(t *testing.T) {
			artwork := p.FindBookArtworkFromEntries("/unused/MyBook.cbz", nameEntries(fileName))
			require.NotNil(t, artwork)
			assert.Equal(t, fileName, artwork.FileName)
		})
	}
	assert.Nil(t, p.FindBookArtworkFromEntries("/unused/MyBook.cbz", nameEntries("MyBook.txt", "other.jpg", "MYBOOK.JPG")))
	artwork := p.FindBookArtworkFromEntries("/unused/MyBook.cbz", nameEntries("MyBook.JPG", "mybook.jpg", "MYBOOK.jpg"))
	require.NotNil(t, artwork)
	assert.Equal(t, "MyBook.JPG", artwork.FileName)
}
