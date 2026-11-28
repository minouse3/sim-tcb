package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"

	"sim-tcb/internal/auth"
	"sim-tcb/internal/service"
	"sim-tcb/internal/ui/pages"
)

const (
	itemResultsID = "barang-table-container"
	itemModalID   = "modal-root"
	itemFlashKey  = "inventory_flash"
)

type inventoryService interface {
	List(context.Context, service.ItemFilter) (service.ItemList, error)
	Get(context.Context, int32) (service.Item, error)
	Options(context.Context) (service.ItemOptions, error)
	Create(context.Context, service.ItemInput) error
	Update(context.Context, int32, int32, service.ItemInput) error
	Deactivate(context.Context, int32) error
	QuickUpdate(context.Context, int32, int32, service.QuickUpdateInput) error
	History(context.Context, int32) ([]service.ItemHistoryEntry, error)
}

type ItemHandler struct {
	service  inventoryService
	sessions *scs.SessionManager
}

func NewItemHandler(items inventoryService, sessions *scs.SessionManager) *ItemHandler {
	return &ItemHandler{service: items, sessions: sessions}
}

func inventoryNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (h *ItemHandler) List(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "HX-Request, HX-Target, HX-History-Restore-Request")
	filter := itemFilter(r.URL.Query())
	partial := isItemResultsRequest(r)
	view, status := h.listView(r.Context(), filter, !partial)
	if partial {
		if status != http.StatusOK {
			w.Header().Set("X-Item-Error", "true")
		}
		Render(w, r, status, pages.ItemsResults(view))
		return
	}

	view.Flash = h.sessions.PopString(r.Context(), itemFlashKey)
	Render(w, r, status, pages.ItemsPage(view))
}

func (h *ItemHandler) ShowForm(w http.ResponseWriter, r *http.Request) {
	returnURL := itemReturnURL(r)
	view := pages.ItemFormView{ReturnURL: returnURL, Unit: "pcs", Stock: "0", Minimum: "0", Target: "1"}
	if chi.URLParam(r, "id") != "" {
		item, ok := h.loadItem(w, r, returnURL, false)
		if !ok {
			return
		}
		view = itemFormView(item, returnURL)
	}
	if err := h.loadItemOptions(r.Context(), &view); err != nil {
		h.renderActionError(w, r, returnURL, err)
		return
	}

	w.Header().Add("Vary", "HX-Request")
	Render(w, r, http.StatusOK, pages.ItemForm(view, IsHTMX(r)))
}

func (h *ItemHandler) Save(w http.ResponseWriter, r *http.Request) {
	returnURL := itemReturnURL(r)
	id := int32(0)
	if chi.URLParam(r, "id") != "" {
		var ok bool
		id, ok = itemID(r)
		if !ok {
			h.renderActionError(w, r, returnURL, service.ErrItemNotFound)
			return
		}
	}
	ownerID, ok := auth.OwnerID(r.Context(), h.sessions)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if !parseItemForm(w, r) {
		h.renderBadForm(w, r, returnURL)
		return
	}

	view := pages.ItemFormView{
		ID: id, ReturnURL: returnURL,
		Name: r.PostForm.Get("nama_barang"), Brand: r.PostForm.Get("merek"),
		Spec: r.PostForm.Get("spesifikasi_teknis"), Unit: r.PostForm.Get("satuan"),
		Category: r.PostForm.Get("id_kategori"), Supplier: r.PostForm.Get("id_pemasok_utama"),
		BuyPrice: r.PostForm.Get("harga_beli"), SellPrice: r.PostForm.Get("harga_jual"),
		Stock: r.PostForm.Get("stok_terkini"), Minimum: r.PostForm.Get("stok_minimum"), Target: r.PostForm.Get("stok_target"),
	}
	input, err := itemInput(view)
	if err == nil {
		if id == 0 {
			err = h.service.Create(r.Context(), input)
		} else {
			err = h.service.Update(r.Context(), id, ownerID, input)
		}
	}
	if err != nil {
		status, message := itemError(err)
		if status == http.StatusNotFound {
			h.renderActionError(w, r, returnURL, err)
			return
		}
		view.Error = message
		if optionsErr := h.loadItemOptions(r.Context(), &view); optionsErr != nil {
			h.renderActionError(w, r, returnURL, optionsErr)
			return
		}

		renderItemActionFailure(w, r, status, message, pages.ItemForm(view, IsHTMX(r)))
		return
	}

	message := "Barang berhasil ditambahkan."
	if id != 0 {
		message = "Barang berhasil diperbarui."
	}
	h.finishMutation(w, r, returnURL, message)
}

