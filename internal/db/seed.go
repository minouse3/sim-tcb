package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/auth"
	"sim-tcb/internal/db/sqlc"
)

const (
	DefaultOwnerUsername = "owner"
	DefaultOwnerRole     = "Pemilik Toko"
)

// EnsureOwnerAccount seeds the single owner account on first boot when pengguna is empty.
func EnsureOwnerAccount(ctx context.Context, pool *pgxpool.Pool, initialPassword string) error {
	q := sqlc.New(pool)
	count, err := q.CountPengguna(ctx)
	if err != nil {
		return fmt.Errorf("count pengguna: %w", err)
	}
	if count > 0 {
		return nil
	}

	if initialPassword == "" {
		return errors.New("INITIAL_OWNER_PASSWORD is required on first boot when pengguna table is empty")
	}

	hash, err := auth.HashPassword(initialPassword)
	if err != nil {
		return fmt.Errorf("hash initial owner password: %w", err)
	}

	_, err = q.CreatePengguna(ctx, sqlc.CreatePenggunaParams{
		NamaLengkap:  DefaultOwnerRole,
		Username:     DefaultOwnerUsername,
		PasswordHash: hash,
		Peran:        DefaultOwnerRole,
	})
	if err != nil {
		return fmt.Errorf("create owner account: %w", err)
	}
	return nil
}

// ResetOwnerPassword replaces the stored password hash for the single owner account.
func ResetOwnerPassword(ctx context.Context, pool *pgxpool.Pool, newPassword string) error {
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	q := sqlc.New(pool)
	owner, err := q.GetOwnerAccount(ctx)
	if err != nil {
		return fmt.Errorf("load owner account: %w", err)
	}

	if err := q.UpdatePenggunaPassword(ctx, sqlc.UpdatePenggunaPasswordParams{
		IDPengguna:   owner.IDPengguna,
		PasswordHash: hash,
	}); err != nil {
		return fmt.Errorf("update owner password: %w", err)
	}
	return nil
}

type seedCategory struct {
	Name string
	Desc string
}

type seedSupplier struct {
	Name    string
	Channel string
	Contact string
	Address string
}

type seedItem struct {
	Category string
	Supplier string
	Name     string
	Brand    string
	Spec     string
	Unit     string
	Buy      int64
	Sell     int64
	Stock    int32
	Min      int32
	Target   int32
}

