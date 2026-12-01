package model

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestUserRolesValue(t *testing.T) {
	tests := []struct {
		name string
		in   UserRoles
		want []UserRole
	}{
		{name: "nil slice marshals to empty array", in: nil, want: []UserRole{}},
		{name: "non-empty slice", in: UserRoles{UserRoleAdmin, UserRoleFileDownload}, want: []UserRole{UserRoleAdmin, UserRoleFileDownload}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.in.Value()
			if err != nil {
				t.Fatalf("Value() error = %v", err)
			}

			b, ok := got.([]byte)
			if !ok {
				t.Fatalf("Value() type = %T, want []byte", got)
			}

			var decoded []UserRole
			if err := json.Unmarshal(b, &decoded); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(decoded, tt.want) {
				t.Fatalf("decoded = %#v, want %#v", decoded, tt.want)
			}
		})
	}
}

func TestUserRolesScan(t *testing.T) {
	tests := []struct {
		name      string
		input     interface{}
		want      UserRoles
		wantError bool
	}{
		{name: "nil input", input: nil, want: UserRoles{}},
		{name: "valid json bytes", input: []byte(`["ADMIN","FILE_DOWNLOAD"]`), want: UserRoles{UserRoleAdmin, UserRoleFileDownload}},
		{name: "invalid type", input: 123, wantError: true},
		{name: "invalid json", input: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var roles UserRoles
			err := roles.Scan(tt.input)
			if tt.wantError {
				if err == nil {
					t.Fatal("Scan() error = nil, want non-nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			if !reflect.DeepEqual(roles, tt.want) {
				t.Fatalf("roles = %#v, want %#v", roles, tt.want)
			}
		})
	}
}

func TestStringSliceValue(t *testing.T) {
	tests := []struct {
		name string
		in   StringSlice
		want []string
	}{
		{name: "nil slice marshals to empty array", in: nil, want: []string{}},
		{name: "non-empty slice", in: StringSlice{"a", "b"}, want: []string{"a", "b"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.in.Value()
			if err != nil {
				t.Fatalf("Value() error = %v", err)
			}

			b, ok := got.([]byte)
			if !ok {
				t.Fatalf("Value() type = %T, want []byte", got)
			}

			var decoded []string
			if err := json.Unmarshal(b, &decoded); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}
			if !reflect.DeepEqual(decoded, tt.want) {
				t.Fatalf("decoded = %#v, want %#v", decoded, tt.want)
			}
		})
	}
}

func TestStringSliceScan(t *testing.T) {
	tests := []struct {
		name      string
		input     interface{}
		want      StringSlice
		wantError bool
	}{
		{name: "nil input", input: nil, want: StringSlice{}},
		{name: "valid json bytes", input: []byte(`["a","b"]`), want: StringSlice{"a", "b"}},
		{name: "valid json string", input: `["x","y"]`, want: StringSlice{"x", "y"}},
		{name: "invalid type", input: 123, wantError: true},
		{name: "invalid json", input: []byte(`not-json`), wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s StringSlice
			err := s.Scan(tt.input)
			if tt.wantError {
				if err == nil {
					t.Fatal("Scan() error = nil, want non-nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Scan() error = %v", err)
			}
			if !reflect.DeepEqual(s, tt.want) {
				t.Fatalf("slice = %#v, want %#v", s, tt.want)
			}
		})
	}
}

func TestNewContentRestrictions(t *testing.T) {
	ageRestriction := &AgeRestriction{Age: 18, Restriction: AllowExcludeExclude}

	got := NewContentRestrictions(
		ageRestriction,
		[]string{"  Safe ", "SAFE", "Allowed", "", "ban-me"},
		[]string{" BAN-ME ", " spoiler ", "SPOILER", "  "},
	)

	wantAllow := []string{"safe", "allowed"}
	wantExclude := []string{"ban-me", "spoiler"}

	if got.AgeRestriction != ageRestriction {
		t.Fatalf("AgeRestriction pointer not preserved")
	}
	if !reflect.DeepEqual(got.LabelsAllow, wantAllow) {
		t.Fatalf("LabelsAllow = %#v, want %#v", got.LabelsAllow, wantAllow)
	}
	if !reflect.DeepEqual(got.LabelsExclude, wantExclude) {
		t.Fatalf("LabelsExclude = %#v, want %#v", got.LabelsExclude, wantExclude)
	}
}

