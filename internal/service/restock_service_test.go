package service_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/db"
	"sim-tcb/internal/db/sqlc"
	"sim-tcb/internal/domain"
	"sim-tcb/internal/service"
)

func TestParseRestockPrice(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    int64
		wantErr bool
	}{
		{"plain integer", "24000", 2400000, false},
		{"indonesian grouped thousands", "24.000", 2400000, false},
		{"indonesian grouped with comma cents", "1.250.500,75", 125050075, false},
		{"dot decimal", "24000.50", 2400050, false},
		{"zero", "0", 0, false},
		{"negative rejected", "-1000", 0, true},
		{"letters rejected", "abc", 0, true},
		{"empty rejected", "   ", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := service.ParseRestockPriceHundredths(tt.raw, "Harga beli")
			if tt.wantErr {
				var ve *service.ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("expected *ValidationError, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("ParseRestockPriceHundredths(%q) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}
}

func TestRestockServicePostgres(t *testing.T) {
	pool := restockTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := db.EnsureOwnerAccount(ctx, pool, "restock-test-password"); err != nil {
		t.Fatal(err)
	}
	owner, err := sqlc.New(pool).GetOwnerAccount(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var catID int32
	if err := pool.QueryRow(ctx, `INSERT INTO kategori (nama_kategori) VALUES ('Lampu & Kabel') RETURNING id_kategori`).Scan(&catID); err != nil {
		t.Fatal(err)
	}

	var supSalesID, supMarketID, supInactiveID int32
	if err := pool.QueryRow(ctx, `
		INSERT INTO pemasok (nama_pemasok, jenis_jalur) VALUES ('Distributor Listrik Utama', 'Sales Pemasok') RETURNING id_pemasok`).Scan(&supSalesID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO pemasok (nama_pemasok, jenis_jalur) VALUES ('Official Store Lampu', 'Marketplace') RETURNING id_pemasok`).Scan(&supMarketID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO pemasok (nama_pemasok, jenis_jalur, is_active) VALUES ('Pemasok Nonaktif', 'Grosir/Distributor', FALSE) RETURNING id_pemasok`).Scan(&supInactiveID); err != nil {
		t.Fatal(err)
	}

	// Insert items:
	// 1. Out of stock (0/5, target 12 -> suggested 12), price 20000
	// 2. Low stock low ratio (2/10 = 0.2, target 15 -> suggested 13), price 15000.50
	// 3. Low stock higher ratio (4/5 = 0.8, target 5 -> suggested 1), price 10000
	// 4. Safe stock (12/5) -> excluded from recommendations
	// 5. Inactive out of stock (0/5) -> excluded from recommendations
	var outItemID, lowRatioItemID, lowHighRatioItemID, safeItemID, inactiveItemID int32
	if err := pool.QueryRow(ctx, `
		INSERT INTO barang (id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target)
		VALUES ($1, $2, 'Lampu LED 12W', 'Philips', '12W 220V', 'pcs', 20000.00, 28000.00, 0, 5, 12)
		RETURNING id_barang`, catID, supSalesID).Scan(&outItemID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO barang (id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target)
		VALUES ($1, $2, 'Kabel NYM 2x1.5', 'Eterna', '2x1.5 mm', 'roll', 15000.50, 21000.00, 2, 10, 15)
		RETURNING id_barang`, catID, supMarketID).Scan(&lowRatioItemID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO barang (id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target)
		VALUES ($1, NULL, 'Isolasi Listrik', 'Nitto', '19mm Hitam', 'pcs', 10000.00, 14000.00, 4, 5, 5)
		RETURNING id_barang`, catID).Scan(&lowHighRatioItemID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO barang (id_kategori, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target)
		VALUES ($1, 'Saklar Engkel', 'Broco', '10A', 'pcs', 8000.00, 12000.00, 12, 5, 20)
		RETURNING id_barang`, catID).Scan(&safeItemID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO barang (id_kategori, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target, is_active)
		VALUES ($1, 'Lampu Lama', 'Lama', '5W', 'pcs', 5000.00, 8000.00, 0, 5, 10, FALSE)
		RETURNING id_barang`, catID).Scan(&inactiveItemID); err != nil {
		t.Fatal(err)
	}

	restock := service.NewRestockService(pool)

	// 1. Recommendations sorting, math, and channel filter.
	recs, err := restock.ListRecommendations(ctx, "")
	if err != nil {
		t.Fatalf("list recommendations: %v", err)
	}
	if len(recs) != 3 {
		t.Fatalf("expected 3 critical recommendations, got %d (%+v)", len(recs), recs)
	}
	if recs[0].ItemID != outItemID || recs[0].Status != "Habis" || recs[0].SuggestedQty != 12 || recs[0].EstimatedSubtotalHundredths != 24000000 {
		t.Fatalf("unexpected first recommendation: %+v", recs[0])
	}
	if recs[1].ItemID != lowRatioItemID || recs[1].Status != "Menipis" || recs[1].SuggestedQty != 13 || recs[1].EstimatedSubtotalHundredths != 19500650 {
		t.Fatalf("unexpected second recommendation: %+v", recs[1])
	}
	if recs[2].ItemID != lowHighRatioItemID || recs[2].SuggestedQty != 1 || recs[2].EstimatedSubtotalHundredths != 1000000 {
		t.Fatalf("unexpected third recommendation: %+v", recs[2])
	}

	marketRecs, err := restock.ListRecommendations(ctx, "Marketplace")
	if err != nil || len(marketRecs) != 1 || marketRecs[0].ItemID != lowRatioItemID {
		t.Fatalf("filtered marketplace recs = %+v, err = %v", marketRecs, err)
	}

	// 2. Reject invalid CreatePlan inputs (empty, inactive item, inactive supplier, duplicate item).
	for _, bad := range []service.CreateRestockPlanInput{
		{OwnerID: owner.IDPengguna},
		{OwnerID: owner.IDPengguna, Items: []service.CreateRestockItemInput{{ItemID: inactiveItemID, Quantity: 5}}},
		{OwnerID: owner.IDPengguna, Items: []service.CreateRestockItemInput{{ItemID: outItemID, Quantity: 5, SupplierID: supInactiveID}}},
		{OwnerID: owner.IDPengguna, Items: []service.CreateRestockItemInput{{ItemID: outItemID, Quantity: 2}, {ItemID: outItemID, Quantity: 3}}},
		{OwnerID: owner.IDPengguna, Items: []service.CreateRestockItemInput{{ItemID: outItemID, Quantity: 0}}},
	} {
		if _, err := restock.CreatePlan(ctx, bad); err == nil {
			t.Fatalf("expected CreatePlan(%+v) to fail", bad)
		} else {
			var ve *service.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected *ValidationError, got %v", err)
			}
		}
	}

	// 3. Create Draft plan across mixed channels -> resolves to Campuran and creates snapshot.
	draftPlan, err := restock.CreatePlan(ctx, service.CreateRestockPlanInput{
		OwnerID:       owner.IDPengguna,
		InitialStatus: "Draf",
		Note:          "Prioritas akhir pekan",
		Items: []service.CreateRestockItemInput{
			{ItemID: outItemID, Quantity: 10, SupplierID: supSalesID},
			{ItemID: lowRatioItemID, Quantity: 4, SupplierID: supMarketID},
		},
	})
	if err != nil {
		t.Fatalf("create draft plan: %v", err)
	}
	wantPrefix := "RST-" + domain.ToWIB(time.Now()).Format("20060102") + "-01"
	if draftPlan.Summary.DocumentNumber != wantPrefix ||
		draftPlan.Summary.Status != "Draf" ||
		draftPlan.Summary.Channel != "Campuran" ||
		draftPlan.Summary.EstimatedTotalHundredths != 26000200 {
		t.Fatalf("unexpected draft plan: %+v", draftPlan.Summary)
	}

	// Mutate underlying item price after draft creation and confirm snapshot remains intact.
	if _, err := pool.Exec(ctx, `UPDATE barang SET harga_beli = 99999.00 WHERE id_barang = $1`, outItemID); err != nil {
		t.Fatal(err)
	}
	fetchedDraft, err := restock.GetPlan(ctx, draftPlan.Summary.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fetchedDraft.Lines[0].UnitPriceHundredths != 2000000 || fetchedDraft.Lines[0].SubtotalHundredths != 20000000 {
		t.Fatalf("snapshot did not preserve original harga_beli_acuan: %+v", fetchedDraft.Lines[0])
	}
	// Restore original item price before second plan.
	if _, err := pool.Exec(ctx, `UPDATE barang SET harga_beli = 20000.00 WHERE id_barang = $1`, outItemID); err != nil {
		t.Fatal(err)
	}

	// Receiving a Draf must fail.
	if _, err := restock.ReceivePlan(ctx, draftPlan.Summary.ID, service.ReceiveRestockPlanInput{
		OwnerID: owner.IDPengguna,
		Items:   []service.ReceiveRestockItemInput{{ItemID: outItemID, ReceivedQty: 10}},
	}); !errors.Is(err, service.ErrRestockPlanNotOrdered) {
		t.Fatalf("receiving draft plan = %v, want ErrRestockPlanNotOrdered", err)
	}

	// 4. Create second plan (-02) while draftPlan (-01) still exists, then delete draftPlan (-01),
	// and verify a third plan gets -03 instead of colliding with -02.
	orderedPlan, err := restock.CreatePlan(ctx, service.CreateRestockPlanInput{
		OwnerID:       owner.IDPengguna,
		InitialStatus: "Draf",
		Items: []service.CreateRestockItemInput{
			{ItemID: outItemID, Quantity: 10, SupplierID: supSalesID},
			{ItemID: lowRatioItemID, Quantity: 5, SupplierID: supSalesID},
		},
	})
	if err != nil {
		t.Fatalf("create second plan: %v", err)
	}
	wantSecondDoc := "RST-" + domain.ToWIB(time.Now()).Format("20060102") + "-02"
	if orderedPlan.Summary.Channel != "Sales Pemasok" || orderedPlan.Summary.DocumentNumber != wantSecondDoc {
		t.Fatalf("unexpected second plan: %+v (want doc %q)", orderedPlan.Summary, wantSecondDoc)
	}

	// Delete first Draft (-01) while (-02) remains; next plan must become (-03).
	if err := restock.DeleteDraft(ctx, draftPlan.Summary.ID); err != nil {
		t.Fatalf("delete draft: %v", err)
	}
	if _, err := restock.GetPlan(ctx, draftPlan.Summary.ID); !errors.Is(err, service.ErrRestockPlanNotFound) {
		t.Fatalf("get deleted draft = %v, want ErrRestockPlanNotFound", err)
	}
	thirdPlan, err := restock.CreatePlan(ctx, service.CreateRestockPlanInput{
		OwnerID:       owner.IDPengguna,
		InitialStatus: "Draf",
		Items:         []service.CreateRestockItemInput{{ItemID: lowHighRatioItemID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("create third plan after draft deletion: %v", err)
	}
	wantThirdDoc := "RST-" + domain.ToWIB(time.Now()).Format("20060102") + "-03"
	if thirdPlan.Summary.DocumentNumber != wantThirdDoc {
		t.Fatalf("expected %q after deleting -01 with -02 present, got %q", wantThirdDoc, thirdPlan.Summary.DocumentNumber)
	}
	if err := restock.DeleteDraft(ctx, thirdPlan.Summary.ID); err != nil {
		t.Fatalf("cleanup third draft: %v", err)
	}

	if _, err := restock.TransitionToOrdered(ctx, orderedPlan.Summary.ID); err != nil {
		t.Fatalf("transition to ordered: %v", err)
	}
	// Deleting an ordered plan must be rejected.
	if err := restock.DeleteDraft(ctx, orderedPlan.Summary.ID); !errors.Is(err, service.ErrRestockPlanNotDraft) {
		t.Fatalf("delete ordered plan = %v, want ErrRestockPlanNotDraft", err)
	}

	// 5. Concurrent ReceivePlan calls: exactly one must succeed, the second must fail with ErrRestockPlanAlreadyCompleted.
	var wg sync.WaitGroup
	receiveErrs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := restock.ReceivePlan(ctx, orderedPlan.Summary.ID, service.ReceiveRestockPlanInput{
				OwnerID: owner.IDPengguna,
				Note:    "Surat jalan masuk",
				Items: []service.ReceiveRestockItemInput{
					{ItemID: outItemID, ReceivedQty: 10, UpdatedBuyPrice: "22.500"},
					{ItemID: lowRatioItemID, ReceivedQty: 5, UpdatedBuyPrice: ""},
				},
			})
			receiveErrs[idx] = err
		}(i)
	}
	wg.Wait()

	successes, alreadyCompleted := 0, 0
	for _, rErr := range receiveErrs {
		switch {
		case rErr == nil:
			successes++
		case errors.Is(rErr, service.ErrRestockPlanAlreadyCompleted):
			alreadyCompleted++
		default:
			t.Fatalf("unexpected concurrent receive error: %v", rErr)
		}
	}
	if successes != 1 || alreadyCompleted != 1 {
		t.Fatalf("expected 1 success and 1 ErrRestockPlanAlreadyCompleted, got successes=%d already=%d errs=%v", successes, alreadyCompleted, receiveErrs)
	}

	// Verify stock incremented once, buy price updated only where supplied, and Penerimaan Restock logged.
	var outStock, lowStock int32
	var outPrice, lowPrice string
	if err := pool.QueryRow(ctx, `SELECT stok_terkini, harga_beli::TEXT FROM barang WHERE id_barang = $1`, outItemID).Scan(&outStock, &outPrice); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT stok_terkini, harga_beli::TEXT FROM barang WHERE id_barang = $1`, lowRatioItemID).Scan(&lowStock, &lowPrice); err != nil {
		t.Fatal(err)
	}
	if outStock != 10 || outPrice != "22500.00" {
		t.Fatalf("expected outItem stock=10 price=22500.00, got stock=%d price=%s", outStock, outPrice)
	}
	if lowStock != 7 || lowPrice != "15000.50" {
		t.Fatalf("expected lowRatioItem stock=7 price=15000.50, got stock=%d price=%s", lowStock, lowPrice)
	}

	var histBefore, histAfter int32
	var histKind, histPrice, histNote string
	if err := pool.QueryRow(ctx, `
		SELECT stok_sebelum, stok_sesudah, jenis_pembaruan::TEXT, harga_beli_terbaru::TEXT, COALESCE(catatan, '')
		FROM riwayat_pembaruan_stok
		WHERE id_barang = $1
		ORDER BY id_riwayat DESC
		LIMIT 1`, outItemID).Scan(&histBefore, &histAfter, &histKind, &histPrice, &histNote); err != nil {
		t.Fatal(err)
	}
	if histBefore != 0 || histAfter != 10 || histKind != "Penerimaan Restock" || histPrice != "22500.00" || histNote == "" {
		t.Fatalf("unexpected audit entry: before=%d after=%d kind=%q price=%q note=%q", histBefore, histAfter, histKind, histPrice, histNote)
	}

	// 6. Concurrent CreatePlan calls generate distinct document numbers without collision.
	concErrs := make(chan error, 3)
	for range 3 {
		go func() {
			_, err := restock.CreatePlan(ctx, service.CreateRestockPlanInput{
				OwnerID:       owner.IDPengguna,
				InitialStatus: "Dipesan",
				Items:         []service.CreateRestockItemInput{{ItemID: lowHighRatioItemID, Quantity: 2}},
			})
			concErrs <- err
		}()
	}
	for range 3 {
		if err := <-concErrs; err != nil {
			t.Fatalf("concurrent CreatePlan failed: %v", err)
		}
	}

	selesaiPlans, err := restock.ListPlans(ctx, "Selesai")
	if err != nil || len(selesaiPlans) != 1 || selesaiPlans[0].ID != orderedPlan.Summary.ID {
		t.Fatalf("list Selesai plans = %+v, err = %v", selesaiPlans, err)
	}

	// Soft-deleting item and supplier must keep saved plan detail intact.
	if _, err := pool.Exec(ctx, `UPDATE barang SET is_active = FALSE WHERE id_barang = $1`, outItemID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE pemasok SET is_active = FALSE WHERE id_pemasok = $1`, supSalesID); err != nil {
		t.Fatal(err)
	}
	archivedDetail, err := restock.GetPlan(ctx, orderedPlan.Summary.ID)
	if err != nil || len(archivedDetail.Lines) != 2 || archivedDetail.Lines[0].SupplierName != "Distributor Listrik Utama" {
		t.Fatalf("archived plan detail = %+v, err = %v", archivedDetail, err)
	}
}

func restockTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is required for PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	database := fmt.Sprintf("restock_test_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{database}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+identifier); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if _, err := admin.Exec(cleanupCtx, "DROP DATABASE "+identifier); err != nil {
			t.Error(err)
		}
	})

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = database
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if err := db.RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}
