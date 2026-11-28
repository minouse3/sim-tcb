package service_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/db"
	"sim-tcb/internal/service"
)

func TestValidateCategoryInput(t *testing.T) {
	tests := []struct {
		name     string
		input    service.CategoryInput
		wantName string
		wantDesc string
		wantErr  bool
	}{
		{
			name:     "valid trimmed input",
			input:    service.CategoryInput{Name: "  Lampu LED  ", Description: "  Bohlam dan TL  "},
			wantName: "Lampu LED",
			wantDesc: "Bohlam dan TL",
		},
		{
			name:     "empty description allowed",
			input:    service.CategoryInput{Name: "Kabel Listrik", Description: "   "},
			wantName: "Kabel Listrik",
			wantDesc: "",
		},
		{
			name:    "empty name rejected",
			input:   service.CategoryInput{Name: "   "},
			wantErr: true,
		},
		{
			name:    "name over 60 runes rejected",
			input:   service.CategoryInput{Name: strings.Repeat("a", 61)},
			wantErr: true,
		},
		{
			name:    "name with nul byte rejected",
			input:   service.CategoryInput{Name: "Lampu\x00LED"},
			wantErr: true,
		},
		{
			name:    "description over 500 runes rejected",
			input:   service.CategoryInput{Name: "Lampu", Description: strings.Repeat("b", 501)},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, desc, err := service.ValidateCategoryInput(tt.input)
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
			if name != tt.wantName || desc != tt.wantDesc {
				t.Fatalf("got (%q, %q), want (%q, %q)", name, desc, tt.wantName, tt.wantDesc)
			}
		})
	}
}

func TestValidateSupplierInput(t *testing.T) {
	tests := []struct {
		name    string
		input   service.SupplierInput
		wantErr bool
	}{
		{
			name: "valid sales pemasok",
			input: service.SupplierInput{
				Name:          "  Distributor Listrik Utama  ",
				Channel:       "Sales Pemasok",
				Contact:       "  Meja Sales Utama  ",
				AddressOrLink: "  Kawasan Niaga Blok A  ",
			},
		},
		{
			name: "valid marketplace without optional fields",
			input: service.SupplierInput{
				Name:    "Official Store Lampu",
				Channel: "Marketplace",
			},
		},
		{
			name: "empty name rejected",
			input: service.SupplierInput{
				Name:    "   ",
				Channel: "Grosir/Distributor",
			},
			wantErr: true,
		},
		{
			name: "name over 100 runes rejected",
			input: service.SupplierInput{
				Name:    strings.Repeat("x", 101),
				Channel: "Sales Pemasok",
			},
			wantErr: true,
		},
		{
			name: "invalid channel rejected",
			input: service.SupplierInput{
				Name:    "Toko Grosir Jaya",
				Channel: "Campuran",
			},
			wantErr: true,
		},
		{
			name: "empty channel rejected",
			input: service.SupplierInput{
				Name:    "Toko Grosir Jaya",
				Channel: "",
			},
			wantErr: true,
		},
		{
			name: "contact over 50 runes rejected",
			input: service.SupplierInput{
				Name:    "Toko Grosir Jaya",
				Channel: "Grosir/Distributor",
				Contact: strings.Repeat("1", 51),
			},
			wantErr: true,
		},
		{
			name: "address over 500 runes rejected",
			input: service.SupplierInput{
				Name:          "Toko Grosir Jaya",
				Channel:       "Marketplace",
				AddressOrLink: strings.Repeat("z", 501),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.ValidateSupplierInput(tt.input)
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
		})
	}
}

