package postgres

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
)

// TestBuildPosterCondition_SelectedTrue 测试 selected = true 的情况
func TestBuildPosterCondition_SelectedTrue(t *testing.T) {
	builder := NewBookQueryBuilder("user1")
	selected := true
	cond := &model.PosterCondition{
		Operator: model.EqualityOp[model.PosterMatch]{
			Operator: model.OpIs,
			Value: model.PosterMatch{
				Selected: &selected,
			},
		},
	}

	sql, args := builder.buildPosterCondition(cond)

	assert.Equal(t, "EXISTS (SELECT 1 FROM thumbnail_book tb WHERE tb.book_id = b.id AND tb.selected = true)", sql)
	assert.Empty(t, args)
}

// TestBuildPosterCondition_SelectedFalse 测试 selected = false 的情况
func TestBuildPosterCondition_SelectedFalse(t *testing.T) {
	builder := NewBookQueryBuilder("user1")
	selected := false
	cond := &model.PosterCondition{
		Operator: model.EqualityOp[model.PosterMatch]{
			Operator: model.OpIs,
			Value: model.PosterMatch{
				Selected: &selected,
			},
		},
	}

	sql, args := builder.buildPosterCondition(cond)

	// 修复后应该包含 tb.selected = false
	assert.Equal(t, "EXISTS (SELECT 1 FROM thumbnail_book tb WHERE tb.book_id = b.id AND tb.selected = false)", sql)
	assert.Empty(t, args)
}

// TestBuildPosterCondition_IsNotSelectedTrue 测试 IsNot(selected = true) 的情况
// 这是用户报告的 bug 场景
func TestBuildPosterCondition_IsNotSelectedTrue(t *testing.T) {
	builder := NewBookQueryBuilder("user1")
	selected := true
	cond := &model.PosterCondition{
		Operator: model.EqualityOp[model.PosterMatch]{
			Operator: model.OpIsNot,
			Value: model.PosterMatch{
				Selected: &selected,
			},
		},
	}

	sql, args := builder.buildPosterCondition(cond)

	// 应该生成 NOT EXISTS ... AND tb.selected = true
	// 这会返回没有选中封面的书籍
	assert.Equal(t, "NOT EXISTS (SELECT 1 FROM thumbnail_book tb WHERE tb.book_id = b.id AND tb.selected = true)", sql)
	assert.Empty(t, args)
}

// TestBuildPosterCondition_EmptyMatch 测试空 PosterMatch 的情况
// 对应 Komga: empty PosterMatch does not apply any condition
func TestBuildPosterCondition_EmptyMatch(t *testing.T) {
	builder := NewBookQueryBuilder("user1")
	cond := &model.PosterCondition{
		Operator: model.EqualityOp[model.PosterMatch]{
			Operator: model.OpIs,
			Value:    model.PosterMatch{}, // 空条件
		},
	}

	sql, args := builder.buildPosterCondition(cond)

	// 修复后应该返回空条件（不过滤）
	assert.Equal(t, "", sql)
	assert.Empty(t, args)
}

// TestBuildPosterCondition_WithType 测试带 type 的情况
func TestBuildPosterCondition_WithType(t *testing.T) {
	builder := NewBookQueryBuilder("user1")
	thumbnailType := model.ThumbnailTypeGenerated
	cond := &model.PosterCondition{
		Operator: model.EqualityOp[model.PosterMatch]{
			Operator: model.OpIs,
			Value: model.PosterMatch{
				Type: &thumbnailType,
			},
		},
	}

	sql, args := builder.buildPosterCondition(cond)

	assert.Equal(t, "EXISTS (SELECT 1 FROM thumbnail_book tb WHERE tb.book_id = b.id AND tb.type = ?)", sql)
	assert.Equal(t, []interface{}{string(model.ThumbnailTypeGenerated)}, args)
}

// TestBuildPosterCondition_TypeAndSelected 测试同时指定 type 和 selected 的情况
func TestBuildPosterCondition_TypeAndSelected(t *testing.T) {
	builder := NewBookQueryBuilder("user1")
	thumbnailType := model.ThumbnailTypeGenerated
	selected := false
	cond := &model.PosterCondition{
		Operator: model.EqualityOp[model.PosterMatch]{
			Operator: model.OpIs,
			Value: model.PosterMatch{
				Type:     &thumbnailType,
				Selected: &selected,
			},
		},
	}

	sql, args := builder.buildPosterCondition(cond)

	assert.Equal(t, "EXISTS (SELECT 1 FROM thumbnail_book tb WHERE tb.book_id = b.id AND tb.type = ? AND tb.selected = false)", sql)
	assert.Equal(t, []interface{}{string(model.ThumbnailTypeGenerated)}, args)
}
