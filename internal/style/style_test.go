package style

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
)

// doc wraps common styles, automatic styles and anything after them in
// a styles stream.
func doc(common, auto, rest string) string {
	return `<office:document-styles` + nsDecl + `>` +
		`<office:styles>` + common + `</office:styles>` +
		`<office:automatic-styles>` + auto + `</office:automatic-styles>` +
		rest + `</office:document-styles>`
}

// textStyle is a text style with the given text properties and parent.
func textStyle(name, parent, props string) string {
	p := ""
	if parent != "" {
		p = ` style:parent-style-name="` + parent + `"`
	}
	return `<style:style style:name="` + name + `" style:family="text"` + p + `><style:text-properties ` + props + `/></style:style>`
}

func paraStyle(name, parent, attrs, props string) string {
	p := ""
	if parent != "" {
		p = ` style:parent-style-name="` + parent + `"`
	}
	return `<style:style style:name="` + name + `" style:family="paragraph"` + p + ` ` + attrs + `><style:text-properties ` + props + `/></style:style>`
}

func fromStyles(t *testing.T, common, auto string) *Set {
	t.Helper()
	set := New()
	read(t, set, doc(common, auto, ""), Styles)
	return set
}

// TestInheritance: a style has what its parents declare, the nearest
// declaration winning, and a property no style in the chain declares is
// left as it is.
func TestInheritance(t *testing.T) {
	set := fromStyles(t,
		paraStyle("Base", "", "", `fo:font-weight="bold" fo:font-style="italic"`)+
			paraStyle("Mid", "Base", "", `fo:font-style="normal" style:text-underline-style="solid"`)+
			paraStyle("Leaf", "Mid", "", `style:text-line-through-style="solid"`)+
			paraStyle("Orphan", "Missing", "", `fo:font-weight="700"`), "")
	leaf := set.Para(Styles, "Leaf")
	if !leaf.Bold || leaf.Italic || !leaf.Underline || !leaf.Strike {
		t.Errorf("Leaf %+v: want bold (Base), not italic (Mid overrides Base), underline (Mid), strike (own)", leaf)
	}
	if base := set.Para(Styles, "Base"); !base.Bold || !base.Italic || base.Underline || base.Strike {
		t.Errorf("Base %+v: a parent takes nothing from its children", base)
	}
	// A parent that is not declared ends the chain; the style keeps its own.
	if o := set.Para(Styles, "Orphan"); !o.Bold {
		t.Errorf("Orphan %+v", o)
	}
}

// TestFamilies: a name means a style of one family; a text style does
// not answer for a paragraph style of the same name, nor a default style
// for another family.
func TestFamilies(t *testing.T) {
	set := fromStyles(t,
		`<style:default-style style:family="paragraph"><style:text-properties fo:font-style="italic"/></style:default-style>`+
			`<style:default-style style:family="text"><style:text-properties style:text-underline-style="solid"/></style:default-style>`+
			textStyle("Same", "", `fo:font-weight="bold"`)+
			paraStyle("Same", "", "", `style:text-line-through-style="solid"`), "")
	p := set.Para(Styles, "Same")
	if p.Bold || !p.Strike || !p.Italic || p.Underline {
		t.Errorf("paragraph Same %+v: want its own strike and the paragraph default's italic only", p)
	}
	_, own := set.Text(Styles, "Same", Resolved{Outline: -1})
	if !own.Bold || own.Strike || own.Italic || !own.Underline {
		t.Errorf("text Same %+v: want its own bold and the text default's underline only", own)
	}
}

// TestDefaultStyle: the default style of a family is the root of every
// chain of that family; a name with no style, or no name, resolves to it.
func TestDefaultStyle(t *testing.T) {
	set := fromStyles(t,
		`<style:default-style style:family="paragraph"><style:text-properties fo:font-weight="bold" text:display="none"/></style:default-style>`+
			paraStyle("Plain", "", "", `fo:font-weight="normal"`)+
			paraStyle("Child", "Plain", "", `fo:font-style="italic"`), "")
	for _, name := range []string{"", "Unknown"} {
		if r := set.Para(Styles, name); !r.Bold || !r.DisplayNone || r.Outline != -1 {
			t.Errorf("Para(%q) %+v: want the default style", name, r)
		}
	}
	c := set.Para(Styles, "Child")
	if c.Bold || !c.Italic || !c.DisplayNone {
		t.Errorf("Child %+v: want Plain's weight over the default's, and the default's display", c)
	}
	if New().Para(Content, "x") != (Resolved{Outline: -1}) {
		t.Error("an empty set resolves to something")
	}
}

