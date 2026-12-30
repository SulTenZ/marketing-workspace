// Command bootstrap membuat Supervisor pertama pada database tanpa akun. Password
// hanya dibaca dari terminal, bukan argumen, environment, atau pipe.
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
	"time"

	"golang.org/x/term"
	"unggulmart/marketing-workspace/apps/api/internal/auth"
	"unggulmart/marketing-workspace/apps/api/internal/platform/db"
	"unggulmart/marketing-workspace/apps/api/internal/users"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Getenv("DATABASE_URL"), readPassword, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, url string, read func(prompt string) (string, error), out io.Writer) error {
	var profile users.Profile
	flags := flag.NewFlagSet("bootstrap", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&profile.Username, "username", "", "")
	flags.StringVar(&profile.DisplayName, "name", "", "")
	flags.StringVar(&profile.Email, "email", "", "")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return errors.New("pemakaian: bootstrap -username NAMA -name 'Nama Tampilan' [-email EMAIL]")
	}
	if err := profile.Validate(); err != nil {
		return err
	}
	pool, err := db.OpenPool(ctx, url)
	if err != nil {
		return fmt.Errorf("DATABASE_URL: %w", err)
	}
	defer pool.Close()
	target := pool.Config().ConnConfig
	fmt.Fprintf(out, "Target: %s:%d/%s\n", target.Host, target.Port, target.Database)

	password, err := read("Password sementara (12-128 karakter): ")
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	repeated, err := read("Ulangi password: ")
	if err != nil {
		return err
	}
	if repeated != password {
		return errors.New("password tidak sama")
	}

	// Batas waktu dimulai setelah pengguna selesai mengetik.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := users.BootstrapSupervisor(ctx, pool, profile, hash); err != nil {
		return err
	}
	fmt.Fprintf(out, "Supervisor %q dibuat. Password wajib diganti saat login pertama.\n", profile.Username)
	return nil
}

func readPassword(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", errors.New("jalankan dari terminal interaktif; password tidak dibaca dari pipe")
	}
	// Ctrl-C saat echo mati harus memulihkan terminal sebelum keluar.
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupt)
	go func() {
		<-interrupt
		_ = term.Restore(fd, state)
		os.Exit(130)
	}()
	fmt.Fprint(os.Stderr, prompt)
	value, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return string(value), err
}
