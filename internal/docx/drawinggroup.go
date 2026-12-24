package docx

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"
)

// DrawingChild is one leaf shape inside a wpg:wgp / wpg:grpSp group.
// Geometry is already projected into the coordinate space of the drawing
// that owns the group, so the renderer can place every child on its own
// without replaying the group transform chain.
type DrawingChild struct {
	// Kind is "pic" for a picture child and "shape" for wsp / sp / cxnSp.
	Kind string
	// RID is the a:blip r:embed relationship id of a picture child.
	RID string
	// OffXEMU / OffYEMU / ExtCXEMU / ExtCYEMU place the child inside the
	// group's bounding box, in EMU.
	OffXEMU, OffYEMU   int64
	ExtCXEMU, ExtCYEMU int64
	// Crop* mirror a:srcRect on the child's blipFill, in percent.
	CropT, CropB, CropL, CropR float64
	ImageEffects               []ImageEffect
	// Prst / CustPath describe the child's own geometry.
	Prst     string
	CustPath string
	// Fill / NoFill and Stroke / NoStroke mirror a:solidFill and a:noFill
	// on the shape body and on a:ln. Word writes text boxes as a
	// no-fill / no-line rect, which must not grow a visible border.
	Fill           string
	NoFill         bool
	Stroke         string
	NoStroke       bool
	StrokeWeightPt float64
	HeadEnd        string
	TailEnd        string
	DashStyle      string
	CapStyle       string
	CompoundLn     string
	GradientKind   string
	GradientAngle  float64
	GradientStops  []GradientStop
	Shadow         *ShadowEffect
	InnerShadow    *ShadowEffect
	Glow           *GlowEffect
	Pattern        *PatternFill
	RotationDeg    float64
	FlipH          bool
	FlipV          bool
	// TxbxText / TxbxBlocks carry the child's w:txbxContent body.
	TxbxText   string
	TxbxBlocks []Block
	// TextAnchor / Text*InsetPt / TextVertical / TextAutoFit mirror the
	// child's a:bodyPr.
	TextAnchor        string
	TextLeftInsetPt   float64
	TextTopInsetPt    float64
	TextRightInsetPt  float64
	TextBottomInsetPt float64
	TextVertical      string
	TextAutoFit       string
}

// hasContent reports whether the child carries anything worth drawing.
func (c DrawingChild) hasContent() bool {
	if c.Kind == "pic" {
		return c.RID != ""
	}
	return c.TxbxText != "" || len(c.TxbxBlocks) > 0 || c.Prst != "" || c.CustPath != "" ||
		c.Fill != "" || c.Stroke != ""
}

// xfrmBox mirrors an <a:xfrm> element: the box a shape or group occupies in
// its parent space (off/ext), the child coordinate space of a group
// (chOff/chExt), plus the rotation / flip flags.
type xfrmBox struct {
	offX, offY       int64
	extCX, extCY     int64
	chOffX, chOffY   int64
	chExtCX, chExtCY int64
	rotDeg           float64
	flipH, flipV     bool
}

func (x xfrmBox) hasExt() bool   { return x.extCX > 0 && x.extCY > 0 }
func (x xfrmBox) hasChExt() bool { return x.chExtCX > 0 && x.chExtCY > 0 }

// projectChild maps a rect authored in the group's child coordinate space
// into the space the group's own off/ext are expressed in. Groups that
// declare no child space keep their children's coordinates as-is.
func (x xfrmBox) projectChild(offX, offY, extCX, extCY int64) (int64, int64, int64, int64) {
	scaleX, scaleY := 1.0, 1.0
	if x.hasChExt() && x.hasExt() {
		scaleX = float64(x.extCX) / float64(x.chExtCX)
		scaleY = float64(x.extCY) / float64(x.chExtCY)
	}
	nx := float64(x.offX) + (float64(offX)-float64(x.chOffX))*scaleX
	ny := float64(x.offY) + (float64(offY)-float64(x.chOffY))*scaleY
	return int64(math.Round(nx)), int64(math.Round(ny)),
		int64(math.Round(float64(extCX) * scaleX)), int64(math.Round(float64(extCY) * scaleY))
}