// SeedSampleData populates realistic electrical categories, generic suppliers, and items idempotently.
func SeedSampleData(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var existingCategories int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM kategori`).Scan(&existingCategories); err != nil {
		return false, fmt.Errorf("check existing categories: %w", err)
	}
	if existingCategories > 0 {
		return false, nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin seed tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var ownerID int32
	if err := tx.QueryRow(ctx, `SELECT id_pengguna FROM pengguna ORDER BY id_pengguna ASC LIMIT 1`).Scan(&ownerID); err != nil {
		return false, fmt.Errorf("load owner for seed: %w", err)
	}

	categories := []seedCategory{
		{Name: "Lampu LED & Bohlam", Desc: "Lampu LED rumah tangga, downlight, dan bohlam standar"},
		{Name: "Kabel Listrik", Desc: "Kabel NYM, NYY, NYA, dan kabel fleksibel berbagai ukuran"},
		{Name: "Saklar & Stop Kontak", Desc: "Saklar inbow, outbow, stop kontak tunggal dan multi lubang"},
		{Name: "MCB & Kotak Panel", Desc: "Miniature Circuit Breaker 1 phase dan box panel listrik"},
		{Name: "Pipa Pelindung", Desc: "Pipa conduit pelindung kabel, klem, dan sambungan"},
		{Name: "Isolasi Listrik", Desc: "Isolasi PVC tahan panas dan perlengkapan penyambungan kabel"},
		{Name: "Perkakas Elektronik", Desc: "Tespen, tang potong, obeng isolasi, dan alat teknisi dasar"},
	}

	catIDs := make(map[string]int32, len(categories))
	for _, c := range categories {
		var id int32
		err := tx.QueryRow(ctx,
			`INSERT INTO kategori (nama_kategori, deskripsi) VALUES ($1, $2) RETURNING id_kategori`,
			c.Name, c.Desc,
		).Scan(&id)
		if err != nil {
			return false, fmt.Errorf("insert category %s: %w", c.Name, err)
		}
		catIDs[c.Name] = id
	}

	suppliers := []seedSupplier{
		{
			Name:    "Distributor Listrik Utama",
			Channel: "Sales Pemasok",
			Contact: "Layanan Sales Distribusi",
			Address: "Kawasan Niaga Kelistrikan Blok A",
		},
		{
			Name:    "Pusat Grosir Kabel & Pipa",
			Channel: "Grosir/Distributor",
			Contact: "Meja Grosir Utama",
			Address: "Sentra Perdagangan Teknik Lantai 1",
		},
		{
			Name:    "Toko Grosir Elektronik Jaya",
			Channel: "Grosir/Distributor",
			Contact: "Bagian Pemesanan Grosir",
			Address: "Pasar Grosir Komponen Listrik",
		},
		{
			Name:    "Official Store Perlengkapan Listrik",
			Channel: "Marketplace",
			Contact: "Chat Toko Resmi",
			Address: "https://shopee.co.id",
		},
	}

	supIDs := make(map[string]int32, len(suppliers))
	for _, s := range suppliers {
		var id int32
		err := tx.QueryRow(ctx,
			`INSERT INTO pemasok (nama_pemasok, jenis_jalur, kontak, alamat_tautan) VALUES ($1, $2::jenis_jalur_pemasok, $3, $4) RETURNING id_pemasok`,
			s.Name, s.Channel, s.Contact, s.Address,
		).Scan(&id)
		if err != nil {
			return false, fmt.Errorf("insert supplier %s: %w", s.Name, err)
		}
		supIDs[s.Name] = id
	}

	items := []seedItem{
		// Habis (0 stock)
		{Category: "Lampu LED & Bohlam", Supplier: "Distributor Listrik Utama", Name: "Lampu LED Putih", Brand: "Philips", Spec: "12W 220V Cool Daylight", Unit: "pcs", Buy: 24000, Sell: 32000, Stock: 0, Min: 15, Target: 30},
		{Category: "MCB & Kotak Panel", Supplier: "Distributor Listrik Utama", Name: "MCB 1 Phase", Brand: "Schneider", Spec: "6A C60N 230V", Unit: "pcs", Buy: 42000, Sell: 55000, Stock: 0, Min: 10, Target: 20},
		{Category: "Saklar & Stop Kontak", Supplier: "Official Store Perlengkapan Listrik", Name: "Stop Kontak 4 Lubang", Brand: "Uticon", Spec: "4 Lubang Kabel 1.5m + Saklar", Unit: "pcs", Buy: 38000, Sell: 50000, Stock: 0, Min: 8, Target: 16},

		// Menipis (0 < stock <= min)
		{Category: "Kabel Listrik", Supplier: "Pusat Grosir Kabel & Pipa", Name: "Kabel NYM", Brand: "Eterna", Spec: "2x2.5 mm Putih", Unit: "meter", Buy: 11500, Sell: 15000, Stock: 12, Min: 50, Target: 100},
		{Category: "MCB & Kotak Panel", Supplier: "Distributor Listrik Utama", Name: "MCB 1 Phase", Brand: "Schneider", Spec: "4A C60N 230V", Unit: "pcs", Buy: 41000, Sell: 54000, Stock: 3, Min: 10, Target: 18},
		{Category: "Pipa Pelindung", Supplier: "Pusat Grosir Kabel & Pipa", Name: "Pipa Conduit Listrik", Brand: "Clipsal", Spec: "20 mm Panjang 2.9m", Unit: "batang", Buy: 9000, Sell: 13000, Stock: 6, Min: 20, Target: 40},
		{Category: "Lampu LED & Bohlam", Supplier: "Distributor Listrik Utama", Name: "Lampu LED Putih", Brand: "Philips", Spec: "9W 220V Cool Daylight", Unit: "pcs", Buy: 19500, Sell: 26000, Stock: 8, Min: 15, Target: 35},
		{Category: "Kabel Listrik", Supplier: "Pusat Grosir Kabel & Pipa", Name: "Kabel NYM", Brand: "Eterna", Spec: "3x2.5 mm Putih", Unit: "meter", Buy: 16500, Sell: 21000, Stock: 18, Min: 40, Target: 80},
		{Category: "Isolasi Listrik", Supplier: "Toko Grosir Elektronik Jaya", Name: "Isolasi Listrik Hitam", Brand: "Nitto", Spec: "PVC 19 mm x 20 m", Unit: "pcs", Buy: 6500, Sell: 10000, Stock: 10, Min: 20, Target: 50},
		{Category: "Saklar & Stop Kontak", Supplier: "Toko Grosir Elektronik Jaya", Name: "Saklar Seri Ganda Inbow", Brand: "Broco", Spec: "10A 250V Galleo Putih", Unit: "pcs", Buy: 16500, Sell: 23000, Stock: 5, Min: 12, Target: 24},

		// Aman (stock > min)
		{Category: "Lampu LED & Bohlam", Supplier: "Distributor Listrik Utama", Name: "Lampu LED Putih", Brand: "Philips", Spec: "5W 220V Cool Daylight", Unit: "pcs", Buy: 14500, Sell: 20000, Stock: 34, Min: 15, Target: 40},
		{Category: "Lampu LED & Bohlam", Supplier: "Distributor Listrik Utama", Name: "Lampu LED Putih", Brand: "Hannochs", Spec: "18W 220V Sonic", Unit: "pcs", Buy: 28000, Sell: 38000, Stock: 22, Min: 10, Target: 25},
		{Category: "Lampu LED & Bohlam", Supplier: "Official Store Perlengkapan Listrik", Name: "Lampu Downlight LED", Brand: "Philips", Spec: "10W 220V 4 Inch Putih", Unit: "pcs", Buy: 46000, Sell: 60000, Stock: 18, Min: 8, Target: 20},
		{Category: "Kabel Listrik", Supplier: "Pusat Grosir Kabel & Pipa", Name: "Kabel NYM", Brand: "Eterna", Spec: "2x1.5 mm Putih", Unit: "meter", Buy: 8200, Sell: 11000, Stock: 95, Min: 40, Target: 100},
		{Category: "Kabel Listrik", Supplier: "Pusat Grosir Kabel & Pipa", Name: "Kabel NYA Tunggal", Brand: "Supreme", Spec: "1.5 mm Roll 50m", Unit: "roll", Buy: 145000, Sell: 175000, Stock: 7, Min: 3, Target: 8},
		{Category: "Saklar & Stop Kontak", Supplier: "Toko Grosir Elektronik Jaya", Name: "Saklar Tunggal Inbow", Brand: "Broco", Spec: "10A 250V Galleo Putih", Unit: "pcs", Buy: 12000, Sell: 18000, Stock: 28, Min: 15, Target: 35},
		{Category: "Saklar & Stop Kontak", Supplier: "Toko Grosir Elektronik Jaya", Name: "Stop Kontak Inbow", Brand: "Broco", Spec: "16A 250V Arde Putih", Unit: "pcs", Buy: 13500, Sell: 19500, Stock: 32, Min: 15, Target: 35},
		{Category: "MCB & Kotak Panel", Supplier: "Distributor Listrik Utama", Name: "MCB 1 Phase", Brand: "Schneider", Spec: "2A C60N 230V", Unit: "pcs", Buy: 41000, Sell: 54000, Stock: 14, Min: 6, Target: 15},
		{Category: "MCB & Kotak Panel", Supplier: "Distributor Listrik Utama", Name: "MCB 1 Phase", Brand: "Schneider", Spec: "10A C60N 230V", Unit: "pcs", Buy: 43000, Sell: 56000, Stock: 16, Min: 8, Target: 20},
		{Category: "MCB & Kotak Panel", Supplier: "Toko Grosir Elektronik Jaya", Name: "Box MCB Inbow", Brand: "Presto", Spec: "4 Grup Tutup Transparan", Unit: "pcs", Buy: 34000, Sell: 48000, Stock: 11, Min: 5, Target: 12},
		{Category: "Pipa Pelindung", Supplier: "Pusat Grosir Kabel & Pipa", Name: "Klem Pipa Conduit", Brand: "Clipsal", Spec: "20 mm Isi 50 pcs", Unit: "pack", Buy: 18000, Sell: 25000, Stock: 14, Min: 6, Target: 15},
		{Category: "Perkakas Elektronik", Supplier: "Official Store Perlengkapan Listrik", Name: "Tespen Listrik", Brand: "Tekiro", Spec: "AC 100V-500V Gagang Isolasi", Unit: "pcs", Buy: 17500, Sell: 25000, Stock: 19, Min: 8, Target: 20},
	}

	for _, item := range items {
		var itemID int32
		err := tx.QueryRow(ctx, `
			INSERT INTO barang (
				id_kategori, id_pemasok_utama, nama_barang, merek, spesifikasi_teknis,
				satuan, harga_beli, harga_jual, stok_terkini, stok_minimum, stok_target
			)
			VALUES ($1, $2, $3, $4, $5, $6::satuan_barang, $7, $8, $9, $10, $11)
			RETURNING id_barang`,
			catIDs[item.Category],
			supIDs[item.Supplier],
			item.Name,
			item.Brand,
			item.Spec,
			item.Unit,
			item.Buy,
			item.Sell,
			item.Stock,
			item.Min,
			item.Target,
		).Scan(&itemID)
		if err != nil {
			return false, fmt.Errorf("insert item %s (%s): %w", item.Name, item.Spec, err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO riwayat_pembaruan_stok (
				id_barang, id_pengguna, stok_sebelum, stok_sesudah,
				jenis_pembaruan, harga_beli_terbaru, catatan
			)
			VALUES ($1, $2, $3, $4, 'Pengecekan Fisik', $5, 'Pendataan stok awal')`,
			itemID, ownerID, item.Stock, item.Stock, item.Buy,
		)
		if err != nil {
			return false, fmt.Errorf("insert seed audit log for item %d: %w", itemID, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit seed tx: %w", err)
	}
	return true, nil
}
