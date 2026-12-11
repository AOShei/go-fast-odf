package gofastodf

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestSlideGeometryAndOrder: a slide has its size in points from its
// master's page layout, and every block from a shape the shape's box
// (svg:x, svg:y, svg:width, svg:height; draw:transform; a line's ends);
// the title is read first, then core's order: shapes that start beside
// each other are read from the left, though the one on the right starts
// a little higher; the shapes of a group are put in order too; what lies
// off the slide comes after what is on it, and a shape with no place
// last (go-fast-ooxml's order).
func TestSlideGeometryAndOrder(t *testing.T) {
	styles := stylesXML("", `<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="10in" fo:page-height="5in"/></style:page-layout>`,
		`<style:master-page style:name="M" style:page-layout-name="PM1"/>`)
	box := func(attrs, text string) string {
		return `<draw:frame ` + attrs + `><draw:text-box><text:p>` + text + `</text:p></draw:text-box></draw:frame>`
	}
	body := `<office:presentation><draw:page draw:master-page-name="M">` +
		box(`svg:x="5in" svg:y="1.9in" svg:width="4in" svg:height="2in"`, "Right, a little higher") +
		box(`svg:x="1in" svg:y="2in" svg:width="3in" svg:height="2in"`, "Left") +
		box(`svg:x="11in" svg:y="0in" svg:width="1in" svg:height="1in"`, "Off the slide") +
		`<draw:custom-shape><text:p>Nowhere</text:p></draw:custom-shape>` +
		`<draw:g>` + box(`svg:x="2in" svg:y="4.5in" svg:width="1in" svg:height="0.25in"`, "Group right") +
		box(`svg:x="1in" svg:y="4.5in" svg:width="1in" svg:height="0.25in"`, "Group left") + `</draw:g>` +
		box(`svg:width="2in" svg:height="1in" draw:transform="rotate (1.5707963267949) translate (1in 0.5in)"`, "Turned") +
		box(`presentation:class="title" svg:x="1in" svg:y="0.25in" svg:width="8in" svg:height="1in"`, "Title") +
		box(`presentation:class="subtitle" svg:x="1in" svg:y="1.3in" svg:width="8in" svg:height="0.5in"`, "Subtitle") +
		`<draw:line svg:x1="1in" svg:y1="4.9in" svg:x2="0.5in" svg:y2="4.8in"><text:p>Line</text:p></draw:line>` +
		`</draw:page></office:presentation>`
	doc := extract(t, bodyDoc(t, slideMIME, "", body, member{name: "styles.xml", data: styles}), nil)
	p := doc.Parts[0]
	if p.Width != 720 || p.Height != 360 {
		t.Errorf("size %v x %v", p.Width, p.Height)
	}
	check(t, p.Blocks, "heading1 Title\nparagraph Turned\nheading2 Subtitle\nparagraph Left\nparagraph Right, a little higher\nparagraph Group left\nparagraph Group right\nparagraph Line\nparagraph Off the slide\nparagraph Nowhere")
	want := map[string]gofastcore.Rect{
		"Title":   {X0: 72, Y0: 18, X1: 648, Y1: 90},
		"Left":    {X0: 72, Y0: 144, X1: 288, Y1: 288},
		"Turned":  {X0: 72, Y0: -108, X1: 144, Y1: 36}, // two inches wide, one high, turned a quarter anticlockwise about its corner
		"Line":    {X0: 36, Y0: 345.6, X1: 72, Y1: 352.8},
		"Nowhere": {},
	}
	for _, b := range p.Blocks {
		if w, ok := want[b.Text]; ok && b.Loc.BBox != w {
			t.Errorf("%s: box %+v, want %+v", b.Text, b.Loc.BBox, w)
		}
	}
}

