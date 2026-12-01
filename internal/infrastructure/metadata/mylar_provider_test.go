package metadata

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/infrastructure/sidecar"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMylarProvider_GetSeriesMetadata(t *testing.T) {
	provider := NewMylarProvider()

	t.Run("returns parsed metadata", func(t *testing.T) {
		seriesDir := t.TempDir()
		content := `{
  "type": "comicSeries",
  "name": "Batman",
  "description": "Dark knight",
  "status": "Ended",
  "publisher": "DC",
  "bookType": "TPB",
  "ageRating": "15+",
  "comicID": 99
}`
		require.NoError(t, os.WriteFile(filepath.Join(seriesDir, "series.json"), []byte(content), 0o644))

		meta, err := provider.GetSeriesMetadata(seriesDir)
		require.NoError(t, err)
		require.NotNil(t, meta)
		assert.Equal(t, "Batman", meta.Name)
		assert.Equal(t, "Dark knight", meta.Description)
		assert.Equal(t, "Ended", meta.Status)
		assert.Equal(t, "DC", meta.Publisher)
		assert.Equal(t, "15+", meta.AgeRating)
		assert.Equal(t, 99, meta.ComicID)
	})

	t.Run("returns parsed upstream metadata root", func(t *testing.T) {
		seriesDir := t.TempDir()
		content := `{
  "metadata": {
    "type": "comicSeries",
    "name": "Daredevil",
    "description_text": "Text summary",
    "description_formatted": "Formatted summary",
    "status": "Continuing",
    "publisher": "Marvel",
    "booktype": "Print",
    "age_rating": "12+",
    "cid": "1234",
    "year": 2024,
    "volume": 2,
    "ComicImage": "cover.jpg",
    "total_issues": 8
  }
}`
		require.NoError(t, os.WriteFile(filepath.Join(seriesDir, "series.json"), []byte(content), 0o644))

		meta, err := provider.GetSeriesMetadata(seriesDir)
		require.NoError(t, err)
		require.NotNil(t, meta)
		require.NotNil(t, meta.Volume)
		assert.Equal(t, "comicSeries", meta.Type)
		assert.Equal(t, "Daredevil", meta.Name)
		assert.Equal(t, "Formatted summary", meta.Description)
		assert.Equal(t, "Continuing", meta.Status)
		assert.Equal(t, "Marvel", meta.Publisher)
		assert.Equal(t, "12+", meta.AgeRating)
		assert.Equal(t, 1234, meta.ComicID)
		assert.Equal(t, 2024, meta.Year)
		assert.Equal(t, 2, *meta.Volume)
		assert.Equal(t, "cover.jpg", meta.ComicImage)
		assert.Equal(t, 8, meta.TotalIssues)
	})

	t.Run("returns error on invalid json", func(t *testing.T) {
		seriesDir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(seriesDir, "series.json"), []byte(`{invalid`), 0o644))

		meta, err := provider.GetSeriesMetadata(seriesDir)
		require.Error(t, err)
		assert.Nil(t, meta)
	})

	t.Run("returns error when file does not exist", func(t *testing.T) {
		meta, err := provider.GetSeriesMetadata(t.TempDir())
		require.Error(t, err)
		assert.Nil(t, meta)
	})
}

func TestMylarProvider_HasSeriesJSON(t *testing.T) {
	provider := NewMylarProvider()
	seriesDir := t.TempDir()

	assert.False(t, provider.HasSeriesJson(seriesDir))

	require.NoError(t, os.WriteFile(filepath.Join(seriesDir, "series.json"), []byte(`{}`), 0o644))
	assert.True(t, provider.HasSeriesJson(seriesDir))
}

func TestMylarProvider_ApplyToSeriesMetadataCoreFields(t *testing.T) {
	provider := NewMylarProvider()

	t.Run("applies unlocked fields", func(t *testing.T) {
		mylar := &model.MylarSeriesMetadata{
			Name:        "New Title",
			Description: "New Summary",
			Publisher:   "New Publisher",
			Status:      "Continuing",
		}
		meta := &model.SeriesMetadata{
			Title:     "Old Title",
			Summary:   "Old Summary",
			Publisher: "Old Publisher",
			Status:    model.SeriesStatusEnded,
		}

		provider.ApplyToSeriesMetadata(mylar, meta)

		assert.Equal(t, "New Title", meta.Title)
		assert.Equal(t, "New Summary", meta.Summary)
		assert.Equal(t, "New Publisher", meta.Publisher)
		assert.Equal(t, model.SeriesStatusOngoing, meta.Status)
	})

	t.Run("respects lock fields", func(t *testing.T) {
		mylar := &model.MylarSeriesMetadata{
			Name:        "Incoming Title",
			Description: "Incoming Summary",
			Publisher:   "Incoming Publisher",
			Status:      "Ended",
		}
		meta := &model.SeriesMetadata{
			Title:         "Locked Title",
			Summary:       "Locked Summary",
			Publisher:     "Locked Publisher",
			Status:        model.SeriesStatusOngoing,
			TitleLock:     true,
			SummaryLock:   true,
			PublisherLock: true,
			StatusLock:    true,
		}

		provider.ApplyToSeriesMetadata(mylar, meta)

		assert.Equal(t, "Locked Title", meta.Title)
		assert.Equal(t, "Locked Summary", meta.Summary)
		assert.Equal(t, "Locked Publisher", meta.Publisher)
		assert.Equal(t, model.SeriesStatusOngoing, meta.Status)
	})

	t.Run("ignores unsupported status", func(t *testing.T) {
		mylar := &model.MylarSeriesMetadata{Status: "Paused"}
		meta := &model.SeriesMetadata{Status: model.SeriesStatusAbandoned}

		provider.ApplyToSeriesMetadata(mylar, meta)

		assert.Equal(t, model.SeriesStatusAbandoned, meta.Status)
	})
}

