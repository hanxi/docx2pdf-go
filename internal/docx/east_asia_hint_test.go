package docx

import (
	"bytes"
	"testing"
)

// w:rFonts w:hint="eastAsia" marks script-ambiguous characters (spaces,
// quotes, dashes) as East Asian so Word measures them with the CJK face.
func TestRunFontsEastAsiaHintIsParsed(t *testing.T) {
	data := buildDocxParts(t, map[string]string{
		"word/document.xml": `<document><body><p>
<r><rPr><rFonts ascii="KaiTi" hint="eastAsia"/></rPr><t xml:space="preserve"> </t></r>
<r><rPr><rFonts ascii="KaiTi"/></rPr><t xml:space="preserve"> </t></r>
</p></body></document>`,
	})
	doc, err := Parse(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	runs := doc.Body[0].(Paragraph).Runs
	if len(runs) != 2 {
		t.Fatalf("got %d runs", len(runs))
	}
	if !runs[0].Props.EastAsiaHint {
		t.Error("hint=eastAsia run did not set EastAsiaHint")
	}
	if runs[1].Props.EastAsiaHint {
		t.Error("run without hint reported EastAsiaHint")
	}
}
