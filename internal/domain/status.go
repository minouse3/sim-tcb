package domain

import "errors"

type StockStatus string

const (
	StockOut  StockStatus = "Habis"
	StockLow  StockStatus = "Menipis"
	StockSafe StockStatus = "Aman"
)

var (
	ErrNegativeStock      = errors.New("Stok terkini tidak boleh kurang dari nol.")
	ErrNegativeMinimum    = errors.New("Batas minimum tidak boleh kurang dari nol.")
	ErrTargetBelowMinimum = errors.New("Stok target harus sama dengan atau lebih besar dari batas minimum.")
)

func ClassifyStock(stock, minimum int32) StockStatus {
	switch {
	case stock == 0:
		return StockOut
	case stock <= minimum:
		return StockLow
	default:
		return StockSafe
	}
}

func ValidateStockThresholds(stock, minimum, target int32) error {
	switch {
	case stock < 0:
		return ErrNegativeStock
	case minimum < 0:
		return ErrNegativeMinimum
	case target < minimum:
		return ErrTargetBelowMinimum
	default:
		return nil
	}
}
