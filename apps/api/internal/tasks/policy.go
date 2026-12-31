package tasks

import (
	"slices"

	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

type Action string

const (
	Edit         Action = "edit"
	CommentOn    Action = "comment"
	Start        Action = "start"
	ReturnToTodo Action = "return_to_todo"
	Complete     Action = "complete"
	Archive      Action = "archive"
	Restore      Action = "restore"

	RequestReview  Action = "request_review"
	Approve        Action = "approve"
	RequestChanges Action = "request_changes"
	CancelReview   Action = "cancel_review"
	Reopen         Action = "reopen"
)

var allActions = []Action{Edit, CommentOn, Start, ReturnToTodo, Complete, Archive, Restore,
	RequestReview, Approve, RequestChanges, CancelReview, Reopen}

// viewer adalah actor sebagaimana tersimpan di database saat aksi berjalan.
type viewer struct {
	id         string
	supervisor bool
}

func (v viewer) owns(t *Summary) bool { return v.id == t.Creator.ID || v.id == t.Assignee.ID }

// overrides berarti izin edit hanya berasal dari jabatan Supervisor (PRD 5.1 kolom A).
func (v viewer) overrides(t *Summary) bool { return v.supervisor && !v.owns(t) }

// permits adalah satu-satunya sumber matrix izin dan state, dipakai mutasi maupun
// allowed_actions. Penolakan izin selalu mendahului error state.
func (v viewer) permits(t *Summary, action Action) error {
	switch action {
	case CommentOn:
	case Start, ReturnToTodo, Complete, RequestReview:
		if v.id != t.Assignee.ID {
			return httpx.Forbidden
		}
	case Approve, RequestChanges:
		if v.id == t.Assignee.ID {
			return httpx.SelfApprovalForbidden
		}
		if t.Reviewer == nil || v.id != t.Reviewer.ID || (t.RequiresReview && !v.supervisor) {
			return httpx.Forbidden
		}
	default:
		if !v.owns(t) && !v.supervisor {
			return httpx.Forbidden
		}
	}
	if action == Restore {
		if t.ArchivedAt == nil {
			return httpx.InvalidTransition
		}
		return nil
	}
	if t.ArchivedAt != nil {
		return httpx.TaskArchived
	}
	allowed := true
	switch action {
	case Edit:
		if t.Status == "done" {
			return httpx.ReopenRequired
		}
		allowed = t.Status != "review"
	case Start:
		allowed = t.Status == "todo"
	case ReturnToTodo:
		allowed = t.Status == "in_progress"
	case Complete:
		if t.Status == "in_progress" && t.RequiresReview {
			return httpx.ReviewRequired
		}
		allowed = t.Status == "in_progress"
	case RequestReview:
		allowed = t.Status == "in_progress"
	case Approve, RequestChanges, CancelReview:
		allowed = t.Status == "review"
	case Reopen:
		allowed = t.Status == "done"
	case Archive:
		allowed = t.Status != "review"
	}
	if !allowed {
		return httpx.InvalidTransition
	}
	return nil
}

func (v viewer) describe(t *Summary) {
	t.RequiresReview = requiresReview(t.Kind, t.Assignee.Role)
	t.AllowedActions = slices.DeleteFunc(slices.Clone(allActions), func(a Action) bool { return v.permits(t, a) != nil })
	t.NeedsOverrideReason = v.overrides(t)
}
