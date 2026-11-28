package pages

import (
	"net/url"
	"strconv"
	"strings"
)

type ItemOption struct {
	ID   int32
	Name string
}

type ItemRow struct {
	ID                                        int32
	Name, Brand, Spec, Category, Unit, Status string
	BuyPrice, SellPrice                       string
	Stock, Minimum                            int32
	BelowCost                                 bool
}

type ItemsView struct {
	Query, Status, Sort, Error, Flash string
	CategoryID                        int32
	Page                              int
	HasNext                           bool
	Total                             int64
	Items                             []ItemRow
	Categories                        []ItemOption
}

type ItemFormView struct {
	ID                      int32
	Name, Brand, Spec, Unit string
	Category, Supplier      string
	BuyPrice, SellPrice     string
	Stock, Minimum, Target  string
	Error, ReturnURL        string
	Categories, Suppliers   []ItemOption
}

type QuickUpdateView struct {
	Item                              ItemRow
	Stock, UpdateType, BuyPrice, Note string
	Error, ReturnURL                  string
}

type ItemHistoryView struct {
	Item             ItemRow
	Entries          []ItemHistoryEntry
	Error, ReturnURL string
}

type ItemHistoryEntry struct {
	At, Type, BuyPrice, Note string
	Before, After            int32
}

type ItemDeactivateView struct {
	Item             ItemRow
	Error, ReturnURL string
}

func (v ItemsView) listURL(page int) string {
	query := url.Values{}
	if v.Query != "" {
		query.Set("q", v.Query)
	}
	if v.CategoryID > 0 {
		query.Set("kategori", itemNumber(v.CategoryID))
	}
	if v.Status != "" {
		query.Set("status", v.Status)
	}
	if v.Sort != "" {
		query.Set("sort", v.Sort)
	}
	if page > 1 {
		query.Set("page", strconv.Itoa(page))
	}
	if len(query) == 0 {
		return "/barang"
	}
	return "/barang?" + query.Encode()
}

func itemActionURL(path, returnURL string) string {
	if returnURL == "" {
		return path
	}
	query := url.Values{"kembali": {returnURL}}
	return path + "?" + query.Encode()
}

func itemPath(id int32, action string) string {
	return "/barang/" + itemNumber(id) + action
}

func itemNumber(n int32) string {
	return strconv.FormatInt(int64(n), 10)
}

func itemRupiah(amount string) string {
	if amount == "" {
		return "Tidak dicatat"
	}
	return "Rp " + FormatItemPriceInput(amount)
}

func FormatItemPriceInput(amount string) string {
	integer, fraction, _ := strings.Cut(amount, ".")
	var formatted strings.Builder
	for i, digit := range integer {
		if i > 0 && (len(integer)-i)%3 == 0 {
			formatted.WriteByte('.')
		}
		formatted.WriteRune(digit)
	}
	if fraction != "" && fraction != "00" {
		formatted.WriteByte(',')
		formatted.WriteString(fraction)
	}
	return formatted.String()
}
