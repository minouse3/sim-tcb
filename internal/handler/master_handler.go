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

	"sim-tcb/internal/domain"
	"sim-tcb/internal/service"
	"sim-tcb/internal/ui/pages"
)

const (
	masterContentID = "master-content"
	masterModalID   = "modal-root"
	masterFlashKey  = "master_flash"
)

type masterService interface {
	ListCategories(context.Context) ([]service.Category, error)
	GetCategory(context.Context, int32) (service.Category, error)
	CreateCategory(context.Context, service.CategoryInput) (service.Category, error)
	UpdateCategory(context.Context, int32, service.CategoryInput) (service.Category, error)
	DeactivateCategory(context.Context, int32) error
	ListSuppliers(context.Context, string) ([]service.Supplier, error)
	GetSupplier(context.Context, int32) (service.Supplier, error)
	CreateSupplier(context.Context, service.SupplierInput) (service.Supplier, error)
	UpdateSupplier(context.Context, int32, service.SupplierInput) (service.Supplier, error)
	DeactivateSupplier(context.Context, int32) error
}

// MasterHandler serves Screen 7 (/master) category and supplier CRUD endpoints.
type MasterHandler struct {
	service  masterService
	sessions *scs.SessionManager
}

// NewMasterHandler constructs a MasterHandler using the given service and session manager.
func NewMasterHandler(master masterService, sessions *scs.SessionManager) *MasterHandler {
	return &MasterHandler{service: master, sessions: sessions}
}

// RegisterRoutes mounts all category and supplier routes onto r.
func (h *MasterHandler) RegisterRoutes(r chi.Router) {
	r.Group(func(mr chi.Router) {
		mr.Use(masterNoStore)
		mr.Get("/master", h.Show)

		mr.Get("/master/kategori/tambah", h.ShowCategoryForm)
		mr.Post("/master/kategori", h.SaveCategory)
		mr.Get("/master/kategori/{id}/ubah", h.ShowCategoryForm)
		mr.Put("/master/kategori/{id}", h.SaveCategory)
		mr.Post("/master/kategori/{id}/ubah", h.SaveCategory)
		mr.Get("/master/kategori/{id}/nonaktifkan", h.ShowDeactivateCategory)
		mr.Delete("/master/kategori/{id}", h.DeactivateCategory)
		mr.Post("/master/kategori/{id}/nonaktifkan", h.DeactivateCategory)

		mr.Get("/master/pemasok/tambah", h.ShowSupplierForm)
		mr.Post("/master/pemasok", h.SaveSupplier)
		mr.Get("/master/pemasok/{id}/ubah", h.ShowSupplierForm)
		mr.Put("/master/pemasok/{id}", h.SaveSupplier)
		mr.Post("/master/pemasok/{id}/ubah", h.SaveSupplier)
		mr.Get("/master/pemasok/{id}/nonaktifkan", h.ShowDeactivateSupplier)
		mr.Delete("/master/pemasok/{id}", h.DeactivateSupplier)
		mr.Post("/master/pemasok/{id}/nonaktifkan", h.DeactivateSupplier)
	})
}

func masterNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// Show renders the /master page or its #master-content HTMX fragment.
func (h *MasterHandler) Show(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "HX-Request, HX-Target, HX-History-Restore-Request")
	tab := normalizeMasterTab(r.URL.Query().Get("tab"))
	channel := normalizeMasterChannel(r.URL.Query().Get("jalur"))

	view, status := h.loadMasterView(r.Context(), tab, channel)
	if isMasterFragmentRequest(r) {
		if status != http.StatusOK {
			w.Header().Set("X-Item-Error", "true")
		}
		Render(w, r, status, pages.MasterContent(view))
		return
	}

	view.Flash = h.sessions.PopString(r.Context(), masterFlashKey)
	Render(w, r, status, pages.MasterPage(view))
}

