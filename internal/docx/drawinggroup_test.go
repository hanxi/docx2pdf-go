package docx

import (
	"bytes"
	"strings"
	"testing"
)

// groupDocument wraps a paragraph body in a minimal word/document.xml.
func groupDocument(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
 xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"
 xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
 xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
 xmlns:wpg="http://schemas.microsoft.com/office/word/2010/wordprocessingGroup"
 xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"
 xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<w:body>` + body + `</w:body></w:document>`
}

// pictureGrid is the handwriting grid Word puts behind a practice letter.
const pictureGrid = `<pic:pic>
  <pic:nvPicPr><pic:cNvPr id="64" name="图片 64"/><pic:cNvPicPr/></pic:nvPicPr>
  <pic:blipFill><a:blip r:embed="rId8"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>
  <pic:spPr><a:xfrm><a:off x="0" y="54591"/><a:ext cx="1296538" cy="395785"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>
 </pic:pic>`

// letterTextBox is the no-fill / no-line text box Word layers over the grid.
const letterTextBox = `<wps:wsp>
  <wps:cNvPr id="65" name="文本框 2"/>
  <wps:cNvSpPr txBox="1"/>
  <wps:spPr bwMode="auto">
   <a:xfrm><a:off x="102831" y="0"/><a:ext cx="1282890" cy="498143"/></a:xfrm>
   <a:prstGeom prst="rect"><a:avLst/></a:prstGeom>
   <a:noFill/>
   <a:ln w="9525"><a:noFill/><a:miter lim="800000"/><a:headEnd/><a:tailEnd/></a:ln>
  </wps:spPr>
  <wps:txbx><w:txbxContent><w:p><w:r><w:t xml:space="preserve">e  </w:t></w:r><w:r><w:t>e</w:t></w:r></w:p></w:txbxContent></wps:txbx>
  <wps:bodyPr rot="0" vert="horz" wrap="square" lIns="91440" tIns="45720" rIns="91440" bIns="45720" anchor="t" anchorCtr="0"><a:spAutoFit/></wps:bodyPr>
 </wps:wsp>`

func parseGroupParagraph(t *testing.T, body string) Paragraph {
	t.Helper()
	data := buildDocxParts(t, map[string]string{"word/document.xml": groupDocument(body)})
	doc, err := Parse(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Body) == 0 {
		t.Fatal("document has no blocks")
	}
	p, ok := doc.Body[0].(Paragraph)
	if !ok {
		t.Fatalf("first block is %T, want Paragraph", doc.Body[0])
	}
	return p
}

// A grouped drawing (grid picture + letter text box) must surface one run per
// child, each carrying its own position inside the group, instead of one
// stretched image plus an inline dump of the text box content.
func TestDrawingGroupChildrenKeepTheirPositions(t *testing.T) {
	p := parseGroupParagraph(t, `<w:p><w:r><w:drawing>
 <wp:anchor distT="0" distB="0" simplePos="0" relativeHeight="251681792" behindDoc="0" locked="0" layoutInCell="1" allowOverlap="1">
  <wp:simplePos x="0" y="0"/>
  <wp:positionH relativeFrom="column"><wp:posOffset>4751070</wp:posOffset></wp:positionH>
  <wp:positionV relativeFrom="paragraph"><wp:posOffset>26670</wp:posOffset></wp:positionV>
  <wp:extent cx="1384935" cy="497840"/>
  <wp:wrapNone/>
  <wp:docPr id="7" name="组合 7"/>
  <a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingGroup">
   <wpg:wgp>
    <wpg:cNvGrpSpPr/>
    <wpg:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1384935" cy="497840"/><a:chOff x="0" y="0"/><a:chExt cx="1385721" cy="498143"/></a:xfrm></wpg:grpSpPr>
    `+pictureGrid+letterTextBox+`
   </wpg:wgp>
  </a:graphicData></a:graphic>
 </wp:anchor>
</w:drawing></w:r></w:p>`)

	var images []Run
	var shapes []Run
	for _, run := range p.Runs {
		switch {
		case run.ImageID != "":
			images = append(images, run)
		case run.VMLShape != nil:
			shapes = append(shapes, run)
		case strings.TrimSpace(run.Text) != "":
			t.Errorf("group text box leaked into the paragraph flow: %q", run.Text)
		}
	}
	if len(images) != 1 || len(shapes) != 1 {
		t.Fatalf("got %d image runs and %d shape runs, want 1 and 1: %+v", len(images), len(shapes), p.Runs)
	}

	// The picture sits at the group's anchor plus its own offset inside the
	// group, scaled by ext/chExt.
	img := images[0]
	if !img.ImageAnchored {
		t.Error("picture run is not anchored")
	}
	if got, want := img.AnchorOffsetXPt, 4751070/emuPerPt; !closeEnough(got, want) {
		t.Errorf("picture AnchorOffsetXPt = %v, want %v", got, want)
	}
	if got, want := img.AnchorOffsetYPt, 26670/emuPerPt+54591/emuPerPt*497840/498143; !closeEnough(got, want) {
		t.Errorf("picture AnchorOffsetYPt = %v, want %v", got, want)
	}

	shape := shapes[0].VMLShape
	if shape.TextBox != "e  e" {
		t.Errorf("text box content = %q, want %q", shape.TextBox, "e  e")
	}
	if len(shape.TextBoxBlocks) == 0 {
		t.Error("text box lost its structured blocks")
	}
	if !shape.NoFill || !shape.NoStroke {
		t.Errorf("text box fill/line flags = (%v,%v), want both true", shape.NoFill, shape.NoStroke)
	}
	if got, want := shapes[0].AnchorOffsetXPt, 4751070/emuPerPt+102831/emuPerPt; !closeEnough(got, want) {
		t.Errorf("text box AnchorOffsetXPt = %v, want %v", got, want)
	}
	if !shapes[0].ImageAnchored {
		t.Error("text box run is not anchored")
	}
}

// Nested groups must project their children into the outer group's space.
func TestDrawingGroupNestedGroupsProjectChildren(t *testing.T) {
	p := parseGroupParagraph(t, `<w:p><w:r><w:drawing>
 <wp:anchor simplePos="0" relativeHeight="251674624" behindDoc="0">
  <wp:simplePos x="0" y="0"/>
  <wp:positionH relativeFrom="column"><wp:posOffset>-93980</wp:posOffset></wp:positionH>
  <wp:positionV relativeFrom="paragraph"><wp:posOffset>33960</wp:posOffset></wp:positionV>
  <wp:extent cx="5510708" cy="534416"/>
  <wp:wrapNone/>
  <wp:docPr id="59" name="组合 59"/>
  <a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingGroup">
   <wpg:wgp>
    <wpg:cNvGrpSpPr/>
    <wpg:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="5510708" cy="534416"/><a:chOff x="0" y="0"/><a:chExt cx="5510708" cy="534416"/></a:xfrm></wpg:grpSpPr>
    <wpg:grpSp>
     <wpg:cNvGrpSpPr/>
     <wpg:grpSpPr><a:xfrm><a:off x="2040941" y="36576"/><a:ext cx="1377950" cy="496570"/><a:chOff x="0" y="0"/><a:chExt cx="1378618" cy="497507"/></a:xfrm></wpg:grpSpPr>
     `+pictureGrid+letterTextBox+`
    </wpg:grpSp>
   </wpg:wgp>
  </a:graphicData></a:graphic>
 </wp:anchor>
</w:drawing></w:r></w:p>`)

	var shapes []Run
	for _, run := range p.Runs {
		if run.VMLShape != nil {
			shapes = append(shapes, run)
		}
	}
	if len(shapes) != 1 {
		t.Fatalf("got %d shape runs, want 1: %+v", len(shapes), p.Runs)
	}
	// Group offset (2040941) + text box offset inside the nested group
	// (102831), on top of the drawing's own anchor offset (-93980).
	want := -93980/emuPerPt + (2040941+102831)/emuPerPt
	if got := shapes[0].AnchorOffsetXPt; !closeEnough(got, want) {
		t.Errorf("nested text box AnchorOffsetXPt = %v, want %v", got, want)
	}
}

// mc:AlternateContent must keep preferring the DrawingML Choice for groups —
// the VML fallback carries no anchor geometry.
func TestDrawingGroupAlternateContentPrefersChoice(t *testing.T) {
	p := parseGroupParagraph(t, `<w:p><w:r>
 <mc:AlternateContent>
  <mc:Choice Requires="wpg"><w:drawing>
   <wp:anchor simplePos="0" relativeHeight="251674624" behindDoc="0">
    <wp:simplePos x="0" y="0"/>
    <wp:positionH relativeFrom="column"><wp:posOffset>3618560</wp:posOffset></wp:positionH>
    <wp:positionV relativeFrom="paragraph"><wp:posOffset>85725</wp:posOffset></wp:positionV>
    <wp:extent cx="1377950" cy="496570"/>
    <wp:wrapNone/>
    <wp:docPr id="296" name="组合 296"/>
    <a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingGroup">
     <wpg:wgp>
      <wpg:cNvGrpSpPr/>
      <wpg:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1377950" cy="496570"/><a:chOff x="0" y="0"/><a:chExt cx="1378618" cy="497507"/></a:xfrm></wpg:grpSpPr>
      `+pictureGrid+letterTextBox+`
     </wpg:wgp>
    </a:graphicData></a:graphic>
   </wp:anchor>
  </w:drawing></mc:Choice>
  <mc:Fallback><w:pict>
   <v:group xmlns:v="urn:schemas-microsoft-com:vml" id="组合 296" style="position:absolute;margin-left:284.95pt;margin-top:6.75pt;width:108.5pt;height:39.1pt" coordsize="13786,4975">
    <v:shape id="s1" style="position:absolute;left:0;top:0;width:1296;height:395" type="#_x0000_t75"><v:imagedata r:id="rId9"/></v:shape>
   </v:group>
  </w:pict></mc:Fallback>
 </mc:AlternateContent>
</w:r></w:p>`)

	var anchored int
	for _, run := range p.Runs {
		if (run.ImageID != "" || run.VMLShape != nil) && run.ImageAnchored {
			anchored++
		}
	}
	if anchored != 2 {
		t.Fatalf("got %d anchored runs, want 2 (picture + text box): %+v", anchored, p.Runs)
	}
}

func closeEnough(got, want float64) bool {
	d := got - want
	return d < 0.05 && d > -0.05
}
