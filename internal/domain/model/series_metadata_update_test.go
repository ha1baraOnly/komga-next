package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func seriesUpdatePtr[T any](v T) *T { return &v }

func TestSeriesMetadataUpdateApplyToDeltaMerge(t *testing.T) {
	age := 12
	count := 3
	existing := &SeriesMetadata{
		Title:          "Original",
		TitleSort:      "Original Sort",
		Status:         SeriesStatusOngoing,
		Summary:        "old summary",
		Publisher:      "old pub",
		Language:       "ja",
		AgeRating:      &age,
		TotalBookCount: &count,
		Genres:         StringSlice{"action"},
		Tags:           StringSlice{"tag1"},
		SharingLabels:  StringSlice{"share"},
		Links:          WebLinks{{Label: "site", URL: "https://example.com"}},
		AlternateTitles: AlternateTitles{
			{Label: "ja", Title: "原标题"},
		},
		TitleLock: true,
	}

	// 只提供 title+titleLock：其他字段必须原样保留（回归：全行覆盖的数据丢失 bug）
	update := &SeriesMetadataUpdate{
		Title:     seriesUpdatePtr("New Title"),
		TitleLock: seriesUpdatePtr(false),
	}
	update.ApplyTo(existing)

	assert.Equal(t, "New Title", existing.Title)
	assert.False(t, existing.TitleLock)
	// 未提供字段全部保留
	assert.Equal(t, "Original Sort", existing.TitleSort)
	assert.Equal(t, SeriesStatusOngoing, existing.Status)
	assert.Equal(t, "old summary", existing.Summary)
	assert.Equal(t, "old pub", existing.Publisher)
	assert.Equal(t, "ja", existing.Language)
	assert.Equal(t, 12, *existing.AgeRating)
	assert.Equal(t, 3, *existing.TotalBookCount)
	assert.Equal(t, StringSlice{"action"}, existing.Genres)
	assert.Equal(t, StringSlice{"tag1"}, existing.Tags)
	assert.Equal(t, StringSlice{"share"}, existing.SharingLabels)
	assert.Len(t, existing.Links, 1)
	assert.Len(t, existing.AlternateTitles, 1)
}

func TestSeriesMetadataUpdateApplyToLocksIndependent(t *testing.T) {
	existing := &SeriesMetadata{Title: "Keep", SummaryLock: false}
	// 锁-only 更新：不动值只翻锁
	update := &SeriesMetadataUpdate{SummaryLock: seriesUpdatePtr(true)}
	update.ApplyTo(existing)
	assert.True(t, existing.SummaryLock)
	assert.Equal(t, "Keep", existing.Title)
	// 解锁
	(&SeriesMetadataUpdate{SummaryLock: seriesUpdatePtr(false)}).ApplyTo(existing)
	assert.False(t, existing.SummaryLock)
}

func TestSeriesMetadataUpdateApplyToNullableAndSlices(t *testing.T) {
	age := 12
	existing := &SeriesMetadata{
		AgeRating:      &age,
		TotalBookCount: nil,
		Genres:         StringSlice{"action"},
	}

	// 显式清除 ageRating；genres 空切片清空；tags 未提供不动
	update := &SeriesMetadataUpdate{
		ClearAgeRating: true,
		Genres:         []string{},
	}
	update.ApplyTo(existing)
	assert.Nil(t, existing.AgeRating)
	assert.Empty(t, existing.Genres)
	assert.NotNil(t, existing.Genres) // 空切片替换而非 nil

	// 设置新值覆盖清除态
	update2 := &SeriesMetadataUpdate{
		AgeRating:       seriesUpdatePtr(18),
		TotalBookCount:  seriesUpdatePtr(5),
		SharingLabels:   []string{"a", "b"},
		AlternateTitles: []AlternateTitle{{Label: "en", Title: "Alt"}},
	}
	update2.ApplyTo(existing)
	assert.Equal(t, 18, *existing.AgeRating)
	assert.Equal(t, 5, *existing.TotalBookCount)
	assert.Equal(t, StringSlice{"a", "b"}, existing.SharingLabels)
	assert.Len(t, existing.AlternateTitles, 1)

	// ClearTotalBookCount 优先于同值设置之外的 nil
	(&SeriesMetadataUpdate{ClearTotalBookCount: true}).ApplyTo(existing)
	assert.Nil(t, existing.TotalBookCount)
}

func TestSeriesMetadataUpdateApplyToNilSafety(t *testing.T) {
	var nilUpdate *SeriesMetadataUpdate
	existing := &SeriesMetadata{Title: "Keep"}
	assert.NotPanics(t, func() { nilUpdate.ApplyTo(existing) })
	assert.Equal(t, "Keep", existing.Title)
}
