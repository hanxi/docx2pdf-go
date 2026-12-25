package render

import (
	"math"
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
)

func TestPunctuationCompressible(t *testing.T) {
	compressible := []rune{'。', '．', '，', '、', '；', '：', '！', '？', '）', '」', '》', '”', '…', '～'}
	for _, rn := range compressible {
		if !punctuationCompressible(rn) {
			t.Errorf("U+%04X: want compressible", rn)
		}
	}
	// 开括号墨迹靠右，挤右侧空白会压到墨迹上；汉字与拉丁字母不是标点。
	kept := []rune{'（', '「', '《', '“', '中', 'A', ' ', '1'}
	for _, rn := range kept {
		if punctuationCompressible(rn) {
			t.Errorf("U+%04X: want NOT compressible", rn)
		}
	}
}

func TestCompressPunctuationGate(t *testing.T) {
	if (&renderer{}).compressPunctuationEnabled() {
		t.Errorf("no doc: want false")
	}
	cases := map[string]bool{
		"":                                   false,
		"doNotCompress":                      false,
		"compressPunctuation":                true,
		"compressPunctuationAndJapaneseKana": true,
	}
	for val, want := range cases {
		r := &renderer{doc: &docx.Document{Settings: docx.Settings{CharacterSpacingControl: val}}}
		if got := r.compressPunctuationEnabled(); got != want {
			t.Errorf("CharacterSpacingControl=%q: got %v, want %v", val, got, want)
		}
	}
}

func TestSqueezeLinePunctuationProportional(t *testing.T) {
	line := []atom{
		{kind: atomWord, width: 10, compressPt: 5},
		{kind: atomImage, width: 80},
		{kind: atomWord, width: 10, compressPt: 5},
	}
	if slack := linePunctuationSlack(line); slack != 10 {
		t.Fatalf("slack = %v, want 10", slack)
	}
	applied := squeezeLinePunctuation(line, 4)
	if math.Abs(applied-4) > 1e-9 {
		t.Fatalf("applied = %v, want 4", applied)
	}
	// 两个标点各让出一半，图片宽度不受影响。
	if math.Abs(line[0].width-8) > 1e-9 || math.Abs(line[2].width-8) > 1e-9 {
		t.Errorf("punctuation widths = %v / %v, want 8 / 8", line[0].width, line[2].width)
	}
	if line[1].width != 80 {
		t.Errorf("image width = %v, want 80", line[1].width)
	}
}

func TestSqueezeLinePunctuationClamped(t *testing.T) {
	line := []atom{{kind: atomWord, width: 10, compressPt: 5}}
	// need 超过可压缩总量时只挤到总量为止。
	if applied := squeezeLinePunctuation(line, 40); applied != 5 {
		t.Fatalf("applied = %v, want 5", applied)
	}
	if line[0].width != 5 {
		t.Errorf("width = %v, want 5", line[0].width)
	}
	// 没有可压缩标点、或不需要压缩时原样返回。
	plain := []atom{{kind: atomWord, width: 10}}
	if applied := squeezeLinePunctuation(plain, 3); applied != 0 {
		t.Errorf("no slack: applied = %v, want 0", applied)
	}
	if plain[0].width != 10 {
		t.Errorf("no slack: width = %v, want 10", plain[0].width)
	}
	if applied := squeezeLinePunctuation(line, 0); applied != 0 {
		t.Errorf("zero need: applied = %v, want 0", applied)
	}
}
