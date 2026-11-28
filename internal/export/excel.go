package export

import (
	"fmt"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"sim-tcb/internal/service"
)

const (
	excelSheetStock = "Stok Terkini"
	excelSheetRecap = "Rekap Kategori"
	excelNavyHex    = "162436"
	excelWhiteHex   = "FFFFFF"
	excelInkHex     = "0F172A"
	excelMutedHex   = "475569"
	excelBorderHex  = "CBD5E1"
	excelTotalBgHex = "E2E8F0"
)

// GenerateStockExcel exports Report 1 (Laporan Daftar Stok Barang Terkini) to an .xlsx workbook.
// Source: https://pkg.go.dev/github.com/xuri/excelize/v2
func GenerateStockExcel(report service.StockReport) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	sheet := excelSheetStock
	if err := f.SetSheetName(f.GetSheetName(0), sheet); err != nil {
		return nil, fmt.Errorf("rename stock sheet: %w", err)
	}

	styles, err := createExcelStyles(f)
	if err != nil {
		return nil, err
	}

	if err := writeExcelTitleBlock(
		f, sheet, styles, "K",
		"Laporan Daftar Stok Barang Terkini",
		fmt.Sprintf("Tanggal Cetak: %s | Filter: %s | Dicetak oleh: %s", report.PrintedAtText, report.FilterSummary, storeRoleLabel),
	); err != nil {
		return nil, err
	}

	headers := []string{
		"No",
		"Nama Barang & Spesifikasi",
		"Kategori",
		"Merek",
		"Satuan",
		"Harga Beli",
		"Harga Jual",
		"Stok Terkini",
		"Batas Minimum",
		"Status Stok",
		"Estimasi Nilai Modal",
	}
	maxWidths := make([]int, len(headers))
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 5)
		_ = f.SetCellValue(sheet, cell, h)
		_ = f.SetCellStyle(sheet, cell, cell, styles.header)
		maxWidths[i] = utf8.RuneCountInString(h)
	}
	_ = f.SetRowHeight(sheet, 5, 24)

	const startRow = 6
	for idx, item := range report.Items {
		r := startRow + idx
		nameSpec := item.NamaBarang
		if item.SpesifikasiTeknis != "" {
			nameSpec = item.NamaBarang + " - " + item.SpesifikasiTeknis
		}

		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", r), item.No)
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", r), nameSpec)
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", r), item.NamaKategori)
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", r), item.Merek)
		_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", r), item.Satuan)
		_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", r), hundredthsToExcelNumber(item.HargaBeliHundredths))
		_ = f.SetCellValue(sheet, fmt.Sprintf("G%d", r), hundredthsToExcelNumber(item.HargaJualHundredths))
		_ = f.SetCellValue(sheet, fmt.Sprintf("H%d", r), item.StokTerkini)
		_ = f.SetCellValue(sheet, fmt.Sprintf("I%d", r), item.StokMinimum)
		_ = f.SetCellValue(sheet, fmt.Sprintf("J%d", r), item.StatusStok)
		_ = f.SetCellFormula(sheet, fmt.Sprintf("K%d", r), fmt.Sprintf("=F%d*H%d", r, r))

		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), styles.center)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", r), fmt.Sprintf("D%d", r), styles.text)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("E%d", r), fmt.Sprintf("E%d", r), styles.center)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", r), fmt.Sprintf("G%d", r), styles.currency)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("H%d", r), fmt.Sprintf("I%d", r), styles.integer)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("J%d", r), fmt.Sprintf("J%d", r), styles.center)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("K%d", r), fmt.Sprintf("K%d", r), styles.currency)

		updateWidth(maxWidths, 0, fmt.Sprintf("%d", item.No))
		updateWidth(maxWidths, 1, nameSpec)
		updateWidth(maxWidths, 2, item.NamaKategori)
		updateWidth(maxWidths, 3, item.Merek)
		updateWidth(maxWidths, 4, item.Satuan)
		updateWidth(maxWidths, 5, service.FormatRupiah(item.HargaBeliHundredths))
		updateWidth(maxWidths, 6, service.FormatRupiah(item.HargaJualHundredths))
		updateWidth(maxWidths, 7, service.FormatIntID(int64(item.StokTerkini)))
		updateWidth(maxWidths, 8, service.FormatIntID(int64(item.StokMinimum)))
		updateWidth(maxWidths, 9, item.StatusStok)
		updateWidth(maxWidths, 10, service.FormatRupiah(item.NilaiModalHundredths))
	}

	totalRow := startRow + len(report.Items)
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", totalRow), "")
	_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", totalRow), fmt.Sprintf("TOTAL (%d Item)", report.TotalItems))
	if len(report.Items) > 0 {
		lastDataRow := totalRow - 1
		_ = f.SetCellFormula(sheet, fmt.Sprintf("H%d", totalRow), fmt.Sprintf("=SUM(H%d:H%d)", startRow, lastDataRow))
		_ = f.SetCellFormula(sheet, fmt.Sprintf("K%d", totalRow), fmt.Sprintf("=SUM(K%d:K%d)", startRow, lastDataRow))
	} else {
		_ = f.SetCellValue(sheet, fmt.Sprintf("H%d", totalRow), 0)
		_ = f.SetCellValue(sheet, fmt.Sprintf("K%d", totalRow), 0)
	}
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("G%d", totalRow), styles.totalText)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("H%d", totalRow), fmt.Sprintf("H%d", totalRow), styles.totalInteger)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("I%d", totalRow), fmt.Sprintf("J%d", totalRow), styles.totalText)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("K%d", totalRow), fmt.Sprintf("K%d", totalRow), styles.totalCurrency)
	_ = f.SetRowHeight(sheet, totalRow, 22)

	updateWidth(maxWidths, 10, service.FormatRupiah(report.TotalCapitalHundredths))
	applyColumnWidths(f, sheet, maxWidths, 46)

	if err := freezeHeaderRows(f, sheet, 5); err != nil {
		return nil, err
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write stock excel buffer: %w", err)
	}
	return buf.Bytes(), nil
}

