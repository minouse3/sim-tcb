package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/db/sqlc"
	"sim-tcb/internal/domain"
)

var (
	// ErrRestockPlanNotFound indicates a missing restock plan ID.
	ErrRestockPlanNotFound = errors.New("restock plan not found")
	// ErrRestockPlanAlreadyCompleted blocks duplicate receiving of an already completed plan.
	ErrRestockPlanAlreadyCompleted = errors.New("restock plan already completed")
	// ErrRestockPlanNotDraft indicates an action is restricted to draft restock plans.
	ErrRestockPlanNotDraft = errors.New("restock plan is not a draft")
	// ErrRestockPlanNotOrdered indicates receiving requires an ordered restock plan.
	ErrRestockPlanNotOrdered = errors.New("restock plan is not ordered")

	restockPricePattern        = regexp.MustCompile("^[0-9]{1,10}([.,][0-9]{1,2})?$")
	restockGroupedPricePattern = regexp.MustCompile("^[0-9]{1,3}(\\.[0-9]{3}){1,3}(,[0-9]{1,2})?$")
)

// RestockRecommendation represents one critical inventory row on Screen 4 (/restock).
type RestockRecommendation struct {
	ItemID                      int32
	CategoryID                  int32
	CategoryName                string
	DefaultSupplierID           int32
	DefaultSupplierName         string
	DefaultChannel              string
	Name                        string
	Brand                       string
	Specification               string
	Unit                        string
	BuyPriceHundredths          int64
	Stock                       int32
	MinimumStock                int32
	TargetStock                 int32
	Status                      string
	SuggestedQty                int32
	EstimatedSubtotalHundredths int64
}

// CreateRestockItemInput holds one selected item and desired order quantity for plan creation.
type CreateRestockItemInput struct {
	ItemID     int32
	Quantity   int32
	SupplierID int32
}

// CreateRestockPlanInput holds validated parameters for RestockService.CreatePlan.
type CreateRestockPlanInput struct {
	OwnerID         int32
	Items           []CreateRestockItemInput
	ChannelOverride string
	InitialStatus   string
	Note            string
}

// RestockPlanSummary represents a header row on /restock/rencana.
type RestockPlanSummary struct {
	ID                       int32
	DocumentNumber           string
	CreatedAt                time.Time
	Channel                  string
	Status                   string
	EstimatedTotalHundredths int64
	Note                     string
	ItemCount                int32
	TotalQuantity            int32
}

// RestockPlanLine represents a snapshot line item inside detail_rencana_restock.
type RestockPlanLine struct {
	DetailID                      int32
	ItemID                        int32
	SupplierID                    int32
	ItemName                      string
	Brand                         string
	Specification                 string
	CategoryName                  string
	Unit                          string
	SupplierName                  string
	SupplierChannel               string
	CheckedStock                  int32
	CurrentStock                  int32
	MinimumStock                  int32
	Quantity                      int32
	UnitPriceHundredths           int64
	CurrentItemBuyPriceHundredths int64
	SubtotalHundredths            int64
	ItemActive                    bool
}

// RestockPlanDetail holds a complete restock plan header and its snapshot lines.
type RestockPlanDetail struct {
	Summary RestockPlanSummary
	Lines   []RestockPlanLine
}

// ReceiveRestockItemInput holds confirmed received quantity and optional updated buy price for one line.
type ReceiveRestockItemInput struct {
	ItemID          int32
	ReceivedQty     int32
	UpdatedBuyPrice string
}

// ReceiveRestockPlanInput holds confirmed goods receiving inputs for a restock plan.
type ReceiveRestockPlanInput struct {
	OwnerID int32
	Items   []ReceiveRestockItemInput
	Note    string
}

// RestockService implements DSS restock recommendations, plan lifecycle, and transactional receiving.
type RestockService struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
}

// NewRestockService constructs a RestockService backed by pool.
func NewRestockService(pool *pgxpool.Pool) *RestockService {
	return &RestockService{pool: pool, q: sqlc.New(pool)}
}

