package tasks

import (
	"context"
	"crypto/hmac"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"unggulmart/marketing-workspace/apps/api/internal/command"
	"unggulmart/marketing-workspace/apps/api/internal/notifications"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

type Service struct {
	pool *pgxpool.Pool
	key  []byte
}

func NewService(pool *pgxpool.Pool, idempotencySecret []byte) *Service {
	return &Service{pool, idempotencySecret}
}

type deleteFunc func(ctx context.Context, cmd command.Command, id, childID string, version int64, override string) (Task, error)

// entry adalah satu baris history. action kosong berarti tidak ada yang berubah.
type entry struct {
	taskID, action, reason, ref string
	before, after               map[string]any
}

// guard adalah syarat mutasi pada task yang sudah ada.
type guard struct {
	action   Action
	version  int64 // 0: aksi tidak memakai versi (komentar)
	reason   string
	override string
	// revises berarti hasil kerja berubah sehingga content_revision naik.
	revises bool
}

func (s *Service) Create(ctx context.Context, cmd command.Command, input CreateInput) (Task, error) {
	fields := map[string]string{}
	next := content{
		Title: input.Title, Description: input.Description, AssigneeID: cmd.Actor.User.ID, Priority: "medium", Kind: "other",
		DueDate: input.DueDate, DueAt: parseInstant(fields, input.DueAt),
	}
	if input.AssigneeID != nil {
		next.AssigneeID = *input.AssigneeID
	}
	if input.Priority != nil {
		next.Priority = *input.Priority
	}
	if input.Kind != nil {
		next.Kind = *input.Kind
	}
	next.check(fields)
	if err := httpx.Invalid(fields); err != nil {
		return Task{}, err
	}
	return run(ctx, s, cmd, readChanged, func(tx pgx.Tx, actor viewer) (entry, error) {
		if err := lockAssignee(ctx, tx, next.AssigneeID); err != nil {
			return entry{}, err
		}
		id := uuid.New().String()
		if _, err := tx.Exec(ctx, `
			INSERT INTO tasks (id, title, description, creator_id, assignee_id, priority, due_date, due_at, kind)
			VALUES ($1, $2, $3, $4, $5, $6, $7::text::date, $8, $9)`,
			id, next.Title, next.Description, actor.id, next.AssigneeID, next.Priority, next.DueDate, next.DueAt, next.Kind); err != nil {
			return entry{}, err
		}
		return entry{taskID: id, action: "task.create", after: next.data()},
			notifications.TaskAssigned(ctx, tx, actor.id, next.AssigneeID, id, cmd.Key)
	})
}

func (s *Service) Update(ctx context.Context, cmd command.Command, id string, input UpdateInput) (Task, error) {
	return s.change(ctx, cmd, id, guard{action: Edit, version: input.ExpectedVersion, override: input.OverrideReason, revises: true}, nil,
		func(tx pgx.Tx, actor viewer, t *Task) (entry, error) {
			before, next, fields := t.content(), t.content(), map[string]string{}
			assign(fields, "title", &next.Title, input.Title)
			assign(fields, "description", &next.Description, input.Description)
			assign(fields, "assignee_id", &next.AssigneeID, input.AssigneeID)
			assign(fields, "priority", &next.Priority, input.Priority)
			assign(fields, "kind", &next.Kind, input.Kind)
			if input.DueDate.Set {
				next.DueDate = input.DueDate.Value
			}
			if input.DueAt.Set {
				next.DueAt = parseInstant(fields, input.DueAt.Value)
			}
			next.check(fields)
			if err := httpx.Invalid(fields); err != nil {
				return entry{}, err
			}
			old, changed := diff(before.data(), next.data())
			if len(changed) == 0 {
				return entry{}, nil
			}
			// Staff tidak dapat menghindari review wajib dengan mengganti tipe.
			if published(before.Kind) && !published(next.Kind) && !actor.supervisor {
				return entry{}, httpx.Forbidden
			}
			if before.AssigneeID != next.AssigneeID {
				if err := lockAssignee(ctx, tx, next.AssigneeID); err != nil {
					return entry{}, err
				}
				if err := notifications.TaskAssigned(ctx, tx, actor.id, next.AssigneeID, id, cmd.Key); err != nil {
					return entry{}, err
				}
			}
			_, err := tx.Exec(ctx, `
				UPDATE tasks SET title = $2, description = $3, assignee_id = $4, priority = $5, due_date = $6::text::date, due_at = $7,
					kind = $8, reviewer_id = NULLIF(reviewer_id, $4) -- reviewer lama yang menjadi PIC tidak lagi mereview
				WHERE id = $1`, id, next.Title, next.Description, next.AssigneeID, next.Priority, next.DueDate, next.DueAt, next.Kind)
			return entry{action: "task.update", before: old, after: changed}, err
		})
}

// Transition menjalankan start, return_to_todo, complete, archive, restore, dan reopen.
func (s *Service) Transition(ctx context.Context, cmd command.Command, id string, action Action, version int64, reason string) (Task, error) {
	fields := map[string]string{}
	if action != Start && action != Complete {
		checkText(fields, "reason", reason, 1, maxText)
	}
	// Alasan aksi sekaligus menjadi alasan override; aksi lain tidak dapat di-override.
	return s.change(ctx, cmd, id, guard{action: action, version: version, reason: reason, override: reason}, fields,
		func(tx pgx.Tx, actor viewer, t *Task) (entry, error) {
			change := entry{action: "task." + string(action), before: map[string]any{"status": t.Status}}
			var query string
			args := []any{id}
			switch action {
			case Start:
				query, change.after = `UPDATE tasks SET status = 'in_progress' WHERE id = $1`, map[string]any{"status": "in_progress"}
			case ReturnToTodo:
				query, change.after = `UPDATE tasks SET status = 'todo' WHERE id = $1`, map[string]any{"status": "todo"}
			case Complete:
				if open := openItems(t); len(open) > 0 {
					return entry{}, &httpx.Problem{Code: httpx.ChecklistIncomplete, Fields: open}
				}
				query = `UPDATE tasks SET status = 'done', completed_at = now(), completed_by = $2, completion_method = 'direct' WHERE id = $1`
				args = append(args, actor.id)
				change.after = map[string]any{"status": "done", "completed_by": actor.id, "completion_method": "direct"}
			case Archive:
				query = `UPDATE tasks SET archived_at = now(), archived_by = $2 WHERE id = $1`
				args = append(args, actor.id)
				change.before, change.after = map[string]any{"archived": false}, map[string]any{"archived": true}
			case Restore:
				// Tugas terbuka yang kembali aktif adalah tanggung jawab baru bagi PIC-nya.
				if t.Status != "done" {
					if err := resumeAssignee(ctx, tx, t); err != nil {
						return entry{}, err
					}
				}
				query = `UPDATE tasks SET archived_at = NULL, archived_by = NULL WHERE id = $1`
				change.before, change.after = map[string]any{"archived": true}, map[string]any{"archived": false}
			case Reopen:
				if err := resumeAssignee(ctx, tx, t); err != nil {
					return entry{}, err
				}
				query = `UPDATE tasks SET status = 'in_progress', completed_at = NULL, completed_by = NULL, completion_method = NULL WHERE id = $1`
				change.after = map[string]any{"status": "in_progress"}
			}
			_, err := tx.Exec(ctx, query, args...)
			return change, err
		})
}

// resumeAssignee menolak tugas terbuka kembali menjadi milik akun nonaktif.
func resumeAssignee(ctx context.Context, tx pgx.Tx, t *Task) error {
	err := lockAssignee(ctx, tx, t.Assignee.ID)
	var problem *httpx.Problem
	if errors.As(err, &problem) {
		return httpx.AssigneeInactive
	}
	return err
}

func openItems(t *Task) map[string]string {
	open := map[string]string{}
	for _, item := range t.Items {
		if !item.IsChecked {
			open[item.ID] = item.Label
		}
	}
	return open
}

func (s *Service) AddItem(ctx context.Context, cmd command.Command, id, label string, version int64, override string) (Task, error) {
	fields := map[string]string{}
	checkText(fields, "label", label, 1, maxLabel)
	return s.change(ctx, cmd, id, guard{action: Edit, version: version, override: override, revises: true}, fields,
		func(tx pgx.Tx, _ viewer, t *Task) (entry, error) {
			if len(t.Items) >= maxChecklist {
				return entry{}, httpx.Invalid(map[string]string{"label": fmt.Sprintf("Maksimal %d item per tugas.", maxChecklist)})
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO task_checklist_items (id, task_id, label, position)
				SELECT $1, $2, $3, COALESCE(max(position), 0) + 1 FROM task_checklist_items WHERE task_id = $2`,
				uuid.New().String(), id, label)
			return entry{action: "checklist.add", after: map[string]any{"label": label}}, err
		})
}

func (s *Service) UpdateItem(ctx context.Context, cmd command.Command, id, itemID string, label *string, checked *bool, version int64, override string) (Task, error) {
	fields := map[string]string{}
	if label != nil {
		checkText(fields, "label", *label, 1, maxLabel)
	} else if checked == nil {
		fields["label"] = "Tidak ada perubahan yang dikirim."
	}
	return s.change(ctx, cmd, id, guard{action: Edit, version: version, override: override, revises: true}, fields,
		func(tx pgx.Tx, actor viewer, t *Task) (entry, error) {
			item, err := findItem(t, itemID)
			if err != nil {
				return entry{}, err
			}
			next := item
			if label != nil {
				next.Label = *label
			}
			if checked != nil {
				next.IsChecked = *checked
			}
			if next == item {
				return entry{}, nil
			}
			_, err = tx.Exec(ctx, `
				UPDATE task_checklist_items SET label = $2, is_checked = $3, updated_at = now(),
					checked_by = CASE WHEN NOT $3 THEN NULL WHEN is_checked THEN checked_by ELSE $4::uuid END,
					checked_at = CASE WHEN NOT $3 THEN NULL WHEN is_checked THEN checked_at ELSE now() END
				WHERE id = $1`, itemID, next.Label, next.IsChecked, actor.id)
			return entry{
				action: "checklist.update",
				before: map[string]any{"label": item.Label, "is_checked": item.IsChecked},
				after:  map[string]any{"label": next.Label, "is_checked": next.IsChecked},
			}, err
		})
}

func (s *Service) DeleteItem(ctx context.Context, cmd command.Command, id, itemID string, version int64, override string) (Task, error) {
	return s.change(ctx, cmd, id, guard{action: Edit, version: version, override: override, revises: true}, nil,
		func(tx pgx.Tx, _ viewer, t *Task) (entry, error) {
			item, err := findItem(t, itemID)
			if err != nil {
				return entry{}, err
			}
			_, err = tx.Exec(ctx, `DELETE FROM task_checklist_items WHERE id = $1`, itemID)
			return entry{action: "checklist.delete", before: map[string]any{"label": item.Label, "is_checked": item.IsChecked}}, err
		})
}

func (s *Service) ReorderItems(ctx context.Context, cmd command.Command, id string, order []string, version int64, override string) (Task, error) {
	return s.change(ctx, cmd, id, guard{action: Edit, version: version, override: override, revises: true}, nil,
		func(tx pgx.Tx, _ viewer, t *Task) (entry, error) {
			current := make([]string, len(t.Items))
			for i, item := range t.Items {
				current[i] = item.ID
			}
			if slices.Equal(current, order) {
				return entry{}, nil
			}
			wanted, existing := slices.Sorted(slices.Values(order)), slices.Sorted(slices.Values(current))
			if !slices.Equal(wanted, existing) {
				return entry{}, httpx.Invalid(map[string]string{"ordered_ids": "Urutan harus memuat semua item tepat satu kali."})
			}
			_, err := tx.Exec(ctx, `
				UPDATE task_checklist_items SET position = wanted.position, updated_at = now()
				FROM unnest($2::text[]) WITH ORDINALITY AS wanted (id, position)
				WHERE task_id = $1 AND task_checklist_items.id = wanted.id::uuid`, id, order)
			return entry{action: "checklist.reorder", before: map[string]any{"order": current}, after: map[string]any{"order": order}}, err
		})
}

func findItem(t *Task, id string) (Item, error) {
	i := slices.IndexFunc(t.Items, func(item Item) bool { return item.ID == id })
	if i < 0 {
		return Item{}, httpx.NotFound
	}
	return t.Items[i], nil
}

func (s *Service) AddLink(ctx context.Context, cmd command.Command, id, label, url string, version int64, override string) (Task, error) {
	fields := map[string]string{}
	checkText(fields, "label", label, 1, maxLinkLabel)
	checkURL(fields, url)
	return s.change(ctx, cmd, id, guard{action: Edit, version: version, override: override, revises: true}, fields,
		func(tx pgx.Tx, actor viewer, t *Task) (entry, error) {
			if len(t.Links) >= maxLinks {
				return entry{}, httpx.Invalid(map[string]string{"url": fmt.Sprintf("Maksimal %d link per tugas.", maxLinks)})
			}
			if slices.ContainsFunc(t.Links, func(l Link) bool { return l.URL == url }) {
				return entry{}, httpx.Invalid(map[string]string{"url": "Link ini sudah ada pada tugas."})
			}
			_, err := tx.Exec(ctx, `INSERT INTO task_links (id, task_id, label, url, added_by) VALUES ($1, $2, $3, $4, $5)`,
				uuid.New().String(), id, label, url, actor.id)
			return entry{action: "link.add", after: map[string]any{"label": label, "url": url}}, err
		})
}

func (s *Service) DeleteLink(ctx context.Context, cmd command.Command, id, linkID string, version int64, override string) (Task, error) {
	return s.change(ctx, cmd, id, guard{action: Edit, version: version, override: override, revises: true}, nil,
		func(tx pgx.Tx, _ viewer, t *Task) (entry, error) {
			i := slices.IndexFunc(t.Links, func(l Link) bool { return l.ID == linkID })
			if i < 0 {
				return entry{}, httpx.NotFound
			}
			_, err := tx.Exec(ctx, `DELETE FROM task_links WHERE id = $1`, linkID)
			return entry{action: "link.delete", before: map[string]any{"label": t.Links[i].Label, "url": t.Links[i].URL}}, err
		})
}

// change memvalidasi field lalu menjalankan mutasi berversi yang mengembalikan task terkini.
func (s *Service) change(ctx context.Context, cmd command.Command, id string, g guard, fields map[string]string, apply func(pgx.Tx, viewer, *Task) (entry, error)) (Task, error) {
	if fields == nil {
		fields = map[string]string{}
	}
	checkVersion(fields, g.version)
	checkText(fields, "admin_override_reason", g.override, 0, maxText)
	if err := httpx.Invalid(fields); err != nil {
		return Task{}, err
	}
	return run(ctx, s, cmd, readChanged, onTask(ctx, id, g, apply))
}

// onTask mengunci task, memeriksa izin, versi, lalu state, dan menaikkan versi bila ada perubahan.
func onTask(ctx context.Context, id string, g guard, apply func(pgx.Tx, viewer, *Task) (entry, error)) func(pgx.Tx, viewer) (entry, error) {
	return func(tx pgx.Tx, actor viewer) (entry, error) {
		if _, err := tx.Exec(ctx, `SELECT FROM tasks WHERE id = $1 FOR UPDATE`, id); err != nil {
			return entry{}, err
		}
		task, err := readTask(ctx, tx, actor, id)
		if err != nil {
			return entry{}, err
		}
		state := actor.permits(&task.Summary, g.action)
		if errors.Is(state, httpx.Forbidden) || errors.Is(state, httpx.SelfApprovalForbidden) {
			return entry{}, state
		}
		if g.version != 0 && g.version != task.Version {
			return entry{}, httpx.VersionConflict
		}
		if state != nil {
			return entry{}, state
		}
		// Reviewer memutuskan karena ditunjuk, bukan karena jabatannya.
		override := g.version != 0 && g.action != Approve && g.action != RequestChanges && actor.overrides(&task.Summary)
		if override {
			fields := map[string]string{}
			checkText(fields, "admin_override_reason", g.override, 1, maxText)
			if err := httpx.Invalid(fields); err != nil {
				return entry{}, err
			}
		}
		change, err := apply(tx, actor, &task)
		if err != nil || change.action == "" {
			return entry{taskID: id}, err
		}
		change.taskID, change.reason = id, g.reason
		if override {
			change.reason = g.override
			if change.after == nil {
				change.after = map[string]any{}
			}
			change.after["admin_override"] = true
		}
		if g.version != 0 {
			_, err = tx.Exec(ctx, `
				UPDATE tasks SET version = version + 1, content_revision = content_revision + $2, updated_at = now() WHERE id = $1`,
				id, map[bool]int{true: 1}[g.revises])
		}
		return change, err
	}
}

// run adalah transaksi semua mutasi task: serialisasi key, actor aktif, replay, aksi,
// history, lalu pembacaan hasil. Error apa pun membatalkan seluruhnya.
func run[T any](ctx context.Context, s *Service, cmd command.Command, read func(context.Context, pgx.Tx, viewer, entry) (T, error), action func(pgx.Tx, viewer) (entry, error)) (T, error) {
	var result T
	fingerprint, err := cmd.Fingerprint(s.key)
	if err != nil {
		return result, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		actor := viewer{id: cmd.Actor.User.ID}
		// Dua permintaan dengan key sama antre di sini, termasuk create yang belum punya task.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || $2, 0))`, actor.id, cmd.Key); err != nil {
			return err
		}
		// FOR SHARE: akun tidak dapat dinonaktifkan atau berganti role di tengah mutasi.
		var active bool
		if err := tx.QueryRow(ctx, `SELECT is_active, role = 'supervisor' FROM users WHERE id = $1 FOR SHARE`, actor.id).Scan(&active, &actor.supervisor); err != nil {
			return err
		}
		if !active {
			return httpx.SessionInvalid
		}
		var stored []byte
		var change entry
		err := tx.QueryRow(ctx, `
			SELECT request_fingerprint, task_id::text, COALESCE(result_ref->>'id', '') FROM task_activity_logs
			WHERE actor_id = $1 AND operation_key = $2`, actor.id, cmd.Key).Scan(&stored, &change.taskID, &change.ref)
		switch {
		case err == nil:
			if !hmac.Equal(stored, fingerprint) {
				return httpx.IdempotencyConflict
			}
		case errors.Is(err, pgx.ErrNoRows):
			if change, err = action(tx, actor); err != nil {
				return err
			}
			if err := record(ctx, tx, actor, cmd.Key, fingerprint, change); err != nil {
				return err
			}
		default:
			return err
		}
		result, err = read(ctx, tx, actor, change)
		return err
	})
	// Deaktivasi yang mengantre di antara dua lock pengguna dapat memicu deadlock; aman diulang.
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "40P01" {
		err = httpx.VersionConflict
	}
	return result, err
}

func record(ctx context.Context, tx pgx.Tx, actor viewer, key string, fingerprint []byte, change entry) error {
	if change.action == "" {
		return nil
	}
	var ref map[string]any
	if change.ref != "" {
		ref = map[string]any{"id": change.ref}
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO task_activity_logs (id, task_id, actor_id, action, before_data, after_data, reason, request_id, operation_key, request_fingerprint, result_ref)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, $11)`,
		uuid.New().String(), change.taskID, actor.id, change.action, change.before, change.after, change.reason,
		httpx.RequestIDFrom(ctx), key, fingerprint, ref)
	return err
}

// lockAssignee menahan deaktivasi PIC sampai assignment commit.
func lockAssignee(ctx context.Context, tx pgx.Tx, id string) error {
	var active bool
	err := tx.QueryRow(ctx, `SELECT is_active FROM users WHERE id = $1 FOR SHARE`, id).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
		return httpx.Invalid(map[string]string{"assignee_id": "Pilih penanggung jawab yang aktif."})
	}
	return err
}

func assign(fields map[string]string, name string, target *string, value command.Optional[string]) {
	if !value.Set {
		return
	}
	if value.Value == nil {
		fields[name] = "Wajib diisi."
		return
	}
	*target = *value.Value
}
