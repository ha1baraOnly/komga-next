package sidecar

import (
	"regexp"
	"testing"
)

func TestSidecarType(t *testing.T) {
	tests := []struct {
		name     string
		stype    SidecarType
		expected string
	}{
		{"Artwork type", SidecarTypeArtwork, "ARTWORK"},
		{"Metadata type", SidecarTypeMetadata, "METADATA"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.stype) != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, tt.stype)
			}
		})
	}
}

// MockSidecarBookConsumer 模拟的书籍边车消费者
type MockSidecarBookConsumer struct {
	sidecarType SidecarType
	prefilters  []*regexp.Regexp
	matchFunc   func(basename, sidecar string) bool
}

func (m *MockSidecarBookConsumer) GetSidecarBookType() SidecarType {
	return m.sidecarType
}

func (m *MockSidecarBookConsumer) GetSidecarBookPrefilter() []*regexp.Regexp {
	return m.prefilters
}

func (m *MockSidecarBookConsumer) IsSidecarBookMatch(basename, sidecar string) bool {
	if m.matchFunc != nil {
		return m.matchFunc(basename, sidecar)
	}
	return false
}

// Verify MockSidecarBookConsumer implements SidecarBookConsumer
var _ SidecarBookConsumer = (*MockSidecarBookConsumer)(nil)

// MockSidecarSeriesConsumer 模拟的系列边车消费者
type MockSidecarSeriesConsumer struct {
	sidecarType SidecarType
	filenames   []string
}

func (m *MockSidecarSeriesConsumer) GetSidecarSeriesType() SidecarType {
	return m.sidecarType
}

func (m *MockSidecarSeriesConsumer) GetSidecarSeriesFilenames() []string {
	return m.filenames
}

// Verify MockSidecarSeriesConsumer implements SidecarSeriesConsumer
var _ SidecarSeriesConsumer = (*MockSidecarSeriesConsumer)(nil)

func TestMockSidecarBookConsumer(t *testing.T) {
	t.Run("GetSidecarBookType", func(t *testing.T) {
		consumer := &MockSidecarBookConsumer{
			sidecarType: SidecarTypeArtwork,
		}
		if consumer.GetSidecarBookType() != SidecarTypeArtwork {
			t.Error("expected SidecarTypeArtwork")
		}
	})

	t.Run("GetSidecarBookPrefilter", func(t *testing.T) {
		patterns := []*regexp.Regexp{
			regexp.MustCompile(`(?i).*\.jpg$`),
			regexp.MustCompile(`(?i).*\.png$`),
		}
		consumer := &MockSidecarBookConsumer{
			prefilters: patterns,
		}
		result := consumer.GetSidecarBookPrefilter()
		if len(result) != 2 {
			t.Errorf("expected 2 patterns, got %d", len(result))
		}
	})

	t.Run("IsSidecarBookMatch", func(t *testing.T) {
		consumer := &MockSidecarBookConsumer{
			matchFunc: func(basename, sidecar string) bool {
				return basename == "book1" && sidecar == "book1.jpg"
			},
		}
		if !consumer.IsSidecarBookMatch("book1", "book1.jpg") {
			t.Error("expected match for book1 and book1.jpg")
		}
		if consumer.IsSidecarBookMatch("book1", "book2.jpg") {
			t.Error("expected no match for book1 and book2.jpg")
		}
	})
}

func TestMockSidecarSeriesConsumer(t *testing.T) {
	t.Run("GetSidecarSeriesType", func(t *testing.T) {
		consumer := &MockSidecarSeriesConsumer{
			sidecarType: SidecarTypeMetadata,
		}
		if consumer.GetSidecarSeriesType() != SidecarTypeMetadata {
			t.Error("expected SidecarTypeMetadata")
		}
	})

	t.Run("GetSidecarSeriesFilenames", func(t *testing.T) {
		filenames := []string{"series.json", "cover.jpg"}
		consumer := &MockSidecarSeriesConsumer{
			filenames: filenames,
		}
		result := consumer.GetSidecarSeriesFilenames()
		if len(result) != 2 {
			t.Errorf("expected 2 filenames, got %d", len(result))
		}
		if result[0] != "series.json" {
			t.Errorf("expected series.json, got %s", result[0])
		}
	})
}
