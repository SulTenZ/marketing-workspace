// Package handler adalah adapter Vercel; tidak membuat listener atau worker loop.
package handler

import (
	"net/http"
	"sync"

	"unggulmart/marketing-workspace/apps/api/entry"
)

var runtimeHandler = sync.OnceValue(entry.New)

func Handler(w http.ResponseWriter, r *http.Request) {
	runtimeHandler().ServeHTTP(w, r)
}
