package media

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func epubFile(name string, size int64) model.MediaFile {
	return model.MediaFile{FileName: name, MediaType: "application/xhtml+xml", FileSize: size, SubType: model.MediaFileSubTypeEpubPage}
}

func TestComputeEpubPositions_ReflowableReadiumAlgorithm(t *testing.T) {
	files := []model.MediaFile{
		epubFile("text/ch1.xhtml", 2048), // 2 个位置
		epubFile("text/ch2.xhtml", 100),  // 1 个位置（min 1）
		{FileName: "images/cover.jpg", MediaType: "image/jpeg", FileSize: 9999, SubType: model.MediaFileSubTypeEpubAsset}, // 非 spine 资源不参与
		epubFile("text/ch3.xhtml", 3072), // 3 个位置
	}

	positions := computeEpubPositions(files, false)
	require.Len(t, positions, 6, "2+1+3 个位置")

	// 全局 position 从 1 递增
	for i, locator := range positions {
		require.NotNil(t, locator.Locations)
		require.NotNil(t, locator.Locations.Position)
		assert.Equal(t, i+1, *locator.Locations.Position)
	}

	// ch1 两个位置 progression 0 / 0.5
	assert.Equal(t, 0.0, *positions[0].Locations.Progression)
	assert.Equal(t, 0.5, *positions[1].Locations.Progression)
	assert.Equal(t, "text/ch1.xhtml", positions[1].Href)

	// ch2 单位置 progression 0
	assert.Equal(t, 0.0, *positions[2].Locations.Progression)
	assert.Equal(t, "text/ch2.xhtml", positions[2].Href)

	// totalProgression = position / total
	assert.InDelta(t, 1.0/6.0, *positions[0].Locations.TotalProgression, 1e-9)
	assert.InDelta(t, 1.0, *positions[5].Locations.TotalProgression, 1e-9)

	// type 保留资源 media type
	assert.Equal(t, "application/xhtml+xml", positions[0].Type)
	assert.Equal(t, "kobo.1.1", positions[0].KoboSpan, "资源首位置沿用上游默认 koboSpan")
	assert.Empty(t, positions[1].KoboSpan, "无 KEPUB 转换时后续位置不伪造 span")
	assert.Equal(t, "kobo.1.1", positions[2].KoboSpan, "单位置资源也使用默认 koboSpan")
}

func TestComputeEpubPositions_FixedLayout(t *testing.T) {
	files := []model.MediaFile{
		epubFile("text/p1.xhtml", 5000),
		epubFile("text/p2.xhtml", 8000),
	}

	positions := computeEpubPositions(files, true)
	require.Len(t, positions, 2, "fixed-layout 每资源 1 个位置，与文件大小无关")
	for _, locator := range positions {
		assert.Equal(t, 0.0, *locator.Locations.Progression)
		assert.Equal(t, "kobo.1.1", locator.KoboSpan)
	}
	assert.Equal(t, 1, *positions[0].Locations.Position)
	assert.Equal(t, 2, *positions[1].Locations.Position)
	assert.InDelta(t, 0.5, *positions[0].Locations.TotalProgression, 1e-9)
	assert.InDelta(t, 1.0, *positions[1].Locations.TotalProgression, 1e-9)
}

func TestComputeEpubPositions_EmptyAndZeroSize(t *testing.T) {
	assert.Nil(t, computeEpubPositions(nil, false))
	assert.Nil(t, computeEpubPositions([]model.MediaFile{
		{FileName: "images/x.jpg", SubType: model.MediaFileSubTypeEpubAsset},
	}, false))

	// 零尺寸资源仍产出 1 个位置（max(1, ...)）
	positions := computeEpubPositions([]model.MediaFile{epubFile("text/empty.xhtml", 0)}, false)
	require.Len(t, positions, 1)
}

func TestComputeEpubPositionsWithNativeKoboSpans(t *testing.T) {
	files := []model.MediaFile{epubFile("text/ch1.xhtml", 4096)}
	spans := map[string][]koboSpanPosition{
		"text/ch1.xhtml": {
			{ID: "kobo.1.1", Progression: 0.02},
			{ID: "kobo.1.2", Progression: 0.32},
			{ID: "kobo.1.3", Progression: 0.62},
		},
	}
	positions := computeEpubPositionsWithKoboSpans(files, false, spans)
	require.Len(t, positions, 4)
	assert.Equal(t, "kobo.1.1", positions[0].KoboSpan, "first position keeps upstream default")
	assert.Equal(t, "kobo.1.2", positions[1].KoboSpan, "progression 0.25 maps to nearest native span")
	assert.Equal(t, "kobo.1.3", positions[2].KoboSpan, "progression 0.5 maps to nearest native span")
	assert.Equal(t, "kobo.1.3", positions[3].KoboSpan, "last bucket maps to nearest available span")
}
