package pages

import (
	"net/url"
	"strconv"

	"sim-tcb/internal/service"
)

const (
	ReportTabStock   = "stok"
	ReportTabRestock = "restock"
	ReportTabRecap   = "rekap"
)

type ReportsView struct {
	ActiveTab     string
	CategoryID    int32
	Status        string
	Categories    []service.ReportCategoryOption
	StockReport   service.StockReport
	RestockPlans  []service.ReportRestockPlanSummary
	LiveRestock   service.RestockReport
	CategoryRecap service.CategoryRecapReport
	Error         string
}

func (v ReportsView) TabURL(tab string) string {
	query := url.Values{}
	query.Set("tab", tab)
	if tab == ReportTabStock {
		if v.CategoryID > 0 {
			query.Set("kategori", strconv.FormatInt(int64(v.CategoryID), 10))
		}
		if v.Status != "" {
			query.Set("status", v.Status)
		}
	}
	return "/laporan?" + query.Encode()
}

func (v ReportsView) PDFDownloadURL() string {
	switch v.ActiveTab {
	case ReportTabRestock:
		return "/laporan/restock/live/pdf"
	case ReportTabRecap:
		return "/laporan/rekap/pdf"
	default:
		return v.stockExportURL("/laporan/stok/pdf")
	}
}

func (v ReportsView) ExcelDownloadURL() string {
	switch v.ActiveTab {
	case ReportTabRecap:
		return "/laporan/rekap/excel"
	case ReportTabStock:
		return v.stockExportURL("/laporan/stok/excel")
	default:
		return ""
	}
}

func (v ReportsView) ShowExcelAction() bool {
	return v.ActiveTab == ReportTabStock || v.ActiveTab == ReportTabRecap
}

func (v ReportsView) ShowTopPDFAction() bool {
	if v.ActiveTab == ReportTabRestock {
		return len(v.LiveRestock.Items) > 0
	}
	return true
}

func (v ReportsView) TopPDFLabel() string {
	if v.ActiveTab == ReportTabRestock {
		return "Cetak PDF Rekomendasi"
	}
	return "Cetak / PDF"
}

func (v ReportsView) stockExportURL(basePath string) string {
	query := url.Values{}
	if v.CategoryID > 0 {
		query.Set("kategori", strconv.FormatInt(int64(v.CategoryID), 10))
	}
	if v.Status != "" {
		query.Set("status", v.Status)
	}
	if len(query) == 0 {
		return basePath
	}
	return basePath + "?" + query.Encode()
}

func reportRupiah(hundredths int64) string {
	return service.FormatRupiah(hundredths)
}

func reportNumber(n int32) string {
	return strconv.FormatInt(int64(n), 10)
}
