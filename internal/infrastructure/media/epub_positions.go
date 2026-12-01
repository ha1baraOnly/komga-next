package media

import (
	"math"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// computeEpubPositions 按上游 Readium 算法从 spine 阅读顺序计算 EPUB 位置表。
//
// 对齐上游 EpubExtractor.computePositions：
//   - fixed-layout：每个资源 1 个位置，progression=0
//   - reflowable：每 1024 字节 1 个位置（至少 1 个），progression=p/count（资源内）
//   - position 为全局递增序号，totalProgression=position/totalPositions
//
// Native KEPUB resources use their embedded koboSpan IDs for nearest-position mapping.
// Standard EPUBs retain the Readium fallback; external kepubify conversion is not invoked here.
type koboSpanPosition struct {
	ID          string
	Progression float64
}

func computeEpubPositions(files []model.MediaFile, isFixedLayout bool) model.R2Locators {
	return computeEpubPositionsWithKoboSpans(files, isFixedLayout, nil)
}

func computeEpubPositionsWithKoboSpans(files []model.MediaFile, isFixedLayout bool, spanPositions map[string][]koboSpanPosition) model.R2Locators {
	readingOrder := make([]model.MediaFile, 0, len(files))
	for _, file := range files {
		if strings.EqualFold(file.SubType, model.MediaFileSubTypeEpubPage) {
			readingOrder = append(readingOrder, file)
		}
	}
	if len(readingOrder) == 0 {
		return nil
	}

	positions := make(model.R2Locators, 0, len(readingOrder))
	startPosition := 1
	mediaType := func(file model.MediaFile) string {
		if file.MediaType == "" {
			return "application/octet-stream"
		}
		return file.MediaType
	}

	if isFixedLayout {
		for _, file := range readingOrder {
			progression := float64(0)
			position := startPosition
			positions = append(positions, model.R2Locator{
				Href:     file.FileName,
				Type:     mediaType(file),
				KoboSpan: "kobo.1.1",
				Locations: &model.R2LocatorLocations{
					Progression: &progression,
					Position:    &position,
				},
			})
			startPosition++
		}
	} else {
		for _, file := range readingOrder {
			positionCount := max(1, int(math.Ceil(float64(file.FileSize)/1024.0)))
			for p := 0; p < positionCount; p++ {
				progression := float64(p) / float64(positionCount)
				position := startPosition
				koboSpan := ""
				if positionCount == 1 || p == 0 {
					koboSpan = "kobo.1.1"
				} else if spans := spanPositions[file.FileName]; len(spans) > 0 {
					koboSpan = nearestKoboSpan(spans, progression)
				}
				positions = append(positions, model.R2Locator{
					Href:     file.FileName,
					Type:     mediaType(file),
					KoboSpan: koboSpan,
					Locations: &model.R2LocatorLocations{
						Progression: &progression,
						Position:    &position,
					},
				})
				startPosition++
			}
		}
	}

	total := float64(len(positions))
	for i := range positions {
		if positions[i].Locations == nil || positions[i].Locations.Position == nil {
			continue
		}
		totalProgression := float64(*positions[i].Locations.Position) / total
		positions[i].Locations.TotalProgression = &totalProgression
	}
	return positions
}

func nearestKoboSpan(spans []koboSpanPosition, progression float64) string {
	bestID := ""
	bestDistance := math.MaxFloat64
	for _, span := range spans {
		distance := math.Abs(span.Progression - progression)
		if distance < bestDistance {
			bestDistance = distance
			bestID = span.ID
		}
	}
	return bestID
}
