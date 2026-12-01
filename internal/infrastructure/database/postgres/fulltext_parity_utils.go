package postgres

const (
	bookSearchDocumentJoin   = " JOIN book_search_document bsd ON bsd.book_id = b.id"
	seriesSearchDocumentJoin = " JOIN series_search_document ssd ON ssd.series_id = s.id"
)

// Multi-value relations must contribute one row per entity to count and page.
// ReadListJoin already collapses its canonical/legacy membership.
// MIN(number) keeps the earliest position for collection sorts.
func collapseMultiValueSearchJoins(joins []JoinClause) []JoinClause {
	result := make([]JoinClause, len(joins))
	copy(result, joins)
	for i := range result {
		switch result[i].Table {
		case collectionSeriesRelation:
			result[i].Table = `(SELECT collection_id, series_id, MIN(number) AS number
				FROM ` + collectionSeriesRelation + ` relation
				GROUP BY collection_id, series_id)`
		}
	}
	return result
}
