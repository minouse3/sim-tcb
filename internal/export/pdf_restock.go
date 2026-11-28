package export

import (
	"fmt"

	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/border"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/props"

	"sim-tcb/internal/service"
)

// GenerateRestockPDF renders Report 2: Laporan Rekomendasi Belanja Ulang (Restock) - DSS as a print-ready A4 PDF.
func GenerateRestockPDF(report service.RestockReport) ([]byte, error) {
	const reportTitle = "Laporan Rekomendasi Belanja Ulang (Restock) - DSS"

	leftLine2 := "No. Dokumen: " + report.NomorDokumen
	rightLine2 := fmt.Sprintf("Jalur Belanja: %s | Status: %s", report.JalurBelanja, report.StatusRencana)

	m, err := newReportPDF(reportTitle, pdfHeaderMeta{
		ReportTitle: reportTitle,
		LeftLine1:   "Tanggal Cetak: " + report.PrintedAtText,
		LeftLine2:   leftLine2,
		RightLine1:  "Dicetak oleh: " + storeRoleLabel,
		RightLine2:  rightLine2,
	})
	if err != nil {
		return nil, err
	}

	// Table header row (sum of column widths = 100)
	m.AddRows(
		row.New().WithStyle(pdfTableHeaderStyle()).Add(
			col.New(4).Add(pdfHeaderText("No", align.Center)),
			col.New(29).Add(pdfHeaderText("Nama Barang & Spesifikasi", align.Left)),
			col.New(11).Add(pdfHeaderText("Merek", align.Left)),
			col.New(7).Add(pdfHeaderText("Stok", align.Right)),
			col.New(7).Add(pdfHeaderText("Min", align.Right)),
			col.New(10).Add(pdfHeaderText("Saran Beli", align.Right)),
			col.New(15).Add(pdfHeaderText("Harga Beli Acuan", align.Right)),
			col.New(17).Add(pdfHeaderText("Estimasi Subtotal", align.Right)),
		),
	)

	if len(report.Items) == 0 {
		m.AddRows(
			row.New(10).WithStyle(pdfDataRowStyle(0)).Add(
				col.New(pdfMaxGrid).Add(
					pdfCellText("Tidak ada barang yang memerlukan belanja ulang pada dokumen ini.", align.Center, false, colorMuted),
				),
			),
		)
	} else {
		for i, item := range report.Items {
			nameSpec := item.NamaBarang
			if item.SpesifikasiTeknis != "" {
				nameSpec = item.NamaBarang + "\n" + item.SpesifikasiTeknis
			}
			stokColor := colorLowText
			if item.StokSaatDicek == 0 {
				stokColor = colorOutText
			}
			qtyLabel := fmt.Sprintf("%s %s", service.FormatIntID(int64(item.JumlahDisarankan)), item.Satuan)
			m.AddRows(
				row.New().WithStyle(pdfDataRowStyle(i)).Add(
					col.New(4).Add(pdfCellText(fmt.Sprintf("%d", item.No), align.Center, false, colorInk)),
					col.New(29).Add(pdfCellText(nameSpec, align.Left, false, colorInk)),
					col.New(11).Add(pdfCellText(item.Merek, align.Left, false, colorInk)),
					col.New(7).Add(pdfCellText(service.FormatIntID(int64(item.StokSaatDicek)), align.Right, true, stokColor)),
					col.New(7).Add(pdfCellText(service.FormatIntID(int64(item.StokMinimum)), align.Right, false, colorMuted)),
					col.New(10).Add(pdfCellText(qtyLabel, align.Right, true, colorNavy)),
					col.New(15).Add(pdfCellText(service.FormatRupiah(item.HargaBeliAcuanHundredths), align.Right, false, colorInk)),
					col.New(17).Add(pdfCellText(service.FormatRupiah(item.SubtotalEstimasiHundredths), align.Right, true, colorInk)),
				),
			)
		}

		// Total highlight bar
		m.AddRows(
			row.New().WithStyle(pdfTotalRowStyle()).Add(
				col.New(58).Add(pdfCellText(
					fmt.Sprintf("TOTAL ESTIMASI BELANJA RESTOCK (%d Item)", report.TotalItems),
					align.Left, true, colorNavy,
				)),
				col.New(10).Add(pdfCellText(service.FormatIntID(report.TotalQty)+" unit", align.Right, true, colorNavy)),
				col.New(32).Add(pdfCellText(service.FormatRupiah(report.EstimasiTotalHundredths), align.Right, true, colorNavy)),
			),
		)
	}

	// Channel notes & plan remarks
	if len(report.ChannelNotes) > 0 || report.Catatan != "" {
		m.AddRows(row.New(4))
		noteBoxStyle := &props.Cell{
			BackgroundColor: colorZebra,
			BorderColor:     colorBorder,
			BorderType:      border.Full,
			BorderThickness: 0.2,
		}
		m.AddRows(
			row.New().WithStyle(noteBoxStyle).Add(
				col.New(pdfMaxGrid).Add(
					text.New("Catatan Jalur Belanja", props.Text{
						Size:   8.5,
						Style:  fontstyle.Bold,
						Color:  colorNavy,
						Top:    1.5,
						Bottom: 1,
						Left:   2,
						Right:  2,
					}),
				),
			),
		)
		for _, lineNote := range report.ChannelNotes {
			m.AddRows(
				row.New().WithStyle(noteBoxStyle).Add(
					col.New(pdfMaxGrid).Add(
						text.New("- "+lineNote, props.Text{
							Size:   8,
							Color:  colorInk,
							Top:    1,
							Bottom: 1,
							Left:   2,
							Right:  2,
						}),
					),
				),
			)
		}
		if report.Catatan != "" {
			m.AddRows(
				row.New().WithStyle(noteBoxStyle).Add(
					col.New(pdfMaxGrid).Add(
						text.New("Catatan Rencana: "+report.Catatan, props.Text{
							Size:   8,
							Style:  fontstyle.Italic,
							Color:  colorMuted,
							Top:    1,
							Bottom: 1.5,
							Left:   2,
							Right:  2,
						}),
					),
				),
			)
		}
	}

	addSignatureBlock(m, service.FormatWIBDate(report.PrintedAt))

	doc, err := m.Generate()
	if err != nil {
		return nil, fmt.Errorf("generate restock pdf: %w", err)
	}
	return doc.GetBytes(), nil
}
