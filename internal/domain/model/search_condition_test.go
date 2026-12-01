package model

import (
	"testing"
)

// TestQueryContext_HasUser 测试用户上下文检查
func TestQueryContext_HasUser(t *testing.T) {
	tests := []struct {
		name   string
		userID string
		want   bool
	}{
		{"empty user ID", "", false},
		{"UNUSED (anonymous)", "UNUSED", false},
		{"with user ID", "user-123", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := QueryContext{UserID: tt.userID}
			if got := ctx.HasUser(); got != tt.want {
				t.Errorf("HasUser() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestQueryContext_HasLibraryRestriction 测试图书馆限制检查
func TestQueryContext_HasLibraryRestriction(t *testing.T) {
	tests := []struct {
		name       string
		libraryIDs []string
		want       bool
	}{
		{"nil library IDs", nil, false},
		{"empty library IDs", []string{}, true},
		{"with library IDs", []string{"lib-1", "lib-2"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := QueryContext{LibraryIDs: tt.libraryIDs}
			if got := ctx.HasLibraryRestriction(); got != tt.want {
				t.Errorf("HasLibraryRestriction() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestNewQueryContext 测试创建查询上下文
func TestNewQueryContext(t *testing.T) {
	ageRestriction := &AgeRestriction{Age: 18, Restriction: "ALLOW_ONLY"}
	restrictions := ContentRestrictions{AgeRestriction: ageRestriction}
	libraryIDs := []string{"lib-1", "lib-2"}

	ctx := NewQueryContext("user-123", restrictions, libraryIDs)

	if ctx.UserID != "user-123" {
		t.Errorf("UserID = %v, want %v", ctx.UserID, "user-123")
	}
	if ctx.Restrictions.AgeRestriction == nil || ctx.Restrictions.AgeRestriction.Age != 18 {
		t.Errorf("AgeRestriction = %v, want Age=18", ctx.Restrictions.AgeRestriction)
	}
	if len(ctx.LibraryIDs) != 2 {
		t.Errorf("len(LibraryIDs) = %v, want 2", len(ctx.LibraryIDs))
	}
}

// TestEmptyQueryContext 测试创建空查询上下文
func TestEmptyQueryContext(t *testing.T) {
	ctx := EmptyQueryContext()

	if ctx.UserID != "" {
		t.Errorf("UserID = %v, want empty", ctx.UserID)
	}
	if ctx.Restrictions.AgeRestriction != nil {
		t.Errorf("AgeRestriction = %v, want nil", ctx.Restrictions.AgeRestriction)
	}
	if ctx.HasUser() {
		t.Error("HasUser() should be false for empty context")
	}
}

// TestAnonymousQueryContext 测试创建匿名查询上下文
func TestAnonymousQueryContext(t *testing.T) {
	ctx := AnonymousQueryContext()

	if ctx.UserID != "UNUSED" {
		t.Errorf("UserID = %v, want %v", ctx.UserID, "UNUSED")
	}
	if ctx.HasUser() {
		t.Error("HasUser() should be false for anonymous context")
	}
}
