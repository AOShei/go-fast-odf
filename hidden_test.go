package gofastodf

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

const hidingStyles = `<style:style style:name="Hide" style:family="text"><style:text-properties text:display="none"/></style:style>` +
	`<style:style style:name="HidePara" style:family="paragraph"><style:text-properties text:display="none"/></style:style>` +
	`<style:style style:name="White" style:family="text"><style:text-properties fo:color="#ffffff"/></style:style>` +
	`<style:style style:name="Cream" style:family="text"><style:text-properties fo:color="#fffff0"/></style:style>` +
	`<style:style style:name="Tiny" style:family="text"><style:text-properties fo:font-size="1pt"/></style:style>` +
	`<style:style style:name="Shrunk" style:family="text"><style:text-properties fo:font-size="10%"/></style:style>` +
	`<style:style style:name="Narrow" style:family="text"><style:text-properties style:text-scale="10%"/></style:style>` +
	`<style:style style:name="Dark" style:family="paragraph"><style:paragraph-properties fo:background-color="#000000"/></style:style>` +
	`<style:style style:name="Marked" style:family="text"><style:text-properties fo:color="#ffffff" fo:background-color="#000000"/></style:style>` +
	`<style:style style:name="DarkCell" style:family="table-cell"><style:table-cell-properties fo:background-color="#000000"/></style:style>` +
	`<style:style style:name="Black" style:family="text"><style:text-properties fo:color="#000000"/></style:style>`

// hiddenOf returns the text of the hidden spans of a block, or the whole
// text when the reasons cover all of it.
func hiddenOf(b gofastcore.Block) (string, gofastcore.Display) {
	if len(b.Spans) == 0 {
		return b.Text, b.Display
	}
	var out string
	var h gofastcore.Display
	for _, sp := range b.Spans {
		if sp.Display != 0 {
			out += b.Text[sp.Start:sp.End]
			h |= sp.Display
		}
	}
	return out, h
}

func TestHiddenText(t *testing.T) {
	data := textDoc(t, hidingStyles,
		`<text:p>Visible <text:span text:style-name="Hide">secret</text:span> end.</text:p>`+
			`<text:p text:style-name="HidePara">All hidden</text:p>`+
			`<text:p>Gone<text:hidden-paragraph text:condition="ooow:true" text:is-hidden="true"/></text:p>`+
			`<text:section text:name="S" text:display="none"><text:p>In hidden section</text:p></text:section>`+
			`<text:p>See <text:span text:style-name="White">white words</text:span>.</text:p>`+
			`<text:p>See <text:span text:style-name="Cream">cream words</text:span>.</text:p>`+
			`<text:p text:style-name="Dark">On dark <text:span text:style-name="White">white is fine</text:span>.</text:p>`+
			`<text:p>Marked <text:span text:style-name="Marked">white on black</text:span>.</text:p>`+
			`<text:p>Small <text:span text:style-name="Tiny">tiny</text:span> and <text:span text:style-name="Shrunk">shrunk</text:span> and <text:span text:style-name="Narrow">narrow</text:span>.</text:p>`+
			"<text:p>Zero"+strings.Repeat(zwsp, 4)+"width</text:p>"+
			`<text:p>If <text:hidden-text text:condition="ooow:1" text:string-value="cond" text:is-hidden="true">cond</text:hidden-text> shown.</text:p>`+
			`<table:table><table:table-row><table:table-cell><text:p>open</text:p></table:table-cell>`+
			`<table:table-cell><text:p><text:span text:style-name="Hide">closed</text:span></text:p></table:table-cell></table:table-row>`+
			`<table:table-row table:visibility="collapse"><table:table-cell><text:p>collapsed row</text:p></table:table-cell></table:table-row></table:table>`+
			`<table:table><table:table-row><table:table-cell table:style-name="DarkCell"><text:p><text:span text:style-name="Black">black on black</text:span></text:p></table:table-cell></table:table-row></table:table>`)
	doc := extract(t, data, nil)
	b := body(t, doc)
	// A hidden passage's span covers the space after it, which collapses
	// with the one before it once the passage is not shown: taking the
	// span out gives the text shown (core's rule).
	want := []struct {
		text   string
		hidden gofastcore.Display
	}{
		{"secret ", gofastcore.DisplayHidden},
		{"All hidden", gofastcore.DisplayHidden},
		{"Gone", gofastcore.DisplayHidden},
		{"In hidden section", gofastcore.DisplayHidden},
		// Former inferred cases: colour, size, scale and invisible
		// characters are not judged.
		{"", 0}, // white on white
		{"", 0}, // cream on white
		{"", 0},
		{"", 0},
		{"", 0}, // 1pt, 10% and a 10% text scale
		{"", 0}, // zero-width characters
		{"cond ", gofastcore.DisplayHidden},
	}
	if len(b) < len(want)+2 {
		t.Fatalf("%d blocks:\n%s", len(b), summary(b))
	}
	if b[9].Text != "Zero"+strings.Repeat(zwsp, 4)+"width" {
		t.Errorf("zero-width characters: %q", b[9].Text)
	}
	for i, w := range want {
		got, h := hiddenOf(b[i])
		if b[i].Display != w.hidden || (w.hidden != 0 && got != w.text) || h != w.hidden {
			t.Errorf("block %d %q: hidden %q (%v), block %v; want %q (%v)", i, b[i].Text, got, h, b[i].Display, w.text, w.hidden)
		}
	}
	tb := b[len(want)]
	if tb.Table == nil || len(tb.Table.Display) != 2 || tb.Display != gofastcore.DisplayHidden {
		t.Errorf("table hidden: %+v %+v", tb.Display, tb.Table)
	}
	dark := b[len(want)+1]
	if dark.Table == nil || dark.Display != 0 || len(dark.Table.Display) != 0 {
		t.Errorf("black on a black cell: %v", dark.Display)
	}
	noRemovedWarnings(t, doc)
}

