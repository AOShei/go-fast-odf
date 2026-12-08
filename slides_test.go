package gofastodf

import (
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
