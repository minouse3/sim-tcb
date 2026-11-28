package service

import "testing"

func TestParseItemPricePreservesExactHundredths(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  string
	}{
		{"0", "0.00"},
		{" 19500 ", "19500.00"},
		{"24000,5", "24000.50"},
		{"01.01", "1.01"},
		{"9999999999.99", "9999999999.99"},
	} {
		t.Run(tt.input, func(t *testing.T) {
			price, err := parseItemPrice(tt.input, "Harga beli")
			if err != nil {
				t.Fatal(err)
			}
			if got := itemPriceText(price); got != tt.want {
				t.Fatalf("itemPriceText(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseItemPriceRejectsInvalidAmounts(t *testing.T) {
	for _, input := range []string{"", "-1", "1e3", "12.000", "1.000,00", "10000000000", "NaN", "1."} {
		t.Run(input, func(t *testing.T) {
			if _, err := parseItemPrice(input, "Harga beli"); err == nil {
				t.Fatalf("parseItemPrice(%q) accepted an invalid amount", input)
			}
		})
	}
}
