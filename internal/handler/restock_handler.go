package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"

	"sim-tcb/internal/auth"
	"sim-tcb/internal/domain"
	"sim-tcb/internal/service"
	"sim-tcb/internal/ui/pages"
)

const (
	restockContentID      = "restock-content"
	restockPlansContentID = "restock-plans-content"
	restockModalID        = "modal-root"
	restockFlashKey       = "restock_flash"
)

type restockService interface {
	ListRecommendations(context.Context, string) ([]service.RestockRecommendation, error)
	ListActiveSuppliers(context.Context) ([]service.Supplier, error)
	CreatePlan(context.Context, service.CreateRestockPlanInput) (service.RestockPlanDetail, error)
	ListPlans(context.Context, string) ([]service.RestockPlanSummary, error)
	GetPlan(context.Context, int32) (service.RestockPlanDetail, error)
	TransitionToOrdered(context.Context, int32) (service.RestockPlanSummary, error)
	DeleteDraft(context.Context, int32) error
	ReceivePlan(context.Context, int32, service.ReceiveRestockPlanInput) (service.RestockPlanDetail, error)
}

// RestockHandler serves Screens 4 and 5 (/restock, /restock/rencana, receiving).
type RestockHandler struct {
	service  restockService
	sessions *scs.SessionManager
}

// NewRestockHandler constructs a RestockHandler backed by restock and sessions.
func NewRestockHandler(restock restockService, sessions *scs.SessionManager) *RestockHandler {
	return &RestockHandler{service: restock, sessions: sessions}
}

// RegisterRoutes mounts all DSS restock recommendation, plan lifecycle, and receiving routes onto r.
func (h *RestockHandler) RegisterRoutes(r chi.Router) {
	r.Group(func(rr chi.Router) {
		rr.Use(masterNoStore)
		rr.Get("/restock", h.ListRecommendations)
		rr.Post("/restock/pratinjau", h.PreviewSelection)
		rr.Post("/restock/pilih-semua", h.ToggleSelectAll)
		rr.Post("/restock/rencana", h.CreatePlan)

		rr.Get("/restock/rencana", h.ListPlans)
		rr.Get("/restock/rencana/{id}", h.ShowPlanDetail)
		rr.Post("/restock/rencana/{id}/status", h.UpdatePlanStatus)
		rr.Get("/restock/rencana/{id}/hapus", h.ShowDeleteDraft)
		rr.Delete("/restock/rencana/{id}", h.DeleteDraft)
		rr.Get("/restock/rencana/{id}/terima", h.ShowReceiveModal)
		rr.Post("/restock/rencana/{id}/terima", h.ReceivePlan)
	})
}

// ListRecommendations renders Screen 4 (/restock) or its #restock-content HTMX fragment.
func (h *RestockHandler) ListRecommendations(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "HX-Request, HX-Target, HX-History-Restore-Request")
	channel := normalizeMasterChannel(r.URL.Query().Get("jalur"))

	view, status := h.buildRecommendationsView(r.Context(), channel, nil)
	if isFragmentTarget(r, restockContentID) {
		if status != http.StatusOK {
			w.Header().Set("X-Item-Error", "true")
		}
		Render(w, r, status, pages.RestockContent(view))
		return
	}

	view.Flash = h.sessions.PopString(r.Context(), restockFlashKey)
	Render(w, r, status, pages.RestockPage(view))
}

// PreviewSelection recalculates line subtotals and the sticky summary bar via HTMX OOB swaps.
func (h *RestockHandler) PreviewSelection(w http.ResponseWriter, r *http.Request) {
	if !parseMasterForm(w, r) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	channel := normalizeMasterChannel(r.PostForm.Get("jalur"))
	view, status := h.buildRecommendationsView(r.Context(), channel, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}

	lines := make([]pages.RestockPreviewLine, 0, len(view.Items))
	for _, row := range view.Items {
		lines = append(lines, pages.RestockPreviewLine{
			ItemID:             row.ItemID,
			SubtotalHundredths: row.SubtotalHundredths,
		})
	}
	Render(w, r, http.StatusOK, pages.RestockPreviewOOB(view.SelectedCount, view.ResolvedChannel, view.TotalHundredths, view.AllSelected, lines))
}

