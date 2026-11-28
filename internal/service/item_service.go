package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/db/sqlc"
	"sim-tcb/internal/domain"
)

const itemPageSize = 25

var ErrItemNotFound = errors.New("item not found")

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type ItemFilter struct {
	Query      string
	Status     string
	Sort       string
	CategoryID int32
	Page       int
}

type Item struct {
	ID             int32
	CategoryID     int32
	SupplierID     int32
	Name           string
	CategoryName   string
	SupplierName   string
	Brand          string
	Specification  string
	Unit           string
	BuyPrice       string
	SellPrice      string
	Status         string
	Stock          int32
	MinimumStock   int32
	TargetStock    int32
	Active         bool
	NegativeMargin bool
	UpdatedAt      time.Time
}

type ItemList struct {
	Items      []Item
	Total      int64
	Page       int
	TotalPages int
}

type ItemOption struct {
	ID   int32
	Name string
}

type ItemOptions struct {
	Categories []ItemOption
	Suppliers  []ItemOption
}

type ItemInput struct {
	Name          string
	Brand         string
	Specification string
	Unit          string
	BuyPrice      string
	SellPrice     string
	CategoryID    int32
	SupplierID    int32
	Stock         int32
	MinimumStock  int32
	TargetStock   int32
}

type QuickUpdateInput struct {
	Stock    int32
	Kind     string
	BuyPrice string
	Note     string
}

type ItemHistoryEntry struct {
	PreviousStock int32
	NewStock      int32
	Kind          string
	BuyPrice      string
	Note          string
	UpdatedAt     time.Time
}

type ItemService struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

func NewItemService(pool *pgxpool.Pool) *ItemService {
	return &ItemService{pool: pool, q: sqlc.New(pool)}
}

