package startup

import (
	"context"
	"errors"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

type stubUserRepo struct {
	findAllFn     func(ctx context.Context) ([]*model.KomgaUser, error)
	upsertFn      func(ctx context.Context, user *model.KomgaUser) error
	findByIDFn    func(ctx context.Context, id string) (*model.KomgaUser, error)
	findByEmailFn func(ctx context.Context, email string) (*model.KomgaUser, error)
	existsByEmail func(ctx context.Context, email string) (bool, error)
	countFn       func(ctx context.Context) (int64, error)
	deleteFn      func(ctx context.Context, id string) error
	upsertedUsers []*model.KomgaUser
}

func (s *stubUserRepo) Upsert(ctx context.Context, user *model.KomgaUser) error {
	s.upsertedUsers = append(s.upsertedUsers, user)
	if s.upsertFn != nil {
		return s.upsertFn(ctx, user)
	}
	return nil
}

func (s *stubUserRepo) Delete(ctx context.Context, id string) error {
	if s.deleteFn != nil {
		return s.deleteFn(ctx, id)
	}
	return nil
}

func (s *stubUserRepo) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	if s.findByIDFn != nil {
		return s.findByIDFn(ctx, id)
	}
	return nil, nil
}

func (s *stubUserRepo) FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error) {
	if s.findByEmailFn != nil {
		return s.findByEmailFn(ctx, email)
	}
	return nil, nil
}

func (s *stubUserRepo) FindAll(ctx context.Context) ([]*model.KomgaUser, error) {
	if s.findAllFn != nil {
		return s.findAllFn(ctx)
	}
	return []*model.KomgaUser{}, nil
}

func (s *stubUserRepo) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	if s.existsByEmail != nil {
		return s.existsByEmail(ctx, email)
	}
	return false, nil
}

func (s *stubUserRepo) Count(ctx context.Context) (int64, error) {
	if s.countFn != nil {
		return s.countFn(ctx)
	}
	return 0, nil
}

type stubPasswordEncoder struct {
	encodeFn func(rawPassword string) (string, error)
}

func (s stubPasswordEncoder) Encode(rawPassword string) (string, error) {
	if s.encodeFn != nil {
		return s.encodeFn(rawPassword)
	}
	return "hashed:" + rawPassword, nil
}

func (s stubPasswordEncoder) Matches(rawPassword, encodedPassword string) bool {
	return encodedPassword == "hashed:"+rawPassword
}

func TestInitialUserController_EnsureInitialUser(t *testing.T) {
	ctx := context.Background()

	t.Run("skip when users already exist", func(t *testing.T) {
		repo := &stubUserRepo{
			findAllFn: func(ctx context.Context) ([]*model.KomgaUser, error) {
				return []*model.KomgaUser{{ID: "u1", Email: "a@example.com"}}, nil
			},
		}
		controller := NewInitialUserController(repo, stubPasswordEncoder{})

		if err := controller.EnsureInitialUser(ctx); err != nil {
			t.Fatalf("EnsureInitialUser returned error: %v", err)
		}
		if len(repo.upsertedUsers) != 0 {
			t.Fatalf("expected no upsert when users already exist, got %d", len(repo.upsertedUsers))
		}
	})

	t.Run("create initial admin when no users", func(t *testing.T) {
		repo := &stubUserRepo{}
		controller := NewInitialUserController(repo, stubPasswordEncoder{})

		if err := controller.EnsureInitialUser(ctx); err != nil {
			t.Fatalf("EnsureInitialUser returned error: %v", err)
		}
		if len(repo.upsertedUsers) != 1 {
			t.Fatalf("expected one upserted user, got %d", len(repo.upsertedUsers))
		}

		admin := repo.upsertedUsers[0]
		if admin.Email != "admin@komga.local" {
			t.Fatalf("admin email = %q", admin.Email)
		}
		if admin.Password != "hashed:admin123" {
			t.Fatalf("admin password = %q", admin.Password)
		}
		if !admin.HasRole(model.UserRoleAdmin) {
			t.Fatalf("expected admin role in %v", admin.Roles)
		}
	})

	t.Run("propagate find all error", func(t *testing.T) {
		repo := &stubUserRepo{
			findAllFn: func(ctx context.Context) ([]*model.KomgaUser, error) {
				return nil, errors.New("db failed")
			},
		}
		controller := NewInitialUserController(repo, stubPasswordEncoder{})

		err := controller.EnsureInitialUser(ctx)
		if err == nil || err.Error() != "db failed" {
			t.Fatalf("expected db failed error, got %v", err)
		}
	})

	t.Run("propagate encoder error", func(t *testing.T) {
		repo := &stubUserRepo{}
		controller := NewInitialUserController(repo, stubPasswordEncoder{
			encodeFn: func(rawPassword string) (string, error) {
				return "", errors.New("encode failed")
			},
		})

		err := controller.EnsureInitialUser(ctx)
		if err == nil || err.Error() != "encode failed" {
			t.Fatalf("expected encode failed error, got %v", err)
		}
	})

	t.Run("propagate upsert error", func(t *testing.T) {
		repo := &stubUserRepo{
			upsertFn: func(ctx context.Context, user *model.KomgaUser) error {
				return errors.New("upsert failed")
			},
		}
		controller := NewInitialUserController(repo, stubPasswordEncoder{})

		err := controller.EnsureInitialUser(ctx)
		if err == nil || err.Error() != "upsert failed" {
			t.Fatalf("expected upsert failed error, got %v", err)
		}
	})
}