// TestScopes: the automatic styles of content.xml and of styles.xml are
// apart; each sees the common styles, and its own shadow them.
func TestScopes(t *testing.T) {
	set := New()
	read(t, set, doc(textStyle("Common", "", `fo:font-weight="bold"`)+textStyle("Shared", "", `fo:font-style="italic"`),
		textStyle("StylesAuto", "", `style:text-underline-style="solid"`), ""), Styles)
	read(t, set, `<office:document-content`+nsDecl+`><office:automatic-styles>`+
		textStyle("ContentAuto", "Common", `style:text-line-through-style="solid"`)+
		textStyle("Shared", "", `style:text-underline-style="solid"`)+
		`</office:automatic-styles><office:body>`+
		// Past the start of the body nothing is a style.
		`<office:styles>`+textStyle("Late", "", `fo:font-weight="bold"`)+`</office:styles>`+
		`</office:body></office:document-content>`, Content)
	own := func(sc Scope, name string) Resolved {
		_, o := set.Text(sc, name, Resolved{Outline: -1})
		return o
	}
	if r := own(Content, "ContentAuto"); !r.Bold || !r.Strike {
		t.Errorf("ContentAuto %+v: want its parent's bold from the common styles", r)
	}
	if r := own(Styles, "ContentAuto"); r.Strike {
		t.Errorf("content.xml's automatic style seen from styles.xml: %+v", r)
	}
	if r := own(Content, "StylesAuto"); r.Underline {
		t.Errorf("styles.xml's automatic style seen from content.xml: %+v", r)
	}
	if r := own(Content, "Shared"); r.Italic || !r.Underline {
		t.Errorf("Shared in content %+v: the automatic style shadows the common one", r)
	}
	if r := own(Styles, "Shared"); !r.Italic || r.Underline {
		t.Errorf("Shared in styles %+v", r)
	}
	if r := own(Content, "Late"); r.Bold {
		t.Errorf("a style after the body was read: %+v", r)
	}
}

// TestCycle: parents that name each other end the chain where a name
// comes back; both styles' properties apply and the lookup returns.
func TestCycle(t *testing.T) {
	set := fromStyles(t,
		paraStyle("A", "B", "", `fo:font-weight="bold"`)+
			paraStyle("B", "A", "", `fo:font-style="italic"`)+
			paraStyle("Self", "Self", "", `style:text-underline-style="solid"`), "")
	if r := set.Para(Styles, "A"); !r.Bold || !r.Italic {
		t.Errorf("A %+v", r)
	}
	if r := set.Para(Styles, "Self"); !r.Underline {
		t.Errorf("Self %+v", r)
	}
}

// TestDisplayDeclared: DisplayNone is the one switch text:display="none",
// taken from the nearest style in the chain that sets text:display. A
// colour says nothing about display, whatever it is.
func TestDisplayDeclared(t *testing.T) {
	set := fromStyles(t,
		textStyle("Hide", "", `text:display="none"`)+
			textStyle("HideChild", "Hide", `fo:font-weight="bold"`)+
			textStyle("Grandchild", "HideChild", `fo:font-style="italic"`)+
			textStyle("ShowAgain", "Hide", `text:display="true"`)+
			textStyle("White", "", `fo:color="#ffffff"`)+
			paraStyle("HidePara", "", "", `text:display="none"`)+
			paraStyle("UnderHidden", "HidePara", "", ``), "")
	for _, c := range []struct {
		name string
		want bool
	}{
		{"Hide", true}, {"HideChild", true}, {"Grandchild", true}, {"ShowAgain", false},
		{"White", false}, {"Unknown", false},
	} {
		_, own := set.Text(Styles, c.name, Resolved{Outline: -1})
		if own.DisplayNone != c.want || own.NoInk {
			t.Errorf("%s: DisplayNone %v NoInk %v, want DisplayNone %v and no NoInk", c.name, own.DisplayNone, own.NoInk, c.want)
		}
	}
	if !set.Para(Styles, "UnderHidden").DisplayNone {
		t.Error("a paragraph style does not inherit text:display from its parent")
	}
	// A span's own switch is laid over the paragraph's: a span shown in a
	// hidden paragraph is shown; a span that says nothing keeps the
	// paragraph's.
	hiddenPara := set.Para(Styles, "HidePara")
	if eff, _ := set.Text(Styles, "ShowAgain", hiddenPara); eff.DisplayNone {
		t.Error("text:display=\"true\" in a span does not override the paragraph's none")
	}
	if eff, own := set.Text(Styles, "White", hiddenPara); !eff.DisplayNone || own.DisplayNone {
		t.Errorf("span in a hidden paragraph: eff %v own %v", eff.DisplayNone, own.DisplayNone)
	}
	if eff, _ := set.Text(Styles, "", hiddenPara); !eff.DisplayNone {
		t.Error("text with no span style lost the paragraph's display")
	}
}