func TestContentRestrictionsIsRestricted(t *testing.T) {
	tests := []struct {
		name string
		in   ContentRestrictions
		want bool
	}{
		{name: "empty", in: ContentRestrictions{}, want: false},
		{name: "age restriction", in: ContentRestrictions{AgeRestriction: &AgeRestriction{Age: 16, Restriction: AllowExcludeAllowOnly}}, want: true},
		{name: "allow labels", in: ContentRestrictions{LabelsAllow: []string{"safe"}}, want: true},
		{name: "exclude labels", in: ContentRestrictions{LabelsExclude: []string{"spoiler"}}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.in.IsRestricted()
			if got != tt.want {
				t.Fatalf("IsRestricted() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestContentRestrictionsIsContentAllowedWithoutMetadata(t *testing.T) {
	tests := []struct {
		name         string
		restrictions ContentRestrictions
		want         bool
	}{
		{name: "unrestricted", want: true},
		{name: "positive age requires metadata", restrictions: ContentRestrictions{AgeRestriction: &AgeRestriction{Age: 12, Restriction: AllowExcludeAllowOnly}}, want: false},
		{name: "positive label requires metadata", restrictions: ContentRestrictions{LabelsAllow: []string{"safe"}}, want: false},
		{name: "negative age permits missing metadata", restrictions: ContentRestrictions{AgeRestriction: &AgeRestriction{Age: 18, Restriction: AllowExcludeExclude}}, want: true},
		{name: "negative label permits missing metadata", restrictions: ContentRestrictions{LabelsExclude: []string{"blocked"}}, want: true},
		{name: "blank labels normalize to no positive rule", restrictions: ContentRestrictions{LabelsAllow: []string{" \t "}}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.restrictions.IsContentAllowed(nil, nil); got != tt.want {
				t.Fatalf("IsContentAllowed(nil, nil)=%v, want %v", got, tt.want)
			}
		})
	}
}

func TestKomgaUserValidate(t *testing.T) {
	tests := []struct {
		name string
		user KomgaUser
		want error
	}{
		{name: "empty email", user: KomgaUser{}, want: ErrUserEmailRequired},
		{name: "valid email", user: KomgaUser{Email: "user@example.com"}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.user.Validate()
			if err != tt.want {
				t.Fatalf("Validate() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestKomgaUserHasRoleAndIsAdmin(t *testing.T) {
	u := KomgaUser{Roles: UserRoles{UserRolePageStreaming, UserRoleAdmin}}
	if !u.HasRole(UserRoleAdmin) {
		t.Fatal("HasRole(UserRoleAdmin) = false, want true")
	}
	if u.HasRole(UserRoleKoboSync) {
		t.Fatal("HasRole(UserRoleKoboSync) = true, want false")
	}
	if !u.IsAdmin() {
		t.Fatal("IsAdmin() = false, want true")
	}
}

func TestKomgaUserGetContentRestrictions(t *testing.T) {
	age := 16
	cond := string(AllowExcludeAllowOnly)

	u := KomgaUser{
		AgeRestriction: &age,
		AgeCondition:   &cond,
		LabelsAllow:    StringSlice{" Safe ", "SAFE", "spoiler", " "},
		LabelsExclude:  StringSlice{" Spoiler ", "SPOILER", ""},
	}

	got := u.GetContentRestrictions()
	if got.AgeRestriction == nil {
		t.Fatal("AgeRestriction = nil, want non-nil")
	}
	if got.AgeRestriction.Age != 16 || got.AgeRestriction.Restriction != AllowExcludeAllowOnly {
		t.Fatalf("AgeRestriction = %#v, want age=16 restriction=ALLOW_ONLY", got.AgeRestriction)
	}
	if !reflect.DeepEqual(got.LabelsAllow, []string{"safe"}) {
		t.Fatalf("LabelsAllow = %#v", got.LabelsAllow)
	}
	if !reflect.DeepEqual(got.LabelsExclude, []string{"spoiler"}) {
		t.Fatalf("LabelsExclude = %#v", got.LabelsExclude)
	}

	u.AgeCondition = nil
	got = u.GetContentRestrictions()
	if got.AgeRestriction != nil {
		t.Fatalf("AgeRestriction = %#v, want nil when AgeCondition is nil", got.AgeRestriction)
	}
}

func TestKomgaUserCanAccessAllLibraries(t *testing.T) {
	trueValue := true
	falseValue := false

	tests := []struct {
		name string
		user KomgaUser
		want bool
	}{
		{name: "admin role", user: KomgaUser{Roles: UserRoles{UserRoleAdmin}}, want: true},
		{name: "shared all true", user: KomgaUser{SharedAllLibraries: &trueValue}, want: true},
		{name: "shared all false", user: KomgaUser{SharedAllLibraries: &falseValue}, want: false},
		{name: "shared all nil", user: KomgaUser{}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.user.CanAccessAllLibraries()
			if got != tt.want {
				t.Fatalf("CanAccessAllLibraries() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKomgaUserCanAccessLibrary(t *testing.T) {
	trueValue := true
	tests := []struct {
		name      string
		user      KomgaUser
		libraryID string
		want      bool
	}{
		{
			name:      "access all libraries",
			user:      KomgaUser{SharedAllLibraries: &trueValue},
			libraryID: "lib-any",
			want:      true,
		},
		{
			name:      "restricted user with matching shared library",
			user:      KomgaUser{SharedLibraryIDs: StringSlice{"lib-1", "lib-2"}},
			libraryID: "lib-2",
			want:      true,
		},
		{
			name:      "restricted user without match",
			user:      KomgaUser{SharedLibraryIDs: StringSlice{"lib-1"}},
			libraryID: "lib-9",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.user.CanAccessLibrary(tt.libraryID)
			if got != tt.want {
				t.Fatalf("CanAccessLibrary() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKomgaUserGetAuthorizedLibraryIDs(t *testing.T) {
	trueValue := true
	admin := KomgaUser{Roles: UserRoles{UserRoleAdmin}}
	restricted := KomgaUser{SharedLibraryIDs: StringSlice{"lib-1", "lib-3"}}
	sharedAll := KomgaUser{SharedAllLibraries: &trueValue}

	tests := []struct {
		name      string
		user      KomgaUser
		requested []string
		want      []string
		wantIsNil bool
	}{
		{
			name:      "admin with nil request returns nil",
			user:      admin,
			requested: nil,
			wantIsNil: true,
		},
		{
			name:      "admin with request returns same set",
			user:      admin,
			requested: []string{"lib-2", "lib-1"},
			want:      []string{"lib-2", "lib-1"},
		},
		{
			name:      "shared-all user with nil request returns nil",
			user:      sharedAll,
			requested: nil,
			wantIsNil: true,
		},
		{
			name:      "restricted user with nil request returns shared libraries",
			user:      restricted,
			requested: nil,
			want:      []string{"lib-1", "lib-3"},
		},
		{
			name:      "restricted user with nil shared libraries denies all",
			user:      KomgaUser{},
			requested: nil,
			want:      []string{},
		},
		{
			name:      "restricted user with empty shared libraries denies all",
			user:      KomgaUser{SharedLibraryIDs: StringSlice{}},
			requested: nil,
			want:      []string{},
		},
		{
			name:      "admin with empty request denies all",
			user:      admin,
			requested: []string{},
			want:      []string{},
		},
		{
			name:      "restricted user with request returns intersection preserving request order",
			user:      restricted,
			requested: []string{"lib-3", "lib-2", "lib-1"},
			want:      []string{"lib-3", "lib-1"},
		},
		{
			name:      "restricted user no intersection",
			user:      restricted,
			requested: []string{"lib-9"},
			want:      []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.user.GetAuthorizedLibraryIDs(tt.requested)
			if tt.wantIsNil {
				if got != nil {
					t.Fatalf("GetAuthorizedLibraryIDs() = %#v, want nil", got)
				}
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("GetAuthorizedLibraryIDs() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestKomgaUserIsContentAllowed(t *testing.T) {
	tests := []struct {
		name         string
		user         KomgaUser
		ageRating    *int
		sharingLabel []string
		want         bool
	}{
		{
			name:         "no restrictions",
			user:         KomgaUser{},
			ageRating:    userIntPtr(99),
			sharingLabel: []string{"anything"},
			want:         true,
		},
		{
			name: "age allow-only allows when rating is below threshold",
			user: KomgaUser{
				AgeRestriction: userIntPtr(18),
				AgeCondition:   userStringPtr(string(AllowExcludeAllowOnly)),
			},
			ageRating: userIntPtr(17),
			want:      true,
		},
		{
			name: "age allow-only denies when rating missing",
			user: KomgaUser{
				AgeRestriction: userIntPtr(18),
				AgeCondition:   userStringPtr(string(AllowExcludeAllowOnly)),
			},
			ageRating: nil,
			want:      false,
		},
		{
			name: "label allow-only matches after trim/lower",
			user: KomgaUser{
				LabelsAllow: StringSlice{"safe"},
			},
			sharingLabel: []string{"  SAFE  "},
			want:         true,
		},
		{
			name: "label allow-only denies when no match",
			user: KomgaUser{
				LabelsAllow: StringSlice{"safe"},
			},
			sharingLabel: []string{"other"},
			want:         false,
		},
		{
			name: "age allow-only and label allow-only use OR semantics",
			user: KomgaUser{
				AgeRestriction: userIntPtr(12),
				AgeCondition:   userStringPtr(string(AllowExcludeAllowOnly)),
				LabelsAllow:    StringSlice{"safe"},
			},
			ageRating:    userIntPtr(16),
			sharingLabel: []string{"SAFE"},
			want:         true,
		},
		{
			name: "age match permits content without allowed label",
			user: KomgaUser{
				AgeRestriction: userIntPtr(12),
				AgeCondition:   userStringPtr(string(AllowExcludeAllowOnly)),
				LabelsAllow:    StringSlice{"safe"},
			},
			ageRating: userIntPtr(12),
			want:      true,
		},
		{
			name: "label match permits missing age",
			user: KomgaUser{
				AgeRestriction: userIntPtr(12),
				AgeCondition:   userStringPtr(string(AllowExcludeAllowOnly)),
				LabelsAllow:    StringSlice{" SAFE "},
			},
			sharingLabel: []string{"safe"},
			want:         true,
		},
		{
			name: "positive restrictions deny missing age and empty labels",
			user: KomgaUser{
				AgeRestriction: userIntPtr(12),
				AgeCondition:   userStringPtr(string(AllowExcludeAllowOnly)),
				LabelsAllow:    StringSlice{"safe"},
			},
			want: false,
		},
		{
			name: "age exclude denies at boundary",
			user: KomgaUser{
				AgeRestriction: userIntPtr(18),
				AgeCondition:   userStringPtr(string(AllowExcludeExclude)),
			},
			ageRating: userIntPtr(18),
			want:      false,
		},
		{
			name: "age exclude allows below threshold",
			user: KomgaUser{
				AgeRestriction: userIntPtr(18),
				AgeCondition:   userStringPtr(string(AllowExcludeExclude)),
			},
			ageRating: userIntPtr(17),
			want:      true,
		},
		{
			name: "label exclude denies after allow passes",
			user: KomgaUser{
				LabelsAllow:   StringSlice{"safe"},
				LabelsExclude: StringSlice{"spoiler"},
			},
			sharingLabel: []string{"safe", "Spoiler"},
			want:         false,
		},
		{
			name: "age exclusion wins over label allowance",
			user: KomgaUser{
				AgeRestriction: userIntPtr(18),
				AgeCondition:   userStringPtr(string(AllowExcludeExclude)),
				LabelsAllow:    StringSlice{"safe"},
			},
			ageRating:    userIntPtr(18),
			sharingLabel: []string{"safe"},
			want:         false,
		},
		{
			name: "normalized label exclusion wins over age allowance",
			user: KomgaUser{
				AgeRestriction: userIntPtr(18),
				AgeCondition:   userStringPtr(string(AllowExcludeAllowOnly)),
				LabelsExclude:  StringSlice{" SPOILER "},
			},
			ageRating:    userIntPtr(12),
			sharingLabel: []string{"spoiler"},
			want:         false,
		},
		{
			name: "negative restrictions permit missing metadata",
			user: KomgaUser{
				AgeRestriction: userIntPtr(18),
				AgeCondition:   userStringPtr(string(AllowExcludeExclude)),
				LabelsExclude:  StringSlice{"spoiler"},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.user.IsContentAllowed(tt.ageRating, tt.sharingLabel)
			if got != tt.want {
				t.Fatalf("IsContentAllowed() = %v, want %v", got, tt.want)
			}
		})
	}
}

func userIntPtr(v int) *int {
	return &v
}

func userStringPtr(v string) *string {
	return &v
}
