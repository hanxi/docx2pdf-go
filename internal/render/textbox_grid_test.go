package render

import (
	"math"
	"os"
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

// practiceGridShape 是三格四线练习格，内容为同一个字母，run 声明拼音字体。
func practiceGridShape(ch string) *docx.VMLShape {
	return practiceGridShapeWithFont(ch, "汉语拼音")
}

// practiceGridShapeWithFont 允许指定 run 声明的字体名。
func practiceGridShapeWithFont(ch, family string) *docx.VMLShape {
	props := docx.RunProps{FontSize: 18, FontFamily: family}
	return &docx.VMLShape{
		TextGrid: &docx.TextBoxGrid{Columns: []float64{0, 32, 64, 96}, TopPt: 8, BottomPt: 16},
		TextBoxBlocks: []docx.Block{docx.Paragraph{Runs: []docx.Run{
			{Text: ch + "  ", Props: props},
			{Text: ch + "   ", Props: props},
			{Text: ch, Props: props},
		}}},
	}
}

// singleStoreAFont 返回一个含 U+0251 的系统字体，测试环境没有时跳过。
func singleStoreAFont(t *testing.T) []byte {
	t.Helper()
	path := findSystemFont()
	if path == embeddedFontSentinel {
		t.Skip("系统没有可用的 TrueType 字体")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("读取系统字体 %s 失败: %v", path, err)
	}
	face, err := sfnt.Parse(data)
	if err != nil {
		t.Skipf("解析系统字体 %s 失败: %v", path, err)
	}
	if glyph, err := face.GlyphIndex(nil, 'ɑ'); err != nil || glyph == 0 {
		t.Skipf("系统字体 %s 没有 U+0251", path)
	}
	return data
}

// 原文档用“汉语拼音”字体把练习格里的 a 画成单层，字体缺失时回退成
// 双层 a，必须改用 U+0251 的单层 ɑ。
func TestSubstitutedPracticeAUsesTheSingleStoreGlyph(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, singleStoreAFont(t))
	letters := r.gridLetterPositions(practiceGridShape("a"))
	if len(letters) != 3 {
		t.Fatalf("定位数量 = %d", len(letters))
	}
	face := r.familyFace(defaultFamily)
	glyph, err := face.GlyphIndex(nil, 'ɑ')
	if err != nil || glyph == 0 {
		t.Fatalf("字体缺少 U+0251: %v", err)
	}
	for i, letter := range letters {
		if letter.text != "ɑ" {
			t.Errorf("第%d格字符 = %q，应为单层 ɑ", i+1, letter.text)
		}
		bounds, _, err := face.GlyphBounds(nil, glyph, fixed.Int26_6(letter.props.FontSize*64), font.HintingNone)
		if err != nil {
			t.Fatal(err)
		}
		cx := letter.x + float64(bounds.Min.X+bounds.Max.X)/128
		cy := letter.baseline + float64(bounds.Min.Y+bounds.Max.Y)/128
		if math.Abs(cx-float64(16+i*32)) > 0.02 || math.Abs(cy-12) > 0.02 {
			t.Errorf("第%d格中心 = (%g,%g)", i+1, cx, cy)
		}
	}
}

// 常规字体没有 U+0251 时改用兜底字体族，两种字体都没有才保留双层 a。
func TestSubstitutedPracticeAUsesTheFallbackFaceForTheSingleStoreGlyph(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, embeddedRegularFont)
	r.rememberFontSource(fallbackFamily, singleStoreAFont(t))
	r.fonts[fallbackFamily] = true
	letters := r.gridLetterPositions(practiceGridShape("a"))
	if len(letters) != 3 {
		t.Fatalf("定位数量 = %d", len(letters))
	}
	for i, letter := range letters {
		if letter.text != "ɑ" || letter.family != fallbackFamily {
			t.Errorf("第%d格 = %q/%s，应为 ɑ/%s", i+1, letter.text, letter.family, fallbackFamily)
		}
	}
}

func TestSubstitutedPracticeAKeepsTheDoubleStoreGlyphWithoutCoverage(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, embeddedRegularFont)
	letters := r.gridLetterPositions(practiceGridShape("a"))
	if len(letters) != 3 {
		t.Fatalf("定位数量 = %d", len(letters))
	}
	for i, letter := range letters {
		if letter.text != "a" {
			t.Errorf("第%d格字符 = %q，字体缺少 U+0251 时应保留 a", i+1, letter.text)
		}
	}
}

// 英文书写练习里的 a 不是拼音，不能改写成 ɑ。
func TestPracticeGridKeepsLettersOutsidePinyinRuns(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, singleStoreAFont(t))
	letters := r.gridLetterPositions(practiceGridShapeWithFont("a", "Times New Roman"))
	if len(letters) != 3 {
		t.Fatalf("定位数量 = %d", len(letters))
	}
	for i, letter := range letters {
		if letter.text != "a" || letter.tone != 0 {
			t.Errorf("第%d格 = %q/%U，非拼音 run 应保持 a", i+1, letter.text, letter.tone)
		}
	}
}

// 练习格里的带声调 a 同样换成单层 ɑ，并记下要叠加的声调。
func TestPracticeGridRewritesTonedA(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, pinyinToneFont(t))
	letters := r.gridLetterPositions(practiceGridShape("ā"))
	if len(letters) != 3 {
		t.Fatalf("定位数量 = %d", len(letters))
	}
	for i, letter := range letters {
		if letter.text != "ɑ" || letter.tone != 0x0304 {
			t.Errorf("第%d格 = %q/%U，应为 ɑ/U+0304", i+1, letter.text, letter.tone)
		}
	}
}
