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

func Render(w http.ResponseWriter, r *http.Request, status int, component templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := component.Render(r.Context(), w); err != nil {
		slog.Error("render templ component failed", "path", r.URL.Path, "error", err)
	}
}

func TriggerToast(w http.ResponseWriter, kind, message string, closeModal bool) {
	payload := map[string]any{
		"showToast": map[string]string{
			"kind":    kind,
			"message": message,
		},
	}
	if closeModal {
		payload["closeModal"] = true
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	w.Header().Set("HX-Trigger", string(raw))
}
