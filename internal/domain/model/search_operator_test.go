package model

import "testing"

// TestEqualityOp_IsNegated 测试等值操作符否定判断
func TestEqualityOp_IsNegated(t *testing.T) {
	tests := []struct {
		name string
		op   EqualityOp[string]
		want bool
	}{
		{"is", EqualityOp[string]{Operator: OpIs}, false},
		{"isNot", EqualityOp[string]{Operator: OpIsNot}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsNegated(); got != tt.want {
				t.Errorf("IsNegated() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestEqualityNullableOp_IsNegated 测试可空等值操作符否定判断
func TestEqualityNullableOp_IsNegated(t *testing.T) {
	tests := []struct {
		name string
		op   EqualityNullableOp[string]
		want bool
	}{
		{"is", EqualityNullableOp[string]{Operator: OpIs}, false},
		{"isNot", EqualityNullableOp[string]{Operator: OpIsNot}, true},
		{"isNull", EqualityNullableOp[string]{Operator: OpIsNull}, false},
		{"isNotNull", EqualityNullableOp[string]{Operator: OpIsNotNull}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsNegated(); got != tt.want {
				t.Errorf("IsNegated() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestEqualityNullableOp_IsNullCheck 测试空值检查判断
func TestEqualityNullableOp_IsNullCheck(t *testing.T) {
	tests := []struct {
		name string
		op   EqualityNullableOp[string]
		want bool
	}{
		{"is", EqualityNullableOp[string]{Operator: OpIs}, false},
		{"isNull", EqualityNullableOp[string]{Operator: OpIsNull}, true},
		{"isNotNull", EqualityNullableOp[string]{Operator: OpIsNotNull}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsNullCheck(); got != tt.want {
				t.Errorf("IsNullCheck() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestStringOp_IsNegated 测试字符串操作符否定判断
func TestStringOp_IsNegated(t *testing.T) {
	tests := []struct {
		name string
		op   StringOp
		want bool
	}{
		{"is", StringOp{Operator: OpIs}, false},
		{"isNot", StringOp{Operator: OpIsNot}, true},
		{"contains", StringOp{Operator: OpContains}, false},
		{"doesNotContain", StringOp{Operator: OpDoesNotContain}, true},
		{"beginsWith", StringOp{Operator: OpBeginsWith}, false},
		{"doesNotBeginWith", StringOp{Operator: OpDoesNotBeginWith}, true},
		{"endsWith", StringOp{Operator: OpEndsWith}, false},
		{"doesNotEndWith", StringOp{Operator: OpDoesNotEndWith}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsNegated(); got != tt.want {
				t.Errorf("IsNegated() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestDateOp_IsNegated 测试日期操作符否定判断
func TestDateOp_IsNegated(t *testing.T) {
	tests := []struct {
		name string
		op   DateOp
		want bool
	}{
		{"before", DateOp{Operator: OpBefore}, false},
		{"after", DateOp{Operator: OpAfter}, false},
		{"isNull", DateOp{Operator: OpIsNull}, false},
		{"isNotNull", DateOp{Operator: OpIsNotNull}, true},
		{"isInTheLast", DateOp{Operator: OpIsInTheLast}, false},
		{"isNotInTheLast", DateOp{Operator: OpIsNotInTheLast}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsNegated(); got != tt.want {
				t.Errorf("IsNegated() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestDateOp_IsNullCheck 测试日期操作符空值检查判断
func TestDateOp_IsNullCheck(t *testing.T) {
	tests := []struct {
		name string
		op   DateOp
		want bool
	}{
		{"before", DateOp{Operator: OpBefore}, false},
		{"isNull", DateOp{Operator: OpIsNull}, true},
		{"isNotNull", DateOp{Operator: OpIsNotNull}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsNullCheck(); got != tt.want {
				t.Errorf("IsNullCheck() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestDateOp_IsDurationBased 测试日期操作符持续时���判断
func TestDateOp_IsDurationBased(t *testing.T) {
	tests := []struct {
		name string
		op   DateOp
		want bool
	}{
		{"before", DateOp{Operator: OpBefore}, false},
		{"isInTheLast", DateOp{Operator: OpIsInTheLast}, true},
		{"isNotInTheLast", DateOp{Operator: OpIsNotInTheLast}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsDurationBased(); got != tt.want {
				t.Errorf("IsDurationBased() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestBooleanOp_IsFalse 测试布尔操作符 false 判断
func TestBooleanOp_IsFalse(t *testing.T) {
	tests := []struct {
		name string
		op   BooleanOp
		want bool
	}{
		{"isTrue", BooleanOp{Operator: OpIsTrue}, false},
		{"isFalse", BooleanOp{Operator: OpIsFalse}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsFalse(); got != tt.want {
				t.Errorf("IsFalse() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNumericOp_IsNegated(t *testing.T) {
	tests := []struct {
		name string
		op   NumericOp[int]
		want bool
	}{
		{"is", NumericOp[int]{Operator: OpIs}, false},
		{"isNot", NumericOp[int]{Operator: OpIsNot}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsNegated(); got != tt.want {
				t.Errorf("IsNegated() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNumericNullableOp_IsNegated(t *testing.T) {
	tests := []struct {
		name string
		op   NumericNullableOp[int]
		want bool
	}{
		{"is", NumericNullableOp[int]{Operator: OpIs}, false},
		{"isNot", NumericNullableOp[int]{Operator: OpIsNot}, true},
		{"isNull", NumericNullableOp[int]{Operator: OpIsNull}, false},
		{"isNotNull", NumericNullableOp[int]{Operator: OpIsNotNull}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsNegated(); got != tt.want {
				t.Errorf("IsNegated() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNumericNullableOp_IsNullCheck(t *testing.T) {
	tests := []struct {
		name string
		op   NumericNullableOp[int]
		want bool
	}{
		{"is", NumericNullableOp[int]{Operator: OpIs}, false},
		{"isNull", NumericNullableOp[int]{Operator: OpIsNull}, true},
		{"isNotNull", NumericNullableOp[int]{Operator: OpIsNotNull}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.op.IsNullCheck(); got != tt.want {
				t.Errorf("IsNullCheck() = %v, want %v", got, tt.want)
			}
		})
	}
}
