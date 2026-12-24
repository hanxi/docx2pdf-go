package docx

import (
	"image"
	"math"
	"sort"
	"strings"
	"unicode"
)

// TextBoxGrid 保存组合图形内四线练习格的位置，坐标相对于文本框。
// 仅在原字体缺失时供渲染器按实际格子放置练习字母。
type TextBoxGrid struct {
	Columns         []float64
	TopPt, BottomPt float64
	// 田字格可以是彼此分离的图片，不能假定格子之间没有间隙。
	Cells []TextGridCell
}

type TextGridCell struct {
	LeftPt, RightPt, TopPt, BottomPt float64
}

func groupTextGrid(child DrawingChild, children []DrawingChild, doc *Document) *TextBoxGrid {
	if !child.NoFill || !child.NoStroke || child.RotationDeg != 0 {
		return nil
	}
	letters := strings.Fields(child.TxbxText)
	if len(letters) < 2 || len(letters) > 12 {
		return nil
	}
	han := true
	for _, letter := range letters {
		runes := []rune(letter)
		if len(runes) != 1 || !unicode.Is(unicode.Han, runes[0]) {
			han = false
			break
		}
	}
	if han {
		return groupSquareTextGrid(child, children, doc, len(letters))
	}
	// 不把普通句子或混合标签误认成练习格。
	for _, letter := range letters {
		if len([]rune(letter)) != 1 || !unicode.Is(unicode.Latin, []rune(letter)[0]) || letter != letters[0] {
			return nil
		}
	}
	for _, picture := range children {
		if picture.Kind != "pic" || picture.RotationDeg != 0 || picture.FlipH || picture.FlipV ||
			picture.CropT != 0 || picture.CropB != 0 || picture.CropL != 0 || picture.CropR != 0 {
			continue
		}
		// 同一父组中可能有多套练习格，只关联与文本框重叠的一套。
		overlapX := math.Min(float64(child.OffXEMU+child.ExtCXEMU), float64(picture.OffXEMU+picture.ExtCXEMU)) - math.Max(float64(child.OffXEMU), float64(picture.OffXEMU))
		overlapY := math.Min(float64(child.OffYEMU+child.ExtCYEMU), float64(picture.OffYEMU+picture.ExtCYEMU)) - math.Max(float64(child.OffYEMU), float64(picture.OffYEMU))
		if overlapX <= float64(child.ExtCXEMU)/2 || overlapY <= float64(child.ExtCYEMU)/2 {
			continue
		}
		img := doc.Images[doc.mediaID(picture.RID)]
		cols, rows := ruledGridLines(img)
		if len(rows) != 4 || len(cols) != len(letters)+1 {
			continue
		}
		bounds := img.Bounds()
		sx := float64(picture.ExtCXEMU) / emuPerPt / float64(bounds.Dx())
		sy := float64(picture.ExtCYEMU) / emuPerPt / float64(bounds.Dy())
		dx := float64(picture.OffXEMU-child.OffXEMU) / emuPerPt
		dy := float64(picture.OffYEMU-child.OffYEMU) / emuPerPt
		grid := &TextBoxGrid{TopPt: dy + rows[1]*sy, BottomPt: dy + rows[2]*sy}
		for _, col := range cols {
			grid.Columns = append(grid.Columns, dx+col*sx)
		}
		return grid
	}
	return nil
}

// ruledGridLines 仅接受小型、等距、四条横线的练习格；透明像素按白色处理。
func ruledGridLines(img image.Image) ([]float64, []float64) {
	return practiceGridLines(img, 4, 0.7)
}

