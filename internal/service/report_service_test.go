package service

import (
	"testing"
	"time"
)

func TestFormatRupiah(t *testing.T) {
	tests := []struct {
		name       string
		hundredths int64
		want       string
	}{
		{name: "zero", hundredths: 0, want: "Rp 0"},
		{name: "whole thousands", hundredths: 2400000, want: "Rp 24.000"},
		{name: "millions", hundredths: 8300000000, want: "Rp 83.000.000"},
		{name: "with cents", hundredths: 1250050, want: "Rp 12.500,50"},
		{name: "negative", hundredths: -500000, want: "-Rp 5.000"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatRupiah(tc.hundredths); got != tc.want {
				t.Fatalf("FormatRupiah(%d) = %q, want %q", tc.hundredths, got, tc.want)
			}
		})
	}
}

func TestSuggestedRestockQty(t *testing.T) {
	tests := []struct {
		target, current, want int32
	}{
		{target: 50, current: 12, want: 38},
		{target: 10, current: 10, want: 1},
		{target: 5, current: 8, want: 1},
		{target: 0, current: 0, want: 1},
	}
	for _, tc := range tests {
		if got := SuggestedRestockQty(tc.target, tc.current); got != tc.want {
			t.Fatalf("SuggestedRestockQty(%d, %d) = %d, want %d", tc.target, tc.current, got, tc.want)
		}
	}
}

func TestBuildStockReportAndFilterSummary(t *testing.T) {
	printedAt := time.Date(2026, 11, 28, 7, 30, 0, 0, time.UTC)
	rows := []StockReportRow{
		{
			IDBarang: 1, NamaBarang: "Lampu LED 12W", NamaKategori: "Lampu", Merek: "Philips",
			Satuan: "pcs", HargaBeliHundredths: 2400000, HargaJualHundredths: 3200000,
			NilaiModalHundredths: 24000000, StokTerkini: 10, StokMinimum: 5, StatusStok: "Aman",
		},
		{
			IDBarang: 2, NamaBarang: "Kabel NYM 2x2.5", NamaKategori: "Kabel", Merek: "Eterna",
			Satuan: "meter", HargaBeliHundredths: 1200000, HargaJualHundredths: 1600000,
			NilaiModalHundredths: 6000000, StokTerkini: 5, StokMinimum: 10, StatusStok: "Menipis",
		},
		{
			IDBarang: 3, NamaBarang: "MCB 6A", NamaKategori: "MCB & Panel", Merek: "Schneider",
			Satuan: "pcs", HargaBeliHundredths: 4500000, HargaJualHundredths: 5800000,
			NilaiModalHundredths: 0, StokTerkini: 0, StokMinimum: 4, StatusStok: "Habis",
		},
	}

	report := BuildStockReport(rows, ReportFilter{CategoryID: 2, Status: "Menipis"}, "Kabel", printedAt)
	if report.TotalItems != 3 {
		t.Fatalf("TotalItems = %d, want 3", report.TotalItems)
	}
	if report.TotalAman != 1 || report.TotalMenipis != 1 || report.TotalHabis != 1 {
		t.Fatalf("counts = (%d,%d,%d), want (1,1,1)", report.TotalAman, report.TotalMenipis, report.TotalHabis)
	}
	if report.TotalStockUnits != 15 {
		t.Fatalf("TotalStockUnits = %d, want 15", report.TotalStockUnits)
	}
	if report.TotalCapitalHundredths != 30000000 {
		t.Fatalf("TotalCapitalHundredths = %d, want 30000000", report.TotalCapitalHundredths)
	}
	if report.FilterSummary != "Kategori: Kabel, Status: Menipis" {
		t.Fatalf("FilterSummary = %q", report.FilterSummary)
	}
	if report.PrintedAtText != "28 Nov 2026, 14:30 WIB" {
		t.Fatalf("PrintedAtText = %q", report.PrintedAtText)
	}
}

func TestBuildRestockReportAndChannelResolution(t *testing.T) {
	now := time.Date(2026, 11, 28, 3, 0, 0, 0, time.UTC)

	singleChannelItems := []RestockReportRow{
		{
			IDBarang: 1, NamaBarang: "Lampu LED 12W", Merek: "Philips", Satuan: "pcs",
			StokSaatDicek: 0, StokMinimum: 10, JumlahDisarankan: 20,
			HargaBeliAcuanHundredths: 2400000, SubtotalEstimasiHundredths: 48000000,
			NamaPemasok: "Sales Distributor Lampu & Panel", JenisJalur: "Sales Pemasok",
		},
		{
			IDBarang: 2, NamaBarang: "MCB 6A", Merek: "Schneider", Satuan: "pcs",
			StokSaatDicek: 2, StokMinimum: 5, JumlahDisarankan: 8,
			HargaBeliAcuanHundredths: 4500000, SubtotalEstimasiHundredths: 36000000,
			NamaPemasok: "Sales Distributor Lampu & Panel", JenisJalur: "Sales Pemasok",
		},
	}

	if got := ResolveRestockChannel(singleChannelItems); got != "Sales Pemasok" {
		t.Fatalf("ResolveRestockChannel(single) = %q, want Sales Pemasok", got)
	}

	mixedItems := append([]RestockReportRow(nil), singleChannelItems...)
	mixedItems[1].JenisJalur = "Grosir/Distributor"
	mixedItems[1].NamaPemasok = "Pusat Grosir Kabel & Pipa"
	if got := ResolveRestockChannel(mixedItems); got != "Campuran" {
		t.Fatalf("ResolveRestockChannel(mixed) = %q, want Campuran", got)
	}

	report := BuildRestockReport(false, 7, "RST-20261128-01", now, "Campuran", "Dipesan", "Prioritas minggu ini", mixedItems, now)
	if report.TotalItems != 2 || report.TotalQty != 28 {
		t.Fatalf("totals = (%d items, %d qty), want (2, 28)", report.TotalItems, report.TotalQty)
	}
	if report.EstimasiTotalHundredths != 84000000 {
		t.Fatalf("EstimasiTotalHundredths = %d, want 84000000", report.EstimasiTotalHundredths)
	}
	if len(report.ChannelNotes) != 2 {
		t.Fatalf("ChannelNotes = %v, want 2 grouped notes", report.ChannelNotes)
	}
}

func TestBuildCategoryRecapReport(t *testing.T) {
	now := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	rows := []CategoryRecapRow{
		{IDKategori: 1, NamaKategori: "Lampu", JumlahItem: 8, ItemAman: 6, ItemKritis: 2, EstimasiNilaiModalHundredths: 150000000},
		{IDKategori: 2, NamaKategori: "Kabel", JumlahItem: 5, ItemAman: 3, ItemKritis: 2, EstimasiNilaiModalHundredths: 225000000},
	}

	recap := BuildCategoryRecapReport(rows, now)
	if recap.TotalItems != 13 || recap.TotalAman != 9 || recap.TotalKritis != 4 {
		t.Fatalf("totals = (%d, %d, %d), want (13, 9, 4)", recap.TotalItems, recap.TotalAman, recap.TotalKritis)
	}
	if recap.GrandTotalCapitalHundredths != 375000000 {
		t.Fatalf("GrandTotalCapitalHundredths = %d, want 375000000", recap.GrandTotalCapitalHundredths)
	}
}
