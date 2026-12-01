package postgres

import (
	"fmt"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// ============================================================
// OperatorTranslator (R8)
// 提供通用的操作符 → SQL 翻译方法
// ============================================================

// PlaceholderFunc 占位符生成函数类型
type PlaceholderFunc func() string

// ============================================================
// 等值条件 (Equality)
// ============================================================

// TranslateEqualityOp 翻译等值操作符为 SQL
func TranslateEqualityOp[T any](column string, op model.EqualityOp[T], placeholder string) (string, []interface{}) {
	switch op.Operator {
	case model.OpIs:
		return fmt.Sprintf("%s = %s", column, placeholder), []interface{}{op.Value}
	case model.OpIsNot:
		return fmt.Sprintf("%s != %s", column, placeholder), []interface{}{op.Value}
	default:
		return fmt.Sprintf("%s = %s", column, placeholder), []interface{}{op.Value}
	}
}

// ============================================================
// 字符串条件 (String)
// ============================================================

// TranslateStringOp 翻译字符串操作符为 SQL
func TranslateStringOp(column string, op model.StringOp, placeholder string) (string, []interface{}) {
	normalizedColumn := normalizeTextExpr(column)
	normalizedPlaceholder := normalizeTextPlaceholder(placeholder)

	switch op.Operator {
	case model.OpIs:
		return fmt.Sprintf("%s = %s", normalizedColumn, normalizedPlaceholder), []interface{}{op.Value}
	case model.OpIsNot:
		return fmt.Sprintf("%s != %s", normalizedColumn, normalizedPlaceholder), []interface{}{op.Value}
	case model.OpContains:
		return fmt.Sprintf("%s LIKE %s", normalizedColumn, normalizedPlaceholder), []interface{}{"%" + op.Value + "%"}
	case model.OpDoesNotContain:
		return fmt.Sprintf("%s NOT LIKE %s", normalizedColumn, normalizedPlaceholder), []interface{}{"%" + op.Value + "%"}
	case model.OpBeginsWith:
		return fmt.Sprintf("%s LIKE %s", normalizedColumn, normalizedPlaceholder), []interface{}{op.Value + "%"}
	case model.OpDoesNotBeginWith:
		return fmt.Sprintf("%s NOT LIKE %s", normalizedColumn, normalizedPlaceholder), []interface{}{op.Value + "%"}
	case model.OpEndsWith:
		return fmt.Sprintf("%s LIKE %s", normalizedColumn, normalizedPlaceholder), []interface{}{"%" + op.Value}
	case model.OpDoesNotEndWith:
		return fmt.Sprintf("%s NOT LIKE %s", normalizedColumn, normalizedPlaceholder), []interface{}{"%" + op.Value}
	default:
		return fmt.Sprintf("%s LIKE %s", normalizedColumn, normalizedPlaceholder), []interface{}{"%" + op.Value + "%"}
	}
}

// ============================================================
// 日期条件 (Date)
// ============================================================

// TranslateDateOp 翻译日期操作符为 SQL
// 返回 (sql, args, needPlaceholder) - needPlaceholder 表示是否已使用占位符
func TranslateDateOp(column string, op model.DateOp, nextPlaceholder PlaceholderFunc) (string, []interface{}) {
	switch op.Operator {
	case model.OpIsNull:
		return fmt.Sprintf("%s IS NULL", column), nil
	case model.OpIsNotNull:
		return fmt.Sprintf("%s IS NOT NULL", column), nil
	case model.OpBefore:
		if op.DateTime != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s < %s", column, placeholder), []interface{}{*op.DateTime}
		}
	case model.OpAfter:
		if op.DateTime != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s > %s", column, placeholder), []interface{}{*op.DateTime}
		}
	case model.OpIsInTheLast:
		if op.Duration != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s >= NOW() - %s::interval", column, placeholder), []interface{}{*op.Duration}
		}
	case model.OpIsNotInTheLast:
		if op.Duration != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s < NOW() - %s::interval", column, placeholder), []interface{}{*op.Duration}
		}
	}
	return "", nil
}

// ============================================================
// 数值条件 (Numeric)
// ============================================================

// TranslateNumericOp 翻译数值操作符为 SQL
func TranslateNumericOp[T int | float32 | float64](column string, op model.NumericOp[T], placeholder string) (string, []interface{}) {
	switch op.Operator {
	case model.OpIs:
		return fmt.Sprintf("%s = %s", column, placeholder), []interface{}{op.Value}
	case model.OpIsNot:
		return fmt.Sprintf("%s != %s", column, placeholder), []interface{}{op.Value}
	case model.OpGreaterThan:
		return fmt.Sprintf("%s > %s", column, placeholder), []interface{}{op.Value}
	case model.OpLessThan:
		return fmt.Sprintf("%s < %s", column, placeholder), []interface{}{op.Value}
	default:
		return fmt.Sprintf("%s = %s", column, placeholder), []interface{}{op.Value}
	}
}

// ============================================================
// 布尔条件 (Boolean)
// ============================================================