// TestNoInk: NoInk is loext:opacity of 0 on a definite fo:color, and
// nothing else; LibreOffice's 0% beside the automatic colour describes no
// colour.
func TestNoInk(t *testing.T) {
	set := fromStyles(t,
		textStyle("Clear", "", `fo:color="#000000" loext:opacity="0%"`)+
			textStyle("Half", "", `fo:color="#000000" loext:opacity="50%"`)+
			textStyle("Faint", "", `fo:color="#000000" loext:opacity="1%"`)+
			textStyle("AutoClear", "", `style:use-window-font-color="true" loext:opacity="0%"`)+
			textStyle("NoColour", "", `loext:opacity="0%"`)+
			textStyle("ClearChild", "Clear", `fo:font-weight="bold"`)+
			// A definite colour given without opacity is opaque: the child's
			// colour replaces the parent's colour with its alpha.
			textStyle("Recoloured", "Clear", `fo:color="#ff0000"`)+
			textStyle("WhiteOpaque", "", `fo:color="#ffffff" loext:opacity="100%"`), "")
	for _, c := range []struct {
		name string
		want bool
	}{
		{"Clear", true}, {"ClearChild", true}, {"Half", false}, {"Faint", false}, {"AutoClear", false},
		{"NoColour", false}, {"Recoloured", false}, {"WhiteOpaque", false},
	} {
		_, own := set.Text(Styles, c.name, Resolved{Outline: -1})
		if own.NoInk != c.want || own.DisplayNone {
			t.Errorf("%s: NoInk %v DisplayNone %v, want NoInk %v", c.name, own.NoInk, own.DisplayNone, c.want)
		}
	}
}

// TestBoxes: a table style's table:display="false" hides its sheet, a
// drawing-page style's presentation:visibility="hidden" its slide, each
// inherited like any property and overridden by a nearer one.
// presentation:background-objects-visible="false" says the slide does
// not show its master's objects.
func TestBoxes(t *testing.T) {
	set := fromStyles(t, ``,
		`<style:style style:name="ta-hidden" style:family="table"><style:table-properties table:display="false"/></style:style>`+
			`<style:style style:name="ta-shown" style:family="table"><style:table-properties table:display="true"/></style:style>`+
			`<style:style style:name="ta-child" style:family="table" style:parent-style-name="ta-hidden"/>`+
			`<style:style style:name="ta-back" style:family="table" style:parent-style-name="ta-hidden"><style:table-properties table:display="true"/></style:style>`+
			`<style:style style:name="dp-hidden" style:family="drawing-page"><style:drawing-page-properties presentation:visibility="hidden"/></style:style>`+
			`<style:style style:name="dp-visible" style:family="drawing-page" style:parent-style-name="dp-hidden"><style:drawing-page-properties presentation:visibility="visible"/></style:style>`+
			`<style:style style:name="dp-noobj" style:family="drawing-page"><style:drawing-page-properties presentation:background-objects-visible="false"/></style:style>`+
			`<style:style style:name="dp-noobj-child" style:family="drawing-page" style:parent-style-name="dp-noobj"/>`+
			`<style:style style:name="dp-obj" style:family="drawing-page" style:parent-style-name="dp-noobj"><style:drawing-page-properties presentation:background-objects-visible="true"/></style:style>`+
			// The switches are read only where they belong.
			`<style:style style:name="dp-tabledisplay" style:family="drawing-page"><style:drawing-page-properties table:display="false"/></style:style>`+
			`<style:style style:name="ta-visibility" style:family="table"><style:table-properties presentation:visibility="hidden"/></style:style>`)
	for _, c := range []struct {
		family, name string
		hidden       bool
	}{
		{"table", "ta-hidden", true}, {"table", "ta-shown", false}, {"table", "ta-child", true}, {"table", "ta-back", false},
		{"table", "dp-hidden", false}, // another family
		{"drawing-page", "dp-hidden", true}, {"drawing-page", "dp-visible", false},
		{"drawing-page", "dp-tabledisplay", false}, {"table", "ta-visibility", false},
	} {
		if got := set.Box(Styles, c.family, c.name).BoxHidden; got != c.hidden {
			t.Errorf("%s %s: BoxHidden %v, want %v", c.family, c.name, got, c.hidden)
		}
	}
	for name, want := range map[string]bool{"dp-noobj": true, "dp-noobj-child": true, "dp-obj": false, "dp-hidden": false} {
		if got := set.Box(Styles, "drawing-page", name).NoMasterObjects; got != want {
			t.Errorf("%s: NoMasterObjects %v, want %v", name, got, want)
		}
	}
}

