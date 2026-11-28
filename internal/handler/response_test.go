package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestTriggerSuccessTargetsToastAndCloseOutsideModal(t *testing.T) {
	response := httptest.NewRecorder()
	TriggerSuccess(response, "Stok berhasil diperbarui.", true)

	var events map[string]map[string]string
	if err := json.Unmarshal([]byte(response.Header().Get("HX-Trigger-After-Settle")), &events); err != nil {
		t.Fatal(err)
	}
	if events["closeModal"]["target"] != "body" || events["showToast"]["target"] != "body" {
		t.Fatalf("expected both events to target the body, got %v", events)
	}
	if got := events["showToast"]["message"]; got != "Stok berhasil diperbarui." {
		t.Fatalf("toast message = %q", got)
	}
}

func TestNoStoreMiddlewareSetsCacheControl(t *testing.T) {
	h := noStore(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/dasbor", nil)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if got := res.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

func TestSubmitLoginRejectsOversizedPassword(t *testing.T) {
	h := NewAuthHandler(nil, nil)
	form := url.Values{"password": {strings.Repeat("a", maxAuthPasswordBytes+1)}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := httptest.NewRecorder()
	h.SubmitLogin(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusUnauthorized)
	}
}
