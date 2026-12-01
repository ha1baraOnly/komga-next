package metadata

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeZipArchive(t *testing.T, entries map[string][]byte) string {
	t.Helper()

	archivePath := filepath.Join(t.TempDir(), "test.zip")
	file, err := os.Create(archivePath)
	require.NoError(t, err)

	writer := zip.NewWriter(file)
	for name, content := range entries {
		entryWriter, err := writer.Create(name)
		require.NoError(t, err)

		_, err = entryWriter.Write(content)
		require.NoError(t, err)
	}

	require.NoError(t, writer.Close())
	require.NoError(t, file.Close())

	return archivePath
}

func TestReadComicInfoFromZip(t *testing.T) {
	t.Run("returns parsed comic info when xml exists", func(t *testing.T) {
		comicInfoXML := []byte(`<ComicInfo>
  <Title>Issue 001</Title>
  <Series>Series A</Series>
  <Count>12</Count>
  <Volume>2</Volume>
  <Genre>Action, Adventure</Genre>
  <Tags>tag-1, Tag-2</Tags>
  <Writer>Alice, Bob</Writer>
  <AgeRating>Teen</AgeRating>
  <Manga>YesAndRightToLeft</Manga>
  <SeriesGroup>Event A, Event B</SeriesGroup>
  <GTIN>978-0-306-40615-7</GTIN>
</ComicInfo>`)

		path := writeZipArchive(t, map[string][]byte{
			"nested/ComicInfo.XML": comicInfoXML,
		})

		info, err := ReadComicInfoFromZip(path)
		require.NoError(t, err)
		require.NotNil(t, info)
		assert.Equal(t, "Issue 001", info.Title)
		assert.Equal(t, "Series A", info.Series)
		assert.Equal(t, "12", info.Count)
		assert.Equal(t, "2", info.Volume)
		assert.Equal(t, "Action, Adventure", info.Genre)
		assert.Equal(t, "YesAndRightToLeft", info.Manga)
		assert.Equal(t, "Event A, Event B", info.SeriesGroup)
		assert.Equal(t, "978-0-306-40615-7", info.GTIN)
	})

	t.Run("returns nil when comicinfo xml does not exist", func(t *testing.T) {
		path := writeZipArchive(t, map[string][]byte{
			"book.txt": []byte("no metadata"),
		})

		info, err := ReadComicInfoFromZip(path)
		require.NoError(t, err)
		assert.Nil(t, info)
	})

	t.Run("returns error when xml is invalid", func(t *testing.T) {
		path := writeZipArchive(t, map[string][]byte{
			"ComicInfo.xml": []byte(`<ComicInfo><Title>broken</ComicInfo>`),
		})

		info, err := ReadComicInfoFromZip(path)
		require.Error(t, err)
		assert.Nil(t, info)
	})

	t.Run("returns error when archive path is invalid", func(t *testing.T) {
		info, err := ReadComicInfoFromZip(filepath.Join(t.TempDir(), "missing.cbz"))
		require.Error(t, err)
		assert.Nil(t, info)
	})
}

func TestParseComicInfo(t *testing.T) {
	xmlData := []byte(`<ComicInfo>
  <Title>My Title</Title>
  <Summary>My Summary</Summary>
  <Number>7</Number>
</ComicInfo>`)

	info, err := ParseComicInfo(xmlData)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.Equal(t, "My Title", info.Title)
	assert.Equal(t, "My Summary", info.Summary)
	assert.Equal(t, "7", info.Number)

	_, err = ParseComicInfo([]byte(`<ComicInfo><Title>bad</ComicInfo>`))
	require.Error(t, err)
}

func TestComicInfo_Helpers(t *testing.T) {
	info := &ComicInfo{
		Genre:       "Action, Adventure",
		Tags:        "tag-1, Tag-2, ",
		Writer:      "Alice, Bob",
		Penciller:   "Carol",
		Inker:       "Dave",
		Colorist:    "Eve",
		Letterer:    "Frank",
		CoverArtist: "Grace",
		Editor:      "Heidi",
		Translator:  "Ivan",
	}

	assert.Equal(t, []string{"Action", "Adventure"}, info.GetGenres())
	assert.Equal(t, []string{"tag-1", "tag-2"}, info.GetTags())

	authors := info.GetAuthors()
	assert.Equal(t, []string{"Alice", "Bob"}, authors["writer"])
	assert.Equal(t, []string{"Carol"}, authors["penciller"])
	assert.Equal(t, []string{"Dave"}, authors["inker"])
	assert.Equal(t, []string{"Eve"}, authors["colorist"])
	assert.Equal(t, []string{"Frank"}, authors["letterer"])
	assert.Equal(t, []string{"Grace"}, authors["cover"])
	assert.Equal(t, []string{"Heidi"}, authors["editor"])
	assert.Equal(t, []string{"Ivan"}, authors["translator"])
}