// TestParagraphProperties: outline level, list style, master page and the
// Horizontal Line style, each inherited.
func TestParagraphProperties(t *testing.T) {
	set := fromStyles(t,
		paraStyle("Heading", "", `style:default-outline-level="2" style:list-style-name="L1" style:master-page-name="First"`, ``)+
			paraStyle("Sub", "Heading", ``, ``)+
			paraStyle("NotHeading", "Heading", `style:default-outline-level="" style:list-style-name=""`, ``)+
			paraStyle("Deep", "", `style:default-outline-level="15"`, ``)+
			paraStyle("Junk", "", `style:default-outline-level="x"`, ``)+
			paraStyle("Horizontal_20_Line", "", ``, ``)+
			paraStyle("Rule", "Horizontal_20_Line", ``, ``)+
			`<style:style style:name="Horizontal_20_Line" style:family="text"/>`, "")
	for _, c := range []struct {
		name    string
		outline int
		list    string
		master  string
	}{
		{"Heading", 2, "L1", "First"},
		{"Sub", 2, "L1", "First"},
		{"NotHeading", 0, "", "First"}, // empty values set the property to none
		{"Deep", 10, "", ""},
		{"Junk", 0, "", ""},
		{"Unknown", -1, "", ""},
	} {
		r := set.Para(Styles, c.name)
		if r.Outline != c.outline || r.ListStyle != c.list || r.Master != c.master {
			t.Errorf("%s: outline %d list %q master %q, want %d %q %q", c.name, r.Outline, r.ListStyle, r.Master, c.outline, c.list, c.master)
		}
	}
	for name, want := range map[string]bool{"Horizontal_20_Line": true, "Rule": true, "Heading": false} {
		if got := set.Para(Styles, name).HorizontalLine; got != want {
			t.Errorf("%s: HorizontalLine %v, want %v", name, got, want)
		}
	}
	if _, own := set.Text(Styles, "Horizontal_20_Line", Resolved{Outline: -1}); own.HorizontalLine {
		t.Error("a text style of that name is taken for the paragraph style")
	}
}

// TestEmphasis: the values of weight, slant, lines and position that set
// emphasis on and off.
func TestEmphasis(t *testing.T) {
	cases := []struct {
		props string
		want  Resolved
	}{
		{`fo:font-weight="bold"`, Resolved{Bold: true}},
		{`fo:font-weight="600"`, Resolved{Bold: true}},
		{`fo:font-weight="900"`, Resolved{Bold: true}},
		{`fo:font-weight="500"`, Resolved{}},
		{`fo:font-weight="normal"`, Resolved{}},
		{`fo:font-style="oblique"`, Resolved{Italic: true}},
		{`fo:font-style="normal"`, Resolved{}},
		{`style:text-underline-style="wave"`, Resolved{Underline: true}},
		{`style:text-underline-style="none"`, Resolved{}},
		{`style:text-line-through-style="none"`, Resolved{}},
		{`style:text-position="super 58%"`, Resolved{Super: true}},
		{`style:text-position="sub 58%"`, Resolved{Sub: true}},
		{`style:text-position="33% 58%"`, Resolved{Super: true}},
		{`style:text-position="-33% 58%"`, Resolved{Sub: true}},
		{`style:text-position="0% 100%"`, Resolved{}},
	}
	var common strings.Builder
	for i, c := range cases {
		common.WriteString(textStyle("S"+string(rune('a'+i)), "", c.props))
	}
	set := fromStyles(t, common.String(), "")
	for i, c := range cases {
		c.want.Outline = -1
		if _, own := set.Text(Styles, "S"+string(rune('a'+i)), Resolved{Outline: -1}); own != c.want {
			t.Errorf("%s: %+v, want %+v", c.props, own, c.want)
		}
	}
	// Off in a child turns off what a parent turned on; position "0%" in
	// a child is explicitly neither.
	set = fromStyles(t, textStyle("On", "", `fo:font-weight="bold" style:text-position="super"`)+
		textStyle("Off", "On", `fo:font-weight="normal" style:text-position="0%"`), "")
	if _, own := set.Text(Styles, "Off", Resolved{Outline: -1}); own.Bold || own.Super || own.Sub {
		t.Errorf("Off %+v", own)
	}
}

