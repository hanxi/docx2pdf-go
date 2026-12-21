package render

import (
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
	"github.com/signintech/gopdf"
	"golang.org/x/image/font/gofont/gobold"
)

func TestBoldFallbackOnlyForUncoveredCJK(t *testing.T) {
	doc := &docx.Document{EmbeddedFonts: map[string]docx.EmbeddedFont{"Original": {Bold: gobold.TTF}}}
	r := renderer{doc: doc, pdf: new(gopdf.GoPdf), fonts: map[string]bool{fallbackFamily: true}}
	r.pdf.Start(gopdf.Config{})
	r.registerEmbeddedFonts()
	var loads int
	r.opts.ResolveFallbackBold = func() []byte {
		loads++
		return gobold.TTF // valid face without Han glyphs
	}
	style := docx.RunProps{FontFamily: "Original", Bold: true}
	if got := r.chooseFamily('A', style); got != "emb-0-b" {
		t.Fatalf("expected embedded bold face, got %q", got)
	}
	if got := r.chooseFamily('汉', docx.RunProps{}); got != fallbackFamily || loads != 0 {
		t.Fatalf("regular CJK face = %q, bold loads = %d", got, loads)
	}
	for _, ch := range "汉字" {
		if got := r.chooseFamily(ch, style); got != fallbackFamily {
			t.Fatalf("expected usable regular fallback for %q, got %q", ch, got)
		}
	}
	if loads != 1 {
		t.Errorf("loaded fallback bold %d times", loads)
	}
}

func TestListFormatOverridesPreserveSequence(t *testing.T) {
	base := docx.NumLevel{Start: 1, Text: "%1", Format: "decimal"}
	letter := docx.NumLevel{Start: 1, Text: "%1", Format: "upperLetter"}
	n := docx.Numbering{
		Abstract:  map[int]docx.AbstractNum{3: {Levels: map[int]docx.NumLevel{0: base, 1: {Start: 1, Text: "%1.%2", Format: "decimal"}}}},
		NumToAbs:  map[int]int{11: 3, 12: 3, 13: 3},
		Overrides: map[int]map[int]docx.NumOverride{12: {0: {LvlReplace: &letter}}, 13: {0: {StartOverride: 9}}},
	}
	r := renderer{doc: &docx.Document{Numbering: n}, counters: map[int]map[int]int{}, listContinuations: listContinuations(n)}
	for _, tt := range []struct {
		id, level int
		want      string
	}{{11, 0, "1"}, {12, 0, "B"}, {12, 1, "B.1"}, {12, 0, "C"}, {13, 0, "9"}, {11, 0, "4"}} {
		got, _, _, _, _, _, _ := r.resolveListMarker(docx.ListInfo{NumID: tt.id, Level: tt.level})
		if got != tt.want {
			t.Errorf("list %d level %d = %q, want %q", tt.id, tt.level, got, tt.want)
		}
	}
	n.NumToAbs[14] = 3
	if _, linked := listContinuations(n)[12]; linked {
		t.Error("ambiguous base must not join two separate lists")
	}
}

func TestAutomaticListGapsAndExplicitSpacing(t *testing.T) {
	a := docx.Paragraph{List: &docx.ListInfo{NumID: 3}, SpacingBefore: 6, SpacingAfter: 9, AutoBefore: true, AutoAfter: true}
	b := a
	b.List = &docx.ListInfo{NumID: 3, Level: 1}
	c := a
	c.List = &docx.ListInfo{NumID: 4}
	blocks := []docx.Block{a, b, c}
	for i, expected := range [][2]float64{{6, 0}, {0, 9}, {6, 9}} {
		p := listSpacing(blocks, i, blocks[i].(docx.Paragraph))
		if p.SpacingBefore != expected[0] || p.SpacingAfter != expected[1] {
			t.Errorf("item %d gaps %.1f, %.1f", i, p.SpacingBefore, p.SpacingAfter)
		}
	}
	b.AutoBefore = false
	if p := listSpacing(blocks, 1, b); p.SpacingBefore != 6 {
		t.Error("lost explicit spacing")
	}
}

func TestFootnoteMarkIsInlineAndDoesNotMutateSource(t *testing.T) {
	blocks := []docx.Block{docx.Paragraph{Runs: []docx.Run{{NoteMark: true}, {Text: " footnote"}}}}
	for _, label := range []string{"2", "iv"} {
		out := noteBlocks(blocks, label)
		if len(out) != 1 || out[0].(docx.Paragraph).Runs[0].Text != label {
			t.Fatalf("marker moved to a new line: %+v", out)
		}
		if blocks[0].(docx.Paragraph).Runs[0].Text != "" {
			t.Fatal("modified the reusable note")
		}
	}
}

func TestDrawingHeightExcludesTextMultiplier(t *testing.T) {
	r := renderer{lineHeight: docx.LineHeight{Rule: "auto", Mul: 1.5}}
	if r.lineHeightWithPicture(100, 100) != 100 || r.applyLineHeight(12) != 18 {
		t.Fatal("automatic spacing scaled an image or lost text spacing")
	}
	r.lineHeight = docx.LineHeight{Rule: "exact", Pt: 19}
	if r.lineHeightWithPicture(100, 100) != 19 {
		t.Fatal("lost exact line spacing")
	}
}

func TestParagraphGapsUseLargerSpacingAndRespectBreaks(t *testing.T) {
	first := docx.Paragraph{SpacingAfter: 10}
	next := docx.Paragraph{SpacingBefore: 24}
	for _, tc := range []struct {
		prev docx.Block
		add  float64
	}{
		{first, 14},
		{docx.Paragraph{SpacingAfter: 26}, 0},
		{docx.Paragraph{SpacingAfter: 10, Runs: []docx.Run{{IsBreak: true, Text: "\f"}}}, 24},
		{docx.Table{}, 24},
	} {
		if got := paragraphSpacing([]docx.Block{tc.prev, next}, 1, next).SpacingBefore; got != tc.add {
			t.Errorf("extra space after %T = %v pt, want %v", tc.prev, got, tc.add)
		}
	}
	next.PageBreak = true
	if got := paragraphSpacing([]docx.Block{first, next}, 1, next).SpacingBefore; got != 24 {
		t.Errorf("page break reduced spacing to %v", got)
	}
}
