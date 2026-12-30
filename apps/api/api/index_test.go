package handler

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

func TestExportedHandlerUsesSharedHTTPBoundary(t *testing.T) {
	// Synthetic process-local environment; never reads a database or sends traffic.
	for key, value := range map[string]string{
		"APP_ENV": "development", "VERCEL_ENV": "development",
		"APP_ORIGIN": "http://127.0.0.1:5173", "HTTP_ADDR": "127.0.0.1:8080",
		"REQUEST_TIMEOUT": "1s", "LOG_LEVEL": "error", "PUSH_ENABLED": "false", "CRON_ENABLED": "false",
		"DATABASE_URL": "postgres://synthetic@127.0.0.1:1/none", "CSRF_SECRET": "synthetic-csrf-secret-0123456789abcdef",
		"RATE_LIMIT_SECRET": "synthetic-rate-secret-0123456789abcdef", "IDEMPOTENCY_SECRET": "synthetic-idem-secret-0123456789abcdef",
	} {
		t.Setenv(key, value)
	}
	for _, path := range []string{"/", "/api/v1/synthetic/nested?filter=synthetic"} {
		w := httptest.NewRecorder()
		Handler(w, httptest.NewRequest("GET", path, nil))
		var body httpx.ErrorEnvelope
		if w.Code != 404 || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Error.Code != httpx.NotFound ||
			body.Error.RequestID != w.Header().Get("X-Request-ID") || body.Error.RequestID == "" {
			t.Fatalf("adapter lost shared error contract: %d %s", w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	Handler(w, httptest.NewRequest("POST", "/api/v1/synthetic/nested", nil))
	if w.Code != 403 {
		t.Fatalf("adapter bypassed Origin guard: %d", w.Code)
	}
}

// Builder Go Vercel mengganti nama module, sehingga impor internal/ di sini gagal hanya saat deploy.
func TestAdapterDoesNotImportInternal(t *testing.T) {
	source, err := os.ReadFile("index.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(source), "/internal/") {
		t.Fatal("api/index.go must reach internal packages through entry")
	}
}
