package render

import (
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
	"golang.org/x/image/font/sfnt"
)

// coveredBy 返回按 cmap 判定的 covered 回调，模拟字体实际覆盖的字符。
func coveredBy(face *sfnt.Font) func(rune) bool {
	return func(r rune) bool {
		glyph, err := face.GlyphIndex(nil, r)
		return err == nil && glyph != 0
	}
}

func TestCompatGlyphRewritesUncoveredTildeOperator(t *testing.T) {
	ascii := func(r rune) bool { return r < 0x80 }
	got, ok := CompatGlyph('∼', ascii)
	if !ok || got != "~" {
		t.Fatalf("字体只有 ASCII 时 ∼ 应改写为 ~，得到 %q / %v", got, ok)
	}
	// 中文字体优先用全角波浪线表示范围。
	cjk := func(r rune) bool { return r < 0x80 || r == '\u301c' }
	if got, ok := CompatGlyph('∼', cjk); !ok || got != "\u301c" {
		t.Fatalf("字体具备 U+301C 时 ∼ 应改写为全角波浪线，得到 %q / %v", got, ok)
	}
	got, ok = CompatGlyph('㎒', ascii)
	if !ok || got != "MHz" {
		t.Fatalf("㎒ 应改写为 MHz，得到 %q / %v", got, ok)
	}
	got, ok = CompatGlyph('\u00a0', ascii)
	if !ok || got != " " {
		t.Fatalf("不换行空格应改写为空格，得到 %q / %v", got, ok)
	}
}

func TestCompatGlyphKeepsCoveredOrUnreplaceableText(t *testing.T) {
	for _, r := range []rune{'a', 'é', '∼', '中', '\u0301', '\ufeff'} {
		if got, ok := CompatGlyph(r, func(rune) bool { return true }); ok {
			t.Errorf("U+%04X 可绘制时不应改写，得到 %q", r, got)
		}
	}
	nothing := func(rune) bool { return false }
	for _, r := range []rune{'a', 'é', '中', '\u0301', '\ufeff', '\u2028'} {
		if got, ok := CompatGlyph(r, nothing); ok {
			t.Errorf("U+%04X 没有可用替代时不应改写，得到 %q", r, got)
		}
	}
	// 替代写法本身画不出来时保持原文。
	if got, ok := CompatGlyph('∼', nothing); ok {
		t.Fatalf("~ 不可绘制时不应改写，得到 %q", got)
	}
}

// 渲染层：所有字体都缺字形时换成兼容写法；字体能画时原文不变。
func TestRewriteMissingGlyphsFollowsFontCoverage(t *testing.T) {
	r := makeTestRenderer(t)
	r.rememberFontSource(defaultFamily, embeddedRegularFont)
	if covered := coveredBy(r.familyFace(defaultFamily))('∼'); covered {
		t.Skip("内嵌字体本身具备 U+223C")
	}
	props := docx.RunProps{}
	if got := r.rewriteMissingGlyphs("v∼t = 3m/s", props); got != "v~t = 3m/s" {
		t.Fatalf("缺字形的 ∼ 应换成 ~，得到 %q", got)
	}
	for _, text := range []string{"café 已知 α ≤ 3", "abc", ""} {
		if got := r.rewriteMissingGlyphs(text, props); got != text {
			t.Errorf("可绘制的文本 %q 不应改写，得到 %q", text, got)
		}
	}
}