// emuAttr reads an EMU-valued attribute, returning 0 when absent or unparsable.
func emuAttr(se xml.StartElement, name string) int64 {
	v := attr(se, name)
	if v == "" {
		return 0
	}
	x, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return 0
	}
	return x
}

// readXfrm consumes an <a:xfrm> subtree and returns its box + flags.
func readXfrm(dec *xml.Decoder, start xml.StartElement) (xfrmBox, error) {
	var box xfrmBox
	if v := attr(start, "rot"); v != "" {
		if x, err := strconv.ParseInt(v, 10, 64); err == nil && x != 0 {
			box.rotDeg = float64(x) / 60000.0
		}
	}
	box.flipH = attr(start, "flipH") == "1" || attr(start, "flipH") == "true"
	box.flipV = attr(start, "flipV") == "1" || attr(start, "flipV") == "true"
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return box, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "off":
				box.offX, box.offY = emuAttr(t, "x"), emuAttr(t, "y")
			case "ext":
				box.extCX, box.extCY = emuAttr(t, "cx"), emuAttr(t, "cy")
			case "chOff":
				box.chOffX, box.chOffY = emuAttr(t, "x"), emuAttr(t, "y")
			case "chExt":
				box.chExtCX, box.chExtCY = emuAttr(t, "cx"), emuAttr(t, "cy")
			}
		case xml.EndElement:
			depth--
		}
	}
	return box, nil
}

// parseDrawingGroup consumes a wpg:wgp / wpg:grpSp / wpc:wpc subtree
// (starting at its StartElement) and returns the group's leaf children with
// their geometry projected into the space the group's own off/ext live in —
// for a drawing-level group that is the anchor box, origin at its top-left.
func parseDrawingGroup(dec *xml.Decoder, start xml.StartElement, doc *Document) ([]DrawingChild, error) {
	var box xfrmBox
	var children []DrawingChild
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return children, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "grpSpPr":
				inner, err := parseGroupSpPr(dec, t)
				if err != nil {
					return children, err
				}
				depth--
				box = inner
			case "wgp", "grpSp", "wpc":
				// Nested group: its children come back in this group's
				// child space and are projected together with our own.
				sub, err := parseDrawingGroup(dec, t, doc)
				if err != nil {
					return children, err
				}
				depth--
				children = append(children, sub...)
			case "wsp", "sp", "cxnSp", "pic":
				child, err := parseGroupChildShape(dec, t, doc)
				if err != nil {
					return children, err
				}
				depth--
				children = append(children, child)
			}
		case xml.EndElement:
			depth--
		}
	}
	for i := range children {
		c := &children[i]
		c.OffXEMU, c.OffYEMU, c.ExtCXEMU, c.ExtCYEMU = box.projectChild(c.OffXEMU, c.OffYEMU, c.ExtCXEMU, c.ExtCYEMU)
	}
	return children, nil
}

// parseGroupSpPr consumes a group's own <a:grpSpPr> and returns its transform.
func parseGroupSpPr(dec *xml.Decoder, start xml.StartElement) (xfrmBox, error) {
	var box xfrmBox
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return box, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "xfrm" {
				inner, err := readXfrm(dec, t)
				if err != nil {
					return box, err
				}
				depth--
				box = inner
			}
		case xml.EndElement:
			depth--
		}
	}
	return box, nil
}