// ToggleSelectAll selects or clears all recommendation rows while preserving user-entered quantities and suppliers.
func (h *RestockHandler) ToggleSelectAll(w http.ResponseWriter, r *http.Request) {
	if !parseMasterForm(w, r) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	channel := normalizeMasterChannel(r.PostForm.Get("jalur"))
	view, status := h.buildRecommendationsView(r.Context(), channel, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}

	selectAll := parseSelectAllToggle(r) && len(view.Items) > 0
	view.AllSelected = selectAll
	for i := range view.Items {
		view.Items[i].Selected = selectAll
	}
	recalculateRestockView(&view)

	lines := make([]pages.RestockPreviewLine, 0, len(view.Items))
	for _, row := range view.Items {
		lines = append(lines, pages.RestockPreviewLine{
			ItemID:             row.ItemID,
			SubtotalHundredths: row.SubtotalHundredths,
		})
	}

	Render(w, r, http.StatusOK, restockChecklistAndOOB(view, lines))
}

func parseSelectAllToggle(r *http.Request) bool {
	switch strings.TrimSpace(r.PostForm.Get("select_all_source")) {
	case "mobile":
		return r.PostForm.Get("select_all_mobile") == "1"
	case "desktop":
		return r.PostForm.Get("select_all_desktop") == "1"
	default:
		return r.PostForm.Get("select_all") == "1"
	}
}

// CreatePlan handles saving a new restock plan as Draf, Dipesan, or Draf + PDF redirect.
func (h *RestockHandler) CreatePlan(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := auth.OwnerID(r.Context(), h.sessions)
	if !ok {
		redirectUnauthenticated(w, r)
		return
	}
	if !parseMasterForm(w, r) {
		view, _ := h.buildRecommendationsView(r.Context(), "", nil)
		view.Error = "Data formulir tidak dapat dibaca."
		renderRestockFormError(w, r, http.StatusBadRequest, view)
		return
	}

	channelFilter := normalizeMasterChannel(r.PostForm.Get("jalur"))
	action := strings.TrimSpace(r.PostForm.Get("action"))
	initialStatus := "Draf"
	if action == "simpan_dipesan" {
		initialStatus = "Dipesan"
	}

	selectedIDs := parseSelectedItemIDs(r.PostForm["selected_ids"])
	items := make([]service.CreateRestockItemInput, 0, len(selectedIDs))
	var qtyParseErr error
	for _, id := range selectedIDs {
		qty, err := parsePositiveFormInt32(r.PostForm.Get("qty_" + restockIDString(id)))
		if err != nil {
			qtyParseErr = &service.ValidationError{Message: domain.ErrInvalidOrderQty.Error()}
			break
		}
		supID, _ := parseOptionalPositiveInt32(r.PostForm.Get("supplier_" + restockIDString(id)))
		items = append(items, service.CreateRestockItemInput{
			ItemID:     id,
			Quantity:   qty,
			SupplierID: supID,
		})
	}

	var detail service.RestockPlanDetail
	err := qtyParseErr
	if err == nil {
		detail, err = h.service.CreatePlan(r.Context(), service.CreateRestockPlanInput{
			OwnerID:         ownerID,
			Items:           items,
			ChannelOverride: r.PostForm.Get("jalur_belanja"),
			InitialStatus:   initialStatus,
			Note:            r.PostForm.Get("catatan"),
		})
	}
	if err != nil {
		status, message := mapRestockError(err)
		view, _ := h.buildRecommendationsView(r.Context(), channelFilter, r)
		view.Error = message
		renderRestockFormError(w, r, status, view)
		return
	}

	toastMsg := "Rencana restock " + detail.Summary.DocumentNumber + " berhasil disimpan."
	if initialStatus == "Dipesan" {
		toastMsg = "Rencana restock " + detail.Summary.DocumentNumber + " berhasil disimpan dan ditandai Dipesan."
	}
	h.sessions.Put(r.Context(), restockFlashKey, toastMsg)

	dest := "/restock/rencana/" + restockIDString(detail.Summary.ID)
	if action == "simpan_dan_pdf" {
		dest = "/laporan/restock/" + restockIDString(detail.Summary.ID) + "/pdf"
	}
	redirectSuccess(w, r, dest)
}

