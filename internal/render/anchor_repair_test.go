package render

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
)

// Word measures a space in a w:hint="eastAsia" run with the East Asian
// face — half an em for Chinese fonts. A substitute face's narrow space
// must not collapse the authored spacing.
func TestEastAsiaHintSpaceKeepsHalfEmAdvance(t *testing.T) {
	r := makeTestRenderer(t)
	atoms := r.runsToAtoms([]docx.Run{
		{Text: " ", Props: docx.RunProps{FontSize: 12, EastAsiaHint: true, FontFamily: "missing kai face"}},
		{Text: " ", Props: docx.RunProps{FontSize: 12, FontFamily: "missing kai face"}},
	})
	if len(atoms) != 2 {
		t.Fatalf("got %d atoms", len(atoms))
	}
	if want := 6.0; math.Abs(atoms[0].width-want) > 0.01 {
		t.Errorf("hint=eastAsia space width = %g, want %g", atoms[0].width, want)
	}
	if atoms[1].width >= 6.0 {
		t.Errorf("plain space width = %g, want the substitute font's own advance", atoms[1].width)
	}
}

func whiteTestImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	return img
}

// A worksheet export can anchor a group of practice grids so its opaque
// pictures land on top of the behind-the-text artwork next to them. The
// group slides right until each picture starts at the artwork's edge.
func TestGroupOverBackdropSlidesRight(t *testing.T) {
	r := makeTestRenderer(t)
	r.marL, r.contentW, r.cursorY = 56.7, 481.9, 400
	img := whiteTestImage()
	r.doc.Images = map[string]image.Image{"backdrop": img, "grid": img}

	backdrop := atom{kind: atomImage, imageID: "backdrop", anchored: true, behind: true,
		anchorWrap: "tight", width: 37.7, height: 32.8, anchorOffsetXPt: 14.6, anchorOffsetYPt: 9}
	grid := func(off float64) atom {
		return atom{kind: atomImage, imageID: "grid", anchored: true, anchorWrap: "none",
			width: 102, height: 31.1, anchorGroupID: 1, anchorOffsetXPt: off, anchorOffsetYPt: 7}
	}
	letters := atom{kind: atomVMLShape, anchored: true, anchorWrap: "none",
		width: 101, height: 31, anchorGroupID: 1, anchorOffsetXPt: 0.1, anchorOffsetYPt: 7}
	atoms := []atom{grid(-7.4), grid(153.1), grid(317.1), letters, backdrop}

	r.nudgeGroupsOverBackdrops(atoms)

	// The first grid now starts where the backdrop ends.
	if want := 56.7 + 14.6 + 37.7; math.Abs(r.marL+atoms[0].anchorOffsetXPt-want) > 0.01 {
		t.Errorf("first grid left = %g, want %g", r.marL+atoms[0].anchorOffsetXPt, want)
	}
	// Every child of the group keeps its relative distance.
	if d := atoms[1].anchorOffsetXPt - atoms[0].anchorOffsetXPt; math.Abs(d-160.5) > 0.01 {
		t.Errorf("grid spacing = %g, want 160.5", d)
	}
	if d := atoms[3].anchorOffsetXPt - atoms[0].anchorOffsetXPt; math.Abs(d-7.5) > 0.01 {
		t.Errorf("letters drifted from their grid: %g", d)
	}
	// The backdrop itself stays where the source anchored it.
	if atoms[4].anchorOffsetXPt != 14.6 {
		t.Errorf("backdrop moved to %g", atoms[4].anchorOffsetXPt)
	}
}

// A partial overlap may be the intended composition — only a picture that
// spans the whole backdrop triggers the repair.
func TestGroupPartiallyOverBackdropStays(t *testing.T) {
	r := makeTestRenderer(t)
	r.marL, r.contentW, r.cursorY = 56.7, 481.9, 400
	img := whiteTestImage()
	r.doc.Images = map[string]image.Image{"backdrop": img, "grid": img}

	backdrop := atom{kind: atomImage, imageID: "backdrop", anchored: true, behind: true,
		anchorWrap: "none", width: 37.7, height: 32.8, anchorOffsetXPt: 14.6, anchorOffsetYPt: 9}
	grid := atom{kind: atomImage, imageID: "grid", anchored: true, anchorWrap: "none",
		width: 102, height: 31.1, anchorGroupID: 1, anchorOffsetXPt: 20, anchorOffsetYPt: 7}
	atoms := []atom{grid, backdrop}

	r.nudgeGroupsOverBackdrops(atoms)

	if atoms[0].anchorOffsetXPt != 20 {
		t.Errorf("partially overlapping group moved to %g", atoms[0].anchorOffsetXPt)
	}
}

// A repair that would push the group's pictures past the right margin is
// skipped — the coverage is then the intended composition.
func TestGroupRepairStaysInsideTheColumn(t *testing.T) {
	r := makeTestRenderer(t)
	r.marL, r.contentW, r.cursorY = 56.7, 481.9, 400
	img := whiteTestImage()
	r.doc.Images = map[string]image.Image{"backdrop": img, "grid": img}

	backdrop := atom{kind: atomImage, imageID: "backdrop", anchored: true, behind: true,
		anchorWrap: "none", width: 37.7, height: 32.8, anchorOffsetXPt: 380, anchorOffsetYPt: 9}
	grid := atom{kind: atomImage, imageID: "grid", anchored: true, anchorWrap: "none",
		width: 102, height: 31.1, anchorGroupID: 1, anchorOffsetXPt: 360, anchorOffsetYPt: 7}
	atoms := []atom{grid, backdrop}

	r.nudgeGroupsOverBackdrops(atoms)

	if atoms[0].anchorOffsetXPt != 360 {
		t.Errorf("group moved past the column: %g", atoms[0].anchorOffsetXPt)
	}
}