func TestMylarProvider_SidecarSeriesMethods(t *testing.T) {
	provider := NewMylarProvider()

	assert.Equal(t, sidecar.SidecarTypeMetadata, provider.GetSidecarSeriesType())
	assert.Equal(t, []string{"series.json"}, provider.GetSidecarSeriesFilenames())
}

func TestReadListProvider_ParseCBL(t *testing.T) {
	provider := NewReadListProvider()

	t.Run("returns parsed cbl", func(t *testing.T) {
		cblPath := filepath.Join(t.TempDir(), "list.cbl")
		content := `<?xml version="1.0" encoding="utf-8"?>
<ReadingList Name="Events">
  <Books>
    <Book Series="Alpha" Number="1" Volume="1" Year="2020" FileName="alpha-1.cbz"/>
    <Book Series="Beta" Number="2" Volume="1" Year="2021" FileName="beta-2.cbz"/>
  </Books>
</ReadingList>`
		require.NoError(t, os.WriteFile(cblPath, []byte(content), 0o644))

		list, err := provider.ParseCBL(cblPath)
		require.NoError(t, err)
		require.NotNil(t, list)
		assert.Equal(t, "Events", list.Name)
		require.Len(t, list.Books, 2)
		assert.Equal(t, "Alpha", list.Books[0].Series)
		assert.Equal(t, "1", list.Books[0].NumberValue())
		assert.Equal(t, 1, list.Books[0].VolumeValue())
		assert.Equal(t, 2020, list.Books[0].YearValue())
		assert.Equal(t, "alpha-1.cbz", list.Books[0].FileName)
	})

	t.Run("returns error on invalid xml", func(t *testing.T) {
		cblPath := filepath.Join(t.TempDir(), "invalid.cbl")
		require.NoError(t, os.WriteFile(cblPath, []byte(`<ReadingList><Books></ReadingList>`), 0o644))

		list, err := provider.ParseCBL(cblPath)
		require.Error(t, err)
		assert.Nil(t, list)
		assert.ErrorContains(t, err, "ERR_1015")
	})

	t.Run("returns error when file is missing", func(t *testing.T) {
		list, err := provider.ParseCBL(filepath.Join(t.TempDir(), "missing.cbl"))
		require.Error(t, err)
		assert.Nil(t, list)
	})

	t.Run("validates upstream required fields", func(t *testing.T) {
		tests := []struct {
			name    string
			content string
			code    string
		}{
			{
				name:    "blank name",
				content: `<ReadingList><Books><Book Series="Alpha" Number="1"/></Books></ReadingList>`,
				code:    "ERR_1030",
			},
			{
				name:    "empty books",
				content: `<ReadingList Name="Events"></ReadingList>`,
				code:    "ERR_1029",
			},
			{
				name:    "missing book series",
				content: `<ReadingList Name="Events"><Books><Book Number="1"/></Books></ReadingList>`,
				code:    "ERR_1031",
			},
			{
				name:    "missing book number",
				content: `<ReadingList Name="Events"><Books><Book Series="Alpha"/></Books></ReadingList>`,
				code:    "ERR_1031",
			},
			{
				name:    "blank book number",
				content: `<ReadingList Name="Events"><Books><Book Series="Alpha" Number=" "/></Books></ReadingList>`,
				code:    "ERR_1031",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				list, err := provider.ImportFromCBL([]byte(tt.content))
				require.Error(t, err)
				assert.Nil(t, list)
				assert.ErrorContains(t, err, tt.code)
			})
		}
	})

	t.Run("imports element form and volume aliases", func(t *testing.T) {
		request, err := provider.ImportFromCBLBytes([]byte(`<ReadingList>
  <Name>Events</Name>
  <Books>
    <Book Volume="2"><Series>Alpha</Series><Number>001</Number></Book>
  </Books>
</ReadingList>`))
		require.NoError(t, err)
		require.NotNil(t, request)
		assert.Equal(t, "Events", request.Name)
		require.Len(t, request.Books, 1)
		assert.Equal(t, []string{"Alpha (2)", "Alpha"}, request.Books[0].Series)
		assert.Equal(t, "001", request.Books[0].Number)
	})
}

func TestOneshotProvider_DefaultBehavior(t *testing.T) {
	provider := NewOneshotProvider()
	require.NotNil(t, provider)

	assert.False(t, provider.IsOneshot(&model.Book{Name: "Any"}))
	assert.False(t, provider.IsOneshot(nil))
}
