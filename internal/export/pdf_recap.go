package export

import (
	"fmt"

	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"

	"sim-tcb/internal/service"
)

// GenerateCategoryRecapPDF renders Report 3: Laporan Rekapitulasi Stok dan Estimasi Nilai Inventaris per Kategori.
func GenerateCategoryRecapPDF(report service.CategoryRecapReport) ([]byte, error) {
	const reportTitle = "Laporan Rekapitulasi Stok dan Estimasi Nilai Inventaris per Kategori"

	m, err := newReportPDF(reportTitle, pdfHeaderMeta{
		ReportTitle: reportTitle,
		LeftLine1:   "Tanggal Cetak: " + report.PrintedAtText,
		LeftLine2:   "Cakupan: " + report.FilterSummary,
		RightLine1:  "Dicetak oleh: " + storeRoleLabel,
		RightLine2:  fmt.Sprintf("Total Kategori: %d kategori", len(report.Rows)),
	})
	if err != nil {
		return nil, err
	}

	// Table header row (sum of column widths = 100)
	m.AddRows(
		row.New().WithStyle(pdfTableHeaderStyle()).Add(
			col.New(6).Add(pdfHeaderText("No", align.Center)),
			col.New(34).Add(pdfHeaderText("Kategori Barang", align.Left)),
			col.New(13).Add(pdfHeaderText("Jumlah Item", align.Right)),
			col.New(12).Add(pdfHeaderText("Item Aman", align.Right)),
			col.New(12).Add(pdfHeaderText("Item Kritis", align.Right)),
			col.New(23).Add(pdfHeaderText("Estimasi Nilai Modal", align.Right)),
		),
	)

	if len(report.Rows) == 0 {
		m.AddRows(
			row.New(10).WithStyle(pdfDataRowStyle(0)).Add(
				col.New(pdfMaxGrid).Add(
					pdfCellText("Belum ada kategori aktif untuk direkapitulasi.", align.Center, false, colorMuted),
				),
			),
		)
	} else {
		for i, r := range report.Rows {
			kritisColor := colorInk
			if r.ItemKritis > 0 {
				kritisColor = colorOutText
			}
			m.AddRows(
				row.New().WithStyle(pdfDataRowStyle(i)).Add(
					col.New(6).Add(pdfCellText(fmt.Sprintf("%d", r.No), align.Center, false, colorInk)),
					col.New(34).Add(pdfCellText(r.NamaKategori, align.Left, true, colorInk)),
					col.New(13).Add(pdfCellText(service.FormatIntID(int64(r.JumlahItem)), align.Right, false, colorInk)),
					col.New(12).Add(pdfCellText(service.FormatIntID(int64(r.ItemAman)), align.Right, false, colorSafeText)),
					col.New(12).Add(pdfCellText(service.FormatIntID(int64(r.ItemKritis)), align.Right, r.ItemKritis > 0, kritisColor)),
					col.New(23).Add(pdfCellText(service.FormatRupiah(r.EstimasiNilaiModalHundredths), align.Right, true, colorInk)),
				),
			)
		}

		// Grand Total Row
		m.AddRows(
			row.New().WithStyle(pdfTotalRowStyle()).Add(
				col.New(40).Add(pdfCellText("TOTAL KESELURUHAN", align.Left, true, colorNavy)),
				col.New(13).Add(pdfCellText(service.FormatIntID(int64(report.TotalItems)), align.Right, true, colorNavy)),
				col.New(12).Add(pdfCellText(service.FormatIntID(int64(report.TotalAman)), align.Right, true, colorSafeText)),
				col.New(12).Add(pdfCellText(service.FormatIntID(int64(report.TotalKritis)), align.Right, true, colorOutText)),
				col.New(23).Add(pdfCellText(service.FormatRupiah(report.GrandTotalCapitalHundredths), align.Right, true, colorNavy)),
			),
		)
	}

	addSignatureBlock(m, service.FormatWIBDate(report.PrintedAt))

	doc, err := m.Generate()
	if err != nil {
		return nil, fmt.Errorf("generate category recap pdf: %w", err)
	}
	return doc.GetBytes(), nil
}
