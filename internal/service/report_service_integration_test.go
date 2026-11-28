package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"sim-tcb/internal/db"
	"sim-tcb/internal/db/sqlc"
	"sim-tcb/internal/service"
)

func TestReportServicePostgres(t *testing.T) {
	pool := itemTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := db.EnsureOwnerAccount(ctx, pool, "report-test-password"); err != nil {
		t.Fatal(err)
	}
	owner, err := sqlc.New(pool).GetOwnerAccount(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var catLampID, catCableID, catEmptyID, supplierSalesID int32
	if err := pool.QueryRow(ctx, `INSERT INTO kategori (nama_kategori) VALUES ('Lampu LED') RETURNING id_kategori`).Scan(&catLampID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO kategori (nama_kategori) VALUES ('Kabel Listrik') RETURNING id_kategori`).Scan(&catCableID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO kategori (nama_kategori) VALUES ('Perkakas') RETURNING id_kategori`).Scan(&catEmptyID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pemasok (nama_pemasok, jenis_jalur) VALUES ('Distributor Listrik Utama', 'Sales Pemasok') RETURNING id_pemasok`).Scan(&supplierSalesID); err != nil {
		t.Fatal(err)
	}

	var itemSafeID, itemOutID, itemLowID int32
	if err := pool.QueryRow(ctx, `
		INSERT INTO barang (id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target)
		VALUES ($1, $2, 'Lampu LED 12W', 'Philips', '220V Putih', 'pcs', 20000, 28000, 10, 5, 20)
		RETURNING id_barang`, catLampID, supplierSalesID).Scan(&itemSafeID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO barang (id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target)
		VALUES ($1, $2, 'Lampu LED 9W', 'Philips', '220V Kuning', 'pcs', 15000, 22000, 0, 4, 15)
		RETURNING id_barang`, catLampID, supplierSalesID).Scan(&itemOutID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO barang (id_kategori, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target)
		VALUES ($1, 'Kabel NYM 2x1.5', 'Eterna', '50m Tembaga', 'roll', 300000, 350000, 2, 2, 5)
		RETURNING id_barang`, catCableID).Scan(&itemLowID); err != nil {
		t.Fatal(err)
	}
	// Inactive item must never appear in active stock or category valuation totals
	if _, err := pool.Exec(ctx, `
		INSERT INTO barang (id_kategori, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target, is_active)
		VALUES ($1, 'Barang Nonaktif', 'Generic', 'N/A', 'pcs', 999999, 999999, 50, 5, 10, FALSE)`, catLampID); err != nil {
		t.Fatal(err)
	}

	var planID int32
	if err := pool.QueryRow(ctx, `
		INSERT INTO rencana_restock (nomor_dokumen, id_pengguna, jalur_belanja, status_rencana, estimasi_total_biaya, catatan)
		VALUES ('RST-20261128-01', $1, 'Sales Pemasok', 'Dipesan', 225000, 'Belanja lampu')
		RETURNING id_rencana`, owner.IDPengguna).Scan(&planID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO detail_rencana_restock (id_rencana, id_barang, id_pemasok, stok_saat_dicek, jumlah_disarankan, harga_beli_acuan, subtotal_estimasi)
		VALUES ($1, $2, $3, 0, 15, 15000, 225000)`, planID, itemOutID, supplierSalesID); err != nil {
		t.Fatal(err)
	}

	reports := service.NewReportService(pool)

	// 1. Report 1: Stock report unfiltered & filtered
	allStock, err := reports.GetStockReport(ctx, service.ReportFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if allStock.TotalItems != 3 || allStock.TotalAman != 1 || allStock.TotalMenipis != 1 || allStock.TotalHabis != 1 {
		t.Fatalf("allStock counts = (%d total, %d aman, %d menipis, %d habis)", allStock.TotalItems, allStock.TotalAman, allStock.TotalMenipis, allStock.TotalHabis)
	}
	// Capital: (10 * 20000) + (0 * 15000) + (2 * 300000) = 800,000 -> 80,000,000 hundredths
	if allStock.TotalCapitalHundredths != 80000000 {
		t.Fatalf("allStock.TotalCapitalHundredths = %d, want 80000000", allStock.TotalCapitalHundredths)
	}

	lampOut, err := reports.GetStockReport(ctx, service.ReportFilter{CategoryID: catLampID, Status: "Habis"})
	if err != nil {
		t.Fatal(err)
	}
	if lampOut.TotalItems != 1 || lampOut.Items[0].IDBarang != itemOutID {
		t.Fatalf("filtered lampOut = %+v, want only itemOutID", lampOut)
	}

	// 2. Report 2: Saved restock plans + detail + live DSS snapshot
	plans, err := reports.ListRestockPlans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 || plans[0].NomorDokumen != "RST-20261128-01" || plans[0].JumlahItem != 1 {
		t.Fatalf("plans = %+v", plans)
	}

	planReport, err := reports.GetRestockPlanReport(ctx, planID)
	if err != nil {
		t.Fatal(err)
	}
	if planReport.NomorDokumen != "RST-20261128-01" || planReport.EstimasiTotalHundredths != 22500000 || len(planReport.Items) != 1 {
		t.Fatalf("planReport = %+v", planReport)
	}
	if _, err := reports.GetRestockPlanReport(ctx, 99999); !errors.Is(err, service.ErrReportRestockPlanNotFound) {
		t.Fatalf("missing plan error = %v, want ErrReportRestockPlanNotFound", err)
	}

	liveReport, err := reports.GetLiveRestockReport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(liveReport.Items) != 2 {
		t.Fatalf("liveReport items = %d, want 2 critical items", len(liveReport.Items))
	}
	// Habis (itemOutID) must sort before Menipis (itemLowID)
	if liveReport.Items[0].IDBarang != itemOutID || liveReport.Items[0].JumlahDisarankan != 15 {
		t.Fatalf("liveReport first item = %+v, want itemOutID qty 15", liveReport.Items[0])
	}
	if liveReport.Items[1].IDBarang != itemLowID || liveReport.Items[1].JumlahDisarankan != 3 {
		t.Fatalf("liveReport second item = %+v, want itemLowID qty 3", liveReport.Items[1])
	}
	// Subtotal: 15*15000 (225,000) + 3*300000 (900,000) = 1,125,000 -> 112,500,000 hundredths
	if liveReport.EstimasiTotalHundredths != 112500000 {
		t.Fatalf("liveReport.EstimasiTotalHundredths = %d, want 112500000", liveReport.EstimasiTotalHundredths)
	}

	// 3. Report 3: Category valuation recap (includes empty category honestly)
	recap, err := reports.GetCategoryRecapReport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(recap.Rows) != 3 {
		t.Fatalf("recap rows = %d, want 3 active categories", len(recap.Rows))
	}
	if recap.TotalItems != 3 || recap.TotalAman != 1 || recap.TotalKritis != 2 || recap.GrandTotalCapitalHundredths != 80000000 {
		t.Fatalf("recap totals = %+v", recap)
	}
	_ = itemSafeID
}
