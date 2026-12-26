package render

import (
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
)

func TestColumnBreakPreservesHangingIndent(t *testing.T) {
	r := newGuardRenderer(t)
	r.numColumns = 2
	r.colSpecs = []columnRect{{x: 30, w: 200}, {x: 250, w: 240}}
	r.marL, r.contentW = 70, 160
	r.cursorY = r.pageH - r.marB
	r.ensureRoom(15)
	if r.marL != 290 || r.contentW != 200 {
		t.Fatalf("second column x=%g width=%g", r.marL, r.contentW)
	}
	r.cursorY = r.pageH - r.marB
	r.ensureRoom(15)
	if r.marL != 70 || r.contentW != 160 {
		t.Fatalf("next page x=%g width=%g", r.marL, r.contentW)
	}
}

func TestOpposingFloatsBlockColumn(t *testing.T) {
	r := newGuardRenderer(t)
	r.contentW = 245
	r.lineHeight = docx.LineHeight{Rule: "exact", Pt: 15}
	left, right := floatAtom(5, 80), floatAtom(5, 90)
	right.anchorAlignH = "right"
	r.drawFloatingShapeWithWrap(&right)
	r.drawFloatingShapeWithWrap(&left)
	if r.cursorY != r.marT+105 {
		t.Fatalf("text resumes at %g", r.cursorY)
	}
}

func TestTopBottomPicturesShareParagraphOrigin(t *testing.T) {
	r := newGuardRenderer(t)
	r.lineHeight = docx.LineHeight{Rule: "exact", Pt: 15}
	pics := []atom{floatAtom(5, 130), floatAtom(150, 100)}
	for i := range pics {
		pics[i].anchorWrap = "topAndBottom"
	}
	if err := r.layoutLine(pics, docx.AlignLeft, ""); err != nil {
		t.Fatal(err)
	}
	if r.cursorY != r.marT+250+15 {
		t.Fatalf("cursor %g", r.cursorY)
	}
}

func TestMergedCellUsesContinuationHeight(t *testing.T) {
	r := newGuardRenderer(t)
	p := docx.Paragraph{LineHeight: docx.LineHeight{Rule: "exact", Pt: 20}}
	first := docx.TableCell{VMerge: "restart", Blocks: []docx.Block{p, p, p}}
	other := docx.TableCell{Blocks: []docx.Block{p}}
	table := docx.Table{DefaultCellMargins: docx.CellMargins{Set: docx.MarginPresence{Top: true, Bottom: true}},
		ColumnWidthsTwips: []int{1200, 3000}, Rows: []docx.TableRow{
			{Cells: []docx.TableCell{first, other}},
			{Cells: []docx.TableCell{{VMerge: "continue"}, other}},
		}}
	if got := r.measureTable(table); got != 60 {
		t.Fatalf("height %g, want 60", got)
	}
}
