// Command migrate menerapkan db/migrations melalui koneksi direct. Dijalankan
// operator atau release workflow, tidak pernah oleh API, cold start, atau build web.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"unggulmart/marketing-workspace/apps/api/internal/platform/db"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv("DATABASE_DIRECT_URL"), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, url string, out io.Writer) (err error) {
	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", "../../db/migrations", "folder migration SQL")
	if flags.Parse(args) != nil || flags.NArg() != 1 || (flags.Arg(0) != "up" && flags.Arg(0) != "status") {
		return errors.New("pemakaian: migrate [-dir folder] up|status")
	}
	conn, cfg, err := db.OpenDirect(url)
	if err != nil {
		return fmt.Errorf("DATABASE_DIRECT_URL: %w", err)
	}
	defer conn.Close()
	fmt.Fprintf(out, "Target: %s:%d/%s\n", cfg.Host, cfg.Port, cfg.Database)

	// Runner lain menunggu maksimal 60 detik, lalu gagal tanpa mengubah schema.
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(1, 60))
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, os.DirFS(*dir),
		goose.WithSessionLocker(locker), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return err
	}
	if flags.Arg(0) == "status" {
		statuses, err := provider.Status(ctx)
		if err != nil {
			return err
		}
		for _, status := range statuses {
			fmt.Fprintf(out, "%-8s %s\n", status.State, status.Source.Path)
		}
		return nil
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return err
	}
	for _, result := range results {
		fmt.Fprintf(out, "OK %s (%s)\n", result.Source.Path, result.Duration)
	}
	fmt.Fprintf(out, "Selesai: %d migration diterapkan.\n", len(results))
	return nil
}
