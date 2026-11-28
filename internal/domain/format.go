package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrInvalidDocSequence indicates a restock document sequence number below 1.
	ErrInvalidDocSequence = errors.New("Nomor urut dokumen restock harus minimal 1.")

	wibLocation = time.FixedZone("WIB", 7*3600)

	indonesianMonths = [...]string{
		"",
		"Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
		"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
	}
)

// WIBLocation returns the fixed Asia/Jakarta (UTC+7) time zone.
func WIBLocation() *time.Location {
	return wibLocation
}

// ToWIB converts t into the Asia/Jakarta (WIB) time zone.
func ToWIB(t time.Time) time.Time {
	return t.In(wibLocation)
}

// FormatWIBDate formats a timestamp as "DD MMM YYYY" in WIB, or "-" if unset.
func FormatWIBDate(t time.Time) string {
	if t.IsZero() || t.Unix() <= 0 {
		return "-"
	}
	local := ToWIB(t)
	return fmt.Sprintf("%02d %s %d", local.Day(), indonesianMonths[local.Month()], local.Year())
}

// FormatWIBDateTime formats a timestamp as "DD MMM YYYY, HH:mm WIB", or "-" if unset.
func FormatWIBDateTime(t time.Time) string {
	if t.IsZero() || t.Unix() <= 0 {
		return "-"
	}
	local := ToWIB(t)
	return fmt.Sprintf(
		"%02d %s %d, %02d:%02d WIB",
		local.Day(),
		indonesianMonths[local.Month()],
		local.Year(),
		local.Hour(),
		local.Minute(),
	)
}

// FormatRupiah formats a whole Rupiah integer with Indonesian dot thousand separators.
func FormatRupiah(amount int64) string {
	sign, abs := splitSign(amount)
	return sign + "Rp " + formatThousands(abs)
}

// FormatRupiahHundredths formats exact hundredths (1/100 Rupiah) as Indonesian Rupiah without float math.
func FormatRupiahHundredths(hundredths int64) string {
	sign, abs := splitSign(hundredths)
	whole := abs / 100
	cents := abs % 100
	if cents == 0 {
		return sign + "Rp " + formatThousands(whole)
	}
	return fmt.Sprintf("%sRp %s,%02d", sign, formatThousands(whole), cents)
}

// FormatRupiahInputHundredths formats non-negative hundredths for Indonesian price inputs, omitting ".00".
func FormatRupiahInputHundredths(hundredths int64) string {
	if hundredths <= 0 {
		return "0"
	}
	abs := uint64(hundredths)
	whole := abs / 100
	cents := abs % 100
	if cents == 0 {
		return formatThousands(whole)
	}
	return fmt.Sprintf("%s,%02d", formatThousands(whole), cents)
}

// FormatRestockDocNumber formats a daily restock document code as "RST-YYYYMMDD-XX" in WIB.
func FormatRestockDocNumber(t time.Time, seq int) (string, error) {
	if seq < 1 {
		return "", ErrInvalidDocSequence
	}
	local := ToWIB(t)
	return fmt.Sprintf("RST-%s-%02d", local.Format("20060102"), seq), nil
}

// NextRestockDocNumber increments the daily sequence from lastDocNumber or starts at 01 for a new WIB date.
func NextRestockDocNumber(t time.Time, lastDocNumber string) string {
	prefix := "RST-" + ToWIB(t).Format("20060102") + "-"
	seq := 1
	if strings.HasPrefix(lastDocNumber, prefix) {
		suffix := strings.TrimPrefix(lastDocNumber, prefix)
		if n, err := strconv.Atoi(suffix); err == nil && n > 0 {
			seq = n + 1
		}
	}
	doc, _ := FormatRestockDocNumber(t, seq)
	return doc
}

func splitSign(value int64) (string, uint64) {
	if value < 0 {
		return "-", uint64(-(value + 1)) + 1
	}
	return "", uint64(value)
}

func formatThousands(value uint64) string {
	digits := strconv.FormatUint(value, 10)
	if len(digits) <= 3 {
		return digits
	}

	var b strings.Builder
	b.Grow(len(digits) + (len(digits)-1)/3)
	for i := 0; i < len(digits); i++ {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteByte(digits[i])
	}
	return b.String()
}
