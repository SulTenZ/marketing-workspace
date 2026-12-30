package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"sync"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

// Batas PRD 20.3, per jendela 15 menit.
const (
	loginPerIdentifier = 5
	loginPerIP         = 30
	passwordPerUser    = 5
)

type Options struct {
	CSRFSecret      []byte
	RateLimitSecret []byte
	SecureCookie    bool
	// TrustRealIP hanya benar bila platform selalu menimpa header X-Real-IP.
	TrustRealIP bool
	// ProxySecret membuktikan X-UM-Client-IP berasal dari proxy web. Kosong: diabaikan.
	ProxySecret string
}

type Service struct {
	pool *pgxpool.Pool
	opts Options
}

func NewService(pool *pgxpool.Pool, opts Options) *Service { return &Service{pool, opts} }

type User struct {
	ID                 string  `json:"id"`
	Username           string  `json:"username"`
	Email              *string `json:"email"`
	DisplayName        string  `json:"display_name"`
	Role               string  `json:"role"`
	MustChangePassword bool    `json:"must_change_password"`
}

// Session adalah identitas request. token tidak pernah diserialisasi.
type Session struct {
	User          User      `json:"user"`
	CSRFToken     string    `json:"csrf_token"`
	ExpiresAt     time.Time `json:"expires_at"`
	IdleExpiresAt time.Time `json:"idle_expires_at"`

	id       string
	token    string
	csrfHash []byte
}

// dummyHash menyamakan biaya login untuk akun yang tidak ada.
var dummyHash = sync.OnceValue(func() string {
	hash, err := HashPassword("akun-yang-tidak-ada")
	if err != nil {
		panic(err)
	}
	return hash
})

func (s *Service) Login(ctx context.Context, ip, identifier, password, previousToken string) (*Session, error) {
	fields := map[string]string{}
	if n := utf8.RuneCountInString(identifier); n < 1 || n > 254 {
		fields["identifier"] = "Isi username atau email, maksimal 254 karakter."
	}
	if n := utf8.RuneCountInString(password); n < 1 || n > 128 {
		fields["password"] = "Isi password, maksimal 128 karakter."
	}
	if err := httpx.Invalid(fields); err != nil {
		return nil, err
	}
	// Dihitung sebelum verifikasi agar percobaan paralel tidak lolos dari batas.
	if err := s.Limit(ctx, "login-ip", ip, loginPerIP); err != nil {
		return nil, err
	}
	if err := s.Limit(ctx, "login-id", identifier, loginPerIdentifier); err != nil {
		return nil, err
	}

	var userID string
	var active bool
	hash := dummyHash()
	// Username tidak dapat memuat '@' dan email selalu memuatnya, jadi maksimal satu baris.
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, password_hash, is_active FROM users
		WHERE lower(username) = lower($1) OR lower(email) = lower($1)`, identifier).Scan(&userID, &hash, &active)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	match, err := VerifyPassword(hash, password)
	if err != nil {
		return nil, err
	}
	if !match || !active {
		return nil, httpx.InvalidCredentials
	}

	var session *Session
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Hash diperiksa ulang di bawah lock: reset/deaktivasi yang commit setelah
		// verifikasi tidak boleh menghasilkan sesi baru.
		var valid bool
		err := tx.QueryRow(ctx, `SELECT is_active AND password_hash = $2 FROM users WHERE id = $1 FOR SHARE`, userID, hash).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return httpx.InvalidCredentials
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, digest(previousToken)); err != nil {
			return err
		}
		session, err = s.start(ctx, tx, userID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := s.clearLimit(ctx, "login-id", identifier); err != nil {
		return nil, err
	}
	return session, nil
}

func (s *Service) ChangePassword(ctx context.Context, current *Session, oldPassword, newPassword string) (*Session, error) {
	hash, err := HashPassword(newPassword)
	if errors.Is(err, ErrPasswordLength) {
		return nil, httpx.Invalid(map[string]string{"new_password": "Password harus 6 sampai 128 karakter."})
	} else if err != nil {
		return nil, err
	}
	if newPassword == oldPassword {
		return nil, httpx.Invalid(map[string]string{"new_password": "Password baru harus berbeda dari password saat ini."})
	}
	if err := s.Limit(ctx, "password", current.User.ID, passwordPerUser); err != nil {
		return nil, err
	}
	var session *Session
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var stored string
		// Sesi diperiksa ulang: reset admin yang lebih dulu commit mencabutnya.
		err := tx.QueryRow(ctx, `
			SELECT u.password_hash FROM users u
			WHERE u.id = $1 AND u.is_active FOR UPDATE`, current.User.ID).Scan(&stored)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.SessionInvalid
		} else if err != nil {
			return err
		}
		var alive bool
		if err := tx.QueryRow(ctx, `SELECT revoked_at IS NULL FROM sessions WHERE id = $1`, current.id).Scan(&alive); err != nil {
			return err
		}
		if !alive {
			return httpx.SessionInvalid
		}
		match, err := VerifyPassword(stored, oldPassword)
		if err != nil {
			return err
		}
		if !match {
			return httpx.Invalid(map[string]string{"current_password": "Password saat ini salah."})
		}
		if _, err := tx.Exec(ctx, `
			UPDATE users SET password_hash = $2, must_change_password = false, version = version + 1, updated_at = now()
			WHERE id = $1`, current.User.ID, hash); err != nil {
			return err
		}
		if err := RevokeSessions(ctx, tx, current.User.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, actor_id, subject_user_id, entity_type, action, request_id)
			VALUES ($1, $2, $2, 'user', 'user.change_password', $3)`,
			uuid.New().String(), current.User.ID, httpx.RequestIDFrom(ctx)); err != nil {
			return err
		}
		session, err = s.start(ctx, tx, current.User.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return session, s.clearLimit(ctx, "password", current.User.ID)
}