func TestHiddenInNotesAndCells(t *testing.T) {
	data := textDoc(t, hidingStyles, `<text:p>Claim<text:note text:note-class="footnote"><text:note-citation>1</text:note-citation><text:note-body>`+
		`<text:p>Seen <text:span text:style-name="Hide">unseen</text:span></text:p><text:p text:style-name="HidePara">all unseen</text:p><text:p>seen again</text:p></text:note-body></text:note></text:p>`)
	b := body(t, extract(t, data, nil))
	if len(b) != 2 || b[1].Kind != gofastcore.KindFootnote {
		t.Fatalf("%s", summary(b))
	}
	// " unseen" with the space the line break would take without it; the
	// hidden paragraph with the line break before it, which the note does
	// not have when it is not shown.
	if got, h := hiddenOf(b[1]); got != " unseen\nall unseen" || h != gofastcore.DisplayHidden {
		t.Errorf("footnote hidden %q %v: %+v", got, h, b[1])
	}
	if got := b[1].DisplayedText(gofastcore.DisplayHidden); got != "Seen\nseen again" {
		t.Errorf("footnote shown %q", got)
	}
	// A hidden first paragraph goes with the line break after it.
	data = textDoc(t, hidingStyles, `<text:p>Claim<text:note text:note-class="footnote"><text:note-citation>1</text:note-citation><text:note-body>`+
		`<text:p text:style-name="HidePara">all unseen</text:p><text:p>seen</text:p></text:note-body></text:note></text:p>`)
	b = body(t, extract(t, data, nil))
	if got, _ := hiddenOf(b[1]); len(b) != 2 || got != "all unseen\n" || len(b[1].Spans) != 1 {
		t.Errorf("hidden first paragraph %q: %s", got, summary(b))
	}
	// A table in a note is lines of tab-separated cells: a collapsed row
	// is taken out with its line break, and the rest of the table stays.
	data = textDoc(t, hidingStyles, `<text:p>Claim<text:note text:note-class="footnote"><text:note-citation>1</text:note-citation><text:note-body>`+
		`<table:table><table:table-row><table:table-cell><text:p>a</text:p></table:table-cell><table:table-cell><text:p>b</text:p></table:table-cell></table:table-row>`+
		`<table:table-row table:visibility="collapse"><table:table-cell><text:p>gone</text:p></table:table-cell><table:table-cell><text:p>too</text:p></table:table-cell></table:table-row>`+
		`<table:table-row><table:table-cell><text:p>c</text:p></table:table-cell><table:table-cell><text:p>d</text:p></table:table-cell></table:table-row></table:table>`+
		`</text:note-body></text:note></text:p>`)
	b = body(t, extract(t, data, nil))
	if len(b) != 2 || b[1].Text != "a\tb\ngone\ttoo\nc\td" || b[1].DisplayWhole() != 0 {
		t.Fatalf("table in a note: %s", summary(b))
	}
	if got := b[1].DisplayedText(gofastcore.DisplayHidden); got != "a\tb\nc\td" {
		t.Errorf("table in a note shows %q", got)
	}
	// A collapsed column is taken out with its tab.
	data = textDoc(t, hidingStyles, `<text:p>Claim<text:note text:note-class="footnote"><text:note-citation>1</text:note-citation><text:note-body>`+
		`<table:table><table:table-column/><table:table-column table:visibility="collapse"/><table:table-column/>`+
		`<table:table-row><table:table-cell><text:p>a</text:p></table:table-cell><table:table-cell><text:p>x</text:p></table:table-cell><table:table-cell><text:p>b</text:p></table:table-cell></table:table-row>`+
		`<table:table-row><table:table-cell><text:p>c</text:p></table:table-cell><table:table-cell><text:p>y</text:p></table:table-cell><table:table-cell><text:p>d</text:p></table:table-cell></table:table-row></table:table>`+
		`</text:note-body></text:note></text:p>`)
	b = body(t, extract(t, data, nil))
	if len(b) != 2 || b[1].Text != "a\tx\tb\nc\ty\td" {
		t.Fatalf("column in a note: %s", summary(b))
	}
	if got := b[1].DisplayedText(gofastcore.DisplayHidden); got != "a\tb\nc\td" {
		t.Errorf("column in a note shows %q", got)
	}
	// A cell of two paragraphs is one line of the table: its line break is
	// a space, as the plain text renderer writes a cell (core's AddTable).
	data = textDoc(t, hidingStyles, `<text:p>Claim<text:note text:note-class="footnote"><text:note-citation>1</text:note-citation><text:note-body>`+
		`<table:table><table:table-row><table:table-cell><text:p>one</text:p><text:p>two</text:p></table:table-cell><table:table-cell><text:p>b</text:p></table:table-cell></table:table-row></table:table>`+
		`</text:note-body></text:note></text:p>`)
	b = body(t, extract(t, data, nil))
	if len(b) != 2 || b[1].Text != "one two\tb" {
		t.Errorf("cell of two paragraphs in a note: %s", summary(b))
	}
}

