package model

import "time"

// ============================================================
// Komga 风格搜索操作符（SB2）
// 与前端 JSON 请求格式完全匹配
// ============================================================

// EqualityOp 等值操作符（非空值）
// 对应 Komga 的 SearchOperator.Equality
// JSON: {"operator": "is", "value": "0H5FMGJYYAJ4G"}
type EqualityOp[T any] struct {
	Operator string `json:"operator"` // "is" | "isNot"
	Value    T      `json:"value"`
}

// EqualityNullableOp 等值操作符（可空值）
// 对应 Komga 的 SearchOperator.EqualityNullable
// JSON: {"operator": "isNull"} 或 {"operator": "is", "value": "some-value"}
type EqualityNullableOp[T any] struct {
	Operator string `json:"operator"` // "is" | "isNot" | "isNull" | "isNotNull"
	Value    *T     `json:"value,omitempty"`
}

// StringOp 字符串操作符
// 对应 Komga 的 SearchOperator.String
// JSON: {"operator": "contains", "value": "keyword"}
type StringOp struct {
	Operator string `json:"operator"` // "is"|"isNot"|"contains"|"doesNotContain"|"beginsWith"|"doesNotBeginWith"|"endsWith"|"doesNotEndWith"
	Value    string `json:"value"`
}

// DateOp 日期操作符
// 对应 Komga 的 SearchOperator.Date
// JSON: {"operator": "before", "dateTime": "2024-01-01T00:00:00Z"}
type DateOp struct {
	Operator string     `json:"operator"`           // "before"|"after"|"isInTheLast"|"isNotInTheLast"|"isNull"|"isNotNull"
	DateTime *time.Time `json:"dateTime,omitempty"` // 用于 before/after
	Duration *string    `json:"duration,omitempty"` // ISO 8601 duration (P1D, P1M, P1Y 等)，用于 isInTheLast/isNotInTheLast
}

// NumericOp 数值操作符（非空）
// 对应 Komga 的 SearchOperator.Numeric
// JSON: {"operator": "greaterThan", "value": 10}
type NumericOp[T int | float32 | float64] struct {
	Operator string `json:"operator"` // "is"|"isNot"|"greaterThan"|"lessThan"
	Value    T      `json:"value"`
}

// NumericNullableOp 数值操作符（可空）
// 对应 Komga 的 SearchOperator.NumericNullable
// JSON: {"operator": "isNull"} 或 {"operator": "greaterThan", "value": 10}
type NumericNullableOp[T int | float32 | float64] struct {
	Operator string `json:"operator"` // "is"|"isNot"|"greaterThan"|"lessThan"|"isNull"|"isNotNull"
	Value    *T     `json:"value,omitempty"`
}

// BooleanOp 布尔操作符
// 对应 Komga 的 SearchOperator.Boolean
// JSON: {"operator": "isTrue"}
type BooleanOp struct {
	Operator string `json:"operator"` // "isTrue"|"isFalse"
}

// ============================================================
// 操作符常量
// ============================================================

// Equality 操作符
const (
	OpIs    = "is"
	OpIsNot = "isNot"
)

// Nullable 操作符
const (
	OpIsNull    = "isNull"
	OpIsNotNull = "isNotNull"
)

// String 操作符
const (
	OpContains         = "contains"
	OpDoesNotContain   = "doesNotContain"
	OpBeginsWith       = "beginsWith"
	OpDoesNotBeginWith = "doesNotBeginWith"
	OpEndsWith         = "endsWith"
	OpDoesNotEndWith   = "doesNotEndWith"
)

// Date 操作符
const (
	OpBefore         = "before"
	OpAfter          = "after"
	OpIsInTheLast    = "isInTheLast"
	OpIsNotInTheLast = "isNotInTheLast"
)

// Numeric 操作符
const (
	OpGreaterThan = "greaterThan"
	OpLessThan    = "lessThan"
)

// Boolean 操作符
const (
	OpIsTrue  = "isTrue"
	OpIsFalse = "isFalse"
)

// ============================================================
// 操作符验证方法
// ============================================================

// IsNegated 检查等值操作符是否为否定
func (e EqualityOp[T]) IsNegated() bool {
	return e.Operator == OpIsNot
}

// IsNegated 检查可空等值操作符是否为否定
func (e EqualityNullableOp[T]) IsNegated() bool {
	return e.Operator == OpIsNot || e.Operator == OpIsNotNull
}

// IsNullCheck 检查是否为空值检查
func (e EqualityNullableOp[T]) IsNullCheck() bool {
	return e.Operator == OpIsNull || e.Operator == OpIsNotNull
}

// IsNegated 检查字符串操作符是否为否定
func (s StringOp) IsNegated() bool {
	return s.Operator == OpIsNot || s.Operator == OpDoesNotContain ||
		s.Operator == OpDoesNotBeginWith || s.Operator == OpDoesNotEndWith
}

// IsNegated 检查日期操作符是否为否定
func (d DateOp) IsNegated() bool {
	return d.Operator == OpIsNotNull || d.Operator == OpIsNotInTheLast
}

// IsNullCheck 检查日期操作符是否为空值检查
func (d DateOp) IsNullCheck() bool {
	return d.Operator == OpIsNull || d.Operator == OpIsNotNull
}

// IsDurationBased 检查日期操作符是否基于持续时间
func (d DateOp) IsDurationBased() bool {
	return d.Operator == OpIsInTheLast || d.Operator == OpIsNotInTheLast
}

// IsNegated 检查数值操作符是否为否定
func (n NumericOp[T]) IsNegated() bool {
	return n.Operator == OpIsNot
}

// IsNegated 检查可空数值操作符是否为否定
func (n NumericNullableOp[T]) IsNegated() bool {
	return n.Operator == OpIsNot || n.Operator == OpIsNotNull
}

// IsNullCheck 检查可空数值操作符是否为空值检查
func (n NumericNullableOp[T]) IsNullCheck() bool {
	return n.Operator == OpIsNull || n.Operator == OpIsNotNull
}

// IsFalse 检查布尔操作符是否为 false
func (b BooleanOp) IsFalse() bool {
	return b.Operator == OpIsFalse
}
