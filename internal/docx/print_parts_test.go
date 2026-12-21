package docx

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestHeaderAndFooterMediaAreScopedToPart(t *testing.T) {
	picture := func(w int) string {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, 1))); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	const run = `<p><r><drawing><inline><extent cx="127000" cy="127000"/><blip embed="same"/></inline></drawing></r></p>`
	data := buildDocxParts(t, map[string]string{
		"word/document.xml": `<document><body>` + run + `<sectPr><headerReference type="default" id="h"/><footerReference type="default" id="f"/><pgMar header="720" footer="0"/></sectPr></body></document>`,
		"word/_rels/document.xml.rels": `<Relationships>
 <Relationship Id="same" Type="test/image" Target="media/body.png"/>
 <Relationship Id="h" Type="test/header" Target="header.xml"/>
 <Relationship Id="f" Type="test/footer" Target="footer.xml"/></Relationships>`,
		"word/header.xml":            "<hdr>" + run + "</hdr>",
		"word/footer.xml":            "<ftr>" + run + "</ftr>",
		"word/_rels/header.xml.rels": `<Relationships><Relationship Id="same" Type="test/image" Target="/word/media/logo.png"/></Relationships>`,
		"word/_rels/footer.xml.rels": `<Relationships><Relationship Id="same" Type="test/image" Target="media/body.png" TargetMode="External"/></Relationships>`,
		"word/media/body.png":        picture(4), "word/media/logo.png": picture(7),
	})
	doc, err := Parse(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	sec := doc.Sections[0]
	if sec.HeaderTwips == nil || *sec.HeaderTwips != 720 || sec.FooterTwips == nil || *sec.FooterTwips != 0 {
		t.Fatal("lost explicit edge distances")
	}
	for _, tt := range []struct {
		blocks []Block
		width  int
	}{{sec.Blocks, 4}, {sec.HeaderBlocks, 7}, {sec.FooterBlocks, 0}} {
		if len(tt.blocks) == 0 {
			t.Fatal("missing story")
		}
		id := tt.blocks[0].(Paragraph).Runs[0].ImageID
		width := 0
		if pic := doc.Images[id]; pic != nil {
			width = pic.Bounds().Dx()
		}
		if width != tt.width {
			t.Errorf("picture %q width = %d, want %d", id, width, tt.width)
		}
	}
}

func TestVMLGroupUsesChildCoordinatesAndPalette(t *testing.T) {
	data := buildDocxParts(t, map[string]string{"word/document.xml": `<document><body><p><r><pict>
 <group coordorigin="100,200" coordsize="400,300" style="position:absolute;width:40pt;height:30pt;mso-position-vertical-relative:bottom-margin-area">
 <shape connectortype="straight" style="left:100;top:200;width:350;height:200" strokecolor="#a7bfde [1620]"/>
 <oval style="left:400;top:400;width:100;height:100;v-text-anchor:middle" fillcolor="#7ba0cd [2420]"/>
 </group></pict></r></p></body></document>`})
	doc, err := Parse(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	run := doc.Body[0].(Paragraph).Runs[0]
	g := run.VMLShape
	if !run.ImageAnchored || g == nil || len(g.Children) != 2 || g.CoordSizeW != 400 || g.RelativeV != "bottom-margin-area" {
		t.Fatalf("missing group attributes: %+v", g)
	}
	line, oval := g.Children[0], g.Children[1]
	if line.Kind != "line" || line.StrokeColor != "A7BFDE" || oval.FillColor != "7BA0CD" || oval.OffsetXPt != 300 || oval.OffsetYPt != 200 || oval.TextAnchor != "ctr" {
		t.Fatalf("incorrect VML children %+v", g.Children)
	}
}

func TestLatinAndEastAsianRunFontsInheritIndependently(t *testing.T) {
	data := buildDocxParts(t, map[string]string{
		"word/document.xml": `<document><body><p><pPr><pStyle val="Body"/></pPr>
<r><rPr><rFonts ascii="Cambria" eastAsia="SimSun"/></rPr><t>Test 中文</t></r>
<r><rPr><rFonts eastAsia="KaiTi"/></rPr><t>Test 中文</t></r>
<r><rPr><rFonts asciiTheme="majorHAnsi"/></rPr><t>Theme 中文</t></r>
</p></body></document>`,
		"word/styles.xml": `<styles><style styleId="Body" type="paragraph"><rPr>
<rFonts ascii="Calibri" eastAsia="SimHei"/></rPr></style></styles>`,
	})
	doc, err := Parse(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	runs := doc.Sections[0].Blocks[0].(Paragraph).Runs
	if len(runs) != 3 {
		t.Fatalf("got %d runs", len(runs))
	}
	for i, want := range [][3]string{{"Cambria", "SimSun", ""}, {"Calibri", "KaiTi", ""}, {"", "SimHei", "majorAscii"}} {
		p := runs[i].Props
		if got := [3]string{p.FontFamily, p.EastAsiaFontFamily, p.ThemeFontRole}; got != want {
			t.Errorf("run %d fonts %q, want %q", i, got, want)
		}
	}
}

func TestParagraphShadingAndAutomaticSpacing(t *testing.T) {
	for _, tc := range []struct {
		name, compat  string
		before, after float64
	}{
		{"html", "", 14, 14},
		{"fixed", "<doNotUseHTMLParagraphAutoSpacing/>", 5, 10},
		{"explicitHTML", `<doNotUseHTMLParagraphAutoSpacing val="0"/>`, 14, 14},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := buildDocxParts(t, map[string]string{
				"word/settings.xml": "<settings><compat>" + tc.compat + "</compat></settings>",
				"word/styles.xml": `<styles>
<docDefaults><pPrDefault><pPr><shd fill="ABCDEF"/><spacing afterAutospacing="1"/></pPr></pPrDefault></docDefaults>
<style type="paragraph" styleId="Base"><pPr><shd val="clear" fill="FAFAFA" color="000000"/>
<spacing before="100" beforeAutospacing="1" after="100" afterAutospacing="true"/></pPr></style>
<style type="paragraph" styleId="Child"><basedOn val="Base"/></style>
<style type="paragraph" styleId="Plain"><basedOn val="Child"/><pPr><shd val="nil"/><spacing before="20" after="0"/></pPr></style>
</styles>`,
				"word/document.xml": `<document><body>
<p><r><t>defaults</t></r></p>
<p><pPr><pStyle val="Child"/></pPr><r><t>inherited</t></r></p>
<p><pPr><pStyle val="Child"/><shd val="nil" fill="123456"/><spacing before="40" after="60" afterAutospacing="0"/></pPr><r><t>reset</t></r></p>
<p><pPr><pStyle val="Plain"/></pPr><r><t>plain</t></r></p>
<p><pPr><shd val="solid" color="FF0000" fill="00FF00"/><spacing beforeAutospacing="on" after="20"/></pPr><r><t>solid</t></r></p>
</body></document>`,
			})
			doc, err := Parse(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range []struct {
				fill          string
				before, after float64
			}{
				{"ABCDEF", 0, tc.after}, {"FAFAFA", tc.before, tc.after},
				{"", 2, 3}, {"", 1, 0}, {"FF0000", tc.before, 1},
			} {
				p := doc.Sections[0].Blocks[i].(Paragraph)
				if p.Shading != want.fill || p.SpacingBefore != want.before || p.SpacingAfter != want.after {
					t.Errorf("paragraph %d: fill %q, spacing %g/%g, want %+v", i, p.Shading, p.SpacingBefore, p.SpacingAfter, want)
				}
			}
		})
	}
}