// GenerateCategoryRecapExcel exports Report 3 (Rekapitulasi Stok & Nilai Inventaris per Kategori) to .xlsx.
func GenerateCategoryRecapExcel(report service.CategoryRecapReport) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	sheet := excelSheetRecap
	if err := f.SetSheetName(f.GetSheetName(0), sheet); err != nil {
		return nil, fmt.Errorf("rename recap sheet: %w", err)
	}

	styles, err := createExcelStyles(f)
	if err != nil {
		return nil, err
	}

	if err := writeExcelTitleBlock(
		f, sheet, styles, "F",
		"Laporan Rekapitulasi Stok dan Estimasi Nilai Inventaris per Kategori",
		fmt.Sprintf("Tanggal Cetak: %s | Cakupan: %s | Dicetak oleh: %s", report.PrintedAtText, report.FilterSummary, storeRoleLabel),
	); err != nil {
		return nil, err
	}

	headers := []string{
		"No",
		"Kategori Barang",
		"Jumlah Item",
		"Item Aman",
		"Item Kritis",
		"Estimasi Nilai Modal",
	}
	maxWidths := make([]int, len(headers))
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 5)
		_ = f.SetCellValue(sheet, cell, h)
		_ = f.SetCellStyle(sheet, cell, cell, styles.header)
		maxWidths[i] = utf8.RuneCountInString(h)
	}
	_ = f.SetRowHeight(sheet, 5, 24)

	const startRow = 6
	for idx, rowItem := range report.Rows {
		r := startRow + idx
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", r), rowItem.No)
		_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", r), rowItem.NamaKategori)
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", r), rowItem.JumlahItem)
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", r), rowItem.ItemAman)
		_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", r), rowItem.ItemKritis)
		_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", r), hundredthsToExcelNumber(rowItem.EstimasiNilaiModalHundredths))

		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("A%d", r), styles.center)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", r), fmt.Sprintf("B%d", r), styles.text)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", r), fmt.Sprintf("E%d", r), styles.integer)
		_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", r), fmt.Sprintf("F%d", r), styles.currency)

		updateWidth(maxWidths, 0, fmt.Sprintf("%d", rowItem.No))
		updateWidth(maxWidths, 1, rowItem.NamaKategori)
		updateWidth(maxWidths, 2, service.FormatIntID(int64(rowItem.JumlahItem)))
		updateWidth(maxWidths, 3, service.FormatIntID(int64(rowItem.ItemAman)))
		updateWidth(maxWidths, 4, service.FormatIntID(int64(rowItem.ItemKritis)))
		updateWidth(maxWidths, 5, service.FormatRupiah(rowItem.EstimasiNilaiModalHundredths))
	}

	totalRow := startRow + len(report.Rows)
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", totalRow), "")
	_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", totalRow), "TOTAL KESELURUHAN")
	if len(report.Rows) > 0 {
		lastDataRow := totalRow - 1
		_ = f.SetCellFormula(sheet, fmt.Sprintf("C%d", totalRow), fmt.Sprintf("=SUM(C%d:C%d)", startRow, lastDataRow))
		_ = f.SetCellFormula(sheet, fmt.Sprintf("D%d", totalRow), fmt.Sprintf("=SUM(D%d:D%d)", startRow, lastDataRow))
		_ = f.SetCellFormula(sheet, fmt.Sprintf("E%d", totalRow), fmt.Sprintf("=SUM(E%d:E%d)", startRow, lastDataRow))
		_ = f.SetCellFormula(sheet, fmt.Sprintf("F%d", totalRow), fmt.Sprintf("=SUM(F%d:F%d)", startRow, lastDataRow))
	} else {
		_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", totalRow), 0)
		_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", totalRow), 0)
		_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", totalRow), 0)
		_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", totalRow), 0)
	}

	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("B%d", totalRow), styles.totalText)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", totalRow), fmt.Sprintf("E%d", totalRow), styles.totalInteger)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", totalRow), fmt.Sprintf("F%d", totalRow), styles.totalCurrency)
	_ = f.SetRowHeight(sheet, totalRow, 22)

	updateWidth(maxWidths, 1, "TOTAL KESELURUHAN")
	updateWidth(maxWidths, 5, service.FormatRupiah(report.GrandTotalCapitalHundredths))
	applyColumnWidths(f, sheet, maxWidths, 42)

	if err := freezeHeaderRows(f, sheet, 5); err != nil {
		return nil, err
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write category recap excel buffer: %w", err)
	}
	return buf.Bytes(), nil
}

