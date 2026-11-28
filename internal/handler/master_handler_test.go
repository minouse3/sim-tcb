package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"

	"sim-tcb/internal/service"
)

type masterServiceStub struct {
	categories []service.Category
	suppliers  []service.Supplier

	createCategoryErr     error
	updateCategoryErr     error
	deactivateCategoryErr error
	createSupplierErr     error
	updateSupplierErr     error
	deactivateSupplierErr error

	lastCreatedCategory service.CategoryInput
	lastUpdatedCatID    int32
	lastUpdatedCategory service.CategoryInput
	lastDeactivatedCat  int32

	lastChannelFilter   string
	lastCreatedSupplier service.SupplierInput
	lastUpdatedSupID    int32
	lastUpdatedSupplier service.SupplierInput
	lastDeactivatedSup  int32
}

func (s *masterServiceStub) ListCategories(_ context.Context) ([]service.Category, error) {
	return s.categories, nil
}

func (s *masterServiceStub) GetCategory(_ context.Context, id int32) (service.Category, error) {
	for _, cat := range s.categories {
		if cat.ID == id {
			return cat, nil
		}
	}
	return service.Category{}, service.ErrCategoryNotFound
}

func (s *masterServiceStub) CreateCategory(_ context.Context, input service.CategoryInput) (service.Category, error) {
	s.lastCreatedCategory = input
	if s.createCategoryErr != nil {
		return service.Category{}, s.createCategoryErr
	}
	cat := service.Category{ID: 10, Name: input.Name, Description: input.Description, Active: true}
	s.categories = append(s.categories, cat)
	return cat, nil
}

func (s *masterServiceStub) UpdateCategory(_ context.Context, id int32, input service.CategoryInput) (service.Category, error) {
	s.lastUpdatedCatID = id
	s.lastUpdatedCategory = input
	if s.updateCategoryErr != nil {
		return service.Category{}, s.updateCategoryErr
	}
	return service.Category{ID: id, Name: input.Name, Description: input.Description, Active: true}, nil
}

func (s *masterServiceStub) DeactivateCategory(_ context.Context, id int32) error {
	s.lastDeactivatedCat = id
	return s.deactivateCategoryErr
}

func (s *masterServiceStub) ListSuppliers(_ context.Context, channel string) ([]service.Supplier, error) {
	s.lastChannelFilter = channel
	if channel == "" {
		return s.suppliers, nil
	}
	var filtered []service.Supplier
	for _, sup := range s.suppliers {
		if sup.Channel == channel {
			filtered = append(filtered, sup)
		}
	}
	return filtered, nil
}

func (s *masterServiceStub) GetSupplier(_ context.Context, id int32) (service.Supplier, error) {
	for _, sup := range s.suppliers {
		if sup.ID == id {
			return sup, nil
		}
	}
	return service.Supplier{}, service.ErrSupplierNotFound
}

func (s *masterServiceStub) CreateSupplier(_ context.Context, input service.SupplierInput) (service.Supplier, error) {
	s.lastCreatedSupplier = input
	if s.createSupplierErr != nil {
		return service.Supplier{}, s.createSupplierErr
	}
	sup := service.Supplier{
		ID: 20, Name: input.Name, Channel: input.Channel,
		Contact: input.Contact, AddressOrLink: input.AddressOrLink, Active: true,
	}
	s.suppliers = append(s.suppliers, sup)
	return sup, nil
}

func (s *masterServiceStub) UpdateSupplier(_ context.Context, id int32, input service.SupplierInput) (service.Supplier, error) {
	s.lastUpdatedSupID = id
	s.lastUpdatedSupplier = input
	if s.updateSupplierErr != nil {
		return service.Supplier{}, s.updateSupplierErr
	}
	return service.Supplier{
		ID: id, Name: input.Name, Channel: input.Channel,
		Contact: input.Contact, AddressOrLink: input.AddressOrLink, Active: true,
	}, nil
}

func (s *masterServiceStub) DeactivateSupplier(_ context.Context, id int32) error {
	s.lastDeactivatedSup = id
	return s.deactivateSupplierErr
}

func newTestMasterRouter(stub *masterServiceStub) http.Handler {
	sessions := scs.New()
	h := NewMasterHandler(stub, sessions)
	r := chi.NewRouter()
	r.Use(sessions.LoadAndSave)
	h.RegisterRoutes(r)
	return r
}