// TestListStyles: the levels of a list style as written, and Level for
// depths outside them.
func TestListStyles(t *testing.T) {
	set := fromStyles(t,
		`<text:list-style style:name="L">`+
			`<text:list-level-style-number text:level="1" style:num-format="1" style:num-prefix="(" style:num-suffix=")" text:start-value="0"/>`+
			`<text:list-level-style-number text:level="2" style:num-format="a" style:num-letter-sync="true" text:display-levels="20" text:start-value="-3"/>`+
			`<text:list-level-style-bullet text:level="3" text:bullet-char="-"/>`+
			`<text:list-level-style-image text:level="4"/>`+
			`<text:list-level-style-number text:level="10" style:num-format="I"/>`+
			`<text:list-level-style-number text:level="11" style:num-format="A"/>`+
			`<text:list-level-style-number text:level="0" style:num-format="A"/>`+
			`</text:list-style>`+
			`<text:outline-style style:name="Outline"><text:outline-level-style text:level="1" style:num-format="1" text:display-levels="3"/></text:outline-style>`,
		`<text:list-style style:name="L"><text:list-level-style-bullet text:level="1" text:bullet-char="*"/></text:list-style>`)
	l := set.List(Content, "L")
	if l == nil {
		t.Fatal("no list style L")
	}
	want := [10]ListLevel{
		{Kind: 'n', Format: "1", Prefix: "(", Suffix: ")", Start: 0, DisplayLevels: 1},
		{Kind: 'n', Format: "a", LetterSync: true, Start: 1, DisplayLevels: 10},
		{Kind: 'b', Bullet: "-", Start: 1, DisplayLevels: 1},
		{Kind: 'i', Start: 1, DisplayLevels: 1},
		9: {Kind: 'n', Format: "I", Start: 1, DisplayLevels: 1},
	}
	if l.Levels != want {
		t.Errorf("levels\n%+v\nwant\n%+v", l.Levels, want)
	}
	if l.Level(0) != want[0] || l.Level(-5) != want[0] || l.Level(10) != want[9] || l.Level(99) != want[9] {
		t.Error("Level does not clamp its depth to 1..10")
	}
	var none *ListStyle
	if none.Level(1) != (ListLevel{}) {
		t.Error("a nil list style has a level")
	}
	// The automatic list style of styles.xml shadows the common one there.
	if l := set.List(Styles, "L"); l == nil || l.Levels[0].Bullet != "*" {
		t.Errorf("automatic L in styles.xml: %+v", l)
	}
	if set.List(Content, "Unknown") != nil {
		t.Error("an unknown list style was found")
	}
	if o := set.Outline(); o == nil || o.Levels[0].Format != "1" || o.Levels[0].DisplayLevels != 3 {
		t.Errorf("outline %+v", o)
	}
}

