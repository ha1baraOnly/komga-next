package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSeriesMetadataPatchApplyToNoOpAndLocks(t *testing.T) {
	age := 12
	count := 2
	current := &SeriesMetadata{
		Title:          "Original",
		TitleLock:      true,
		AgeRating:      &age,
		TotalBookCount: &count,
		Genres:         StringSlice{"Action"},
		Links:          WebLinks{{Label: "site", URL: "https://example.com"}},
	}
	patch := &SeriesMetadataPatch{
		Title:          ptrSeriesPatch("Ignored"),
		AgeRating:      ptrSeriesPatch(12),
		TotalBookCount: ptrSeriesPatch(2),
		Genres:         []string{"Action"},
		Links:          []WebLink{{Label: "site", URL: "https://example.com"}},
	}
	assert.False(t, patch.ApplyTo(current))
	assert.Equal(t, "Original", current.Title)
	assert.True(t, (&SeriesMetadataPatch{ClearAgeRating: true, Genres: []string{}}).ApplyTo(current))
	assert.Nil(t, current.AgeRating)
	assert.Empty(t, current.Genres)
	assert.False(t, (&SeriesMetadataPatch{ClearAgeRating: true, Genres: []string{}}).ApplyTo(current))
	assert.True(t, (&SeriesMetadataPatch{AgeRating: ptrSeriesPatch(15)}).ApplyTo(current))
	assert.Equal(t, 15, *current.AgeRating)
	current.AgeRatingLock = true
	assert.False(t, (&SeriesMetadataPatch{ClearAgeRating: true}).ApplyTo(current))
}

func ptrSeriesPatch[T any](value T) *T { return &value }
