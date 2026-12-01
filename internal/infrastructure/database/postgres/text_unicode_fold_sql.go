package postgres

import "fmt"

func normalizeTextExpr(expr string) string {
	return fmt.Sprintf("LOWER(unaccent(COALESCE(%s, '')))", expr)
}

func normalizeTextPlaceholder(placeholder string) string {
	return fmt.Sprintf("LOWER(unaccent(COALESCE(%s::text, '')))", placeholder)
}
