// Command fakedrive menjalankan Drive tiruan di memori untuk pengembangan dan test browser.
package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"unggulmart/marketing-workspace/apps/api/internal/drive/drivetest"
)

func main() {
	address := flag.String("addr", "127.0.0.1:0", "alamat loopback")
	flag.Parse()
	if err := run(*address); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}

func run(address string) error {
	host, _, err := net.SplitHostPort(address)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("alamat harus loopback")
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	fmt.Printf("Drive tiruan: http://%s\n", listener.Addr())
	server := &http.Server{Handler: drivetest.New(), ReadHeaderTimeout: 10 * time.Second}
	return server.Serve(listener)
}
