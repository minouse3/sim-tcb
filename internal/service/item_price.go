package service

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

var (
	itemPricePattern = regexp.MustCompile("^[0-9]{1,10}([.,][0-9]{1,2})?$")
	groupedItemPrice = regexp.MustCompile("^[0-9]{1,3}(\\.[0-9]{3}){1,3}(,[0-9]{1,2})?$")
)

func parseItemPrice(raw, label string) (pgtype.Numeric, error) {
	input := strings.TrimSpace(raw)
	if groupedItemPrice.MatchString(input) {
		input = strings.ReplaceAll(input, ".", "")
	}
	if !itemPricePattern.MatchString(input) {
		return pgtype.Numeric{}, &ValidationError{
			Message: label + " harus berupa angka dari 0 sampai 9.999.999.999,99.",
		}
	}

	whole, fraction, _ := strings.Cut(strings.Replace(input, ",", ".", 1), ".")
	hundredths, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", 2-len(fraction)), 10, 64)
	if err != nil {
		return pgtype.Numeric{}, fmt.Errorf("parse price: %w", err)
	}
	return pgtype.Numeric{Int: big.NewInt(hundredths), Exp: -2, Valid: true}, nil
}

func itemPriceHundredths(price pgtype.Numeric) (int64, bool) {
	if !price.Valid || price.Int == nil || price.NaN || price.InfinityModifier != pgtype.Finite {
		return 0, false
	}
	price.Exp += 2
	hundredths, err := price.Int64Value()
	return hundredths.Int64, err == nil
}

func itemPriceText(price pgtype.Numeric) string {
	hundredths, ok := itemPriceHundredths(price)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d.%02d", hundredths/100, hundredths%100)
}
