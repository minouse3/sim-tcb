package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/db/sqlc"
	"sim-tcb/internal/domain"
)

var (
	// ErrCategoryNotFound indicates a missing or deactivated category.
	ErrCategoryNotFound = errors.New("category not found")
	// ErrCategoryHasActiveItems indicates a category cannot be deactivated while active items reference it.
	ErrCategoryHasActiveItems = errors.New("category has active items")
	// ErrSupplierNotFound indicates a missing or deactivated supplier.
	ErrSupplierNotFound = errors.New("supplier not found")
)

// CategoryInUseError describes how many active items still block category deactivation.
type CategoryInUseError struct {
	ActiveCount int64
}

func (e *CategoryInUseError) Error() string {
	return fmt.Sprintf("Kategori tidak dapat dinonaktifkan karena masih digunakan oleh %d barang aktif.", e.ActiveCount)
}

func (e *CategoryInUseError) Unwrap() error {
	return ErrCategoryHasActiveItems
}

// Category represents an active product category with its active item count.
type Category struct {
	ID              int32
	Name            string
	Description     string
	ActiveItemCount int64
	Active          bool
}

// CategoryInput holds form values for creating or updating a category.
type CategoryInput struct {
	Name        string
	Description string
}

// Supplier represents an active procurement supplier record.
type Supplier struct {
	ID            int32
	Name          string
	Channel       string
	Contact       string
	AddressOrLink string
	Active        bool
}

// SupplierInput holds form values for creating or updating a supplier.
type SupplierInput struct {
	Name          string
	Channel       string
	Contact       string
	AddressOrLink string
}

// MasterService manages categories and suppliers with transactional integrity.
type MasterService struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

// NewMasterService constructs a MasterService backed by pool.
func NewMasterService(pool *pgxpool.Pool) *MasterService {
	return &MasterService{pool: pool, q: sqlc.New(pool)}
}

// ValidateCategoryInput normalizes and validates category fields without touching the database.
func ValidateCategoryInput(input CategoryInput) (string, string, error) {
	name, err := validateMasterText(input.Name, "Nama kategori", 60, true)
	if err != nil {
		return "", "", err
	}
	description, err := validateMasterText(input.Description, "Deskripsi kategori", 500, false)
	if err != nil {
		return "", "", err
	}
	return name, description, nil
}

// ValidateSupplierInput normalizes and validates supplier fields without touching the database.
func ValidateSupplierInput(input SupplierInput) (SupplierInput, error) {
	name, err := validateMasterText(input.Name, "Nama pemasok", 100, true)
	if err != nil {
		return SupplierInput{}, err
	}
	channel := strings.TrimSpace(input.Channel)
	if !domain.IsValidProcurementChannel(domain.ProcurementChannel(channel)) {
		return SupplierInput{}, &ValidationError{Message: "Pilih jalur belanja pemasok yang valid."}
	}
	contact, err := validateMasterText(input.Contact, "Kontak pemasok", 50, false)
	if err != nil {
		return SupplierInput{}, err
	}
	address, err := validateMasterText(input.AddressOrLink, "Alamat atau tautan pemasok", 500, false)
	if err != nil {
		return SupplierInput{}, err
	}
	return SupplierInput{
		Name:          name,
		Channel:       channel,
		Contact:       contact,
		AddressOrLink: address,
	}, nil
}

// ListCategories returns all active categories ordered alphabetically along with active item counts.
func (s *MasterService) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.q.ListActiveKategoriWithItemCount(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	categories := make([]Category, 0, len(rows))
	for _, row := range rows {
		categories = append(categories, Category{
			ID:              row.IDKategori,
			Name:            row.NamaKategori,
			Description:     row.Deskripsi.String,
			ActiveItemCount: row.JumlahBarangAktif,
			Active:          row.IsActive,
		})
	}
	return categories, nil
}

// GetCategory returns a single active category and its active item count.
func (s *MasterService) GetCategory(ctx context.Context, id int32) (Category, error) {
	if id <= 0 {
		return Category{}, ErrCategoryNotFound
	}
	row, err := s.q.GetActiveKategori(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Category{}, ErrCategoryNotFound
	}
	if err != nil {
		return Category{}, fmt.Errorf("get category: %w", err)
	}
	count, err := s.q.CountActiveBarangInKategori(ctx, id)
	if err != nil {
		return Category{}, fmt.Errorf("count category active items: %w", err)
	}
	return categoryFromRow(row, count), nil
}