func TestMasterServicePostgres(t *testing.T) {
	pool := masterTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	master := service.NewMasterService(pool)

	cat, err := master.CreateCategory(ctx, service.CategoryInput{
		Name:        "Lampu LED",
		Description: "Bohlam rumah tangga",
	})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	if cat.ID <= 0 || cat.Name != "Lampu LED" || !cat.Active {
		t.Fatalf("unexpected category: %+v", cat)
	}

	// Duplicate name (case-insensitive) must be rejected with ValidationError.
	if _, err := master.CreateCategory(ctx, service.CategoryInput{Name: "lampu led"}); err == nil {
		t.Fatal("expected duplicate category name to fail")
	} else {
		var ve *service.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("expected *ValidationError for duplicate category, got %v", err)
		}
	}

	updatedCat, err := master.UpdateCategory(ctx, cat.ID, service.CategoryInput{
		Name:        "Lampu LED & Bohlam",
		Description: "Semua jenis lampu",
	})
	if err != nil {
		t.Fatalf("update category: %v", err)
	}
	if updatedCat.Name != "Lampu LED & Bohlam" || updatedCat.Description != "Semua jenis lampu" {
		t.Fatalf("unexpected updated category: %+v", updatedCat)
	}

	// Attach an active item and verify soft-delete guard rejects deactivation.
	var itemID int32
	if err := pool.QueryRow(ctx, `
		INSERT INTO barang (id_kategori, nama_barang, merek, spesifikasi_teknis, satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target)
		VALUES ($1, 'Lampu Bohlam', 'Philips', '12W 220V', 'pcs', 20000, 25000, 5, 3, 10)
		RETURNING id_barang`, cat.ID).Scan(&itemID); err != nil {
		t.Fatalf("insert test item: %v", err)
	}

	cats, err := master.ListCategories(ctx)
	if err != nil || len(cats) != 1 || cats[0].ActiveItemCount != 1 {
		t.Fatalf("list categories = %+v, err = %v", cats, err)
	}

	err = master.DeactivateCategory(ctx, cat.ID)
	if !errors.Is(err, service.ErrCategoryHasActiveItems) {
		t.Fatalf("deactivate category with active item = %v, want ErrCategoryHasActiveItems", err)
	}

	// Soft-delete the item, then category deactivation must succeed.
	if _, err := pool.Exec(ctx, `UPDATE barang SET is_active = FALSE WHERE id_barang = $1`, itemID); err != nil {
		t.Fatalf("deactivate test item: %v", err)
	}
	if err := master.DeactivateCategory(ctx, cat.ID); err != nil {
		t.Fatalf("deactivate category after item deactivated: %v", err)
	}

	cats, err = master.ListCategories(ctx)
	if err != nil || len(cats) != 0 {
		t.Fatalf("expected 0 active categories after deactivate, got %+v (err=%v)", cats, err)
	}
	if _, err := master.GetCategory(ctx, cat.ID); !errors.Is(err, service.ErrCategoryNotFound) {
		t.Fatalf("get deactivated category = %v, want ErrCategoryNotFound", err)
	}
	if err := master.DeactivateCategory(ctx, cat.ID); !errors.Is(err, service.ErrCategoryNotFound) {
		t.Fatalf("re-deactivate category = %v, want ErrCategoryNotFound", err)
	}

	// Supplier CRUD & channel filtering.
	sup1, err := master.CreateSupplier(ctx, service.SupplierInput{
		Name:          "Distributor Listrik Utama",
		Channel:       "Sales Pemasok",
		Contact:       "Meja Sales 01",
		AddressOrLink: "Gudang Pusat Blok B",
	})
	if err != nil {
		t.Fatalf("create supplier 1: %v", err)
	}
	sup2, err := master.CreateSupplier(ctx, service.SupplierInput{
		Name:          "Official Store Lampu",
		Channel:       "Marketplace",
		AddressOrLink: "https://marketplace.example.test/store",
	})
	if err != nil {
		t.Fatalf("create supplier 2: %v", err)
	}

	allSuppliers, err := master.ListSuppliers(ctx, "")
	if err != nil || len(allSuppliers) != 2 {
		t.Fatalf("list all suppliers = %+v, err = %v", allSuppliers, err)
	}
	marketSuppliers, err := master.ListSuppliers(ctx, "Marketplace")
	if err != nil || len(marketSuppliers) != 1 || marketSuppliers[0].ID != sup2.ID {
		t.Fatalf("filter marketplace suppliers = %+v, err = %v", marketSuppliers, err)
	}

	updatedSup, err := master.UpdateSupplier(ctx, sup1.ID, service.SupplierInput{
		Name:          "Toko Grosir Elektronik Jaya",
		Channel:       "Grosir/Distributor",
		Contact:       "Loket Grosir",
		AddressOrLink: "Pasar Listrik Lt. 1",
	})
	if err != nil {
		t.Fatalf("update supplier: %v", err)
	}
	if updatedSup.Channel != "Grosir/Distributor" || updatedSup.Name != "Toko Grosir Elektronik Jaya" {
		t.Fatalf("unexpected updated supplier: %+v", updatedSup)
	}

	if err := master.DeactivateSupplier(ctx, sup1.ID); err != nil {
		t.Fatalf("deactivate supplier: %v", err)
	}
	if err := master.DeactivateSupplier(ctx, sup1.ID); !errors.Is(err, service.ErrSupplierNotFound) {
		t.Fatalf("re-deactivate supplier = %v, want ErrSupplierNotFound", err)
	}
	remainingSuppliers, err := master.ListSuppliers(ctx, "")
	if err != nil || len(remainingSuppliers) != 1 || remainingSuppliers[0].ID != sup2.ID {
		t.Fatalf("remaining suppliers = %+v, err = %v", remainingSuppliers, err)
	}
}

func masterTestPool(t *testing.T) *pgxpool.Pool {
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

	database := fmt.Sprintf("master_test_%d", time.Now().UnixNano())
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
