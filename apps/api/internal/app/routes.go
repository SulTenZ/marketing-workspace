package app

import (
	"crypto/subtle"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"unggulmart/marketing-workspace/apps/api/internal/auth"
	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
	"unggulmart/marketing-workspace/apps/api/internal/tasks"
	"unggulmart/marketing-workspace/apps/api/internal/users"
)

const base = "/api/v1"

func mount(router chi.Router, cfg Config, pool *pgxpool.Pool) {
	sessions := auth.NewService(pool, auth.Options{
		CSRFSecret:      []byte(cfg.CSRFSecret),
		RateLimitSecret: []byte(cfg.RateLimitSecret),
		SecureCookie:    cfg.Environment != "development",
		TrustRealIP:     cfg.OnVercel,
		ProxySecret:     cfg.ProxySecret,
	})

	router.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteData(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		want := "Bearer " + cfg.MonitoringToken
		if cfg.MonitoringToken == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(want)) != 1 {
			httpx.WriteError(w, r, httpx.SessionInvalid)
			return
		}
		if pool.Ping(r.Context()) != nil {
			httpx.WriteError(w, r, httpx.ServiceUnavailable)
			return
		}
		httpx.WriteData(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	router.Post(base+"/auth/login", sessions.HandleLogin)
	// Satu-satunya endpoint bersesi yang terbuka selama password masih sementara.
	router.Group(func(r chi.Router) {
		r.Use(sessions.RequireSession)
		r.Get(base+"/auth/me", sessions.HandleMe)
		r.Post(base+"/auth/logout", sessions.HandleLogout)
		r.Post(base+"/auth/change-password", sessions.HandleChangePassword)
	})

	accounts := users.NewService(pool, sessions, []byte(cfg.IdempotencySecret))
	router.Group(func(r chi.Router) {
		r.Use(sessions.RequireSession, auth.RequireOwnPassword)
		r.Get(base+"/users", accounts.HandleList)
		tasks.NewService(pool, []byte(cfg.IdempotencySecret)).Mount(r, base)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireSupervisor)
			r.Get(base+"/admin/users", accounts.HandleAdminList)
			r.Post(base+"/admin/users", accounts.HandleCreate)
			r.Patch(base+"/admin/users/{id}", accounts.HandleUpdate)
			r.Post(base+"/admin/users/{id}/reset-password", accounts.HandleResetPassword)
			r.Get(base+"/admin/settings", accounts.HandleSettings)
			r.Patch(base+"/admin/settings", accounts.HandleUpdateSettings)
			r.Get(base+"/admin/audit", accounts.HandleAudit)
		})
	})
}
