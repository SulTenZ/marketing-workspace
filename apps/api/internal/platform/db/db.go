// Package db membuka koneksi PostgreSQL: pool kecil untuk runtime dan koneksi
// direct untuk migration. Keduanya memakai URL dan role yang berbeda.
package db

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

// Error sengaja tetap: URL dan error parser dapat memuat credential.
var (
	ErrInvalidURL  = errors.New("URL database kosong atau tidak valid")
	ErrInsecureURL = errors.New("koneksi database non-lokal wajib TLS (sslmode=require atau verify-full)")
	ErrPooledURL   = errors.New("migration memerlukan koneksi direct, bukan endpoint pooler")
)

// OpenPool menyiapkan pool runtime tanpa langsung membuka koneksi. Panggil sekali
// per instance, bukan per request.
func OpenPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	if url == "" {
		return nil, ErrInvalidURL
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, ErrInvalidURL
	}
	if err := requireTLS(&cfg.ConnConfig.Config); err != nil {
		return nil, err
	}
	cfg.MaxConns, cfg.MinConns = 3, 0
	// Transaction pooling dapat mengganti koneksi server antar-query, sehingga
	// named prepared statement (default pgx) tidak boleh diandalkan.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheDescribe
	return pgxpool.NewWithConfig(ctx, cfg)
}

// OpenDirect membuka koneksi untuk migration. Advisory lock tingkat session tidak
// aman melalui transaction pooler, sehingga endpoint pooler Neon ditolak.
func OpenDirect(url string) (*sql.DB, *pgx.ConnConfig, error) {
	if url == "" {
		return nil, nil, ErrInvalidURL
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, nil, ErrInvalidURL
	}
	if strings.Contains(cfg.Host, "-pooler.") {
		return nil, nil, ErrPooledURL
	}
	if err := requireTLS(&cfg.Config); err != nil {
		return nil, nil, err
	}
	return stdlib.OpenDB(*cfg), cfg, nil
}

// requireTLS juga menolak sslmode=prefer (default), yang diam-diam turun ke plaintext.
func requireTLS(cfg *pgconn.Config) error {
	if !isLocal(cfg.Host) && cfg.TLSConfig == nil {
		return ErrInsecureURL
	}
	for _, fallback := range cfg.Fallbacks {
		if !isLocal(fallback.Host) && fallback.TLSConfig == nil {
			return ErrInsecureURL
		}
	}
	return nil
}

func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || strings.HasPrefix(host, "/") || (ip != nil && ip.IsLoopback())
}
