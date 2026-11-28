package domain

import (
	"errors"
	"math"
	"testing"
)

func TestSuggestedOrderQty(t *testing.T) {
	tests := []struct {
		name          string
		stock, target int32
		want          int32
	}{
		{"out of stock below target", 0, 20, 20},
		{"low stock below target", 4, 15, 11},
		{"stock equals target clamps to one", 5, 5, 1},
		{"zero stock and zero target clamps to one", 0, 0, 1},
		{"stock above target clamps to one", 12, 10, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SuggestedOrderQty(tt.stock, tt.target); got != tt.want {
				t.Fatalf("SuggestedOrderQty(%d, %d) = %d, want %d", tt.stock, tt.target, got, tt.want)
			}
		})
	}
}

func TestRestockLineSubtotal(t *testing.T) {
	tests := []struct {
		name                string
		qty                 int32
		unitPriceHundredths int64
		want                int64
		wantErr             error
	}{
		{"standard item", 12, 2400000, 28800000, nil},
		{"zero price allowed", 5, 0, 0, nil},
		{"fractional unit price", 3, 125050, 375150, nil},
		{"zero qty rejected", 0, 1000000, 0, ErrInvalidOrderQty},
		{"negative qty rejected", -2, 1000000, 0, ErrInvalidOrderQty},
		{"negative price rejected", 2, -100, 0, ErrNegativeUnitPrice},
		{"overflow int64 rejected", math.MaxInt32, 10000000000, 0, ErrMonetaryOverflow},
		{"exceeds numeric 14,2 rejected", 1000, 100000000000, 0, ErrMonetaryOverflow},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RestockLineSubtotal(tt.qty, tt.unitPriceHundredths)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("RestockLineSubtotal error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("RestockLineSubtotal(%d, %d) = %d, want %d", tt.qty, tt.unitPriceHundredths, got, tt.want)
			}
		})
	}
}

func TestRestockPlanTotal(t *testing.T) {
	tests := []struct {
		name      string
		subtotals []int64
		want      int64
		wantErr   error
	}{
		{"single line", []int64{28800000}, 28800000, nil},
		{"multiple lines", []int64{28800000, 15000000, 0}, 43800000, nil},
		{"empty plan rejected", nil, 0, ErrEmptyRestockPlan},
		{"negative subtotal rejected", []int64{100000, -1}, 0, ErrNegativeUnitPrice},
		{"total exceeds numeric 14,2 rejected", []int64{MaxNumeric14_2Hundredths, 1}, 0, ErrMonetaryOverflow},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RestockPlanTotal(tt.subtotals)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("RestockPlanTotal error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("RestockPlanTotal(%v) = %d, want %d", tt.subtotals, got, tt.want)
			}
		})
	}
}

func TestResolvePlanChannel(t *testing.T) {
	tests := []struct {
		name     string
		channels []ProcurementChannel
		want     PlanChannel
		wantErr  error
	}{
		{
			name:     "all sales pemasok",
			channels: []ProcurementChannel{ChannelSalesPemasok, ChannelSalesPemasok},
			want:     PlanChannelSalesPemasok,
		},
		{
			name:     "all grosir distributor",
			channels: []ProcurementChannel{ChannelGrosirDistributor},
			want:     PlanChannelGrosirDistributor,
		},
		{
			name:     "all marketplace",
			channels: []ProcurementChannel{ChannelMarketplace, ChannelMarketplace},
			want:     PlanChannelMarketplace,
		},
		{
			name:     "mixed distinct channels",
			channels: []ProcurementChannel{ChannelSalesPemasok, ChannelMarketplace},
			want:     PlanChannelCampuran,
		},
		{
			name:     "assigned and unassigned channels resolve to campuran",
			channels: []ProcurementChannel{ChannelGrosirDistributor, ""},
			want:     PlanChannelCampuran,
		},
		{
			name:     "all unassigned channels resolve to campuran",
			channels: []ProcurementChannel{"", ""},
			want:     PlanChannelCampuran,
		},
		{
			name:     "empty slice rejected",
			channels: nil,
			wantErr:  ErrEmptyRestockPlan,
		},
		{
			name:     "invalid channel rejected",
			channels: []ProcurementChannel{ChannelSalesPemasok, "Toko Sebelah"},
			wantErr:  ErrInvalidProcurementChannel,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolvePlanChannel(tt.channels)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ResolvePlanChannel error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("ResolvePlanChannel(%v) = %q, want %q", tt.channels, got, tt.want)
			}
		})
	}
}

func TestChannelValidators(t *testing.T) {
	if !IsValidProcurementChannel(ChannelSalesPemasok) ||
		!IsValidProcurementChannel(ChannelGrosirDistributor) ||
		!IsValidProcurementChannel(ChannelMarketplace) {
		t.Fatal("expected all 3 procurement channels to be valid")
	}
	if IsValidProcurementChannel(ProcurementChannel(PlanChannelCampuran)) || IsValidProcurementChannel("") {
		t.Fatal("did not expect Campuran or empty to be valid supplier procurement channel")
	}

	for _, ch := range []PlanChannel{
		PlanChannelSalesPemasok,
		PlanChannelGrosirDistributor,
		PlanChannelMarketplace,
		PlanChannelCampuran,
	} {
		if !IsValidPlanChannel(ch) {
			t.Fatalf("expected plan channel %q to be valid", ch)
		}
	}
	if IsValidPlanChannel("Lainnya") || IsValidPlanChannel("") {
		t.Fatal("expected unknown or empty plan channel to be invalid")
	}
}
