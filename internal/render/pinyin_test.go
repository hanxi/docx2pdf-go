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

// pinyinProps 是声明了拼音字体的 run 属性。
var pinyinProps = docx.RunProps{FontFamily: "汉语拼音"}

// pinyinToneFont 返回一个同时具备 ɑ 与四个组合声调符号的系统字体，测试
// 环境没有时跳过。
func pinyinToneFont(t *testing.T) []byte {
	t.Helper()
	for _, path := range systemFontCandidates() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		face, err := sfnt.Parse(data)
		if err != nil {
			continue
		}
		ok := true
		for _, rn := range append([]rune{pinyinSingleStoreA}, 0x0304, 0x0301, 0x030C, 0x0300) {
			if glyph, err := face.GlyphIndex(nil, rn); err != nil || glyph == 0 {
				ok = false
				break
			}
		}
		if ok {
			return data
		}
	}
	t.Skip("系统没有同时具备 ɑ 与组合声调符号的字体")
	return nil
}

// singleStoreAWithoutMarksFont 返回一个具备 ɑ 但缺少某个组合声调符号的
// 系统字体，用于验证半替换防护。
func singleStoreAWithoutMarksFont(t *testing.T) []byte {
	t.Helper()
	for _, path := range systemFontCandidates() {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		face, err := sfnt.Parse(data)
		if err != nil {
			continue
		}
		if glyph, err := face.GlyphIndex(nil, pinyinSingleStoreA); err != nil || glyph == 0 {
			continue
		}
		for _, mark := range []rune{0x0304, 0x0301, 0x030C, 0x0300} {
			if glyph, err := face.GlyphIndex(nil, mark); err != nil || glyph == 0 {
				return data
			}
		}
	}
	t.Skip("系统没有具备 ɑ 但缺少组合声调符号的字体")
	return nil
}

func TestRewritePinyinTonedAUsesTheSingleStoreGlyph(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, pinyinToneFont(t))
	text, tones := r.rewritePinyinTonedA("bà mā", defaultFamily, pinyinProps)
	if text != "bɑ mɑ" {
		t.Fatalf("改写结果 = %q，应为 %q", text, "bɑ mɑ")
	}
	want := []pinyinTone{{index: 1, mark: 0x0300}, {index: 4, mark: 0x0304}}
	if len(tones) != len(want) {
		t.Fatalf("声调数量 = %d，应为 %d", len(tones), len(want))
	}
	for i, tone := range tones {
		if tone != want[i] {
			t.Errorf("第%d个声调 = %+v，应为 %+v", i+1, tone, want[i])
		}
	}
}

func TestRewritePinyinTonedAKeepsTextWithoutCoverage(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, embeddedRegularFont)
	text, tones := r.rewritePinyinTonedA("bà mā", defaultFamily, pinyinProps)
	if text != "bà mā" || tones != nil {
		t.Fatalf("字体缺少 ɑ 时应保持原文，得到 %q / %+v", text, tones)
	}
}

func TestRewritePinyinTonedAKeepsTextWhenAMarkIsMissing(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, singleStoreAWithoutMarksFont(t))
	if text, tones := r.rewritePinyinTonedA("āáǎà", defaultFamily, pinyinProps); text != "āáǎà" || tones != nil {
		t.Fatalf("缺少组合符号时应保持原文，得到 %q / %+v", text, tones)
	}
}

// á à ā ǎ 在法语、西班牙语等文档里同样常见，只有声明了拼音字体的 run
// 才能改写，否则会把其它语言的文档改坏。门禁只看 ascii 槽与主题字体，
// 东亚槽不决定带调 a 的字形。
func TestRewritePinyinTonedAKeepsTextOutsidePinyinRuns(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, pinyinToneFont(t))
	for _, props := range []docx.RunProps{
		{},
		{FontFamily: "Times New Roman"},
		{EastAsiaFontFamily: "宋体"},
		{EastAsiaFontFamily: "汉语拼音"},
		{FontFamily: "Times New Roman", EastAsiaFontFamily: "汉语拼音"},
		{ThemeFontRole: "minorAscii"},
	} {
		text, tones := r.rewritePinyinTonedA("à bientôt, ā", defaultFamily, props)
		if text != "à bientôt, ā" || tones != nil {
			t.Errorf("run %+v 不应改写，得到 %q / %+v", props, text, tones)
		}
	}
}

// 门禁与 resolveNamed 的解析路径对齐：ascii 槽为空时回落到主题字体。
func TestPinyinRunFollowsTheFontResolutionPath(t *testing.T) {
	r := makeTestRenderer(t)
	r.doc.Theme.Fonts = map[string]string{"minorAscii": "汉语拼音", "majorAscii": "Times New Roman"}
	if !r.pinyinRun(docx.RunProps{ThemeFontRole: "minorAscii"}) {
		t.Error("主题字体是拼音字体时应判定为拼音 run")
	}
	if r.pinyinRun(docx.RunProps{ThemeFontRole: "majorAscii"}) {
		t.Error("主题字体不是拼音字体时不应判定为拼音 run")
	}
	if r.pinyinRun(docx.RunProps{FontFamily: "Times New Roman", ThemeFontRole: "minorAscii"}) {
		t.Error("ascii 槽优先于主题字体")
	}
	if !r.pinyinRun(pinyinProps) {
		t.Error("ascii 槽声明拼音字体时应判定为拼音 run")
	}
}