// TestSlideFooters: the footer, date and page-number placeholders of a
// slide's master show what the slide declares (presentation:footer-decl
// and date-time-decl by the names the slide uses, its number, the number
// of slides), read with the slide's own shapes, hidden where the slide's
// drawing-page style switches them off; a date of the current date has
// no text. After the notes, the notes master's header and footer show
// what the notes page declares, hidden where its style switches them off.
// The notes are a speaker note for each paragraph, without a list item's
// label, a table as a table, a page number the slide's; pictures and
// objects in them are counted, not given; a slide with a notes page has
// the notes master's header, footer and own text after its notes, one
// with none (no presentation:notes) has nothing of the notes master.
func TestSlideFooters(t *testing.T) {
	frame := func(attrs, text string) string {
		return `<draw:frame ` + attrs + `><draw:text-box><text:p>` + text + `</text:p></draw:text-box></draw:frame>`
	}
	master := `<style:master-page style:name="M" style:page-layout-name="PM1">` +
		frame(`presentation:class="date-time" svg:x="0cm" svg:y="18cm" svg:width="5cm" svg:height="1cm"`, `<presentation:date-time/>`) +
		frame(`presentation:class="footer" svg:x="8cm" svg:y="18cm" svg:width="8cm" svg:height="1cm"`, `<presentation:footer/>`) +
		frame(`presentation:class="page-number" svg:x="20cm" svg:y="18cm" svg:width="5cm" svg:height="1cm"`, `<text:page-number>&lt;number&gt;</text:page-number> of <text:page-count>1</text:page-count>`) +
		`<presentation:notes>` +
		frame(`presentation:class="header" svg:x="0cm" svg:y="0cm" svg:width="8cm" svg:height="1cm"`, `<presentation:header/>`) +
		frame(`presentation:class="date-time" svg:x="10cm" svg:y="0cm" svg:width="8cm" svg:height="1cm"`, `<presentation:date-time/>`) +
		frame(`presentation:class="footer" svg:x="0cm" svg:y="27cm" svg:width="8cm" svg:height="1cm"`, `<presentation:footer/>`) +
		frame(`presentation:class="page-number" svg:x="10cm" svg:y="27cm" svg:width="8cm" svg:height="1cm"`, `<text:page-number>&lt;number&gt;</text:page-number>`) +
		frame(`svg:x="0cm" svg:y="28cm" svg:width="8cm" svg:height="1cm"`, `Notes page <text:page-number>1</text:page-number>`) +
		`</presentation:notes></style:master-page>`
	styles := stylesXML("", `<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="28cm" fo:page-height="20cm"/></style:page-layout>`, master)
	auto := `<style:style style:name="dp1" style:family="drawing-page"><style:drawing-page-properties presentation:display-footer="true" presentation:display-page-number="false" presentation:display-date-time="true"/></style:style>` +
		`<style:style style:name="dp2" style:family="drawing-page"><style:drawing-page-properties presentation:display-header="true" presentation:display-footer="false"/></style:style>`
	notes := `<presentation:notes draw:style-name="dp2" presentation:use-header-name="hdr1" presentation:use-footer-name="ftr1"><draw:page-thumbnail svg:x="1cm" svg:y="2cm" svg:width="10cm" svg:height="6cm"/>` +
		`<draw:frame presentation:class="notes" svg:x="1cm" svg:y="10cm" svg:width="18cm" svg:height="10cm"><draw:text-box><text:p>First, slide <text:page-number>1</text:page-number>.</text:p>` +
		`<text:list><text:list-item><text:p>A point</text:p></text:list-item></text:list></draw:text-box></draw:frame>` +
		`<draw:frame svg:x="1cm" svg:y="21cm" svg:width="18cm" svg:height="3cm"><table:table table:name="NT"><table:table-row>` + cell("a") + cell("b") + `</table:table-row></table:table></draw:frame>` +
		`<draw:frame svg:x="1cm" svg:y="25cm" svg:width="2cm" svg:height="2cm"><draw:image xlink:href="Pictures/p.png"/></draw:frame>` +
		`<draw:frame svg:x="5cm" svg:y="25cm" svg:width="2cm" svg:height="2cm"><draw:object><office:document><office:body><office:chart><chart:chart chart:class="chart:bar"/></office:chart></office:body></office:document></draw:object><draw:image xlink:href="./ObjectReplacements/Object 1"/></draw:frame>` +
		`</presentation:notes>`
	body := `<office:presentation>` +
		`<presentation:header-decl presentation:name="hdr1">Notes head</presentation:header-decl>` +
		`<presentation:footer-decl presentation:name="ftr1">Company Confidential</presentation:footer-decl>` +
		`<presentation:date-time-decl presentation:name="dtd1" presentation:source="fixed">12.05.2025</presentation:date-time-decl>` +
		`<presentation:date-time-decl presentation:name="dtd2" presentation:source="current-date"/>` +
		`<draw:page draw:master-page-name="M" draw:style-name="dp1" presentation:use-footer-name="ftr1" presentation:use-date-time-name="dtd1">` +
		frame(`svg:x="1cm" svg:y="5cm" svg:width="20cm" svg:height="5cm"`, "Body") + notes + `</draw:page>` +
		`<draw:page draw:master-page-name="M" presentation:use-date-time-name="dtd2">` + frame(`svg:x="1cm" svg:y="5cm" svg:width="20cm" svg:height="5cm"`, "Second") + `</draw:page>` +
		`</office:presentation>`
	doc := extract(t, bodyDoc(t, slideMIME, auto, body, member{name: "styles.xml", data: styles}), &gofastcore.Options{Spans: true})
	check(t, doc.Parts[0].Blocks, "paragraph Body\nfooter 12.05.2025\nfooter Company Confidential\nfooter{hidden} 1 of 2\n"+
		"note First, slide 1.\nnote A point\ntable |a|b\nheader Notes head\nfooter{hidden} Company Confidential\nfooter Notes page 1")
	for _, b := range doc.Parts[0].Blocks[4:] {
		if b.Loc.BBox != (gofastcore.Rect{}) {
			t.Errorf("a block of the notes page has a box: %+v", b)
		}
		if b.Kind == gofastcore.KindNote && b.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteSpeaker {
			t.Errorf("note %+v", b)
		}
	}
	// The second slide names no footer, a date of the current date, and
	// switches nothing off; the file writes no notes page for it, so it
	// has none, and nothing of the notes master, as go-fast-ooxml gives a
	// slide with no notes slide.
	check(t, doc.Parts[1].Blocks, "paragraph Second\nfooter 2 of 2")
	// A picture and a chart in the notes are counted, not given, with
	// go-fast-ooxml's kinds; the chart's replacement picture is not counted
	// again.
	if w := warningOf(doc, gofastcore.WarnInputUnreadContent); w == nil || w.Message != "1 chart in speaker notes, 1 picture in speaker notes" {
		t.Errorf("unread %+v", w)
	}
}