type excelStyleSet struct {
	storeTitle    int
	reportTitle   int
	meta          int
	header        int
	text          int
	center        int
	integer       int
	currency      int
	totalText     int
	totalInteger  int
	totalCurrency int
}

func createExcelStyles(f *excelize.File) (excelStyleSet, error) {
	rupiahFmt := `"Rp "#,##0`
	intFmt := `#,##0`

	thinBorder := []excelize.Border{
		{Type: "left", Color: excelBorderHex, Style: 1},
		{Type: "right", Color: excelBorderHex, Style: 1},
		{Type: "top", Color: excelBorderHex, Style: 1},
		{Type: "bottom", Color: excelBorderHex, Style: 1},
	}
	totalBorder := []excelize.Border{
		{Type: "left", Color: excelNavyHex, Style: 1},
		{Type: "right", Color: excelNavyHex, Style: 1},
		{Type: "top", Color: excelNavyHex, Style: 2},
		{Type: "bottom", Color: excelNavyHex, Style: 2},
	}

	var s excelStyleSet
	var err error

	if s.storeTitle, err = f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 14, Color: excelNavyHex},
	}); err != nil {
		return s, err
	}
	if s.reportTitle, err = f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 11, Color: excelInkHex},
	}); err != nil {
		return s, err
	}
	if s.meta, err = f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 9, Color: excelMutedHex},
	}); err != nil {
		return s, err
	}
	if s.header, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: excelWhiteHex},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{excelNavyHex}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border:    thinBorder,
	}); err != nil {
		return s, err
	}
	if s.text, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: excelInkHex},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:    thinBorder,
	}); err != nil {
		return s, err
	}
	if s.center, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: excelInkHex},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	}); err != nil {
		return s, err
	}
	if s.integer, err = f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 10, Color: excelInkHex},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &intFmt,
		Border:       thinBorder,
	}); err != nil {
		return s, err
	}
	if s.currency, err = f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 10, Color: excelInkHex},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &rupiahFmt,
		Border:       thinBorder,
	}); err != nil {
		return s, err
	}
	if s.totalText, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: excelNavyHex},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{excelTotalBgHex}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:    totalBorder,
	}); err != nil {
		return s, err
	}
	if s.totalInteger, err = f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Size: 10, Color: excelNavyHex},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{excelTotalBgHex}, Pattern: 1},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &intFmt,
		Border:       totalBorder,
	}); err != nil {
		return s, err
	}
	if s.totalCurrency, err = f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Size: 10, Color: excelNavyHex},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{excelTotalBgHex}, Pattern: 1},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		CustomNumFmt: &rupiahFmt,
		Border:       totalBorder,
	}); err != nil {
		return s, err
	}
	return s, nil
}

