package gofastodf

import (
	"slices"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// slideTable is a table as a slide holds one: a name, a header row, a
// cell spanning two columns, a cell of two paragraphs.
const slideTable = `<table:table table:name="Prices" table:template-name="default" table:use-first-row-styles="true">` +
	`<table:table-column table:number-columns-repeated="3"/>` +
	`<table:table-header-rows><table:table-row><table:table-cell><text:p>Item</text:p></table:table-cell>` +
	`<table:table-cell table:number-columns-spanned="2"><text:p>Cost</text:p></table:table-cell><table:covered-table-cell/></table:table-row></table:table-header-rows>` +
	`<table:table-row><table:table-cell><text:p>Tea</text:p><text:p>green</text:p></table:table-cell>` +
	`<table:table-cell><text:p>3</text:p></table:table-cell><table:table-cell><text:p>EUR</text:p></table:table-cell></table:table-row>` +
	`</table:table>`

// slideWithTable is a slide whose table frame stands first in the file
// and second by its position: the title, text above, the table, text
// below, then the speaker notes.
func slideWithTable(tableFrame string) string {
	return `<office:presentation><draw:page draw:name="page1">` +
		tableFrame +
		`<draw:frame svg:x="2cm" svg:y="12cm"><draw:text-box><text:p>Below</text:p></draw:text-box></draw:frame>` +
		`<draw:frame svg:x="2cm" svg:y="3cm"><draw:text-box><text:p>Above</text:p></draw:text-box></draw:frame>` +
		`<draw:frame presentation:class="title" svg:x="2cm" svg:y="1cm"><draw:text-box><text:p>Menu</text:p></draw:text-box></draw:frame>` +
		`<presentation:notes><draw:frame presentation:class="notes"><draw:text-box><text:p>Read it out.</text:p></draw:text-box></draw:frame></presentation:notes>` +
		`</draw:page></office:presentation>`
}

// checkSlideTable checks the slide of slideWithTable: a table block with
// the table's cells, name, header row and merge, at the frame's place in
// the reading order. The table is not furniture and not the title: it
// keeps its kind, as the README says of the tables of a master page.
func checkSlideTable(t *testing.T, doc *gofastcore.Document) {
	t.Helper()
	if len(doc.Parts) != 1 || doc.Parts[0].Kind != gofastcore.PartSlide || doc.Parts[0].Name != "Menu" {
		t.Fatalf("parts %+v", doc.Parts)
	}
	blocks := doc.Parts[0].Blocks
	check(t, blocks, `
heading1 Menu
paragraph Above
table |Item|Cost| |Tea/green|3|EUR
paragraph Below
note Read it out.`)
	if len(blocks) != 5 || blocks[2].Table == nil {
		return
	}
	tb := blocks[2].Table
	if tb.HeaderRows != 1 || blocks[2].Attrs[gofastcore.AttrName] != "Prices" {
		t.Errorf("header rows %d, attrs %v", tb.HeaderRows, blocks[2].Attrs)
	}
	if want := []gofastcore.Merge{{Row: 0, Col: 1, RowSpan: 1, ColSpan: 2}}; !slices.Equal(tb.Merges, want) {
		t.Errorf("merges %+v, want %+v", tb.Merges, want)
	}
	if blocks[2].Display != 0 {
		t.Errorf("table display %v", blocks[2].Display)
	}
}

// TestSlideTableInTextBox: a table in a text box on a slide is read as in
// a text document.
func TestSlideTableInTextBox(t *testing.T) {
	frame := `<draw:frame svg:x="2cm" svg:y="6cm" svg:width="20cm" svg:height="4cm"><draw:text-box>` + slideTable + `</draw:text-box></draw:frame>`
	checkSlideTable(t, extract(t, bodyDoc(t, slideMIME, "", slideWithTable(frame)), nil))
}

// TestSlideTable: a table on a slide as Impress writes it, table:table
// directly in a draw:frame (ODF 1.3 part 3, 10.4.1, lists table:table
// among a frame's children).
func TestSlideTable(t *testing.T) {
	frame := `<draw:frame draw:name="Table 1" svg:x="2cm" svg:y="6cm" svg:width="20cm" svg:height="4cm">` + slideTable + `</draw:frame>`
	checkSlideTable(t, extract(t, bodyDoc(t, slideMIME, "", slideWithTable(frame)), nil))
}

// frameTable is a table as Impress and Draw write one: no name of its
// own (the frame has it), its first row styled as the header by the
// table's template (a header row, but this table has only that row, and
// a table's header rows are fewer than its rows), and a picture of itself
// after it (a replacement for programs that cannot read the table).
const frameTable = `<table:table table:template-name="default" table:use-first-row-styles="true">` +
	`<table:table-column table:number-columns-repeated="2"/>` +
	`<table:table-row><table:table-cell><text:p>Pump</text:p></table:table-cell><table:table-cell><text:p>4 bar</text:p></table:table-cell></table:table-row>` +
	`</table:table><draw:image xlink:href="Pictures/TablePreview1.svm"/>`

// emptyFrameTable is such a table with no text: it gives no table, and
// its picture, a drawing of an empty table, is not given either.
const emptyFrameTable = `<table:table><table:table-row><table:table-cell/></table:table-row></table:table>` +
	`<draw:image xlink:href="Pictures/TablePreview2.svm"/>`

var previews = []member{{name: "Pictures/TablePreview1.svm", data: "VCLMTF"}, {name: "Pictures/TablePreview2.svm", data: "VCLMTF"}}

// checkFrameTable checks a table block of frameTable: named by its frame,
// no header row, display as wanted.
func checkFrameTable(t *testing.T, b gofastcore.Block, name string, display gofastcore.Display) {
	t.Helper()
	if b.Table == nil {
		t.Fatalf("not a table: %+v", b)
	}
	// frameTable is one row with use-first-row-styles: that row is its
	// header row, the table all header (core: HeaderRows may be every row).
	if b.Attrs[gofastcore.AttrName] != name || b.Table.HeaderRows != 1 || b.Display != display {
		t.Errorf("attrs %v, header rows %d, display %v; want name %q, header rows 1, display %v", b.Attrs, b.Table.HeaderRows, b.Display, name, display)
	}
}

// TestSlideTableNamedByFrame: a table with no name of its own takes its
// frame's; its picture of itself is not given, nor that of a table with
// no text; a frame on a hidden layer hides its table, as it hides a text
// box.
func TestSlideTableNamedByFrame(t *testing.T) {
	styles := stylesXML(``, ``, `<draw:layer-set><draw:layer draw:name="layout"/><draw:layer draw:name="secret" draw:display="none"/></draw:layer-set>`)
	body := `<office:presentation><draw:page draw:name="page1">` +
		`<draw:frame draw:name="Spare" draw:layer="secret" svg:x="2cm" svg:y="9cm">` + frameTable + `</draw:frame>` +
		`<draw:frame draw:name="Table 1" draw:layer="layout" svg:x="2cm" svg:y="5cm">` + frameTable + `</draw:frame>` +
		`<draw:frame draw:layer="layout" svg:x="2cm" svg:y="1cm"><draw:text-box><text:p>Above</text:p></draw:text-box></draw:frame>` +
		`<draw:frame draw:layer="layout" svg:x="2cm" svg:y="12cm">` + emptyFrameTable + `</draw:frame>` +
		`</draw:page></office:presentation>`
	doc := extract(t, bodyDoc(t, slideMIME, "", body, append([]member{{name: "styles.xml", data: styles}}, previews...)...), nil)
	blocks := doc.Parts[0].Blocks
	check(t, blocks, `
paragraph Above
table |Pump|4 bar
table{hidden} |Pump|4 bar`)
	if len(blocks) != 3 {
		return
	}
	checkFrameTable(t, blocks[1], "Table 1", 0)
	checkFrameTable(t, blocks[2], "Spare", gofastcore.DisplayHidden)
	if hasWarning(doc, gofastcore.WarnPartNoText) {
		t.Error("part.no_text on a slide with a table")
	}
}

// TestSlideOnlyTable: a slide that holds only a table has text.
func TestSlideOnlyTable(t *testing.T) {
	body := `<office:presentation><draw:page draw:name="page1"><draw:frame draw:name="Table 1" svg:x="2cm" svg:y="5cm">` + frameTable + `</draw:frame></draw:page></office:presentation>`
	doc := extract(t, bodyDoc(t, slideMIME, "", body, previews...), nil)
	check(t, doc.Parts[0].Blocks, `table |Pump|4 bar`)
	if hasWarning(doc, gofastcore.WarnPartNoText) {
		t.Error("part.no_text on a slide with a table")
	}
}

// TestTextFrameTable: a table directly in a frame of a text document is
// read after the paragraph that anchors the frame, as a text box is; a
// frame not displayed hides it.
func TestTextFrameTable(t *testing.T) {
	data := textDoc(t, "",
		`<text:p>Before<draw:frame draw:name="Table 1">`+frameTable+`</draw:frame> after</text:p>`+
			`<text:p>Next<draw:frame draw:name="Gone" draw:display="none">`+frameTable+`</draw:frame></text:p>`, previews...)
	b := body(t, extract(t, data, nil))
	check(t, b, `
paragraph Before after
table |Pump|4 bar
paragraph Next
table{hidden} |Pump|4 bar`)
	if len(b) == 4 {
		checkFrameTable(t, b[1], "Table 1", 0)
		checkFrameTable(t, b[3], "Gone", gofastcore.DisplayHidden)
	}
}

// TestDrawingTable: a table on a drawing's page is read in its place in
// the reading order, named by its frame.
func TestDrawingTable(t *testing.T) {
	body := `<office:drawing><draw:page draw:name="Plan">` +
		`<draw:custom-shape svg:x="2cm" svg:y="12cm"><text:p>Below</text:p></draw:custom-shape>` +
		`<draw:frame draw:name="Table1" svg:x="2cm" svg:y="6cm">` + frameTable + `</draw:frame>` +
		`<draw:custom-shape svg:x="2cm" svg:y="2cm"><text:p>Above</text:p></draw:custom-shape>` +
		`</draw:page></office:drawing>`
	doc := extract(t, bodyDoc(t, drawMIME, "", body, previews...), nil)
	if len(doc.Parts) != 1 || doc.Parts[0].Kind != gofastcore.PartPage {
		t.Fatalf("parts %+v", doc.Parts)
	}
	blocks := doc.Parts[0].Blocks
	check(t, blocks, `
paragraph Above
table |Pump|4 bar
paragraph Below`)
	if len(blocks) == 3 {
		checkFrameTable(t, blocks[1], "Table1", 0)
	}
}

// TestFrameTableFirstRowHeader: in a table directly in a frame, a first
// row that takes the header styles of the table's template
// (table:use-first-row-styles, PowerPoint's a:tblPr firstRow) is one
// header row, unless the table declares its header rows; a table in a
// text document's body or in a text box has only the header rows it
// declares.
func TestFrameTableFirstRowHeader(t *testing.T) {
	row := func(a, b string) string {
		return `<table:table-row><table:table-cell><text:p>` + a + `</text:p></table:table-cell><table:table-cell><text:p>` + b + `</text:p></table:table-cell></table:table-row>`
	}
	table := func(attrs, rows string) string { return `<table:table` + attrs + `>` + rows + `</table:table>` }
	firstRow := ` table:use-first-row-styles="true"`
	twoRows := row("Pump", "Pressure") + row("P1", "4 bar")
	declared := `<table:table-header-rows>` + row("Pump", "Pressure") + row("Unit", "bar") + `</table:table-header-rows>` + row("P1", "4")
	repeated := `<table:table-row table:number-rows-repeated="2"><table:table-cell><text:p>x</text:p></table:table-cell></table:table-row>` + row("P1", "4 bar")
	cases := []struct {
		name, frame string
		want        int
	}{
		{"first row", table(firstRow, twoRows), 1},
		{"no first row styles", table("", twoRows), 0},
		{"first row styles off", table(` table:use-first-row-styles="false"`, twoRows), 0},
		{"declared header rows", table(firstRow, declared), 2},
		{"first row repeated", table(firstRow, repeated), 1},
		{"one row", table(firstRow, row("Pump", "Pressure")), 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := `<office:presentation><draw:page draw:name="page1"><draw:frame draw:name="T" svg:x="2cm" svg:y="5cm">` + tc.frame + `</draw:frame></draw:page></office:presentation>`
			blocks := extract(t, bodyDoc(t, slideMIME, "", body), nil).Parts[0].Blocks
			if len(blocks) != 1 || blocks[0].Table == nil {
				t.Fatalf("blocks %s", summary(blocks))
			}
			if got := blocks[0].Table.HeaderRows; got != tc.want {
				t.Errorf("header rows %d, want %d", got, tc.want)
			}
		})
	}
	// In a text document: in a frame, the rule holds; in the body and in
	// a text box, it does not.
	data := textDoc(t, "",
		`<text:p>A<draw:frame draw:name="T1">`+table(firstRow, twoRows)+`</draw:frame></text:p>`+
			table(firstRow, twoRows)+
			`<text:p>B<draw:frame draw:name="T2"><draw:text-box>`+table(firstRow, twoRows)+`</draw:text-box></draw:frame></text:p>`)
	b := body(t, extract(t, data, nil))
	var got []int
	for _, x := range b {
		if x.Table != nil {
			got = append(got, x.Table.HeaderRows)
		}
	}
	if !slices.Equal(got, []int{1, 0, 0}) {
		t.Errorf("header rows %v, want [1 0 0]; blocks %s", got, summary(b))
	}
}
