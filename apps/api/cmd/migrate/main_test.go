package main

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestRunRejectsUnsafeInvocation(t *testing.T) {
	const local = "postgres://u:private@127.0.0.1:1/db"
	for name, test := range map[string]struct {
		args []string
		url  string
		want string
	}{
		"no command":      {nil, local, "pemakaian"},
		"unknown command": {[]string{"down"}, local, "pemakaian"},
		"missing URL":     {[]string{"up"}, "", "DATABASE_DIRECT_URL"},
		"pooled URL":      {[]string{"up"}, "postgres://u:private@x-pooler.example.invalid/db?sslmode=require", "pooler"},
		"empty folder":    {[]string{"-dir", t.TempDir(), "up"}, local, "no migration"},
	} {
		t.Run(name, func(t *testing.T) {
			err := run(context.Background(), test.args, test.url, io.Discard)
			if err == nil || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("got %v, want %q", err, test.want)
			}
		})
	}
}
