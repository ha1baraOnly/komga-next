package postgres

import (
	"strings"
)

// ============================================================
// ContainerBuilder (R8)
// 提供 AllOf/AnyOf 容器条件的通用构建逻辑
// ============================================================

// ConditionBuildFunc 条件构建回调函数类型
// 参数: 条件对象, JoinSet
// 返回: SQL 片段, 参数列表
type ConditionBuildFunc[T any] func(cond T, joins JoinSet) (string, []interface{})

// BuildAllOf 构建 AND 组合条件（泛型版本）
// conditions: 条件列表
// joins: JOIN 集合
// buildFn: 单个条件的构建函数
func BuildAllOf[T any](conditions []T, joins JoinSet, buildFn ConditionBuildFunc[T]) (string, []interface{}) {
	if len(conditions) == 0 {
		return "", nil
	}

	var parts []string
	var args []interface{}

	for _, sub := range conditions {
		subSQL, subArgs := buildFn(sub, joins)
		if subSQL != "" {
			parts = append(parts, "("+subSQL+")")
			args = append(args, subArgs...)
		}
	}

	if len(parts) == 0 {
		return "", nil
	}
	return strings.Join(parts, " AND "), args
}

// BuildAnyOf 构建 OR 组合条件（泛型版本）
// conditions: 条件列表
// joins: JOIN 集合
// buildFn: 单个条件的构建函数
func BuildAnyOf[T any](conditions []T, joins JoinSet, buildFn ConditionBuildFunc[T]) (string, []interface{}) {
	if len(conditions) == 0 {
		return "", nil
	}

	var parts []string
	var args []interface{}

	for _, sub := range conditions {
		subSQL, subArgs := buildFn(sub, joins)
		if subSQL != "" {
			parts = append(parts, "("+subSQL+")")
			args = append(args, subArgs...)
		}
	}

	if len(parts) == 0 {
		return "", nil
	}
	return strings.Join(parts, " OR "), args
}

// ============================================================
// 占位符管理器
// ============================================================

// PlaceholderManager 占位符管理器
type PlaceholderManager struct {
	index int
}

// NewPlaceholderManager 创建占位符管理器
func NewPlaceholderManager(startIndex int) *PlaceholderManager {
	return &PlaceholderManager{index: startIndex}
}

// Next 获取下一个占位符
func (p *PlaceholderManager) Next() string {
	p.index++
	return "?"
}

// NextFunc 返回一个可用于 PlaceholderFunc 的闭包
func (p *PlaceholderManager) NextFunc() PlaceholderFunc {
	return p.Next
}

// CurrentIndex 获取当前索引值
func (p *PlaceholderManager) CurrentIndex() int {
	return p.index
}