// ParseRestockPriceHundredths parses Indonesian or standard decimal price strings into exact hundredths.
func ParseRestockPriceHundredths(raw, label string) (int64, error) {
	input := strings.TrimSpace(raw)
	if restockGroupedPricePattern.MatchString(input) {
		input = strings.ReplaceAll(input, ".", "")
	}
	if !restockPricePattern.MatchString(input) {
		return 0, &ValidationError{
			Message: label + " harus berupa angka dari 0 sampai 9.999.999.999,99.",
		}
	}

	whole, fraction, _ := strings.Cut(strings.Replace(input, ",", ".", 1), ".")
	hundredths, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", 2-len(fraction)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse restock price: %w", err)
	}
	return hundredths, nil
}

// ListActiveSuppliers returns all active suppliers for the Screen 4 supplier selector.
func (s *RestockService) ListActiveSuppliers(ctx context.Context) ([]Supplier, error) {
	rows, err := s.q.ListActivePemasok(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("list active suppliers for restock: %w", err)
	}
	suppliers := make([]Supplier, 0, len(rows))
	for _, row := range rows {
		suppliers = append(suppliers, supplierFromRow(row))
	}
	return suppliers, nil
}

// ListRecommendations returns all active critical items (stok_terkini <= stok_minimum) sorted by urgency.
func (s *RestockService) ListRecommendations(ctx context.Context, channelFilter string) ([]RestockRecommendation, error) {
	channel := strings.TrimSpace(channelFilter)
	if !domain.IsValidProcurementChannel(domain.ProcurementChannel(channel)) {
		channel = ""
	}

	rows, err := s.q.ListRestockRecommendations(ctx, channel)
	if err != nil {
		return nil, fmt.Errorf("list restock recommendations: %w", err)
	}

	recs := make([]RestockRecommendation, 0, len(rows))
	for _, row := range rows {
		buyPrice, ok := restockNumericToHundredths(row.HargaBeli)
		if !ok {
			return nil, fmt.Errorf("invalid buy price for item %d", row.IDBarang)
		}
		suggestedQty := domain.SuggestedOrderQty(row.StokTerkini, row.StokTarget)
		subtotal, err := domain.RestockLineSubtotal(suggestedQty, buyPrice)
		if err != nil {
			return nil, fmt.Errorf("calculate recommendation subtotal for item %d: %w", row.IDBarang, err)
		}
		supplierID := int32(0)
		if row.IDPemasokUtama.Valid && row.NamaPemasokUtama != "" {
			supplierID = row.IDPemasokUtama.Int32
		}

		recs = append(recs, RestockRecommendation{
			ItemID:                      row.IDBarang,
			CategoryID:                  row.IDKategori,
			CategoryName:                row.NamaKategori,
			DefaultSupplierID:           supplierID,
			DefaultSupplierName:         row.NamaPemasokUtama,
			DefaultChannel:              row.JenisJalurUtama,
			Name:                        row.NamaBarang,
			Brand:                       row.Merek,
			Specification:               row.SpesifikasiTeknis,
			Unit:                        string(row.Satuan),
			BuyPriceHundredths:          buyPrice,
			Stock:                       row.StokTerkini,
			MinimumStock:                row.StokMinimum,
			TargetStock:                 row.StokTarget,
			Status:                      row.StatusStok,
			SuggestedQty:                suggestedQty,
			EstimatedSubtotalHundredths: subtotal,
		})
	}
	return recs, nil
}

