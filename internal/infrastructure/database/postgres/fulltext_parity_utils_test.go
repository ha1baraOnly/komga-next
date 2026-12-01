package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCollapseMultiValueSearchJoins(t *testing.T) {
	readList := ReadListJoin{ReadListID: "list-1"}.BuildJoinClause("b")
	collection := CollectionJoin{CollectionID: "collection-1"}.BuildJoinClause("s")
	other := SeriesMetadataJoin{}.BuildJoinClause("s")
	joins := []JoinClause{readList, collection, other}

	collapsed := collapseMultiValueSearchJoins(joins)
	assert.Equal(t, readList, collapsed[0])
	assert.Contains(t, collapsed[0].Table, "MIN(member.number) AS number")
	assert.Contains(t, collapsed[0].Table, "WITH ORDINALITY")
	assert.Contains(t, collapsed[1].Table, "MIN(number) AS number")
	assert.Contains(t, collapsed[1].Table, "GROUP BY collection_id, series_id")
	assert.Contains(t, collapsed[1].Table, "WITH ORDINALITY")
	assert.Equal(t, other, collapsed[2])
	assert.Equal(t, readList, joins[0])
	assert.Equal(t, collectionSeriesRelation, joins[1].Table)
}