// The handout master (style:handout-master) puts its header and footer,
// filled from the declarations it names and hidden where its
// drawing-page style switches them off, and its own text, with what its
// actions would run, after the first slide's blocks, once, as
// go-fast-ooxml and go-fast-msbin give a handout master's (A15); its
// pictures are not counted. The actions of a notes master's frame follow
// its text on each notes page; neither is in the stored part.
func TestHandoutMaster(t *testing.T) {
	frame := func(attrs, text string) string {
		return `<draw:frame ` + attrs + `><draw:text-box><text:p>` + text + `</text:p></draw:text-box></draw:frame>`
	}
	const ev = `<office:event-listeners><presentation:event-listener` + atScript + ` script:event-name="dom:click" presentation:action="next-page"/></office:event-listeners>`
	handout := `<style:handout-master presentation:use-header-name="hdr1" presentation:use-footer-name="ftr1" draw:style-name="dpH" style:page-layout-name="PM2">` +
		`<draw:page-thumbnail svg:x="1cm" svg:y="2cm" svg:width="10cm" svg:height="6cm"/>` +
		frame(`presentation:class="header" svg:x="0cm" svg:y="0cm" svg:width="8cm" svg:height="1cm"`, `<presentation:header/>`) +
		frame(`presentation:class="footer" svg:x="0cm" svg:y="27cm" svg:width="8cm" svg:height="1cm"`, `<presentation:footer/>`) +
		frame(`presentation:class="page-number" svg:x="10cm" svg:y="27cm" svg:width="8cm" svg:height="1cm"`, `<text:page-number>&lt;number&gt;</text:page-number>`) +
		`<draw:custom-shape svg:x="0cm" svg:y="28cm" svg:width="8cm" svg:height="1cm"><text:p>Handout <text:page-number>1</text:page-number></text:p>` + ev + `</draw:custom-shape>` +
		`<draw:frame svg:x="1cm" svg:y="25cm" svg:width="2cm" svg:height="2cm"><draw:image xlink:href="Pictures/p.png"/></draw:frame>` +
		`</style:handout-master>`
	master := `<style:master-page style:name="M" style:page-layout-name="PM1"><presentation:notes>` +
		`<draw:frame svg:x="0cm" svg:y="28cm" svg:width="8cm" svg:height="1cm"><draw:text-box><text:p>Notes master</text:p></draw:text-box>` + ev + `</draw:frame>` +
		`</presentation:notes></style:master-page>`
	common := `<style:style style:name="dpH" style:family="drawing-page"><style:drawing-page-properties presentation:display-footer="false"/></style:style>`
	styles := stylesXML(common, `<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="28cm" fo:page-height="20cm"/></style:page-layout>`+
		`<style:page-layout style:name="PM2"><style:page-layout-properties fo:page-width="21cm" fo:page-height="29.7cm"/></style:page-layout>`, handout+master)
	page := func(text string) string {
		return `<draw:page draw:master-page-name="M">` + frame(`svg:x="1cm" svg:y="5cm" svg:width="20cm" svg:height="5cm"`, text) +
			`<presentation:notes>` + frame(`presentation:class="notes"`, "notes "+text) + `</presentation:notes></draw:page>`
	}
	body := `<office:presentation>` +
		`<presentation:header-decl presentation:name="hdr1">Course pack</presentation:header-decl>` +
		`<presentation:footer-decl presentation:name="ftr1">Draft</presentation:footer-decl>` +
		page("One") + page("Two") + `</office:presentation>`
	doc := extract(t, bodyDoc(t, slideMIME, "", body, member{name: "styles.xml", data: styles}), nil)
	if len(doc.Parts) != 2 {
		t.Fatalf("%d parts: %+v", len(doc.Parts), doc.Parts)
	}
	const action = "code Action next-page (on dom:click)"
	check(t, doc.Parts[0].Blocks, "paragraph One\nnote notes One\nfooter Notes master\n"+action+
		"\nheader Course pack\nfooter{hidden} Draft\nfooter Handout 1\n"+action)
	check(t, doc.Parts[1].Blocks, "paragraph Two\nnote notes Two\nfooter Notes master\n"+action)
	for _, b := range doc.Parts[0].Blocks[2:] {
		if b.Loc.Path != "styles.xml" || b.Loc.Length == 0 || b.Loc.BBox != (gofastcore.Rect{}) {
			t.Errorf("%q: place %+v", b.Text, b.Loc)
		}
	}
	if w := warningOf(doc, gofastcore.WarnInputUnreadContent); w != nil {
		t.Errorf("unread %+v", w)
	}
	if w := warningOf(doc, gofastcore.WarnInputActiveContent); w == nil || !strings.HasPrefix(w.Message, "2 ") {
		t.Errorf("active content %+v", w)
	}
}

