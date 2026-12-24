package render

import (
	"math"
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func TestSubstitutedPracticeLettersAreCenteredInTheirCells(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, embeddedRegularFont)
	for _, ch := range []string{"a", "o", "e"} {
		s := &docx.VMLShape{
			TextGrid: &docx.TextBoxGrid{Columns: []float64{0, 32, 64, 96}, TopPt: 8, BottomPt: 16},
			TextBoxBlocks: []docx.Block{docx.Paragraph{Runs: []docx.Run{
				{Text: ch + "  ", Props: docx.RunProps{FontSize: 18, FontFamily: "missing practice face"}},
				{Text: ch + "   ", Props: docx.RunProps{FontSize: 18}},
				{Text: ch, Props: docx.RunProps{FontSize: 18}},
			}}},
		}
		letters := r.gridLetterPositions(s)
		if len(letters) != 3 {
			t.Fatalf("%s 定位数量 = %d", ch, len(letters))
		}
		face := r.familyFace(defaultFamily)
		glyph, err := face.GlyphIndex(nil, []rune(ch)[0])
		if err != nil {
			t.Fatal(err)
		}
		for i, letter := range letters {
			bounds, _, err := face.GlyphBounds(nil, glyph, fixed.Int26_6(letter.props.FontSize*64), font.HintingNone)
			if err != nil {
				t.Fatal(err)
			}
			cx := letter.x + float64(bounds.Min.X+bounds.Max.X)/128
			cy := letter.baseline + float64(bounds.Min.Y+bounds.Max.Y)/128
			if math.Abs(cx-float64(16+i*32)) > 0.02 || math.Abs(cy-12) > 0.02 {
				t.Errorf("%s 第%d格中心 = (%g,%g)", ch, i+1, cx, cy)
			}
			if letter.baseline+float64(bounds.Min.Y)/64 < 8 || letter.baseline+float64(bounds.Max.Y)/64 > 16 {
				t.Errorf("%s 越过中格横线", ch)
			}
		}
	}
}

func TestSquareGridGlyphsAreCenteredWithUnequalGaps(t *testing.T) {
	// 汉字字形上下边界可能不对称，不能把基线当成字形中心。
	bounds := fixed.Rectangle26_6{Min: fixed.Point26_6{X: fixed.I(1), Y: fixed.I(-17)},
		Max: fixed.Point26_6{X: fixed.I(20), Y: fixed.I(2)}}
	for _, cell := range []docx.TextGridCell{
		{LeftPt: 0, RightPt: 30, TopPt: 4, BottomPt: 34},
		{LeftPt: 40, RightPt: 70, TopPt: 4, BottomPt: 34},
		{LeftPt: 70, RightPt: 100, TopPt: 4, BottomPt: 34},
	} {
		x, baseline := centerGridGlyph(bounds, cell)
		cx := x + float64(bounds.Min.X+bounds.Max.X)/128
		cy := baseline + float64(bounds.Min.Y+bounds.Max.Y)/128
		if math.Abs(cx-(cell.LeftPt+cell.RightPt)/2) > 1e-6 || math.Abs(cy-(cell.TopPt+cell.BottomPt)/2) > 1e-6 {
			t.Errorf("字形中心=(%g,%g)，田字格=%+v", cx, cy, cell)
		}
	}
}

func TestRegularTextLineHeightDoesNotChangeWithPracticeMetrics(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, embeddedRegularFont)
	_ = r.fontAscentPt(18, defaultFamily)
	if got := r.fontLineHeight(12, defaultFamily); math.Abs(got-14.4) > 1e-6 {
		t.Fatalf("普通行高 = %g", got)
	}
}

func TestResolvedPracticeFontKeepsAuthoredSpacing(t *testing.T) {
	r := makeTestRenderer(t)
	r.opts.ResolveFont = func(string, bool, bool) []byte { return embeddedRegularFont }
	r.namedCoverage = map[string]*sfnt.Font{}
	s := &docx.VMLShape{TextGrid: &docx.TextBoxGrid{Columns: []float64{0, 32, 64}, TopPt: 8, BottomPt: 16},
		TextBoxBlocks: []docx.Block{docx.Paragraph{Runs: []docx.Run{{Text: "a  a", Props: docx.RunProps{FontFamily: "actual font"}}}}}}
	if r.gridLetterPositions(s) != nil {
		t.Fatal("已解析字体不应触发格子替代排版")
	}
}