func (h *ItemHandler) ShowDeactivate(w http.ResponseWriter, r *http.Request) {
	returnURL := itemReturnURL(r)
	item, ok := h.loadItem(w, r, returnURL, false)
	if !ok {
		return
	}
	view := pages.ItemDeactivateView{Item: itemRow(item), ReturnURL: returnURL}
	w.Header().Add("Vary", "HX-Request")
	Render(w, r, http.StatusOK, pages.ItemDeactivate(view, IsHTMX(r)))
}

func (h *ItemHandler) Deactivate(w http.ResponseWriter, r *http.Request) {
	returnURL := itemReturnURL(r)
	id, ok := itemID(r)
	if !ok {
		h.renderActionError(w, r, returnURL, service.ErrItemNotFound)
		return
	}
	if err := h.service.Deactivate(r.Context(), id); err != nil {
		h.renderActionError(w, r, returnURL, err)
		return
	}
	h.finishMutation(w, r, returnURL, "Barang berhasil dinonaktifkan.")
}

func (h *ItemHandler) ShowQuickUpdate(w http.ResponseWriter, r *http.Request) {
	returnURL := itemReturnURL(r)
	item, ok := h.loadItem(w, r, returnURL, false)
	if !ok {
		return
	}
	view := pages.QuickUpdateView{
		Item: itemRow(item), Stock: fmtInt32(item.Stock), UpdateType: "Pengecekan Fisik", ReturnURL: returnURL,
	}
	w.Header().Add("Vary", "HX-Request")
	Render(w, r, http.StatusOK, pages.QuickUpdate(view, IsHTMX(r)))
}

func (h *ItemHandler) QuickUpdate(w http.ResponseWriter, r *http.Request) {
	returnURL := itemReturnURL(r)
	id, ok := itemID(r)
	if !ok {
		h.renderActionError(w, r, returnURL, service.ErrItemNotFound)
		return
	}
	ownerID, ok := auth.OwnerID(r.Context(), h.sessions)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if !parseItemForm(w, r) {
		h.renderBadForm(w, r, returnURL)
		return
	}
	view := pages.QuickUpdateView{
		ReturnURL: returnURL, Stock: r.PostForm.Get("stok_terkini"), UpdateType: r.PostForm.Get("jenis_pembaruan"),
		BuyPrice: r.PostForm.Get("harga_beli_terbaru"), Note: r.PostForm.Get("catatan"),
	}
	stock, err := requiredItemInt(view.Stock, "Stok terkini")
	if err == nil {
		err = h.service.QuickUpdate(r.Context(), id, ownerID, service.QuickUpdateInput{
			Stock: stock, Kind: view.UpdateType, BuyPrice: view.BuyPrice, Note: view.Note,
		})
	}
	if err != nil {
		if errors.Is(err, service.ErrItemNotFound) {
			h.renderActionError(w, r, returnURL, err)
			return
		}
		item, ok := h.loadItem(w, r, returnURL, false)
		if !ok {
			return
		}
		view.Item = itemRow(item)
		status, message := itemError(err)
		view.Error = message
		renderItemActionFailure(w, r, status, message, pages.QuickUpdate(view, IsHTMX(r)))
		return
	}
	h.finishMutation(w, r, returnURL, "Stok berhasil diperbarui.")
}

