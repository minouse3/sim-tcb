package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/db/sqlc"
	"sim-tcb/internal/domain"
)

var ErrReportRestockPlanNotFound = errors.New("rencana restock tidak ditemukan")

type ReportFilter struct {
	CategoryID int32
	Status     string
}

type ReportCategoryOption struct {
	ID   int32
	Name string
}

type StockReportRow struct {
	No                   int
	IDBarang             int32
	NamaBarang           string
	SpesifikasiTeknis    string
	NamaKategori         string
	Merek                string
	Satuan               string
	HargaBeliHundredths  int64
	HargaJualHundredths  int64
	NilaiModalHundredths int64
	StokTerkini          int32
	StokMinimum          int32
	StatusStok           string
}

type StockReport struct {
	PrintedAt              time.Time
	PrintedAtText          string
	FilterSummary          string
	CategoryID             int32
	Status                 string
	Items                  []StockReportRow
	TotalItems             int
	TotalAman              int
	TotalMenipis           int
	TotalHabis             int
	TotalStockUnits        int64
	TotalCapitalHundredths int64
}

type ReportRestockPlanSummary struct {
	ID                      int32
	NomorDokumen            string
	TanggalDibuat           time.Time
	TanggalText             string
	JalurBelanja            string
	StatusRencana           string
	JumlahItem              int32
	EstimasiTotalHundredths int64
	Catatan                 string
}

type RestockReportRow struct {
	No                         int
	IDBarang                   int32
	NamaBarang                 string
	SpesifikasiTeknis          string
	Merek                      string
	Satuan                     string
	StokSaatDicek              int32
	StokMinimum                int32
	JumlahDisarankan           int32
	HargaBeliAcuanHundredths   int64
	SubtotalEstimasiHundredths int64
	NamaPemasok                string
	JenisJalur                 string
}

type RestockReport struct {
	IsLiveSnapshot          bool
	ID                      int32
	NomorDokumen            string
	TanggalDibuat           time.Time
	TanggalText             string
	PrintedAt               time.Time
	PrintedAtText           string
	JalurBelanja            string
	StatusRencana           string
	Catatan                 string
	Items                   []RestockReportRow
	TotalItems              int
	TotalQty                int64
	EstimasiTotalHundredths int64
	ChannelNotes            []string
}

type CategoryRecapRow struct {
	No                           int
	IDKategori                   int32
	NamaKategori                 string
	JumlahItem                   int32
	ItemAman                     int32
	ItemKritis                   int32
	EstimasiNilaiModalHundredths int64
}

type CategoryRecapReport struct {
	PrintedAt                    time.Time
	PrintedAtText                string
	FilterSummary                string
	Rows                         []CategoryRecapRow
	TotalItems                   int32
	TotalAman                    int32
	TotalKritis                  int32
	GrandTotalCapitalHundredths  int64
}

type ReportService struct {
	q   *sqlc.Queries
	now func() time.Time
}

func NewReportService(pool *pgxpool.Pool) *ReportService {
	return &ReportService{
		q:   sqlc.New(pool),
		now: time.Now,
	}
}

func (s *ReportService) ListCategories(ctx context.Context) ([]ReportCategoryOption, error) {
	rows, err := s.q.ListReportCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list report categories: %w", err)
	}
	options := make([]ReportCategoryOption, 0, len(rows))
	for _, row := range rows {
		options = append(options, ReportCategoryOption{
			ID:   row.IDKategori,
			Name: row.NamaKategori,
		})
	}
	return options, nil
}

func (s *ReportService) GetStockReport(ctx context.Context, filter ReportFilter) (StockReport, error) {
	normalized := NormalizeReportFilter(filter)

	categoryName := ""
	if normalized.CategoryID > 0 {
		name, err := s.q.GetReportCategoryName(ctx, normalized.CategoryID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return StockReport{}, fmt.Errorf("get report category name: %w", err)
		}
		categoryName = name
	}

	rawRows, err := s.q.ListReportStockItems(ctx, sqlc.ListReportStockItemsParams{
		IDKategori: normalized.CategoryID,
		Status:     normalized.Status,
	})
	if err != nil {
		return StockReport{}, fmt.Errorf("list report stock items: %w", err)
	}

	rows := make([]StockReportRow, 0, len(rawRows))
	for i, row := range rawRows {
		buy, _ := itemPriceHundredths(row.HargaBeli)
		sell, _ := itemPriceHundredths(row.HargaJual)
		capital := int64(row.StokTerkini) * buy
		status := string(domain.ClassifyStock(row.StokTerkini, row.StokMinimum))
		rows = append(rows, StockReportRow{
			No:                   i + 1,
			IDBarang:             row.IDBarang,
			NamaBarang:           row.NamaBarang,
			SpesifikasiTeknis:    row.SpesifikasiTeknis,
			NamaKategori:         row.NamaKategori,
			Merek:                row.Merek,
			Satuan:               string(row.Satuan),
			HargaBeliHundredths:  buy,
			HargaJualHundredths:  sell,
			NilaiModalHundredths: capital,
			StokTerkini:          row.StokTerkini,
			StokMinimum:          row.StokMinimum,
			StatusStok:           status,
		})
	}

	return BuildStockReport(rows, normalized, categoryName, s.now()), nil
}