// ShowCategoryForm renders the create or edit modal/page for a category.
func (h *MasterHandler) ShowCategoryForm(w http.ResponseWriter, r *http.Request) {
	returnURL := masterReturnURL(r, "kategori", "")
	view := pages.MasterCategoryFormView{ReturnURL: returnURL}

	if chi.URLParam(r, "id") != "" {
		cat, ok := h.loadCategory(w, r, returnURL)
		if !ok {
			return
		}
		view.ID = cat.ID
		view.Name = cat.Name
		view.Description = cat.Description
	}

	w.Header().Add("Vary", "HX-Request")
	Render(w, r, http.StatusOK, pages.MasterCategoryForm(view, IsHTMX(r)))
}

// SaveCategory handles category creation and updates.
func (h *MasterHandler) SaveCategory(w http.ResponseWriter, r *http.Request) {
	returnURL := masterReturnURL(r, "kategori", "")
	id := int32(0)
	if chi.URLParam(r, "id") != "" {
		var ok bool
		id, ok = parseMasterID(r)
		if !ok {
			h.renderError(w, r, returnURL, service.ErrCategoryNotFound)
			return
		}
	}

	if !parseMasterForm(w, r) {
		h.renderBadForm(w, r, returnURL)
		return
	}

	view := pages.MasterCategoryFormView{
		ID:          id,
		Name:        r.PostForm.Get("nama_kategori"),
		Description: r.PostForm.Get("deskripsi"),
		ReturnURL:   returnURL,
	}
	input := service.CategoryInput{Name: view.Name, Description: view.Description}

	var err error
	if id == 0 {
		_, err = h.service.CreateCategory(r.Context(), input)
	} else {
		_, err = h.service.UpdateCategory(r.Context(), id, input)
	}
	if err != nil {
		status, message := mapMasterError(err)
		if status == http.StatusNotFound {
			h.renderError(w, r, returnURL, err)
			return
		}
		view.Error = message
		renderMasterActionFailure(w, r, status, message, pages.MasterCategoryForm(view, IsHTMX(r)))
		return
	}

	message := "Kategori berhasil ditambahkan."
	if id != 0 {
		message = "Kategori berhasil diperbarui."
	}
	h.finishMutation(w, r, "kategori", "", returnURL, message)
}

// ShowDeactivateCategory renders the category deactivation confirmation dialog.
func (h *MasterHandler) ShowDeactivateCategory(w http.ResponseWriter, r *http.Request) {
	returnURL := masterReturnURL(r, "kategori", "")
	cat, ok := h.loadCategory(w, r, returnURL)
	if !ok {
		return
	}
	view := pages.MasterCategoryDeactivateView{
		Category:  toMasterCategoryRow(cat),
		ReturnURL: returnURL,
	}
	w.Header().Add("Vary", "HX-Request")
	Render(w, r, http.StatusOK, pages.MasterCategoryDeactivate(view, IsHTMX(r)))
}

// DeactivateCategory attempts to soft-delete a category after enforcing the active-items guard.
func (h *MasterHandler) DeactivateCategory(w http.ResponseWriter, r *http.Request) {
	returnURL := masterReturnURL(r, "kategori", "")
	id, ok := parseMasterID(r)
	if !ok {
		h.renderError(w, r, returnURL, service.ErrCategoryNotFound)
		return
	}

	if err := h.service.DeactivateCategory(r.Context(), id); err != nil {
		status, message := mapMasterError(err)
		if status == http.StatusUnprocessableEntity {
			cat, loaded := h.loadCategory(w, r, returnURL)
			if !loaded {
				return
			}
			view := pages.MasterCategoryDeactivateView{
				Category:  toMasterCategoryRow(cat),
				Error:     message,
				ReturnURL: returnURL,
			}
			renderMasterActionFailure(w, r, status, message, pages.MasterCategoryDeactivate(view, IsHTMX(r)))
			return
		}
		h.renderError(w, r, returnURL, err)
		return
	}

	h.finishMutation(w, r, "kategori", "", returnURL, "Kategori berhasil dinonaktifkan.")
}