// ListPlans renders Screen 5 (/restock/rencana) or its #restock-plans-content HTMX fragment.
func (h *RestockHandler) ListPlans(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "HX-Request, HX-Target, HX-History-Restore-Request")
	statusFilter := service.NormalizePlanStatusFilter(r.URL.Query().Get("status"))

	view := pages.RestockPlansView{StatusFilter: statusFilter}
	httpStatus := http.StatusOK
	plans, err := h.service.ListPlans(r.Context(), statusFilter)
	if err != nil {
		httpStatus, view.Error = mapRestockError(err)
	} else {
		view.Plans = make([]pages.RestockPlanSummaryRow, 0, len(plans))
		for _, plan := range plans {
			view.Plans = append(view.Plans, toRestockPlanSummaryRow(plan))
		}
	}

	if isFragmentTarget(r, restockPlansContentID) {
		if httpStatus != http.StatusOK {
			w.Header().Set("X-Item-Error", "true")
		}
		Render(w, r, httpStatus, pages.RestockPlansContent(view))
		return
	}

	view.Flash = h.sessions.PopString(r.Context(), restockFlashKey)
	Render(w, r, httpStatus, pages.RestockPlansPage(view))
}

// ShowPlanDetail renders Screen 5 (/restock/rencana/{id}).
func (h *RestockHandler) ShowPlanDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := parseMasterID(r)
	if !ok {
		h.renderPlanNotFound(w, r)
		return
	}
	detail, err := h.service.GetPlan(r.Context(), id)
	if err != nil {
		status, message := mapRestockError(err)
		if status == http.StatusNotFound {
			h.renderPlanNotFound(w, r)
			return
		}
		Render(w, r, status, pages.RestockActionError(message, "/restock/rencana", false))
		return
	}

	view := toRestockPlanDetailView(detail)
	view.Flash = h.sessions.PopString(r.Context(), restockFlashKey)
	Render(w, r, http.StatusOK, pages.RestockPlanDetailPage(view))
}

// UpdatePlanStatus transitions Draf -> Dipesan or deletes a Draf plan.
func (h *RestockHandler) UpdatePlanStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := parseMasterID(r)
	if !ok {
		h.renderPlanNotFound(w, r)
		return
	}
	if !parseMasterForm(w, r) {
		Render(w, r, http.StatusBadRequest, pages.RestockActionError("Data formulir tidak dapat dibaca.", "/restock/rencana", IsHTMX(r)))
		return
	}

	action := strings.TrimSpace(r.PostForm.Get("action"))
	if action == "hapus_draf" {
		h.performDeleteDraft(w, r, id)
		return
	}

	summary, err := h.service.TransitionToOrdered(r.Context(), id)
	if err != nil {
		status, message := mapRestockError(err)
		if status == http.StatusNotFound {
			h.renderPlanNotFound(w, r)
			return
		}
		detail, loadErr := h.service.GetPlan(r.Context(), id)
		if loadErr != nil {
			Render(w, r, status, pages.RestockActionError(message, "/restock/rencana", IsHTMX(r)))
			return
		}
		view := toRestockPlanDetailView(detail)
		view.Error = message
		Render(w, r, status, pages.RestockPlanDetailPage(view))
		return
	}

	h.sessions.Put(r.Context(), restockFlashKey, "Rencana "+summary.DocumentNumber+" ditandai sebagai Dipesan.")
	redirectSuccess(w, r, "/restock/rencana/"+restockIDString(id))
}

