package render

import (
	"strings"
	"unicode"

	"github.com/hanxi/docx2pdf-go/internal/docx"
	"golang.org/x/text/unicode/norm"
)

// CompatGlyph 为可用字体都没有字形的字符返回视觉等价的替代写法。
//
// 触发条件是 covered(r) 为假：此时原字符只能画成缺字形方框，换成等价
// 写法只会更好。原文只要能绘制就一律保持不变，所以这条规则不会改写
// 任何字体正常覆盖的文本。候选写法依次是 Unicode NFKC 兼容分解（如
// ㎒ → MHz、不换行空格 → 空格）和 lookAlikes 里的手工条目；候选里的
// 每个字符都必须可打印且被 covered 覆盖，全部不满足时返回 ok=false。
func CompatGlyph(r rune, covered func(rune) bool) (string, bool) {
	if r < 0x80 || covered(r) {
		return "", false
	}
	candidates := []string{norm.NFKC.String(string(r))}
	candidates = append(candidates, lookAlikes[r]...)
	for _, candidate := range candidates {
		if candidate == "" || candidate == string(r) {
			continue
		}
		if runesCovered(candidate, covered) {
			return candidate, true
		}
	}
	return "", false
}

func runesCovered(s string, covered func(rune) bool) bool {
	for _, c := range s {
		if !unicode.IsPrint(c) || !covered(c) {
			return false
		}
	}
	return s != ""
}

// lookAlikes 列出没有兼容分解、但中文字体经常缺失的字符及其视觉等价
// 写法，按优先级排列。∼ U+223C 没有兼容分解；Noto Sans SC 完整版也没有
// 它的字形，而中文文档里它几乎都表示范围（t₁∼t₂），所以优先换成全角
// 波浪线 U+301C，字体连它也没有时退回 ASCII 波浪号。
var lookAlikes = map[rune][]string{
	0x223C: {"\u301c", "~"},
}

// glyphCovered 报告渲染器为该字符可能选用的字体族里是否有人具备其字形。
// 与 chooseFamily 的候选对齐：run 选中的字体、粗体/斜体变体、回退字体、
// 符号字体与粗体回退。其它文档字体（另一段文字专用的具名字体）不算数，
// 因为 chooseFamily 不会把字符路由过去。
func (r *renderer) glyphCovered(rn rune, p docx.RunProps) bool {
	has := func(family string) bool {
		face := r.familyFace(family)
		if face == nil {
			return false
		}
		glyph, err := face.GlyphIndex(nil, rn)
		return err == nil && glyph != 0
	}
	if has(r.selectFont(p)) {
		return true
	}
	for _, family := range []string{r.chooseFamily(rn, p), boldFamily, italicFamily, fallbackFamily, symbolFamily} {
		if has(family) {
			return true
		}
	}
	if r.fallbackBold != nil {
		glyph, err := r.fallbackBold.GlyphIndex(nil, rn)
		return err == nil && glyph != 0
	}
	return false
}

// rewriteMissingGlyphs 把任何可用字体都没有字形的字符换成兼容等价写法。
// 文本能正常绘制时返回原文。
func (r *renderer) rewriteMissingGlyphs(text string, p docx.RunProps) string {
	var out strings.Builder
	changed := false
	for _, rn := range text {
		if replacement, ok := CompatGlyph(rn, func(c rune) bool { return r.glyphCovered(c, p) }); ok {
			out.WriteString(replacement)
			changed = true
			continue
		}
		out.WriteRune(rn)
	}
	if !changed {
		return text
	}
	return out.String()
}