// A master page's placeholder or text a slide switches off is hidden on
// that slide only: each hidden copy has spans of its own, so the next
// slide's shown copy keeps every span of the master's, the hidden text
// in it too (marking a copy hidden wrote over the master's spans: the
// next slide's footer had the bold span twice and no hidden one).
func TestMasterSpansOnSlidesThatHideIt(t *testing.T) {
	frame := func(attrs, text string) string {
		return `<draw:frame ` + attrs + `><draw:text-box><text:p>` + text + `</text:p></draw:text-box></draw:frame>`
	}
	text := `<text:span text:style-name="Hid">x</text:span> and <text:span text:style-name="B">bold</text:span>`
	master := `<style:master-page style:name="M" style:page-layout-name="PM1">` +
		frame(`presentation:class="footer" svg:x="8cm" svg:y="18cm" svg:width="8cm" svg:height="1cm"`, text) +
		frame(`svg:x="1cm" svg:y="0.5cm" svg:width="8cm" svg:height="1cm"`, text) +
		`</style:master-page>`
	auto := `<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="28cm" fo:page-height="20cm"/></style:page-layout>` +
		`<style:style style:name="Hid" style:family="text"><style:text-properties text:display="none"/></style:style>` +
		`<style:style style:name="B" style:family="text"><style:text-properties fo:font-weight="bold"/></style:style>`
	pages := `<style:style style:name="dpOff" style:family="drawing-page"><style:drawing-page-properties presentation:display-footer="false" presentation:background-objects-visible="false"/></style:style>`
	body := `<office:presentation>` +
		`<draw:page draw:master-page-name="M" draw:style-name="dpOff">` + frame(`svg:x="1cm" svg:y="5cm" svg:width="20cm" svg:height="5cm"`, "One") + `</draw:page>` +
		`<draw:page draw:master-page-name="M">` + frame(`svg:x="1cm" svg:y="5cm" svg:width="20cm" svg:height="5cm"`, "Two") + `</draw:page>` +
		`</office:presentation>`
	doc := extract(t, bodyDoc(t, slideMIME, pages, body, member{name: "styles.xml", data: stylesXML("", auto, master)}), &gofastcore.Options{Spans: true})
	for _, p := range doc.Parts {
		for _, b := range p.Blocks[1:] {
			hidden := p.Number == 1
			want := 2
			if hidden {
				want = 1 // the hidden span is the whole block's now
			}
			if b.Text != "x and bold" || (b.DisplayWhole()&gofastcore.DisplayHidden != 0) != hidden || len(b.Spans) != want ||
				b.Spans[len(b.Spans)-1].Style != gofastcore.StyleBold || !hidden && b.Spans[0].Display != gofastcore.DisplayHidden {
				t.Errorf("slide %d: %+v", p.Number, b)
			}
		}
	}
}