// CreatePlan atomically snapshots selected items, recomputes totals from DB prices, and creates a restock plan.
func (s *RestockService) CreatePlan(ctx context.Context, input CreateRestockPlanInput) (RestockPlanDetail, error) {
	if input.OwnerID <= 0 {
		return RestockPlanDetail{}, &ValidationError{Message: "Sesi pengguna tidak valid."}
	}
	if len(input.Items) == 0 {
		return RestockPlanDetail{}, &ValidationError{Message: domain.ErrEmptyRestockPlan.Error()}
	}

	initialStatus, err := normalizeInitialPlanStatus(input.InitialStatus)
	if err != nil {
		return RestockPlanDetail{}, err
	}
	note, err := validateMasterText(input.Note, "Catatan rencana", 500, false)
	if err != nil {
		return RestockPlanDetail{}, err
	}

	channelOverride := strings.TrimSpace(input.ChannelOverride)
	if channelOverride == "auto" {
		channelOverride = ""
	}
	if channelOverride != "" && !domain.IsValidPlanChannel(domain.PlanChannel(channelOverride)) {
		return RestockPlanDetail{}, &ValidationError{Message: domain.ErrInvalidPlanChannel.Error()}
	}

	itemIDs, supplierIDs, err := validateCreateItems(input.Items)
	if err != nil {
		return RestockPlanDetail{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("begin create restock plan: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	lockedItems, err := lockActiveItemsMap(ctx, q, itemIDs)
	if err != nil {
		return RestockPlanDetail{}, err
	}
	lockedSuppliers, err := lockActiveSuppliersMap(ctx, q, supplierIDs)
	if err != nil {
		return RestockPlanDetail{}, err
	}

	subtotals := make([]int64, 0, len(input.Items))
	channels := make([]domain.ProcurementChannel, 0, len(input.Items))
	for _, req := range input.Items {
		item := lockedItems[req.ItemID]
		buyPrice, ok := restockNumericToHundredths(item.HargaBeli)
		if !ok || buyPrice < 0 {
			return RestockPlanDetail{}, fmt.Errorf("invalid item buy price for %d", item.IDBarang)
		}
		subtotal, err := domain.RestockLineSubtotal(req.Quantity, buyPrice)
		if err != nil {
			return RestockPlanDetail{}, &ValidationError{Message: err.Error()}
		}
		subtotals = append(subtotals, subtotal)

		var lineChannel domain.ProcurementChannel
		if req.SupplierID > 0 {
			lineChannel = domain.ProcurementChannel(lockedSuppliers[req.SupplierID].JenisJalur)
		}
		channels = append(channels, lineChannel)
	}

	totalHundredths, err := domain.RestockPlanTotal(subtotals)
	if err != nil {
		return RestockPlanDetail{}, &ValidationError{Message: err.Error()}
	}

	planChannel := domain.PlanChannel(channelOverride)
	if planChannel == "" {
		planChannel, err = domain.ResolvePlanChannel(channels)
		if err != nil {
			return RestockPlanDetail{}, &ValidationError{Message: err.Error()}
		}
	}

	docNumber, err := allocateDailyRestockDocNumber(ctx, q, time.Now())
	if err != nil {
		return RestockPlanDetail{}, err
	}

	planRow, err := q.CreateRencanaRestock(ctx, sqlc.CreateRencanaRestockParams{
		NomorDokumen:       docNumber,
		IDPengguna:         input.OwnerID,
		JalurBelanja:       sqlc.JalurBelanjaRencana(planChannel),
		StatusRencana:      initialStatus,
		EstimasiTotalBiaya: restockNumericFromHundredths(totalHundredths),
		Catatan:            optionalMasterText(note),
	})
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("insert restock plan: %w", err)
	}

	for idx, req := range input.Items {
		item := lockedItems[req.ItemID]
		if _, err := q.CreateDetailRencanaRestock(ctx, sqlc.CreateDetailRencanaRestockParams{
			IDRencana:        planRow.IDRencana,
			IDBarang:         item.IDBarang,
			IDPemasok:        pgtype.Int4{Int32: req.SupplierID, Valid: req.SupplierID > 0},
			StokSaatDicek:    item.StokTerkini,
			JumlahDisarankan: req.Quantity,
			HargaBeliAcuan:   item.HargaBeli,
			SubtotalEstimasi: restockNumericFromHundredths(subtotals[idx]),
		}); err != nil {
			return RestockPlanDetail{}, fmt.Errorf("insert restock detail for item %d: %w", item.IDBarang, err)
		}
	}

	detailRows, err := q.ListDetailRencanaRestock(ctx, planRow.IDRencana)
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("load created plan details: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return RestockPlanDetail{}, fmt.Errorf("commit create restock plan: %w", err)
	}

	return buildRestockPlanDetail(planRow, detailRows)
}

// ListPlans returns saved restock plans optionally filtered by status ("Draf", "Dipesan", "Selesai").
func (s *RestockService) ListPlans(ctx context.Context, statusFilter string) ([]RestockPlanSummary, error) {
	status := NormalizePlanStatusFilter(statusFilter)
	rows, err := s.q.ListRencanaRestock(ctx, status)
	if err != nil {
		return nil, fmt.Errorf("list restock plans: %w", err)
	}
	plans := make([]RestockPlanSummary, 0, len(rows))
	for _, row := range rows {
		total, ok := restockNumericToHundredths(row.EstimasiTotalBiaya)
		if !ok {
			return nil, fmt.Errorf("invalid plan total for %d", row.IDRencana)
		}
		plans = append(plans, RestockPlanSummary{
			ID:                       row.IDRencana,
			DocumentNumber:           row.NomorDokumen,
			CreatedAt:                row.TanggalDibuat,
			Channel:                  string(row.JalurBelanja),
			Status:                   string(row.StatusRencana),
			EstimatedTotalHundredths: total,
			Note:                     row.Catatan.String,
			ItemCount:                row.JumlahItem,
			TotalQuantity:            row.TotalQty,
		})
	}
	return plans, nil
}

// GetPlan fetches a saved restock plan and its line-item snapshots.
func (s *RestockService) GetPlan(ctx context.Context, planID int32) (RestockPlanDetail, error) {
	if planID <= 0 {
		return RestockPlanDetail{}, ErrRestockPlanNotFound
	}
	planRow, err := s.q.GetRencanaRestock(ctx, planID)
	if errors.Is(err, pgx.ErrNoRows) {
		return RestockPlanDetail{}, ErrRestockPlanNotFound
	}
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("get restock plan: %w", err)
	}

	detailRows, err := s.q.ListDetailRencanaRestock(ctx, planID)
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("list restock plan details: %w", err)
	}
	return buildRestockPlanDetail(planRow, detailRows)
}

