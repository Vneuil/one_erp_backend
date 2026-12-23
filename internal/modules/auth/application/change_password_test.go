package application

import (
	"context"
	"testing"

	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/google/uuid"
)

type changePasswordRepo struct {
	userDomain.UserRepository
	user    *userDomain.User
	updated bool
}

func (r *changePasswordRepo) GetByID(_ context.Context, _ uuid.UUID) (*userDomain.User, error) {
	return r.user, nil
}

func (r *changePasswordRepo) Update(_ context.Context, _ *userDomain.User) error {
	r.updated = true
	return nil
}

func TestChangePassword(t *testing.T) {
	hash, err := utils.HashPassword("lama123")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, current, next string
		ok                  bool
	}{
		{"success", "lama123", "baru456", true},
		{"wrong current password", "salah", "baru456", false},
		{"too short", "lama123", "abc", false},
		{"same as current", "lama123", "lama123", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &changePasswordRepo{user: &userDomain.User{
				BaseEntity:   types.BaseEntity{ID: uuid.New()},
				PasswordHash: hash,
				IsActive:     true,
			}}
			uc := &authUseCase{userRepo: repo, resetTokenRepo: stubResetRepo{}}

			err := uc.ChangePassword(context.Background(), repo.user.ID,
				ChangePasswordDTO{CurrentPassword: tc.current, NewPassword: tc.next})

			if (err == nil) != tc.ok || repo.updated != tc.ok {
				t.Fatalf("err=%v updated=%v, want ok=%v", err, repo.updated, tc.ok)
			}
			if tc.ok && !utils.CheckPasswordHash(tc.next, repo.user.PasswordHash) {
				t.Fatal("new password was not stored")
			}
		})
	}
}