// parseGroupChildShape consumes one leaf shape (wsp / sp / cxnSp / pic) of a
// group and returns its geometry in the group's child coordinate space plus
// the drawing properties the renderer needs.
func parseGroupChildShape(dec *xml.Decoder, start xml.StartElement, doc *Document) (DrawingChild, error) {
	child := DrawingChild{Kind: "shape"}
	if start.Name.Local == "pic" {
		child.Kind = "pic"
	}
	theme := themeFor(doc)
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return child, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "spPr":
				props, err := parseGroupChildSpPr(dec, t, theme, doc)
				if err != nil {
					return child, err
				}
				depth--
				child.applyShapeProps(props)
			case "blip":
				rid, effects, err := readChildBlip(dec, t, theme, doc)
				if err != nil {
					return child, err
				}
				depth--
				if rid != "" {
					child.RID = rid
				}
				child.ImageEffects = append(child.ImageEffects, effects...)
			case "srcRect":
				child.CropT, child.CropB, child.CropL, child.CropR = readChildSrcRect(t)
				_ = dec.Skip()
				depth--
			case "txbxContent":
				txt, blocks, err := extractTxbxRich(dec, t, doc)
				if err != nil {
					return child, err
				}
				depth--
				child.TxbxText, child.TxbxBlocks = txt, blocks
			case "bodyPr":
				readChildBodyPr(dec, t, &child)
				depth--
			}
		case xml.EndElement:
			depth--
		}
	}
	return child, nil
}

// groupChildProps collects what a child's own <a:spPr> declares.
type groupChildProps struct {
	box            xfrmBox
	hasBox         bool
	prst           string
	custPath       string
	fill           string
	noFill         bool
	stroke         string
	noStroke       bool
	strokeWeightPt float64
	headEnd        string
	tailEnd        string
	dashStyle      string
	capStyle       string
	compoundLn     string
	gradientKind   string
	gradientAngle  float64
	gradientStops  []GradientStop
	shadow         *ShadowEffect
	innerShadow    *ShadowEffect
	glow           *GlowEffect
	pattern        *PatternFill
	rid            string
	imageEffects   []ImageEffect
	cropT, cropB   float64
	cropL, cropR   float64
}

// applyShapeProps copies the parsed spPr onto the child.
func (c *DrawingChild) applyShapeProps(p groupChildProps) {
	if p.hasBox {
		c.OffXEMU, c.OffYEMU = p.box.offX, p.box.offY
		c.ExtCXEMU, c.ExtCYEMU = p.box.extCX, p.box.extCY
		c.RotationDeg = p.box.rotDeg
		c.FlipH, c.FlipV = p.box.flipH, p.box.flipV
	}
	c.Prst = p.prst
	c.CustPath = p.custPath
	c.Fill = p.fill
	c.NoFill = p.noFill
	c.Stroke = p.stroke
	c.NoStroke = p.noStroke
	c.StrokeWeightPt = p.strokeWeightPt
	c.HeadEnd, c.TailEnd = p.headEnd, p.tailEnd
	c.DashStyle, c.CapStyle, c.CompoundLn = p.dashStyle, p.capStyle, p.compoundLn
	c.GradientKind, c.GradientAngle, c.GradientStops = p.gradientKind, p.gradientAngle, p.gradientStops
	c.Shadow, c.InnerShadow, c.Glow, c.Pattern = p.shadow, p.innerShadow, p.glow, p.pattern
	if p.rid != "" {
		c.RID = p.rid
	}
	c.ImageEffects = append(c.ImageEffects, p.imageEffects...)
	if p.cropT > 0 || p.cropB > 0 || p.cropL > 0 || p.cropR > 0 {
		c.CropT, c.CropB, c.CropL, c.CropR = p.cropT, p.cropB, p.cropL, p.cropR
	}
}

