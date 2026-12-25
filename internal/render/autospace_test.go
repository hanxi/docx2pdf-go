package render

import (
	"math"
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
)

func autoSpaceRenderer(de, dn bool) *renderer {
	return &renderer{
		opts:                 Options{DefaultFontSize: 10.5},
		paragraphAutoSpaceDE: de,
		paragraphAutoSpaceDN: dn,
	}
}

func TestAutoSpaceScriptClassification(t *testing.T) {
	cases := []struct {
		rn                      rune
		eastAsian, latin, digit bool
	}{
		{'中', true, false, false},
		{'あ', true, false, false},
		{'ア', true, false, false},
		{'한', true, false, false},
		{'M', false, true, false},
		{'v', false, true, false},
		{'5', false, false, true},
		{'。', false, false, false},
		{'，', false, false, false},
		{'(', false, false, false},
		{'Ａ', false, false, false}, // 全角字母不参与
		{'１', false, false, false}, // 全角数字不参与
	}
	for _, c := range cases {
		e, l, d := autoSpaceScript(c.rn)
		if e != c.eastAsian || l != c.latin || d != c.digit {
			t.Errorf("U+%04X: got (%v,%v,%v), want (%v,%v,%v)", c.rn, e, l, d, c.eastAsian, c.latin, c.digit)
		}
	}
}

func TestAutoSpaceWanted(t *testing.T) {
	cases := []struct {
		prev, cur rune
		de, dn    bool
		want      bool
	}{
		{'为', 'M', true, true, true},   // 东亚 ↔ 拉丁，走 DE
		{'M', '的', true, true, true},   // 拉丁 ↔ 东亚，走 DE
		{'为', '5', true, true, true},   // 东亚 ↔ 数字，走 DN
		{'5', '的', true, true, true},   // 数字 ↔ 东亚，走 DN
		{'为', 'M', false, true, false}, // DE 关闭
		{'为', '5', true, false, false}, // DN 关闭
		{'M', '5', true, true, false},  // 西文之间不加
		{'为', '的', true, true, false},  // 东亚之间不加
		{'为', '。', true, true, false},  // 标点不加
		{'。', 'M', true, true, false},  // 标点不加
	}
	for _, c := range cases {
		if got := autoSpaceWanted(c.prev, c.cur, c.de, c.dn); got != c.want {
			t.Errorf("autoSpaceWanted(%q,%q,de=%v,dn=%v) = %v, want %v", c.prev, c.cur, c.de, c.dn, got, c.want)
		}
	}
}

func TestApplyAutoSpaceAcrossBoundary(t *testing.T) {
	r := autoSpaceRenderer(true, true)
	atoms := []atom{
		{kind: atomWord, text: "质量为", width: 31.5},
		{kind: atomWord, text: "M", width: 8},
		{kind: atomWord, text: "的", width: 10.5},
	}
	r.applyAutoSpace(atoms)
	want := 10.5 * autoSpaceEm
	if atoms[0].autoSpacePt != 0 {
		t.Errorf("首 atom 不该带间距：%v", atoms[0].autoSpacePt)
	}
	for i := 1; i < len(atoms); i++ {
		if math.Abs(atoms[i].autoSpacePt-want) > 1e-9 {
			t.Errorf("atoms[%d].autoSpacePt = %v, want %v", i, atoms[i].autoSpacePt, want)
		}
	}
	// 间距并进 width，绘制时靠 autoSpacePt 右移。
	if math.Abs(atoms[1].width-(8+want)) > 1e-9 {
		t.Errorf("atoms[1].width = %v, want %v", atoms[1].width, 8+want)
	}
}

