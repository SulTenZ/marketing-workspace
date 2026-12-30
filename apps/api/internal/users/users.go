// Package users mengelola akun internal. Tidak ada registrasi publik.
package users

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUsername            = errors.New("username harus 1 sampai 64 karakter tanpa spasi atau @")
	ErrDisplayName         = errors.New("nama tampilan harus 1 sampai 100 karakter")
	ErrEmail               = errors.New("email tidak valid")
	ErrAlreadyBootstrapped = errors.New("sudah ada akun; bootstrap hanya untuk database kosong")

	usernamePattern = regexp.MustCompile(`^[^@\s]{1,64}$`)
)

// Profile mengikuti batas input openapi.yaml. Email kosong berarti tidak diisi.
type Profile struct {
	Username    string
	DisplayName string
	Email       string
}

func (p Profile) Validate() error {
	return cmp.Or(checkUsername(p.Username), checkDisplayName(p.DisplayName), checkEmail(p.Email))
}

func checkUsername(value string) error {
	if !utf8.ValidString(value) || !usernamePattern.MatchString(value) {
		return ErrUsername
	}
	return nil
}

func checkDisplayName(value string) error {
	if !utf8.ValidString(value) || strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > 100 {
		return ErrDisplayName
	}
	return nil
}

func checkEmail(value string) error {
	if value == "" {
		return nil
	}
	if address, err := mail.ParseAddress(value); err != nil || address.Address != value || len(value) > 254 {
		return ErrEmail
	}
	return nil
}

// BootstrapSupervisor membuat akun pertama. Password-nya sementara:
// must_change_password memakai default true dari schema.
func BootstrapSupervisor(ctx context.Context, pool *pgxpool.Pool, profile Profile, passwordHash string) error {
	if err := profile.Validate(); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Baris settings adalah lock administrasi bersama (PRD 13.4): bootstrap kedua
		// menunggu di sini lalu melihat akun yang sudah commit.
		var locked int
		if err := tx.QueryRow(ctx, `SELECT id FROM workspace_settings WHERE id = 1 FOR UPDATE`).Scan(&locked); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM users)`).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrAlreadyBootstrapped
		}
		id := uuid.New().String()
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, username, email, display_name, password_hash, role)
			VALUES ($1, $2, NULLIF($3, ''), $4, $5, 'supervisor')`,
			id, profile.Username, profile.Email, profile.DisplayName, passwordHash); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, subject_user_id, entity_type, action, after_data, request_id)
			VALUES ($1, $2, 'user', 'user.bootstrap',
				jsonb_build_object('username', $3::text, 'display_name', $4::text, 'role', 'supervisor'), $5)`,
			uuid.New().String(), id, profile.Username, profile.DisplayName, "cli_"+rand.Text())
		return err
	})
}