func (h *ItemHandler) History(w http.ResponseWriter, r *http.Request) {
	returnURL := itemReturnURL(r)
	item, ok := h.loadItem(w, r, returnURL, true)
	if !ok {
		return
	}
	w.Header().Add("Vary", "HX-Request")

	view := pages.ItemHistoryView{Item: itemRow(item), ReturnURL: returnURL}
	history, err := h.service.History(r.Context(), item.ID)
	if err != nil {
		status, message := itemError(err)
		view.Error = message
		if IsHTMX(r) {
			w.Header().Set("X-Item-Error", "true")
		}
		Render(w, r, status, pages.ItemHistory(view, IsHTMX(r)))
		return
	}
	view.Entries = make([]pages.ItemHistoryEntry, 0, len(history))
	for _, entry := range history {
		view.Entries = append(view.Entries, pages.ItemHistoryEntry{
			At: service.FormatWIBTimestamp(entry.UpdatedAt), Type: entry.Kind, BuyPrice: entry.BuyPrice,
			Note: entry.Note, Before: entry.PreviousStock, After: entry.NewStock,
		})
	}
	Render(w, r, http.StatusOK, pages.ItemHistory(view, IsHTMX(r)))
}

func (h *ItemHandler) finishMutation(w http.ResponseWriter, r *http.Request, returnURL, message string) {
	if IsHTMX(r) && returnURL != "/dasbor" {
		destination, _ := url.Parse(returnURL)
		filter := itemFilter(destination.Query())
		view, status := h.listView(r.Context(), filter, false)
		w.Header().Set("HX-Retarget", "#"+itemResultsID)
		w.Header().Set("HX-Reswap", "outerHTML")
		if status == http.StatusOK && filter.Page > view.Page {
			filter.Page = view.Page
			w.Header().Set("HX-Replace-Url", itemListURL(filter))
		}
		TriggerSuccess(w, message, true)
		Render(w, r, http.StatusOK, pages.ItemsResults(view))
		return
	}
	h.sessions.Put(r.Context(), itemFlashKey, message)
	if IsHTMX(r) {
		w.Header().Set("HX-Redirect", returnURL)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, returnURL, http.StatusSeeOther)
}

func (h *ItemHandler) listView(ctx context.Context, filter service.ItemFilter, includeCategories bool) (pages.ItemsView, int) {
	view := pages.ItemsView{
		Query: filter.Query, Status: filter.Status, Sort: filter.Sort, CategoryID: filter.CategoryID, Page: filter.Page,
	}
	if includeCategories {
		options, err := h.service.Options(ctx)
		if err != nil {
			status, message := itemError(err)
			view.Error = message
			return view, status
		}
		view.Categories = itemOptions(options.Categories)
	}

	list, err := h.service.List(ctx, filter)
	if err != nil {
		status, message := itemError(err)
		view.Error = message
		return view, status
	}
	view.Page, view.Total, view.HasNext = list.Page, list.Total, list.Page < list.TotalPages
	view.Items = make([]pages.ItemRow, 0, len(list.Items))
	for _, item := range list.Items {
		view.Items = append(view.Items, itemRow(item))
	}
	return view, http.StatusOK
}

func (h *ItemHandler) loadItem(w http.ResponseWriter, r *http.Request, returnURL string, includeInactive bool) (service.Item, bool) {
	id, ok := itemID(r)
	if !ok {
		h.renderActionError(w, r, returnURL, service.ErrItemNotFound)
		return service.Item{}, false
	}
	item, err := h.service.Get(r.Context(), id)
	if err != nil {
		h.renderActionError(w, r, returnURL, err)
		return service.Item{}, false
	}
	if !includeInactive && !item.Active {
		h.renderActionError(w, r, returnURL, service.ErrItemNotFound)
		return service.Item{}, false
	}
	return item, true
}

