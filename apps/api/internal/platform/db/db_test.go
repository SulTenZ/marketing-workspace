package db

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestConnectionURLsFailClosed(t *testing.T) {
	cases := []struct {
		name, url    string
		pool, direct error
	}{
		{"empty", "", ErrInvalidURL, ErrInvalidURL},
		{"malformed", "postgres://user:private@host:notaport/db", ErrInvalidURL, ErrInvalidURL},
		{"local plaintext", "postgres://u:private@127.0.0.1/db?sslmode=disable", nil, nil},
		{"remote disable", "postgres://u:private@db.example.invalid/db?sslmode=disable", ErrInsecureURL, ErrInsecureURL},
		{"remote default prefer", "postgres://u:private@db.example.invalid/db", ErrInsecureURL, ErrInsecureURL},
		{"remote allow", "postgres://u:private@db.example.invalid/db?sslmode=allow", ErrInsecureURL, ErrInsecureURL},
		{"mixed hosts", "postgres://u:private@localhost,db.example.invalid/db?sslmode=disable", ErrInsecureURL, ErrInsecureURL},
		{"remote TLS", "postgres://u:private@db.example.invalid/db?sslmode=verify-full", nil, nil},
		{"pooler", "postgres://u:private@ep-x-pooler.example.invalid/db?sslmode=require", nil, ErrPooledURL},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			pool, err := OpenPool(context.Background(), test.url)
			if !errors.Is(err, test.pool) || (err != nil && strings.Contains(err.Error(), "private")) {
				t.Fatalf("pool: got %v, want %v", err, test.pool)
			}
			if pool != nil {
				pool.Close()
			}
			direct, _, err := OpenDirect(test.url)
			if !errors.Is(err, test.direct) || (err != nil && strings.Contains(err.Error(), "private")) {
				t.Fatalf("direct: got %v, want %v", err, test.direct)
			}
			if direct != nil {
				_ = direct.Close()
			}
		})
	}
}

func TestPoolLimitsCannotBeOverriddenByURL(t *testing.T) {
	pool, err := OpenPool(context.Background(), "postgres://u@127.0.0.1/db?pool_max_conns=50&pool_min_conns=9")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	cfg := pool.Config()
	if cfg.MaxConns != 3 || cfg.MinConns != 0 || cfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeCacheDescribe {
		t.Fatalf("unsafe pool config: max=%d min=%d mode=%v", cfg.MaxConns, cfg.MinConns, cfg.ConnConfig.DefaultQueryExecMode)
	}
}
