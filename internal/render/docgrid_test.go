package render

import (
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
)

// TestApplyLineHeight_DocGridSnap exercises the new behavior where
// w:docGrid w:linePitch snaps line heights up to a grid step. This is
// what CJK documents rely on so consecutive lines align to the page's
// underlying ruled grid.
func TestApplyLineHeight_DocGridSnap(t *testing.T) {
	r := makeTestRenderer(t)
	// 400 twips = 20 pt pitch. Natural lineH 14 should snap to 20.
	r.activeDocGrid = docx.DocGrid{Type: "lines", LinePitch: 400}
	got := r.applyLineHeight(14)
	if got != 20 {
		t.Errorf("docGrid snap: got %v want 20", got)
	}
	// Natural lineH 21 should snap to 40 (next multiple).
	got = r.applyLineHeight(21)
	if got != 40 {
		t.Errorf("docGrid snap multi: got %v want 40", got)
	}
}

// TestApplyLineHeight_DocGridIgnoresWhenNoneOrExact confirms that no
// snapping happens when the grid is "none" or the rule is "exact".
func TestApplyLineHeight_DocGridIgnoresWhenNoneOrExact(t *testing.T) {
	r := makeTestRenderer(t)
	r.activeDocGrid = docx.DocGrid{Type: "default", LinePitch: 400}
	got := r.applyLineHeight(14)
	if got != 14 {
		t.Errorf("none-grid should not snap: got %v want 14", got)
	}
	r.activeDocGrid = docx.DocGrid{Type: "lines", LinePitch: 400}
	r.lineHeight = docx.LineHeight{Rule: "exact", Pt: 12}
	got = r.applyLineHeight(14)
	if got != 12 {
		t.Errorf("exact rule should bypass snap: got %v want 12", got)
	}
}

func TestDocGridMultipleSpacingDoesNotRoundUpToDouble(t *testing.T) {
	r := makeTestRenderer(t)
	r.activeDocGrid = docx.DocGrid{Type: "lines", LinePitch: 312}
	for _, multiple := range []float64{1, 1.25, 1.3, 2} {
		r.lineHeight = docx.LineHeight{Rule: "auto", Mul: multiple}
		want := 15.6 * multiple
		if got := r.applyLineHeight(14.4); got < want-1e-6 || got > want+1e-6 {
			t.Errorf("%g 倍行距 = %g，期望 %g", multiple, got, want)
		}
	}
}

func TestEmptyParagraphAppliesLineAndAfterSpacing(t *testing.T) {
	r := makeTestRenderer(t)
	r.pageH = 842
	p := docx.Paragraph{
		Mark:          docx.RunProps{FontSize: 20},
		SpacingBefore: 2,
		SpacingAfter:  5,
		LineHeight:    docx.LineHeight{Rule: "auto", Mul: 1.5},
	}
	const want = 2 + 20*1.2*1.5 + 5
	if height := r.measureParagraph(p); height != want {
		t.Errorf("measured height = %g, want %g", height, want)
	}
	start := r.cursorY
	if err := r.drawParagraph(p); err != nil {
		t.Fatal(err)
	}
	if height := r.cursorY - start; height != want {
		t.Errorf("rendered height = %g, want %g", height, want)
	}
}

// A line whose height comes from an inline picture keeps the picture's own
// height on the line grid. Snapping it up to whole steps made a header logo
// sink half a line lower than Word and WPS place it.
func TestDocGridKeepsInlinePictureHeight(t *testing.T) {
	r := makeTestRenderer(t)
	r.activeDocGrid = docx.DocGrid{Type: "lines", LinePitch: 312}
	const picture = 31.9
	for _, tc := range []struct {
		rule docx.LineHeight
		name string
	}{
		{docx.LineHeight{Rule: "auto"}, "single"},
		{docx.LineHeight{Rule: "auto", Mul: 1.25}, "1.25x"},
	} {
		r.lineHeight = tc.rule
		if got := r.lineHeightWithPicture(picture, picture); got != picture {
			t.Errorf("%s 行距下的图片行高 = %g，期望保持 %g", tc.name, got, picture)
		}
	}
	// A text line taller than the picture still snaps to the grid.
	r.lineHeight = docx.LineHeight{Rule: "auto"}
	if got := r.lineHeightWithPicture(20, 10); got != 31.2 {
		t.Errorf("文字主导的行高 = %g，期望吸附到 31.2", got)
	}
}
