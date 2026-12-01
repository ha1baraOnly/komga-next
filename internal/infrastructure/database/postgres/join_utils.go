package postgres

import "strings"

// flattenJoinClauses 按输入顺序拼接 JOIN SQL，并收集 JOIN 参数。
func flattenJoinClauses(joins []JoinClause) (string, []interface{}) {
	if len(joins) == 0 {
		return "", nil
	}

	parts := make([]string, 0, len(joins))
	args := make([]interface{}, 0)
	for _, join := range joins {
		parts = append(parts, join.ToSQL())
		args = append(args, join.Args...)
	}

	return strings.Join(parts, " "), args
}

// combineJoinAndWhereArgs 将 JOIN 参数和 WHERE 参数按执行顺序合并。
func combineJoinAndWhereArgs(joinArgs []interface{}, whereArgs []interface{}) []interface{} {
	args := make([]interface{}, 0, len(joinArgs)+len(whereArgs))
	args = append(args, joinArgs...)
	args = append(args, whereArgs...)
	return args
}

// mergeJoinClauses 合并已有 JOIN 子句和排序所需 JOIN（按 table+alias 去重）。
func mergeJoinClauses(base []JoinClause, required []RequiredJoin, mainAlias string) []JoinClause {
	if len(required) == 0 {
		return base
	}

	merged := make([]JoinClause, 0, len(base)+len(required))
	merged = append(merged, base...)

	seen := make(map[string]struct{}, len(merged))
	for _, join := range merged {
		seen[join.Table+":"+join.Alias] = struct{}{}
	}

	for _, join := range required {
		clause := join.BuildJoinClause(mainAlias)
		key := clause.Table + ":" + clause.Alias
		if _, exists := seen[key]; exists {
			continue
		}
		merged = append(merged, clause)
		seen[key] = struct{}{}
	}

	return merged
}