// 改写只是字体缺失时的兜底：run 声明的拼音字体能解析出来时由字体自己画，
// 即使它缺字形、最终由兜底字体绘制也不改写。
func TestRewritePinyinTonedAKeepsTextWithAResolvedFont(t *testing.T) {
	r := makeTestRenderer(t)
	r.opts.ResolveFont = func(string, bool, bool) []byte { return pinyinToneFont(t) }
	r.namedCoverage = map[string]*sfnt.Font{}
	family := r.selectFont(pinyinProps)
	if !isResolvedFontFamily(family) {
		t.Fatalf("字体族 = %q，应解析为命名或内嵌字体", family)
	}
	if text, tones := r.rewritePinyinTonedA("bà mā", family, pinyinProps); text != "bà mā" || tones != nil {
		t.Fatalf("有真实字体时不应改写，得到 %q / %+v", text, tones)
	}
	// 声明字体解析成功但最终由兜底字体绘制时，同样不改写。
	if text, tones := r.rewritePinyinTonedA("bà mā", fallbackFamily, pinyinProps); text != "bà mā" || tones != nil {
		t.Fatalf("声明字体已解析时不应改写，得到 %q / %+v", text, tones)
	}
}

func TestReindexTonesSplitsByRuneRange(t *testing.T) {
	tones := []pinyinTone{{index: 1, mark: 0x0300}, {index: 4, mark: 0x0304}}
	head := reindexTones(tones, 0, 2)
	if len(head) != 1 || head[0] != (pinyinTone{index: 1, mark: 0x0300}) {
		t.Errorf("head = %+v，应为索引不变的 0x0300", head)
	}
	tail := reindexTones(tones, 2, 5)
	if len(tail) != 1 || tail[0] != (pinyinTone{index: 2, mark: 0x0304}) {
		t.Errorf("tail = %+v，应为索引平移到 2 的 0x0304", tail)
	}
	if got := reindexTones(tones, 2, 2); got != nil {
		t.Errorf("空范围应返回 nil，得到 %+v", got)
	}
}

func TestEffectiveFontSizeMatchesApplyFontFamily(t *testing.T) {
	r := makeTestRenderer(t)
	if got := r.effectiveFontSize(docx.RunProps{FontSize: 12}); got != 12 {
		t.Errorf("常规字号 = %g，应为 12", got)
	}
	if got := r.effectiveFontSize(docx.RunProps{}); got != r.opts.DefaultFontSize {
		t.Errorf("默认字号 = %g，应为 %g", got, r.opts.DefaultFontSize)
	}
	if got := r.effectiveFontSize(docx.RunProps{FontSize: 12, VertAlign: "superscript"}); math.Abs(got-7.8) > 1e-9 {
		t.Errorf("上标字号 = %g，应为 7.8", got)
	}
	r.fitTextScale = 0.5
	if got := r.effectiveFontSize(docx.RunProps{FontSize: 12}); math.Abs(got-6) > 1e-9 {
		t.Errorf("fitText 字号 = %g，应为 6", got)
	}
}

func TestPinyinToneOffsetCentersTheMarkAboveTheBase(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, pinyinToneFont(t))
	face := r.familyFace(defaultFamily)
	const size = 12.0
	ppem := fixed.Int26_6(size * 64)
	baseGlyph, err := face.GlyphIndex(nil, pinyinSingleStoreA)
	if err != nil {
		t.Fatal(err)
	}
	baseBounds, _, err := face.GlyphBounds(nil, baseGlyph, ppem, font.HintingNone)
	if err != nil {
		t.Fatal(err)
	}
	baseCenter := float64(baseBounds.Min.X+baseBounds.Max.X) / 128
	baseTop := float64(baseBounds.Min.Y) / 64
	for rn, mark := range pinyinToneMarks {
		dx, lift, ok := r.pinyinToneOffset(face, pinyinSingleStoreA, mark, size)
		if !ok {
			t.Fatalf("%U: 无法计算声调位置", rn)
		}
		markGlyph, err := face.GlyphIndex(nil, mark)
		if err != nil {
			t.Fatal(err)
		}
		markBounds, _, err := face.GlyphBounds(nil, markGlyph, ppem, font.HintingNone)
		if err != nil {
			t.Fatal(err)
		}
		markCenter := float64(markBounds.Min.X+markBounds.Max.X)/128 + dx
		if math.Abs(markCenter-baseCenter) > 0.01 {
			t.Errorf("%U: 声调中心 = %g，应与 ɑ 中心 %g 对齐", rn, markCenter, baseCenter)
		}
		markBottom := float64(markBounds.Max.Y)/64 - lift
		if markBottom > baseTop-size*pinyinToneGap+0.01 {
			t.Errorf("%U: 声调底部 = %g，压到 ɑ 顶部 %g", rn, markBottom, baseTop)
		}
	}
}
