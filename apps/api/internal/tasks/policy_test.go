package tasks

import (
	"slices"
	"testing"
	"time"
)

func TestAllowedActions(t *testing.T) {
	const creator, pic, other = "c", "p", "o"
	now := time.Now()
	for _, test := range []struct {
		name       string
		viewer     viewer
		status     string
		archived   bool
		mustReview bool
		want       []Action
		override   bool
	}{
		{"pembuat todo", viewer{creator, false}, "todo", false, false, []Action{Edit, CommentOn, Archive}, false},
		{"PIC todo", viewer{pic, false}, "todo", false, false, []Action{Edit, CommentOn, Start, Archive}, false},
		{"PIC dikerjakan", viewer{pic, false}, "in_progress", false, false, []Action{Edit, CommentOn, ReturnToTodo, Complete, Archive}, false},
		{"PIC Supervisor sama saja", viewer{pic, true}, "in_progress", false, false, []Action{Edit, CommentOn, ReturnToTodo, Complete, Archive}, false},
		{"PIC wajib review", viewer{pic, false}, "in_progress", false, true, []Action{Edit, CommentOn, ReturnToTodo, Archive}, false},
		{"PIC sedang review", viewer{pic, false}, "review", false, false, []Action{CommentOn}, false},
		{"PIC selesai", viewer{pic, false}, "done", false, false, []Action{CommentOn, Archive}, false},
		{"PIC arsip", viewer{pic, false}, "done", true, false, []Action{Restore}, false},
		{"staff lain", viewer{other, false}, "in_progress", false, false, []Action{CommentOn}, false},
		{"staff lain arsip", viewer{other, false}, "todo", true, false, nil, false},
		{"Supervisor lain", viewer{other, true}, "in_progress", false, false, []Action{Edit, CommentOn, Archive}, true},
		{"Supervisor lain arsip", viewer{other, true}, "todo", true, false, []Action{Restore}, true},
	} {
		task := Summary{Creator: Person{ID: creator}, Assignee: Person{ID: pic}, Status: test.status, RequiresReview: test.mustReview}
		if test.archived {
			task.ArchivedAt = &now
		}
		test.viewer.describe(&task)
		if !slices.Equal(task.AllowedActions, test.want) || task.NeedsOverrideReason != test.override {
			t.Errorf("%s: %v override=%v, want %v", test.name, task.AllowedActions, task.NeedsOverrideReason, test.want)
		}
	}
}

func TestCheckURL(t *testing.T) {
	for value, valid := range map[string]bool{
		"https://drive.example.com/a?b=c#d": true, "http://example.com": true, "https://example.com/é": true,
		"javascript:alert(1)": false, "ftp://example.com": false, "//example.com": false, "https://": false, "https:example.com": false,
		"HTTPS://example.com": false, "https://exa mple.com": false, "https://example.com/a b": false, "https://example.com/\n": false, "": false,
	} {
		fields := map[string]string{}
		checkURL(fields, value)
		if (len(fields) == 0) != valid {
			t.Errorf("%q: %v", value, fields)
		}
	}
}
