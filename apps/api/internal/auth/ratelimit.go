package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"strings"

	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

// Limit menghitung satu percobaan secara atomik di PostgreSQL, sehingga berlaku
// lintas instance. Melewati batas dalam 15 menit memblokir selama 15 menit.
func (s *Service) Limit(ctx context.Context, kind, value string, max int) error {
	var retryAfter *int
	err := s.pool.QueryRow(ctx, `
		INSERT INTO auth_rate_limits AS r (bucket_hash, window_started_at, failures, expires_at)
		VALUES ($1, now(), 1, now() + interval '48 hours')
		ON CONFLICT (bucket_hash) DO UPDATE SET (window_started_at, failures, blocked_until, expires_at) = (
			SELECT
				CASE WHEN fresh THEN now() ELSE r.window_started_at END,
				CASE WHEN fresh THEN 1 ELSE LEAST(r.failures, $2) + 1 END,
				CASE WHEN fresh THEN NULL
					WHEN r.blocked_until IS NULL AND r.failures >= $2 THEN now() + interval '15 minutes'
					ELSE r.blocked_until END,
				now() + interval '48 hours'
			FROM (SELECT COALESCE(r.blocked_until, r.window_started_at + interval '15 minutes') <= now() AS fresh) state
		)
		RETURNING CEIL(EXTRACT(EPOCH FROM blocked_until - now()))::int`,
		s.bucket(kind, value), max).Scan(&retryAfter)
	if err != nil {
		return err
	}
	if retryAfter != nil {
		return &httpx.Problem{Code: httpx.RateLimited, RetryAfter: *retryAfter}
	}
	return nil
}

func (s *Service) clearLimit(ctx context.Context, kind, value string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM auth_rate_limits WHERE bucket_hash = $1 OR expires_at < now()`, s.bucket(kind, value))
	return err
}

// bucket menyamarkan identifier/IP; database tidak menyimpan nilainya.
func (s *Service) bucket(kind, value string) []byte {
	mac := hmac.New(sha256.New, s.opts.RateLimitSecret)
	mac.Write([]byte(kind + "\x00" + strings.ToLower(value)))
	return mac.Sum(nil)
}