// What the event handlers of a frame on a notes page would run follows
// the frame's notes, as a slide's frame's does and as the README has
// it; it was in the stored part.
func TestNotesFrameActions(t *testing.T) {
	const ev = `<office:event-listeners><presentation:event-listener` + atScript + ` script:event-name="dom:click" presentation:action="next-page"/></office:event-listeners>`
	body := `<office:presentation><draw:page><draw:frame svg:x="1cm" svg:y="5cm" svg:width="20cm" svg:height="5cm"><draw:text-box><text:p>One</text:p></draw:text-box></draw:frame>` +
		`<presentation:notes><draw:frame presentation:class="notes"><draw:text-box><text:p>Say one.</text:p></draw:text-box>` + ev + `</draw:frame></presentation:notes></draw:page></office:presentation>`
	doc := extract(t, bodyDoc(t, slideMIME, "", body), nil)
	if len(doc.Parts) != 1 {
		t.Fatalf("%d parts", len(doc.Parts))
	}
	check(t, doc.Parts[0].Blocks, "paragraph One\nnote Say one.\ncode Action next-page (on dom:click)")
}

// A master page no slide uses (A15) is in the stored part with
// Options.UnusedMasters: its own text,
// pictures and tables and its notes master's own text, each block stored
// as `master` with the master page's display name, its place in
// styles.xml, a field showing what the file writes in it; what the
// event handlers of its shapes would run is with them, as `macro`. Its
// placeholders are not given. A master page a slide uses is not stored;
// with only some slides asked for, none is. Without the option, the
// default, it is not read: nothing of it is given, and its event
// handlers are not counted.
func TestUnusedMasterPageStored(t *testing.T) {
	frame := func(attrs, text string) string {
		return `<draw:frame ` + attrs + `><draw:text-box><text:p>` + text + `</text:p></draw:text-box></draw:frame>`
	}
	const ev = `<office:event-listeners><presentation:event-listener` + atScript + ` script:event-name="dom:click" presentation:action="next-page"/></office:event-listeners>`
	used := `<style:master-page style:name="M" style:page-layout-name="PM1">` +
		frame(`svg:x="1cm" svg:y="0.5cm" svg:width="8cm" svg:height="1cm"`, `Used`) + `</style:master-page>`
	spare := `<style:master-page style:name="Spare_20_one" style:display-name="Spare one" style:page-layout-name="PM1">` +
		frame(`presentation:class="footer" svg:x="8cm" svg:y="18cm" svg:width="8cm" svg:height="1cm"`, `<presentation:footer/>`) +
		frame(`presentation:class="title" presentation:placeholder="true" svg:x="1cm" svg:y="2cm" svg:width="8cm" svg:height="2cm"`, `Click to add Title`) +
		frame(`svg:x="1cm" svg:y="0.5cm" svg:width="8cm" svg:height="1cm"`, `Spare top`) +
		`<draw:custom-shape svg:x="0cm" svg:y="18cm" svg:width="8cm" svg:height="1cm"><text:p>Page <text:page-number>&lt;number&gt;</text:page-number></text:p>` + ev + `</draw:custom-shape>` +
		`<presentation:notes>` + frame(`svg:x="0cm" svg:y="28cm" svg:width="8cm" svg:height="1cm"`, `Spare notes`) + `</presentation:notes>` +
		`</style:master-page>`
	styles := stylesXML("", `<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="28cm" fo:page-height="20cm"/></style:page-layout>`, used+spare)
	body := `<office:presentation><draw:page draw:master-page-name="M">` +
		frame(`svg:x="1cm" svg:y="5cm" svg:width="20cm" svg:height="5cm"`, "One") + `</draw:page></office:presentation>`
	file := bodyDoc(t, slideMIME, "", body, member{name: "styles.xml", data: styles})
	off := extract(t, file, nil)
	if len(off.Parts) != 1 || hasWarning(off, gofastcore.WarnInputActiveContent) {
		t.Errorf("without UnusedMasters: parts %+v, warnings %+v", off.Parts, off.Warnings)
	}
	check(t, off.Parts[0].Blocks, "paragraph One\nheader Used")
	doc := extract(t, file, &gofastcore.Options{UnusedMasters: true})
	if len(doc.Parts) != 2 || doc.Parts[1].Kind != gofastcore.PartStored {
		t.Fatalf("%d parts: %+v", len(doc.Parts), doc.Parts)
	}
	if !hasWarning(doc, gofastcore.WarnInputActiveContent) {
		t.Errorf("with UnusedMasters: warnings %+v", doc.Warnings)
	}
	check(t, doc.Parts[0].Blocks, "paragraph One\nheader Used")
	stored := doc.Parts[1].Blocks
	check(t, stored, "header Spare top\nfooter Page <number>\ncode Action next-page (on dom:click)\nfooter Spare notes")
	for i, b := range stored {
		want := gofastcore.StoredMaster
		if b.Kind == gofastcore.KindCode {
			want = gofastcore.StoredMacro
		} else if b.Attrs[gofastcore.AttrName] != "Spare one" {
			t.Errorf("%q: name %q", b.Text, b.Attrs[gofastcore.AttrName])
		}
		if b.Attrs[gofastcore.AttrStored] != want {
			t.Errorf("%d %q: stored %q", i, b.Text, b.Attrs[gofastcore.AttrStored])
		}
		if b.Loc.Path != "styles.xml" || b.Loc.Length == 0 {
			t.Errorf("%q: place %+v", b.Text, b.Loc)
		}
	}
	if stored[0].Loc.BBox == (gofastcore.Rect{}) {
		t.Errorf("no box: %+v", stored[0].Loc)
	}
	if err := doc.Validate(); err != nil {
		t.Error(err)
	}
	one := extract(t, file, &gofastcore.Options{UnusedMasters: true, Parts: gofastcore.PartRange{First: 1, Last: 1}})
	for _, p := range one.Parts {
		for _, b := range p.Blocks {
			if b.Attrs[gofastcore.AttrStored] == gofastcore.StoredMaster {
				t.Errorf("with slide 1 asked for: %+v", b)
			}
		}
	}
}

