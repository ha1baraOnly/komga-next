package media

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMetadataExtractor_ExtractMetadata_Zip(t *testing.T) {
	extractor := NewMetadataExtractor()
	bookPath := createComicInfoArchive(t, ".cbz", map[string]string{
		"subdir/ComicInfo.xml": `<?xml version="1.0"?>
<ComicInfo>
  <Series>Series Name</Series>
  <Number>12</Number>
  <Summary>Summary text</Summary>
  <Publisher>Publisher</Publisher>
  <Year>2024</Year>
  <Month>5</Month>
  <Day>7</Day>
  <Writer>Alice, Bob</Writer>
  <Penciller>Carol</Penciller>
  <Editor>Eve</Editor>
  <Genre>Action, Sci-Fi</Genre>
  <Tags>tag1, tag2</Tags>
</ComicInfo>`,
	})

	metadata, err := extractor.ExtractMetadata(bookPath)
	require.NoError(t, err)
	require.NotNil(t, metadata)
	assert.Equal(t, "Series Name", metadata.Title) // falls back to Series when Title is empty
	assert.Equal(t, "12", metadata.Number)
	assert.Equal(t, "Summary text", metadata.Summary)
	assert.Equal(t, "Publisher", metadata.Publisher)
	assert.Equal(t, "2024-05-07", metadata.ReleaseDate)

	authorSet := map[string]string{}
	for _, author := range metadata.Authors {
		authorSet[author.Name] = author.Role
	}
	assert.Equal(t, "writer", authorSet["Alice"])
	assert.Equal(t, "writer", authorSet["Bob"])
	assert.Equal(t, "penciller", authorSet["Carol"])
	assert.Equal(t, "editor", authorSet["Eve"])

	assert.ElementsMatch(t, []string{"Action", "Sci-Fi", "tag1", "tag2"}, metadata.Tags)
}

func TestMetadataExtractor_ExtractMetadata_UnsupportedAndNoMetadata(t *testing.T) {
	extractor := NewMetadataExtractor()

	meta, err := extractor.ExtractMetadata("/tmp/no-such.epub")
	require.NoError(t, err)
	assert.Nil(t, meta)

	meta, err = extractor.ExtractMetadata("/tmp/no-such.pdf")
	require.NoError(t, err)
	assert.Nil(t, meta)

	meta, err = extractor.ExtractMetadata("/tmp/no-such.txt")
	require.NoError(t, err)
	assert.Nil(t, meta)

	bookPath := createComicInfoArchive(t, ".cbz", map[string]string{
		"chapter-1.jpg": "image-bytes",
	})
	meta, err = extractor.ExtractMetadata(bookPath)
	require.NoError(t, err)
	assert.Nil(t, meta)
}

func TestMetadataExtractor_ExtractMetadata_ErrorPaths(t *testing.T) {
	extractor := NewMetadataExtractor()

	invalidZip := filepath.Join(t.TempDir(), "broken.cbz")
	require.NoError(t, os.WriteFile(invalidZip, []byte("not-a-zip"), 0o644))
	_, err := extractor.ExtractMetadata(invalidZip)
	require.Error(t, err)

	_, err = extractor.ExtractMetadata(filepath.Join(t.TempDir(), "missing.rar"))
	require.Error(t, err)

	_, err = extractor.ExtractMetadata(filepath.Join(t.TempDir(), "missing.7z"))
	require.Error(t, err)

	brokenComicInfo := createComicInfoArchive(t, ".cbz", map[string]string{
		"ComicInfo.xml": "<ComicInfo><Title>broken",
	})
	_, err = extractor.ExtractMetadata(brokenComicInfo)
	require.Error(t, err)
}

func TestMetadataExtractor_HelperFunctions(t *testing.T) {
	info := &ComicInfo{
		Title:       "",
		Series:      "Series Fallback",
		Writer:      "Alice, Bob",
		Colorist:    " Carol ",
		CoverArtist: "Dan",
		Genre:       "Action, Sci-Fi",
		Tags:        "tag1,tag2",
		Year:        2026,
		Month:       13,
		Day:         99,
	}

	assert.Equal(t, "Series Fallback", preferredComicInfoTitle(info))

	authors := extractComicInfoAuthors(info)
	assert.Contains(t, authors, model.Author{Name: "Alice", Role: "writer"})
	assert.Contains(t, authors, model.Author{Name: "Bob", Role: "writer"})
	assert.Contains(t, authors, model.Author{Name: "Carol", Role: "colorist"})
	assert.Contains(t, authors, model.Author{Name: "Dan", Role: "cover"})

	tags := extractComicInfoTags(info)
	assert.ElementsMatch(t, []string{"Action", "Sci-Fi", "tag1", "tag2"}, tags)

	assert.Equal(t, "2026-01-01", extractComicInfoReleaseDate(info)) // invalid month/day are clamped
	assert.Equal(t, "", extractComicInfoReleaseDate(&ComicInfo{Year: 0}))
	assert.Equal(t, "2026-03-01", extractComicInfoReleaseDate(&ComicInfo{Year: 2026, Month: 3}))

	assert.ElementsMatch(t, []string{"a", "b"}, splitCommaValues(" a , , b "))
	assert.Equal(t, "007", padZero(7, 3))
	assert.Equal(t, "1234", padZero(1234, 2))
	assert.Equal(t, "2026-12-01", formatDate(2026, 12, 0))
}

func TestMetadataExtractor_RarAndSevenZipFixturesWithoutComicInfo(t *testing.T) {
	extractor := NewMetadataExtractor()

	rarPath := resolveArchiveFixturePath(t, "rar4.rar")
	meta, err := extractor.ExtractMetadata(rarPath)
	require.NoError(t, err)
	assert.Nil(t, meta)

	sevenZipPath := resolveArchiveFixturePath(t, "7zip.7z")
	meta, err = extractor.ExtractMetadata(sevenZipPath)
	require.NoError(t, err)
	assert.Nil(t, meta)

	assert.Equal(t, "Explicit Title", preferredComicInfoTitle(&ComicInfo{Title: "Explicit Title", Series: "Series"}))
}

func createComicInfoArchive(t *testing.T, ext string, entries map[string]string) string {
	t.Helper()

	bookPath := filepath.Join(t.TempDir(), "book"+ext)
	f, err := os.Create(bookPath)
	require.NoError(t, err)

	zw := zip.NewWriter(f)
	for name, content := range entries {
		w, createErr := zw.Create(name)
		require.NoError(t, createErr)
		_, writeErr := w.Write([]byte(content))
		require.NoError(t, writeErr)
	}
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	return bookPath
}
