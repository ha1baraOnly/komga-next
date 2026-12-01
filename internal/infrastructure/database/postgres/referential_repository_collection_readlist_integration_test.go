package postgres

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
)

func sortedAuthors(authors []model.Author) []model.Author {
	result := make([]model.Author, len(authors))
	copy(result, authors)
	sort.Slice(result, func(i, j int) bool {
		if result[i].Name == result[j].Name {
			return result[i].Role < result[j].Role
		}
		return result[i].Name < result[j].Name
	})
	return result
}

func TestReferentialRepository_CollectionAndReadListIntegration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db,
		dbinfra.TableReadListBook,
		dbinfra.TableReadList,
		dbinfra.TableBookMetadata,
		dbinfra.TableBookMetadataAggregationAuthor,
		dbinfra.TableBookMetadataAggregationTag,
		dbinfra.TableBookMetadataAggregation,
		dbinfra.TableSeriesMetadata,
		dbinfra.TableCollection,
		dbinfra.TableBook,
		dbinfra.TableSeries,
		dbinfra.TableLibrary,
	)

	ctx := context.Background()
	repo := NewReferentialRepository(db)
	now := time.Now().UTC().Truncate(time.Second)
	releaseS1 := now.AddDate(-1, 0, 0)
	releaseS2 := now.AddDate(-2, 0, 0)

	if _, err := db.ExecContext(ctx, `
		INSERT INTO library (id, name, created_at, updated_at)
		VALUES
			('lib-1', 'Library 1', $1, $1),
			('lib-2', 'Library 2', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert libraries failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO series (id, library_id, name, created_at, updated_at)
		VALUES
			('s-1', 'lib-1', 'Series One', $1, $1),
			('s-2', 'lib-2', 'Series Two', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert series failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO series_metadata (
			series_id, title, title_sort, status, reading_direction, summary, publisher,
			age_rating, language, total_book_count,
			genres, tags, sharing_labels, created_at, updated_at
		)
		VALUES
			($1, 'Series One', 'Series One', 'ENDED', 'LEFT_TO_RIGHT', 'summary-1', 'pub-a', 12, 'en', 10, $2, $3, $4, $5, $5),
			($6, 'Series Two', 'Series Two', 'ONGOING', 'LEFT_TO_RIGHT', 'summary-2', 'pub-b', 20, 'ja', 20, $7, $8, $9, $5, $5)
	`,
		"s-1", mustJSONBytes(t, []string{"Action", "Fantasy"}), mustJSONBytes(t, []string{"series-tag-a", "series-tag-common"}), mustJSONBytes(t, []string{"label-a"}),
		now,
		"s-2", mustJSONBytes(t, []string{"Drama"}), mustJSONBytes(t, []string{"series-tag-b", "series-tag-common"}), mustJSONBytes(t, []string{"label-b"}),
	); err != nil {
		t.Fatalf("insert series metadata failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation_author (series_id, name, role)
		VALUES
			('s-1', 'Alice', 'WRITER'),
			('s-1', 'Bob', 'ARTIST'),
			('s-2', 'Carol', 'WRITER')
	`); err != nil {
		t.Fatalf("insert aggregation authors failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation_tag (series_id, tag)
		VALUES
			('s-1', 'book-tag-a'),
			('s-1', 'book-tag-common'),
			('s-2', 'book-tag-b'),
			('s-2', 'book-tag-common')
	`); err != nil {
		t.Fatalf("insert aggregation tags failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata_aggregation (series_id, release_date, summary, summary_number, authors, tags, created_at, updated_at)
		VALUES
			('s-1', $1, 'summary-1', '1', $2, $3, $4, $4),
			('s-2', $5, 'summary-2', '2', $6, $7, $4, $4)
	`,
		releaseS1, mustJSONBytes(t, []map[string]string{{"name": "Alice", "role": "WRITER"}}), mustJSONBytes(t, []string{"book-tag-a", "book-tag-common"}), now,
		releaseS2, mustJSONBytes(t, []map[string]string{{"name": "Carol", "role": "WRITER"}}), mustJSONBytes(t, []string{"book-tag-b", "book-tag-common"}),
	); err != nil {
		t.Fatalf("insert aggregation rows failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO collection (id, name, ordered, filtered, series_ids, created_at, updated_at)
		VALUES
			('col-1', 'Collection One', true, false, $1, $2, $2),
			('col-2', 'Collection Two', true, false, $3, $2, $2)
	`, mustJSONBytes(t, []string{"s-1", "s-2"}), now, mustJSONBytes(t, []string{"s-2"})); err != nil {
		t.Fatalf("insert collections failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO book (id, series_id, library_id, name, created_at, updated_at)
		VALUES
			('b-1', 's-1', 'lib-1', 'Book One', $1, $1),
			('b-2', 's-2', 'lib-2', 'Book Two', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert books failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO book_metadata (book_id, authors, tags, created_at, updated_at)
		VALUES
			('b-1', $1, $2, $3, $3),
			('b-2', $4, $5, $3, $3)
	`,
		mustJSONBytes(t, []map[string]string{{"name": "Alice", "role": "WRITER"}, {"name": "Bob", "role": "ARTIST"}}),
		mustJSONBytes(t, []string{"rl-tag-1", "rl-tag-common"}),
		now,
		mustJSONBytes(t, []map[string]string{{"name": "Carol", "role": "WRITER"}}),
		mustJSONBytes(t, []string{"rl-tag-2", "rl-tag-common"}),
	); err != nil {
		t.Fatalf("insert book metadata failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO readlist (id, name, created_at, updated_at)
		VALUES ('rl-1', 'ReadList One', $1, $1)
	`, now); err != nil {
		t.Fatalf("insert readlist failed: %v", err)
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO readlist_book (read_list_id, book_id, number)
		VALUES
			('rl-1', 'b-1', 1),
			('rl-1', 'b-2', 2)
	`); err != nil {
		t.Fatalf("insert readlist books failed: %v", err)
	}

	authorsByCollection, err := repo.FindAllAuthorsByCollection(ctx, "", "col-1", nil)
	if err != nil {
		t.Fatalf("find authors by collection failed: %v", err)
	}
	if !reflect.DeepEqual(authorsByCollection, []model.Author{
		{Name: "Alice", Role: "WRITER"},
		{Name: "Bob", Role: "ARTIST"},
		{Name: "Carol", Role: "WRITER"},
	}) {
		t.Fatalf("unexpected authors by collection: %+v", authorsByCollection)
	}

	authorsByCollectionLib1, err := repo.FindAllAuthorsByCollection(ctx, "", "col-1", []string{"lib-1"})
	if err != nil {
		t.Fatalf("find authors by collection with library filter failed: %v", err)
	}
	if !reflect.DeepEqual(authorsByCollectionLib1, []model.Author{
		{Name: "Alice", Role: "WRITER"},
		{Name: "Bob", Role: "ARTIST"},
	}) {
		t.Fatalf("unexpected authors by collection with lib-1 filter: %+v", authorsByCollectionLib1)
	}

	genresByCollection, err := repo.FindAllGenresByCollection(ctx, "col-1", nil)
	if err != nil {
		t.Fatalf("find genres by collection failed: %v", err)
	}
	if !reflect.DeepEqual(genresByCollection, []string{"Action", "Drama", "Fantasy"}) {
		t.Fatalf("unexpected genres by collection: %v", genresByCollection)
	}

	genresByCollectionLib2, err := repo.FindAllGenresByCollection(ctx, "col-1", []string{"lib-2"})
	if err != nil {
		t.Fatalf("find genres by collection with library filter failed: %v", err)
	}
	if !reflect.DeepEqual(genresByCollectionLib2, []string{"Drama"}) {
		t.Fatalf("unexpected genres by collection with lib-2 filter: %v", genresByCollectionLib2)
	}

	seriesAndBookTagsByCollection, err := repo.FindAllSeriesAndBookTagsByCollection(ctx, "col-1", nil)
	if err != nil {
		t.Fatalf("find series/book tags by collection failed: %v", err)
	}
	if !reflect.DeepEqual(seriesAndBookTagsByCollection, []string{"book-tag-a", "book-tag-b", "book-tag-common"}) {
		t.Fatalf("unexpected series/book tags by collection: %v", seriesAndBookTagsByCollection)
	}

	seriesAndBookTagsByCollectionLib1, err := repo.FindAllSeriesAndBookTagsByCollection(ctx, "col-1", []string{"lib-1"})
	if err != nil {
		t.Fatalf("find series/book tags by collection with library filter failed: %v", err)
	}
	if !reflect.DeepEqual(seriesAndBookTagsByCollectionLib1, []string{"book-tag-a", "book-tag-common"}) {
		t.Fatalf("unexpected series/book tags by collection with lib-1 filter: %v", seriesAndBookTagsByCollectionLib1)
	}

	seriesTagsByCollection, err := repo.FindAllSeriesTagsByCollection(ctx, "col-1", nil)
	if err != nil {
		t.Fatalf("find series tags by collection failed: %v", err)
	}
	if !reflect.DeepEqual(seriesTagsByCollection, []string{"series-tag-a", "series-tag-b", "series-tag-common"}) {
		t.Fatalf("unexpected series tags by collection: %v", seriesTagsByCollection)
	}

	languagesByCollection, err := repo.FindAllLanguagesByCollection(ctx, "col-1", nil)
	if err != nil {
		t.Fatalf("find languages by collection failed: %v", err)
	}
	if !reflect.DeepEqual(languagesByCollection, []string{"en", "ja"}) {
		t.Fatalf("unexpected languages by collection: %v", languagesByCollection)
	}

	languagesByCollectionLib1, err := repo.FindAllLanguagesByCollection(ctx, "col-1", []string{"lib-1"})
	if err != nil {
		t.Fatalf("find languages by collection with library filter failed: %v", err)
	}
	if !reflect.DeepEqual(languagesByCollectionLib1, []string{"en"}) {
		t.Fatalf("unexpected languages by collection with lib-1 filter: %v", languagesByCollectionLib1)
	}

	publishersByCollection, err := repo.FindAllPublishersByCollection(ctx, "col-1", nil)
	if err != nil {
		t.Fatalf("find publishers by collection failed: %v", err)
	}
	if !reflect.DeepEqual(publishersByCollection, []string{"pub-a", "pub-b"}) {
		t.Fatalf("unexpected publishers by collection: %v", publishersByCollection)
	}

	publishersByCollectionLib2, err := repo.FindAllPublishersByCollection(ctx, "col-1", []string{"lib-2"})
	if err != nil {
		t.Fatalf("find publishers by collection with library filter failed: %v", err)
	}
	if !reflect.DeepEqual(publishersByCollectionLib2, []string{"pub-b"}) {
		t.Fatalf("unexpected publishers by collection with lib-2 filter: %v", publishersByCollectionLib2)
	}

	ageRatingsByCollection, err := repo.FindAllAgeRatingsByCollection(ctx, "col-1", nil)
	if err != nil {
		t.Fatalf("find age ratings by collection failed: %v", err)
	}
	if len(ageRatingsByCollection) != 2 || ageRatingsByCollection[0] == nil || *ageRatingsByCollection[0] != 12 || ageRatingsByCollection[1] == nil || *ageRatingsByCollection[1] != 20 {
		t.Fatalf("unexpected age ratings by collection: %+v", ageRatingsByCollection)
	}

	ageRatingsByCollectionLib1, err := repo.FindAllAgeRatingsByCollection(ctx, "col-1", []string{"lib-1"})
	if err != nil {
		t.Fatalf("find age ratings by collection with library filter failed: %v", err)
	}
	if len(ageRatingsByCollectionLib1) != 1 || ageRatingsByCollectionLib1[0] == nil || *ageRatingsByCollectionLib1[0] != 12 {
		t.Fatalf("unexpected age ratings by collection with lib-1 filter: %+v", ageRatingsByCollectionLib1)
	}

	sharingLabelsByCollection, err := repo.FindAllSharingLabelsByCollection(ctx, "col-1", nil)
	if err != nil {
		t.Fatalf("find sharing labels by collection failed: %v", err)
	}
	if !reflect.DeepEqual(sharingLabelsByCollection, []string{"label-a", "label-b"}) {
		t.Fatalf("unexpected sharing labels by collection: %v", sharingLabelsByCollection)
	}

	releaseDatesByCollection, err := repo.FindAllSeriesReleaseDatesByCollection(ctx, "col-1", nil)
	if err != nil {
		t.Fatalf("find release dates by collection failed: %v", err)
	}
	if len(releaseDatesByCollection) != 2 || !releaseDatesByCollection[0].Equal(releaseS1) || !releaseDatesByCollection[1].Equal(releaseS2) {
		t.Fatalf("unexpected release dates by collection: %v", releaseDatesByCollection)
	}

	releaseDatesByCollectionLib2, err := repo.FindAllSeriesReleaseDatesByCollection(ctx, "col-1", []string{"lib-2"})
	if err != nil {
		t.Fatalf("find release dates by collection with library filter failed: %v", err)
	}
	if len(releaseDatesByCollectionLib2) != 1 || !releaseDatesByCollectionLib2[0].Equal(releaseS2) {
		t.Fatalf("unexpected release dates by collection with lib-2 filter: %v", releaseDatesByCollectionLib2)
	}

	readListAuthors, totalAuthors, err := repo.FindAllAuthorsByReadList(ctx, "", "", "rl-1", nil, 0, 0)
	if err != nil {
		t.Fatalf("find authors by readlist failed: %v", err)
	}
	if totalAuthors != 3 || !reflect.DeepEqual(sortedAuthors(readListAuthors), []model.Author{
		{Name: "Alice", Role: "WRITER"},
		{Name: "Bob", Role: "ARTIST"},
		{Name: "Carol", Role: "WRITER"},
	}) {
		t.Fatalf("unexpected readlist authors: total=%d authors=%+v", totalAuthors, readListAuthors)
	}

	filteredReadListAuthors, filteredTotal, err := repo.FindAllAuthorsByReadList(ctx, "ali", "WRITER", "rl-1", nil, 0, 0)
	if err != nil {
		t.Fatalf("find filtered authors by readlist failed: %v", err)
	}
	if filteredTotal != 1 || !reflect.DeepEqual(filteredReadListAuthors, []model.Author{{Name: "Alice", Role: "WRITER"}}) {
		t.Fatalf("unexpected filtered readlist authors: total=%d authors=%+v", filteredTotal, filteredReadListAuthors)
	}

	pagedReadListAuthors, _, err := repo.FindAllAuthorsByReadList(ctx, "", "", "rl-1", nil, 1, 2)
	if err != nil {
		t.Fatalf("find paged authors by readlist failed: %v", err)
	}
	if len(pagedReadListAuthors) != 2 {
		t.Fatalf("unexpected paged readlist authors length: %d", len(pagedReadListAuthors))
	}

	readListAuthorsLib1, totalLib1, err := repo.FindAllAuthorsByReadList(ctx, "", "", "rl-1", []string{"lib-1"}, 0, 0)
	if err != nil {
		t.Fatalf("find readlist authors with library filter failed: %v", err)
	}
	if totalLib1 != 2 || !reflect.DeepEqual(sortedAuthors(readListAuthorsLib1), []model.Author{
		{Name: "Alice", Role: "WRITER"},
		{Name: "Bob", Role: "ARTIST"},
	}) {
		t.Fatalf("unexpected readlist authors with lib-1 filter: total=%d authors=%+v", totalLib1, readListAuthorsLib1)
	}

	readListTags, err := repo.FindAllBookTagsByReadList(ctx, "rl-1", nil)
	if err != nil {
		t.Fatalf("find tags by readlist failed: %v", err)
	}
	if !reflect.DeepEqual(readListTags, []string{"rl-tag-1", "rl-tag-2", "rl-tag-common"}) {
		t.Fatalf("unexpected readlist tags: %v", readListTags)
	}

	readListTagsLib1, err := repo.FindAllBookTagsByReadList(ctx, "rl-1", []string{"lib-1"})
	if err != nil {
		t.Fatalf("find tags by readlist with library filter failed: %v", err)
	}
	if !reflect.DeepEqual(readListTagsLib1, []string{"rl-tag-1", "rl-tag-common"}) {
		t.Fatalf("unexpected readlist tags with lib-1 filter: %v", readListTagsLib1)
	}
}
