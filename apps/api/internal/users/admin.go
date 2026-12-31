package users

import (
	"context"
	"crypto/hmac"
	"errors"
	"fmt"
	"regexp"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"unggulmart/marketing-workspace/apps/api/internal/auth"
	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

// adminPerActor membatasi mutasi administrasi per 15 menit (PRD 20.3).
const adminPerActor = 20

var timePattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

type Service struct {
	pool     *pgxpool.Pool
	sessions *auth.Service
	key      []byte
}

func NewService(pool *pgxpool.Pool, sessions *auth.Service, idempotencySecret []byte) *Service {
	return &Service{pool, sessions, idempotencySecret}
}

type Account struct {
	ID                 string    `json:"id"`
	Username           string    `json:"username"`
	Email              *string   `json:"email"`
	DisplayName        string    `json:"display_name"`
	Role               string    `json:"role"`
	IsActive           bool      `json:"is_active"`
	MustChangePassword bool      `json:"must_change_password"`
	Version            int64     `json:"version"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

const accountColumns = `id::text, username, email, display_name, role, is_active, must_change_password, version, created_at, updated_at`

func scanAccount(row pgx.CollectableRow) (Account, error) {
	account, err := pgx.RowToStructByPos[Account](row)
	account.CreatedAt, account.UpdatedAt = account.CreatedAt.UTC(), account.UpdatedAt.UTC()
	return account, err
}

type Settings struct {
	DefaultReminderTime string    `json:"default_reminder_time"`
	Version             int64     `json:"version"`
	UpdatedBy           *string   `json:"updated_by"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type CreateInput struct {
	Username          string  `json:"username"`
	Email             *string `json:"email"`
	DisplayName       string  `json:"display_name"`
	Role              string  `json:"role"`
	TemporaryPassword string  `json:"temporary_password"`
}

type UpdateInput struct {
	ExpectedVersion int64                    `json:"expected_version"`
	Username        command.Optional[string] `json:"username"`
	Email           command.Optional[string] `json:"email"`
	DisplayName     command.Optional[string] `json:"display_name"`
	Role            command.Optional[string] `json:"role"`
	IsActive        command.Optional[bool]   `json:"is_active"`
}

func (s *Service) Create(ctx context.Context, cmd command.Command, input CreateInput) (Account, error) {
	var none Account
	email := ""
	if input.Email != nil {
		email = *input.Email
	}
	hash, hashErr := auth.HashPassword(input.TemporaryPassword)
	fields := map[string]string{}
	note(fields, "username", checkUsername(input.Username))
	note(fields, "display_name", checkDisplayName(input.DisplayName))
	note(fields, "email", checkEmail(email))
	note(fields, "role", checkRole(input.Role))
	note(fields, "temporary_password", hashErr)
	if err := httpx.Invalid(fields); err != nil {
		return none, err
	}
	return s.mutateAccount(ctx, cmd, uuid.New().String(), func(tx pgx.Tx, id string) (entry, error) {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, username, email, display_name, password_hash, role)
			VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6)`, id, input.Username, email, input.DisplayName, hash, input.Role)
		return entry{action: "user.create"}, err
	})
}

func (s *Service) Update(ctx context.Context, cmd command.Command, id string, input UpdateInput) (Account, error) {
	var none Account
	fields := map[string]string{}
	if input.ExpectedVersion < 1 {
		fields["expected_version"] = "Versi data wajib diisi."
	}
	checkOptional(fields, "username", input.Username, checkUsername)
	checkOptional(fields, "display_name", input.DisplayName, checkDisplayName)
	checkOptional(fields, "role", input.Role, checkRole)
	if input.IsActive.Set && input.IsActive.Value == nil {
		fields["is_active"] = "Status akun wajib diisi."
	}
	if input.Email.Value != nil {
		note(fields, "email", checkEmail(*input.Email.Value))
	}
	if !input.Username.Set && !input.Email.Set && !input.DisplayName.Set && !input.Role.Set && !input.IsActive.Set {
		fields["expected_version"] = "Tidak ada perubahan yang dikirim."
	}
	if err := httpx.Invalid(fields); err != nil {
		return none, err
	}
	return s.mutateAccount(ctx, cmd, id, func(tx pgx.Tx, id string) (entry, error) {
		before, err := lockAccount(ctx, tx, id, input.ExpectedVersion)
		if err != nil {
			return entry{}, err
		}
		after := before
		assign(&after.Username, input.Username)
		assign(&after.DisplayName, input.DisplayName)
		assign(&after.Role, input.Role)
		assign(&after.IsActive, input.IsActive)
		email := input.Email.Value
		if !input.Email.Set {
			email = before.Email
		} else if email != nil && *email == "" {
			email = nil
		}
		if before.IsActive && before.Role == "supervisor" && !(after.IsActive && after.Role == "supervisor") {
			var others bool
			// Aman tanpa lock tambahan: semua mutasi admin sudah antre pada workspace_settings.
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM users WHERE id <> $1 AND is_active AND role = 'supervisor')`, id).Scan(&others); err != nil {
				return entry{}, err
			}
			if !others {
				return entry{}, httpx.LastSupervisor
			}
		}
		if before.IsActive && !after.IsActive {
			if err := rejectResponsibilities(ctx, tx, id); err != nil {
				return entry{}, err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE users SET username = $2, email = $3, display_name = $4, role = $5, is_active = $6,
				version = version + 1, updated_at = now() WHERE id = $1`,
			id, after.Username, email, after.DisplayName, after.Role, after.IsActive); err != nil {
			return entry{}, err
		}
		if before.Role != after.Role || before.IsActive != after.IsActive {
			if err := auth.RevokeSessions(ctx, tx, id); err != nil {
				return entry{}, err
			}
		}
		return entry{action: "user.update", before: snapshot(before)}, nil
	})
}

func (s *Service) ResetPassword(ctx context.Context, cmd command.Command, id, password string, version int64) (Account, error) {
	hash, err := auth.HashPassword(password)
	fields := map[string]string{}
	note(fields, "temporary_password", err)
	if version < 1 {
		fields["expected_version"] = "Versi data wajib diisi."
	}
	if err := httpx.Invalid(fields); err != nil {
		return Account{}, err
	}
	return s.mutateAccount(ctx, cmd, id, func(tx pgx.Tx, id string) (entry, error) {
		if _, err := lockAccount(ctx, tx, id, version); err != nil {
			return entry{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE users SET password_hash = $2, must_change_password = true, version = version + 1, updated_at = now()
			WHERE id = $1`, id, hash); err != nil {
			return entry{}, err
		}
		return entry{action: "user.reset_password"}, auth.RevokeSessions(ctx, tx, id)
	})
}