// CreateCategory creates a new category after checking case-insensitive name uniqueness.
func (s *MasterService) CreateCategory(ctx context.Context, input CategoryInput) (Category, error) {
	name, description, err := ValidateCategoryInput(input)
	if err != nil {
		return Category{}, err
	}

	if err := ensureUniqueCategoryName(ctx, s.q, 0, name); err != nil {
		return Category{}, err
	}

	row, err := s.q.CreateKategori(ctx, sqlc.CreateKategoriParams{
		NamaKategori: name,
		Deskripsi:    optionalMasterText(description),
	})
	if err != nil {
		if isUniqueViolation(err) {
			return Category{}, &ValidationError{Message: "Nama kategori sudah digunakan."}
		}
		return Category{}, fmt.Errorf("create category: %w", err)
	}
	return categoryFromRow(row, 0), nil
}

// UpdateCategory updates an active category transactionally while enforcing unique naming.
func (s *MasterService) UpdateCategory(ctx context.Context, id int32, input CategoryInput) (Category, error) {
	if id <= 0 {
		return Category{}, ErrCategoryNotFound
	}
	name, description, err := ValidateCategoryInput(input)
	if err != nil {
		return Category{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Category{}, fmt.Errorf("begin category update: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	if _, err := q.LockActiveKategori(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Category{}, ErrCategoryNotFound
		}
		return Category{}, fmt.Errorf("lock category: %w", err)
	}
	if err := ensureUniqueCategoryName(ctx, q, id, name); err != nil {
		return Category{}, err
	}

	row, err := q.UpdateKategori(ctx, sqlc.UpdateKategoriParams{
		IDKategori:   id,
		NamaKategori: name,
		Deskripsi:    optionalMasterText(description),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Category{}, ErrCategoryNotFound
		}
		if isUniqueViolation(err) {
			return Category{}, &ValidationError{Message: "Nama kategori sudah digunakan."}
		}
		return Category{}, fmt.Errorf("update category: %w", err)
	}
	count, err := q.CountActiveBarangInKategori(ctx, id)
	if err != nil {
		return Category{}, fmt.Errorf("count category active items: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Category{}, fmt.Errorf("commit category update: %w", err)
	}
	return categoryFromRow(row, count), nil
}

// DeactivateCategory soft-deletes a category only when zero active items reference it.
func (s *MasterService) DeactivateCategory(ctx context.Context, id int32) error {
	if id <= 0 {
		return ErrCategoryNotFound
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin category deactivate: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	// FOR UPDATE serializes against LockBarangCategory (FOR SHARE) when items are created or edited.
	if _, err := q.LockActiveKategori(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCategoryNotFound
		}
		return fmt.Errorf("lock category for deactivate: %w", err)
	}

	activeCount, err := q.CountActiveBarangInKategori(ctx, id)
	if err != nil {
		return fmt.Errorf("count active items in category: %w", err)
	}
	if activeCount > 0 {
		return &CategoryInUseError{ActiveCount: activeCount}
	}

	affected, err := q.DeactivateKategori(ctx, id)
	if err != nil {
		return fmt.Errorf("deactivate category: %w", err)
	}
	if affected == 0 {
		return ErrCategoryNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit category deactivate: %w", err)
	}
	return nil
}

// ListSuppliers returns active suppliers optionally filtered by a valid procurement channel.
func (s *MasterService) ListSuppliers(ctx context.Context, channelFilter string) ([]Supplier, error) {
	channel := strings.TrimSpace(channelFilter)
	if !domain.IsValidProcurementChannel(domain.ProcurementChannel(channel)) {
		channel = ""
	}
	rows, err := s.q.ListActivePemasok(ctx, channel)
	if err != nil {
		return nil, fmt.Errorf("list suppliers: %w", err)
	}
	suppliers := make([]Supplier, 0, len(rows))
	for _, row := range rows {
		suppliers = append(suppliers, supplierFromRow(row))
	}
	return suppliers, nil
}

// GetSupplier returns a single active supplier by ID.
func (s *MasterService) GetSupplier(ctx context.Context, id int32) (Supplier, error) {
	if id <= 0 {
		return Supplier{}, ErrSupplierNotFound
	}
	row, err := s.q.GetActivePemasok(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Supplier{}, ErrSupplierNotFound
	}
	if err != nil {
		return Supplier{}, fmt.Errorf("get supplier: %w", err)
	}
	return supplierFromRow(row), nil
}

// CreateSupplier validates and persists a new active supplier.
func (s *MasterService) CreateSupplier(ctx context.Context, input SupplierInput) (Supplier, error) {
	clean, err := ValidateSupplierInput(input)
	if err != nil {
		return Supplier{}, err
	}
	row, err := s.q.CreatePemasok(ctx, sqlc.CreatePemasokParams{
		NamaPemasok:  clean.Name,
		JenisJalur:   sqlc.JenisJalurPemasok(clean.Channel),
		Kontak:       optionalMasterText(clean.Contact),
		AlamatTautan: optionalMasterText(clean.AddressOrLink),
	})
	if err != nil {
		return Supplier{}, fmt.Errorf("create supplier: %w", err)
	}
	return supplierFromRow(row), nil
}

// UpdateSupplier validates and updates an active supplier.
func (s *MasterService) UpdateSupplier(ctx context.Context, id int32, input SupplierInput) (Supplier, error) {
	if id <= 0 {
		return Supplier{}, ErrSupplierNotFound
	}
	clean, err := ValidateSupplierInput(input)
	if err != nil {
		return Supplier{}, err
	}
	row, err := s.q.UpdatePemasok(ctx, sqlc.UpdatePemasokParams{
		IDPemasok:    id,
		NamaPemasok:  clean.Name,
		JenisJalur:   sqlc.JenisJalurPemasok(clean.Channel),
		Kontak:       optionalMasterText(clean.Contact),
		AlamatTautan: optionalMasterText(clean.AddressOrLink),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Supplier{}, ErrSupplierNotFound
	}
	if err != nil {
		return Supplier{}, fmt.Errorf("update supplier: %w", err)
	}
	return supplierFromRow(row), nil
}

// DeactivateSupplier soft-deletes an active supplier while preserving historical references.
func (s *MasterService) DeactivateSupplier(ctx context.Context, id int32) error {
	if id <= 0 {
		return ErrSupplierNotFound
	}
	affected, err := s.q.DeactivatePemasok(ctx, id)
	if err != nil {
		return fmt.Errorf("deactivate supplier: %w", err)
	}
	if affected == 0 {
		return ErrSupplierNotFound
	}
	return nil
}

func validateMasterText(raw, label string, maxRunes int, required bool) (string, error) {
	clean := strings.TrimSpace(raw)
	if required && clean == "" {
		return "", &ValidationError{Message: label + " wajib diisi."}
	}
	if strings.ContainsRune(clean, 0) || utf8.RuneCountInString(clean) > maxRunes {
		return "", &ValidationError{
			Message: fmt.Sprintf("%s maksimal %d karakter yang valid.", label, maxRunes),
		}
	}
	return clean, nil
}

func ensureUniqueCategoryName(ctx context.Context, q *sqlc.Queries, excludeID int32, name string) error {
	existing, err := q.GetKategoriByLowerName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check unique category name: %w", err)
	}
	if existing.IDKategori == excludeID {
		return nil
	}
	if existing.IsActive {
		return &ValidationError{Message: "Nama kategori sudah digunakan."}
	}
	return &ValidationError{Message: "Nama kategori sudah terdaftar pada kategori nonaktif."}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func optionalMasterText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func categoryFromRow(row sqlc.Kategori, activeCount int64) Category {
	return Category{
		ID:              row.IDKategori,
		Name:            row.NamaKategori,
		Description:     row.Deskripsi.String,
		ActiveItemCount: activeCount,
		Active:          row.IsActive,
	}
}

func supplierFromRow(row sqlc.Pemasok) Supplier {
	return Supplier{
		ID:            row.IDPemasok,
		Name:          row.NamaPemasok,
		Channel:       string(row.JenisJalur),
		Contact:       row.Kontak.String,
		AddressOrLink: row.AlamatTautan.String,
		Active:        row.IsActive,
	}
}
