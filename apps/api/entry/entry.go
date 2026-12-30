// Package entry membuka internal/app untuk api/index.go. Builder Go Vercel mengganti
// nama module menjadi "handler", sehingga adapter tidak boleh mengimpor internal/ langsung.
package entry

import (
	"net/http"
	"os"

	"unggulmart/marketing-workspace/apps/api/internal/app"
)

func New() http.Handler {
	return app.FromEnvironment(os.LookupEnv, os.Stdout)
}