// ShowDeleteDraft renders the accessible confirmation dialog before deleting a Draf plan.
func (h *RestockHandler) ShowDeleteDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := parseMasterID(r)
	if !ok {
		h.renderPlanModalError(w, r, "/restock/rencana", service.ErrRestockPlanNotFound)
		return
	}
	detail, err := h.service.GetPlan(r.Context(), id)
	if err != nil {
		h.renderPlanModalError(w, r, "/restock/rencana", err)
		return
	}
	view := pages.RestockDeleteDraftView{
		PlanID:         detail.Summary.ID,
		DocumentNumber: detail.Summary.DocumentNumber,
		ReturnURL:      "/restock/rencana/" + restockIDString(id),
	}
	if detail.Summary.Status != "Draf" {
		view.Error = "Hanya rencana berstatus Draf yang dapat dihapus."
	}
	w.Header().Add("Vary", "HX-Request")
	Render(w, r, http.StatusOK, pages.RestockDeleteDraftModal(view, IsHTMX(r)))
}

// DeleteDraft handles DELETE /restock/rencana/{id}.
func (h *RestockHandler) DeleteDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := parseMasterID(r)
	if !ok {
		h.renderPlanModalError(w, r, "/restock/rencana", service.ErrRestockPlanNotFound)
		return
	}
	h.performDeleteDraft(w, r, id)
}

// ShowReceiveModal opens the Restock Receiving Confirmation modal (GET /restock/rencana/{id}/terima).
func (h *RestockHandler) ShowReceiveModal(w http.ResponseWriter, r *http.Request) {
	id, ok := parseMasterID(r)
	if !ok {
		h.renderPlanModalError(w, r, "/restock/rencana", service.ErrRestockPlanNotFound)
		return
	}
	detail, err := h.service.GetPlan(r.Context(), id)
	if err != nil {
		h.renderPlanModalError(w, r, "/restock/rencana", err)
		return
	}

	view := buildReceiveModalView(detail, nil)
	if detail.Summary.Status == "Selesai" {
		view.Error = "Rencana restock ini sudah diterima sebelumnya."
	} else if detail.Summary.Status != "Dipesan" {
		view.Error = "Hanya rencana berstatus Dipesan yang dapat dikonfirmasi penerimaannya."
	}
	w.Header().Add("Vary", "HX-Request")
	Render(w, r, http.StatusOK, pages.RestockReceiveModal(view, IsHTMX(r)))
}

