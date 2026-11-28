package export

import (
	"fmt"

	"github.com/johnfercher/maroto/v2"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/line"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/config"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/border"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/consts/orientation"
	"github.com/johnfercher/maroto/v2/pkg/consts/pagesize"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

const (
	storeHeaderTitle = "TOKO ALAT-ALAT LISTRIK CAHAYA BARU"
	storeRoleLabel   = "Pemilik Toko"
	pdfMaxGrid       = 100
)

var (
	colorNavy      = &props.Color{Red: 22, Green: 36, Blue: 54}   // #162436
	colorInk       = &props.Color{Red: 15, Green: 23, Blue: 42}   // #0F172A
	colorMuted     = &props.Color{Red: 71, Green: 85, Blue: 105}  // #475569
	colorWhite     = &props.Color{Red: 255, Green: 255, Blue: 255}
	colorZebra     = &props.Color{Red: 248, Green: 250, Blue: 252} // #F8FAFC
	colorTotalBg   = &props.Color{Red: 226, Green: 232, Blue: 240} // #E2E8F0
	colorBorder    = &props.Color{Red: 203, Green: 213, Blue: 225} // #CBD5E1
	colorSafeText  = &props.Color{Red: 22, Green: 101, Blue: 52}   // #166534
	colorLowText   = &props.Color{Red: 146, Green: 64, Blue: 14}   // #92400E
	colorOutText   = &props.Color{Red: 153, Green: 27, Blue: 27}   // #991B1B
)

type pdfHeaderMeta struct {
	ReportTitle string
	LeftLine1   string
	LeftLine2   string
	RightLine1  string
	RightLine2  string
}

// newReportPDF initializes a Maroto v2 A4 portrait PDF with 12mm margins and Indonesian page numbering.
// Source: https://pkg.go.dev/github.com/johnfercher/maroto/v2/pkg/config
func newReportPDF(docTitle string, meta pdfHeaderMeta) (core.Maroto, error) {
	cfg := config.NewBuilder().
		WithPageSize(pagesize.A4).
		WithOrientation(orientation.Vertical).
		WithLeftMargin(12).
		WithRightMargin(12).
		WithTopMargin(12).
		WithBottomMargin(12).
		WithMaxGridSize(pdfMaxGrid).
		WithTitle(docTitle, true).
		WithAuthor(storeHeaderTitle, true).
		WithCreator("SIM-TCB", true).
		WithPageNumber(props.PageNumber{
			Pattern: "Halaman {current} dari {total}",
			Place:   props.RightBottom,
			Size:    8,
			Color:   colorMuted,
		}).
		Build()

	m := maroto.New(cfg)

	headerRows := []core.Row{
		row.New(7).Add(
			col.New(pdfMaxGrid).Add(
				text.New(storeHeaderTitle, props.Text{
					Size:  14,
					Style: fontstyle.Bold,
					Color: colorNavy,
					Align: align.Left,
				}),
			),
		),
		row.New(6).Add(
			col.New(pdfMaxGrid).Add(
				text.New(meta.ReportTitle, props.Text{
					Size:  11,
					Style: fontstyle.Bold,
					Color: colorInk,
					Align: align.Left,
				}),
			),
		),
		row.New(4.5).Add(
			col.New(58).Add(
				text.New(meta.LeftLine1, props.Text{
					Size:  8.5,
					Color: colorMuted,
					Align: align.Left,
				}),
			),
			col.New(42).Add(
				text.New(meta.RightLine1, props.Text{
					Size:  8.5,
					Color: colorMuted,
					Align: align.Right,
				}),
			),
		),
	}

	if meta.LeftLine2 != "" || meta.RightLine2 != "" {
		headerRows = append(headerRows, row.New(4.5).Add(
			col.New(58).Add(
				text.New(meta.LeftLine2, props.Text{
					Size:  8.5,
					Color: colorMuted,
					Align: align.Left,
				}),
			),
			col.New(42).Add(
				text.New(meta.RightLine2, props.Text{
					Size:  8.5,
					Color: colorMuted,
					Align: align.Right,
				}),
			),
		))
	}

	headerRows = append(headerRows,
		line.NewRow(2.5, props.Line{
			Color:         colorNavy,
			Thickness:     0.5,
			OffsetPercent: 50,
		}),
		row.New(2),
	)

	if err := m.RegisterHeader(headerRows...); err != nil {
		return nil, fmt.Errorf("register pdf header: %w", err)
	}

	return m, nil
}

func pdfTableHeaderStyle() *props.Cell {
	return &props.Cell{
		BackgroundColor: colorNavy,
		BorderColor:     colorNavy,
		BorderType:      border.Full,
		BorderThickness: 0.25,
	}
}

func pdfDataRowStyle(index int) *props.Cell {
	bg := colorWhite
	if index%2 == 1 {
		bg = colorZebra
	}
	return &props.Cell{
		BackgroundColor: bg,
		BorderColor:     colorBorder,
		BorderType:      border.Full,
		BorderThickness: 0.2,
	}
}

func pdfTotalRowStyle() *props.Cell {
	return &props.Cell{
		BackgroundColor: colorTotalBg,
		BorderColor:     colorNavy,
		BorderType:      border.Full,
		BorderThickness: 0.3,
	}
}

func pdfHeaderText(label string, alignment align.Type) core.Component {
	return text.New(label, props.Text{
		Size:   8,
		Style:  fontstyle.Bold,
		Color:  colorWhite,
		Align:  alignment,
		Top:    1.5,
		Bottom: 1.5,
		Left:   1,
		Right:  1,
	})
}

func pdfCellText(value string, alignment align.Type, bold bool, color *props.Color) core.Component {
	style := fontstyle.Normal
	if bold {
		style = fontstyle.Bold
	}
	if color == nil {
		color = colorInk
	}
	return text.New(value, props.Text{
		Size:   8,
		Style:  style,
		Color:  color,
		Align:  alignment,
		Top:    1.5,
		Bottom: 1.5,
		Left:   1,
		Right:  1,
	})
}

func statusTextColor(status string) *props.Color {
	switch status {
	case "Habis":
		return colorOutText
	case "Menipis":
		return colorLowText
	default:
		return colorSafeText
	}
}

// addSignatureBlock appends the right-aligned role approval block ("Mengetahui, Pemilik Toko").
func addSignatureBlock(m core.Maroto, printedDate string) {
	m.AddRows(
		row.New(8),
		row.New(5).Add(
			col.New(65),
			col.New(35).Add(
				text.New("Mengetahui,", props.Text{
					Size:  9,
					Color: colorInk,
					Align: align.Center,
				}),
			),
		),
		row.New(4.5).Add(
			col.New(65),
			col.New(35).Add(
				text.New(printedDate, props.Text{
					Size:  8.5,
					Color: colorMuted,
					Align: align.Center,
				}),
			),
		),
		row.New(14),
		row.New(1.5).Add(
			col.New(70),
			col.New(25).Add(
				line.New(props.Line{
					Color:         colorInk,
					Thickness:     0.3,
					OffsetPercent: 50,
				}),
			),
			col.New(5),
		),
		row.New(5).Add(
			col.New(65),
			col.New(35).Add(
				text.New(storeRoleLabel, props.Text{
					Size:  9.5,
					Style: fontstyle.Bold,
					Color: colorNavy,
					Align: align.Center,
				}),
			),
		),
		row.New(4.5).Add(
			col.New(65),
			col.New(35).Add(
				text.New("Toko Alat-Alat Listrik Cahaya Baru", props.Text{
					Size:  8,
					Color: colorMuted,
					Align: align.Center,
				}),
			),
		),
	)
}
