package postgres

import "reflect"

// ptr is a generic pointer helper function for tests
func ptr[T any](v T) *T {
	return &v
}

// argsEqual checks if two slices of interfaces are equal
func argsEqual(a, b []interface{}) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}