func (h *ItemHandler) loadItemOptions(ctx context.Context, view *pages.ItemFormView) error {
	options, err := h.service.Options(ctx)
	if err != nil {
		return err
	}
	view.Categories = itemOptions(options.Categories)
	view.Suppliers = itemOptions(options.Suppliers)

	selected, err := strconv.ParseInt(view.Supplier, 10, 32)
	if view.ID <= 0 || err != nil || selected <= 0 {
		return nil
	}
	for _, supplier := range options.Suppliers {
		if supplier.ID == int32(selected) {
			return nil
		}
	}
	item, err := h.service.Get(ctx, view.ID)
	if err != nil {
		return err
	}
	if item.SupplierID == int32(selected) {
		view.Suppliers = append(view.Suppliers, pages.ItemOption{
			ID: item.SupplierID, Name: item.SupplierName + " (nonaktif)",
		})
	}
	return nil
}

func (h *ItemHandler) renderActionError(w http.ResponseWriter, r *http.Request, returnURL string, err error) {
	status, message := itemError(err)
	renderItemActionFailure(w, r, status, message, pages.ItemActionError(message, returnURL, IsHTMX(r)))
}

func (h *ItemHandler) renderBadForm(w http.ResponseWriter, r *http.Request, returnURL string) {
	const message = "Data formulir tidak dapat dibaca."
	renderItemActionFailure(w, r, http.StatusBadRequest, message, pages.ItemActionError(message, returnURL, IsHTMX(r)))
}

func renderItemActionFailure(w http.ResponseWriter, r *http.Request, status int, message string, view templ.Component) {
	w.Header().Add("Vary", "HX-Request")
	if IsHTMX(r) {
		w.Header().Set("X-Item-Error", "true")
		w.Header().Set("HX-Retarget", "#"+itemModalID)
		w.Header().Set("HX-Reswap", "innerHTML")
		if r.Method != http.MethodGet && status != http.StatusUnprocessableEntity {
			TriggerError(w, message)
		}
	}
	Render(w, r, status, view)
}

func itemError(err error) (int, string) {
	if errors.Is(err, service.ErrItemNotFound) {
		return http.StatusNotFound, "Barang tidak ditemukan."
	}
	var validationError *service.ValidationError
	if errors.As(err, &validationError) {
		return http.StatusUnprocessableEntity, validationError.Message
	}
	slog.Error("inventory request failed", "error", err)
	return http.StatusInternalServerError, "Terjadi kesalahan sistem. Coba lagi."
}

func itemID(r *http.Request) (int32, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
	return int32(id), err == nil && id > 0
}

func parseItemForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	return r.ParseForm() == nil
}

func itemInput(view pages.ItemFormView) (service.ItemInput, error) {
	category, err := requiredItemInt(view.Category, "Kategori")
	if err != nil || category <= 0 {
		return service.ItemInput{}, &service.ValidationError{Message: "Pilih kategori barang."}
	}
	supplier := int32(0)
	if view.Supplier != "" {
		supplier, err = requiredItemInt(view.Supplier, "Pemasok")
		if err != nil || supplier <= 0 {
			return service.ItemInput{}, &service.ValidationError{Message: "Pilihan pemasok tidak valid."}
		}
	}
	stock, err := requiredItemInt(view.Stock, "Stok terkini")
	if err != nil {
		return service.ItemInput{}, err
	}
	minimum, err := requiredItemInt(view.Minimum, "Batas minimum")
	if err != nil {
		return service.ItemInput{}, err
	}
	target, err := requiredItemInt(view.Target, "Stok target")
	if err != nil {
		return service.ItemInput{}, err
	}
	return service.ItemInput{
		Name: view.Name, Brand: view.Brand, Specification: view.Spec, Unit: view.Unit,
		CategoryID: category, SupplierID: supplier, BuyPrice: view.BuyPrice, SellPrice: view.SellPrice,
		Stock: stock, MinimumStock: minimum, TargetStock: target,
	}, nil
}

