package auth

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/httprate"
)

const RateLimitMessage = "Terlalu banyak percobaan masuk. Coba lagi dalam beberapa menit."

// SecurityHeaders attaches strict baseline HTTP security headers to every response.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'self'")
		next.ServeHTTP(w, r)
	})
}

// CSRF protects state-changing requests using Go 1.25's built-in Sec-Fetch-Site / Origin checks.
// Source: https://pkg.go.dev/net/http#CrossOriginProtection
func CSRF() func(http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	return func(next http.Handler) http.Handler {
		return protection.Handler(next)
	}
}

// RequireAuth redirects unauthenticated browsers to /login (or sets HX-Redirect for HTMX).
func RequireAuth(sm *scs.SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := OwnerID(r.Context(), sm); !ok {
				if r.Header.Get("HX-Request") == "true" {
					w.Header().Set("HX-Redirect", "/login")
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ExtractClientIP resolves the client IP, honoring X-Forwarded-For / X-Real-IP only when trustProxy is true.
func ExtractClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if first != "" {
				return first
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}

	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

// LoginRateLimit enforces at most 5 POST /login attempts per 15 minutes per client IP.
// Source: https://pkg.go.dev/github.com/go-chi/httprate
func LoginRateLimit(trustProxy bool, onLimit http.HandlerFunc) func(http.Handler) http.Handler {
	return LoginRateLimitWithWindow(5, 15*time.Minute, trustProxy, onLimit)
}

// CanonicalizeIP normalizes IPv4 addresses and buckets IPv6 addresses by /64 prefix.
func CanonicalizeIP(rawIP string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
	if err != nil {
		return strings.TrimSpace(rawIP)
	}
	addr = addr.Unmap()
	if addr.Is6() {
		prefix, err := addr.Prefix(64)
		if err == nil {
			return prefix.Masked().String()
		}
	}
	return addr.String()
}

// LoginRateLimitWithWindow allows deterministic window configuration in tests.
func LoginRateLimitWithWindow(limit int, window time.Duration, trustProxy bool, onLimit http.HandlerFunc) func(http.Handler) http.Handler {
	handler := onLimit
	if handler == nil {
		handler = func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, RateLimitMessage, http.StatusTooManyRequests)
		}
	}

	return httprate.Limit(
		limit,
		window,
		httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
			ip := ExtractClientIP(r, trustProxy)
			return CanonicalizeIP(ip), nil
		}),
		httprate.WithLimitHandler(handler),
	)
}
