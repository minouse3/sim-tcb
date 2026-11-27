package service

import (
	"testing"
	"time"
)

func TestBuildDashboardKPI_ComputesPercentagesAndCriticalCount(t *testing.T) {
	ts := time.Date(2026, 11, 28, 3, 15, 0, 0, time.UTC) // 10:15 WIB
	kpi := BuildDashboardKPI(248, 216, 24, 8, 7, ts)

	if kpi.TotalKritis != 32 {
		t.Fatalf("expected TotalKritis=32, got %d", kpi.TotalKritis)
	}
	if kpi.PersenAman != 87 {
		t.Fatalf("expected PersenAman=87, got %d", kpi.PersenAman)
	}
	if kpi.PembaruanTerakhir != "28 Nov 2026, 10:15 WIB" {
		t.Fatalf("unexpected WIB timestamp: %q", kpi.PembaruanTerakhir)
	}
}

func TestBuildDashboardKPI_EmptyInventory(t *testing.T) {
	kpi := BuildDashboardKPI(0, 0, 0, 0, 0, time.Unix(0, 0).UTC())
	if kpi.PersenAman != 0 {
		t.Fatalf("expected PersenAman=0 on empty inventory, got %d", kpi.PersenAman)
	}
	if kpi.PembaruanTerakhir != "-" {
		t.Fatalf("expected '-' for epoch timestamp, got %q", kpi.PembaruanTerakhir)
	}
}