// parseGroupChildSpPr consumes a child's <a:spPr> subtree. Picture fills
// declared on a shape (a:blipFill) are captured too so a shape filled with
// an image still renders.
func parseGroupChildSpPr(dec *xml.Decoder, start xml.StartElement, theme Theme, doc *Document) (groupChildProps, error) {
	var p groupChildProps
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return p, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "xfrm":
				box, err := readXfrm(dec, t)
				if err != nil {
					return p, err
				}
				depth--
				p.box, p.hasBox = box, true
			case "prstGeom":
				if v := attr(t, "prst"); v != "" {
					p.prst = v
				}
				_ = dec.Skip()
				depth--
			case "custGeom":
				path, err := flattenCustGeomPath(dec, t)
				if err != nil {
					return p, err
				}
				depth--
				p.custPath = path
			case "solidFill":
				if c := scanSolidFillColorTheme(dec, t, theme); c != "" && p.fill == "" {
					p.fill = c
				}
				depth--
			case "noFill":
				p.noFill = true
				_ = dec.Skip()
				depth--
			case "gradFill":
				stops, angle, kind, err := parseGradFillTheme(dec, t, theme)
				if err != nil {
					return p, err
				}
				depth--
				if len(stops) > 0 && p.gradientKind == "" {
					p.gradientKind, p.gradientAngle, p.gradientStops = kind, angle, stops
				}
			case "pattFill":
				spec, err := parsePattFillSpec(dec, t, theme)
				if err != nil {
					return p, err
				}
				depth--
				if spec.AvgColor != "" && p.fill == "" {
					p.fill = spec.AvgColor
				}
				if p.pattern == nil && spec.Preset != "" {
					p.pattern = &PatternFill{Preset: spec.Preset, FgHex: spec.FgHex, BgHex: spec.BgHex}
				}
			case "effectLst":
				effs, err := parseEffectListExt(dec, t, theme)
				if err != nil {
					return p, err
				}
				depth--
				if effs.Shadow != nil && p.shadow == nil {
					p.shadow = effs.Shadow
				}
				if effs.InnerShadow != nil && p.innerShadow == nil {
					p.innerShadow = effs.InnerShadow
				}
				if effs.Glow != nil && p.glow == nil {
					p.glow = effs.Glow
				}
			case "ln":
				ln, err := parseGroupChildLine(dec, t, theme)
				if err != nil {
					return p, err
				}
				depth--
				p.stroke, p.noStroke = ln.color, ln.noFill
				p.strokeWeightPt = ln.weight
				p.headEnd, p.tailEnd = ln.headEnd, ln.tailEnd
				p.dashStyle, p.capStyle, p.compoundLn = ln.dashStyle, ln.capStyle, ln.compoundLn
			case "blip":
				rid, effects, err := readChildBlip(dec, t, theme, doc)
				if err != nil {
					return p, err
				}
				depth--
				if rid != "" {
					p.rid = rid
				}
				p.imageEffects = append(p.imageEffects, effects...)
			case "srcRect":
				p.cropT, p.cropB, p.cropL, p.cropR = readChildSrcRect(t)
				_ = dec.Skip()
				depth--
			}
		case xml.EndElement:
			depth--
		}
	}
	return p, nil
}

// groupChildLine mirrors a child's <a:ln>: weight, stroke color, the
// explicit "no line" flag, arrow ends and dash / cap / compound hints.
type groupChildLine struct {
	weight     float64
	color      string
	noFill     bool
	headEnd    string
	tailEnd    string
	dashStyle  string
	capStyle   string
	compoundLn string
}

// parseGroupChildLine consumes an <a:ln> subtree.
func parseGroupChildLine(dec *xml.Decoder, start xml.StartElement, theme Theme) (groupChildLine, error) {
	var ln groupChildLine
	if v := attr(start, "w"); v != "" {
		if x, err := strconv.ParseInt(v, 10, 64); err == nil {
			ln.weight = float64(x) / emuPerPt
		}
	}
	ln.capStyle = attr(start, "cap")
	ln.compoundLn = attr(start, "cmpd")
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return ln, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "solidFill":
				if c := scanSolidFillColorTheme(dec, t, theme); c != "" && ln.color == "" {
					ln.color = c
				}
				depth--
			case "noFill":
				ln.noFill = true
				_ = dec.Skip()
				depth--
			case "headEnd":
				if v := attr(t, "type"); v != "" {
					ln.headEnd = packArrowEnd(v, attr(t, "w"), attr(t, "len"))
				}
				_ = dec.Skip()
				depth--
			case "tailEnd":
				if v := attr(t, "type"); v != "" {
					ln.tailEnd = packArrowEnd(v, attr(t, "w"), attr(t, "len"))
				}
				_ = dec.Skip()
				depth--
			case "prstDash":
				if v := attr(t, "val"); v != "" {
					ln.dashStyle = v
				}
				_ = dec.Skip()
				depth--
			}
		case xml.EndElement:
			depth--
		}
	}
	return ln, nil
}

