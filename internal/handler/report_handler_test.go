package handler

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"

	"sim-tcb/internal/service"
)

type stubReportService struct {
	categories   []service.ReportCategoryOption
	stockReport  service.StockReport
	restockPlans []service.ReportRestockPlanSummary
	planReports  map[int32]service.RestockReport
	liveRestock  service.RestockReport
	recapReport  service.CategoryRecapReport
	err          error
}

func (s *stubReportService) ListCategories(context.Context) ([]service.ReportCategoryOption, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.categories, nil
}

func (s *stubReportService) GetStockReport(_ context.Context, filter service.ReportFilter) (service.StockReport, error) {
	if s.err != nil {
		return service.StockReport{}, s.err
	}
	r := s.stockReport
	r.CategoryID = filter.CategoryID
	r.Status = filter.Status
	return r, nil
}

func (s *stubReportService) ListRestockPlans(context.Context) ([]service.ReportRestockPlanSummary, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.restockPlans, nil
}

func (s *stubReportService) GetRestockPlanReport(_ context.Context, id int32) (service.RestockReport, error) {
	if s.err != nil {
		return service.RestockReport{}, s.err
	}
	r, ok := s.planReports[id]
	if !ok {
		return service.RestockReport{}, service.ErrReportRestockPlanNotFound
	}
	return r, nil
}

func (s *stubReportService) GetLiveRestockReport(context.Context) (service.RestockReport, error) {
	if s.err != nil {
		return service.RestockReport{}, s.err
	}
	return s.liveRestock, nil
}

func (s *stubReportService) GetCategoryRecapReport(context.Context) (service.CategoryRecapReport, error) {
	if s.err != nil {
		return service.CategoryRecapReport{}, s.err
	}
	return s.recapReport, nil
}

func newTestReportStub() *stubReportService {
	now := time.Date(2026, 11, 28, 7, 0, 0, 0, time.UTC)
	stock := service.BuildStockReport([]service.StockReportRow{
		{
			IDBarang: 1, NamaBarang: "Lampu LED 12W", SpesifikasiTeknis: "220V E27",
			NamaKategori: "Lampu", Merek: "Philips", Satuan: "pcs",
			HargaBeliHundredths: 2400000, HargaJualHundredths: 3200000,
			NilaiModalHundredths: 24000000, StokTerkini: 10, StokMinimum: 5, StatusStok: "Aman",
		},
	}, service.ReportFilter{}, "", now)

	liveItems := []service.RestockReportRow{
		{
			IDBarang: 2, NamaBarang: "MCB 6A", SpesifikasiTeknis: "1P 6A",
			Merek: "Schneider", Satuan: "pcs", StokSaatDicek: 0, StokMinimum: 4, JumlahDisarankan: 10,
			HargaBeliAcuanHundredths: 4500000, SubtotalEstimasiHundredths: 45000000,
			NamaPemasok: "Sales Distributor Lampu & Panel", JenisJalur: "Sales Pemasok",
		},
	}
	savedPlan := service.BuildRestockReport(false, 5, "RST-20261128-01", now, "Sales Pemasok", "Dipesan", "Catatan tes", liveItems, now)
	livePlan := service.BuildRestockReport(true, 0, "RST-20261128-LIVE", now, "Sales Pemasok", "Rekomendasi Aktif", "", liveItems, now)

	recap := service.BuildCategoryRecapReport([]service.CategoryRecapRow{
		{IDKategori: 1, NamaKategori: "Lampu", JumlahItem: 4, ItemAman: 3, ItemKritis: 1, EstimasiNilaiModalHundredths: 96000000},
	}, now)

	return &stubReportService{
		categories:  []service.ReportCategoryOption{{ID: 1, Name: "Lampu"}},
		stockReport: stock,
		restockPlans: []service.ReportRestockPlanSummary{
			{
				ID: 5, NomorDokumen: "RST-20261128-01", TanggalDibuat: now,
				TanggalText: service.FormatWIBTimestamp(now), JalurBelanja: "Sales Pemasok",
				StatusRencana: "Dipesan", JumlahItem: 1, EstimasiTotalHundredths: 45000000,
			},
		},
		planReports: map[int32]service.RestockReport{5: savedPlan},
		liveRestock: livePlan,
		recapReport: recap,
	}
}