func (s *ItemService) List(ctx context.Context, filter ItemFilter) (ItemList, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return ItemList{}, fmt.Errorf("begin item list snapshot: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	tokens := strings.Fields(filter.Query)
	total, err := q.CountBarang(ctx, sqlc.CountBarangParams{
		Tokens: tokens, IDKategori: filter.CategoryID, Status: filter.Status,
	})
	if err != nil {
		return ItemList{}, fmt.Errorf("count items: %w", err)
	}

	totalPages := max(1, int((total+itemPageSize-1)/itemPageSize))
	page := min(max(1, filter.Page), totalPages)
	list := ItemList{Items: make([]Item, 0), Total: total, Page: page, TotalPages: totalPages}
	if total > 0 {
		sort := filter.Sort
		if sort == "" {
			sort = "stok_asc"
		}
		rows, err := q.ListBarang(ctx, sqlc.ListBarangParams{
			Tokens: tokens, IDKategori: filter.CategoryID, Status: filter.Status,
			Sort: sort, PageLimit: itemPageSize, PageOffset: int64(page-1) * itemPageSize,
		})
		if err != nil {
			return ItemList{}, fmt.Errorf("list items: %w", err)
		}
		list.Items = make([]Item, 0, len(rows))
		for _, row := range rows {
			list.Items = append(list.Items, itemFromRow(row.Barang, row.NamaKategori))
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ItemList{}, fmt.Errorf("finish item list snapshot: %w", err)
	}
	return list, nil
}

func (s *ItemService) Get(ctx context.Context, id int32) (Item, error) {
	row, err := s.q.GetBarang(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrItemNotFound
	}
	if err != nil {
		return Item{}, fmt.Errorf("get item: %w", err)
	}
	item := itemFromRow(row.Barang, row.NamaKategori)
	item.SupplierName = row.NamaPemasok
	return item, nil
}

func (s *ItemService) Options(ctx context.Context) (ItemOptions, error) {
	categories, err := s.q.ListBarangCategories(ctx)
	if err != nil {
		return ItemOptions{}, fmt.Errorf("list item categories: %w", err)
	}
	suppliers, err := s.q.ListBarangSuppliers(ctx)
	if err != nil {
		return ItemOptions{}, fmt.Errorf("list item suppliers: %w", err)
	}
	options := ItemOptions{
		Categories: make([]ItemOption, 0, len(categories)),
		Suppliers:  make([]ItemOption, 0, len(suppliers)),
	}
	for _, row := range categories {
		options.Categories = append(options.Categories, ItemOption{ID: row.IDKategori, Name: row.NamaKategori})
	}
	for _, row := range suppliers {
		options.Suppliers = append(options.Suppliers, ItemOption{ID: row.IDPemasok, Name: row.NamaPemasok})
	}
	return options, nil
}

func (s *ItemService) Create(ctx context.Context, input ItemInput) error {
	params, err := itemParams(input)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin item creation: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	if err := lockItemReferences(ctx, q, params.IDKategori, params.IDPemasokUtama.Int32); err != nil {
		return err
	}
	if _, err := q.CreateBarang(ctx, params); err != nil {
		return fmt.Errorf("create item: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *ItemService) Update(ctx context.Context, id, ownerID int32, input ItemInput) error {
	params, err := itemParams(input)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin item edit: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	before, err := lockActiveItem(ctx, q, id)
	if err != nil {
		return err
	}
	supplierToCheck := params.IDPemasokUtama.Int32
	if before.IDPemasokUtama == params.IDPemasokUtama {
		supplierToCheck = 0
	}
	if err := lockItemReferences(ctx, q, params.IDKategori, supplierToCheck); err != nil {
		return err
	}

	after, err := q.UpdateBarang(ctx, sqlc.UpdateBarangParams{
		IDBarang: id, IDKategori: params.IDKategori, IDPemasokUtama: params.IDPemasokUtama,
		NamaBarang: params.NamaBarang, Merek: params.Merek, SpesifikasiTeknis: params.SpesifikasiTeknis,
		Satuan: params.Satuan, HargaBeli: params.HargaBeli, HargaJual: params.HargaJual,
		StokTerkini: params.StokTerkini, StokMinimum: params.StokMinimum, StokTarget: params.StokTarget,
	})
	if err != nil {
		return fmt.Errorf("update item: %w", err)
	}
	if before.StokTerkini != after.StokTerkini || itemPriceText(before.HargaBeli) != itemPriceText(after.HargaBeli) {
		if err := recordItemUpdate(ctx, q, before, after, ownerID, sqlc.JenisPembaruanStokKoreksiManual, "Perubahan data barang"); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *ItemService) Deactivate(ctx context.Context, id int32) error {
	affected, err := s.q.DeactivateBarang(ctx, id)
	if err != nil {
		return fmt.Errorf("deactivate item: %w", err)
	}
	if affected == 0 {
		return ErrItemNotFound
	}
	return nil
}

func (s *ItemService) QuickUpdate(ctx context.Context, id, ownerID int32, input QuickUpdateInput) error {
	if input.Stock < 0 {
		return &ValidationError{Message: domain.ErrNegativeStock.Error()}
	}
	kind := sqlc.JenisPembaruanStok(input.Kind)
	switch kind {
	case sqlc.JenisPembaruanStokPengecekanFisik, sqlc.JenisPembaruanStokPenerimaanRestock, sqlc.JenisPembaruanStokKoreksiManual:
	default:
		return &ValidationError{Message: "Pilih jenis pembaruan stok."}
	}

	price := pgtype.Numeric{}
	if strings.TrimSpace(input.BuyPrice) != "" {
		var err error
		price, err = parseItemPrice(input.BuyPrice, "Harga beli terbaru")
		if err != nil {
			return err
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin quick stock update: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	before, err := lockActiveItem(ctx, q, id)
	if err != nil {
		return err
	}
	after, err := q.UpdateBarangStock(ctx, sqlc.UpdateBarangStockParams{
		IDBarang: id, StokTerkini: input.Stock, HargaBeli: price,
	})
	if err != nil {
		return fmt.Errorf("update item stock: %w", err)
	}
	if err := recordItemUpdate(ctx, q, before, after, ownerID, kind, strings.TrimSpace(input.Note)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *ItemService) History(ctx context.Context, id int32) ([]ItemHistoryEntry, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListBarangStockHistory(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list item history: %w", err)
	}
	history := make([]ItemHistoryEntry, 0, len(rows))
	for _, row := range rows {
		history = append(history, ItemHistoryEntry{
			PreviousStock: row.StokSebelum, NewStock: row.StokSesudah,
			Kind: string(row.JenisPembaruan), BuyPrice: itemPriceText(row.HargaBeliTerbaru),
			Note: row.Catatan.String, UpdatedAt: row.WaktuPembaruan,
		})
	}
	return history, nil
}

func itemFromRow(row sqlc.Barang, categoryName string) Item {
	buyPrice, buyValid := itemPriceHundredths(row.HargaBeli)
	sellPrice, sellValid := itemPriceHundredths(row.HargaJual)
	return Item{
		ID: row.IDBarang, CategoryID: row.IDKategori, SupplierID: row.IDPemasokUtama.Int32,
		Name: row.NamaBarang, CategoryName: categoryName, Brand: row.Merek,
		Specification: row.SpesifikasiTeknis, Unit: string(row.Satuan),
		BuyPrice: itemPriceText(row.HargaBeli), SellPrice: itemPriceText(row.HargaJual),
		Status: string(domain.ClassifyStock(row.StokTerkini, row.StokMinimum)),
		Stock:  row.StokTerkini, MinimumStock: row.StokMinimum, TargetStock: row.StokTarget,
		Active: row.IsActive, NegativeMargin: buyValid && sellValid && sellPrice < buyPrice,
		UpdatedAt: row.DiperbaruiPada,
	}
}

func itemParams(input ItemInput) (sqlc.CreateBarangParams, error) {
	name := strings.TrimSpace(input.Name)
	brand := strings.TrimSpace(input.Brand)
	specification := strings.TrimSpace(input.Specification)
	for _, field := range []struct {
		label, value string
		max          int
	}{
		{"Nama barang", name, 120},
		{"Merek", brand, 60},
		{"Spesifikasi teknis", specification, 120},
	} {
		if field.value == "" {
			return sqlc.CreateBarangParams{}, &ValidationError{Message: field.label + " wajib diisi."}
		}
		if utf8.RuneCountInString(field.value) > field.max || strings.ContainsRune(field.value, 0) {
			return sqlc.CreateBarangParams{}, &ValidationError{Message: fmt.Sprintf("%s harus berisi paling banyak %d karakter yang valid.", field.label, field.max)}
		}
	}
	if input.CategoryID <= 0 {
		return sqlc.CreateBarangParams{}, &ValidationError{Message: "Pilih kategori barang."}
	}
	if input.SupplierID < 0 {
		return sqlc.CreateBarangParams{}, &ValidationError{Message: "Pemasok tidak valid."}
	}
	unit := sqlc.SatuanBarang(input.Unit)
	switch unit {
	case sqlc.SatuanBarangPcs, sqlc.SatuanBarangMeter, sqlc.SatuanBarangRoll, sqlc.SatuanBarangPack, sqlc.SatuanBarangBatang:
	default:
		return sqlc.CreateBarangParams{}, &ValidationError{Message: "Pilih satuan barang."}
	}
	if err := domain.ValidateStockThresholds(input.Stock, input.MinimumStock, input.TargetStock); err != nil {
		return sqlc.CreateBarangParams{}, &ValidationError{Message: err.Error()}
	}
	buyPrice, err := parseItemPrice(input.BuyPrice, "Harga beli")
	if err != nil {
		return sqlc.CreateBarangParams{}, err
	}
	sellPrice, err := parseItemPrice(input.SellPrice, "Harga jual")
	if err != nil {
		return sqlc.CreateBarangParams{}, err
	}
	return sqlc.CreateBarangParams{
		IDKategori: input.CategoryID, IDPemasokUtama: pgtype.Int4{Int32: input.SupplierID, Valid: input.SupplierID != 0},
		NamaBarang: name, Merek: brand, SpesifikasiTeknis: specification, Satuan: unit,
		HargaBeli: buyPrice, HargaJual: sellPrice,
		StokTerkini: input.Stock, StokMinimum: input.MinimumStock, StokTarget: input.TargetStock,
	}, nil
}

func lockItemReferences(ctx context.Context, q *sqlc.Queries, categoryID, supplierID int32) error {
	if _, err := q.LockBarangCategory(ctx, categoryID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &ValidationError{Message: "Pilih kategori yang masih aktif."}
		}
		return fmt.Errorf("check item category: %w", err)
	}
	if supplierID != 0 {
		if _, err := q.LockBarangSupplier(ctx, supplierID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return &ValidationError{Message: "Pilih pemasok yang masih aktif."}
			}
			return fmt.Errorf("check item supplier: %w", err)
		}
	}
	return nil
}

func lockActiveItem(ctx context.Context, q *sqlc.Queries, id int32) (sqlc.Barang, error) {
	item, err := q.LockActiveBarang(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Barang{}, ErrItemNotFound
	}
	if err != nil {
		return sqlc.Barang{}, fmt.Errorf("lock item: %w", err)
	}
	return item, nil
}

func recordItemUpdate(ctx context.Context, q *sqlc.Queries, before, after sqlc.Barang, ownerID int32, kind sqlc.JenisPembaruanStok, note string) error {
	if err := q.InsertBarangStockHistory(ctx, sqlc.InsertBarangStockHistoryParams{
		IDBarang: before.IDBarang, IDPengguna: ownerID, StokSebelum: before.StokTerkini,
		StokSesudah: after.StokTerkini, JenisPembaruan: kind, HargaBeliTerbaru: after.HargaBeli,
		Catatan: pgtype.Text{String: note, Valid: note != ""},
	}); err != nil {
		return fmt.Errorf("record stock history: %w", err)
	}
	return nil
}
