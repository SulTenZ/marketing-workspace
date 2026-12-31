package command

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

// Transact membuka transaksi mutasi domain: serialisasi key dan pemeriksaan ulang actor.
// Pemanggil memeriksa replay dan menulis riwayat bersama fingerprint di dalam apply.
func (c Command) Transact(ctx context.Context, pool *pgxpool.Pool, secret []byte, apply func(tx pgx.Tx, supervisor bool, fingerprint []byte) error) error {
	fingerprint, err := c.Fingerprint(secret)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Dua permintaan dengan key sama antre di sini, termasuk create yang belum punya resource.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || $2, 0))`, c.Actor.User.ID, c.Key); err != nil {
			return err
		}
		// FOR SHARE: akun tidak dapat dinonaktifkan atau berganti role di tengah mutasi.
		var active, supervisor bool
		if err := tx.QueryRow(ctx, `SELECT is_active, role = 'supervisor' FROM users WHERE id = $1 FOR SHARE`, c.Actor.User.ID).Scan(&active, &supervisor); err != nil {
			return err
		}
		if !active {
			return httpx.SessionInvalid
		}
		return apply(tx, supervisor, fingerprint)
	})
	// Deaktivasi yang mengantre di antara dua lock pengguna dapat memicu deadlock; aman diulang.
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "40P01" {
		err = httpx.VersionConflict
	}
	return err
}
