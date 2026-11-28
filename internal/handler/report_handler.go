package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"sim-tcb/internal/export"
	"sim-tcb/internal/service"
	"sim-tcb/internal/ui/pages"
)

const reportWorkspaceID = "laporan-workspace"

type reportDataService interface {
	ListCategories(context.Context) ([]service.ReportCategoryOption, error)
	GetStockReport(context.Context, service.ReportFilter) (service.StockReport, error)
	ListRestockPlans(context.Context) ([]service.ReportRestockPlanSummary, error)
	GetRestockPlanReport(context.Context, int32) (service.RestockReport, error)
	GetLiveRestockReport(context.Context) (service.RestockReport, error)
	GetCategoryRecapReport(context.Context) (service.CategoryRecapReport, error)
}

type ReportHandler struct {
	service reportDataService
}

func NewReportHandler(reports reportDataService) *ReportHandler {
	return &ReportHandler{service: reports}
}

func (h *ReportHandler) Index(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "HX-Request, HX-Target, HX-History-Restore-Request")

	tab := normalizeReportTab(r.URL.Query().Get("tab"))
	filter := parseReportFilter(r.URL.Query())
	view := pages.ReportsView{
		ActiveTab:  tab,
		CategoryID: filter.CategoryID,
		Status:     filter.Status,
	}

	statusCode := http.StatusOK
	switch tab {
	case pages.ReportTabRestock:
		plans, err := h.service.ListRestockPlans(r.Context())
		if err != nil {
			slog.Error("load restock plans for report failed", "error", err)
			view.Error = "Gagal memuat daftar rencana restock. Coba lagi."
			statusCode = http.StatusInternalServerError
		} else {
			view.RestockPlans = plans
			live, err := h.service.GetLiveRestockReport(r.Context())
			if err != nil {
				slog.Error("load live restock snapshot failed", "error", err)
				view.Error = "Gagal memuat rekomendasi restock saat ini. Coba lagi."
				statusCode = http.StatusInternalServerError
			} else {
				view.LiveRestock = live
			}
		}
	case pages.ReportTabRecap:
		recap, err := h.service.GetCategoryRecapReport(r.Context())
		if err != nil {
			slog.Error("load category recap report failed", "error", err)
			view.Error = "Gagal memuat rekapitulasi nilai per kategori. Coba lagi."
			statusCode = http.StatusInternalServerError
		} else {
			view.CategoryRecap = recap
		}
	default:
		categories, err := h.service.ListCategories(r.Context())
		if err != nil {
			slog.Error("load report categories failed", "error", err)
			view.Error = "Gagal memuat daftar kategori laporan. Coba lagi."
			statusCode = http.StatusInternalServerError
		} else {
			view.Categories = categories
			stockReport, err := h.service.GetStockReport(r.Context(), filter)
			if err != nil {
				slog.Error("load stock report failed", "error", err)
				view.Error = "Gagal memuat laporan stok terkini. Coba lagi."
				statusCode = http.StatusInternalServerError
			} else {
				view.StockReport = stockReport
			}
		}
	}

	if isReportWorkspaceRequest(r) {
		if statusCode != http.StatusOK {
			w.Header().Set("X-Item-Error", "true")
		}
		Render(w, r, statusCode, pages.ReportsWorkspace(view))
		return
	}
	Render(w, r, statusCode, pages.ReportsPage(view))
}

func (h *ReportHandler) StockPDF(w http.ResponseWriter, r *http.Request) {
	filter := parseReportFilter(r.URL.Query())
	report, err := h.service.GetStockReport(r.Context(), filter)
	if err != nil {
		slog.Error("query stock report for pdf failed", "error", err)
		http.Error(w, "Gagal membuat laporan PDF stok barang.", http.StatusInternalServerError)
		return
	}
	pdfBytes, err := export.GenerateStockPDF(report)
	if err != nil {
		slog.Error("generate stock pdf failed", "error", err)
		http.Error(w, "Gagal membuat berkas PDF stok barang.", http.StatusInternalServerError)
		return
	}
	filename := fmt.Sprintf("laporan-stok-terkini-%s.pdf", service.FormatWIBFilenameDate(report.PrintedAt))
	writeExportResponse(w, r, "application/pdf", filename, pdfBytes)
}

