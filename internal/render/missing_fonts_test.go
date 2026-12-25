package render

import (
	"testing"

	"github.com/hanxi/docx2pdf-go/internal/docx"
	"github.com/signintech/gopdf"
)

func TestResolveNamedReportsUnresolvedFamilies(t *testing.T) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	var reported []string
	var asked []string
	r := &renderer{
		pdf: pdf,
		doc: &docx.Document{Theme: docx.Theme{Fonts: map[string]string{"majorEastAsia": "等线"}}},
		opts: Options{
			DefaultFontSize: 11,
			ResolveFont: func(family string, bold, italic bool) []byte {
				asked = append(asked, family)
				return nil
			},
			MissingFonts: func(families []string) { reported = families },
		},
		fonts: map[string]bool{},
	}

	// Same family in two casings and two styles must be reported once, with
	// the spelling the document used.
	r.resolveNamed(docx.RunProps{FontFamily: "SimSun"})
	r.resolveNamed(docx.RunProps{FontFamily: "simsun"})
	r.resolveNamed(docx.RunProps{FontFamily: "SimSun", Bold: true})
	// Theme-resolved names are reported too — that is where 等线 usually hides.
	r.resolveNamed(docx.RunProps{ThemeFontRole: "majorEastAsia"})
	// An unnamed run has nothing to report.
	r.resolveNamed(docx.RunProps{})
	r.reportMissingFonts()

	want := []string{"SimSun", "等线"}
	if len(reported) != len(want) {
		t.Fatalf("reported %v, want %v", reported, want)
	}
	for i := range want {
		if reported[i] != want[i] {
			t.Fatalf("reported %v, want %v", reported, want)
		}
	}
	for _, family := range asked {
		if family == "SimSun" {
			t.Errorf("resolver asked for %q; lookup must be lower-cased", family)
		}
	}
}

func TestReportMissingFontsSkipsWithoutResolverOrCallback(t *testing.T) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})

	// No callback: nothing to report, and nothing must panic.
	silent := &renderer{pdf: pdf, doc: &docx.Document{}, opts: Options{DefaultFontSize: 11}}
	silent.resolveNamed(docx.RunProps{FontFamily: "SimSun"})
	silent.reportMissingFonts()

	// No resolver: the renderer cannot know what the environment could have
	// provided, so it must not claim anything is missing.
	called := false
	blind := &renderer{
		pdf:  pdf,
		doc:  &docx.Document{},
		opts: Options{DefaultFontSize: 11, MissingFonts: func([]string) { called = true }},
	}
	if family := blind.resolveNamed(docx.RunProps{FontFamily: "SimSun"}); family != "" {
		t.Errorf("family = %q, want empty without a resolver", family)
	}
	blind.reportMissingFonts()
	if called {
		t.Error("MissingFonts called without a resolver")
	}
}

func TestReportMissingFontsCopiesSlice(t *testing.T) {
	var reported []string
	r := &renderer{
		opts: Options{MissingFonts: func(families []string) { reported = families }},
	}
	r.noteMissingFont("SimSun")
	r.noteMissingFont("SimSun")
	r.noteMissingFont("")
	r.reportMissingFonts()
	reported[0] = "mutated"
	if len(r.missingFonts) != 1 || r.missingFonts[0] != "SimSun" {
		t.Errorf("renderer state = %v, want [SimSun]", r.missingFonts)
	}
}