func (s *Service) Settings(ctx context.Context) (Settings, error) {
	return readSettings(ctx, s.pool)
}

func (s *Service) UpdateSettings(ctx context.Context, cmd command.Command, reminder string, version int64) (Settings, error) {
	fields := map[string]string{}
	if !timePattern.MatchString(reminder) {
		fields["default_reminder_time"] = "Gunakan format jam HH:MM."
	}
	if version < 1 {
		fields["expected_version"] = "Versi data wajib diisi."
	}
	if err := httpx.Invalid(fields); err != nil {
		return Settings{}, err
	}
	var result Settings
	err := s.mutate(ctx, cmd, func(tx pgx.Tx, replay *string) (entry, error) {
		if replay != nil {
			return entry{}, nil
		}
		before, err := readSettings(ctx, tx)
		if err != nil {
			return entry{}, err
		}
		if before.Version != version {
			return entry{}, httpx.VersionConflict
		}
		_, err = tx.Exec(ctx, `
			UPDATE workspace_settings SET default_reminder_time = $1::text::time, version = version + 1, updated_by = $2, updated_at = now()
			WHERE id = 1`, reminder, cmd.Actor.User.ID)
		return entry{
			entity: "workspace_settings", action: "settings.update",
			before: map[string]any{"default_reminder_time": before.DefaultReminderTime},
			after:  map[string]any{"default_reminder_time": reminder},
		}, err
	}, func(tx pgx.Tx) (err error) {
		result, err = readSettings(ctx, tx)
		return err
	})
	return result, err
}