// ShowSupplierForm renders the create or edit modal/page for a supplier.
func (h *MasterHandler) ShowSupplierForm(w http.ResponseWriter, r *http.Request) {
	channelFilter := normalizeMasterChannel(r.URL.Query().Get("jalur"))
	returnURL := masterReturnURL(r, "pemasok", channelFilter)
	view := pages.MasterSupplierFormView{
		ChannelFilter: channelFilter,
		ReturnURL:     returnURL,
	}

	if chi.URLParam(r, "id") != "" {
		sup, ok := h.loadSupplier(w, r, returnURL)
		if !ok {
			return
		}
		view.ID = sup.ID
		view.Name = sup.Name
		view.Channel = sup.Channel
		view.Contact = sup.Contact
		view.AddressOrLink = sup.AddressOrLink
	}

	w.Header().Add("Vary", "HX-Request")
	Render(w, r, http.StatusOK, pages.MasterSupplierForm(view, IsHTMX(r)))
}

// SaveSupplier handles supplier creation and updates.
func (h *MasterHandler) SaveSupplier(w http.ResponseWriter, r *http.Request) {
	channelFilter := normalizeMasterChannel(r.URL.Query().Get("jalur"))
	returnURL := masterReturnURL(r, "pemasok", channelFilter)
	id := int32(0)
	if chi.URLParam(r, "id") != "" {
		var ok bool
		id, ok = parseMasterID(r)
		if !ok {
			h.renderError(w, r, returnURL, service.ErrSupplierNotFound)
			return
		}
	}

	if !parseMasterForm(w, r) {
		h.renderBadForm(w, r, returnURL)
		return
	}

	view := pages.MasterSupplierFormView{
		ID:            id,
		Name:          r.PostForm.Get("nama_pemasok"),
		Channel:       r.PostForm.Get("jenis_jalur"),
		Contact:       r.PostForm.Get("kontak"),
		AddressOrLink: r.PostForm.Get("alamat_tautan"),
		ChannelFilter: channelFilter,
		ReturnURL:     returnURL,
	}
	input := service.SupplierInput{
		Name:          view.Name,
		Channel:       view.Channel,
		Contact:       view.Contact,
		AddressOrLink: view.AddressOrLink,
	}

	var err error
	if id == 0 {
		_, err = h.service.CreateSupplier(r.Context(), input)
	} else {
		_, err = h.service.UpdateSupplier(r.Context(), id, input)
	}
	if err != nil {
		status, message := mapMasterError(err)
		if status == http.StatusNotFound {
			h.renderError(w, r, returnURL, err)
			return
		}
		view.Error = message
		renderMasterActionFailure(w, r, status, message, pages.MasterSupplierForm(view, IsHTMX(r)))
		return
	}

	message := "Pemasok berhasil ditambahkan."
	if id != 0 {
		message = "Pemasok berhasil diperbarui."
	}
	h.finishMutation(w, r, "pemasok", channelFilter, returnURL, message)
}

// ShowDeactivateSupplier renders the supplier deactivation confirmation dialog.
func (h *MasterHandler) ShowDeactivateSupplier(w http.ResponseWriter, r *http.Request) {
	channelFilter := normalizeMasterChannel(r.URL.Query().Get("jalur"))
	returnURL := masterReturnURL(r, "pemasok", channelFilter)
	sup, ok := h.loadSupplier(w, r, returnURL)
	if !ok {
		return
	}
	view := pages.MasterSupplierDeactivateView{
		Supplier:      toMasterSupplierRow(sup),
		ChannelFilter: channelFilter,
		ReturnURL:     returnURL,
	}
	w.Header().Add("Vary", "HX-Request")
	Render(w, r, http.StatusOK, pages.MasterSupplierDeactivate(view, IsHTMX(r)))
}

