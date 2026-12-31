package events

import (
	"context"
	"crypto/hmac"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

const inactivePic = "Pilih penanggung jawab yang aktif."

type Service struct {
	pool *pgxpool.Pool
	key  []byte
}

func NewService(pool *pgxpool.Pool, idempotencySecret []byte) *Service {
	return &Service{pool, idempotencySecret}
}

// entry adalah satu baris audit. action kosong berarti tidak ada yang berubah.
type entry struct {
	eventID, action, reason string
	before, after           map[string]any
}

func (s *Service) Create(ctx context.Context, cmd command.Command, input CreateInput) (Event, error) {
	fields := map[string]string{}
	next := content{
		input.Title, input.Description, input.Category, input.Scale, cmd.Actor.User.ID, input.Location, input.IsAllDay,
		input.StartDate, input.EndDate,
		command.ParseInstant(fields, "starts_at", input.StartsAt), command.ParseInstant(fields, "ends_at", input.EndsAt),
	}
	if input.PicID != nil {
		next.picID = *input.PicID
	}
	next.check(fields)
	if err := httpx.Invalid(fields); err != nil {
		return Event{}, err
	}
	return s.run(ctx, cmd, func(tx pgx.Tx, actor viewer) (entry, error) {
		if err := lockPic(ctx, tx, next.picID); err != nil {
			return entry{}, err
		}
		id := uuid.New().String()
		_, err := tx.Exec(ctx, `
			INSERT INTO calendar_events (id, title, description, category, scale, creator_id, pic_id, location, is_all_day,
				start_date, end_date, starts_at, ends_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::text::date, $11::text::date, $12, $13)`,
			id, next.title, next.description, next.category, next.scale, actor.id, next.picID, next.location, next.allDay,
			next.startDate, next.endDate, next.startsAt, next.endsAt)
		return entry{eventID: id, action: "event.create", after: next.data()}, err
	})
}

func (s *Service) Update(ctx context.Context, cmd command.Command, id string, input UpdateInput) (Event, error) {
	return s.change(ctx, cmd, id, Edit, input.ExpectedVersion, "", input.OverrideReason, func(tx pgx.Tx, event *Event) (entry, error) {
		before, next, fields := event.content(), event.content(), map[string]string{}
		command.Assign(fields, "title", &next.title, input.Title)
		command.Assign(fields, "description", &next.description, input.Description)
		command.Assign(fields, "category", &next.category, input.Category)
		command.Assign(fields, "scale", &next.scale, input.Scale)
		command.Assign(fields, "pic_id", &next.picID, input.PicID)
		command.Assign(fields, "location", &next.location, input.Location)
		command.Assign(fields, "is_all_day", &next.allDay, input.IsAllDay)
		if input.StartDate.Set {
			next.startDate = input.StartDate.Value
		}
		if input.EndDate.Set {
			next.endDate = input.EndDate.Value
		}
		if input.StartsAt.Set {
			next.startsAt = command.ParseInstant(fields, "starts_at", input.StartsAt.Value)
		}
		if input.EndsAt.Set {
			next.endsAt = command.ParseInstant(fields, "ends_at", input.EndsAt.Value)
		}
		next.check(fields)
		if err := httpx.Invalid(fields); err != nil {
			return entry{}, err
		}
		old, changed := command.Diff(before.data(), next.data())
		if len(changed) == 0 {
			return entry{}, nil
		}
		// Jadwal baru juga menjadi tanggung jawab baru, jadi PIC-nya harus masih aktif.
		for _, name := range []string{"pic_id", "is_all_day", "start_date", "end_date", "starts_at", "ends_at"} {
			if _, ok := changed[name]; ok {
				if err := lockPic(ctx, tx, next.picID); err != nil {
					return entry{}, err
				}
				break
			}
		}
		_, err := tx.Exec(ctx, `
			UPDATE calendar_events SET title = $2, description = $3, category = $4, scale = $5, pic_id = $6, location = $7,
				is_all_day = $8, start_date = $9::text::date, end_date = $10::text::date, starts_at = $11, ends_at = $12
			WHERE id = $1`, id, next.title, next.description, next.category, next.scale, next.picID, next.location,
			next.allDay, next.startDate, next.endDate, next.startsAt, next.endsAt)
		return entry{action: "event.update", before: old, after: changed}, err
	})
}

// Transition mengarsipkan atau memulihkan event tanpa menyentuh tugas terkait.
func (s *Service) Transition(ctx context.Context, cmd command.Command, id string, action Action, version int64, reason string) (Event, error) {
	fields := map[string]string{}
	command.CheckText(fields, "reason", reason, 1, command.MaxText)
	if err := httpx.Invalid(fields); err != nil {
		return Event{}, err
	}
	// Alasan aksi sekaligus menjadi alasan override.
	return s.change(ctx, cmd, id, action, version, reason, reason, func(tx pgx.Tx, event *Event) (entry, error) {
		archive := action == Archive
		if !archive {
			var problem *httpx.Problem
			if err := lockPic(ctx, tx, event.Pic.ID); errors.As(err, &problem) {
				return entry{}, httpx.AssigneeInactive
			} else if err != nil {
				return entry{}, err
			}
		}
		_, err := tx.Exec(ctx, `
			UPDATE calendar_events SET archived_at = CASE WHEN $2 THEN now() END, archived_by = CASE WHEN $2 THEN $3::uuid END
			WHERE id = $1`, id, archive, cmd.Actor.User.ID)
		return entry{
			action: "event." + string(action),
			before: map[string]any{"archived": !archive}, after: map[string]any{"archived": archive},
		}, err
	})
}

// change mengunci event, memeriksa izin, versi, lalu state, dan menaikkan versi bila ada perubahan.
func (s *Service) change(ctx context.Context, cmd command.Command, id string, action Action, version int64, reason, override string, apply func(pgx.Tx, *Event) (entry, error)) (Event, error) {
	fields := map[string]string{}
	command.CheckVersion(fields, version)
	command.CheckText(fields, "admin_override_reason", override, 0, command.MaxText)
	if err := httpx.Invalid(fields); err != nil {
		return Event{}, err
	}
	return s.run(ctx, cmd, func(tx pgx.Tx, actor viewer) (entry, error) {
		if _, err := tx.Exec(ctx, `SELECT FROM calendar_events WHERE id = $1 FOR UPDATE`, id); err != nil {
			return entry{}, err
		}
		event, err := readEvent(ctx, tx, actor, id)
		if err != nil {
			return entry{}, err
		}
		state := actor.permits(&event, action)
		if errors.Is(state, httpx.Forbidden) {
			return entry{}, state
		}
		if version != event.Version {
			return entry{}, httpx.VersionConflict
		}
		if state != nil {
			return entry{}, state
		}
		if event.NeedsOverrideReason {
			command.CheckText(fields, "admin_override_reason", override, 1, command.MaxText)
			if err := httpx.Invalid(fields); err != nil {
				return entry{}, err
			}
		}
		change, err := apply(tx, &event)
		change.eventID = id
		if err != nil || change.action == "" {
			return change, err
		}
		change.reason = reason
		if event.NeedsOverrideReason {
			change.reason = override
			change.after["admin_override"] = true
		}
		_, err = tx.Exec(ctx, `UPDATE calendar_events SET version = version + 1, updated_at = now() WHERE id = $1`, id)
		return change, err
	})
}

// run adalah transaksi semua mutasi event: replay, aksi, audit, lalu pembacaan hasil.
func (s *Service) run(ctx context.Context, cmd command.Command, action func(pgx.Tx, viewer) (entry, error)) (Event, error) {
	var result Event
	err := cmd.Transact(ctx, s.pool, s.key, func(tx pgx.Tx, supervisor bool, fingerprint []byte) error {
		actor := viewer{cmd.Actor.User.ID, supervisor}
		var stored []byte
		var change entry
		err := tx.QueryRow(ctx, `
			SELECT request_fingerprint, COALESCE(event_id::text, '') FROM audit_logs
			WHERE actor_id = $1 AND operation_key = $2`, actor.id, cmd.Key).Scan(&stored, &change.eventID)
		switch {
		case err == nil:
			if !hmac.Equal(stored, fingerprint) {
				return httpx.IdempotencyConflict
			}
		case errors.Is(err, pgx.ErrNoRows):
			if change, err = action(tx, actor); err != nil {
				return err
			}
			if change.action != "" {
				if _, err := tx.Exec(ctx, `
					INSERT INTO audit_logs (id, actor_id, event_id, entity_type, action, before_data, after_data, reason, request_id, operation_key, request_fingerprint)
					VALUES ($1, $2, $3, 'event', $4, $5, $6, NULLIF($7, ''), $8, $9, $10)`,
					uuid.New().String(), actor.id, change.eventID, change.action, change.before, change.after, change.reason,
					httpx.RequestIDFrom(ctx), cmd.Key, fingerprint); err != nil {
					return err
				}
			}
		default:
			return err
		}
		result, err = readEvent(ctx, tx, actor, change.eventID)
		return err
	})
	return result, err
}

// lockPic menahan deaktivasi PIC sampai mutasi event commit.
func lockPic(ctx context.Context, tx pgx.Tx, id string) error {
	var active bool
	err := tx.QueryRow(ctx, `SELECT is_active FROM users WHERE id = $1 FOR SHARE`, id).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
		return httpx.Invalid(map[string]string{"pic_id": inactivePic})
	}
	return err
}
