package render

import (
	"strings"

	"github.com/hanxi/docx2pdf-go/internal/docx"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// 拼音里的 a 在“汉语拼音”字体下是单层字形。文档作者有时直接用 U+0251 的
// ɑ，有时用 ASCII a 加“汉语拼音”字体，带声调时则用预组合的 ā á ǎ à。字体
// 缺失时这些字符会退回双层 a，与同页的 ɑ 不一致。
const pinyinSingleStoreA = 'ɑ' // U+0251

// pinyinToneMarks 把带声调的预组合 a 映射到组合用变音符号。Unicode 没有
// “单层 ɑ + 声调”的预组合码位，只能用组合序列拼出来。
var pinyinToneMarks = map[rune]rune{
	'ā': 0x0304, // 一声 macron
	'á': 0x0301, // 二声 acute
	'ǎ': 0x030C, // 三声 caron
	'à': 0x0300, // 四声 grave
}

// pinyinTone 记录一个需要叠加在单层 ɑ 上方的声调符号。
type pinyinTone struct {
	index int  // 在 atom 文本中的字符索引
	mark  rune // 组合用变音符号
}

// isPinyinFontName 判断 run 声明的字体名是不是拼音字体。
func isPinyinFontName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return n != "" && (strings.Contains(n, "拼音") || strings.Contains(n, "pinyin"))
}

// pinyinRun 判断 run 是否声明了拼音字体。只有这类 run 才把 a 改写成单层 ɑ：
// á à ā ǎ 在法语、西班牙语、越南语等文档里同样常见，无条件改写会改坏它们。
// 判定与 resolveNamed / resolveEmbedded 的解析路径对齐：只看 ascii 槽，槽为
// 空时回落到主题字体；带调 a 不是 CJK，不会走东亚槽，所以东亚槽的字体名
// 不算数。
func (r *renderer) pinyinRun(p docx.RunProps) bool {
	if isPinyinFontName(p.FontFamily) {
		return true
	}
	if p.FontFamily == "" && r.doc != nil {
		return isPinyinFontName(r.doc.Theme.Fonts[p.ThemeFontRole])
	}
	return false
}

// isResolvedFontFamily 判断字体族是否来自文档内嵌字体或调用方按名字提供的
// 字体。这类字体能自己画出作者要的拼音字形，改写只是字体缺失时的兜底。
func isResolvedFontFamily(family string) bool {
	return strings.HasPrefix(family, "doc-name-") || strings.HasPrefix(family, embFamilyPrefix)
}

// rewritePinyinTonedA 把拼音 run 里的带声调 a 换成单层 ɑ，并返回需要叠加
// 绘制的声调。这是字体缺失时的兜底：run 声明的拼音字体能解析出来时一律保持
// 原文，即使它缺某个带调字形、最终由兜底字体绘制也不改写；字体还必须同时
// 具备 ɑ 和文本里出现的全部组合符号，否则同样保持原文，避免半替换。
// 正文只处理带调 a：不带调的 ASCII a 只在练习格路径改写（见 textbox_grid.go），
// 避免拼音 run 里夹的英文单词被误改。
func (r *renderer) rewritePinyinTonedA(text, family string, p docx.RunProps) (string, []pinyinTone) {
	if !strings.ContainsAny(text, "āáǎà") || !r.pinyinRun(p) {
		return text, nil
	}
	if isResolvedFontFamily(r.selectFont(p)) {
		return text, nil
	}
	face := r.familyFace(family)
	if face == nil {
		return text, nil
	}
	if glyph, err := face.GlyphIndex(nil, pinyinSingleStoreA); err != nil || glyph == 0 {
		return text, nil
	}
	runes := []rune(text)
	var tones []pinyinTone
	for i, rn := range runes {
		mark, ok := pinyinToneMarks[rn]
		if !ok {
			continue
		}
		if glyph, err := face.GlyphIndex(nil, mark); err != nil || glyph == 0 {
			return text, nil
		}
		tones = append(tones, pinyinTone{index: i, mark: mark})
		runes[i] = pinyinSingleStoreA
	}
	return string(runes), tones
}