// TranslateBooleanOp 翻译布尔操作符为 SQL
func TranslateBooleanOp(column string, op model.BooleanOp) (string, []interface{}) {
	if op.Operator == model.OpIsTrue {
		return fmt.Sprintf("%s = true", column), nil
	}
	return fmt.Sprintf("%s = false", column), nil
}

// TranslateDeletedOp 翻译删除状态操作符为 SQL
func TranslateDeletedOp(tableAlias string, op model.BooleanOp) (string, []interface{}) {
	column := fmt.Sprintf("%s.deleted_date", tableAlias)
	if op.Operator == model.OpIsTrue {
		return column + " IS NOT NULL", nil
	}
	return column + " IS NULL", nil
}

// ============================================================
// 可空值条件 (EqualityNullable / NumericNullable)
// ============================================================

// TranslateEqualityNullableOp 翻译可空等值操作符为 SQL
func TranslateEqualityNullableOp[T any](column string, op model.EqualityNullableOp[T], nextPlaceholder PlaceholderFunc) (string, []interface{}) {
	switch op.Operator {
	case model.OpIsNull:
		return fmt.Sprintf("%s IS NULL", column), nil
	case model.OpIsNotNull:
		return fmt.Sprintf("%s IS NOT NULL", column), nil
	case model.OpIs:
		if op.Value != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s = %s", column, placeholder), []interface{}{*op.Value}
		}
	case model.OpIsNot:
		if op.Value != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s != %s", column, placeholder), []interface{}{*op.Value}
		}
	}
	return "", nil
}

// TranslateNumericNullableOp 翻译可空数值操作符为 SQL
func TranslateNumericNullableOp[T int | float32 | float64](column string, op model.NumericNullableOp[T], nextPlaceholder PlaceholderFunc) (string, []interface{}) {
	switch op.Operator {
	case model.OpIsNull:
		return fmt.Sprintf("%s IS NULL", column), nil
	case model.OpIsNotNull:
		return fmt.Sprintf("%s IS NOT NULL", column), nil
	case model.OpIs:
		if op.Value != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s = %s", column, placeholder), []interface{}{*op.Value}
		}
	case model.OpIsNot:
		if op.Value != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s != %s OR %s IS NULL", column, placeholder, column), []interface{}{*op.Value}
		}
	case model.OpGreaterThan:
		if op.Value != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s > %s", column, placeholder), []interface{}{*op.Value}
		}
	case model.OpLessThan:
		if op.Value != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("%s < %s", column, placeholder), []interface{}{*op.Value}
		}
	}
	return "", nil
}

// TranslateEqualityOpIgnoreCase 翻译字符串等值操作符（大小写不敏感）
func TranslateEqualityOpIgnoreCase(column string, op model.EqualityOp[string], placeholder string) (string, []interface{}) {
	normalizedColumn := normalizeTextExpr(column)
	normalizedPlaceholder := normalizeTextPlaceholder(placeholder)

	switch op.Operator {
	case model.OpIs:
		return fmt.Sprintf("%s = %s", normalizedColumn, normalizedPlaceholder), []interface{}{op.Value}
	case model.OpIsNot:
		return fmt.Sprintf("%s != %s", normalizedColumn, normalizedPlaceholder), []interface{}{op.Value}
	default:
		return fmt.Sprintf("%s = %s", normalizedColumn, normalizedPlaceholder), []interface{}{op.Value}
	}
}

// ============================================================
// EXISTS 子查询构建器
// ============================================================

// ExistsSubqueryBuilder EXISTS 子查询构建选项
type ExistsSubqueryBuilder struct {
	Table       string // 子查询表名
	Alias       string // 子查询表别名
	JoinColumn  string // 关联列 (例如 book_id, series_id)
	ParentAlias string // 父表别名 (例如 b, s)
}

// TranslateExistsOp 翻译为 EXISTS/NOT EXISTS 子查询
func TranslateExistsOp[T any](
	config ExistsSubqueryBuilder,
	op model.EqualityNullableOp[T],
	valueColumn string,
	nextPlaceholder PlaceholderFunc,
) (string, []interface{}) {
	joinCond := fmt.Sprintf("%s.%s = %s.id", config.Alias, config.JoinColumn, config.ParentAlias)

	switch op.Operator {
	case model.OpIsNull:
		return fmt.Sprintf("NOT EXISTS (SELECT 1 FROM %s %s WHERE %s)", config.Table, config.Alias, joinCond), nil
	case model.OpIsNotNull:
		return fmt.Sprintf("EXISTS (SELECT 1 FROM %s %s WHERE %s)", config.Table, config.Alias, joinCond), nil
	case model.OpIs:
		if op.Value != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("EXISTS (SELECT 1 FROM %s %s WHERE %s AND %s.%s = %s)",
				config.Table, config.Alias, joinCond, config.Alias, valueColumn, placeholder), []interface{}{*op.Value}
		}
	case model.OpIsNot:
		if op.Value != nil {
			placeholder := nextPlaceholder()
			return fmt.Sprintf("NOT EXISTS (SELECT 1 FROM %s %s WHERE %s AND %s.%s = %s)",
				config.Table, config.Alias, joinCond, config.Alias, valueColumn, placeholder), []interface{}{*op.Value}
		}
	}
	return "", nil
}
