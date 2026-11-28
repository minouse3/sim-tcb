package service

import (
	"fmt"
	"strings"
	"time"
)

// FormatRupiah formats an exact hundredths-of-Rupiah integer into Indonesian Rupiah notation
// (e.g. 2400000 -> "Rp 24.000", 2400050 -> "Rp 24.000,50") using pure integer arithmetic.
func FormatRupiah(hundredths int64) string {
	negative := hundredths < 0
	abs := hundredths
	if negative {
		abs = -abs
	}
	whole := abs / 100
	cents := abs % 100

	var b strings.Builder
	if negative {
		b.WriteString("-Rp ")
	} else {
		b.WriteString("Rp ")
	}
	b.WriteString(FormatIntID(whole))
	if cents != 0 {
		b.WriteByte(',')
		fmt.Fprintf(&b, "%02d", cents)
	}
	return b.String()
}

// FormatIntID formats an integer with Indonesian dot thousands separators (e.g. 12500 -> "12.500").
func FormatIntID(n int64) string {
	negative := n < 0
	abs := n
	if negative {
		abs = -abs
	}
	raw := fmt.Sprintf("%d", abs)
	var b strings.Builder
	if negative {
		b.WriteByte('-')
	}
	for i, ch := range raw {
		if i > 0 && (len(raw)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	return b.String()
}

// FormatWIBDate formats a timestamp as Indonesian date in WIB (e.g. "28 Nov 2026").
func FormatWIBDate(t time.Time) string {
	if t.IsZero() || t.Unix() <= 0 {
		return "-"
	}
	local := t.In(wibLocation)
	return fmt.Sprintf("%02d %s %d", local.Day(), indonesianMonths[local.Month()], local.Year())
}

// FormatWIBFilenameDate formats a timestamp as YYYYMMDD in WIB for export filenames.
func FormatWIBFilenameDate(t time.Time) string {
	if t.IsZero() {
		t = time.Now()
	}
	return t.In(wibLocation).Format("20060102")
}