func TestApplyAutoSpaceUsesEffectiveFontSize(t *testing.T) {
	r := autoSpaceRenderer(true, true)
	atoms := []atom{
		{kind: atomWord, text: "加速度", width: 31.5},
		{kind: atomWord, text: "a", width: 5},
		{kind: atomWord, text: "1", width: 3.5, props: docx.RunProps{VertAlign: "subscript"}},
		{kind: atomWord, text: "和", width: 10.5},
	}
	r.applyAutoSpace(atoms)
	// 加速度↔a 是东亚↔拉丁，加；a↔1 都是西文，不加；1↔和 是数字↔东亚，
	// 间距按后一个 atom 的字号。
	want := 10.5 * autoSpaceEm
	if math.Abs(atoms[1].autoSpacePt-want) > 1e-9 {
		t.Errorf("atoms[1].autoSpacePt = %v, want %v", atoms[1].autoSpacePt, want)
	}
	if atoms[2].autoSpacePt != 0 {
		t.Errorf("西文之间不该有间距：%v", atoms[2].autoSpacePt)
	}
	if math.Abs(atoms[3].autoSpacePt-want) > 1e-9 {
		t.Errorf("atoms[3].autoSpacePt = %v, want %v", atoms[3].autoSpacePt, want)
	}
	// 后一个 atom 是下标时按缩放后的字号。
	sub := []atom{
		{kind: atomWord, text: "为", width: 10.5},
		{kind: atomWord, text: "5", width: 3.5, props: docx.RunProps{VertAlign: "subscript"}},
	}
	r.applyAutoSpace(sub)
	if want := 10.5 * 0.65 * autoSpaceEm; math.Abs(sub[1].autoSpacePt-want) > 1e-9 {
		t.Errorf("下标间距 = %v, want %v", sub[1].autoSpacePt, want)
	}
}

func TestApplyAutoSpaceSkipsPunctuationAndExplicitSpace(t *testing.T) {
	r := autoSpaceRenderer(true, true)
	atoms := []atom{
		{kind: atomWord, text: "质量", width: 21},
		{kind: atomWord, text: "。", width: 10.5},
		{kind: atomWord, text: "M", width: 8},
		{kind: atomSpace, width: 2.6},
		{kind: atomWord, text: "的", width: 10.5},
	}
	r.applyAutoSpace(atoms)
	for i, a := range atoms {
		if a.autoSpacePt != 0 {
			t.Errorf("atoms[%d] 不该带间距：%v", i, a.autoSpacePt)
		}
	}
}

func TestApplyAutoSpaceRespectsSwitches(t *testing.T) {
	// 只开 DN：字母边界不加，数字边界加。
	r := autoSpaceRenderer(false, true)
	atoms := []atom{
		{kind: atomWord, text: "为", width: 10.5},
		{kind: atomWord, text: "M", width: 8},
		{kind: atomWord, text: "的", width: 10.5},
		{kind: atomWord, text: "5", width: 5},
	}
	r.applyAutoSpace(atoms)
	if atoms[1].autoSpacePt != 0 || atoms[2].autoSpacePt != 0 {
		t.Errorf("DE 关闭时字母边界不该有间距：%v / %v", atoms[1].autoSpacePt, atoms[2].autoSpacePt)
	}
	if atoms[3].autoSpacePt == 0 {
		t.Errorf("DN 开启时数字边界应有间距")
	}
	// 两个开关都关：整体不动。
	off := autoSpaceRenderer(false, false)
	plain := []atom{
		{kind: atomWord, text: "为", width: 10.5},
		{kind: atomWord, text: "5", width: 5},
	}
	off.applyAutoSpace(plain)
	if plain[1].autoSpacePt != 0 || plain[1].width != 5 {
		t.Errorf("关闭后不应改动：%v / %v", plain[1].autoSpacePt, plain[1].width)
	}
}

func TestApplyAutoSpaceIsIdempotent(t *testing.T) {
	r := autoSpaceRenderer(true, true)
	atoms := []atom{
		{kind: atomWord, text: "为", width: 10.5},
		{kind: atomWord, text: "M", width: 8},
	}
	r.applyAutoSpace(atoms)
	first := atoms[1].width
	// runsToAtoms 的递归调用会再跑一遍 post-pass，不能重复插入。
	r.applyAutoSpace(atoms)
	if atoms[1].width != first || atoms[1].autoSpacePt != 10.5*autoSpaceEm {
		t.Errorf("重复应用后 width=%v autoSpacePt=%v", atoms[1].width, atoms[1].autoSpacePt)
	}
}

func TestSetAutoSpaceDefaultsOn(t *testing.T) {
	r := &renderer{}
	r.setAutoSpace(docx.Paragraph{})
	if !r.paragraphAutoSpaceDE || !r.paragraphAutoSpaceDN {
		t.Fatalf("缺省应开启：DE=%v DN=%v", r.paragraphAutoSpaceDE, r.paragraphAutoSpaceDN)
	}
	off := false
	on := true
	r.setAutoSpace(docx.Paragraph{AutoSpaceDE: &off, AutoSpaceDN: &on})
	if r.paragraphAutoSpaceDE || !r.paragraphAutoSpaceDN {
		t.Fatalf("显式值未生效：DE=%v DN=%v", r.paragraphAutoSpaceDE, r.paragraphAutoSpaceDN)
	}
}
