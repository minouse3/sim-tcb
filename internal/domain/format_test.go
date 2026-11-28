package domain

import (
	"errors"
	"testing"
	"time"
)

func TestFormatRupiah(t *testing.T) {
	tests := []struct {
		name   string
		amount int64
		want   string
	}{
		{"zero", 0, "Rp 0"},
		{"single digit", 5, "Rp 5"},
		{"hundreds", 750, "Rp 750"},
		{"thousands", 24000, "Rp 24.000"},
		{"millions", 83000000, "Rp 83.000.000"},
		{"non-round thousands", 1234567, "Rp 1.234.567"},
		{"negative", -15000, "-Rp 15.000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatRupiah(tt.amount); got != tt.want {
				t.Fatalf("FormatRupiah(%d) = %q, want %q", tt.amount, got, tt.want)
			}
		})
	}
}

func TestFormatRupiahHundredths(t *testing.T) {
	tests := []struct {
		name       string
		hundredths int64
		want       string
	}{
		{"zero", 0, "Rp 0"},
		{"whole rupiah omits trailing zeros", 1000000, "Rp 10.000"},
		{"whole millions", 8300000000, "Rp 83.000.000"},
		{"fifty cents", 1000050, "Rp 10.000,50"},
		{"five cents preserves leading zero", 1000005, "Rp 10.000,05"},
		{"sub-rupiah fraction", 75, "Rp 0,75"},
		{"negative whole", -2400000, "-Rp 24.000"},
		{"negative fractional", -1050, "-Rp 10,50"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatRupiahHundredths(tt.hundredths); got != tt.want {
				t.Fatalf("FormatRupiahHundredths(%d) = %q, want %q", tt.hundredths, got, tt.want)
			}
		})
	}
}

func TestFormatRupiahInputHundredths(t *testing.T) {
	tests := []struct {
		name       string
		hundredths int64
		want       string
	}{
		{"zero", 0, "0"},
		{"whole rupiah omits trailing .00", 1000000, "10.000"},
		{"with cents", 2450075, "24.500,75"},
		{"negative clamps to zero", -500, "0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatRupiahInputHundredths(tt.hundredths); got != tt.want {
				t.Fatalf("FormatRupiahInputHundredths(%d) = %q, want %q", tt.hundredths, got, tt.want)
			}
		})
	}
}

func TestFormatWIB(t *testing.T) {
	utcMidnight := time.Date(2026, 11, 28, 17, 30, 0, 0, time.UTC) // 29 Nov 2026, 00:30 WIB
	utcMorning := time.Date(2026, 5, 1, 2, 5, 0, 0, time.UTC)     // 01 Mei 2026, 09:05 WIB

	if got := FormatWIBDate(utcMidnight); got != "29 Nov 2026" {
		t.Fatalf("FormatWIBDate(utcMidnight) = %q, want %q", got, "29 Nov 2026")
	}
	if got := FormatWIBDateTime(utcMidnight); got != "29 Nov 2026, 00:30 WIB" {
		t.Fatalf("FormatWIBDateTime(utcMidnight) = %q, want %q", got, "29 Nov 2026, 00:30 WIB")
	}
	if got := FormatWIBDate(utcMorning); got != "01 Mei 2026" {
		t.Fatalf("FormatWIBDate(utcMorning) = %q, want %q", got, "01 Mei 2026")
	}
	if got := FormatWIBDateTime(utcMorning); got != "01 Mei 2026, 09:05 WIB" {
		t.Fatalf("FormatWIBDateTime(utcMorning) = %q, want %q", got, "01 Mei 2026, 09:05 WIB")
	}
	if got := FormatWIBDate(time.Time{}); got != "-" {
		t.Fatalf("FormatWIBDate(zero) = %q, want %q", got, "-")
	}
	if got := FormatWIBDateTime(time.Unix(0, 0).UTC()); got != "-" {
		t.Fatalf("FormatWIBDateTime(epoch) = %q, want %q", got, "-")
	}
}

func TestFormatRestockDocNumber(t *testing.T) {
	// 2026-11-28 18:00 UTC is 2026-11-29 01:00 WIB.
	ts := time.Date(2026, 11, 28, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		seq     int
		want    string
		wantErr error
	}{
		{"first document", 1, "RST-20261129-01", nil},
		{"two digits", 12, "RST-20261129-12", nil},
		{"three digits", 105, "RST-20261129-105", nil},
		{"zero sequence", 0, "", ErrInvalidDocSequence},
		{"negative sequence", -3, "", ErrInvalidDocSequence},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FormatRestockDocNumber(ts, tt.seq)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("FormatRestockDocNumber error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("FormatRestockDocNumber = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNextRestockDocNumber(t *testing.T) {
	ts := time.Date(2026, 11, 28, 7, 0, 0, 0, time.UTC) // 2026-11-28 14:00 WIB

	tests := []struct {
		name    string
		lastDoc string
		want    string
	}{
		{"no previous doc", "", "RST-20261128-01"},
		{"previous day doc", "RST-20261127-09", "RST-20261128-01"},
		{"same day seq 01", "RST-20261128-01", "RST-20261128-02"},
		{"same day seq 09", "RST-20261128-09", "RST-20261128-10"},
		{"same day seq 99", "RST-20261128-99", "RST-20261128-100"},
		{"malformed suffix", "RST-20261128-XX", "RST-20261128-01"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NextRestockDocNumber(ts, tt.lastDoc); got != tt.want {
				t.Fatalf("NextRestockDocNumber(%q) = %q, want %q", tt.lastDoc, got, tt.want)
			}
		})
	}
}
