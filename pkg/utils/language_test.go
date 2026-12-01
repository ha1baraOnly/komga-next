package utils

import (
	"testing"
	"time"
)

func TestToIndexedMap(t *testing.T) {
	items := []string{"a", "b", "c"}
	result := ToIndexedMap(items)

	if len(result) != 3 {
		t.Errorf("Expected 3 items, got %d", len(result))
	}

	if result[0] != "a" || result[1] != "b" || result[2] != "c" {
		t.Error("Incorrect mapping")
	}
}

func TestToKeyValueMap(t *testing.T) {
	type item struct {
		ID   string
		Name string
	}

	items := []item{
		{ID: "1", Name: "One"},
		{ID: "2", Name: "Two"},
	}

	result := ToKeyValueMap(items, func(i item) string { return i.ID })

	if len(result) != 2 {
		t.Errorf("Expected 2 items, got %d", len(result))
	}

	if result["1"].Name != "One" {
		t.Error("Incorrect mapping for key '1'")
	}
}

func TestLowerNotBlank(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"HELLO", "hello"},
		{"  World  ", "world"},
		{"", ""},
		{"   ", ""},
		{"MixedCase", "mixedcase"},
	}

	for _, tt := range tests {
		result := LowerNotBlank(tt.input)
		if result != tt.expected {
			t.Errorf("LowerNotBlank(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestIsBlank(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"", true},
		{"   ", true},
		{"hello", false},
		{"  hello  ", false},
	}

	for _, tt := range tests {
		result := IsBlank(tt.input)
		if result != tt.expected {
			t.Errorf("IsBlank(%q) = %v, want %v", tt.input, result, tt.expected)
		}
	}
}

func TestIsNotBlank(t *testing.T) {
	if !IsNotBlank("hello") {
		t.Error("IsNotBlank('hello') should be true")
	}
	if IsNotBlank("   ") {
		t.Error("IsNotBlank('   ') should be false")
	}
}

func TestStripAccents(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"café", "cafe"},
		{"naïve", "naive"},
		{"hello", "hello"},
		{"Ñoño", "Nono"},
		{"résumé", "resume"},
	}

	for _, tt := range tests {
		result := StripAccents(tt.input)
		if result != tt.expected {
			t.Errorf("StripAccents(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestToUTC(t *testing.T) {
	local := time.Now()
	utc := ToUTC(local)

	if utc.Location() != time.UTC {
		t.Error("ToUTC should return time in UTC timezone")
	}
}

func TestNowUTC(t *testing.T) {
	now := NowUTC()
	if now.Location() != time.UTC {
		t.Error("NowUTC should return time in UTC timezone")
	}
}

func TestTruncateToDay(t *testing.T) {
	input := time.Date(2024, 12, 24, 15, 30, 45, 0, time.UTC)
	result := TruncateToDay(input)

	expected := time.Date(2024, 12, 24, 0, 0, 0, 0, time.UTC)
	if !result.Equal(expected) {
		t.Errorf("TruncateToDay() = %v, want %v", result, expected)
	}
}

func TestCoalesceString(t *testing.T) {
	result := CoalesceString("", "   ", "hello", "world")
	if result != "hello" {
		t.Errorf("CoalesceString() = %q, want 'hello'", result)
	}

	result = CoalesceString("", "   ")
	if result != "" {
		t.Errorf("CoalesceString() = %q, want ''", result)
	}
}

func TestCoalesceInt(t *testing.T) {
	result := CoalesceInt(0, 0, 42, 100)
	if result != 42 {
		t.Errorf("CoalesceInt() = %d, want 42", result)
	}

	result = CoalesceInt(0, 0)
	if result != 0 {
		t.Errorf("CoalesceInt() = %d, want 0", result)
	}
}

func TestChunk(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	result := Chunk(items, 2)

	if len(result) != 3 {
		t.Errorf("Expected 3 chunks, got %d", len(result))
	}

	if len(result[0]) != 2 || len(result[1]) != 2 || len(result[2]) != 1 {
		t.Error("Incorrect chunk sizes")
	}
}

func TestChunk_InvalidSize(t *testing.T) {
	items := []int{1, 2, 3}
	result := Chunk(items, 0)

	if result != nil {
		t.Error("Chunk with size 0 should return nil")
	}
}

func TestContains(t *testing.T) {
	items := []string{"a", "b", "c"}

	if !Contains(items, "b") {
		t.Error("Contains should return true for 'b'")
	}

	if Contains(items, "d") {
		t.Error("Contains should return false for 'd'")
	}
}

func TestFilter(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	result := Filter(items, func(n int) bool { return n%2 == 0 })

	if len(result) != 2 || result[0] != 2 || result[1] != 4 {
		t.Errorf("Filter() = %v, want [2, 4]", result)
	}
}

func TestMap(t *testing.T) {
	items := []int{1, 2, 3}
	result := Map(items, func(n int) int { return n * 2 })

	if len(result) != 3 || result[0] != 2 || result[1] != 4 || result[2] != 6 {
		t.Errorf("Map() = %v, want [2, 4, 6]", result)
	}
}

func TestUnique(t *testing.T) {
	items := []string{"a", "b", "a", "c", "b"}
	result := Unique(items)

	if len(result) != 3 {
		t.Errorf("Unique() should return 3 items, got %d", len(result))
	}
}

func TestReverse(t *testing.T) {
	items := []int{1, 2, 3}
	result := Reverse(items)

	if len(result) != 3 || result[0] != 3 || result[1] != 2 || result[2] != 1 {
		t.Errorf("Reverse() = %v, want [3, 2, 1]", result)
	}
}

func TestFirstOrDefault(t *testing.T) {
	items := []int{1, 2, 3}
	result := FirstOrDefault(items, 0)
	if result != 1 {
		t.Errorf("FirstOrDefault() = %d, want 1", result)
	}

	empty := []int{}
	result = FirstOrDefault(empty, 42)
	if result != 42 {
		t.Errorf("FirstOrDefault() = %d, want 42", result)
	}
}

func TestLastOrDefault(t *testing.T) {
	items := []int{1, 2, 3}
	result := LastOrDefault(items, 0)
	if result != 3 {
		t.Errorf("LastOrDefault() = %d, want 3", result)
	}

	empty := []int{}
	result = LastOrDefault(empty, 42)
	if result != 42 {
		t.Errorf("LastOrDefault() = %d, want 42", result)
	}
}

func TestRemoveExtension(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     string
	}{
		{name: "single extension", filename: "book.cbz", want: "book"},
		{name: "compound extension keeps stem", filename: "archive.tar.gz", want: "archive.tar"},
		{name: "no extension returns original", filename: "README", want: "README"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RemoveExtension(tt.filename)
			if got != tt.want {
				t.Fatalf("RemoveExtension(%q) = %q, want %q", tt.filename, got, tt.want)
			}
		})
	}
}