// readChildBlip consumes an <a:blip> subtree, preferring an SVG embed when
// the package actually carries one.
func readChildBlip(dec *xml.Decoder, start xml.StartElement, theme Theme, doc *Document) (string, []ImageEffect, error) {
	rid := ""
	for _, a := range start.Attr {
		if a.Name.Local == "embed" {
			rid = a.Value
		}
	}
	effects, svgRID := parseBlipEffects(dec, start, theme)
	if svgRID != "" && doc != nil {
		if _, ok := doc.Images[doc.mediaID(svgRID)]; ok {
			rid = svgRID
		}
	}
	return rid, effects, nil
}

// readChildSrcRect reads a:srcRect crop percentages (1/1000 of percent).
func readChildSrcRect(se xml.StartElement) (top, bottom, left, right float64) {
	parse := func(name string) float64 {
		v := attr(se, name)
		if v == "" {
			return 0
		}
		x, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0
		}
		return float64(x) / 1000.0
	}
	return parse("t"), parse("b"), parse("l"), parse("r")
}

// readChildBodyPr consumes an <a:bodyPr> subtree, capturing the text-frame
// anchor / insets / vertical direction plus the autofit child element.
func readChildBodyPr(dec *xml.Decoder, start xml.StartElement, child *DrawingChild) {
	for _, a := range start.Attr {
		switch a.Name.Local {
		case "anchor":
			child.TextAnchor = a.Value
		case "lIns":
			if x, e := strconv.ParseFloat(a.Value, 64); e == nil {
				child.TextLeftInsetPt = x / emuPerPt
			}
		case "tIns":
			if x, e := strconv.ParseFloat(a.Value, 64); e == nil {
				child.TextTopInsetPt = x / emuPerPt
			}
		case "rIns":
			if x, e := strconv.ParseFloat(a.Value, 64); e == nil {
				child.TextRightInsetPt = x / emuPerPt
			}
		case "bIns":
			if x, e := strconv.ParseFloat(a.Value, 64); e == nil {
				child.TextBottomInsetPt = x / emuPerPt
			}
		case "vert":
			child.TextVertical = a.Value
		}
	}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "normAutofit", "spAutoFit":
				child.TextAutoFit = t.Name.Local
			}
		case xml.EndElement:
			depth--
		}
	}
}

