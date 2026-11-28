package export

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"sim-tcb/internal/service"
)

func sampleStockReport(count int) service.StockReport {
	now := time.Date(2026, 11, 28, 7, 15, 0, 0, time.UTC)
	rows := make([]service.StockReportRow, 0, count)
	for i := 1; i <= count; i++ {
		stok := int32(i % 12)
		minStok := int32(5)
		status := "Aman"
		if stok == 0 {
			status = "Habis"
		} else if stok <= minStok {
			status = "Menipis"
		}
		buy := int64(2400000)
		sell := int64(3200000)
		rows = append(rows, service.StockReportRow{
			IDBarang:             int32(i),
			NamaBarang:           fmt.Sprintf("Lampu LED %dW", 5+(i%14)),
			SpesifikasiTeknis:    "220V Putih Cool Daylight E27",
			NamaKategori:         "Lampu LED & Bohlam",
			Merek:                "Philips",
			Satuan:               "pcs",
			HargaBeliHundredths:  buy,
			HargaJualHundredths:  sell,
			NilaiModalHundredths: int64(stok) * buy,
			StokTerkini:          stok,
			StokMinimum:          minStok,
			StatusStok:           status,
		})
	}
	return service.BuildStockReport(rows, service.ReportFilter{}, "", now)
}

func sampleRestockReport() service.RestockReport {
	now := time.Date(2026, 11, 28, 7, 15, 0, 0, time.UTC)
	items := []service.RestockReportRow{
		{
			IDBarang: 1, NamaBarang: "Lampu LED 12W", SpesifikasiTeknis: "220V E27 Putih",
			Merek: "Philips", Satuan: "pcs", StokSaatDicek: 0, StokMinimum: 10, JumlahDisarankan: 30,
			HargaBeliAcuanHundredths: 2400000, SubtotalEstimasiHundredths: 72000000,
			NamaPemasok: "Sales Distributor Lampu & Panel", JenisJalur: "Sales Pemasok",
		},
		{
			IDBarang: 2, NamaBarang: "Kabel NYM 2x2.5", SpesifikasiTeknis: "Tembaga 50m",
			Merek: "Eterna", Satuan: "roll", StokSaatDicek: 1, StokMinimum: 3, JumlahDisarankan: 4,
			HargaBeliAcuanHundredths: 42500000, SubtotalEstimasiHundredths: 170000000,
			NamaPemasok: "Pusat Grosir Kabel & Pipa", JenisJalur: "Grosir/Distributor",
		},
	}
	return service.BuildRestockReport(false, 12, "RST-20261128-01", now, "Campuran", "Dipesan", "Belanja rutin akhir pekan", items, now)
}

func sampleCategoryRecap() service.CategoryRecapReport {
	now := time.Date(2026, 11, 28, 7, 15, 0, 0, time.UTC)
	rows := []service.CategoryRecapRow{
		{IDKategori: 1, NamaKategori: "Lampu LED & Bohlam", JumlahItem: 8, ItemAman: 6, ItemKritis: 2, EstimasiNilaiModalHundredths: 185000000},
		{IDKategori: 2, NamaKategori: "Kabel Listrik", JumlahItem: 6, ItemAman: 4, ItemKritis: 2, EstimasiNilaiModalHundredths: 420000000},
		{IDKategori: 3, NamaKategori: "MCB & Kotak Panel", JumlahItem: 4, ItemAman: 4, ItemKritis: 0, EstimasiNilaiModalHundredths: 95000000},
	}
	return service.BuildCategoryRecapReport(rows, now)
}

func assertValidPDF(t *testing.T, pdfBytes []byte) {
	t.Helper()
	if len(pdfBytes) < 100 {
		t.Fatalf("PDF too small: got %d bytes", len(pdfBytes))
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("missing %%PDF- header, got prefix %q", string(pdfBytes[:min(16, len(pdfBytes))]))
	}
}

func TestGenerateStockPDF(t *testing.T) {
	t.Run("multi-page dataset", func(t *testing.T) {
		pdfBytes, err := GenerateStockPDF(sampleStockReport(45))
		if err != nil {
			t.Fatalf("GenerateStockPDF failed: %v", err)
		}
		assertValidPDF(t, pdfBytes)
	})

	t.Run("empty dataset", func(t *testing.T) {
		pdfBytes, err := GenerateStockPDF(sampleStockReport(0))
		if err != nil {
			t.Fatalf("GenerateStockPDF(empty) failed: %v", err)
		}
		assertValidPDF(t, pdfBytes)
	})
}

func TestGenerateRestockPDF(t *testing.T) {
	t.Run("saved plan", func(t *testing.T) {
		pdfBytes, err := GenerateRestockPDF(sampleRestockReport())
		if err != nil {
			t.Fatalf("GenerateRestockPDF failed: %v", err)
		}
		assertValidPDF(t, pdfBytes)
	})

	t.Run("empty dataset", func(t *testing.T) {
		now := time.Date(2026, 11, 28, 7, 15, 0, 0, time.UTC)
		empty := service.BuildRestockReport(true, 0, "RST-20261128-LIVE", now, "Campuran", "Rekomendasi Aktif", "", nil, now)
		pdfBytes, err := GenerateRestockPDF(empty)
		if err != nil {
			t.Fatalf("GenerateRestockPDF(empty) failed: %v", err)
		}
		assertValidPDF(t, pdfBytes)
	})
}

