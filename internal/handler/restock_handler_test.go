package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"

	"sim-tcb/internal/auth"
	"sim-tcb/internal/config"
	"sim-tcb/internal/service"
)

type restockServiceStub struct {
	recommendations []service.RestockRecommendation
	suppliers       []service.Supplier
	plans           []service.RestockPlanSummary
	detail          service.RestockPlanDetail

	createErr  error
	statusErr  error
	deleteErr  error
	receiveErr error

	lastChannelFilter string
	lastStatusFilter  string
	lastCreateInput   service.CreateRestockPlanInput
	lastReceivePlanID int32
	lastReceiveInput  service.ReceiveRestockPlanInput
	lastOrderedID     int32
	lastDeletedID     int32
}

func (s *restockServiceStub) ListRecommendations(_ context.Context, channelFilter string) ([]service.RestockRecommendation, error) {
	s.lastChannelFilter = channelFilter
	if channelFilter == "" {
		return s.recommendations, nil
	}
	var out []service.RestockRecommendation
	for _, rec := range s.recommendations {
		if rec.DefaultChannel == channelFilter {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (s *restockServiceStub) ListActiveSuppliers(_ context.Context) ([]service.Supplier, error) {
	return s.suppliers, nil
}

func (s *restockServiceStub) CreatePlan(_ context.Context, input service.CreateRestockPlanInput) (service.RestockPlanDetail, error) {
	s.lastCreateInput = input
	if s.createErr != nil {
		return service.RestockPlanDetail{}, s.createErr
	}
	if len(input.Items) == 0 {
		return service.RestockPlanDetail{}, &service.ValidationError{Message: "Pilih minimal satu barang untuk membuat rencana restock."}
	}
	status := input.InitialStatus
	if status == "" {
		status = "Draf"
	}
	return service.RestockPlanDetail{
		Summary: service.RestockPlanSummary{
			ID:                       12,
			DocumentNumber:           "RST-20261128-01",
			CreatedAt:                time.Date(2026, 11, 28, 7, 0, 0, 0, time.UTC),
			Channel:                  "Campuran",
			Status:                   status,
			EstimatedTotalHundredths: 24000000,
			Note:                     input.Note,
			ItemCount:                int32(len(input.Items)),
		},
	}, nil
}

func (s *restockServiceStub) ListPlans(_ context.Context, statusFilter string) ([]service.RestockPlanSummary, error) {
	s.lastStatusFilter = statusFilter
	if statusFilter == "" {
		return s.plans, nil
	}
	var out []service.RestockPlanSummary
	for _, p := range s.plans {
		if p.Status == statusFilter {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *restockServiceStub) GetPlan(_ context.Context, id int32) (service.RestockPlanDetail, error) {
	if s.detail.Summary.ID == id {
		return s.detail, nil
	}
	return service.RestockPlanDetail{}, service.ErrRestockPlanNotFound
}

func (s *restockServiceStub) TransitionToOrdered(_ context.Context, id int32) (service.RestockPlanSummary, error) {
	s.lastOrderedID = id
	if s.statusErr != nil {
		return service.RestockPlanSummary{}, s.statusErr
	}
	summary := s.detail.Summary
	summary.Status = "Dipesan"
	return summary, nil
}

func (s *restockServiceStub) DeleteDraft(_ context.Context, id int32) error {
	s.lastDeletedID = id
	return s.deleteErr
}

func (s *restockServiceStub) ReceivePlan(_ context.Context, id int32, input service.ReceiveRestockPlanInput) (service.RestockPlanDetail, error) {
	s.lastReceivePlanID = id
	s.lastReceiveInput = input
	if s.receiveErr != nil {
		return service.RestockPlanDetail{}, s.receiveErr
	}
	detail := s.detail
	detail.Summary.Status = "Selesai"
	return detail, nil
}

func newTestRestockRouter(stub *restockServiceStub) http.Handler {
	sessions := scs.New()
	h := NewRestockHandler(stub, sessions)
	r := chi.NewRouter()
	r.Use(sessions.LoadAndSave)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth.PutOwnerID(r.Context(), sessions, 1)
			next.ServeHTTP(w, r)
		})
	})
	h.RegisterRoutes(r)
	return r
}

func TestRestockRecommendationsAndLivePreview(t *testing.T) {
	stub := &restockServiceStub{
		recommendations: []service.RestockRecommendation{
			{
				ItemID:                      1,
				Name:                        "Lampu LED 12W",
				Specification:               "12W 220V",
				Brand:                       "Philips",
				CategoryName:                "Lampu",
				Unit:                        "pcs",
				Stock:                       0,
				MinimumStock:                5,
				TargetStock:                 12,
				Status:                      "Habis",
				SuggestedQty:                12,
				BuyPriceHundredths:          2000000,
				EstimatedSubtotalHundredths: 24000000,
				DefaultSupplierID:           10,
				DefaultChannel:              "Sales Pemasok",
			},
			{
				ItemID:                      2,
				Name:                        "Kabel NYM 2x1.5",
				Specification:               "2x1.5 mm",
				Brand:                       "Eterna",
				CategoryName:                "Kabel",
				Unit:                        "roll",
				Stock:                       2,
				MinimumStock:                5,
				TargetStock:                 6,
				Status:                      "Menipis",
				SuggestedQty:                4,
				BuyPriceHundredths:          15000000,
				EstimatedSubtotalHundredths: 60000000,
				DefaultSupplierID:           11,
				DefaultChannel:              "Marketplace",
			},
		},
		suppliers: []service.Supplier{
			{ID: 10, Name: "Distributor Utama", Channel: "Sales Pemasok", Active: true},
			{ID: 11, Name: "Official Store", Channel: "Marketplace", Active: true},
		},
	}
	r := newTestRestockRouter(stub)

	// Full /restock page renders all critical items and initial sum.
	req := httptest.NewRequest(http.MethodGet, "/restock", nil)
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	body := res.Body.String()
	if res.Code != http.StatusOK || !strings.Contains(body, "Lampu LED 12W") || !strings.Contains(body, "Rp 840.000") {
		t.Fatalf("unexpected /restock response (code=%d): %s", res.Code, body)
	}

	// HTMX live preview recalculates OOB line subtotal, selected count, channel, and total.
	form := url.Values{
		"selected_ids": {"1", "2"},
		"qty_1":        {"5"},
		"supplier_1":   {"10"},
		"qty_2":        {"2"},
		"supplier_2":   {"11"},
	}
	req = httptest.NewRequest(http.MethodPost, "/restock/pratinjau", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	body = res.Body.String()
	// 5 * 20.000 = 100.000; 2 * 150.000 = 300.000; total = Rp 400.000; channel = Campuran.
	if res.Code != http.StatusOK || !strings.Contains(body, "Rp 100.000") || !strings.Contains(body, "Rp 400.000") || !strings.Contains(body, "Campuran") {
		t.Fatalf("unexpected preview OOB output (code=%d): %s", res.Code, body)
	}

	// Preview when only 1 of 2 items is selected must uncheck both Pilih Semua checkboxes via OOB.
	form = url.Values{
		"selected_ids": {"1"},
		"qty_1":        {"5"},
		"supplier_1":   {"10"},
		"qty_2":        {"2"},
		"supplier_2":   {"11"},
	}
	req = httptest.NewRequest(http.MethodPost, "/restock/pratinjau", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	body = res.Body.String()
	if res.Code != http.StatusOK || !strings.Contains(body, `id="restock-select-all-desktop"`) || !strings.Contains(body, `id="restock-select-all-mobile"`) {
		t.Fatalf("expected OOB select-all checkboxes in preview, got code=%d body=%s", res.Code, body)
	}
	if strings.Contains(body, `name="select_all_desktop" value="1" checked`) || strings.Contains(body, `name="select_all_mobile" value="1" checked`) {
		t.Fatalf("expected OOB select-all checkboxes to be unchecked when 1 of 2 items selected: %s", body)
	}

	// Regression test: unchecking desktop select-all while hidden mobile checkbox still submits select_all_mobile=1 must clear all selections.
	form = url.Values{
		"select_all_source": {"desktop"},
		"select_all_mobile": {"1"},
		"selected_ids":      {"1", "2"},
		"qty_1":             {"5"},
		"supplier_1":        {"10"},
		"qty_2":             {"2"},
		"supplier_2":        {"11"},
	}
	req = httptest.NewRequest(http.MethodPost, "/restock/pilih-semua", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	body = res.Body.String()
	if res.Code != http.StatusOK || !strings.Contains(body, "0 barang dipilih") || strings.Contains(body, `name="selected_ids" value="1" checked`) {
		t.Fatalf("expected 0 selected after unchecking desktop select-all despite hidden select_all_mobile=1, got code=%d body=%s", res.Code, body)
	}

	// Regression test: unchecking mobile select-all while hidden desktop checkbox still submits select_all_desktop=1 must clear all selections.
	form = url.Values{
		"select_all_source":  {"mobile"},
		"select_all_desktop": {"1"},
		"selected_ids":       {"1", "2"},
		"qty_1":              {"5"},
		"supplier_1":         {"10"},
	}
	req = httptest.NewRequest(http.MethodPost, "/restock/pilih-semua", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	body = res.Body.String()
	if res.Code != http.StatusOK || !strings.Contains(body, "0 barang dipilih") || strings.Contains(body, `name="selected_ids" value="1" checked`) {
		t.Fatalf("expected 0 selected after unchecking mobile select-all despite hidden select_all_desktop=1, got code=%d body=%s", res.Code, body)
	}

	// Re-checking desktop select-all selects all items again and preserves edited qty.
	form = url.Values{
		"select_all_source":  {"desktop"},
		"select_all_desktop": {"1"},
		"qty_1":              {"5"},
		"supplier_1":         {"10"},
		"qty_2":              {"2"},
		"supplier_2":         {"11"},
	}
	req = httptest.NewRequest(http.MethodPost, "/restock/pilih-semua", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	body = res.Body.String()
	if res.Code != http.StatusOK || !strings.Contains(body, "2 barang dipilih") || !strings.Contains(body, `name="selected_ids" value="1" checked`) {
		t.Fatalf("expected all 2 selected after re-checking desktop select-all, got code=%d body=%s", res.Code, body)
	}
}

func TestCreateRestockPlanActions(t *testing.T) {
	stub := &restockServiceStub{
		recommendations: []service.RestockRecommendation{
			{ItemID: 1, Name: "Lampu LED 12W", Stock: 0, MinimumStock: 5, TargetStock: 10, SuggestedQty: 10, BuyPriceHundredths: 2000000, EstimatedSubtotalHundredths: 20000000},
		},
	}
	r := newTestRestockRouter(stub)

	// No selected items -> 422 inline validation error.
	form := url.Values{"action": {"simpan_draf"}, "qty_1": {"10"}}
	req := httptest.NewRequest(http.MethodPost, "/restock/rencana", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "Pilih minimal satu barang") {
		t.Fatalf("expected 422 for empty selection, got code=%d body=%s", res.Code, res.Body.String())
	}

	// simpan_dipesan creates Dipesan plan and redirects to /restock/rencana/12.
	form = url.Values{
		"action":       {"simpan_dipesan"},
		"selected_ids": {"1"},
		"qty_1":        {"10"},
		"supplier_1":   {"5"},
		"catatan":      {"Segera kirim"},
	}
	req = httptest.NewRequest(http.MethodPost, "/restock/rencana", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/restock/rencana/12" {
		t.Fatalf("expected 303 redirect to /restock/rencana/12, got code=%d loc=%q", res.Code, res.Header().Get("Location"))
	}
	if stub.lastCreateInput.InitialStatus != "Dipesan" || stub.lastCreateInput.OwnerID != 1 || len(stub.lastCreateInput.Items) != 1 || stub.lastCreateInput.Items[0].SupplierID != 5 {
		t.Fatalf("unexpected CreatePlan input: %+v", stub.lastCreateInput)
	}

	// simpan_dan_pdf creates Draf plan and redirects to Report 2 PDF URL.
	form.Set("action", "simpan_dan_pdf")
	req = httptest.NewRequest(http.MethodPost, "/restock/rencana", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || res.Header().Get("HX-Redirect") != "/laporan/restock/12/pdf" {
		t.Fatalf("expected HX-Redirect to /laporan/restock/12/pdf, got code=%d hx=%q", res.Code, res.Header().Get("HX-Redirect"))
	}
}

func TestRestockPlansListDetailStatusAndReceive(t *testing.T) {
	planDetail := service.RestockPlanDetail{
		Summary: service.RestockPlanSummary{
			ID:                       12,
			DocumentNumber:           "RST-20261128-01",
			CreatedAt:                time.Date(2026, 11, 28, 7, 0, 0, 0, time.UTC),
			Channel:                  "Sales Pemasok",
			Status:                   "Dipesan",
			EstimatedTotalHundredths: 20000000,
			ItemCount:                1,
			TotalQuantity:            10,
		},
		Lines: []service.RestockPlanLine{
			{
				DetailID:                      1,
				ItemID:                        3,
				ItemName:                      "Lampu LED 12W",
				Brand:                         "Philips",
				Specification:                 "12W 220V",
				Unit:                          "pcs",
				SupplierName:                  "Distributor Utama",
				SupplierChannel:               "Sales Pemasok",
				CheckedStock:                  0,
				CurrentStock:                  0,
				Quantity:                      10,
				UnitPriceHundredths:           1000000,
				CurrentItemBuyPriceHundredths: 1000000,
				SubtotalHundredths:            10000000,
				ItemActive:                    true,
			},
		},
	}

	stub := &restockServiceStub{
		plans:  []service.RestockPlanSummary{planDetail.Summary},
		detail: planDetail,
	}
	r := newTestRestockRouter(stub)

	// Plans list HTMX fragment filters by status.
	req := httptest.NewRequest(http.MethodGet, "/restock/rencana?status=Dipesan", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "restock-plans-content")
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "RST-20261128-01") || stub.lastStatusFilter != "Dipesan" {
		t.Fatalf("unexpected plans fragment: code=%d status=%q", res.Code, stub.lastStatusFilter)
	}

	// Plan detail renders Terima Barang button when Dipesan.
	req = httptest.NewRequest(http.MethodGet, "/restock/rencana/12", nil)
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "Terima Barang") || !strings.Contains(res.Body.String(), "/laporan/restock/12/pdf") {
		t.Fatalf("unexpected plan detail page (code=%d): %s", res.Code, res.Body.String())
	}

	// Receiving modal pre-fills Rupiah input WITHOUT trailing .00 (e.g., "10.000").
	req = httptest.NewRequest(http.MethodGet, "/restock/rencana/12/terima", nil)
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	body := res.Body.String()
	if res.Code != http.StatusOK || !strings.Contains(body, `value="10.000"`) || strings.Contains(body, `value="10000.00"`) || !strings.Contains(body, "data-item-price") {
		t.Fatalf("receiving modal price prefill wrong (code=%d): %s", res.Code, body)
	}

	// Double-receive error returns 422 inline inside modal with no floating toast.
	stub.receiveErr = service.ErrRestockPlanAlreadyCompleted
	form := url.Values{"qty_3": {"10"}, "price_3": {"10.500"}, "catatan": {"Masuk"}}
	req = httptest.NewRequest(http.MethodPost, "/restock/rencana/12/terima", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusUnprocessableEntity || res.Header().Get("HX-Trigger-After-Settle") != "" {
		t.Fatalf("expected 422 inline error without floating toast on duplicate receive, got code=%d trigger=%q", res.Code, res.Header().Get("HX-Trigger-After-Settle"))
	}

	// Valid receive updates plan and redirects back to detail page.
	stub.receiveErr = nil
	req = httptest.NewRequest(http.MethodPost, "/restock/rencana/12/terima", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || res.Header().Get("HX-Redirect") != "/restock/rencana/12" || stub.lastReceivePlanID != 12 {
		t.Fatalf("expected HX-Redirect to /restock/rencana/12, got code=%d hx=%q", res.Code, res.Header().Get("HX-Redirect"))
	}
	if len(stub.lastReceiveInput.Items) != 1 || stub.lastReceiveInput.Items[0].ReceivedQty != 10 || stub.lastReceiveInput.Items[0].UpdatedBuyPrice != "10.500" {
		t.Fatalf("unexpected ReceivePlan input: %+v", stub.lastReceiveInput)
	}

	// Status transition Draf -> Dipesan and delete draft.
	form = url.Values{"action": {"tandai_dipesan"}}
	req = httptest.NewRequest(http.MethodPost, "/restock/rencana/12/status", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther || stub.lastOrderedID != 12 {
		t.Fatalf("expected TransitionToOrdered redirect, got code=%d id=%d", res.Code, stub.lastOrderedID)
	}

	req = httptest.NewRequest(http.MethodDelete, "/restock/rencana/12", nil)
	req.Header.Set("HX-Request", "true")
	res = httptest.NewRecorder()
	r.ServeHTTP(res, req)
	if res.Code != http.StatusOK || res.Header().Get("HX-Redirect") != "/restock/rencana" || stub.lastDeletedID != 12 {
		t.Fatalf("expected DeleteDraft HX-Redirect to /restock/rencana, got code=%d hx=%q id=%d", res.Code, res.Header().Get("HX-Redirect"), stub.lastDeletedID)
	}
}

func TestRouterWiresAndProtectsMasterAndRestockRoutes(t *testing.T) {
	router := NewRouter(config.Config{AppEnv: "development"}, nil, scs.New())

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/master"},
		{http.MethodGet, "/master/kategori/tambah"},
		{http.MethodGet, "/master/pemasok/tambah"},
		{http.MethodGet, "/restock"},
		{http.MethodGet, "/restock/rencana"},
		{http.MethodGet, "/restock/rencana/1"},
		{http.MethodGet, "/restock/rencana/1/terima"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/login" {
			t.Fatalf("%s %s unauthenticated browser = (%d, %q), want (303, /login)", tc.method, tc.path, res.Code, res.Header().Get("Location"))
		}

		htmxReq := httptest.NewRequest(tc.method, tc.path, nil)
		htmxReq.Header.Set("HX-Request", "true")
		htmxRes := httptest.NewRecorder()
		router.ServeHTTP(htmxRes, htmxReq)
		if htmxRes.Code != http.StatusUnauthorized || htmxRes.Header().Get("HX-Redirect") != "/login" {
			t.Fatalf("%s %s unauthenticated HTMX = (%d, %q), want (401, /login)", tc.method, tc.path, htmxRes.Code, htmxRes.Header().Get("HX-Redirect"))
		}
	}
}