// TransitionToOrdered moves a Draf plan to Dipesan inside a locked transaction.
func (s *RestockService) TransitionToOrdered(ctx context.Context, planID int32) (RestockPlanSummary, error) {
	if planID <= 0 {
		return RestockPlanSummary{}, ErrRestockPlanNotFound
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RestockPlanSummary{}, fmt.Errorf("begin transition plan: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	planRow, err := q.LockRencanaRestock(ctx, planID)
	if errors.Is(err, pgx.ErrNoRows) {
		return RestockPlanSummary{}, ErrRestockPlanNotFound
	}
	if err != nil {
		return RestockPlanSummary{}, fmt.Errorf("lock restock plan: %w", err)
	}
	if planRow.StatusRencana != sqlc.StatusRencanaRestockDraf {
		return RestockPlanSummary{}, ErrRestockPlanNotDraft
	}

	updated, err := q.UpdateRencanaRestockStatus(ctx, sqlc.UpdateRencanaRestockStatusParams{
		IDRencana:     planID,
		StatusRencana: sqlc.StatusRencanaRestockDipesan,
	})
	if err != nil {
		return RestockPlanSummary{}, fmt.Errorf("update restock plan status: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return RestockPlanSummary{}, fmt.Errorf("commit transition plan: %w", err)
	}

	total, _ := restockNumericToHundredths(updated.EstimasiTotalBiaya)
	return RestockPlanSummary{
		ID:                       updated.IDRencana,
		DocumentNumber:           updated.NomorDokumen,
		CreatedAt:                updated.TanggalDibuat,
		Channel:                  string(updated.JalurBelanja),
		Status:                   string(updated.StatusRencana),
		EstimatedTotalHundredths: total,
		Note:                     updated.Catatan.String,
	}, nil
}

// DeleteDraft deletes a Draf restock plan while protecting Dipesan and Selesai plans.
func (s *RestockService) DeleteDraft(ctx context.Context, planID int32) error {
	if planID <= 0 {
		return ErrRestockPlanNotFound
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete draft: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	planRow, err := q.LockRencanaRestock(ctx, planID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRestockPlanNotFound
	}
	if err != nil {
		return fmt.Errorf("lock restock plan for delete: %w", err)
	}
	if planRow.StatusRencana != sqlc.StatusRencanaRestockDraf {
		return ErrRestockPlanNotDraft
	}

	affected, err := q.DeleteDraftRencanaRestock(ctx, planID)
	if err != nil {
		return fmt.Errorf("delete draft restock plan: %w", err)
	}
	if affected == 0 {
		return ErrRestockPlanNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete draft: %w", err)
	}
	return nil
}

// ReceivePlan atomically increments inventory stock, records Penerimaan Restock history, and marks the plan Selesai.
func (s *RestockService) ReceivePlan(ctx context.Context, planID int32, input ReceiveRestockPlanInput) (RestockPlanDetail, error) {
	if planID <= 0 {
		return RestockPlanDetail{}, ErrRestockPlanNotFound
	}
	if input.OwnerID <= 0 {
		return RestockPlanDetail{}, &ValidationError{Message: "Sesi pengguna tidak valid."}
	}
	note, err := validateMasterText(input.Note, "Catatan penerimaan", 500, false)
	if err != nil {
		return RestockPlanDetail{}, err
	}

	parsedLines, err := parseReceiveItems(input.Items)
	if err != nil {
		return RestockPlanDetail{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("begin receive restock plan: %w", err)
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)

	planRow, err := q.LockRencanaRestock(ctx, planID)
	if errors.Is(err, pgx.ErrNoRows) {
		return RestockPlanDetail{}, ErrRestockPlanNotFound
	}
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("lock restock plan for receive: %w", err)
	}
	if planRow.StatusRencana == sqlc.StatusRencanaRestockSelesai {
		return RestockPlanDetail{}, ErrRestockPlanAlreadyCompleted
	}
	if planRow.StatusRencana != sqlc.StatusRencanaRestockDipesan {
		return RestockPlanDetail{}, ErrRestockPlanNotOrdered
	}

	detailRows, err := q.ListDetailRencanaRestock(ctx, planID)
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("list plan details for receive: %w", err)
	}
	planItemSet := make(map[int32]struct{}, len(detailRows))
	for _, d := range detailRows {
		planItemSet[d.IDBarang] = struct{}{}
	}

	receiveIDs := make([]int32, 0, len(parsedLines))
	for _, line := range parsedLines {
		if _, ok := planItemSet[line.itemID]; !ok {
			return RestockPlanDetail{}, &ValidationError{Message: "Barang tidak terdaftar dalam rencana restock ini."}
		}
		if line.receivedQty > 0 {
			receiveIDs = append(receiveIDs, line.itemID)
		}
	}
	if len(receiveIDs) == 0 {
		return RestockPlanDetail{}, &ValidationError{Message: "Masukkan minimal satu barang dengan jumlah diterima lebih dari nol."}
	}
	slices.Sort(receiveIDs)

	lockedItems, err := q.LockBarangByIDsForReceive(ctx, receiveIDs)
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("lock items for receive: %w", err)
	}
	beforeByID := make(map[int32]sqlc.Barang, len(lockedItems))
	for _, b := range lockedItems {
		beforeByID[b.IDBarang] = b
	}

	auditNote := planRow.NomorDokumen
	if note != "" {
		auditNote = planRow.NomorDokumen + " - " + note
	}

	for _, line := range parsedLines {
		if line.receivedQty == 0 {
			continue
		}
		before, ok := beforeByID[line.itemID]
		if !ok {
			return RestockPlanDetail{}, ErrItemNotFound
		}
		if int64(before.StokTerkini)+int64(line.receivedQty) > math.MaxInt32 {
			return RestockPlanDetail{}, &ValidationError{Message: "Jumlah stok melebihi batas maksimum."}
		}
		after, err := q.ReceiveBarangStock(ctx, sqlc.ReceiveBarangStockParams{
			IDBarang:    line.itemID,
			QtyDiterima: line.receivedQty,
			HargaBeli:   line.buyPrice,
		})
		if err != nil {
			return RestockPlanDetail{}, fmt.Errorf("increment item stock %d: %w", line.itemID, err)
		}
		if err := recordItemUpdate(
			ctx,
			q,
			before,
			after,
			input.OwnerID,
			sqlc.JenisPembaruanStokPenerimaanRestock,
			auditNote,
		); err != nil {
			return RestockPlanDetail{}, err
		}
	}

	updatedPlan, err := q.UpdateRencanaRestockStatus(ctx, sqlc.UpdateRencanaRestockStatusParams{
		IDRencana:     planID,
		StatusRencana: sqlc.StatusRencanaRestockSelesai,
	})
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("mark restock plan completed: %w", err)
	}

	updatedDetails, err := q.ListDetailRencanaRestock(ctx, planID)
	if err != nil {
		return RestockPlanDetail{}, fmt.Errorf("reload received plan details: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return RestockPlanDetail{}, fmt.Errorf("commit receive restock plan: %w", err)
	}
	return buildRestockPlanDetail(updatedPlan, updatedDetails)
}

// NormalizePlanStatusFilter validates status filter tabs ("", "Draf", "Dipesan", "Selesai").
func NormalizePlanStatusFilter(raw string) string {
	switch strings.TrimSpace(raw) {
	case "Draf", "Dipesan", "Selesai":
		return strings.TrimSpace(raw)
	default:
		return ""
	}
}

type parsedReceiveLine struct {
	itemID      int32
	receivedQty int32
	buyPrice    pgtype.Numeric
}

func parseReceiveItems(items []ReceiveRestockItemInput) ([]parsedReceiveLine, error) {
	if len(items) == 0 {
		return nil, &ValidationError{Message: "Masukkan minimal satu barang dengan jumlah diterima lebih dari nol."}
	}
	seen := make(map[int32]struct{}, len(items))
	parsed := make([]parsedReceiveLine, 0, len(items))

	for _, item := range items {
		if item.ItemID <= 0 {
			return nil, &ValidationError{Message: "Pilihan barang tidak valid."}
		}
		if _, dup := seen[item.ItemID]; dup {
			return nil, &ValidationError{Message: "Terdapat barang ganda pada konfirmasi penerimaan."}
		}
		seen[item.ItemID] = struct{}{}

		if item.ReceivedQty < 0 {
			return nil, &ValidationError{Message: "Jumlah diterima tidak boleh kurang dari nol."}
		}
		var price pgtype.Numeric
		if strings.TrimSpace(item.UpdatedBuyPrice) != "" && item.ReceivedQty > 0 {
			hundredths, err := ParseRestockPriceHundredths(item.UpdatedBuyPrice, "Harga beli terbaru")
			if err != nil {
				return nil, err
			}
			price = restockNumericFromHundredths(hundredths)
		} else if strings.TrimSpace(item.UpdatedBuyPrice) != "" {
			if _, err := ParseRestockPriceHundredths(item.UpdatedBuyPrice, "Harga beli terbaru"); err != nil {
				return nil, err
			}
		}

		parsed = append(parsed, parsedReceiveLine{
			itemID:      item.ItemID,
			receivedQty: item.ReceivedQty,
			buyPrice:    price,
		})
	}
	return parsed, nil
}

func validateCreateItems(items []CreateRestockItemInput) ([]int32, []int32, error) {
	seenItems := make(map[int32]struct{}, len(items))
	seenSuppliers := make(map[int32]struct{})
	itemIDs := make([]int32, 0, len(items))
	supplierIDs := make([]int32, 0)

	for _, item := range items {
		if item.ItemID <= 0 {
			return nil, nil, &ValidationError{Message: "Pilihan barang tidak valid."}
		}
		if _, dup := seenItems[item.ItemID]; dup {
			return nil, nil, &ValidationError{Message: "Terdapat barang yang sama dipilih lebih dari satu kali."}
		}
		seenItems[item.ItemID] = struct{}{}
		itemIDs = append(itemIDs, item.ItemID)

		if item.Quantity <= 0 {
			return nil, nil, &ValidationError{Message: domain.ErrInvalidOrderQty.Error()}
		}
		if item.SupplierID < 0 {
			return nil, nil, &ValidationError{Message: "Pilihan pemasok tidak valid."}
		}
		if item.SupplierID > 0 {
			if _, exists := seenSuppliers[item.SupplierID]; !exists {
				seenSuppliers[item.SupplierID] = struct{}{}
				supplierIDs = append(supplierIDs, item.SupplierID)
			}
		}
	}

	slices.Sort(itemIDs)
	slices.Sort(supplierIDs)
	return itemIDs, supplierIDs, nil
}

func lockActiveItemsMap(ctx context.Context, q *sqlc.Queries, itemIDs []int32) (map[int32]sqlc.Barang, error) {
	rows, err := q.LockActiveBarangByIDs(ctx, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("lock selected items: %w", err)
	}
	byID := make(map[int32]sqlc.Barang, len(rows))
	for _, row := range rows {
		byID[row.IDBarang] = row
	}
	if len(byID) != len(itemIDs) {
		return nil, &ValidationError{Message: "Salah satu barang yang dipilih tidak ditemukan atau sudah nonaktif."}
	}
	return byID, nil
}

func lockActiveSuppliersMap(ctx context.Context, q *sqlc.Queries, supplierIDs []int32) (map[int32]sqlc.Pemasok, error) {
	byID := make(map[int32]sqlc.Pemasok, len(supplierIDs))
	if len(supplierIDs) == 0 {
		return byID, nil
	}
	rows, err := q.LockActivePemasokByIDs(ctx, supplierIDs)
	if err != nil {
		return nil, fmt.Errorf("lock selected suppliers: %w", err)
	}
	for _, row := range rows {
		byID[row.IDPemasok] = row
	}
	if len(byID) != len(supplierIDs) {
		return nil, &ValidationError{Message: "Salah satu pemasok yang dipilih tidak ditemukan atau sudah nonaktif."}
	}
	return byID, nil
}

func allocateDailyRestockDocNumber(ctx context.Context, q *sqlc.Queries, now time.Time) (string, error) {
	dayKey := domain.ToWIB(now).Format("20060102")
	if err := q.LockRestockDocDay(ctx, dayKey); err != nil {
		return "", fmt.Errorf("lock daily doc number sequence: %w", err)
	}
	prefix := "RST-" + dayKey + "-"
	lastDoc, err := q.GetLatestRestockDocNumberByPrefix(ctx, prefix)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("query latest restock doc number: %w", err)
	}
	return domain.NextRestockDocNumber(now, lastDoc), nil
}

func normalizeInitialPlanStatus(raw string) (sqlc.StatusRencanaRestock, error) {
	switch strings.TrimSpace(raw) {
	case "", "Draf":
		return sqlc.StatusRencanaRestockDraf, nil
	case "Dipesan":
		return sqlc.StatusRencanaRestockDipesan, nil
	default:
		return "", &ValidationError{Message: "Status awal rencana restock tidak valid."}
	}
}

func buildRestockPlanDetail(planRow sqlc.RencanaRestock, detailRows []sqlc.ListDetailRencanaRestockRow) (RestockPlanDetail, error) {
	totalHundredths, ok := restockNumericToHundredths(planRow.EstimasiTotalBiaya)
	if !ok {
		return RestockPlanDetail{}, fmt.Errorf("invalid plan total for %d", planRow.IDRencana)
	}

	var totalQty int32
	lines := make([]RestockPlanLine, 0, len(detailRows))
	for _, d := range detailRows {
		unitPrice, ok := restockNumericToHundredths(d.HargaBeliAcuan)
		if !ok {
			return RestockPlanDetail{}, fmt.Errorf("invalid detail unit price for %d", d.IDDetail)
		}
		currentPrice, ok := restockNumericToHundredths(d.HargaBeliBarang)
		if !ok {
			currentPrice = unitPrice
		}
		subtotal, ok := restockNumericToHundredths(d.SubtotalEstimasi)
		if !ok {
			return RestockPlanDetail{}, fmt.Errorf("invalid detail subtotal for %d", d.IDDetail)
		}
		totalQty += d.JumlahDisarankan

		lines = append(lines, RestockPlanLine{
			DetailID:                      d.IDDetail,
			ItemID:                        d.IDBarang,
			SupplierID:                    d.IDPemasok.Int32,
			ItemName:                      d.NamaBarang,
			Brand:                         d.Merek,
			Specification:                 d.SpesifikasiTeknis,
			CategoryName:                  d.NamaKategori,
			Unit:                          string(d.Satuan),
			SupplierName:                  d.NamaPemasok,
			SupplierChannel:               d.JenisJalurPemasok,
			CheckedStock:                  d.StokSaatDicek,
			CurrentStock:                  d.StokTerkini,
			MinimumStock:                  d.StokMinimum,
			Quantity:                      d.JumlahDisarankan,
			UnitPriceHundredths:           unitPrice,
			CurrentItemBuyPriceHundredths: currentPrice,
			SubtotalHundredths:            subtotal,
			ItemActive:                    d.BarangIsActive,
		})
	}

	return RestockPlanDetail{
		Summary: RestockPlanSummary{
			ID:                       planRow.IDRencana,
			DocumentNumber:           planRow.NomorDokumen,
			CreatedAt:                planRow.TanggalDibuat,
			Channel:                  string(planRow.JalurBelanja),
			Status:                   string(planRow.StatusRencana),
			EstimatedTotalHundredths: totalHundredths,
			Note:                     planRow.Catatan.String,
			ItemCount:                int32(len(lines)),
			TotalQuantity:            totalQty,
		},
		Lines: lines,
	}, nil
}

func restockNumericToHundredths(n pgtype.Numeric) (int64, bool) {
	if !n.Valid || n.Int == nil || n.NaN || n.InfinityModifier != pgtype.Finite {
		return 0, false
	}
	scaled := new(big.Int).Set(n.Int)
	shift := n.Exp + 2
	ten := big.NewInt(10)
	if shift > 0 {
		pow := new(big.Int).Exp(ten, big.NewInt(int64(shift)), nil)
		scaled.Mul(scaled, pow)
	} else if shift < 0 {
		pow := new(big.Int).Exp(ten, big.NewInt(int64(-shift)), nil)
		scaled.Quo(scaled, pow)
	}
	if !scaled.IsInt64() {
		return 0, false
	}
	return scaled.Int64(), true
}

func restockNumericFromHundredths(hundredths int64) pgtype.Numeric {
	return pgtype.Numeric{
		Int:   big.NewInt(hundredths),
		Exp:   -2,
		Valid: true,
	}
}

// Keep utf8 import used cleanly if further validation helpers expand; validateMasterText handles rune limits.
var _ = utf8.RuneCountInString
