package sqlitepg

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jmoiron/sqlx"
)

type pgInserter struct {
	pg          *sqlx.DB
	targetCols  map[string]map[string]ColumnDef
	queryCache  map[string]string
	pkColsCache map[string][]string
	columnCache map[string][]string
}

func newPGInserter(pg *sqlx.DB, targetCols map[string]map[string]ColumnDef) *pgInserter {
	return &pgInserter{
		pg:          pg,
		targetCols:  targetCols,
		queryCache:  make(map[string]string),
		pkColsCache: make(map[string][]string),
		columnCache: make(map[string][]string),
	}
}

func (p *pgInserter) insert(ctx context.Context, table string, row map[string]any) error {
	tableKey := normalizeKey(table)
	defs, ok := p.targetCols[tableKey]
	if !ok {
		return fmt.Errorf("target table not found: %s", table)
	}

	insertCols, values, err := p.prepareValues(defs, row)
	if err != nil {
		return fmt.Errorf("prepare values for %s: %w", table, err)
	}
	if len(insertCols) == 0 {
		return nil
	}

	cacheKey := tableKey + "|" + strings.Join(insertCols, ",")
	query, ok := p.queryCache[cacheKey]
	if !ok {
		query, err = p.buildInsertSQL(ctx, tableKey, insertCols)
		if err != nil {
			return fmt.Errorf("build insert sql for %s: %w", table, err)
		}
		p.queryCache[cacheKey] = query
	}

	if _, err := p.pg.ExecContext(ctx, query, values...); err != nil {
		return fmt.Errorf("exec insert for %s: %w", table, err)
	}
	return nil
}

func (p *pgInserter) prepareValues(defs map[string]ColumnDef, row map[string]any) ([]string, []any, error) {
	cols := make([]string, 0, len(row))
	for key := range row {
		if _, ok := defs[key]; ok {
			cols = append(cols, key)
		}
	}
	sort.Strings(cols)

	values := make([]any, 0, len(cols))
	for _, key := range cols {
		converted, err := convertValueForTarget(defs[key], row[key])
		if err != nil {
			return nil, nil, fmt.Errorf("column %s: %w", key, err)
		}
		values = append(values, converted)
	}

	return cols, values, nil
}

func (p *pgInserter) buildInsertSQL(ctx context.Context, table string, cols []string) (string, error) {
	colQuoted := make([]string, len(cols))
	placeholders := make([]string, len(cols))
	for i, col := range cols {
		colQuoted[i] = quoteIdent(col)
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}

	pkCols, err := p.primaryKeyCols(ctx, table)
	if err != nil {
		return "", err
	}

	updateCols := make([]string, 0, len(cols))
	pkSet := make(map[string]struct{}, len(pkCols))
	for _, pk := range pkCols {
		pkSet[pk] = struct{}{}
	}
	for _, col := range cols {
		if _, isPK := pkSet[col]; isPK {
			continue
		}
		updateCols = append(updateCols, fmt.Sprintf("%s = EXCLUDED.%s", quoteIdent(col), quoteIdent(col)))
	}

	var conflictClause string
	switch {
	case len(pkCols) == 0:
		conflictClause = "ON CONFLICT DO NOTHING"
	case len(updateCols) == 0:
		pkQuoted := make([]string, len(pkCols))
		for i, pk := range pkCols {
			pkQuoted[i] = quoteIdent(pk)
		}
		conflictClause = fmt.Sprintf("ON CONFLICT (%s) DO NOTHING", strings.Join(pkQuoted, ", "))
	default:
		pkQuoted := make([]string, len(pkCols))
		for i, pk := range pkCols {
			pkQuoted[i] = quoteIdent(pk)
		}
		conflictClause = fmt.Sprintf("ON CONFLICT (%s) DO UPDATE SET %s", strings.Join(pkQuoted, ", "), strings.Join(updateCols, ", "))
	}

	query := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s) %s",
		quoteIdent(table),
		strings.Join(colQuoted, ", "),
		strings.Join(placeholders, ", "),
		conflictClause,
	)

	return query, nil
}

func (p *pgInserter) primaryKeyCols(ctx context.Context, table string) ([]string, error) {
	if cols, ok := p.pkColsCache[table]; ok {
		return cols, nil
	}

	rows, err := p.pg.QueryContext(ctx, `
		SELECT a.attname
		FROM pg_index i
		JOIN pg_class t ON t.oid = i.indrelid
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN unnest(i.indkey) WITH ORDINALITY AS cols(attnum, ord) ON true
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = cols.attnum
		WHERE n.nspname = 'public'
		  AND t.relname = $1
		  AND i.indisprimary
		ORDER BY cols.ord
	`, table)
	if err != nil {
		return nil, fmt.Errorf("query primary keys for %s: %w", table, err)
	}
	defer rows.Close()

	pk := make([]string, 0, 2)
	for rows.Next() {
		var col string
		if err := rows.Scan(&col); err != nil {
			return nil, fmt.Errorf("scan primary key for %s: %w", table, err)
		}
		pk = append(pk, strings.ToLower(col))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate primary keys for %s: %w", table, err)
	}

	p.pkColsCache[table] = pk
	return pk, nil
}
