package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/auth"
	"sim-tcb/internal/db/sqlc"
)

var (
	ErrInvalidCredentials = errors.New("Kata sandi salah.")
	ErrPasswordMismatch   = errors.New("Konfirmasi kata sandi baru tidak cocok.")
	ErrEmptyPassword      = errors.New("Kata sandi wajib diisi.")
)

type AuthService struct {
	q *sqlc.Queries
}

func NewAuthService(pool *pgxpool.Pool) *AuthService {
	return &AuthService{q: sqlc.New(pool)}
}

func (s *AuthService) Authenticate(ctx context.Context, password string) (sqlc.Pengguna, error) {
	if password == "" {
		return sqlc.Pengguna{}, ErrEmptyPassword
	}

	owner, err := s.q.GetOwnerAccount(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Pengguna{}, ErrInvalidCredentials
		}
		return sqlc.Pengguna{}, fmt.Errorf("get owner account: %w", err)
	}

	ok, err := auth.VerifyPassword(password, owner.PasswordHash)
	if err != nil {
		return sqlc.Pengguna{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return sqlc.Pengguna{}, ErrInvalidCredentials
	}
	return owner, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, ownerID int32, currentPassword, newPassword, confirmPassword string) error {
	if currentPassword == "" || newPassword == "" || confirmPassword == "" {
		return ErrEmptyPassword
	}
	if newPassword != confirmPassword {
		return ErrPasswordMismatch
	}
	if err := auth.ValidatePasswordLength(newPassword); err != nil {
		return err
	}

	owner, err := s.q.GetPenggunaByID(ctx, ownerID)
	if err != nil {
		return fmt.Errorf("load owner account: %w", err)
	}

	ok, err := auth.VerifyPassword(currentPassword, owner.PasswordHash)
	if err != nil {
		return fmt.Errorf("verify current password: %w", err)
	}
	if !ok {
		return errors.New("Kata sandi saat ini tidak sesuai.")
	}

	newHash, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	if err := s.q.UpdatePenggunaPassword(ctx, sqlc.UpdatePenggunaPasswordParams{
		IDPengguna:   ownerID,
		PasswordHash: newHash,
	}); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	return nil
}