func requiredItemInt(raw, label string) (int32, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, &service.ValidationError{Message: label + " wajib diisi."}
	}
	value, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || value < 0 {
		return 0, &service.ValidationError{Message: label + " harus berupa bilangan bulat yang valid."}
	}
	return int32(value), nil
}

func itemFormView(item service.Item, returnURL string) pages.ItemFormView {
	supplier := ""
	if item.SupplierID > 0 {
		supplier = fmtInt32(item.SupplierID)
	}
	return pages.ItemFormView{
		ID: item.ID, Name: item.Name, Brand: item.Brand, Spec: item.Specification, Unit: item.Unit,
		Category: fmtInt32(item.CategoryID), Supplier: supplier,
		BuyPrice: pages.FormatItemPriceInput(item.BuyPrice), SellPrice: pages.FormatItemPriceInput(item.SellPrice),
		Stock: fmtInt32(item.Stock), Minimum: fmtInt32(item.MinimumStock), Target: fmtInt32(item.TargetStock),
		ReturnURL: returnURL,
	}
}

func fmtInt32(value int32) string {
	return strconv.FormatInt(int64(value), 10)
}

func itemRow(item service.Item) pages.ItemRow {
	return pages.ItemRow{
		ID: item.ID, Name: item.Name, Brand: item.Brand, Spec: item.Specification, Category: item.CategoryName,
		Unit: item.Unit, BuyPrice: item.BuyPrice, SellPrice: item.SellPrice, Status: item.Status,
		Stock: item.Stock, Minimum: item.MinimumStock, BelowCost: item.NegativeMargin,
	}
}

func itemOptions(options []service.ItemOption) []pages.ItemOption {
	result := make([]pages.ItemOption, 0, len(options))
	for _, option := range options {
		result = append(result, pages.ItemOption{ID: option.ID, Name: option.Name})
	}
	return result
}

func isItemResultsRequest(r *http.Request) bool {
	target := strings.TrimPrefix(r.Header.Get("HX-Target"), "#")
	return IsHTMX(r) && target == itemResultsID && r.Header.Get("HX-History-Restore-Request") != "true"
}

func itemFilter(values url.Values) service.ItemFilter {
	filter := service.ItemFilter{Query: strings.TrimSpace(values.Get("q")), Page: 1}
	if id, err := strconv.ParseInt(values.Get("kategori"), 10, 32); err == nil && id > 0 {
		filter.CategoryID = int32(id)
	}
	if page, err := strconv.Atoi(values.Get("page")); err == nil && page > 0 {
		filter.Page = page
	}
	switch status := values.Get("status"); status {
	case "Aman", "Menipis", "Habis":
		filter.Status = status
	}
	switch sort := values.Get("sort"); sort {
	case "stok_asc", "nama_asc", "terbaru":
		filter.Sort = sort
	}
	return filter
}

func itemReturnURL(r *http.Request) string {
	destination, err := url.Parse(r.URL.Query().Get("kembali"))
	if err != nil || destination.IsAbs() || destination.Host != "" || destination.User != nil {
		return "/barang"
	}
	switch destination.Path {
	case "/dasbor":
		return "/dasbor"
	case "/barang":
		return itemListURL(itemFilter(destination.Query()))
	default:
		return "/barang"
	}
}

func itemListURL(filter service.ItemFilter) string {
	values := make(url.Values)
	if filter.Query != "" {
		values.Set("q", filter.Query)
	}
	if filter.CategoryID > 0 {
		values.Set("kategori", fmtInt32(filter.CategoryID))
	}
	if filter.Status != "" {
		values.Set("status", filter.Status)
	}
	if filter.Sort != "" {
		values.Set("sort", filter.Sort)
	}
	if filter.Page > 1 {
		values.Set("page", strconv.Itoa(filter.Page))
	}
	return (&url.URL{Path: "/barang", RawQuery: values.Encode()}).String()
}
