package handler

import (
	"log/slog"
	"net/http"

	"github.com/alexedwards/scs/v2"

	"sim-tcb/internal/service"
	"sim-tcb/internal/ui/pages"
)

type DashboardHandler struct {
	dashboardService *service.DashboardService
	sessions         *scs.SessionManager
}

func NewDashboardHandler(dashboardService *service.DashboardService, sessions *scs.SessionManager) *DashboardHandler {
	return &DashboardHandler{dashboardService: dashboardService, sessions: sessions}
}

func (h *DashboardHandler) Show(w http.ResponseWriter, r *http.Request) {
	summary, err := h.dashboardService.GetSummary(r.Context())
	if err != nil {
		slog.Error("load dashboard summary failed", "error", err)
		http.Error(w, "Gagal memuat ringkasan stok.", http.StatusInternalServerError)
		return
	}
	flash := h.sessions.PopString(r.Context(), itemFlashKey)
	Render(w, r, http.StatusOK, pages.DashboardPage(summary, flash))
}

func ModulePlaceholder(title, activeNav string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		Render(w, r, http.StatusOK, pages.ModulePendingPage(title, activeNav))
	}
}