func TestMasterPageRendersTabsAndFragments(t *testing.T) {
	stub := &masterServiceStub{
		categories: []service.Category{{ID: 1, Name: "Lampu LED", Description: "Bohlam", ActiveItemCount: 4, Active: true}},
		suppliers: []service.Supplier{
			{ID: 1, Name: "Distributor Listrik Utama", Channel: "Sales Pemasok", Active: true},
			{ID: 2, Name: "Official Store Lampu", Channel: "Marketplace", Active: true},
		},
	}
	r := newTestMasterRouter(stub)

	// Full page default category tab.
	req := httptest.NewRequest(http.MethodGet, "/master", nil)
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	body := res.Body.String()
	if res.Code != http.StatusOK || !strings.Contains(body, "<html lang=\"id\"") || !strings.Contains(body, "Lampu LED") || !strings.Contains(body, "Tambah Kategori") {
		t.Fatalf("unexpected full /master response (code=%d): %s", res.Code, body)
	}

	// HTMX partial fragment for supplier tab with channel filter.
	req = httptest.NewRequest(http.MethodGet, "/master?tab=pemasok&jalur=Marketplace", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "master-content")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	body = res.Body.String()
	if res.Code != http.StatusOK || strings.Contains(body, "<html") || !strings.Contains(body, "Official Store Lampu") || strings.Contains(body, "Distributor Listrik Utama") {
		t.Fatalf("unexpected partial /master?tab=pemasok response (code=%d): %s", res.Code, body)
	}
	if stub.lastChannelFilter != "Marketplace" {
		t.Fatalf("expected channel filter Marketplace, got %q", stub.lastChannelFilter)
	}

	// History restoration must return full page even with HX-Target.
	req.Header.Set("HX-History-Restore-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "<html lang=\"id\"") {
		t.Fatalf("expected full page on history restore, got code=%d", res.Code)
	}
}