// ReceivePlan processes goods receiving atomically and transitions the plan to Selesai.
func (h *RestockHandler) ReceivePlan(w http.ResponseWriter, r *http.Request) {
	ownerID, ok := auth.OwnerID(r.Context(), h.sessions)
	if !ok {
		redirectUnauthenticated(w, r)
		return
	}
	id, ok := parseMasterID(r)
	if !ok {
		h.renderPlanModalError(w, r, "/restock/rencana", service.ErrRestockPlanNotFound)
		return
	}
	if !parseMasterForm(w, r) {
		h.renderPlanModalError(w, r, "/restock/rencana/"+restockIDString(id), &service.ValidationError{Message: "Data formulir tidak dapat dibaca."})
		return
	}

	detail, err := h.service.GetPlan(r.Context(), id)
	if err != nil {
		h.renderPlanModalError(w, r, "/restock/rencana", err)
		return
	}

	receiveItems := make([]service.ReceiveRestockItemInput, 0, len(detail.Lines))
	var qtyErr error
	for _, line := range detail.Lines {
		rawQty := strings.TrimSpace(r.PostForm.Get("qty_" + restockIDString(line.ItemID)))
		qty, err := parseNonNegativeFormInt32(rawQty)
		if err != nil {
			qtyErr = &service.ValidationError{Message: "Jumlah diterima harus berupa bilangan bulat nol atau lebih."}
			break
		}
		receiveItems = append(receiveItems, service.ReceiveRestockItemInput{
			ItemID:          line.ItemID,
			ReceivedQty:     qty,
			UpdatedBuyPrice: r.PostForm.Get("price_" + restockIDString(line.ItemID)),
		})
	}

	var updated service.RestockPlanDetail
	err = qtyErr
	if err == nil {
		updated, err = h.service.ReceivePlan(r.Context(), id, service.ReceiveRestockPlanInput{
			OwnerID: ownerID,
			Items:   receiveItems,
			Note:    r.PostForm.Get("catatan"),
		})
	}
	if err != nil {
		status, message := mapRestockError(err)
		if status == http.StatusNotFound {
			h.renderPlanModalError(w, r, "/restock/rencana", err)
			return
		}
		view := buildReceiveModalView(detail, r)
		view.Error = message
		renderRestockModalFailure(w, r, status, message, pages.RestockReceiveModal(view, IsHTMX(r)))
		return
	}

	h.sessions.Put(r.Context(), restockFlashKey, "Penerimaan restock "+updated.Summary.DocumentNumber+" berhasil dicatat.")
	redirectSuccess(w, r, "/restock/rencana/"+restockIDString(id))
}

func (h *RestockHandler) performDeleteDraft(w http.ResponseWriter, r *http.Request, id int32) {
	returnURL := "/restock/rencana/" + restockIDString(id)
	if err := h.service.DeleteDraft(r.Context(), id); err != nil {
		status, message := mapRestockError(err)
		if status == http.StatusUnprocessableEntity {
			detail, loadErr := h.service.GetPlan(r.Context(), id)
			if loadErr != nil {
				h.renderPlanModalError(w, r, "/restock/rencana", loadErr)
				return
			}
			view := pages.RestockDeleteDraftView{
				PlanID:         detail.Summary.ID,
				DocumentNumber: detail.Summary.DocumentNumber,
				Error:          message,
				ReturnURL:      returnURL,
			}
			renderRestockModalFailure(w, r, status, message, pages.RestockDeleteDraftModal(view, IsHTMX(r)))
			return
		}
		h.renderPlanModalError(w, r, "/restock/rencana", err)
		return
	}

	h.sessions.Put(r.Context(), restockFlashKey, "Draf rencana restock berhasil dihapus.")
	redirectSuccess(w, r, "/restock/rencana")
}