// DeactivateSupplier soft-deletes an active supplier.
func (h *MasterHandler) DeactivateSupplier(w http.ResponseWriter, r *http.Request) {
	channelFilter := normalizeMasterChannel(r.URL.Query().Get("jalur"))
	returnURL := masterReturnURL(r, "pemasok", channelFilter)
	id, ok := parseMasterID(r)
	if !ok {
		h.renderError(w, r, returnURL, service.ErrSupplierNotFound)
		return
	}

	if err := h.service.DeactivateSupplier(r.Context(), id); err != nil {
		h.renderError(w, r, returnURL, err)
		return
	}
	h.finishMutation(w, r, "pemasok", channelFilter, returnURL, "Pemasok berhasil dinonaktifkan.")
}

func (h *MasterHandler) loadMasterView(ctx context.Context, tab, channelFilter string) (pages.MasterView, int) {
	view := pages.MasterView{
		Tab:           tab,
		ChannelFilter: channelFilter,
	}
	if tab == "pemasok" {
		suppliers, err := h.service.ListSuppliers(ctx, channelFilter)
		if err != nil {
			status, message := mapMasterError(err)
			view.Error = message
			return view, status
		}
		view.Suppliers = make([]pages.MasterSupplierRow, 0, len(suppliers))
		for _, sup := range suppliers {
			view.Suppliers = append(view.Suppliers, toMasterSupplierRow(sup))
		}
		return view, http.StatusOK
	}

	categories, err := h.service.ListCategories(ctx)
	if err != nil {
		status, message := mapMasterError(err)
		view.Error = message
		return view, status
	}
	view.Categories = make([]pages.MasterCategoryRow, 0, len(categories))
	for _, cat := range categories {
		view.Categories = append(view.Categories, toMasterCategoryRow(cat))
	}
	return view, http.StatusOK
}

func (h *MasterHandler) loadCategory(w http.ResponseWriter, r *http.Request, returnURL string) (service.Category, bool) {
	id, ok := parseMasterID(r)
	if !ok {
		h.renderError(w, r, returnURL, service.ErrCategoryNotFound)
		return service.Category{}, false
	}
	cat, err := h.service.GetCategory(r.Context(), id)
	if err != nil {
		h.renderError(w, r, returnURL, err)
		return service.Category{}, false
	}
	return cat, true
}

func (h *MasterHandler) loadSupplier(w http.ResponseWriter, r *http.Request, returnURL string) (service.Supplier, bool) {
	id, ok := parseMasterID(r)
	if !ok {
		h.renderError(w, r, returnURL, service.ErrSupplierNotFound)
		return service.Supplier{}, false
	}
	sup, err := h.service.GetSupplier(r.Context(), id)
	if err != nil {
		h.renderError(w, r, returnURL, err)
		return service.Supplier{}, false
	}
	return sup, true
}