func (s *Service) Logout(ctx context.Context, session *Session) error {
	_, err := s.pool.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, session.id)
	return err
}

// RevokeSessions dipakai dalam transaksi yang mengubah password, role, atau status akun.
func RevokeSessions(ctx context.Context, tx pgx.Tx, userID string) error {
	_, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}

func (s *Service) start(ctx context.Context, tx pgx.Tx, userID string) (*Session, error) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	if _, err := tx.Exec(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, csrf_token_hash, expires_at, idle_expires_at)
		VALUES ($1, $2, $3, $4, now() + interval '7 days', now() + interval '24 hours')`,
		uuid.New().String(), userID, digest(token), digest(s.csrfToken(token))); err != nil {
		return nil, err
	}
	return s.find(ctx, tx, token)
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Service) find(ctx context.Context, q querier, token string) (*Session, error) {
	session := Session{token: token, CSRFToken: s.csrfToken(token)}
	var stale bool
	err := q.QueryRow(ctx, `
		SELECT s.id::text, s.csrf_token_hash, s.expires_at, s.idle_expires_at, s.last_seen_at < now() - interval '5 minutes',
			u.id::text, u.username, u.email, u.display_name, u.role, u.must_change_password
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now() AND s.idle_expires_at > now() AND u.is_active`,
		digest(token)).Scan(&session.id, &session.csrfHash, &session.ExpiresAt, &session.IdleExpiresAt, &stale,
		&session.User.ID, &session.User.Username, &session.User.Email, &session.User.DisplayName, &session.User.Role, &session.User.MustChangePassword)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.SessionInvalid
	} else if err != nil {
		return nil, err
	}
	if stale {
		err := q.QueryRow(ctx, `
			UPDATE sessions SET last_seen_at = now(), idle_expires_at = LEAST(expires_at, now() + interval '24 hours')
			WHERE id = $1 AND revoked_at IS NULL RETURNING idle_expires_at`, session.id).Scan(&session.IdleExpiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.SessionInvalid
		} else if err != nil {
			return nil, err
		}
	}
	session.ExpiresAt, session.IdleExpiresAt = session.ExpiresAt.UTC(), session.IdleExpiresAt.UTC()
	return &session, nil
}

// csrfToken deterministik per sesi, sehingga auth/me tidak merusak tab lain.
func (s *Service) csrfToken(token string) string {
	mac := hmac.New(sha256.New, s.opts.CSRFSecret)
	mac.Write([]byte(token))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func digest(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}
