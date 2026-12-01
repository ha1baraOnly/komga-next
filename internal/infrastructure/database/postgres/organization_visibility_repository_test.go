package postgres

import (
	"strings"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/stretchr/testify/require"
)

func TestOrganizationVisibilityPredicate_BindsScopeAndBelongsToSameMember(t *testing.T) {
	scope := model.NewSearchContext("reader", model.NewContentRestrictions(
		&model.AgeRestriction{Age: 12, Restriction: model.AllowExcludeAllowOnly}, []string{"public"}, []string{"blocked"},
	), []string{"allowed"})
	query, args := containerVisibilityPredicate(readListMembersSQL("rl"), readListMemberJoins, "b.library_id", scope, []string{"requested"})
	require.Contains(t, query, "b.library_id IN (?)")
	require.Equal(t, 2, strings.Count(query, "b.library_id IN (?)"))
	require.Equal(t, []interface{}{"allowed", 12, "public", "blocked", "requested"}, args)
	require.Equal(t, len(args), strings.Count(query, "?"))
	require.NotContains(t, query, "allowed")
	require.NotContains(t, query, "requested")
	require.NotContains(t, query, " OR NOT EXISTS")
}

func TestOrganizationVisibilityPredicate_EmptyAuthorizationNeverAllowsEmptyContainers(t *testing.T) {
	query, args := containerVisibilityPredicate(collectionMembersSQL("c"), collectionMemberJoins, "s.library_id",
		model.NewSearchContext("reader", model.ContentRestrictions{}, []string{}), nil)
	require.Contains(t, query, "WHERE 1 = 0")
	require.Empty(t, args)
	require.NotContains(t, query, " OR NOT EXISTS")
	query, _ = containerVisibilityPredicate(collectionMembersSQL("c"), collectionMemberJoins, "s.library_id",
		model.NewSearchContext("reader", model.ContentRestrictions{}, nil), nil)
	require.Contains(t, query, " OR NOT EXISTS")
}
