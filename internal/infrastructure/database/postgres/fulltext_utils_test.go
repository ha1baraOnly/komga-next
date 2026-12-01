package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================
// FullTextSearchBuilder 测试
// ============================================================

func TestNewFullTextSearchBuilder(t *testing.T) {
	builder := NewFullTextSearchBuilder()
	require.NotNil(t, builder)
}

func TestBuildSimpleSearch(t *testing.T) {
	builder := NewFullTextSearchBuilder()
	builder.config.Mode = FullTextSearchModeSimple

	tests := []struct {
		name          string
		searchTerm    string
		columns       map[string]string
		wantCondition string
		altConditions []string
		wantArgsCount int
		wantNeedsJoin bool
	}{
		{
			name:          "single column",
			searchTerm:    "manga",
			columns:       map[string]string{"title": "bm.title"},
			wantCondition: "(LOWER(bm.title) LIKE ?)",
			wantArgsCount: 1,
			wantNeedsJoin: false,
		},
		{
			name:       "multiple columns",
			searchTerm: "action",
			columns:    map[string]string{"title": "bm.title", "summary": "bm.summary"},
			altConditions: []string{
				"(LOWER(bm.title) LIKE ? OR LOWER(bm.summary) LIKE ?)",
				"(LOWER(bm.summary) LIKE ? OR LOWER(bm.title) LIKE ?)",
			},
			wantArgsCount: 2,
			wantNeedsJoin: false,
		},
		{
			name:          "empty search term",
			searchTerm:    "",
			columns:       map[string]string{"title": "bm.title"},
			wantArgsCount: 0,
			wantNeedsJoin: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			condition, args, needsJoin := builder.Build(tt.searchTerm, tt.columns)

			if tt.searchTerm == "" {
				assert.Empty(t, condition)
				assert.Empty(t, args)
				assert.False(t, needsJoin)
			} else {
				if len(tt.altConditions) > 0 {
					assert.Contains(t, tt.altConditions, condition)
				} else {
					assert.Equal(t, tt.wantCondition, condition)
				}
				assert.Len(t, args, tt.wantArgsCount)
				assert.Equal(t, tt.wantNeedsJoin, needsJoin)
			}
		})
	}
}

func TestBuildPostgresSearch(t *testing.T) {
	builder := NewFullTextSearchBuilder()
	builder.config.Mode = FullTextSearchModePostgres

	tests := []struct {
		name          string
		searchTerm    string
		columns       map[string]string
		wantContains  string
		wantArgsCount int
	}{
		{
			name:          "single column",
			searchTerm:    "manga",
			columns:       map[string]string{"title": "bm.title"},
			wantContains:  "ts_match",
			wantArgsCount: 1,
		},
		{
			name:          "multiple columns",
			searchTerm:    "action hero",
			columns:       map[string]string{"title": "bm.title", "summary": "bm.summary"},
			wantContains:  "||",
			wantArgsCount: 1,
		},
		{
			name:          "empty search term",
			searchTerm:    "",
			columns:       map[string]string{"title": "bm.title"},
			wantArgsCount: 0,
		},
		{
			name:          "short words filtered",
			searchTerm:    "a b c",
			columns:       map[string]string{"title": "bm.title"},
			wantArgsCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			condition, args, _ := builder.Build(tt.searchTerm, tt.columns)

			if tt.searchTerm == "" || len(tt.columns) == 0 {
				assert.Empty(t, condition)
				assert.Empty(t, args)
			} else {
				assert.Contains(t, condition, tt.wantContains)
				assert.Len(t, args, tt.wantArgsCount)
			}
		})
	}
}

