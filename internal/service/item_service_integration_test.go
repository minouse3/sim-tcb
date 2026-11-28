package service_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/db"
	"sim-tcb/internal/db/sqlc"
	"sim-tcb/internal/service"
)

func TestItemServicePostgres(t *testing.T) {
	pool := itemTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := db.EnsureOwnerAccount(ctx, pool, "inventory-test-password"); err != nil {
		t.Fatal(err)
	}
	owner, err := sqlc.New(pool).GetOwnerAccount(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var categoryID, supplierID int32
	if err := pool.QueryRow(ctx, `INSERT INTO kategori (nama_kategori) VALUES ('Lampu & Cahaya') RETURNING id_kategori`).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO pemasok (nama_pemasok, jenis_jalur)
		VALUES ('Pemasok Uji', 'Sales Pemasok') RETURNING id_pemasok`).Scan(&supplierID); err != nil {
		t.Fatal(err)
	}

	items := service.NewItemService(pool)
	input := service.ItemInput{
		Name: "Lampu LED 10% Putih", Brand: "Philips", Specification: "12W 220V", Unit: "pcs",
		BuyPrice: "24000.55", SellPrice: "24000.54", CategoryID: categoryID, SupplierID: supplierID,
		Stock: 2, MinimumStock: 2, TargetStock: 8,
	}
	if err := items.Create(ctx, input); err != nil {
		t.Fatal(err)
	}
	for index := range 25 {
		filler := input
		filler.Name = fmt.Sprintf("Saklar %02d", index)
		filler.Brand, filler.Specification = "Broco", "10A 250V"
		filler.Stock, filler.MinimumStock = 0, 0
		if err := items.Create(ctx, filler); err != nil {
			t.Fatal(err)
		}
	}

	list, err := items.List(ctx, service.ItemFilter{
		Query: "  PHILIPS  12w\tcahaya  10% ", CategoryID: categoryID, Status: "Menipis",
	})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("multi-attribute search = %+v, want one matching item", list)
	}
	itemID := list.Items[0].ID
	if !list.Items[0].NegativeMargin || list.Items[0].BuyPrice != "24000.55" {
		t.Fatalf("price and margin = %+v", list.Items[0])
	}
	list, err = items.List(ctx, service.ItemFilter{Query: "10_"})
	if err != nil || list.Total != 0 {
		t.Fatalf("literal underscore search: total %d, error %v", list.Total, err)
	}
	list, err = items.List(ctx, service.ItemFilter{Status: "Habis", Page: 2})
	if err != nil || list.Total != 25 || list.Page != 1 || len(list.Items) != 25 {
		t.Fatalf("out-of-range page: total %d, page %d, %d rows, error %v", list.Total, list.Page, len(list.Items), err)
	}
	list, err = items.List(ctx, service.ItemFilter{Sort: "nama_asc", Page: 2})
	if err != nil || list.Total != 26 || list.Page != 2 || len(list.Items) != 1 || list.Items[0].Name != "Saklar 24" {
		t.Fatalf("last page: %+v, error %v", list, err)
	}

	if err := items.QuickUpdate(ctx, itemID, owner.IDPengguna, service.QuickUpdateInput{
		Stock: 5, Kind: "Pengecekan Fisik", BuyPrice: "25000,75", Note: "Hitung ulang",
	}); err != nil {
		t.Fatal(err)
	}

	if err := items.QuickUpdate(ctx, itemID, 2147483647, service.QuickUpdateInput{
		Stock: 7, Kind: "Koreksi Manual", BuyPrice: "26000",
	}); err == nil {
		t.Fatal("expected a foreign-key failure while inserting history")
	}
	actual, err := items.Get(ctx, itemID)
	if err != nil || actual.Stock != 5 || actual.BuyPrice != "25000.75" || actual.Status != "Aman" {
		t.Fatalf("item after rollback: %+v, error %v", actual, err)
	}

	if _, err := pool.Exec(ctx, "UPDATE pemasok SET is_active = FALSE WHERE id_pemasok = $1", supplierID); err != nil {
		t.Fatal(err)
	}
	input.Stock, input.BuyPrice = 6, "25500.20"
	if err := items.Update(ctx, itemID, owner.IDPengguna, input); err != nil {
		t.Fatalf("editing an item with a previously assigned inactive supplier: %v", err)
	}
	if err := items.Create(ctx, input); err == nil {
		t.Fatal("expected a new assignment to an inactive supplier to be rejected")
	}
	actual, err = items.Get(ctx, itemID)
	if err != nil || actual.SupplierID != supplierID || actual.SupplierName != "Pemasok Uji" {
		t.Fatalf("existing supplier after edit: %+v, error %v", actual, err)
	}

	results := make(chan error, 2)
	for _, stock := range []int32{9, 11} {
		go func() {
			results <- items.QuickUpdate(ctx, itemID, owner.IDPengguna, service.QuickUpdateInput{Stock: stock, Kind: "Pengecekan Fisik"})
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if err := items.Deactivate(ctx, itemID); err != nil {
		t.Fatal(err)
	}
	list, err = items.List(ctx, service.ItemFilter{Query: "Philips"})
	if err != nil || list.Total != 0 {
		t.Fatalf("inactive item in search: total %d, error %v", list.Total, err)
	}
	if err := items.QuickUpdate(ctx, itemID, owner.IDPengguna, service.QuickUpdateInput{
		Stock: 10, Kind: "Koreksi Manual",
	}); !errors.Is(err, service.ErrItemNotFound) {
		t.Fatalf("updating inactive item: got %v, want ErrItemNotFound", err)
	}

	history, err := items.History(ctx, itemID)
	if err != nil || len(history) != 4 {
		t.Fatalf("history after deactivation: %+v, error %v", history, err)
	}
	if history[0].PreviousStock != history[1].NewStock || history[1].PreviousStock != 6 ||
		history[0].BuyPrice != "25500.20" || history[1].BuyPrice != "25500.20" ||
		history[2].PreviousStock != 5 || history[2].NewStock != 6 || history[2].Kind != "Koreksi Manual" ||
		history[3].PreviousStock != 2 || history[3].NewStock != 5 || history[3].BuyPrice != "25000.75" ||
		history[3].Note != "Hitung ulang" {
		t.Fatalf("unexpected audit sequence: %+v", history)
	}
}

func BenchmarkItemSearchPostgres(b *testing.B) {
	pool := itemTestPool(b)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	if _, err := pool.Exec(ctx, `WITH category AS (
		INSERT INTO kategori (nama_kategori) VALUES ('Lampu Uji Kinerja') RETURNING id_kategori
	)
	INSERT INTO barang (id_kategori, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual)
	SELECT category.id_kategori, 'Lampu LED ' || idx,
		CASE WHEN idx % 997 = 0 THEN 'Philips' ELSE 'Merek Uji' END,
		'12W 220V', 'pcs', 10000, 12000
	FROM category, generate_series(1, 10000) AS fixture(idx)`); err != nil {
		b.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "ANALYZE barang"); err != nil {
		b.Fatal(err)
	}

	items := service.NewItemService(pool)
	for b.Loop() {
		list, err := items.List(ctx, service.ItemFilter{Query: "philips 12w kinerja"})
		if err != nil || list.Total != 10 || len(list.Items) != 10 {
			b.Fatalf("search on 10000 items: total %d, %d rows, error %v", list.Total, len(list.Items), err)
		}
	}
}

func itemTestPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is required for PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	database := fmt.Sprintf("item_test_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{database}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+identifier); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+identifier); err != nil {
			t.Error(err)
		}
	})

	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Database = database
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.RunMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}
