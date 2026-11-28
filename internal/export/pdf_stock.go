package export

import (
	"fmt"

	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"

	"sim-tcb/internal/service"
)

// GenerateStockPDF renders Report 1: Laporan Daftar Stok Barang Terkini as a print-ready A4 PDF.
func GenerateStockPDF(report service.StockReport) ([]byte, error) {
	const reportTitle = "Laporan Daftar Stok Barang Terkini"

	m, err := newReportPDF(reportTitle, pdfHeaderMeta{
		ReportTitle: reportTitle,
		LeftLine1:   "Tanggal Cetak: " + report.PrintedAtText,
		LeftLine2:   "Filter Aktif: " + report.FilterSummary,
		RightLine1:  "Dicetak oleh: " + storeRoleLabel,
		RightLine2:  fmt.Sprintf("Jumlah Item: %d barang", report.TotalItems),
	})
	if err != nil {
		return nil, err
	}

	// Table header row (sum of column widths = 100)
	m.AddRows(
		row.New().WithStyle(pdfTableHeaderStyle()).Add(
			col.New(4).Add(pdfHeaderText("No", align.Center)),
			col.New(26).Add(pdfHeaderText("Nama Barang & Spesifikasi", align.Left)),
			col.New(12).Add(pdfHeaderText("Kategori", align.Left)),
			col.New(9).Add(pdfHeaderText("Merek", align.Left)),
			col.New(6).Add(pdfHeaderText("Satuan", align.Center)),
			col.New(11).Add(pdfHeaderText("Harga Beli", align.Right)),
			col.New(11).Add(pdfHeaderText("Harga Jual", align.Right)),
			col.New(7).Add(pdfHeaderText("Stok", align.Right)),
			col.New(6).Add(pdfHeaderText("Min", align.Right)),
			col.New(8).Add(pdfHeaderText("Status", align.Center)),
		),
	)

	if len(report.Items) == 0 {
		m.AddRows(
			row.New(10).WithStyle(pdfDataRowStyle(0)).Add(
				col.New(pdfMaxGrid).Add(
					pdfCellText("Tidak ada data barang yang sesuai dengan filter yang dipilih.", align.Center, false, colorMuted),
				),
			),
		)
	} else {
		for i, item := range report.Items {
			nameSpec := item.NamaBarang
			if item.SpesifikasiTeknis != "" {
				nameSpec = item.NamaBarang + "\n" + item.SpesifikasiTeknis
			}
			m.AddRows(
				row.New().WithStyle(pdfDataRowStyle(i)).Add(
					col.New(4).Add(pdfCellText(fmt.Sprintf("%d", item.No), align.Center, false, colorInk)),
					col.New(26).Add(pdfCellText(nameSpec, align.Left, false, colorInk)),
					col.New(12).Add(pdfCellText(item.NamaKategori, align.Left, false, colorInk)),
					col.New(9).Add(pdfCellText(item.Merek, align.Left, false, colorInk)),
					col.New(6).Add(pdfCellText(item.Satuan, align.Center, false, colorInk)),
					col.New(11).Add(pdfCellText(service.FormatRupiah(item.HargaBeliHundredths), align.Right, false, colorInk)),
					col.New(11).Add(pdfCellText(service.FormatRupiah(item.HargaJualHundredths), align.Right, false, colorInk)),
					col.New(7).Add(pdfCellText(service.FormatIntID(int64(item.StokTerkini)), align.Right, true, colorInk)),
					col.New(6).Add(pdfCellText(service.FormatIntID(int64(item.StokMinimum)), align.Right, false, colorMuted)),
					col.New(8).Add(pdfCellText(item.StatusStok, align.Center, true, statusTextColor(item.StatusStok))),
				),
			)
		}

		// Summary totals row
		summaryLabel := fmt.Sprintf(
			"TOTAL: %d Item (Aman: %d, Menipis: %d, Habis: %d)",
			report.TotalItems, report.TotalAman, report.TotalMenipis, report.TotalHabis,
		)
		m.AddRows(
			row.New().WithStyle(pdfTotalRowStyle()).Add(
				col.New(57).Add(pdfCellText(summaryLabel, align.Left, true, colorNavy)),
				col.New(22).Add(pdfCellText("Estimasi Modal: "+service.FormatRupiah(report.TotalCapitalHundredths), align.Right, true, colorNavy)),
				col.New(7).Add(pdfCellText(service.FormatIntID(report.TotalStockUnits), align.Right, true, colorNavy)),
				col.New(14).Add(pdfCellText("Total Unit", align.Center, true, colorMuted)),
			),
		)
	}

	addSignatureBlock(m, service.FormatWIBDate(report.PrintedAt))

	doc, err := m.Generate()
	if err != nil {
		return nil, fmt.Errorf("generate stock pdf: %w", err)
	}
	return doc.GetBytes(), nil
}
