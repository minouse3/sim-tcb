package service

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sim-tcb/internal/db/sqlc"
)

const dashboardPriorityLimit int32 = 10

var wibLocation = time.FixedZone("WIB", 7*3600)

var indonesianMonths = [...]string{
	"",
	"Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
	"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
}

type DashboardKPI struct {
	TotalBarang       int32
	StokAman          int32
	StokMenipis       int32
	StokHabis         int32
	TotalKritis       int32
	KategoriAktif     int32
	PersenAman        int
	PembaruanTerakhir string
}

type PriorityItem struct {
	IDBarang          int32
	NamaBarang        string
	Merek             string
	SpesifikasiTeknis string
	NamaKategori      string
	Satuan            string
	StokTerkini       int32
	StokMinimum       int32
	StatusStok        string
}

type DashboardSummary struct {
	KPI           DashboardKPI
	PriorityItems []PriorityItem
}

type DashboardService struct {
	q *sqlc.Queries
}

func NewDashboardService(pool *pgxpool.Pool) *DashboardService {
	return &DashboardService{q: sqlc.New(pool)}
}

func (s *DashboardService) GetSummary(ctx context.Context) (DashboardSummary, error) {
	rawKPI, err := s.q.GetDashboardKPI(ctx)
	if err != nil {
		return DashboardSummary{}, fmt.Errorf("query dashboard kpi: %w", err)
	}

	rawItems, err := s.q.ListPriorityRestockItems(ctx, dashboardPriorityLimit)
	if err != nil {
		return DashboardSummary{}, fmt.Errorf("query priority items: %w", err)
	}

	kpi := BuildDashboardKPI(
		rawKPI.TotalBarang,
		rawKPI.StokAman,
		rawKPI.StokMenipis,
		rawKPI.StokHabis,
		rawKPI.KategoriAktif,
		rawKPI.PembaruanTerakhir,
	)

	items := make([]PriorityItem, 0, len(rawItems))
	for _, row := range rawItems {
		items = append(items, PriorityItem{
			IDBarang:          row.IDBarang,
			NamaBarang:        row.NamaBarang,
			Merek:             row.Merek,
			SpesifikasiTeknis: row.SpesifikasiTeknis,
			NamaKategori:      row.NamaKategori,
			Satuan:            string(row.Satuan),
			StokTerkini:       row.StokTerkini,
			StokMinimum:       row.StokMinimum,
			StatusStok:        row.StatusStok,
		})
	}

	return DashboardSummary{
		KPI:           kpi,
		PriorityItems: items,
	}, nil
}

// BuildDashboardKPI computes derived KPI figures deterministically using integer arithmetic.
func BuildDashboardKPI(total, aman, menipis, habis, kategoriAktif int32, lastUpdated time.Time) DashboardKPI {
	persenAman := 0
	if total > 0 {
		persenAman = int((int64(aman)*100 + int64(total)/2) / int64(total))
	}

	return DashboardKPI{
		TotalBarang:       total,
		StokAman:          aman,
		StokMenipis:       menipis,
		StokHabis:         habis,
		TotalKritis:       menipis + habis,
		KategoriAktif:     kategoriAktif,
		PersenAman:        persenAman,
		PembaruanTerakhir: FormatWIBTimestamp(lastUpdated),
	}
}

func FormatWIBTimestamp(t time.Time) string {
	if t.IsZero() || t.Unix() <= 0 {
		return "-"
	}
	local := t.In(wibLocation)
	return fmt.Sprintf("%02d %s %d, %02d:%02d WIB", local.Day(), indonesianMonths[local.Month()], local.Year(), local.Hour(), local.Minute())
}