func TestComicInfo_GetAgeRating(t *testing.T) {
	tests := []struct {
		name      string
		ageRating string
		expected  *int
	}{
		{name: "mapped value", ageRating: "PG-13", expected: parserIntPtr(13)},
		{name: "space-insensitive value", ageRating: "MA 15+", expected: parserIntPtr(15)},
		{name: "upstream pg value", ageRating: "PG", expected: parserIntPtr(8)},
		{name: "numeric value", ageRating: "16", expected: parserIntPtr(16)},
		{name: "unknown value", ageRating: "Unknown", expected: nil},
		{name: "empty value", ageRating: "", expected: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := &ComicInfo{AgeRating: tt.ageRating}
			got := info.GetAgeRating()
			if tt.expected == nil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, *tt.expected, *got)
		})
	}
}

func TestReadEpubMetadata(t *testing.T) {
	t.Run("returns parsed metadata when opf exists", func(t *testing.T) {
		opf := []byte(`<package xmlns:opf="http://www.idpf.org/2007/opf">
  <metadata>
    <title>EPUB Title</title>
    <creator id="creator-writer">John Doe</creator>
    <creator id="creator-artist">Jane Artist</creator>
    <creator opf:role="trl">Taro Translator</creator>
    <publisher>Example Press</publisher>
    <language>en</language>
    <description>Sample Description</description>
    <subject>Fantasy</subject>
    <subject>Adventure</subject>
    <date>2025-01-02</date>
    <identifier>not-isbn</identifier>
    <identifier>ISBN:9780306406157</identifier>
    <meta refines="#creator-artist" property="role" scheme="marc:relators">art</meta>
    <meta id="series-id" property="belongs-to-collection">Series Name</meta>
    <meta refines="#series-id" property="group-position">2.5</meta>
  </metadata>
  <spine page-progression-direction="rtl"></spine>
</package>`)

		path := writeZipArchive(t, map[string][]byte{
			"OEBPS/content.OPF": opf,
		})

		meta, err := ReadEpubMetadata(path)
		require.NoError(t, err)
		require.NotNil(t, meta)
		assert.Equal(t, "EPUB Title", meta.Title)
		assert.Equal(t, "John Doe", meta.Creator)
		assert.Equal(t, []EpubCreator{
			{Name: "John Doe", Role: "writer"},
			{Name: "Jane Artist", Role: "penciller"},
			{Name: "Taro Translator", Role: "translator"},
		}, meta.Creators)
		assert.Equal(t, "Example Press", meta.Publisher)
		assert.Equal(t, "en", meta.Language)
		assert.Equal(t, "Sample Description", meta.Description)
		assert.Equal(t, []string{"Fantasy", "Adventure"}, meta.Subject)
		assert.Equal(t, "2025-01-02", meta.Date)
		assert.Equal(t, "not-isbn", meta.Identifier)
		assert.Equal(t, []string{"not-isbn", "ISBN:9780306406157"}, meta.Identifiers)
		assert.Equal(t, "Series Name", meta.Series)
		assert.Equal(t, "2.5", meta.SeriesIndex)
		assert.Equal(t, "rtl", meta.ReadingDirection)
	})

	t.Run("returns nil when opf does not exist", func(t *testing.T) {
		path := writeZipArchive(t, map[string][]byte{
			"mimetype": []byte("application/epub+zip"),
		})

		meta, err := ReadEpubMetadata(path)
		require.NoError(t, err)
		assert.Nil(t, meta)
	})

	t.Run("returns error when opf is invalid", func(t *testing.T) {
		path := writeZipArchive(t, map[string][]byte{
			"content.opf": []byte(`<package><metadata><title>broken</package>`),
		})

		meta, err := ReadEpubMetadata(path)
		require.Error(t, err)
		assert.Nil(t, meta)
	})

	t.Run("returns error when archive path is invalid", func(t *testing.T) {
		meta, err := ReadEpubMetadata(filepath.Join(t.TempDir(), "missing.epub"))
		require.Error(t, err)
		assert.Nil(t, meta)
	})
}

func TestParseOPF(t *testing.T) {
	meta, err := parseOPF([]byte(`<package><metadata><title>T</title></metadata></package>`))
	require.NoError(t, err)
	require.NotNil(t, meta)
	assert.Equal(t, "T", meta.Title)

	_, err = parseOPF([]byte(`<package><metadata><title>broken</metadata>`))
	require.Error(t, err)
}

func parserIntPtr(v int) *int {
	return &v
}