func TestGenerateCategoryRecapPDF(t *testing.T) {
	t.Run("populated", func(t *testing.T) {
		pdfBytes, err := GenerateCategoryRecapPDF(sampleCategoryRecap())
		if err != nil {
			t.Fatalf("GenerateCategoryRecapPDF failed: %v", err)
		}
		assertValidPDF(t, pdfBytes)
	})

	t.Run("empty", func(t *testing.T) {
		empty := service.BuildCategoryRecapReport(nil, time.Now())
		pdfBytes, err := GenerateCategoryRecapPDF(empty)
		if err != nil {
			t.Fatalf("GenerateCategoryRecapPDF(empty) failed: %v", err)
		}
		assertValidPDF(t, pdfBytes)
	})
}

func TestGenerateStockExcel(t *testing.T) {
	report := sampleStockReport(3)
	raw, err := GenerateStockExcel(report)
	if err != nil {
		t.Fatalf("GenerateStockExcel failed: %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("expected non-empty xlsx payload")
	}

	wb, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("open generated xlsx: %v", err)
	}
	defer func() { _ = wb.Close() }()

	if title, err := wb.GetCellValue(excelSheetStock, "A1"); err != nil || title != storeHeaderTitle {
		t.Fatalf("A1 = %q (err=%v), want %q", title, err, storeHeaderTitle)
	}
	if priceType, err := wb.GetCellType(excelSheetStock, "F6"); err != nil || priceType != excelize.CellTypeUnset {
		// Note: excelize stores numeric values with CellTypeUnset (general/numeric) rather than InlineString/SharedString
		if priceType == excelize.CellTypeSharedString || priceType == excelize.CellTypeInlineString {
			t.Fatalf("F6 must be numeric, got string cell type %v", priceType)
		}
	}
	if formula, err := wb.GetCellFormula(excelSheetStock, "K6"); err != nil || formula != "F6*H6" {
		if formula != "=F6*H6" {
			t.Fatalf("K6 formula = %q (err=%v), want =F6*H6", formula, err)
		}
	}
	if totalFormula, err := wb.GetCellFormula(excelSheetStock, "K9"); err != nil || (totalFormula != "SUM(K6:K8)" && totalFormula != "=SUM(K6:K8)") {
		t.Fatalf("K9 total formula = %q (err=%v), want SUM(K6:K8)", totalFormula, err)
	}
	if calcRaw, err := wb.CalcCellValue(excelSheetStock, "K9", excelize.Options{RawCellValue: true}); err != nil {
		t.Fatalf("CalcCellValue(K9 raw) failed: %v", err)
	} else if calcRaw != "144000" {
		t.Fatalf("CalcCellValue(K9 raw) = %q, want 144000 (1+2+3=6 units * 24000)", calcRaw)
	}
	if calcFormatted, err := wb.CalcCellValue(excelSheetStock, "K9"); err != nil {
		t.Fatalf("CalcCellValue(K9 formatted) failed: %v", err)
	} else if calcFormatted != "Rp 144,000" {
		t.Fatalf("CalcCellValue(K9 formatted) = %q, want Rp 144,000", calcFormatted)
	}
}

func TestGenerateCategoryRecapExcel(t *testing.T) {
	report := sampleCategoryRecap()
	raw, err := GenerateCategoryRecapExcel(report)
	if err != nil {
		t.Fatalf("GenerateCategoryRecapExcel failed: %v", err)
	}

	wb, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("open recap xlsx: %v", err)
	}
	defer func() { _ = wb.Close() }()

	if catName, err := wb.GetCellValue(excelSheetRecap, "B6"); err != nil || catName != "Lampu LED & Bohlam" {
		t.Fatalf("B6 = %q (err=%v), want Lampu LED & Bohlam", catName, err)
	}
	if totalLabel, err := wb.GetCellValue(excelSheetRecap, "B9"); err != nil || totalLabel != "TOTAL KESELURUHAN" {
		t.Fatalf("B9 = %q (err=%v), want TOTAL KESELURUHAN", totalLabel, err)
	}
	if formula, err := wb.GetCellFormula(excelSheetRecap, "F9"); err != nil || (formula != "SUM(F6:F8)" && formula != "=SUM(F6:F8)") {
		t.Fatalf("F9 formula = %q (err=%v), want SUM(F6:F8)", formula, err)
	}
	if calcRaw, err := wb.CalcCellValue(excelSheetRecap, "F9", excelize.Options{RawCellValue: true}); err != nil {
		t.Fatalf("CalcCellValue(F9 raw) failed: %v", err)
	} else if calcRaw != "7000000" {
		t.Fatalf("CalcCellValue(F9 raw) = %q, want 7000000", calcRaw)
	}
	if calcGrandTotal, err := wb.CalcCellValue(excelSheetRecap, "F9"); err != nil {
		t.Fatalf("CalcCellValue(F9 formatted) failed: %v", err)
	} else if calcGrandTotal != "Rp 7,000,000" {
		t.Fatalf("CalcCellValue(F9 formatted) = %q, want Rp 7,000,000", calcGrandTotal)
	}
	if calcItems, err := wb.CalcCellValue(excelSheetRecap, "C9"); err != nil {
		t.Fatalf("CalcCellValue(C9) failed: %v", err)
	} else if calcItems != "18" {
		t.Fatalf("CalcCellValue(C9) = %q, want 18", calcItems)
	}
}