// A presentation with no slide and a styles.xml is read, with the one
// part a presentation with none has: no handout master to give after a
// first slide (looking for one read past the end of the slides); with
// Options.UnusedMasters its master pages, which no slide uses, in the
// stored part.
func TestNoSlidesWithMasters(t *testing.T) {
	master := `<style:master-page style:name="M" style:page-layout-name="PM1">` +
		`<draw:frame svg:x="1cm" svg:y="0.5cm" svg:width="8cm" svg:height="1cm"><draw:text-box><text:p>Top</text:p></draw:text-box></draw:frame></style:master-page>`
	handout := `<style:handout-master style:page-layout-name="PM1"><draw:custom-shape svg:x="0cm" svg:y="18cm" svg:width="8cm" svg:height="1cm"><text:p>Handout</text:p></draw:custom-shape></style:handout-master>`
	styles := stylesXML("", `<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="28cm" fo:page-height="20cm"/></style:page-layout>`, handout+master)
	file := bodyDoc(t, slideMIME, "", `<office:presentation></office:presentation>`, member{name: "styles.xml", data: styles})
	if doc := extract(t, file, nil); len(doc.Parts) != 1 || len(doc.Parts[0].Blocks) != 0 {
		t.Errorf("parts %+v", doc.Parts)
	}
	doc := extract(t, file, &gofastcore.Options{UnusedMasters: true})
	if len(doc.Parts) != 2 || len(doc.Parts[0].Blocks) != 0 || doc.Parts[1].Kind != gofastcore.PartStored {
		t.Fatalf("parts %+v", doc.Parts)
	}
	check(t, doc.Parts[1].Blocks, "header Top")
}