func (s *ReportService) ListRestockPlans(ctx context.Context) ([]ReportRestockPlanSummary, error) {
	rawPlans, err := s.q.ListReportRestockPlans(ctx)
	if err != nil {
		return nil, fmt.Errorf("list report restock plans: %w", err)
	}

	plans := make([]ReportRestockPlanSummary, 0, len(rawPlans))
	for _, plan := range rawPlans {
		total, _ := itemPriceHundredths(plan.EstimasiTotalBiaya)
		plans = append(plans, ReportRestockPlanSummary{
			ID:                      plan.IDRencana,
			NomorDokumen:            plan.NomorDokumen,
			TanggalDibuat:           plan.TanggalDibuat,
			TanggalText:             FormatWIBTimestamp(plan.TanggalDibuat),
			JalurBelanja:            string(plan.JalurBelanja),
			StatusRencana:           string(plan.StatusRencana),
			JumlahItem:              plan.JumlahItem,
			EstimasiTotalHundredths: total,
			Catatan:                 plan.Catatan,
		})
	}
	return plans, nil
}

func (s *ReportService) GetRestockPlanReport(ctx context.Context, planID int32) (RestockReport, error) {
	if planID <= 0 {
		return RestockReport{}, ErrReportRestockPlanNotFound
	}
	header, err := s.q.GetReportRestockPlanHeader(ctx, planID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RestockReport{}, ErrReportRestockPlanNotFound
		}
		return RestockReport{}, fmt.Errorf("get report restock plan header: %w", err)
	}

	rawItems, err := s.q.ListReportRestockPlanItems(ctx, planID)
	if err != nil {
		return RestockReport{}, fmt.Errorf("list report restock plan items: %w", err)
	}

	items := make([]RestockReportRow, 0, len(rawItems))
	for i, item := range rawItems {
		price, _ := itemPriceHundredths(item.HargaBeliAcuan)
		subtotal, ok := itemPriceHundredths(item.SubtotalEstimasi)
		if !ok {
			subtotal = int64(item.JumlahDisarankan) * price
		}
		items = append(items, RestockReportRow{
			No:                         i + 1,
			IDBarang:                   item.IDBarang,
			NamaBarang:                 item.NamaBarang,
			SpesifikasiTeknis:          item.SpesifikasiTeknis,
			Merek:                      item.Merek,
			Satuan:                     string(item.Satuan),
			StokSaatDicek:              item.StokSaatDicek,
			StokMinimum:                item.StokMinimum,
			JumlahDisarankan:           item.JumlahDisarankan,
			HargaBeliAcuanHundredths:   price,
			SubtotalEstimasiHundredths: subtotal,
			NamaPemasok:                item.NamaPemasok,
			JenisJalur:                 item.JenisJalur,
		})
	}

	report := BuildRestockReport(
		false,
		header.IDRencana,
		header.NomorDokumen,
		header.TanggalDibuat,
		string(header.JalurBelanja),
		string(header.StatusRencana),
		header.Catatan,
		items,
		s.now(),
	)
	if storedTotal, ok := itemPriceHundredths(header.EstimasiTotalBiaya); ok && storedTotal > 0 {
		report.EstimasiTotalHundredths = storedTotal
	}
	return report, nil
}

