package postgres

import (
	"context"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/require"
)

func TestReadListBookSearch_IntegrationMembershipAndPaging(t *testing.T) {
	db, _, _ := setupOrganizationVisibilityFixture(t)
	ctx := context.Background()
	statements := []string{
		`INSERT INTO book (id, series_id, library_id, name, url, number, file_last_modified,
			file_size, file_hash, file_hash_koreader, deleted_date, one_shot, created_at, updated_at)
		 VALUES ('b-deleted', 's-1', 'lib-1', 'Deleted', '', 3, NOW(), 1, '', '', NOW(), false, NOW(), NOW()),
		        ('b-unready', 's-1', 'lib-1', 'Unready', '', 4, NOW(), 1, '', '', NULL, false, NOW(), NOW())`,
		`INSERT INTO book_metadata (book_id, title, number_sort, created_at, updated_at)
		 SELECT id, 'Needle', number, NOW(), NOW() FROM book`,
		`INSERT INTO media (book_id, status, media_type, page_count, created_at, updated_at)
		 SELECT id, CASE WHEN id = 'b-unready' THEN 'ERROR' ELSE 'READY' END,
		        'application/zip', 1, NOW(), NOW() FROM book`,
		`INSERT INTO readlist (id, name, book_ids, created_at, updated_at)
		 VALUES ('search-legacy', 'Legacy', convert_to(
		         '["b-hidden","b-blocked","b-unready","b-deleted","b-mature","b-null","b-2","b-1","b-2",null]', 'UTF8'), NOW(), NOW()),
		        ('search-canonical', 'Canonical', convert_to('["b-1-second","b-1","b-2"]', 'UTF8'), NOW(), NOW()),
		        ('search-hidden-canonical', 'Hidden canonical', convert_to('["b-1","b-2"]', 'UTF8'), NOW(), NOW()),
		        ('search-empty', 'Empty', convert_to('[]', 'UTF8'), NOW(), NOW()),
		        ('search-null-json', 'Null JSON', convert_to('null', 'UTF8'), NOW(), NOW()),
		        ('search-empty-bytes', 'Empty bytes', convert_to('', 'UTF8'), NOW(), NOW()),
		        ('search-null-bytes', 'Null bytes', NULL, NOW(), NOW())`,
		`INSERT INTO readlist_book (read_list_id, book_id, number)
		 VALUES ('search-canonical', 'b-hidden', 0), ('search-canonical', 'b-blocked', 1),
		        ('search-canonical', 'b-unready', 2), ('search-canonical', 'b-deleted', 3),
		        ('search-canonical', 'b-mature', 4), ('search-canonical', 'b-null', 5),
		        ('search-canonical', 'b-2', 15), ('search-canonical', 'b-1', 30),
		        ('search-canonical', 'b-2', 45), ('search-canonical', 'b-1', 60),
		        ('search-canonical', NULL, 70), ('search-hidden-canonical', 'b-hidden', 9)`,
	}
	for _, statement := range statements {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err)
	}

	repo := &BookDtoRepository{db: db}
	scope := organizationVisibilityScope()
	activeReadySearch := func(listID, operator, fullText string) model.BookSearch {
		return model.BookSearch{
			FullTextSearch: fullText,
			BookCondition: &model.BookAllOf{Conditions: []model.BookCond{
				&model.ReadListIdCondition{Operator: model.EqualityOp[string]{Operator: operator, Value: listID}},
				&model.MediaStatusCondition{Operator: model.EqualityOp[model.MediaStatus]{Operator: model.OpIs, Value: model.MediaStatusReady}},
				&model.DeletedCondition{Operator: model.BooleanOp{Operator: model.OpIsFalse}},
			}},
		}
	}

	for _, listID := range []string{"search-legacy", "search-canonical"} {
		t.Run(listID, func(t *testing.T) {
			for _, fullText := range []string{"", "needle"} {
				search := activeReadySearch(listID, model.OpIs, fullText)
				for _, direction := range []string{"ASC", "DESC"} {
					want := []string{"b-2", "b-1"}
					if direction == "DESC" {
						want = []string{"b-1", "b-2"}
					}
					for page := 0; page <= len(want); page++ {
						result, err := repo.FindAllWithSearch(ctx, search, scope,
							model.NewPageable(page, 1, model.Sort{Property: "readList.number", Direction: direction}))
						require.NoError(t, err)
						require.EqualValues(t, len(want), result.TotalElements)
						if page == len(want) {
							require.Empty(t, result.Content)
						} else {
							require.Len(t, result.Content, 1)
							require.Equal(t, want[page], result.Content[0].ID)
						}
					}
				}

				excluded, err := repo.FindAllWithSearch(ctx, activeReadySearch(listID, model.OpIsNot, fullText),
					scope, model.NewPageable(0, 1))
				require.NoError(t, err)
				require.EqualValues(t, 1, excluded.TotalElements)
				require.Len(t, excluded.Content, 1)
				require.Equal(t, "b-1-second", excluded.Content[0].ID)

				deniedScope := scope
				deniedScope.LibraryIDs = []string{}
				denied, err := repo.FindAllWithSearch(ctx, search, deniedScope, model.NewPageable(0, 1))
				require.NoError(t, err)
				require.Zero(t, denied.TotalElements)
				require.Empty(t, denied.Content)
			}

			next, err := repo.FindFollowingBySearchOrNull(ctx, "b-2", activeReadySearch(listID, model.OpIs, ""),
				scope, []model.Sort{{Property: "readList.number", Direction: "ASC"}}, false)
			require.NoError(t, err)
			require.NotNil(t, next)
			require.Equal(t, "b-1", next.ID)

			// Positions retain legacy ordinality or sparse canonical numbers after deduplication.
			join := ReadListJoin{ReadListID: listID}.BuildJoinClause("b")
			var positions []struct {
				BookID string `db:"book_id"`
				Number int    `db:"number"`
			}
			query := "SELECT b.id AS book_id, " + join.Alias + ".number FROM book b " + join.ToSQL() +
				" WHERE b.id IN ('b-1', 'b-2') ORDER BY " + join.Alias + ".number"
			require.NoError(t, db.SelectContext(ctx, &positions, db.Rebind(query), join.Args...))
			require.Len(t, positions, 2)
			require.Equal(t, "b-2", positions[0].BookID)
			require.Equal(t, "b-1", positions[1].BookID)
			wantNumbers := []int{6, 7}
			if listID == "search-canonical" {
				wantNumbers = []int{15, 30}
			}
			require.Equal(t, wantNumbers, []int{positions[0].Number, positions[1].Number})
		})
	}

	for _, listID := range []string{
		"search-hidden-canonical", "search-empty", "search-null-json",
		"search-empty-bytes", "search-null-bytes", "search-missing",
	} {
		t.Run(listID, func(t *testing.T) {
			included, err := repo.FindAllWithSearch(ctx, activeReadySearch(listID, model.OpIs, ""),
				scope, model.NewPageable(0, 1, model.Sort{Property: "readList.number", Direction: "ASC"}))
			require.NoError(t, err)
			require.Zero(t, included.TotalElements)
			require.Empty(t, included.Content)

			excluded, err := repo.FindAllWithSearch(ctx, activeReadySearch(listID, model.OpIsNot, ""),
				scope, model.NewPageable(0, 10))
			require.NoError(t, err)
			require.EqualValues(t, 3, excluded.TotalElements)
			require.Len(t, excluded.Content, 3)
			ids := make([]string, 0, len(excluded.Content))
			for _, book := range excluded.Content {
				ids = append(ids, book.ID)
			}
			require.ElementsMatch(t, []string{"b-1", "b-1-second", "b-2"}, ids)
		})
	}
}
