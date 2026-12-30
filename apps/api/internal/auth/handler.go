package auth

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"

	"unggulmart/marketing-workspace/apps/api/internal/platform/httpx"
)

type sessionKey struct{}

// Current hanya dipakai di belakang RequireSession.
func Current(ctx context.Context) *Session {
	return ctx.Value(sessionKey{}).(*Session)
}

// RequireSession memverifikasi cookie, dan token CSRF pada semua method yang mengubah data.
func (s *Service) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := s.cookieToken(r)
		if token == "" {
			httpx.WriteError(w, r, httpx.SessionInvalid)
			return
		}
		session, err := s.find(r.Context(), s.pool, token)
		if err != nil {
			httpx.Fail(w, r, err)
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if subtle.ConstantTimeCompare(digest(r.Header.Get("X-CSRF-Token")), session.csrfHash) != 1 {
				httpx.WriteError(w, r, httpx.InvalidCSRF)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, session)))
	})
}

// RequireOwnPassword menutup semua fitur sampai password sementara diganti.
func RequireOwnPassword(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if Current(r.Context()).User.MustChangePassword {
			httpx.WriteError(w, r, httpx.PasswordChangeRequired)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireSupervisor adalah penyaring awal; mutasi memeriksa ulang role di dalam transaksi.
func RequireSupervisor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if Current(r.Context()).User.Role != "supervisor" {
			httpx.WriteError(w, r, httpx.Forbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if code := httpx.DecodeJSON(w, r, &input); code != "" {
		httpx.WriteError(w, r, code)
		return
	}
	session, err := s.Login(r.Context(), s.clientIP(r), input.Identifier, input.Password, s.cookieToken(r))
	s.respond(w, r, session, err)
}

func (s *Service) HandleChangePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if code := httpx.DecodeJSON(w, r, &input); code != "" {
		httpx.WriteError(w, r, code)
		return
	}
	session, err := s.ChangePassword(r.Context(), Current(r.Context()), input.CurrentPassword, input.NewPassword)
	s.respond(w, r, session, err)
}

func (s *Service) HandleMe(w http.ResponseWriter, r *http.Request) {
	httpx.WriteData(w, http.StatusOK, Current(r.Context()))
}

func (s *Service) HandleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.Logout(r.Context(), Current(r.Context())); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	s.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) respond(w http.ResponseWriter, r *http.Request, session *Session, err error) {
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	s.setCookie(w, session.token, 7*24*60*60)
	httpx.WriteData(w, http.StatusOK, session)
}

func (s *Service) cookieName() string {
	if s.opts.SecureCookie {
		return "__Host-um_session"
	}
	return "um_session"
}

func (s *Service) cookieToken(r *http.Request) string {
	cookie, err := r.Cookie(s.cookieName())
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (s *Service) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(), Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.opts.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
}

// clientIP memakai IP dari proxy web hanya bila rahasianya cocok; tanpa itu semua
// pengunjung web akan berbagi satu batas IP milik proxy.
func (s *Service) clientIP(r *http.Request) string {
	if s.opts.ProxySecret != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-UM-Proxy-Secret")), []byte(s.opts.ProxySecret)) == 1 {
		if ip := net.ParseIP(r.Header.Get("X-UM-Client-IP")); ip != nil {
			return ip.String()
		}
	}
	if s.opts.TrustRealIP {
		if ip := net.ParseIP(r.Header.Get("X-Real-IP")); ip != nil {
			return ip.String()
		}
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}
