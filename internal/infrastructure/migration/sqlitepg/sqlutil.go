package sqlitepg

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite" // registers the pure-Go "sqlite" database/sql driver
)

// ColumnDef describes a PostgreSQL column.
type ColumnDef struct {
	Name       string
	DataType   string
	UDTName    string
	IsNullable bool
}

func openSQLiteReadOnly(path string) (*sql.DB, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat sqlite %s: %w", path, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("sqlite path %s is a directory", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve sqlite path %s: %w", path, err)
	}
	slash := filepath.ToSlash(abs)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	uri := url.URL{
		Scheme:   "file",
		Path:     slash,
		RawQuery: "mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)",
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite %s: %w", path, err)
	}
	return db, nil
}

func gunzipIfNeeded(raw []byte) ([]byte, error) {
	if len(raw) < 2 || raw[0] != 0x1f || raw[1] != 0x8b {
		return raw, nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("open gzip payload: %w", err)
	}
	defer reader.Close()
	decoded, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read gzip payload: %w", err)
	}
	return decoded, nil
}

func listSQLiteTables(ctx context.Context, db *sql.DB) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT name
		FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%'
	`)
	if err != nil {
		return nil, fmt.Errorf("list sqlite tables: %w", err)
	}
	defer rows.Close()

	result := make(map[string]string)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan sqlite table name: %w", err)
		}
		result[strings.ToLower(name)] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sqlite tables: %w", err)
	}
	return result, nil
}

func resolveSQLiteTable(tables map[string]string, candidates ...string) (string, bool) {
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if v, ok := tables[strings.ToLower(candidate)]; ok {
			return v, true
		}
	}
	return "", false
}

func loadTargetColumns(ctx context.Context, pg *sqlx.DB) (map[string]map[string]ColumnDef, error) {
	rows, err := pg.QueryxContext(ctx, `
		SELECT table_name, column_name, data_type, udt_name, is_nullable
		FROM information_schema.columns
		WHERE table_schema = 'public'
	`)
	if err != nil {
		return nil, fmt.Errorf("query target columns: %w", err)
	}
	defer rows.Close()

	result := make(map[string]map[string]ColumnDef)
	for rows.Next() {
		var (
			tableName  string
			columnName string
			dataType   string
			udtName    string
			nullable   string
		)
		if err := rows.Scan(&tableName, &columnName, &dataType, &udtName, &nullable); err != nil {
			return nil, fmt.Errorf("scan target columns: %w", err)
		}
		key := strings.ToLower(tableName)
		if _, ok := result[key]; !ok {
			result[key] = make(map[string]ColumnDef)
		}
		result[key][strings.ToLower(columnName)] = ColumnDef{
			Name:       columnName,
			DataType:   dataType,
			UDTName:    udtName,
			IsNullable: strings.EqualFold(nullable, "YES"),
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate target columns: %w", err)
	}
	return result, nil
}

func targetDSNHint(dsn string) string {
	s := strings.TrimSpace(dsn)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil {
			return u.Redacted()
		}
	}
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)

	// mask password=... style DSN.
	parts := strings.Fields(s)
	for i, part := range parts {
		if strings.HasPrefix(strings.ToLower(part), "password=") {
			parts[i] = "password=***"
		}
	}
	masked := strings.Join(parts, " ")
	if masked != "" {
		return masked
	}

	return "<hidden>"
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func normalizeKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func convertValueForTarget(col ColumnDef, value any) (any, error) {
	if value == nil {
		return nil, nil
	}

	switch strings.ToLower(col.UDTName) {
	case "bool":
		return toBool(value)
	case "int2", "int4", "int8":
		return toInt64(value)
	case "float4", "float8", "numeric":
		return toFloat64(value)
	case "bytea":
		return toBytea(value)
	case "timestamptz", "timestamp":
		return toTimestamp(value)
	}

	if isTextType(col.DataType) {
		return toText(value), nil
	}

	return value, nil
}

func isTextType(dataType string) bool {
	dt := strings.ToLower(dataType)
	switch dt {
	case "text", "character varying", "character", "name":
		return true
	default:
		return false
	}
}

func toText(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	case time.Time:
		return v.Format(time.RFC3339Nano)
	default:
		return fmt.Sprint(v)
	}
}

func toBool(value any) (bool, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case int64:
		return v != 0, nil
	case int:
		return v != 0, nil
	case float64:
		return v != 0, nil
	case []byte:
		return parseBoolString(string(v))
	case string:
		return parseBoolString(v)
	default:
		return false, fmt.Errorf("unsupported bool conversion: %T", value)
	}
}

func parseBoolString(s string) (bool, error) {
	normalized := strings.ToLower(strings.TrimSpace(s))
	switch normalized {
	case "1", "t", "true", "yes", "y", "on":
		return true, nil
	case "0", "f", "false", "no", "n", "off", "":
		return false, nil
	default:
		return false, fmt.Errorf("invalid bool string: %q", s)
	}
}

func toInt64(value any) (int64, error) {
	switch v := value.(type) {
	case int64:
		return v, nil
	case int, int8, int16, int32:
		return reflect.ValueOf(v).Int(), nil
	case uint, uint8, uint16, uint32:
		return int64(reflect.ValueOf(v).Uint()), nil
	case uint64:
		if v > math.MaxInt64 {
			return 0, fmt.Errorf("uint64 overflows int64: %d", v)
		}
		return int64(v), nil
	case float32:
		return int64(v), nil
	case float64:
		return int64(v), nil
	case []byte:
		return strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
	case string:
		return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	default:
		return 0, fmt.Errorf("unsupported int conversion: %T", value)
	}
}

func toFloat64(value any) (float64, error) {
	switch v := value.(type) {
	case float32:
		return float64(v), nil
	case float64:
		return v, nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case []byte:
		return strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
	case string:
		return strconv.ParseFloat(strings.TrimSpace(v), 64)
	default:
		return 0, fmt.Errorf("unsupported float conversion: %T", value)
	}
}

func toBytea(value any) (any, error) {
	switch v := value.(type) {
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	case map[string]any, []any, []string, map[string]string:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		return b, nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("marshal bytea value: %w", err)
		}
		return b, nil
	}
}

func toTimestamp(value any) (any, error) {
	switch v := value.(type) {
	case time.Time:
		return v, nil
	case int64:
		return epochToTime(v), nil
	case float64:
		return epochToTime(int64(v)), nil
	case string:
		return parseTimestamp(v)
	case []byte:
		return parseTimestamp(string(v))
	default:
		return nil, fmt.Errorf("unsupported timestamp conversion: %T", value)
	}
}

func epochToTime(n int64) time.Time {
	// Komga SQLite timestamps stored via JDBC epoch are milliseconds (~1.7e12).
	if n >= 100_000_000_000 || n <= -100_000_000_000 {
		return time.UnixMilli(n).UTC()
	}
	return time.Unix(n, 0).UTC()
}

func parseTimestamp(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}

	formats := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, format := range formats {
		if ts, err := time.ParseInLocation(format, s, time.UTC); err == nil {
			return ts, nil
		}
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return epochToTime(n), nil
	}

	return time.Time{}, fmt.Errorf("unsupported timestamp: %q", raw)
}

func mapFromRow(columns []string, values []any) map[string]any {
	row := make(map[string]any, len(columns))
	for i, c := range columns {
		row[normalizeKey(c)] = values[i]
	}
	return row
}

func scanRowValues(rows *sql.Rows, colCount int) ([]any, error) {
	values := make([]any, colCount)
	dests := make([]any, colCount)
	for i := range values {
		dests[i] = &values[i]
	}
	if err := rows.Scan(dests...); err != nil {
		return nil, err
	}
	return values, nil
}

func sortedMapKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func ensureDir(path string) error {
	return os.MkdirAll(path, 0o755)
}
