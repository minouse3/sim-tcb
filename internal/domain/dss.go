package domain

import (
	"errors"
	"math"
)

// MaxNumeric14_2Hundredths is the largest value storable in PostgreSQL NUMERIC(14,2) expressed in hundredths.
const MaxNumeric14_2Hundredths int64 = 99_999_999_999_999

// ProcurementChannel represents the three valid supplier procurement channels.
type ProcurementChannel string

const (
	ChannelSalesPemasok      ProcurementChannel = "Sales Pemasok"
	ChannelGrosirDistributor ProcurementChannel = "Grosir/Distributor"
	ChannelMarketplace       ProcurementChannel = "Marketplace"
)

// PlanChannel represents the four valid procurement channels stored on rencana_restock.
type PlanChannel string

const (
	PlanChannelSalesPemasok      PlanChannel = "Sales Pemasok"
	PlanChannelGrosirDistributor PlanChannel = "Grosir/Distributor"
	PlanChannelMarketplace       PlanChannel = "Marketplace"
	PlanChannelCampuran          PlanChannel = "Campuran"
)

var (
	ErrInvalidOrderQty           = errors.New("Jumlah beli harus lebih dari nol.")
	ErrNegativeUnitPrice         = errors.New("Harga beli acuan tidak boleh kurang dari nol.")
	ErrEmptyRestockPlan          = errors.New("Pilih minimal satu barang untuk membuat rencana restock.")
	ErrInvalidProcurementChannel = errors.New("Jalur belanja pemasok tidak valid.")
	ErrInvalidPlanChannel        = errors.New("Jalur belanja rencana tidak valid.")
	ErrMonetaryOverflow          = errors.New("Total estimasi biaya melebihi batas maksimum.")
)

// SuggestedOrderQty computes MAX(stok_target - stok_terkini, 1) without integer overflow.
func SuggestedOrderQty(stock, target int32) int32 {
	diff := int64(target) - int64(stock)
	if diff < 1 {
		return 1
	}
	if diff > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(diff)
}

// RestockLineSubtotal computes exact line subtotal in hundredths of Rupiah.
func RestockLineSubtotal(qty int32, unitPriceHundredths int64) (int64, error) {
	if qty <= 0 {
		return 0, ErrInvalidOrderQty
	}
	if unitPriceHundredths < 0 {
		return 0, ErrNegativeUnitPrice
	}
	if unitPriceHundredths == 0 {
		return 0, nil
	}
	if int64(qty) > MaxNumeric14_2Hundredths/unitPriceHundredths {
		return 0, ErrMonetaryOverflow
	}
	return int64(qty) * unitPriceHundredths, nil
}

// RestockPlanTotal sums line subtotals in hundredths of Rupiah with NUMERIC(14,2) overflow protection.
func RestockPlanTotal(subtotals []int64) (int64, error) {
	if len(subtotals) == 0 {
		return 0, ErrEmptyRestockPlan
	}
	var total int64
	for _, subtotal := range subtotals {
		if subtotal < 0 {
			return 0, ErrNegativeUnitPrice
		}
		if subtotal > MaxNumeric14_2Hundredths-total {
			return 0, ErrMonetaryOverflow
		}
		total += subtotal
	}
	return total, nil
}

// IsValidProcurementChannel reports whether channel matches one of the three supplier procurement channels.
func IsValidProcurementChannel(channel ProcurementChannel) bool {
	switch channel {
	case ChannelSalesPemasok, ChannelGrosirDistributor, ChannelMarketplace:
		return true
	default:
		return false
	}
}

// IsValidPlanChannel reports whether channel matches one of the four plan procurement channels.
func IsValidPlanChannel(channel PlanChannel) bool {
	switch channel {
	case PlanChannelSalesPemasok, PlanChannelGrosirDistributor, PlanChannelMarketplace, PlanChannelCampuran:
		return true
	default:
		return false
	}
}

// ResolvePlanChannel resolves a single shared channel across selected items or falls back to Campuran.
func ResolvePlanChannel(channels []ProcurementChannel) (PlanChannel, error) {
	if len(channels) == 0 {
		return "", ErrEmptyRestockPlan
	}

	var common ProcurementChannel
	hasUnassigned := false
	mixed := false

	for _, ch := range channels {
		if ch == "" {
			hasUnassigned = true
			continue
		}
		if !IsValidProcurementChannel(ch) {
			return "", ErrInvalidProcurementChannel
		}
		if common == "" {
			common = ch
			continue
		}
		if ch != common {
			mixed = true
		}
	}

	if hasUnassigned || mixed || common == "" {
		return PlanChannelCampuran, nil
	}
	return PlanChannel(common), nil
}
