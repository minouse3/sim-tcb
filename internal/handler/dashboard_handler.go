package handler

import (
	"log/slog"
	"net/http"

	"sim-tcb/internal/service"
	"sim-tcb/internal/ui/pages"
)

type DashboardHandler struct {
	dashboardService *service.DashboardService
}

func NewDashboardHandler(dashboardService *service.DashboardService) *DashboardHandler {
	return &DashboardHandler{dashboardService: dashboardService}
}

func (h *DashboardHandler) Show(w http.ResponseWriter, r *http.Request) {
	summary, err := h.dashboardService.GetSummary(r.Context())
	if err != nil {
		slog.Error("load dashboard summary failed", "error", err)
		http.Error(w, "Gagal memuat ringkasan stok.", http.StatusInternalServerError)
		return
	}
	Render(w, r, http.StatusOK, pages.DashboardPage(summary))
}

func ModulePlaceholder(title, activeNav string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		Render(w, r, http.StatusOK, pages.ModulePendingPage(title, activeNav))
	}
}
