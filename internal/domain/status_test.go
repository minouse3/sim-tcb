package domain

import (
	"errors"
	"testing"
)

func TestClassifyStock(t *testing.T) {
	tests := []struct {
		name           string
		stock, minimum int32
		want           StockStatus
	}{
		{"zero stock and zero minimum", 0, 0, StockOut},
		{"zero stock", 0, 5, StockOut},
		{"below minimum", 3, 5, StockLow},
		{"at minimum", 5, 5, StockLow},
		{"above minimum", 6, 5, StockSafe},
		{"positive stock and zero minimum", 1, 0, StockSafe},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClassifyStock(tt.stock, tt.minimum); got != tt.want {
				t.Fatalf("ClassifyStock(%d, %d) = %q, want %q", tt.stock, tt.minimum, got, tt.want)
			}
		})
	}
}

func TestValidateStockThresholds(t *testing.T) {
	tests := []struct {
		name                   string
		stock, minimum, target int32
		want                   error
	}{
		{"negative stock", -1, 0, 0, ErrNegativeStock},
		{"negative minimum", 0, -1, 0, ErrNegativeMinimum},
		{"target below minimum", 5, 3, 2, ErrTargetBelowMinimum},
		{"target equals minimum", 8, 3, 3, nil},
		{"all zero", 0, 0, 0, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateStockThresholds(tt.stock, tt.minimum, tt.target); !errors.Is(got, tt.want) {
				t.Fatalf("ValidateStockThresholds(%d, %d, %d) = %v, want %v", tt.stock, tt.minimum, tt.target, got, tt.want)
			}
		})
	}
}