// mutateAccount menjalankan aksi terhadap satu akun lalu mengembalikan keadaan terkininya.
func (s *Service) mutateAccount(ctx context.Context, cmd command.Command, id string, action func(pgx.Tx, string) (entry, error)) (Account, error) {
	var result Account
	err := s.mutate(ctx, cmd, func(tx pgx.Tx, replay *string) (entry, error) {
		if replay != nil {
			id = *replay
			return entry{}, nil
		}
		change, err := action(tx, id)
		if err != nil {
			return entry{}, err
		}
		after, err := readAccount(ctx, tx, id)
		change.entity, change.subject, change.after = "user", &id, snapshot(after)
		return change, err
	}, func(tx pgx.Tx) (err error) {
		result, err = readAccount(ctx, tx, id)
		return err
	})
	var conflict *pgconn.PgError
	if errors.As(err, &conflict) && conflict.Code == "23505" {
		field := map[string]string{"users_username_key": "username", "users_email_key": "email"}[conflict.ConstraintName]
		if field != "" {
			return result, &httpx.Problem{Code: httpx.IdentifierTaken, Fields: map[string]string{field: "Sudah dipakai akun lain."}}
		}
	}
	return result, err
}

type entry struct {
	entity, action string
	subject        *string
	before, after  map[string]any
}