func newReportTestRouter(stub reportDataService) http.Handler {
	h := NewReportHandler(stub)
	r := chi.NewRouter()
	r.Get("/laporan", h.Index)
	r.Get("/laporan/stok/pdf", h.StockPDF)
	r.Get("/laporan/stok/excel", h.StockExcel)
	r.Get("/laporan/restock/{id}/pdf", h.RestockPDF)
	r.Get("/laporan/rekap/pdf", h.CategoryRecapPDF)
	r.Get("/laporan/rekap/excel", h.CategoryRecapExcel)
	return r
}

func TestReportHandlerIndexTabsAndHTMX(t *testing.T) {
	router := newReportTestRouter(newTestReportStub())

	t.Run("stock tab full page includes PDF and Excel links", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/laporan?tab=stok&kategori=1&status=Aman", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "<!doctype html>") && !strings.Contains(body, "<!DOCTYPE html>") {
			t.Fatal("expected full HTML document")
		}
		if !strings.Contains(body, "/laporan/stok/pdf?kategori=1&amp;status=Aman") {
			t.Fatalf("expected filtered PDF export link in body")
		}
		if !strings.Contains(body, "/laporan/stok/excel?kategori=1&amp;status=Aman") {
			t.Fatalf("expected filtered Excel export link in body")
		}
	})

	t.Run("restock tab HTMX partial hides Excel button and lists saved plan", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/laporan?tab=restock", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "laporan-workspace")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if strings.Contains(body, "<!DOCTYPE html>") {
			t.Fatal("expected HTMX workspace partial without full document shell")
		}
		if strings.Contains(body, "Ekspor Excel") {
			t.Fatal("Excel button must be hidden on Restock tab")
		}
		if !strings.Contains(body, "RST-20261128-01") || !strings.Contains(body, "/laporan/restock/5/pdf") {
			t.Fatal("expected saved restock plan and PDF download link")
		}
	})

	t.Run("recap tab renders TOTAL KESELURUHAN and export links", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/laporan?tab=rekap", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "TOTAL KESELURUHAN") {
			t.Fatal("expected TOTAL KESELURUHAN row")
		}
		if !strings.Contains(body, "/laporan/rekap/pdf") || !strings.Contains(body, "/laporan/rekap/excel") {
			t.Fatal("expected recap PDF and Excel links")
		}
	})

	t.Run("error state returns 500 with X-Item-Error on HTMX", func(t *testing.T) {
		errRouter := newReportTestRouter(&stubReportService{err: errors.New("db down")})
		req := httptest.NewRequest(http.MethodGet, "/laporan?tab=rekap", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "laporan-workspace")
		rec := httptest.NewRecorder()
		errRouter.ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if rec.Header().Get("X-Item-Error") != "true" {
			t.Fatal("expected X-Item-Error header for HTMX error swap")
		}
		if !strings.Contains(rec.Body.String(), "Coba Lagi") {
			t.Fatal("expected retry link in error state")
		}
	})
}

func TestReportHandlerExports(t *testing.T) {
	router := newReportTestRouter(newTestReportStub())

	pdfEndpoints := []struct {
		name string
		path string
		disp string
	}{
		{name: "stock pdf attachment", path: "/laporan/stok/pdf", disp: "attachment;"},
		{name: "stock pdf inline preview", path: "/laporan/stok/pdf?preview=1", disp: "inline;"},
		{name: "restock saved plan pdf", path: "/laporan/restock/5/pdf", disp: "attachment;"},
		{name: "restock live snapshot pdf", path: "/laporan/restock/live/pdf", disp: "attachment;"},
		{name: "restock live query flag pdf", path: "/laporan/restock/0/pdf?live=1", disp: "attachment;"},
		{name: "recap pdf", path: "/laporan/rekap/pdf", disp: "attachment;"},
	}

	for _, tc := range pdfEndpoints {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/pdf" {
				t.Fatalf("Content-Type = %q, want application/pdf", got)
			}
			if got := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(got, tc.disp) {
				t.Fatalf("Content-Disposition = %q, want prefix %q", got, tc.disp)
			}
			if !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
				t.Fatal("response body is not a valid PDF")
			}
		})
	}

	t.Run("restock missing plan returns 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/laporan/restock/999/pdf", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	excelEndpoints := []string{"/laporan/stok/excel", "/laporan/rekap/excel"}
	for _, path := range excelEndpoints {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
				t.Fatalf("Content-Type = %q", got)
			}
			wb, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
			if err != nil {
				t.Fatalf("invalid xlsx workbook: %v", err)
			}
			_ = wb.Close()
		})
	}
}