func (h *MasterHandler) finishMutation(w http.ResponseWriter, r *http.Request, tab, channelFilter, returnURL, message string) {
	if IsHTMX(r) {
		view, status := h.loadMasterView(r.Context(), tab, channelFilter)
		if status != http.StatusOK {
			h.sessions.Put(r.Context(), masterFlashKey, message)
			w.Header().Set("HX-Redirect", returnURL)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("HX-Retarget", "#"+masterContentID)
		w.Header().Set("HX-Reswap", "outerHTML")
		TriggerSuccess(w, message, true)
		Render(w, r, http.StatusOK, pages.MasterContent(view))
		return
	}
	h.sessions.Put(r.Context(), masterFlashKey, message)
	http.Redirect(w, r, returnURL, http.StatusSeeOther)
}

func (h *MasterHandler) renderError(w http.ResponseWriter, r *http.Request, returnURL string, err error) {
	status, message := mapMasterError(err)
	renderMasterActionFailure(w, r, status, message, pages.MasterActionError(message, returnURL, IsHTMX(r)))
}

func (h *MasterHandler) renderBadForm(w http.ResponseWriter, r *http.Request, returnURL string) {
	const message = "Data formulir tidak dapat dibaca."
	renderMasterActionFailure(w, r, http.StatusBadRequest, message, pages.MasterActionError(message, returnURL, IsHTMX(r)))
}

func renderMasterActionFailure(w http.ResponseWriter, r *http.Request, status int, message string, view templ.Component) {
	w.Header().Add("Vary", "HX-Request")
	if IsHTMX(r) {
		w.Header().Set("X-Item-Error", "true")
		w.Header().Set("HX-Retarget", "#"+masterModalID)
		w.Header().Set("HX-Reswap", "innerHTML")
		if r.Method != http.MethodGet && status != http.StatusUnprocessableEntity {
			TriggerError(w, message)
		}
	}
	Render(w, r, status, view)
}

func mapMasterError(err error) (int, string) {
	if errors.Is(err, service.ErrCategoryNotFound) {
		return http.StatusNotFound, "Kategori tidak ditemukan."
	}
	if errors.Is(err, service.ErrSupplierNotFound) {
		return http.StatusNotFound, "Pemasok tidak ditemukan."
	}
	if errors.Is(err, service.ErrCategoryHasActiveItems) {
		return http.StatusUnprocessableEntity, err.Error()
	}
	var validationErr *service.ValidationError
	if errors.As(err, &validationErr) {
		return http.StatusUnprocessableEntity, validationErr.Message
	}
	slog.Error("master data request failed", "error", err)
	return http.StatusInternalServerError, "Terjadi kesalahan sistem. Coba lagi."
}

func parseMasterID(r *http.Request) (int32, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
	return int32(id), err == nil && id > 0
}

func parseMasterForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	return r.ParseForm() == nil
}

func isMasterFragmentRequest(r *http.Request) bool {
	target := strings.TrimPrefix(r.Header.Get("HX-Target"), "#")
	return IsHTMX(r) && target == masterContentID && r.Header.Get("HX-History-Restore-Request") != "true"
}

func normalizeMasterTab(raw string) string {
	if strings.TrimSpace(raw) == "pemasok" {
		return "pemasok"
	}
	return "kategori"
}

func normalizeMasterChannel(raw string) string {
	ch := strings.TrimSpace(raw)
	if domain.IsValidProcurementChannel(domain.ProcurementChannel(ch)) {
		return ch
	}
	return ""
}

func masterReturnURL(r *http.Request, defaultTab, channelFilter string) string {
	raw := r.URL.Query().Get("kembali")
	if raw != "" {
		dest, err := url.Parse(raw)
		if err == nil && !dest.IsAbs() && dest.Host == "" && dest.User == nil && dest.Path == "/master" {
			tab := normalizeMasterTab(dest.Query().Get("tab"))
			jalur := ""
			if tab == "pemasok" {
				jalur = normalizeMasterChannel(dest.Query().Get("jalur"))
			}
			return buildMasterURL(tab, jalur)
		}
	}
	return buildMasterURL(defaultTab, channelFilter)
}

func buildMasterURL(tab, channelFilter string) string {
	q := url.Values{}
	q.Set("tab", normalizeMasterTab(tab))
	if tab == "pemasok" && channelFilter != "" {
		q.Set("jalur", channelFilter)
	}
	return "/master?" + q.Encode()
}

func toMasterCategoryRow(cat service.Category) pages.MasterCategoryRow {
	return pages.MasterCategoryRow{
		ID:              cat.ID,
		Name:            cat.Name,
		Description:     cat.Description,
		ActiveItemCount: cat.ActiveItemCount,
	}
}

func toMasterSupplierRow(sup service.Supplier) pages.MasterSupplierRow {
	return pages.MasterSupplierRow{
		ID:            sup.ID,
		Name:          sup.Name,
		Channel:       sup.Channel,
		Contact:       sup.Contact,
		AddressOrLink: sup.AddressOrLink,
	}
}
