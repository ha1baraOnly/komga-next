package metadata

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
)

func TestMylarProvider_ApplyToSeriesMetadata_AgeRating(t *testing.T) {
	provider := NewMylarProvider()

	tests := []struct {
		name          string
		mylarRating   string
		lock          bool
		initialRating *int
		expected      *int
	}{
		{"All", "All", false, nil, intPtr(0)},
		{"9+", "9+", false, nil, intPtr(9)},
		{"12+", "12+", false, nil, intPtr(12)},
		{"15+", "15+", false, nil, intPtr(15)},
		{"17+", "17+", false, nil, intPtr(17)},
		{"Adult", "Adult", false, nil, intPtr(18)},
		{"Unknown", "Unknown", false, nil, nil},
		{"Empty", "", false, nil, nil},
		{"Locked", "18+", true, nil, nil},
		{"Locked with value", "Adult", true, intPtr(10), intPtr(10)},
		{"Overwrite", "Adult", false, intPtr(10), intPtr(18)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mylar := &model.MylarSeriesMetadata{
				AgeRating: tt.mylarRating,
			}
			meta := &model.SeriesMetadata{
				AgeRating:     tt.initialRating,
				AgeRatingLock: tt.lock,
			}

			provider.ApplyToSeriesMetadata(mylar, meta)

			if tt.expected == nil {
				assert.Nil(t, meta.AgeRating)
			} else {
				assert.NotNil(t, meta.AgeRating)
				assert.Equal(t, *tt.expected, *meta.AgeRating)
			}
		})
	}
}

func intPtr(i int) *int {
	return &i
}