func (s *ReportService) GetLiveRestockReport(ctx context.Context) (RestockReport, error) {
	rawItems, err := s.q.ListReportLiveRestockItems(ctx)
	if err != nil {
		return RestockReport{}, fmt.Errorf("list live restock report items: %w", err)
	}

	now := s.now()
	items := make([]RestockReportRow, 0, len(rawItems))
	for i, item := range rawItems {
		qty := SuggestedRestockQty(item.StokTarget, item.StokTerkini)
		price, _ := itemPriceHundredths(item.HargaBeli)
		subtotal := int64(qty) * price
		items = append(items, RestockReportRow{
			No:                         i + 1,
			IDBarang:                   item.IDBarang,
			NamaBarang:                 item.NamaBarang,
			SpesifikasiTeknis:          item.SpesifikasiTeknis,
			Merek:                      item.Merek,
			Satuan:                     string(item.Satuan),
			StokSaatDicek:              item.StokTerkini,
			StokMinimum:                item.StokMinimum,
			JumlahDisarankan:           qty,
			HargaBeliAcuanHundredths:   price,
			SubtotalEstimasiHundredths: subtotal,
			NamaPemasok:                item.NamaPemasok,
			JenisJalur:                 item.JenisJalur,
		})
	}

	docNo := fmt.Sprintf("RST-%s-LIVE", FormatWIBFilenameDate(now))
	channel := ResolveRestockChannel(items)
	return BuildRestockReport(
		true,
		0,
		docNo,
		now,
		channel,
		"Rekomendasi Aktif",
		"",
		items,
		now,
	), nil
}

func (s *ReportService) GetCategoryRecapReport(ctx context.Context) (CategoryRecapReport, error) {
	rawRows, err := s.q.ListReportCategoryRecap(ctx)
	if err != nil {
		return CategoryRecapReport{}, fmt.Errorf("list category recap report: %w", err)
	}

	rows := make([]CategoryRecapRow, 0, len(rawRows))
	for i, row := range rawRows {
		capital, _ := itemPriceHundredths(row.EstimasiNilaiModal)
		rows = append(rows, CategoryRecapRow{
			No:                           i + 1,
			IDKategori:                   row.IDKategori,
			NamaKategori:                 row.NamaKategori,
			JumlahItem:                   row.JumlahItem,
			ItemAman:                     row.ItemAman,
			ItemKritis:                   row.ItemKritis,
			EstimasiNilaiModalHundredths: capital,
		})
	}

	return BuildCategoryRecapReport(rows, s.now()), nil
}

// NormalizeReportFilter restricts status and category filter parameters to valid values.
func NormalizeReportFilter(filter ReportFilter) ReportFilter {
	if filter.CategoryID < 0 {
		filter.CategoryID = 0
	}
	switch filter.Status {
	case string(domain.StockOut), string(domain.StockLow), string(domain.StockSafe):
	default:
		filter.Status = ""
	}
	return filter
}

// SuggestedRestockQty implements PRD 6.2: MAX(stok_target - stok_terkini, 1).
func SuggestedRestockQty(target, current int32) int32 {
	diff := target - current
	if diff < 1 {
		return 1
	}
	return diff
}

// BuildStockReport aggregates stock counts and capital valuation using exact integer arithmetic.
func BuildStockReport(rows []StockReportRow, filter ReportFilter, categoryName string, printedAt time.Time) StockReport {
	var totalAman, totalMenipis, totalHabis int
	var totalUnits int64
	var totalCapital int64

	for i := range rows {
		rows[i].No = i + 1
		totalUnits += int64(rows[i].StokTerkini)
		totalCapital += rows[i].NilaiModalHundredths
		switch rows[i].StatusStok {
		case string(domain.StockOut):
			totalHabis++
		case string(domain.StockLow):
			totalMenipis++
		default:
			totalAman++
		}
	}

	return StockReport{
		PrintedAt:              printedAt,
		PrintedAtText:          FormatWIBTimestamp(printedAt),
		FilterSummary:          BuildStockFilterSummary(filter, categoryName),
		CategoryID:             filter.CategoryID,
		Status:                 filter.Status,
		Items:                  rows,
		TotalItems:             len(rows),
		TotalAman:              totalAman,
		TotalMenipis:           totalMenipis,
		TotalHabis:             totalHabis,
		TotalStockUnits:        totalUnits,
		TotalCapitalHundredths: totalCapital,
	}
}

// BuildStockFilterSummary builds a clear Bahasa Indonesia active-filter string for print/PDF metadata.
func BuildStockFilterSummary(filter ReportFilter, categoryName string) string {
	parts := make([]string, 0, 2)
	if filter.CategoryID > 0 {
		if categoryName != "" {
			parts = append(parts, "Kategori: "+categoryName)
		} else {
			parts = append(parts, fmt.Sprintf("Kategori #%d", filter.CategoryID))
		}
	} else {
		parts = append(parts, "Semua Kategori")
	}
	if filter.Status != "" {
		parts = append(parts, "Status: "+filter.Status)
	} else {
		parts = append(parts, "Semua Status")
	}
	return strings.Join(parts, ", ")
}