func TestInitialUserController_IsClaimed(t *testing.T) {
	ctx := context.Background()

	t.Run("true when users exist", func(t *testing.T) {
		repo := &stubUserRepo{findAllFn: func(ctx context.Context) ([]*model.KomgaUser, error) {
			return []*model.KomgaUser{{ID: "u1"}}, nil
		}}
		controller := NewInitialUserController(repo, stubPasswordEncoder{})

		claimed, err := controller.IsClaimed(ctx)
		if err != nil {
			t.Fatalf("IsClaimed returned error: %v", err)
		}
		if !claimed {
			t.Fatal("expected claimed=true")
		}
	})

	t.Run("false when no users", func(t *testing.T) {
		repo := &stubUserRepo{}
		controller := NewInitialUserController(repo, stubPasswordEncoder{})

		claimed, err := controller.IsClaimed(ctx)
		if err != nil {
			t.Fatalf("IsClaimed returned error: %v", err)
		}
		if claimed {
			t.Fatal("expected claimed=false")
		}
	})

	t.Run("propagates error", func(t *testing.T) {
		repo := &stubUserRepo{findAllFn: func(ctx context.Context) ([]*model.KomgaUser, error) {
			return nil, errors.New("db down")
		}}
		controller := NewInitialUserController(repo, stubPasswordEncoder{})

		claimed, err := controller.IsClaimed(ctx)
		if err == nil || err.Error() != "db down" {
			t.Fatalf("expected db down error, got %v", err)
		}
		if claimed {
			t.Fatal("expected claimed=false when error")
		}
	})
}

func TestInitialUserController_ClaimAdmin(t *testing.T) {
	ctx := context.Background()

	t.Run("reject when already claimed", func(t *testing.T) {
		repo := &stubUserRepo{findAllFn: func(ctx context.Context) ([]*model.KomgaUser, error) {
			return []*model.KomgaUser{{ID: "existing"}}, nil
		}}
		controller := NewInitialUserController(repo, stubPasswordEncoder{})

		user, err := controller.ClaimAdmin(ctx, "admin@example.com", "pass")
		if !errors.Is(err, model.ErrUserEmailExists) {
			t.Fatalf("expected ErrUserEmailExists, got %v", err)
		}
		if user != nil {
			t.Fatalf("expected nil user, got %#v", user)
		}
	})

	t.Run("create admin with provided credentials", func(t *testing.T) {
		repo := &stubUserRepo{}
		controller := NewInitialUserController(repo, stubPasswordEncoder{})

		user, err := controller.ClaimAdmin(ctx, "owner@example.com", "secret")
		if err != nil {
			t.Fatalf("ClaimAdmin returned error: %v", err)
		}
		if user == nil {
			t.Fatal("expected non-nil user")
		}
		if user.Email != "owner@example.com" {
			t.Fatalf("user email = %q", user.Email)
		}
		if user.Password != "hashed:secret" {
			t.Fatalf("user password = %q", user.Password)
		}
		if !user.IsAdmin() {
			t.Fatal("expected claimed user to have admin role")
		}
		if len(repo.upsertedUsers) != 1 {
			t.Fatalf("expected one upsert call, got %d", len(repo.upsertedUsers))
		}
	})

	t.Run("propagate encode error", func(t *testing.T) {
		repo := &stubUserRepo{}
		controller := NewInitialUserController(repo, stubPasswordEncoder{
			encodeFn: func(rawPassword string) (string, error) {
				return "", errors.New("hash error")
			},
		})

		user, err := controller.ClaimAdmin(ctx, "owner@example.com", "secret")
		if err == nil || err.Error() != "hash error" {
			t.Fatalf("expected hash error, got %v", err)
		}
		if user != nil {
			t.Fatalf("expected nil user on error, got %#v", user)
		}
	})
}
