package postgres

import (
	"reflect"
	"strings"
	"testing"
)

func TestReferentialBuildLibraryFilterEmpty(t *testing.T) {
	repo := &ReferentialRepository{}

	clause, args := repo.buildLibraryFilter("s.library_id", nil, 1)
	if clause != "" {
		t.Fatalf("expected empty clause, got %q", clause)
	}
	if args != nil {
		t.Fatalf("expected nil args, got %v", args)
	}
}

func TestReferentialBuildLibraryFilterParameterized(t *testing.T) {
	repo := &ReferentialRepository{}
	libraryIDs := []string{"lib-1", "lib' OR 1=1 --"}

	clause, args := repo.buildLibraryFilter("s.library_id", libraryIDs, 3)

	wantClause := " AND s.library_id = ANY($3::text[])"
	if clause != wantClause {
		t.Fatalf("unexpected clause: got %q, want %q", clause, wantClause)
	}
	if strings.Contains(clause, "lib-1") || strings.Contains(clause, "OR 1=1") {
		t.Fatalf("library IDs must not be interpolated into SQL: %q", clause)
	}
	if len(args) != 1 {
		t.Fatalf("expected one args entry, got %d (%v)", len(args), args)
	}

	idsArg, ok := args[0].([]string)
	if !ok {
		t.Fatalf("expected args[0] to be []string, got %T", args[0])
	}
	if !reflect.DeepEqual(idsArg, libraryIDs) {
		t.Fatalf("unexpected library IDs arg: got %v, want %v", idsArg, libraryIDs)
	}
}

func TestReferentialIntersectLibraryIDs(t *testing.T) {
	repo := &ReferentialRepository{}

	got := repo.intersectLibraryIDs([]string{"lib-a", "lib-b", "lib-c"}, []string{"lib-b", "lib-x"})
	want := []string{"lib-b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected intersection: got %v, want %v", got, want)
	}
}
