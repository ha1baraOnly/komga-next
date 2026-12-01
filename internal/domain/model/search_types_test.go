package model

import "testing"

// TestAuthorMatch_HasName 测试作者匹配名称检查
func TestAuthorMatch_HasName(t *testing.T) {
	tests := []struct {
		name string
		m    AuthorMatch
		want bool
	}{
		{"nil name", AuthorMatch{Name: nil}, false},
		{"empty name", AuthorMatch{Name: stringPtr("")}, false},
		{"with name", AuthorMatch{Name: stringPtr("test author")}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.HasName(); got != tt.want {
				t.Errorf("HasName() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestAuthorMatch_HasRole 测试作者匹配角色检查
func TestAuthorMatch_HasRole(t *testing.T) {
	tests := []struct {
		name string
		m    AuthorMatch
		want bool
	}{
		{"nil role", AuthorMatch{Role: nil}, false},
		{"empty role", AuthorMatch{Role: stringPtr("")}, false},
		{"with role", AuthorMatch{Role: stringPtr("writer")}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.HasRole(); got != tt.want {
				t.Errorf("HasRole() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPosterMatch_HasType 测试封面匹配类型检查
func TestPosterMatch_HasType(t *testing.T) {
	tests := []struct {
		name string
		m    PosterMatch
		want bool
	}{
		{"nil type", PosterMatch{Type: nil}, false},
		{"with type", PosterMatch{Type: &dummyThumbnailType}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.HasType(); got != tt.want {
				t.Errorf("HasType() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPosterMatch_HasSelected 测试封面匹配选中状态检查
func TestPosterMatch_HasSelected(t *testing.T) {
	tests := []struct {
		name string
		m    PosterMatch
		want bool
	}{
		{"nil selected", PosterMatch{Selected: nil}, false},
		{"false selected", PosterMatch{Selected: boolPtr(false)}, true}, // 只要指定了值就返回 true
		{"true selected", PosterMatch{Selected: boolPtr(true)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.HasSelected(); got != tt.want {
				t.Errorf("HasSelected() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestGetMediaTypesForProfile 测试媒体类型获取
func TestGetMediaTypesForProfile(t *testing.T) {
	tests := []struct {
		name    string
		profile MediaProfile
		wantLen int
		want    []string
	}{
		{
			name:    "divina",
			profile: MediaProfileDivina,
			wantLen: 5,
			want:    []string{"application/zip", "application/x-rar-compressed", "application/x-rar-compressed; version=4", "application/x-rar-compressed; version=5", "application/x-7z-compressed"},
		},
		{
			name:    "pdf",
			profile: MediaProfilePDF,
			wantLen: 1,
			want:    []string{"application/pdf"},
		},
		{
			name:    "epub",
			profile: MediaProfileEPUB,
			wantLen: 1,
			want:    []string{"application/epub+zip"},
		},
		{
			name:    "unknown",
			profile: MediaProfile("unknown"),
			wantLen: 0,
			want:    nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetMediaTypesForProfile(tt.profile)
			if len(got) != tt.wantLen {
				t.Errorf("GetMediaTypesForProfile() len = %v, want %v", len(got), tt.wantLen)
			}
			if tt.want != nil && len(got) > 0 && got[0] != tt.want[0] {
				t.Errorf("GetMediaTypesForProfile() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Helper functions
func stringPtr(s string) *string {
	return &s
}

func boolPtr(b bool) *bool {
	return &b
}

// Dummy thumbnail type for testing
var dummyThumbnailType = ThumbnailType("USER_UPLOADED")
