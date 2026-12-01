package postgres

import (
	"fmt"
	"strings"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func appendLibraryIDFilter(
	whereClauses []string,
	args []interface{},
	column string,
	libraryIDs []string,
) ([]string, []interface{}) {
	if libraryIDs == nil {
		return whereClauses, args
	}
	if len(libraryIDs) == 0 {
		return append(whereClauses, "1 = 0"), args
	}

	placeholders := make([]string, len(libraryIDs))
	for i, id := range libraryIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	whereClauses = append(whereClauses, column+" IN ("+strings.Join(placeholders, ",")+")")
	return whereClauses, args
}

// Columns and aliases are static SQL fragments supplied by repositories.
// Values use question-mark placeholders for the caller's final Rebind.
func appendVisibilityFilter(
	whereClauses []string,
	args []interface{},
	libraryIDColumn, metadataAlias string,
	searchCtx model.SearchContext,
) ([]string, []interface{}) {
	whereClauses, args = appendLibraryIDFilter(whereClauses, args, libraryIDColumn, searchCtx.LibraryIDs)
	return appendContentRestrictionFilter(whereClauses, args, metadataAlias, searchCtx.Restrictions)
}

func appendContentRestrictionFilter(
	whereClauses []string,
	args []interface{},
	metadataAlias string,
	restrictions model.ContentRestrictions,
) ([]string, []interface{}) {
	restrictions = model.NewContentRestrictions(restrictions.AgeRestriction, restrictions.LabelsAllow, restrictions.LabelsExclude)
	ageColumn := metadataAlias + ".age_rating"
	labelsColumn := metadataAlias + ".sharing_labels"
	positiveClauses := make([]string, 0, 2)
	ageRestriction := restrictions.AgeRestriction
	if ageRestriction != nil && ageRestriction.Restriction == model.AllowExcludeAllowOnly {
		positiveClauses = append(positiveClauses, fmt.Sprintf("(%s IS NOT NULL AND %s <= ?)", ageColumn, ageColumn))
		args = append(args, ageRestriction.Age)
	}
	if len(restrictions.LabelsAllow) > 0 {
		clause, labelArgs := sharingLabelsMatchClause(labelsColumn, restrictions.LabelsAllow)
		positiveClauses = append(positiveClauses, clause)
		args = append(args, labelArgs...)
	}
	if len(positiveClauses) == 1 {
		whereClauses = append(whereClauses, positiveClauses[0])
	} else if len(positiveClauses) > 1 {
		whereClauses = append(whereClauses, "("+strings.Join(positiveClauses, " OR ")+")")
	}

	if ageRestriction != nil && ageRestriction.Restriction == model.AllowExcludeExclude {
		whereClauses = append(whereClauses, fmt.Sprintf("(%s IS NULL OR %s < ?)", ageColumn, ageColumn))
		args = append(args, ageRestriction.Age)
	}
	if len(restrictions.LabelsExclude) > 0 {
		clause, labelArgs := sharingLabelsMatchClause(labelsColumn, restrictions.LabelsExclude)
		whereClauses = append(whereClauses, "NOT "+clause)
		args = append(args, labelArgs...)
	}
	return whereClauses, args
}

func sharingLabelsMatchClause(column string, labels []string) (string, []interface{}) {
	placeholders := make([]string, len(labels))
	args := make([]interface{}, len(labels))
	for i, label := range labels {
		placeholders[i] = "?"
		args[i] = label
	}
	clause := fmt.Sprintf(`EXISTS (
		SELECT 1
		FROM jsonb_array_elements_text(COALESCE(NULLIF(convert_from(%s, 'UTF8')::jsonb, 'null'::jsonb), '[]'::jsonb)) AS visibility_label(value)
		WHERE LOWER(BTRIM(visibility_label.value, %s)) IN (%s)
	)`, column, sharingLabelTrimCharacters, strings.Join(placeholders, ","))
	return clause, args
}

// This is the Unicode whitespace set used by strings.TrimSpace in the model.
const sharingLabelTrimCharacters = `U&'\0009\000a\000b\000c\000d\0020\0085\00a0\1680\2000\2001\2002\2003\2004\2005\2006\2007\2008\2009\200a\2028\2029\202f\205f\3000'`