func practiceGridLines(img image.Image, rowCount int, coverage float64) ([]float64, []float64) {
	if img == nil {
		return nil, nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 12 || h < 12 || w > 512 || h > 512 {
		return nil, nil
	}
	dark := func(x, y int) bool {
		r, g, blue, alpha := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
		gray := (299*uint64(r)+587*uint64(g)+114*uint64(blue))/1000 + uint64(65535-alpha)
		return gray < 48000
	}
	rowCounts := make([]int, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if dark(x, y) {
				rowCounts[y]++
			}
		}
	}
	rows := gridLineCenters(rowCounts, int(math.Ceil(float64(w)*coverage)))
	if len(rows) != rowCount || !evenGridLines(rows) {
		return nil, nil
	}
	top, bottom := int(rows[0]), int(rows[len(rows)-1])
	colCounts := make([]int, w)
	for x := 0; x < w; x++ {
		for y := top; y <= bottom; y++ {
			if dark(x, y) {
				colCounts[x]++
			}
		}
	}
	cols := gridLineCenters(colCounts, int(math.Ceil(float64(bottom-top+1)*coverage)))
	if len(cols) < 3 || len(cols) > 13 || !evenGridLines(cols) {
		return nil, nil
	}
	return cols, rows
}

// 独立田字格按横向位置排序，与文本中的汉字一一对应。
func groupSquareTextGrid(child DrawingChild, children []DrawingChild, doc *Document, count int) *TextBoxGrid {
	var cells []TextGridCell
	for _, picture := range children {
		if picture.Kind != "pic" || picture.RotationDeg != 0 || picture.FlipH || picture.FlipV ||
			picture.CropT != 0 || picture.CropB != 0 || picture.CropL != 0 || picture.CropR != 0 {
			continue
		}
		img := doc.Images[doc.mediaID(picture.RID)]
		cols, rows := practiceGridLines(img, 3, 0.4)
		if len(cols) != 3 || len(rows) != 3 {
			continue
		}
		b := img.Bounds()
		sx := float64(picture.ExtCXEMU) / emuPerPt / float64(b.Dx())
		sy := float64(picture.ExtCYEMU) / emuPerPt / float64(b.Dy())
		dx := float64(picture.OffXEMU-child.OffXEMU) / emuPerPt
		dy := float64(picture.OffYEMU-child.OffYEMU) / emuPerPt
		cell := TextGridCell{LeftPt: dx + cols[0]*sx, RightPt: dx + cols[2]*sx,
			TopPt: dy + rows[0]*sy, BottomPt: dy + rows[2]*sy}
		w, h := cell.RightPt-cell.LeftPt, cell.BottomPt-cell.TopPt
		if w <= 0 || h <= 0 || math.Abs(w-h) > math.Max(w, h)*0.15 {
			continue
		}
		// 排除同一大组里位于另一文本框下方的田字格。
		overlapX := math.Min(cell.RightPt, float64(child.ExtCXEMU)/emuPerPt) - math.Max(cell.LeftPt, 0)
		overlapY := math.Min(cell.BottomPt, float64(child.ExtCYEMU)/emuPerPt) - math.Max(cell.TopPt, 0)
		if overlapX < w*0.6 || overlapY < h*0.6 {
			continue
		}
		cells = append(cells, cell)
	}
	if len(cells) != count {
		return nil
	}
	sort.Slice(cells, func(i, j int) bool { return cells[i].LeftPt < cells[j].LeftPt })
	for i := 1; i < len(cells); i++ {
		if cells[i].LeftPt < cells[i-1].RightPt-(cells[i].RightPt-cells[i].LeftPt)*0.1 {
			return nil
		}
	}
	return &TextBoxGrid{Cells: cells}
}

func gridLineCenters(counts []int, threshold int) []float64 {
	var centers []float64
	for i := 0; i < len(counts); i++ {
		if counts[i] < threshold {
			continue
		}
		start := i
		for i+1 < len(counts) && counts[i+1] >= threshold {
			i++
		}
		centers = append(centers, float64(start+i)/2)
	}
	return centers
}

func evenGridLines(lines []float64) bool {
	if len(lines) < 2 {
		return false
	}
	gap := (lines[len(lines)-1] - lines[0]) / float64(len(lines)-1)
	if gap < 3 {
		return false
	}
	for i := 1; i < len(lines); i++ {
		if math.Abs(lines[i]-lines[i-1]-gap) > max(2, gap*0.15) {
			return false
		}
	}
	return true
}