// TestLayersAndScripts: draw:display="none" on a layer, and the modules
// of macros and the event handlers that scripts and event listeners
// hold.
func TestLayersAndScripts(t *testing.T) {
	set := New()
	read(t, set, doc(`<draw:layer-set><draw:layer draw:name="Off" draw:display="none"/><draw:layer draw:name="Screen" draw:display="screen"/>`+
		`<draw:layer draw:name="Print" draw:display="printer"/><draw:layer draw:name="Plain"/></draw:layer-set>`, "",
		`<office:scripts/><office:event-listeners><script:event-listener xmlns:script="urn:oasis:names:tc:opendocument:xmlns:script:1.0"/></office:event-listeners>`+
			`<office:scripts><office:script/></office:scripts>`+
			`<office:scripts><office:script><ooo:libraries xmlns:ooo="http://openoffice.org/2004/office"><ooo:library-embedded ooo:name="Standard">`+
			`<ooo:module ooo:name="A"/><ooo:module ooo:name="B"/></ooo:library-embedded></ooo:libraries></office:script></office:scripts>`), Styles)
	for name, want := range map[string]bool{"Off": true, "Screen": false, "Print": false, "Plain": false, "Unknown": false, "": false} {
		if got := set.LayerHidden(name); got != want {
			t.Errorf("layer %q hidden %v, want %v", name, got, want)
		}
	}
	// An empty office:scripts, or one whose script holds no module,
	// holds nothing to run.
	if len(set.Active.Modules) != 2 || len(set.Active.Events) != 1 {
		t.Errorf("Modules %+v, Events %+v, want 2 and 1", set.Active.Modules, set.Active.Events)
	}
}

// TestDamaged: a stream that ends inside a style says so.
func TestDamaged(t *testing.T) {
	set := New()
	full := doc(textStyle("A", "", `fo:font-weight="bold"`), "", "")
	var s xmlscan.Scanner
	s.ResetBytes([]byte(full[:strings.Index(full, "fo:font-weight")]), ns.Options)
	defer s.Release()
	if err := set.Read(&s, Styles); err == nil || !set.Damaged {
		t.Errorf("err %v, Damaged %v", err, set.Damaged)
	}
}

// TestTruncated: past MaxStyles, styles are left out and Truncated says so.
func TestTruncated(t *testing.T) {
	var b strings.Builder
	for i := range MaxStyles {
		b.WriteString(`<style:style style:name="s`)
		b.WriteString(strconv.Itoa(i))
		b.WriteString(`" style:family="text"/>`)
	}
	b.WriteString(textStyle("Last", "", `fo:font-weight="bold"`))
	set := fromStyles(t, b.String(), "")
	if !set.Truncated {
		t.Fatal("not Truncated")
	}
	if _, own := set.Text(Styles, "Last", Resolved{Outline: -1}); own.Bold {
		t.Error("the style past the bound was kept")
	}
	if _, own := set.Text(Styles, "s0", Resolved{Outline: -1}); own != (Resolved{Outline: -1}) {
		t.Errorf("s0 %+v", own)
	}
}

func TestParseColor(t *testing.T) {
	for v, want := range map[string]Color{
		"#ff00AA":     {Set: true},
		" #000000 ":   {Set: true},
		"transparent": {Set: true, None: true},
		"#fff":        {},
		"#gggggg":     {},
		"red":         {},
		"":            {},
	} {
		if got := ParseColor(v); got != want {
			t.Errorf("ParseColor(%q) %+v, want %+v", v, got, want)
		}
	}
	if !(Color{Set: true}).Known() || (Color{Set: true, None: true}).Known() || (Color{Set: true, Auto: true}).Known() || (Color{}).Known() {
		t.Error("Known")
	}
}

func TestLength(t *testing.T) {
	for v, want := range map[string]float64{
		"12pt": 12, "1in": 72, "2.54cm": 72, "25.4mm": 72, "16px": 12, "1pc": 12, " 0.5in ": 36, "0cm": 0,
	} {
		if got, ok := Length(v); !ok || math.Abs(got-want) > 1e-9 {
			t.Errorf("Length(%q) %v %v, want %v", v, got, ok, want)
		}
	}
	for _, v := range []string{"", "12", "-1cm", "NaNpt", "cm", "1em", "1 2pt"} {
		if got, ok := Length(v); ok {
			t.Errorf("Length(%q) %v, want not a length", v, got)
		}
	}
}

func TestPercent(t *testing.T) {
	for v, want := range map[string]float64{"0%": 0, " 50 %": 50, "-33%": -33, "100%": 100} {
		if got, ok := percent(v); !ok || got != want {
			t.Errorf("percent(%q) %v %v", v, got, ok)
		}
	}
	for _, v := range []string{"", "50", "%", "NaN%", "x%"} {
		if _, ok := percent(v); ok {
			t.Errorf("percent(%q) read", v)
		}
	}
}
