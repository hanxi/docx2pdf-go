package render

import (
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
	"github.com/signintech/gopdf"
)

// newGuardRenderer builds a renderer on a fresh A4 page with the cursor
// parked at the top margin, ready for reserveFloatingShapes.
func newGuardRenderer(t *testing.T) *renderer {
	t.Helper()
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	r := &renderer{
		pdf: pdf, doc: &docx.Document{},
		opts:  Options{DefaultFontSize: 11},
		pageW: gopdf.PageSizeA4.W, pageH: gopdf.PageSizeA4.H,
		marT: 72, marB: 72, contentW: gopdf.PageSizeA4.W - 144,
	}
	r.newPage()
	return r
}

func floatAtom(offsetY, height float64) atom {
	return atom{
		kind: atomImage, anchored: true, anchorWrap: "square",
		anchorAlignH: "left", anchorOffsetYPt: offsetY,
		width: 120, height: height,
	}
}

func TestReserveFloatingShapesPushesParagraphToNextPage(t *testing.T) {
	r := newGuardRenderer(t)
	r.cursorY = 700 // drawing would end at 700+40+120 = 860 > 770
	r.reserveFloatingShapes([]atom{floatAtom(40, 120)})
	if pages := r.pdf.GetNumberOfPages(); pages != 2 {
		t.Fatalf("pages = %d, want 2", pages)
	}
	if r.cursorY != r.marT {
		t.Errorf("cursor after guard = %g, want top margin %g", r.cursorY, r.marT)
	}
}

func TestReserveFloatingShapesKeepsFittingDrawing(t *testing.T) {
	r := newGuardRenderer(t)
	r.cursorY = 600 // 600+40+120 = 760 <= 770
	r.reserveFloatingShapes([]atom{floatAtom(40, 120)})
	if pages := r.pdf.GetNumberOfPages(); pages != 1 {
		t.Fatalf("pages = %d, want 1", pages)
	}
	if r.cursorY != 600 {
		t.Errorf("cursor = %g, want 600 (unchanged)", r.cursorY)
	}
}

func TestReserveFloatingShapesSkipsUnavoidableOverflow(t *testing.T) {
	cases := map[string]func(*renderer, []atom){
		"already at page top": func(r *renderer, _ []atom) { r.cursorY = r.marT },
		"taller than text area": func(r *renderer, atoms []atom) {
			r.cursorY = 400
			atoms[0].height = r.pageH
		},
		"negative offset": func(r *renderer, atoms []atom) {
			atoms[0].anchorOffsetYPt = -200
		},
		"no page breaks allowed": func(r *renderer, _ []atom) { r.noPageBreak = true },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			r := newGuardRenderer(t)
			r.cursorY = 700
			atoms := []atom{floatAtom(40, 120)}
			setup(r, atoms)
			r.reserveFloatingShapes(atoms)
			if pages := r.pdf.GetNumberOfPages(); pages != 1 {
				t.Errorf("pages = %d, want 1", pages)
			}
		})
	}
}

func TestReserveFloatingShapesIgnoresNonWrappingDrawings(t *testing.T) {
	r := newGuardRenderer(t)
	r.cursorY = 700
	inline := floatAtom(40, 120)
	inline.anchored = false
	behind := floatAtom(40, 120)
	behind.anchorWrap = ""
	absolute := floatAtom(40, 120)
	absolute.anchorSimplePosUsed = true
	empty := floatAtom(40, 0)
	r.reserveFloatingShapes([]atom{inline, behind, absolute, empty})
	if pages := r.pdf.GetNumberOfPages(); pages != 1 {
		t.Errorf("pages = %d, want 1", pages)
	}
}

func TestIsWrappingFloatMatchesDrawnShapes(t *testing.T) {
	wrapping := floatAtom(0, 10)
	if !isWrappingFloat(&wrapping) {
		t.Error("square side-anchored drawing should wrap")
	}
	tight := floatAtom(0, 10)
	tight.anchorWrap = "tight"
	if !isWrappingFloat(&tight) {
		t.Error("tight side-anchored drawing should wrap")
	}
	offsetOnly := floatAtom(0, 10)
	offsetOnly.anchorAlignH = ""
	offsetOnly.anchorOffsetXPt = 12
	if !isWrappingFloat(&offsetOnly) {
		t.Error("offset-positioned drawing should wrap")
	}
	centered := floatAtom(0, 10)
	centered.anchorAlignH = "center"
	if isWrappingFloat(&centered) {
		t.Error("center-anchored drawing must not enter the side-wrap path")
	}
}