// reindexTones 返回落在 [start, end) 字符范围内的声调，并把索引平移到新
// 文本的起点。拆分词 atom 时用它保住声调。
func reindexTones(tones []pinyinTone, start, end int) []pinyinTone {
	var out []pinyinTone
	for _, tone := range tones {
		if tone.index >= start && tone.index < end {
			out = append(out, pinyinTone{index: tone.index - start, mark: tone.mark})
		}
	}
	return out
}

// pinyinToneGap 是声调与字母之间保留的最小间距，按字号取比例。
const pinyinToneGap = 0.03

// effectiveFontSize 与 applyFontFamily 的字号计算保持一致：上标/下标按 0.65
// 缩放，w:fitText 再乘以 fitTextScale。声调偏移与字号成正比，必须用同一个值。
func (r *renderer) effectiveFontSize(p docx.RunProps) float64 {
	size := p.FontSize
	if size == 0 {
		size = r.opts.DefaultFontSize
	}
	if p.VertAlign == "superscript" || p.VertAlign == "subscript" {
		size *= 0.65
	}
	if r.fitTextScale > 0 && r.fitTextScale != 1.0 {
		size *= r.fitTextScale
	}
	return size
}

// pinyinToneOffset 返回声调符号相对 ɑ 起点的水平偏移与需要上移的距离。
// 组合符号在字体里的 advance 为 0，gopdf 也没有 GPOS 定位，所以这里按两者
// 的实际墨迹边界做水平居中；声调底部低于 ɑ 顶部时再整体上移，避免压字。
func (r *renderer) pinyinToneOffset(face *sfnt.Font, base, mark rune, size float64) (dx, lift float64, ok bool) {
	if face == nil {
		return 0, 0, false
	}
	baseGlyph, err := face.GlyphIndex(nil, base)
	if err != nil || baseGlyph == 0 {
		return 0, 0, false
	}
	markGlyph, err := face.GlyphIndex(nil, mark)
	if err != nil || markGlyph == 0 {
		return 0, 0, false
	}
	ppem := fixed.Int26_6(size * 64)
	baseBounds, _, err := face.GlyphBounds(nil, baseGlyph, ppem, font.HintingNone)
	if err != nil {
		return 0, 0, false
	}
	markBounds, _, err := face.GlyphBounds(nil, markGlyph, ppem, font.HintingNone)
	if err != nil {
		return 0, 0, false
	}
	// GlyphBounds 的 Y 轴向下为正，Min.Y 是字形顶部。
	dx = float64(baseBounds.Min.X+baseBounds.Max.X-markBounds.Min.X-markBounds.Max.X) / 128
	if overlap := float64(markBounds.Max.Y-baseBounds.Min.Y)/64 + size*pinyinToneGap; overlap > 0 {
		lift = overlap
	}
	return dx, lift, true
}

// drawPinyinTones 在已绘制的 atom 文本上方叠加声调符号，绘制后把光标放回
// Cell 结束时的位置。
func (r *renderer) drawPinyinTones(a atom, cx, topY float64) {
	if len(a.tones) == 0 {
		return
	}
	face := r.familyFace(a.fontFamily)
	if face == nil {
		return
	}
	size := r.effectiveFontSize(a.props)
	runes := []rune(a.text)
	for _, tone := range a.tones {
		if tone.index < 0 || tone.index >= len(runes) {
			continue
		}
		dx, lift, ok := r.pinyinToneOffset(face, runes[tone.index], tone.mark, size)
		if !ok {
			continue
		}
		var prefixW float64
		if tone.index > 0 {
			prefixW, _ = r.pdf.MeasureTextWidth(string(runes[:tone.index]))
		}
		r.pdf.SetX(cx + prefixW + dx)
		r.pdf.SetY(topY - lift)
		_ = r.pdf.Cell(nil, string(tone.mark))
	}
	r.pdf.SetX(cx + a.width)
	r.pdf.SetY(topY)
}
