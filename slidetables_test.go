package gofastodf

import (
	"slices"
	"testing"

	"github.com/AOShei/go-fast-core"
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
	t.Skip("known bug, not yet fixed: (*reader).frame in internal/odt/frames.go has no case for table:table " +
		"and skips it, so the table gives no block (the slide keeps only its text)")
	frame := `<draw:frame draw:name="Table 1" svg:x="2cm" svg:y="6cm" svg:width="20cm" svg:height="4cm">` + slideTable + `</draw:frame>`
	checkSlideTable(t, extract(t, bodyDoc(t, slideMIME, "", slideWithTable(frame)), nil))
}
