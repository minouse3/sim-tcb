package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/alexedwards/scs/v2"

	"sim-tcb/internal/auth"
	"sim-tcb/internal/service"
	"sim-tcb/internal/ui/pages"
)

type AuthHandler struct {
	authService *service.AuthService
	sessions    *scs.SessionManager
}

func NewAuthHandler(authService *service.AuthService, sessions *scs.SessionManager) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		sessions:    sessions,
	}
}

func (h *AuthHandler) ShowLogin(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.OwnerID(r.Context(), h.sessions); ok {
		http.Redirect(w, r, "/dasbor", http.StatusSeeOther)
		return
	}
	flashMsg := ""
	if r.URL.Query().Get("status") == "logout" {
		flashMsg = "Anda berhasil keluar dari sistem."
	}
	Render(w, r, http.StatusOK, pages.LoginPage("", flashMsg))
}

func (h *AuthHandler) LoginRateLimited(w http.ResponseWriter, r *http.Request) {
	Render(w, r, http.StatusTooManyRequests, pages.LoginPage(auth.RateLimitMessage, ""))
}

const (
	maxAuthFormBytes     = 8 << 10
	maxAuthPasswordBytes = 1024
)

func (h *AuthHandler) SubmitLogin(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthFormBytes)
	if err := r.ParseForm(); err != nil {
		Render(w, r, http.StatusBadRequest, pages.LoginPage("Permintaan tidak valid.", ""))
		return
	}

	password := r.FormValue("password")
	if len(password) > maxAuthPasswordBytes {
		Render(w, r, http.StatusUnauthorized, pages.LoginPage("Kata sandi salah.", ""))
		return
	}
	owner, err := h.authService.Authenticate(r.Context(), password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) || errors.Is(err, service.ErrEmptyPassword) {
			Render(w, r, http.StatusUnauthorized, pages.LoginPage("Kata sandi salah.", ""))
			return
		}
		slog.Error("authenticate failed", "error", err)
		Render(w, r, http.StatusInternalServerError, pages.LoginPage("Terjadi kesalahan sistem. Coba lagi.", ""))
		return
	}

	if err := h.sessions.RenewToken(r.Context()); err != nil {
		slog.Error("renew session token failed", "error", err)
		Render(w, r, http.StatusInternalServerError, pages.LoginPage("Terjadi kesalahan sesi. Coba lagi.", ""))
		return
	}

	auth.PutOwnerID(r.Context(), h.sessions, owner.IDPengguna)
	http.Redirect(w, r, "/dasbor", http.StatusSeeOther)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.sessions.Destroy(r.Context()); err != nil {
		slog.Error("destroy session failed", "error", err)
	}
	http.Redirect(w, r, "/login?status=logout", http.StatusSeeOther)
}

func (h *AuthHandler) ShowChangePassword(w http.ResponseWriter, r *http.Request) {
	if IsHTMX(r) {
		Render(w, r, http.StatusOK, pages.PasswordModal(""))
		return
	}
	Render(w, r, http.StatusOK, pages.PasswordPage("", ""))
}

func (h *AuthHandler) SubmitChangePassword(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := auth.OwnerID(r.Context(), h.sessions)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAuthFormBytes)
	if err := r.ParseForm(); err != nil {
		h.renderPasswordError(w, r, http.StatusBadRequest, "Permintaan tidak valid.")
		return
	}

	current := r.FormValue("current_password")
	next := r.FormValue("new_password")
	confirm := r.FormValue("confirm_password")
	if len(current) > maxAuthPasswordBytes || len(next) > maxAuthPasswordBytes || len(confirm) > maxAuthPasswordBytes {
		h.renderPasswordError(w, r, http.StatusUnprocessableEntity, "Kata sandi terlalu panjang.")
		return
	}

	if err := h.authService.ChangePassword(r.Context(), ownerID, current, next, confirm); err != nil {
		h.renderPasswordError(w, r, http.StatusUnprocessableEntity, err.Error())
		return
	}

	if err := h.sessions.RenewToken(r.Context()); err != nil {
		slog.Error("renew session after password change failed", "error", err)
	}

	if IsHTMX(r) {
		TriggerToast(w, "success", "Kata sandi berhasil diperbarui.", true)
		w.WriteHeader(http.StatusOK)
		return
	}
	Render(w, r, http.StatusOK, pages.PasswordPage("", "Kata sandi berhasil diperbarui."))
}

func (h *AuthHandler) renderPasswordError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	if IsHTMX(r) {
		Render(w, r, status, pages.PasswordModal(msg))
		return
	}
	Render(w, r, status, pages.PasswordPage(msg, ""))
}