// groupChildRuns turns the leaf shapes of a grouped drawing into runs the
// renderer can place individually. Child geometry is relative to the group's
// box, so the drawing's own anchor offset is added on top.
//
// The group's alignment keywords (positionH/positionV with wp:align) place
// the group box, not the individual children, and the renderer resolves
// them per atom — children therefore keep the offset path and are placed
// relative to the column / paragraph, which is what a group authored with
// posOffset (the common case) needs.
func groupChildRuns(di drawingInfo, rp RunProps, doc *Document) []Run {
	if len(di.GroupChildren) == 0 {
		return nil
	}
	doc.anchorGroupSeq++
	groupID := doc.anchorGroupSeq
	runs := make([]Run, 0, len(di.GroupChildren))
	for _, child := range di.GroupChildren {
		if !child.hasContent() {
			continue
		}
		w := float64(child.ExtCXEMU) / emuPerPt
		h := float64(child.ExtCYEMU) / emuPerPt
		if w <= 0 || h <= 0 {
			continue
		}
		childX := float64(child.OffXEMU) / emuPerPt
		childY := float64(child.OffYEMU) / emuPerPt
		offX := di.PosH.OffsetPt() + childX
		offY := di.PosV.OffsetPt() + childY
		if child.Kind == "pic" {
			runs = append(runs, Run{
				ImageID:              doc.mediaID(child.RID),
				ImageWidthPt:         w,
				ImageHeightPt:        h,
				ImageRotationDeg:     child.RotationDeg,
				ImageFlipH:           child.FlipH,
				ImageFlipV:           child.FlipV,
				CropTopPct:           child.CropT,
				CropBottomPct:        child.CropB,
				CropLeftPct:          child.CropL,
				CropRightPct:         child.CropR,
				ImageEffects:         child.ImageEffects,
				ImageAnchored:        di.IsAnchor,
				AnchorGroupID:        groupID,
				AnchorOffsetXPt:      offX,
				AnchorOffsetYPt:      offY,
				AnchorWrap:           di.WrapType,
				AnchorBehindDoc:      di.BehindDoc,
				AnchorRelativeHeight: di.RelativeHeight,
				AnchorWrapPolygon:    di.WrapPolygon,
				AnchorSimplePosUsed:  di.SimplePosUsed,
				AnchorSimplePosXPt:   di.SimplePosXPt + childX,
				AnchorSimplePosYPt:   di.SimplePosYPt + childY,
				AltText:              di.AltText,
				LinkURL:              di.HyperlinkRID,
				LinkAnchor:           di.HyperlinkAnchor,
				LinkTooltip:          di.HyperlinkTooltip,
				Props:                rp,
			})
			continue
		}
		sh := &VMLShape{
			Kind:              shapeKindForPrst(child.Prst),
			WidthPt:           w,
			HeightPt:          h,
			FillColor:         child.Fill,
			NoFill:            child.NoFill,
			StrokeColor:       child.Stroke,
			NoStroke:          child.NoStroke,
			StrokeWeightPt:    child.StrokeWeightPt,
			CustomPath:        child.CustPath,
			GradientKind:      child.GradientKind,
			GradientAngle:     child.GradientAngle,
			GradientStops:     child.GradientStops,
			Shadow:            child.Shadow,
			InnerShadow:       child.InnerShadow,
			Glow:              child.Glow,
			Pattern:           child.Pattern,
			TextBox:           child.TxbxText,
			TextBoxBlocks:     child.TxbxBlocks,
			TextGrid:          groupTextGrid(child, di.GroupChildren, doc),
			HeadEnd:           child.HeadEnd,
			TailEnd:           child.TailEnd,
			DashStyle:         child.DashStyle,
			CapStyle:          child.CapStyle,
			CompoundLn:        child.CompoundLn,
			RotationDeg:       child.RotationDeg,
			FlipH:             child.FlipH,
			FlipV:             child.FlipV,
			TextAnchor:        child.TextAnchor,
			TextLeftInsetPt:   child.TextLeftInsetPt,
			TextTopInsetPt:    child.TextTopInsetPt,
			TextRightInsetPt:  child.TextRightInsetPt,
			TextBottomInsetPt: child.TextBottomInsetPt,
			TextVertical:      child.TextVertical,
			TextAutoFit:       child.TextAutoFit,
		}
		runs = append(runs, Run{
			VMLShape:             sh,
			AltText:              di.AltText,
			ImageAnchored:        di.IsAnchor,
			AnchorGroupID:        groupID,
			AnchorOffsetXPt:      offX,
			AnchorOffsetYPt:      offY,
			AnchorWrap:           di.WrapType,
			AnchorBehindDoc:      di.BehindDoc,
			AnchorRelativeHeight: di.RelativeHeight,
			AnchorWrapPolygon:    di.WrapPolygon,
			AnchorSimplePosUsed:  di.SimplePosUsed,
			AnchorSimplePosXPt:   di.SimplePosXPt + childX,
			AnchorSimplePosYPt:   di.SimplePosYPt + childY,
			LinkURL:              di.HyperlinkRID,
			LinkAnchor:           di.HyperlinkAnchor,
			LinkTooltip:          di.HyperlinkTooltip,
			Props:                rp,
		})
	}
	if len(runs) == 0 {
		return nil
	}
	return runs
}
