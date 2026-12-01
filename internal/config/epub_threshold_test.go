package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadGlobalConfigEpubThreshold(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        int
		invalid     bool
	}{
		{"default", "", 15, false},
		{"zero", "0", 0, false},
		{"custom", "3", 3, false},
		{"negative", "-1", 0, true},
		{"malformed", "abc", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("EPUB_DIVINA_LETTER_COUNT_THRESHOLD", tc.value)
			var cfg Config
			err := loadGlobalConfig(&cfg)
			if tc.invalid {
				require.ErrorContains(t, err, "EPUB_DIVINA_LETTER_COUNT_THRESHOLD")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, cfg.EpubDivinaLetterCountThreshold)
		})
	}
}
