package postgres

import (
	"testing"
)

// ============================================================
// ContainerBuilder 测试
// ============================================================

// 模拟条件类型
type mockCondition struct {
	sql  string
	args []interface{}
}

func TestBuildAllOf_Empty(t *testing.T) {
	conditions := []mockCondition{}
	joins := NewJoinSet()

	buildFn := func(cond mockCondition, joins JoinSet) (string, []interface{}) {
		return cond.sql, cond.args
	}

	sql, args := BuildAllOf(conditions, joins, buildFn)

	if sql != "" {
		t.Errorf("Expected empty SQL, got %q", sql)
	}
	if len(args) != 0 {
		t.Errorf("Expected no args, got %v", args)
	}
}

func TestBuildAllOf_SingleCondition(t *testing.T) {
	conditions := []mockCondition{
		{sql: "b.library_id = ?", args: []interface{}{"lib-1"}},
	}
	joins := NewJoinSet()

	buildFn := func(cond mockCondition, joins JoinSet) (string, []interface{}) {
		return cond.sql, cond.args
	}

	sql, args := BuildAllOf(conditions, joins, buildFn)

	want := "(b.library_id = ?)"
	if sql != want {
		t.Errorf("SQL mismatch: got %q, want %q", sql, want)
	}
	if !argsEqual(args, []interface{}{"lib-1"}) {
		t.Errorf("Args mismatch: got %v", args)
	}
}

func TestBuildAllOf_MultipleConditions(t *testing.T) {
	conditions := []mockCondition{
		{sql: "b.library_id = ?", args: []interface{}{"lib-1"}},
		{sql: "bm.title ILIKE ?", args: []interface{}{"%test%"}},
		{sql: "b.deleted_date IS NULL", args: nil},
	}
	joins := NewJoinSet()

	buildFn := func(cond mockCondition, joins JoinSet) (string, []interface{}) {
		return cond.sql, cond.args
	}

	sql, args := BuildAllOf(conditions, joins, buildFn)

	want := "(b.library_id = ?) AND (bm.title ILIKE ?) AND (b.deleted_date IS NULL)"
	if sql != want {
		t.Errorf("SQL mismatch:\ngot:  %q\nwant: %q", sql, want)
	}
	if !argsEqual(args, []interface{}{"lib-1", "%test%"}) {
		t.Errorf("Args mismatch: got %v", args)
	}
}

func TestBuildAllOf_SkipsEmptyConditions(t *testing.T) {
	conditions := []mockCondition{
		{sql: "b.library_id = ?", args: []interface{}{"lib-1"}},
		{sql: "", args: nil}, // 空条件应被跳过
		{sql: "b.deleted_date IS NULL", args: nil},
	}
	joins := NewJoinSet()

	buildFn := func(cond mockCondition, joins JoinSet) (string, []interface{}) {
		return cond.sql, cond.args
	}

	sql, args := BuildAllOf(conditions, joins, buildFn)

	want := "(b.library_id = ?) AND (b.deleted_date IS NULL)"
	if sql != want {
		t.Errorf("SQL mismatch:\ngot:  %q\nwant: %q", sql, want)
	}
	if !argsEqual(args, []interface{}{"lib-1"}) {
		t.Errorf("Args mismatch: got %v", args)
	}
}

func TestBuildAnyOf_Empty(t *testing.T) {
	conditions := []mockCondition{}
	joins := NewJoinSet()

	buildFn := func(cond mockCondition, joins JoinSet) (string, []interface{}) {
		return cond.sql, cond.args
	}

	sql, args := BuildAnyOf(conditions, joins, buildFn)

	if sql != "" {
		t.Errorf("Expected empty SQL, got %q", sql)
	}
	if len(args) != 0 {
		t.Errorf("Expected no args, got %v", args)
	}
}

func TestBuildAnyOf_SingleCondition(t *testing.T) {
	conditions := []mockCondition{
		{sql: "b.library_id = ?", args: []interface{}{"lib-1"}},
	}
	joins := NewJoinSet()

	buildFn := func(cond mockCondition, joins JoinSet) (string, []interface{}) {
		return cond.sql, cond.args
	}

	sql, args := BuildAnyOf(conditions, joins, buildFn)

	want := "(b.library_id = ?)"
	if sql != want {
		t.Errorf("SQL mismatch: got %q, want %q", sql, want)
	}
	if !argsEqual(args, []interface{}{"lib-1"}) {
		t.Errorf("Args mismatch: got %v", args)
	}
}

func TestBuildAnyOf_MultipleConditions(t *testing.T) {
	conditions := []mockCondition{
		{sql: "b.library_id = ?", args: []interface{}{"lib-1"}},
		{sql: "b.library_id = ?", args: []interface{}{"lib-2"}},
		{sql: "b.library_id = ?", args: []interface{}{"lib-3"}},
	}
	joins := NewJoinSet()

	buildFn := func(cond mockCondition, joins JoinSet) (string, []interface{}) {
		return cond.sql, cond.args
	}

	sql, args := BuildAnyOf(conditions, joins, buildFn)

	want := "(b.library_id = ?) OR (b.library_id = ?) OR (b.library_id = ?)"
	if sql != want {
		t.Errorf("SQL mismatch:\ngot:  %q\nwant: %q", sql, want)
	}
	if !argsEqual(args, []interface{}{"lib-1", "lib-2", "lib-3"}) {
		t.Errorf("Args mismatch: got %v", args)
	}
}

func TestBuildAnyOf_SkipsEmptyConditions(t *testing.T) {
	conditions := []mockCondition{
		{sql: "b.library_id = ?", args: []interface{}{"lib-1"}},
		{sql: "", args: nil}, // 空条件应被跳过
		{sql: "b.library_id = ?", args: []interface{}{"lib-2"}},
	}
	joins := NewJoinSet()

	buildFn := func(cond mockCondition, joins JoinSet) (string, []interface{}) {
		return cond.sql, cond.args
	}

	sql, args := BuildAnyOf(conditions, joins, buildFn)

	want := "(b.library_id = ?) OR (b.library_id = ?)"
	if sql != want {
		t.Errorf("SQL mismatch:\ngot:  %q\nwant: %q", sql, want)
	}
	if !argsEqual(args, []interface{}{"lib-1", "lib-2"}) {
		t.Errorf("Args mismatch: got %v", args)
	}
}

func TestBuildAllOf_AllEmptyConditions(t *testing.T) {
	conditions := []mockCondition{
		{sql: "", args: nil},
		{sql: "", args: nil},
	}
	joins := NewJoinSet()

	buildFn := func(cond mockCondition, joins JoinSet) (string, []interface{}) {
		return cond.sql, cond.args
	}

	sql, args := BuildAllOf(conditions, joins, buildFn)

	if sql != "" {
		t.Errorf("Expected empty SQL for all-empty conditions, got %q", sql)
	}
	if len(args) != 0 {
		t.Errorf("Expected no args, got %v", args)
	}
}