func (h *RestockHandler) buildRecommendationsView(ctx context.Context, channelFilter string, formReq *http.Request) (pages.RestockView, int) {
	view := pages.RestockView{ChannelFilter: channelFilter}

	recs, err := h.service.ListRecommendations(ctx, channelFilter)
	if err != nil {
		status, msg := mapRestockError(err)
		view.Error = msg
		return view, status
	}
	suppliers, err := h.service.ListActiveSuppliers(ctx)
	if err != nil {
		status, msg := mapRestockError(err)
		view.Error = msg
		return view, status
	}

	supplierChannelByID := make(map[int32]string, len(suppliers))
	view.Suppliers = make([]pages.RestockOption, 0, len(suppliers))
	for _, sup := range suppliers {
		supplierChannelByID[sup.ID] = sup.Channel
		view.Suppliers = append(view.Suppliers, pages.RestockOption{
			ID:      sup.ID,
			Name:    sup.Name,
			Channel: sup.Channel,
		})
	}

	var selectedMap map[int32]struct{}
	if formReq != nil {
		selectedMap = make(map[int32]struct{})
		for _, id := range parseSelectedItemIDs(formReq.PostForm["selected_ids"]) {
			selectedMap[id] = struct{}{}
		}
		view.Note = formReq.PostForm.Get("catatan")
		view.PlanChannel = formReq.PostForm.Get("jalur_belanja")
	}

	view.TotalCritical = len(recs)
	view.Items = make([]pages.RestockItemRow, 0, len(recs))
	allSelected := len(recs) > 0

	for _, rec := range recs {
		selected := true
		qty := rec.SuggestedQty
		supplierID := rec.DefaultSupplierID

		if formReq != nil {
			_, selected = selectedMap[rec.ItemID]
			if rawQty, exists := formReq.PostForm["qty_"+restockIDString(rec.ItemID)]; exists && len(rawQty) > 0 {
				if parsedQty, err := parsePositiveFormInt32(rawQty[0]); err == nil {
					qty = parsedQty
				} else {
					qty = 0
				}
			}
			if rawSup, exists := formReq.PostForm["supplier_"+restockIDString(rec.ItemID)]; exists && len(rawSup) > 0 {
				if parsedSup, ok := parseOptionalPositiveInt32(rawSup[0]); ok {
					if _, valid := supplierChannelByID[parsedSup]; valid {
						supplierID = parsedSup
					} else {
						supplierID = 0
					}
				} else {
					supplierID = 0
				}
			}
		}

		if !selected {
			allSelected = false
		}

		subtotal := int64(0)
		if qty > 0 {
			if s, err := domain.RestockLineSubtotal(qty, rec.BuyPriceHundredths); err == nil {
				subtotal = s
			}
		}

		view.Items = append(view.Items, pages.RestockItemRow{
			ItemID:             rec.ItemID,
			Name:               rec.Name,
			Brand:              rec.Brand,
			Specification:      rec.Specification,
			CategoryName:       rec.CategoryName,
			Unit:               rec.Unit,
			Status:             rec.Status,
			Stock:              rec.Stock,
			MinimumStock:       rec.MinimumStock,
			TargetStock:        rec.TargetStock,
			BuyPriceHundredths: rec.BuyPriceHundredths,
			SubtotalHundredths: subtotal,
			Selected:           selected,
			Quantity:           qty,
			SupplierID:         supplierID,
		})
	}

	view.AllSelected = allSelected
	recalculateRestockView(&view)
	return view, http.StatusOK
}

func recalculateRestockView(view *pages.RestockView) {
	supplierChannels := make(map[int32]string, len(view.Suppliers))
	for _, sup := range view.Suppliers {
		supplierChannels[sup.ID] = sup.Channel
	}

	var selectedCount int
	var selectedSubtotals []int64
	var selectedChannels []domain.ProcurementChannel

	for i := range view.Items {
		row := &view.Items[i]
		if row.Quantity > 0 {
			if s, err := domain.RestockLineSubtotal(row.Quantity, row.BuyPriceHundredths); err == nil {
				row.SubtotalHundredths = s
			} else {
				row.SubtotalHundredths = 0
			}
		} else {
			row.SubtotalHundredths = 0
		}

		if row.Selected {
			selectedCount++
			selectedSubtotals = append(selectedSubtotals, row.SubtotalHundredths)
			selectedChannels = append(selectedChannels, domain.ProcurementChannel(supplierChannels[row.SupplierID]))
		}
	}

	view.SelectedCount = selectedCount
	if selectedCount == 0 {
		view.TotalHundredths = 0
		view.ResolvedChannel = ""
		return
	}

	if total, err := domain.RestockPlanTotal(selectedSubtotals); err == nil {
		view.TotalHundredths = total
	}
	if ch, err := domain.ResolvePlanChannel(selectedChannels); err == nil {
		view.ResolvedChannel = string(ch)
	}
}

func restockChecklistAndOOB(v pages.RestockView, lines []pages.RestockPreviewLine) templ.Component {
	return templ.Join(
		pages.RestockChecklistTable(v),
		pages.RestockPreviewOOB(v.SelectedCount, v.ResolvedChannel, v.TotalHundredths, v.AllSelected, lines),
	)
}