func TestParseSearchTerm(t *testing.T) {
	builder := NewFullTextSearchBuilder()
	builder.config.MinWordLength = 2

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "single word",
			input:    "manga",
			expected: "manga",
		},
		{
			name:     "multiple words",
			input:    "action manga",
			expected: "action & manga",
		},
		{
			name:     "with punctuation",
			input:    "action, manga!",
			expected: "action & manga",
		},
		{
			name:     "short words filtered",
			input:    "a b manga",
			expected: "manga",
		},
		{
			name:     "empty",
			input:    "",
			expected: "",
		},
		{
			name:     "only short words",
			input:    "a b c",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := builder.parseSearchTerm(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestTokenize(t *testing.T) {
	builder := NewFullTextSearchBuilder()
	builder.config.MinWordLength = 3

	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "simple words",
			input:    "hello world",
			expected: []string{"hello", "world"},
		},
		{
			name:     "with punctuation",
			input:    "hello, world! test",
			expected: []string{"hello", "world", "test"},
		},
		{
			name:     "mixed case",
			input:    "Hello WORLD",
			expected: []string{"hello", "world"},
		},
		{
			name:     "numbers",
			input:    "test123 abc",
			expected: []string{"test123", "abc"},
		},
		{
			name:     "short words filtered",
			input:    "a bb test",
			expected: []string{"test"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := builder.tokenize(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// ============================================================
// 便捷函数测试
// ============================================================

func TestBuildBookFullTextSearch(t *testing.T) {
	tests := []struct {
		name         string
		searchTerm   string
		wantNotEmpty bool
	}{
		{
			name:         "valid term",
			searchTerm:   "manga",
			wantNotEmpty: true,
		},
		{
			name:         "empty term",
			searchTerm:   "",
			wantNotEmpty: false,
		},
		{
			name:         "short term",
			searchTerm:   "a",
			wantNotEmpty: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			condition, args, hasResult := BuildBookFullTextSearch(tt.searchTerm)

			if tt.wantNotEmpty {
				assert.True(t, hasResult)
				assert.NotEmpty(t, condition)
				assert.NotEmpty(t, args)
			} else {
				assert.False(t, hasResult)
				assert.Empty(t, condition)
				assert.Empty(t, args)
			}
		})
	}
}

func TestBuildSeriesFullTextSearch(t *testing.T) {
	tests := []struct {
		name         string
		searchTerm   string
		wantNotEmpty bool
	}{
		{
			name:         "valid term",
			searchTerm:   "adventure",
			wantNotEmpty: true,
		},
		{
			name:         "empty term",
			searchTerm:   "",
			wantNotEmpty: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			condition, args, hasResult := BuildSeriesFullTextSearch(tt.searchTerm)

			if tt.wantNotEmpty {
				assert.True(t, hasResult)
				assert.NotEmpty(t, condition)
				assert.NotEmpty(t, args)
			} else {
				assert.False(t, hasResult)
				assert.Empty(t, condition)
				assert.Empty(t, args)
			}
		})
	}
}

func TestFullTextSearchExists(t *testing.T) {
	tests := []struct {
		name     string
		term     string
		expected bool
	}{
		{"valid term", "manga", true},
		{"empty term", "", false},
		{"only short words", "a b c", false},
		{"mixed length", "a test", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FullTextSearchExists(tt.term)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// ============================================================
// 配置测试
// ============================================================

func TestWithConfig(t *testing.T) {
	builder := NewFullTextSearchBuilder()
	config := DefaultFullTextSearchConfig()
	config.Mode = FullTextSearchModeExtended
	config.MinWordLength = 3

	result := builder.WithConfig(config)

	assert.Equal(t, config.Mode, result.config.Mode)
	assert.Equal(t, 3, result.config.MinWordLength)
}

func TestDefaultFullTextSearchConfig(t *testing.T) {
	config := DefaultFullTextSearchConfig()

	assert.Equal(t, FullTextSearchModePostgres, config.Mode)
	assert.Equal(t, 2, config.MinWordLength)
	assert.True(t, config.UseRanking)
	assert.False(t, config.Highlight)
	assert.Equal(t, 1.0, config.RankWeight)
	assert.Equal(t, 0.5, config.SummaryWeight)
}
