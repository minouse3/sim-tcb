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

	"sim-tcb/internal/auth"
	"sim-tcb/internal/service"
	"sim-tcb/internal/ui/pages"
)

func TestItemReturnURLAllowsOnlyInventoryAndDashboard(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"inventory", "/barang?q=MCB+6A&status=Habis&page=2&unknown=ignored", "/barang?page=2&q=MCB+6A&status=Habis"},
		{"dashboard", "/dasbor", "/dasbor"},
		{"absolute URL", "https://example.com/barang", "/barang"},
		{"scheme relative URL", "//example.com/barang", "/barang"},
		{"different page", "/pengaturan/sandi", "/barang"},
		{"dashboard drops query", "/dasbor?q=MCB", "/dasbor"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/barang/5/ubah?kembali="+url.QueryEscape(tc.raw), nil)
			if got := itemReturnURL(r); got != tc.want {
				t.Fatalf("return URL = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInventoryHTMXListRestoresFullHistoryPage(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/barang?q=kabel", nil)
	r.Header.Set("HX-Request", "true")
	r.Header.Set("HX-Target", "barang-table-container")
	if !isItemResultsRequest(r) {
		t.Fatal("expected a results fragment for a results-targeted request")
	}
	r.Header.Set("HX-History-Restore-Request", "true")
	if isItemResultsRequest(r) {
		t.Fatal("expected a full inventory page for history restoration")
	}
}

func TestQuickUpdateFromDashboardUsesAuthenticatedOwnerAndRedirects(t *testing.T) {
	sessions := scs.New()
	items := &inventoryQuickUpdateStub{}
	handler := NewItemHandler(items, sessions)
	router := chi.NewRouter()
	router.Use(sessions.LoadAndSave)
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth.PutOwnerID(r.Context(), sessions, 3)
			next.ServeHTTP(w, r)
		})
	})
	router.Post("/barang/{id}/ubah-stok", handler.QuickUpdate)

	form := url.Values{
		"stok_terkini":       {"12"},
		"jenis_pembaruan":    {"Pengecekan Fisik"},
		"harga_beli_terbaru": {"10999.75"},
		"catatan":            {"Rak depan"},
		"id_pengguna":        {"9"},
	}
	req := httptest.NewRequest(http.MethodPost, "/barang/8/ubah-stok?kembali=%2Fdasbor", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if got := res.Header().Get("HX-Redirect"); got != "/dasbor" || res.Code != http.StatusOK {
		t.Fatalf("got response code %d and HX-Redirect %q", res.Code, got)
	}
	if items.id != 8 || items.owner != 3 || items.input.Stock != 12 || items.input.BuyPrice != "10999.75" {
		t.Fatalf("unexpected stock update: id=%d owner=%d input=%+v", items.id, items.owner, items.input)
	}
}

type inventoryQuickUpdateStub struct {
	inventoryService
	id, owner int32
	input     service.QuickUpdateInput
}

func (s *inventoryQuickUpdateStub) QuickUpdate(_ context.Context, id, owner int32, input service.QuickUpdateInput) error {
	s.id, s.owner, s.input = id, owner, input
	return nil
}

func TestArchivedItemAllowsHistoryAndRejectsStockEditors(t *testing.T) {
	handler := NewItemHandler(archivedItemStub{}, scs.New())
	router := chi.NewRouter()
	router.Get("/barang/{id}/ubah", handler.ShowForm)
	router.Get("/barang/{id}/ubah-stok", handler.ShowQuickUpdate)
	router.Get("/barang/{id}/nonaktifkan", handler.ShowDeactivate)
	router.Get("/barang/{id}/riwayat", handler.History)

	for _, route := range []string{"ubah", "ubah-stok", "nonaktifkan", "riwayat"} {
		t.Run(route, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/barang/8/"+route, nil)
			req.Header.Set("HX-Request", "true")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)

			wantStatus := http.StatusNotFound
			if route == "riwayat" {
				wantStatus = http.StatusOK
			}
			if res.Code != wantStatus {
				t.Fatalf("received HTTP %d, want %d", res.Code, wantStatus)
			}
		})
	}
}

type archivedItemStub struct {
	inventoryService
}

func (archivedItemStub) Get(context.Context, int32) (service.Item, error) {
	return service.Item{ID: 8, Name: "Kabel NYM", Active: false}, nil
}

func (archivedItemStub) History(context.Context, int32) ([]service.ItemHistoryEntry, error) {
	return nil, nil
}

func TestItemValidationRendersOneInlineErrorWithoutToast(t *testing.T) {
	const message = "Stok target harus sama dengan atau lebih besar dari batas minimum."
	req := httptest.NewRequest(http.MethodPost, "/barang", nil)
	req.Header.Set("HX-Request", "true")
	res := httptest.NewRecorder()

	renderItemActionFailure(res, req, http.StatusUnprocessableEntity, message,
		pages.ItemForm(pages.ItemFormView{Error: message, ReturnURL: "/barang"}, true))

	if res.Code != http.StatusUnprocessableEntity || strings.Count(res.Body.String(), message) != 1 {
		t.Fatalf("expected one inline validation error, got HTTP %d", res.Code)
	}
	if res.Header().Get("HX-Trigger-After-Settle") != "" {
		t.Fatal("inline validation must not trigger a duplicate toast")
	}
}

func TestEditItemPrefillsPricesInRupiahFormat(t *testing.T) {
	view := itemFormView(service.Item{BuyPrice: "10000.00", SellPrice: "12500.75"}, "/barang")
	if view.BuyPrice != "10.000" || view.SellPrice != "12.500,75" {
		t.Fatalf("edit prices = %q and %q", view.BuyPrice, view.SellPrice)
	}
}
