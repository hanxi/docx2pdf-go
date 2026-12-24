package docx

import (
	"image"
	"image/color"
	"reflect"
	"testing"
)

func practiceGridImage() image.Image {
	img := image.NewGray(image.Rect(0, 0, 100, 40))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for _, y := range []int{4, 14, 24, 34} {
		for x := 4; x <= 94; x++ {
			img.SetGray(x, y, color.Gray{Y: 0})
		}
	}
	for _, x := range []int{4, 34, 64, 94} {
		for y := 4; y <= 34; y++ {
			img.SetGray(x, y, color.Gray{Y: 0})
		}
	}
	return img
}

func TestRuledGridLines(t *testing.T) {
	cols, rows := ruledGridLines(practiceGridImage())
	if !reflect.DeepEqual(cols, []float64{4, 34, 64, 94}) || !reflect.DeepEqual(rows, []float64{4, 14, 24, 34}) {
		t.Fatalf("格线 = %v / %v", cols, rows)
	}
	for _, img := range []image.Image{nil, image.NewRGBA(image.Rect(0, 0, 100, 40)), image.NewGray(image.Rect(0, 0, 100, 40))} {
		cols, rows := ruledGridLines(img)
		if len(cols) != 0 || len(rows) != 0 {
			t.Fatal("普通或透明图片被误认成练习格")
		}
	}
}

func squarePracticeImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 50, 50))
	// 透明背景、实线外框和虚线十字，复现 DOCX 中的田字格图片。
	for i := 1; i <= 47; i++ {
		img.Set(1, i, color.Black)
		img.Set(47, i, color.Black)
		img.Set(i, 1, color.Black)
		img.Set(i, 47, color.Black)
		if i%4 < 2 {
			img.Set(24, i, color.Black)
			img.Set(i, 24, color.Black)
		}
	}
	return img
}

func TestSeparateSquareGridsKeepTheirGapsAndCharacterOrder(t *testing.T) {
	child := DrawingChild{Kind: "shape", NoFill: true, NoStroke: true, TxbxText: "九   九  个", ExtCXEMU: 110 * 12700, ExtCYEMU: 35 * 12700}
	doc := &Document{Images: map[string]image.Image{"square": squarePracticeImage()}}
	var pictures []DrawingChild
	for _, x := range []int64{70, 0, 40} {
		pictures = append(pictures, DrawingChild{Kind: "pic", RID: "square", OffXEMU: x * 12700, OffYEMU: 4 * 12700, ExtCXEMU: 30 * 12700, ExtCYEMU: 30 * 12700})
	}
	for _, text := range []string{"九   九  个", "王   王  子"} {
		child.TxbxText = text
		grid := groupTextGrid(child, pictures, doc)
		if grid == nil || len(grid.Cells) != 3 {
			t.Fatalf("未识别 %q 的田字格: %+v", text, grid)
		}
		for i, c := range grid.Cells {
			want := []float64{15, 55, 85}[i]
			if !closeEnough((c.LeftPt+c.RightPt)/2, want-0.6) || !closeEnough((c.TopPt+c.BottomPt)/2, 18.4) {
				t.Errorf("第%d格位置不正确: %+v", i+1, c)
			}
		}
		if child.TxbxText != text {
			t.Fatal("不应修改原文")
		}
	}
	if groupTextGrid(child, pictures[:2], doc) != nil {
		t.Fatal("格子与汉字数量不符时应保留普通文本框布局")
	}
}

func TestGroupTextGridKeepsTheMatchingPictureCoordinates(t *testing.T) {
	picture := DrawingChild{Kind: "pic", RID: "grid", OffXEMU: 10 * 12700, OffYEMU: 5 * 12700, ExtCXEMU: 100 * 12700, ExtCYEMU: 40 * 12700}
	child := DrawingChild{Kind: "shape", NoFill: true, NoStroke: true, TxbxText: "a  a   a", OffXEMU: 20 * 12700, ExtCXEMU: 100 * 12700, ExtCYEMU: 45 * 12700}
	doc := &Document{Images: map[string]image.Image{"grid": practiceGridImage()}}
	other := picture
	other.OffXEMU += 200 * 12700
	grid := groupTextGrid(child, []DrawingChild{other, picture, child}, doc)
	if grid == nil {
		t.Fatal("未识别练习格")
	}
	if !reflect.DeepEqual(grid.Columns, []float64{-6, 24, 54, 84}) || grid.TopPt != 19 || grid.BottomPt != 29 {
		t.Fatalf("坐标映射错误: %+v", grid)
	}
	for _, text := range []string{"normal text", "a o e", "a  a", "九 九 九"} {
		child.TxbxText = text
		if groupTextGrid(child, []DrawingChild{picture, child}, doc) != nil {
			t.Errorf("误认普通文本 %q", text)
		}
	}
}
