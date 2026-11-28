package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/a-h/templ"
)

func IsHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func Render(w http.ResponseWriter, r *http.Request, status int, component templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := component.Render(r.Context(), w); err != nil {
		slog.Error("render templ component failed", "path", r.URL.Path, "error", err)
	}
}

func TriggerToast(w http.ResponseWriter, kind, message string, closeModal bool) {
	title := "Berhasil"
	if kind == "error" {
		title = "Gagal"
	}
	payload := map[string]any{
		"showToast": map[string]string{
			"target":  "body",
			"kind":    kind,
			"title":   title,
			"message": message,
		},
	}
	if closeModal {
		payload["closeModal"] = map[string]string{"target": "body"}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	w.Header().Set("HX-Trigger-After-Settle", string(raw))
}

func TriggerSuccess(w http.ResponseWriter, message string, closeModal bool) {
	TriggerToast(w, "success", message, closeModal)
}

func TriggerError(w http.ResponseWriter, message string) {
	TriggerToast(w, "error", message, false)
}
