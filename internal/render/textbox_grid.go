package render

import (
	"strings"
	"unicode"

	"github.com/hanxi/docx2pdf-go/internal/docx"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

type gridLetter struct {
	text        string
	props       docx.RunProps
	family      string
	x, baseline float64
}

// 原字体缺失时，连续空格的宽度不能再代表练习格间距。
// 只对解析器确认的四线练习格使用格子几何，普通文本框保持原排版。
func (r *renderer) gridLetterPositions(s *docx.VMLShape) []gridLetter {
	grid := s.TextGrid
	if grid == nil || len(s.TextBoxBlocks) != 1 || (len(grid.Cells) == 0 && grid.BottomPt <= grid.TopPt) {
		return nil
	}
	p, ok := s.TextBoxBlocks[0].(docx.Paragraph)
	if !ok {
		return nil
	}
	var letters []gridLetter
	for _, run := range p.Runs {
		if run.ImageID != "" || run.VMLShape != nil || run.IsBreak || run.Props.Vanish {
			return nil
		}
		for _, ch := range run.Text {
			if unicode.IsSpace(ch) {
				continue
			}
			letters = append(letters, gridLetter{text: string(ch), props: run.Props})
		}
	}
	if len(grid.Cells) != 0 {
		return r.squareGridLetterPositions(letters, grid.Cells)
	}
	if len(letters)+1 != len(grid.Columns) {
		return nil
	}
	for i := range letters {
		letter := &letters[i]
		family := r.selectFont(letter.props)
		// 有实际文档字体时保留作者的字距和基线。
		if strings.HasPrefix(family, "doc-name-") || strings.HasPrefix(family, embFamilyPrefix) {
			return nil
		}
		face := r.familyFace(family)
		if face == nil {
			return nil
		}
		size := letter.props.FontSize
		if size <= 0 {
			size = r.opts.DefaultFontSize
		}
		xglyph, err := face.GlyphIndex(nil, 'x')
		if err != nil || xglyph == 0 {
			return nil
		}
		xbounds, _, err := face.GlyphBounds(nil, xglyph, fixed.Int26_6(size*64), font.HintingNone)
		if err != nil || xbounds.Max.Y <= xbounds.Min.Y {
			return nil
		}
		height := float64(xbounds.Max.Y-xbounds.Min.Y) / 64
		room := (grid.BottomPt - grid.TopPt) * 0.88
		if height > room {
			size *= room / height
		}
		ppem := fixed.Int26_6(size * 64)
		xbounds, _, err = face.GlyphBounds(nil, xglyph, ppem, font.HintingNone)
		if err != nil {
			return nil
		}
		glyph, err := face.GlyphIndex(nil, []rune(letter.text)[0])
		if err != nil || glyph == 0 {
			return nil
		}
		bounds, _, err := face.GlyphBounds(nil, glyph, ppem, font.HintingNone)
		if err != nil {
			return nil
		}
		letter.props.FontSize = size
		letter.family = family
		letter.x = (grid.Columns[i]+grid.Columns[i+1])/2 - float64(bounds.Min.X+bounds.Max.X)/128
		// a/o/e 等中格字母按实际字形居中；高字母和下伸字母则共享
		// x-height 基线，从而保留 b/p 等在上、下格中的伸展。
		minY, maxY := xbounds.Min.Y, xbounds.Max.Y
		tolerance := (xbounds.Max.Y - xbounds.Min.Y) / 6
		if bounds.Min.Y >= minY-tolerance && bounds.Max.Y <= maxY+tolerance {
			minY, maxY = bounds.Min.Y, bounds.Max.Y
		}
		letter.baseline = (grid.TopPt+grid.BottomPt)/2 - float64(minY+maxY)/128
	}
	return letters
}

// 汉字以实际字形的边界在整格内居中，不使用拉丁字体的 x-height。
func (r *renderer) squareGridLetterPositions(letters []gridLetter, cells []docx.TextGridCell) []gridLetter {
	if len(letters) != len(cells) {
		return nil
	}
	for i := range letters {
		letter := &letters[i]
		ch := []rune(letter.text)[0]
		if !unicode.Is(unicode.Han, ch) {
			return nil
		}
		family := r.chooseFamily(ch, letter.props)
		face := r.familyFace(family)
		if face == nil {
			return nil
		}
		glyph, err := face.GlyphIndex(nil, ch)
		if err != nil || glyph == 0 {
			return nil
		}
		size := letter.props.FontSize
		if size <= 0 {
			size = r.opts.DefaultFontSize
		}
		bounds, _, err := face.GlyphBounds(nil, glyph, fixed.Int26_6(size*64), font.HintingNone)
		if err != nil {
			return nil
		}
		cell := cells[i]
		w, h := cell.RightPt-cell.LeftPt, cell.BottomPt-cell.TopPt
		gw, gh := float64(bounds.Max.X-bounds.Min.X)/64, float64(bounds.Max.Y-bounds.Min.Y)/64
		if w <= 0 || h <= 0 || gw <= 0 || gh <= 0 {
			return nil
		}
		scale := min(1, w*0.85/gw, h*0.85/gh)
		if scale < 1 {
			size *= scale
			bounds, _, err = face.GlyphBounds(nil, glyph, fixed.Int26_6(size*64), font.HintingNone)
			if err != nil {
				return nil
			}
		}
		letter.props.FontSize = size
		letter.family = family
		letter.x, letter.baseline = centerGridGlyph(bounds, cell)
	}
	return letters
}

func centerGridGlyph(bounds fixed.Rectangle26_6, cell docx.TextGridCell) (float64, float64) {
	return (cell.LeftPt+cell.RightPt)/2 - float64(bounds.Min.X+bounds.Max.X)/128,
		(cell.TopPt+cell.BottomPt)/2 - float64(bounds.Min.Y+bounds.Max.Y)/128
}

func (r *renderer) drawGridLetters(s *docx.VMLShape, left, top float64) bool {
	letters := r.gridLetterPositions(s)
	if len(letters) == 0 {
		return false
	}
	for _, letter := range letters {
		if err := r.applyFontFamily(letter.props, letter.family); err != nil {
			continue
		}
		r.pdf.SetX(left + letter.x)
		r.pdf.SetY(top + letter.baseline)
		_ = r.pdf.Text(letter.text)
	}
	return true
}
