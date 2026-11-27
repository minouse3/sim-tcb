package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"
)

func TestRequireAuth_RedirectsBrowserAndHTMX(t *testing.T) {
	sm := scs.New()
	protected := sm.LoadAndSave(RequireAuth(sm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, "/dasbor", nil)
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("expected 303 redirect to /login, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	htmxReq := httptest.NewRequest(http.MethodGet, "/dasbor", nil)
	htmxReq.Header.Set("HX-Request", "true")
	htmxRec := httptest.NewRecorder()
	protected.ServeHTTP(htmxRec, htmxReq)
	if htmxRec.Code != http.StatusUnauthorized || htmxRec.Header().Get("HX-Redirect") != "/login" {
		t.Fatalf("expected 401 with HX-Redirect=/login, got %d %q", htmxRec.Code, htmxRec.Header().Get("HX-Redirect"))
	}
}

func TestCSRF_RejectsCrossSitePost(t *testing.T) {
	h := CSRF()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	crossReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/login", nil)
	crossReq.Header.Set("Sec-Fetch-Site", "cross-site")
	crossRec := httptest.NewRecorder()
	h.ServeHTTP(crossRec, crossReq)
	if crossRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site POST, got %d", crossRec.Code)
	}

	sameReq := httptest.NewRequest(http.MethodPost, "http://localhost:8080/login", nil)
	sameReq.Header.Set("Sec-Fetch-Site", "same-origin")
	sameRec := httptest.NewRecorder()
	h.ServeHTTP(sameRec, sameReq)
	if sameRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for same-origin POST, got %d", sameRec.Code)
	}
}

func TestLoginRateLimit_BlocksSixthAttempt(t *testing.T) {
	limiter := LoginRateLimitWithWindow(5, time.Minute, false, nil)
	h := limiter(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))

	for i := 1; i <= 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		req.RemoteAddr = "192.168.1.50:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.RemoteAddr = "192.168.1.50:12345"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("6th attempt: expected 429, got %d", rec.Code)
	}
}

func TestExtractClientIP_RespectsTrustProxy(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.RemoteAddr = "172.18.0.2:44321"
	req.Header.Set("X-Forwarded-For", "203.0.113.10, 172.18.0.2")

	if got := ExtractClientIP(req, false); got != "172.18.0.2" {
		t.Fatalf("trustProxy=false: expected 172.18.0.2, got %s", got)
	}
	if got := ExtractClientIP(req, true); got != "203.0.113.10" {
		t.Fatalf("trustProxy=true: expected 203.0.113.10, got %s", got)
	}
}

func TestSecurityHeaders_Present(t *testing.T) {
	h := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	required := []string{
		"X-Content-Type-Options",
		"X-Frame-Options",
		"Referrer-Policy",
		"Content-Security-Policy",
	}
	for _, hdr := range required {
		if rec.Header().Get(hdr) == "" {
			t.Errorf("missing required security header %s", hdr)
		}
	}
}
