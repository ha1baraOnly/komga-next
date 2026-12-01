package postgres

import (
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/assert"
)

func TestBookDtoRepository_ConditionToSQL_PosterIsNotSelected(t *testing.T) {
	repo := &BookDtoRepository{}

	cond := model.SearchCondition{
		Type:     model.SearchConditionPoster,
		Operator: model.SearchOperatorIsNot,
		Value: map[string]any{
			"selected": true,
		},
	}

	sql, args := repo.conditionToSQL(cond, "")

	assert.Equal(t, "NOT EXISTS (SELECT 1 FROM thumbnail_book tb WHERE tb.book_id = b.id AND tb.selected = true)", sql)
	assert.Empty(t, args)
}

func TestBookDtoRepository_ConditionToSQL_NumberSortGreaterThan(t *testing.T) {
	repo := &BookDtoRepository{}

	cond := model.SearchCondition{
		Type:     model.SearchConditionNumberSort,
		Operator: model.SearchOperatorGreaterThan,
		Value:    float32(7.25),
	}

	sql, args := repo.conditionToSQL(cond, "")

	assert.Equal(t, "bm.number_sort > ?", sql)
	assert.Equal(t, []interface{}{float32(7.25)}, args)
}