func (h *RestockHandler) renderPlanNotFound(w http.ResponseWriter, r *http.Request) {
	Render(w, r, http.StatusNotFound, pages.RestockActionError("Rencana restock tidak ditemukan.", "/restock/rencana", IsHTMX(r)))
}

func (h *RestockHandler) renderPlanModalError(w http.ResponseWriter, r *http.Request, returnURL string, err error) {
	status, message := mapRestockError(err)
	renderRestockModalFailure(w, r, status, message, pages.RestockActionError(message, returnURL, IsHTMX(r)))
}

func renderRestockFormError(w http.ResponseWriter, r *http.Request, status int, view pages.RestockView) {
	w.Header().Add("Vary", "HX-Request")
	if IsHTMX(r) {
		w.Header().Set("X-Item-Error", "true")
		w.Header().Set("HX-Retarget", "#"+restockContentID)
		w.Header().Set("HX-Reswap", "outerHTML")
		Render(w, r, status, pages.RestockContent(view))
		return
	}
	Render(w, r, status, pages.RestockPage(view))
}

func renderRestockModalFailure(w http.ResponseWriter, r *http.Request, status int, message string, view templ.Component) {
	w.Header().Add("Vary", "HX-Request")
	if IsHTMX(r) {
		w.Header().Set("X-Item-Error", "true")
		w.Header().Set("HX-Retarget", "#"+restockModalID)
		w.Header().Set("HX-Reswap", "innerHTML")
		if r.Method != http.MethodGet && status != http.StatusUnprocessableEntity {
			TriggerError(w, message)
		}
	}
	Render(w, r, status, view)
}

func mapRestockError(err error) (int, string) {
	switch {
	case errors.Is(err, service.ErrRestockPlanNotFound):
		return http.StatusNotFound, "Rencana restock tidak ditemukan."
	case errors.Is(err, service.ErrRestockPlanAlreadyCompleted):
		return http.StatusUnprocessableEntity, "Rencana restock ini sudah diterima sebelumnya."
	case errors.Is(err, service.ErrRestockPlanNotDraft):
		return http.StatusUnprocessableEntity, "Hanya rencana berstatus Draf yang dapat diubah atau dihapus."
	case errors.Is(err, service.ErrRestockPlanNotOrdered):
		return http.StatusUnprocessableEntity, "Hanya rencana berstatus Dipesan yang dapat dikonfirmasi penerimaannya."
	case errors.Is(err, service.ErrItemNotFound):
		return http.StatusNotFound, "Barang tidak ditemukan."
	}
	var validationErr *service.ValidationError
	if errors.As(err, &validationErr) {
		return http.StatusUnprocessableEntity, validationErr.Message
	}
	slog.Error("restock request failed", "error", err)
	return http.StatusInternalServerError, "Terjadi kesalahan sistem. Coba lagi."
}

func toRestockPlanSummaryRow(plan service.RestockPlanSummary) pages.RestockPlanSummaryRow {
	return pages.RestockPlanSummaryRow{
		ID:                       plan.ID,
		DocumentNumber:           plan.DocumentNumber,
		CreatedAtText:            domain.FormatWIBDateTime(plan.CreatedAt),
		Channel:                  plan.Channel,
		Status:                   plan.Status,
		EstimatedTotalHundredths: plan.EstimatedTotalHundredths,
		Note:                     plan.Note,
		ItemCount:                plan.ItemCount,
		TotalQuantity:            plan.TotalQuantity,
	}
}