// With Options.UnusedMasters, a master page no slide uses that holds a
// picture alone gives a stored part of a picture and no text: it says
// part.image_only, as a slide of pictures does.
func TestUnusedMasterPagePictureOnly(t *testing.T) {
	used := `<style:master-page style:name="M" style:page-layout-name="PM1"/>`
	spare := `<style:master-page style:name="Spare" style:page-layout-name="PM1">` +
		`<draw:frame svg:x="1cm" svg:y="1cm" svg:width="2cm" svg:height="2cm"><draw:image xlink:href="Pictures/p.png"/></draw:frame></style:master-page>`
	styles := stylesXML("", `<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="28cm" fo:page-height="20cm"/></style:page-layout>`, used+spare)
	body := `<office:presentation><draw:page draw:master-page-name="M"><draw:frame svg:x="1cm" svg:y="5cm" svg:width="20cm" svg:height="5cm"><draw:text-box><text:p>One</text:p></draw:text-box></draw:frame></draw:page></office:presentation>`
	doc := extract(t, bodyDoc(t, slideMIME, "", body, member{name: "styles.xml", data: styles}), &gofastcore.Options{UnusedMasters: true})
	if len(doc.Parts) != 2 || doc.Parts[1].Kind != gofastcore.PartStored {
		t.Fatalf("parts %+v", doc.Parts)
	}
	st := doc.Parts[1]
	if len(st.Blocks) != 1 || st.Blocks[0].Kind != gofastcore.KindImage || len(st.Warnings) != 1 || st.Warnings[0].Code != gofastcore.WarnPartImageOnly {
		t.Errorf("stored part %+v", st)
	}
	if err := doc.Validate(); err != nil {
		t.Error(err)
	}
}