func writeExcelTitleBlock(f *excelize.File, sheet string, styles excelStyleSet, lastCol, title, meta string) error {
	_ = f.MergeCell(sheet, "A1", lastCol+"1")
	_ = f.MergeCell(sheet, "A2", lastCol+"2")
	_ = f.MergeCell(sheet, "A3", lastCol+"3")

	_ = f.SetCellValue(sheet, "A1", storeHeaderTitle)
	_ = f.SetCellValue(sheet, "A2", title)
	_ = f.SetCellValue(sheet, "A3", meta)

	_ = f.SetCellStyle(sheet, "A1", lastCol+"1", styles.storeTitle)
	_ = f.SetCellStyle(sheet, "A2", lastCol+"2", styles.reportTitle)
	_ = f.SetCellStyle(sheet, "A3", lastCol+"3", styles.meta)

	_ = f.SetRowHeight(sheet, 1, 22)
	_ = f.SetRowHeight(sheet, 2, 18)
	_ = f.SetRowHeight(sheet, 3, 16)
	_ = f.SetRowHeight(sheet, 4, 8)
	return nil
}

func freezeHeaderRows(f *excelize.File, sheet string, headerRow int) error {
	topLeft := fmt.Sprintf("A%d", headerRow+1)
	return f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      headerRow,
		TopLeftCell: topLeft,
		ActivePane:  "bottomLeft",
		Selection: []excelize.Selection{
			{SQRef: topLeft, ActiveCell: topLeft, Pane: "bottomLeft"},
		},
	})
}

func hundredthsToExcelNumber(hundredths int64) any {
	if hundredths%100 == 0 {
		return hundredths / 100
	}
	return float64(hundredths) / 100.0
}

func updateWidth(widths []int, idx int, value string) {
	if n := utf8.RuneCountInString(value); n > widths[idx] {
		widths[idx] = n
	}
}

func applyColumnWidths(f *excelize.File, sheet string, widths []int, capWidth int) {
	for i, w := range widths {
		colName, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			continue
		}
		target := w + 4
		if target < 8 {
			target = 8
		}
		if target > capWidth {
			target = capWidth
		}
		_ = f.SetColWidth(sheet, colName, colName, float64(target))
	}
}