// BuildRestockReport aggregates line items, total estimated cost, and procurement channel summary notes.
func BuildRestockReport(
	isLive bool,
	id int32,
	docNo string,
	createdAt time.Time,
	channel string,
	status string,
	note string,
	items []RestockReportRow,
	printedAt time.Time,
) RestockReport {
	var totalQty int64
	var totalCost int64
	for i := range items {
		items[i].No = i + 1
		totalQty += int64(items[i].JumlahDisarankan)
		totalCost += items[i].SubtotalEstimasiHundredths
	}

	return RestockReport{
		IsLiveSnapshot:          isLive,
		ID:                      id,
		NomorDokumen:            docNo,
		TanggalDibuat:           createdAt,
		TanggalText:             FormatWIBTimestamp(createdAt),
		PrintedAt:               printedAt,
		PrintedAtText:           FormatWIBTimestamp(printedAt),
		JalurBelanja:            channel,
		StatusRencana:           status,
		Catatan:                 strings.TrimSpace(note),
		Items:                   items,
		TotalItems:              len(items),
		TotalQty:                totalQty,
		EstimasiTotalHundredths: totalCost,
		ChannelNotes:            BuildRestockChannelNotes(items),
	}
}

// ResolveRestockChannel resolves single-channel vs. Campuran across restock line items per PRD 6.3.
func ResolveRestockChannel(items []RestockReportRow) string {
	seen := make(map[string]struct{})
	var last string
	for _, item := range items {
		if item.JenisJalur == "" {
			continue
		}
		seen[item.JenisJalur] = struct{}{}
		last = item.JenisJalur
	}
	switch len(seen) {
	case 0:
		return "Campuran"
	case 1:
		return last
	default:
		return "Campuran"
	}
}

// BuildRestockChannelNotes summarizes item counts and supplier channels for the Report 2 footer.
func BuildRestockChannelNotes(items []RestockReportRow) []string {
	type channelAgg struct {
		count     int
		suppliers map[string]struct{}
	}
	grouped := make(map[string]*channelAgg)
	for _, item := range items {
		ch := item.JenisJalur
		if ch == "" {
			ch = "Belum Ditentukan"
		}
		agg, ok := grouped[ch]
		if !ok {
			agg = &channelAgg{suppliers: make(map[string]struct{})}
			grouped[ch] = agg
		}
		agg.count++
		if item.NamaPemasok != "" {
			agg.suppliers[item.NamaPemasok] = struct{}{}
		}
	}

	keys := make([]string, 0, len(grouped))
	for k := range grouped {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	notes := make([]string, 0, len(keys))
	for _, ch := range keys {
		agg := grouped[ch]
		supNames := make([]string, 0, len(agg.suppliers))
		for name := range agg.suppliers {
			supNames = append(supNames, name)
		}
		sort.Strings(supNames)
		if len(supNames) > 0 {
			notes = append(notes, fmt.Sprintf("%s: %d item (%s)", ch, agg.count, strings.Join(supNames, ", ")))
		} else {
			notes = append(notes, fmt.Sprintf("%s: %d item", ch, agg.count))
		}
	}
	return notes
}

// BuildCategoryRecapReport aggregates grand totals across all active categories using exact integer arithmetic.
func BuildCategoryRecapReport(rows []CategoryRecapRow, printedAt time.Time) CategoryRecapReport {
	var totalItems, totalAman, totalKritis int32
	var grandTotal int64

	for i := range rows {
		rows[i].No = i + 1
		totalItems += rows[i].JumlahItem
		totalAman += rows[i].ItemAman
		totalKritis += rows[i].ItemKritis
		grandTotal += rows[i].EstimasiNilaiModalHundredths
	}

	return CategoryRecapReport{
		PrintedAt:                   printedAt,
		PrintedAtText:               FormatWIBTimestamp(printedAt),
		FilterSummary:               "Seluruh Kategori Aktif",
		Rows:                        rows,
		TotalItems:                  totalItems,
		TotalAman:                   totalAman,
		TotalKritis:                 totalKritis,
		GrandTotalCapitalHundredths: grandTotal,
	}
}