// mutate mengantrekan semua mutasi admin pada lock workspace_settings, memeriksa
// ulang actor, menangani replay, dan menulis audit dalam transaksi yang sama.
// Pada replay, action menerima subjek aksi semula (kosong untuk settings).
func (s *Service) mutate(ctx context.Context, cmd command.Command, action func(tx pgx.Tx, replay *string) (entry, error), read func(pgx.Tx) error) error {
	fingerprint, err := cmd.Fingerprint(s.key)
	if err != nil {
		return err
	}
	if err := s.sessions.Limit(ctx, "admin", cmd.Actor.User.ID, adminPerActor); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT FROM workspace_settings WHERE id = 1 FOR UPDATE`); err != nil {
			return err
		}
		// Role dapat dicabut di antara middleware dan lock.
		var allowed bool
		if err := tx.QueryRow(ctx, `SELECT is_active AND role = 'supervisor' FROM users WHERE id = $1`, cmd.Actor.User.ID).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return httpx.Forbidden
		}
		var stored []byte
		var subject string
		err := tx.QueryRow(ctx, `
			SELECT request_fingerprint, COALESCE(subject_user_id::text, '') FROM audit_logs
			WHERE actor_id = $1 AND operation_key = $2`, cmd.Actor.User.ID, cmd.Key).Scan(&stored, &subject)
		if err == nil {
			if !hmac.Equal(stored, fingerprint) {
				return httpx.IdempotencyConflict
			}
			if _, err := action(tx, &subject); err != nil {
				return err
			}
			return read(tx)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		change, err := action(tx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, actor_id, subject_user_id, entity_type, action, before_data, after_data, request_id, operation_key, request_fingerprint)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			uuid.New().String(), cmd.Actor.User.ID, change.subject, change.entity, change.action, change.before, change.after,
			httpx.RequestIDFrom(ctx), cmd.Key, fingerprint); err != nil {
			return err
		}
		return read(tx)
	})
}

func lockAccount(ctx context.Context, tx pgx.Tx, id string, version int64) (Account, error) {
	if _, err := tx.Exec(ctx, `SELECT FROM users WHERE id = $1 FOR UPDATE`, id); err != nil {
		return Account{}, err
	}
	account, err := readAccount(ctx, tx, id)
	if err == nil && account.Version != version {
		err = httpx.VersionConflict
	}
	return account, err
}

// rejectResponsibilities mencakup tugas sebagai PIC, review yang menunggu, dan event yang belum
// berakhir. Ia berjalan setelah lock FOR UPDATE akun. Assignment mengunci akun yang sama
// FOR SHARE, sehingga tugas baru pasti sudah commit atau akan melihat akun nonaktif.
func rejectResponsibilities(ctx context.Context, tx pgx.Tx, id string) error {
	var count int
	var sample *string
	if err := tx.QueryRow(ctx, `
		SELECT count(*), string_agg('TASK-' || number, ', ' ORDER BY number) FILTER (WHERE rank <= 5)
		FROM (SELECT number, row_number() OVER (ORDER BY number) AS rank FROM tasks
			WHERE archived_at IS NULL AND (assignee_id = $1 AND status <> 'done' OR reviewer_id = $1 AND status = 'review')) open`, id).Scan(&count, &sample); err != nil {
		return err
	}
	if count > 0 {
		return &httpx.Problem{Code: httpx.ActiveResponsibilities, Fields: map[string]string{
			"is_active": fmt.Sprintf("Masih memegang %d tugas terbuka atau review, antara lain %s. Pindahkan atau selesaikan dahulu.", count, *sample),
		}}
	}
	if err := tx.QueryRow(ctx, `
		SELECT count(*), min(title) FROM calendar_events
		WHERE pic_id = $1 AND archived_at IS NULL
			AND COALESCE(ends_at, end_date::timestamp AT TIME ZONE 'Asia/Makassar') > now()`, id).Scan(&count, &sample); err != nil {
		return err
	}
	if count > 0 {
		return &httpx.Problem{Code: httpx.ActiveResponsibilities, Fields: map[string]string{
			"is_active": fmt.Sprintf("Masih memegang %d event yang belum berakhir, antara lain %s. Pindahkan dahulu.", count, *sample),
		}}
	}
	return nil
}

func readAccount(ctx context.Context, tx pgx.Tx, id string) (Account, error) {
	rows, _ := tx.Query(ctx, `SELECT `+accountColumns+` FROM users WHERE id = $1`, id)
	account, err := pgx.CollectExactlyOneRow(rows, scanAccount)
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpx.NotFound
	}
	return account, err
}

func readSettings(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) (Settings, error) {
	var out Settings
	err := q.QueryRow(ctx, `
		SELECT to_char(default_reminder_time, 'HH24:MI'), version, updated_by::text, updated_at
		FROM workspace_settings WHERE id = 1`).Scan(&out.DefaultReminderTime, &out.Version, &out.UpdatedBy, &out.UpdatedAt)
	out.UpdatedAt = out.UpdatedAt.UTC()
	return out, err
}

// snapshot sengaja tanpa email; hanya data yang perlu untuk menelusuri perubahan akun.
func snapshot(a Account) map[string]any {
	return map[string]any{
		"username": a.Username, "display_name": a.DisplayName, "role": a.Role,
		"is_active": a.IsActive, "has_email": a.Email != nil,
	}
}

func checkRole(value string) error {
	if value != "supervisor" && value != "staff" {
		return errors.New("pilih peran Supervisor atau Staff")
	}
	return nil
}

func checkOptional(fields map[string]string, name string, value command.Optional[string], check func(string) error) {
	if !value.Set {
		return
	}
	input := ""
	if value.Value != nil {
		input = *value.Value
	}
	note(fields, name, check(input))
}

func note(fields map[string]string, name string, err error) {
	if err != nil {
		text := err.Error()
		fields[name] = string(text[0]-'a'+'A') + text[1:] + "."
	}
}

func assign[T any](target *T, value command.Optional[T]) {
	if value.Set {
		*target = *value.Value
	}
}