func toRestockPlanDetailView(detail service.RestockPlanDetail) pages.RestockPlanDetailView {
	lines := make([]pages.RestockPlanLineRow, 0, len(detail.Lines))
	for _, line := range detail.Lines {
		lines = append(lines, pages.RestockPlanLineRow{
			DetailID:                      line.DetailID,
			ItemID:                        line.ItemID,
			ItemName:                      line.ItemName,
			Brand:                         line.Brand,
			Specification:                 line.Specification,
			CategoryName:                  line.CategoryName,
			Unit:                          line.Unit,
			SupplierName:                  line.SupplierName,
			SupplierChannel:               line.SupplierChannel,
			CheckedStock:                  line.CheckedStock,
			CurrentStock:                  line.CurrentStock,
			MinimumStock:                  line.MinimumStock,
			Quantity:                      line.Quantity,
			UnitPriceHundredths:           line.UnitPriceHundredths,
			CurrentItemBuyPriceHundredths: line.CurrentItemBuyPriceHundredths,
			SubtotalHundredths:            line.SubtotalHundredths,
			ItemActive:                    line.ItemActive,
		})
	}
	return pages.RestockPlanDetailView{
		Summary: toRestockPlanSummaryRow(detail.Summary),
		Lines:   lines,
	}
}

func buildReceiveModalView(detail service.RestockPlanDetail, formReq *http.Request) pages.RestockReceiveModalView {
	view := pages.RestockReceiveModalView{
		PlanID:         detail.Summary.ID,
		DocumentNumber: detail.Summary.DocumentNumber,
		ReturnURL:      "/restock/rencana/" + restockIDString(detail.Summary.ID),
		Lines:          make([]pages.RestockReceiveLineForm, 0, len(detail.Lines)),
	}
	if formReq != nil {
		view.Note = formReq.PostForm.Get("catatan")
	}

	for _, line := range detail.Lines {
		qtyText := restockIDString(line.Quantity)
		priceText := domain.FormatRupiahInputHundredths(line.CurrentItemBuyPriceHundredths)
		if formReq != nil {
			if rawQty, exists := formReq.PostForm["qty_"+restockIDString(line.ItemID)]; exists && len(rawQty) > 0 {
				qtyText = rawQty[0]
			}
			if rawPrice, exists := formReq.PostForm["price_"+restockIDString(line.ItemID)]; exists && len(rawPrice) > 0 {
				priceText = rawPrice[0]
			}
		}

		view.Lines = append(view.Lines, pages.RestockReceiveLineForm{
			ItemID:        line.ItemID,
			ItemName:      line.ItemName,
			Specification: line.Specification,
			Unit:          line.Unit,
			PlannedQty:    line.Quantity,
			CurrentStock:  line.CurrentStock,
			ReceivedQty:   qtyText,
			BuyPriceInput: priceText,
		})
	}
	return view
}

func parseSelectedItemIDs(raw []string) []int32 {
	seen := make(map[int32]struct{}, len(raw))
	ids := make([]int32, 0, len(raw))
	for _, entry := range raw {
		id, ok := parseOptionalPositiveInt32(entry)
		if !ok {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func parsePositiveFormInt32(raw string) (int32, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
	if err != nil || value <= 0 {
		return 0, errors.New("must be positive integer")
	}
	return int32(value), nil
}

func parseNonNegativeFormInt32(raw string) (int32, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
	if err != nil || value < 0 {
		return 0, errors.New("must be non-negative integer")
	}
	return int32(value), nil
}

func parseOptionalPositiveInt32(raw string) (int32, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	value, err := strconv.ParseInt(trimmed, 10, 32)
	if err != nil || value <= 0 {
		return 0, false
	}
	return int32(value), true
}

func isFragmentTarget(r *http.Request, targetID string) bool {
	target := strings.TrimPrefix(r.Header.Get("HX-Target"), "#")
	return IsHTMX(r) && target == targetID && r.Header.Get("HX-History-Restore-Request") != "true"
}

func redirectUnauthenticated(w http.ResponseWriter, r *http.Request) {
	if IsHTMX(r) {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func redirectSuccess(w http.ResponseWriter, r *http.Request, destination string) {
	if IsHTMX(r) {
		w.Header().Set("HX-Redirect", destination)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

func restockIDString(id int32) string {
	return strconv.FormatInt(int64(id), 10)
}