func TestStringPtr(t *testing.T) {
	result := StringPtr("hello")
	if *result != "hello" {
		t.Errorf("StringPtr() = %q, want 'hello'", *result)
	}
}

func TestDereferenceString(t *testing.T) {
	s := "hello"
	result := DereferenceString(&s)
	if result != "hello" {
		t.Errorf("DereferenceString() = %q, want 'hello'", result)
	}

	result = DereferenceString(nil)
	if result != "" {
		t.Errorf("DereferenceString(nil) = %q, want ''", result)
	}
}

func TestIntPtr(t *testing.T) {
	result := IntPtr(42)
	if *result != 42 {
		t.Errorf("IntPtr() = %d, want 42", *result)
	}
}

func TestDereferenceInt(t *testing.T) {
	i := 42
	result := DereferenceInt(&i)
	if result != 42 {
		t.Errorf("DereferenceInt() = %d, want 42", result)
	}

	result = DereferenceInt(nil)
	if result != 0 {
		t.Errorf("DereferenceInt(nil) = %d, want 0", result)
	}
}

func TestBoolPtr(t *testing.T) {
	result := BoolPtr(true)
	if *result != true {
		t.Errorf("BoolPtr() = %v, want true", *result)
	}
}

func TestDereferenceBool(t *testing.T) {
	b := true
	result := DereferenceBool(&b)
	if result != true {
		t.Errorf("DereferenceBool() = %v, want true", result)
	}

	result = DereferenceBool(nil)
	if result != false {
		t.Errorf("DereferenceBool(nil) = %v, want false", result)
	}
}