// Black text on a black page is not compared with the page: no reason.
func TestPageBackgroundNotJudged(t *testing.T) {
	styles := stylesXML(`<style:style style:name="Black" style:family="text"><style:text-properties fo:color="#000000"/></style:style>`,
		`<style:page-layout style:name="pm1"><style:page-layout-properties fo:background-color="#000000"/></style:page-layout>`,
		`<style:master-page style:name="Standard" style:page-layout-name="pm1"/>`)
	data := textDoc(t, "", `<text:p>Plain <text:span text:style-name="Black">black on a black page</text:span>.</text:p>`,
		member{name: "styles.xml", data: styles})
	b := body(t, extract(t, data, nil))
	if b[0].Display != 0 || len(b[0].Spans) != 0 {
		t.Errorf("got %+v", b[0])
	}
}

func TestInheritedHiding(t *testing.T) {
	// Hidden through the parent of the paragraph's style, shown again by
	// a span's style.
	common := `<style:style style:name="Base" style:family="paragraph"><style:text-properties text:display="none"/></style:style>` +
		`<style:style style:name="Child" style:family="paragraph" style:parent-style-name="Base"/>` +
		`<style:style style:name="Loop1" style:family="paragraph" style:parent-style-name="Loop2"/>` +
		`<style:style style:name="Loop2" style:family="paragraph" style:parent-style-name="Loop1"/>` +
		`<style:style style:name="Show" style:family="text"><style:text-properties text:display="true"/></style:style>`
	data := textDoc(t, "", `<text:p text:style-name="Child">hidden <text:span text:style-name="Show">shown</text:span></text:p>`+
		`<text:p text:style-name="Loop1">cycle</text:p>`,
		member{name: "styles.xml", data: stylesXML(common, "", "")})
	b := body(t, extract(t, data, nil))
	// The span covers the space after it: without "hidden", the paragraph
	// starts at "shown".
	if got, h := hiddenOf(b[0]); got != "hidden " || h != gofastcore.DisplayHidden || b[0].Display != gofastcore.DisplayHidden {
		t.Errorf("got %q %v", got, h)
	}
	if b[1].Display != 0 {
		t.Errorf("cycle: %v", b[1].Display)
	}
}

// A line break in hidden text keeps the space shown before it, and the
// line feed is hidden (go-fast-core v0.1.28).
func TestHiddenLineBreak(t *testing.T) {
	data := textDoc(t, hidingStyles, `<text:p>four <text:span text:style-name="Hide"><text:line-break/></text:span>five.</text:p>`)
	b := body(t, extract(t, data, nil))
	if len(b) != 1 || b[0].Text != "four \nfive." || b[0].DisplayedText(gofastcore.DisplayHidden) != "four five." {
		t.Errorf("%s", summary(b))
	}
}