func TestMasterCategoryCRUDAndSoftDeleteGuard(t *testing.T) {
	stub := &masterServiceStub{
		categories: []service.Category{{ID: 3, Name: "Kabel Listrik", ActiveItemCount: 2, Active: true}},
	}
	r := newTestMasterRouter(stub)

	// Validation error returns 422 inline inside modal with no floating toast.
	stub.createCategoryErr = &service.ValidationError{Message: "Nama kategori wajib diisi."}
	form := url.Values{"nama_kategori": {""}, "deskripsi": {"Catatan"}}
	req := httptest.NewRequest(http.MethodPost, "/master/kategori", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on validation error, got %d", res.Code)
	}
	if !strings.Contains(res.Body.String(), "Nama kategori wajib diisi.") {
		t.Fatalf("expected inline validation error in modal body: %s", res.Body.String())
	}
	if res.Header().Get("HX-Trigger-After-Settle") != "" {
		t.Fatal("422 inline modal error must not emit duplicate floating toast")
	}

	// Valid create refreshes #master-content and triggers success toast + closeModal.
	stub.createCategoryErr = nil
	form = url.Values{"nama_kategori": {"MCB & Panel"}, "deskripsi": {"Pengaman arus"}}
	req = httptest.NewRequest(http.MethodPost, "/master/kategori", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || res.Header().Get("HX-Retarget") != "#master-content" {
		t.Fatalf("unexpected create response: code=%d retarget=%q", res.Code, res.Header().Get("HX-Retarget"))
	}
	trigger := res.Header().Get("HX-Trigger-After-Settle")
	if !strings.Contains(trigger, "showToast") || !strings.Contains(trigger, "closeModal") {
		t.Fatalf("expected toast and closeModal trigger, got %q", trigger)
	}

	// Update category via PUT.
	form = url.Values{"nama_kategori": {"Kabel NYM"}, "deskripsi": {"Kabel kaku"}}
	req = httptest.NewRequest(http.MethodPut, "/master/kategori/3", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || stub.lastUpdatedCatID != 3 || stub.lastUpdatedCategory.Name != "Kabel NYM" {
		t.Fatalf("unexpected update response: code=%d id=%d input=%+v", res.Code, stub.lastUpdatedCatID, stub.lastUpdatedCategory)
	}

	// Soft-delete guard blocked when active items reference category.
	stub.deactivateCategoryErr = &service.CategoryInUseError{ActiveCount: 2}
	req = httptest.NewRequest(http.MethodDelete, "/master/kategori/3", nil)
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 when category has active items, got %d", res.Code)
	}
	if !strings.Contains(res.Body.String(), "2 barang aktif") {
		t.Fatalf("expected clear active item count message, got: %s", res.Body.String())
	}
	if res.Header().Get("HX-Trigger-After-Settle") != "" {
		t.Fatal("category soft-delete guard 422 must render inline without floating toast")
	}

	// Soft-delete succeeds when no active items remain.
	stub.deactivateCategoryErr = nil
	req = httptest.NewRequest(http.MethodDelete, "/master/kategori/3", nil)
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || stub.lastDeactivatedCat != 3 || !strings.Contains(res.Header().Get("HX-Trigger-After-Settle"), "closeModal") {
		t.Fatalf("expected clean deactivation, got code=%d id=%d trigger=%q", res.Code, stub.lastDeactivatedCat, res.Header().Get("HX-Trigger-After-Settle"))
	}

	// Non-HTMX native POST redirects cleanly to /master?tab=kategori.
	form = url.Values{"nama_kategori": {"Isolasi"}, "deskripsi": {""}}
	req = httptest.NewRequest(http.MethodPost, "/master/kategori", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/master?tab=kategori" {
		t.Fatalf("expected 303 redirect to /master?tab=kategori, got code=%d loc=%q", res.Code, res.Header().Get("Location"))
	}
}

func TestMasterSupplierCRUDAndFilter(t *testing.T) {
	stub := &masterServiceStub{
		suppliers: []service.Supplier{
			{ID: 7, Name: "Toko Grosir Elektronik Jaya", Channel: "Grosir/Distributor", Contact: "Loket A", AddressOrLink: "Pasar Listrik", Active: true},
		},
	}
	r := newTestMasterRouter(stub)

	// Invalid supplier returns 422 inline without floating toast.
	stub.createSupplierErr = &service.ValidationError{Message: "Pilih jalur belanja pemasok yang valid."}
	form := url.Values{"nama_pemasok": {"Pemasok Test"}, "jenis_jalur": {"Salah"}}
	req := httptest.NewRequest(http.MethodPost, "/master/pemasok", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "Pilih jalur belanja pemasok yang valid.") {
		t.Fatalf("expected 422 inline error for invalid supplier, got code=%d body=%s", res.Code, res.Body.String())
	}

	// Valid create preserves active jalur filter on swap if passed.
	stub.createSupplierErr = nil
	form = url.Values{"nama_pemasok": {"Official Store Lampu"}, "jenis_jalur": {"Marketplace"}, "kontak": {"Chat Toko"}, "alamat_tautan": {"https://marketplace.test"}}
	req = httptest.NewRequest(http.MethodPost, "/master/pemasok?jalur=Marketplace", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || stub.lastCreatedSupplier.Channel != "Marketplace" || res.Header().Get("HX-Retarget") != "#master-content" {
		t.Fatalf("unexpected create supplier result: code=%d input=%+v", res.Code, stub.lastCreatedSupplier)
	}

	// Update supplier via PUT.
	form = url.Values{"nama_pemasok": {"Toko Grosir Baru"}, "jenis_jalur": {"Sales Pemasok"}, "kontak": {"Loket B"}, "alamat_tautan": {"Blok C"}}
	req = httptest.NewRequest(http.MethodPut, "/master/pemasok/7", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || stub.lastUpdatedSupID != 7 || stub.lastUpdatedSupplier.Name != "Toko Grosir Baru" {
		t.Fatalf("unexpected update supplier: code=%d id=%d input=%+v", res.Code, stub.lastUpdatedSupID, stub.lastUpdatedSupplier)
	}

	// Delete supplier.
	req = httptest.NewRequest(http.MethodDelete, "/master/pemasok/7", nil)
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || stub.lastDeactivatedSup != 7 || !strings.Contains(res.Header().Get("HX-Trigger-After-Settle"), "closeModal") {
		t.Fatalf("unexpected deactivate supplier: code=%d id=%d trigger=%q", res.Code, stub.lastDeactivatedSup, res.Header().Get("HX-Trigger-After-Settle"))
	}

	// Missing supplier dialog returns 404.
	req = httptest.NewRequest(http.MethodGet, "/master/pemasok/999/nonaktifkan", nil)
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on missing supplier dialog, got %d", res.Code)
	}
}