func (h *ReportHandler) StockExcel(w http.ResponseWriter, r *http.Request) {
	filter := parseReportFilter(r.URL.Query())
	report, err := h.service.GetStockReport(r.Context(), filter)
	if err != nil {
		slog.Error("query stock report for excel failed", "error", err)
		http.Error(w, "Gagal membuat laporan Excel stok barang.", http.StatusInternalServerError)
		return
	}
	xlsxBytes, err := export.GenerateStockExcel(report)
	if err != nil {
		slog.Error("generate stock excel failed", "error", err)
		http.Error(w, "Gagal membuat berkas Excel stok barang.", http.StatusInternalServerError)
		return
	}
	filename := fmt.Sprintf("laporan-stok-terkini-%s.xlsx", service.FormatWIBFilenameDate(report.PrintedAt))
	writeExportResponse(w, r, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", filename, xlsxBytes)
}

func (h *ReportHandler) RestockPDF(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(chi.URLParam(r, "id"))
	isLive := strings.EqualFold(rawID, "live") || r.URL.Query().Get("live") == "1"

	var (
		report service.RestockReport
		err    error
	)
	if isLive {
		report, err = h.service.GetLiveRestockReport(r.Context())
	} else {
		parsedID, parseErr := strconv.ParseInt(rawID, 10, 32)
		if parseErr != nil || parsedID <= 0 {
			http.Error(w, "Rencana restock tidak ditemukan.", http.StatusNotFound)
			return
		}
		report, err = h.service.GetRestockPlanReport(r.Context(), int32(parsedID))
	}
	if err != nil {
		if errors.Is(err, service.ErrReportRestockPlanNotFound) {
			http.Error(w, "Rencana restock tidak ditemukan.", http.StatusNotFound)
			return
		}
		slog.Error("query restock report for pdf failed", "error", err)
		http.Error(w, "Gagal membuat laporan PDF daftar belanja restock.", http.StatusInternalServerError)
		return
	}

	pdfBytes, err := export.GenerateRestockPDF(report)
	if err != nil {
		slog.Error("generate restock pdf failed", "error", err)
		http.Error(w, "Gagal membuat berkas PDF daftar belanja restock.", http.StatusInternalServerError)
		return
	}
	safeDoc := sanitizeFilenamePart(report.NomorDokumen)
	if safeDoc == "" {
		safeDoc = "restock-" + service.FormatWIBFilenameDate(report.PrintedAt)
	}
	filename := fmt.Sprintf("daftar-belanja-%s.pdf", safeDoc)
	writeExportResponse(w, r, "application/pdf", filename, pdfBytes)
}

func (h *ReportHandler) CategoryRecapPDF(w http.ResponseWriter, r *http.Request) {
	report, err := h.service.GetCategoryRecapReport(r.Context())
	if err != nil {
		slog.Error("query category recap for pdf failed", "error", err)
		http.Error(w, "Gagal membuat laporan PDF rekap kategori.", http.StatusInternalServerError)
		return
	}
	pdfBytes, err := export.GenerateCategoryRecapPDF(report)
	if err != nil {
		slog.Error("generate category recap pdf failed", "error", err)
		http.Error(w, "Gagal membuat berkas PDF rekap kategori.", http.StatusInternalServerError)
		return
	}
	filename := fmt.Sprintf("rekap-inventaris-kategori-%s.pdf", service.FormatWIBFilenameDate(report.PrintedAt))
	writeExportResponse(w, r, "application/pdf", filename, pdfBytes)
}

func (h *ReportHandler) CategoryRecapExcel(w http.ResponseWriter, r *http.Request) {
	report, err := h.service.GetCategoryRecapReport(r.Context())
	if err != nil {
		slog.Error("query category recap for excel failed", "error", err)
		http.Error(w, "Gagal membuat laporan Excel rekap kategori.", http.StatusInternalServerError)
		return
	}
	xlsxBytes, err := export.GenerateCategoryRecapExcel(report)
	if err != nil {
		slog.Error("generate category recap excel failed", "error", err)
		http.Error(w, "Gagal membuat berkas Excel rekap kategori.", http.StatusInternalServerError)
		return
	}
	filename := fmt.Sprintf("rekap-inventaris-kategori-%s.xlsx", service.FormatWIBFilenameDate(report.PrintedAt))
	writeExportResponse(w, r, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", filename, xlsxBytes)
}

func writeExportResponse(w http.ResponseWriter, r *http.Request, contentType, filename string, payload []byte) {
	disposition := "attachment"
	if r.URL.Query().Get("preview") == "1" && contentType == "application/pdf" {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disposition, filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func normalizeReportTab(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case pages.ReportTabRestock:
		return pages.ReportTabRestock
	case pages.ReportTabRecap:
		return pages.ReportTabRecap
	default:
		return pages.ReportTabStock
	}
}

func parseReportFilter(values url.Values) service.ReportFilter {
	var filter service.ReportFilter
	if id, err := strconv.ParseInt(values.Get("kategori"), 10, 32); err == nil && id > 0 {
		filter.CategoryID = int32(id)
	}
	filter.Status = strings.TrimSpace(values.Get("status"))
	return service.NormalizeReportFilter(filter)
}

func isReportWorkspaceRequest(r *http.Request) bool {
	target := strings.TrimPrefix(r.Header.Get("HX-Target"), "#")
	return IsHTMX(r) && target == reportWorkspaceID && r.Header.Get("HX-History-Restore-Request") != "true"
}

func sanitizeFilenamePart(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	return b.String()
}
