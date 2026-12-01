package postgres

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================
// SortBuilder 测试
// ============================================================

func TestNewSortBuilder(t *testing.T) {
	builder := NewSortBuilder()
	require.NotNil(t, builder)
}

func TestBuildBookOrderBy_EmptySort(t *testing.T) {
	builder := NewSortBuilder()
	result := builder.BuildBookOrderBy([]model.Sort{}, false)
	assert.Equal(t, " ORDER BY COALESCE(bm.number_sort, b.number), LOWER(unaccent(COALESCE(b.name, ''))) ASC", result)
}

func TestBuildBookOrderBy_SingleField(t *testing.T) {
	builder := NewSortBuilder()

	tests := []struct {
		name     string
		sorts    []model.Sort
		expected string
	}{
		{
			name:     "title ascending",
			sorts:    []model.Sort{{Property: "title", Direction: "ASC"}},
			expected: " ORDER BY LOWER(unaccent(COALESCE(bm.title, ''))) ASC",
		},
		{
			name:     "title descending",
			sorts:    []model.Sort{{Property: "title", Direction: "DESC"}},
			expected: " ORDER BY LOWER(unaccent(COALESCE(bm.title, ''))) DESC",
		},
		{
			name:     "numberSort ascending",
			sorts:    []model.Sort{{Property: "numberSort", Direction: "ASC"}},
			expected: " ORDER BY COALESCE(bm.number_sort, b.number) ASC",
		},
		{
			name:     "fileSize descending",
			sorts:    []model.Sort{{Property: "fileSize", Direction: "DESC"}},
			expected: " ORDER BY b.file_size DESC",
		},
		{
			name:     "fileHash ascending",
			sorts:    []model.Sort{{Property: "fileHash", Direction: "ASC"}},
			expected: " ORDER BY b.file_hash ASC",
		},
		{
			name:     "metadata path",
			sorts:    []model.Sort{{Property: "metadata.title", Direction: "ASC"}},
			expected: " ORDER BY LOWER(unaccent(COALESCE(bm.title, ''))) ASC",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := builder.BuildBookOrderBy(tt.sorts, false)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestBuildBookOrderBy_MultipleFields(t *testing.T) {
	builder := NewSortBuilder()
	result := builder.BuildBookOrderBy([]model.Sort{
		{Property: "fileSize", Direction: "DESC"},
		{Property: "title", Direction: "ASC"},
	}, false)
	assert.Equal(t, " ORDER BY b.file_size DESC, LOWER(unaccent(COALESCE(bm.title, ''))) ASC", result)
}

func TestBuildBookOrderBy_UnknownField(t *testing.T) {
	builder := NewSortBuilder()
	result := builder.BuildBookOrderBy([]model.Sort{
		{Property: "unknown_field", Direction: "ASC"},
	}, false)
	// Unknown fields should be skipped, using default
	assert.Equal(t, " ORDER BY COALESCE(bm.number_sort, b.number), LOWER(unaccent(COALESCE(b.name, ''))) ASC", result)
}

func TestBuildSeriesOrderBy_EmptySort(t *testing.T) {
	builder := NewSortBuilder()
	result := builder.BuildSeriesOrderBy([]model.Sort{})
	assert.Equal(t, " ORDER BY LOWER(unaccent(COALESCE(COALESCE(NULLIF(sm.title_sort, ''), s.name), ''))), LOWER(unaccent(COALESCE(s.name, ''))) ASC", result)
}

func TestBuildSeriesOrderBy_SingleField(t *testing.T) {
	builder := NewSortBuilder()

	tests := []struct {
		name     string
		sorts    []model.Sort
		expected string
	}{
		{
			name:     "title ascending",
			sorts:    []model.Sort{{Property: "title", Direction: "ASC"}},
			expected: " ORDER BY LOWER(unaccent(COALESCE(COALESCE(NULLIF(sm.title_sort, ''), s.name), ''))) ASC",
		},
		{
			name:     "bookCount descending",
			sorts:    []model.Sort{{Property: "bookCount", Direction: "DESC"}},
			expected: " ORDER BY s.book_count DESC",
		},
		{
			name:     "updatedAt ascending",
			sorts:    []model.Sort{{Property: "updatedAt", Direction: "ASC"}},
			expected: " ORDER BY s.updated_at ASC",
		},
		{
			name:     "metadata path",
			sorts:    []model.Sort{{Property: "metadata.title", Direction: "ASC"}},
			expected: " ORDER BY LOWER(unaccent(COALESCE(COALESCE(NULLIF(sm.title_sort, ''), s.name), ''))) ASC",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := builder.BuildSeriesOrderBy(tt.sorts)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestBuildSeriesOrderBy_MultipleFields(t *testing.T) {
	builder := NewSortBuilder()
	result := builder.BuildSeriesOrderBy([]model.Sort{
		{Property: "bookCount", Direction: "DESC"},
		{Property: "updatedAt", Direction: "DESC"},
	})
	assert.Equal(t, " ORDER BY s.book_count DESC, s.updated_at DESC", result)
}

func TestGetRequiredJoinsForBookSort_EmptySort(t *testing.T) {
	builder := NewSortBuilder()
	joins := builder.GetRequiredJoinsForBookSort([]model.Sort{})
	require.Len(t, joins, 1)
	assert.Equal(t, "book_metadata", joins[0].TableName())
}

func TestGetRequiredJoinsForBookSort_MediaSort(t *testing.T) {
	builder := NewSortBuilder()
	joins := builder.GetRequiredJoinsForBookSort([]model.Sort{
		{Property: "mediaType", Direction: "ASC"},
	})
	require.Len(t, joins, 1)
	assert.Equal(t, "media", joins[0].TableName())
}

func TestGetRequiredJoinsForBookSort_MultipleTables(t *testing.T) {
	builder := NewSortBuilder()
	joins := builder.GetRequiredJoinsForBookSort([]model.Sort{
		{Property: "title", Direction: "ASC"},     // needs book_metadata
		{Property: "mediaType", Direction: "ASC"}, // needs media
	})
	require.Len(t, joins, 2)
	// Check both required joins are present
	tables := make(map[string]bool)
	for _, j := range joins {
		tables[j.TableName()] = true
	}
	assert.True(t, tables["book_metadata"])
	assert.True(t, tables["media"])
}

func TestGetRequiredJoinsForSeriesSort_EmptySort(t *testing.T) {
	builder := NewSortBuilder()
	joins := builder.GetRequiredJoinsForSeriesSort([]model.Sort{})
	require.Len(t, joins, 1)
	assert.Equal(t, "series_metadata", joins[0].TableName())
}

// ============================================================
// 特殊排序测试 (SB10)
// ============================================================

func TestIsRandomSort(t *testing.T) {
	tests := []struct {
		name  string
		sorts []model.Sort
		want  bool
	}{
		{
			name:  "random sort",
			sorts: []model.Sort{{Property: "random", Direction: "ASC"}},
			want:  true,
		},
		{
			name:  "Random sort (case insensitive)",
			sorts: []model.Sort{{Property: "Random", Direction: "ASC"}},
			want:  true,
		},
		{
			name:  "non-random sort",
			sorts: []model.Sort{{Property: "title", Direction: "ASC"}},
			want:  false,
		},
		{
			name:  "empty sorts",
			sorts: []model.Sort{},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, IsRandomSort(tt.sorts))
		})
	}
}

func TestBuildRandomOrderBy(t *testing.T) {
	tests := []struct {
		name     string
		seed     string
		expected string
	}{
		{
			name:     "with seed",
			seed:     "user123",
			expected: " ORDER BY md5('user123' || b.id) ASC",
		},
		{
			name:     "without seed",
			seed:     "",
			expected: " ORDER BY random() ASC",
		},
		{
			name:     "escape quote in seed",
			seed:     "user'123",
			expected: " ORDER BY md5('user''123' || b.id) ASC",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := BuildRandomOrderBy(tt.seed)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestBuildRelevanceOrderBy(t *testing.T) {
	tests := []struct {
		name       string
		searchTerm string
		useSeries  bool
		wantEmpty  bool
	}{
		{
			name:       "with search term for book",
			searchTerm: "test search",
			useSeries:  false,
			wantEmpty:  false,
		},
		{
			name:       "with search term for series",
			searchTerm: "manga",
			useSeries:  true,
			wantEmpty:  false,
		},
		{
			name:       "empty search term",
			searchTerm: "",
			useSeries:  false,
			wantEmpty:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := BuildRelevanceOrderBy(tt.searchTerm, tt.useSeries)
			if tt.wantEmpty {
				assert.Empty(t, result)
			} else {
				assert.Contains(t, result, "ORDER BY")
				assert.Contains(t, result, "ts_rank")
			}
		})
	}
}

// ============================================================
// 字段白名单完整性测试
// ============================================================

func TestBookSortableFields_Completeness(t *testing.T) {
	// 确保所有预期的 Book 排序字段都存在
	expectedFields := []string{
		"name", "title", "numberSort", "number_sort",
		"releaseDate", "release_date", "fileSize", "file_size",
		"createdAt", "created_at", "updatedAt", "updated_at",
		"mediaType", "media_type", "pageCount", "page_count",
		"metadata.title", "metadata.numberSort", "metadata.releaseDate",
		"media.mediaType", "media.pageCount",
		"readProgress.readDate",
	}

	for _, field := range expectedFields {
		t.Run(field, func(t *testing.T) {
			_, ok := BookSortableFields[field]
			assert.True(t, ok, "Field %s should exist in BookSortableFields", field)
		})
	}
}

func TestSeriesSortableFields_Completeness(t *testing.T) {
	// 确保所有预期的 Series 排序字段都存在
	expectedFields := []string{
		"name", "title", "titleSort", "title_sort",
		"createdAt", "created_at", "updatedAt", "updated_at",
		"bookCount", "book_count", "lastModified", "fileModified",
		"metadata.title", "metadata.titleSort",
	}

	for _, field := range expectedFields {
		t.Run(field, func(t *testing.T) {
			_, ok := SeriesSortableFields[field]
			assert.True(t, ok, "Field %s should exist in SeriesSortableFields", field)
		})
	}
}
