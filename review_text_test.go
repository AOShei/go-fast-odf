package gofastodf

import (
	"bytes"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// A list with no list style, its own or a list's around it, takes the one
// its paragraphs' style names (ODF 1.3 part 3, section 5.3.2), as
// LibreOffice numbers it; a list with no list style at all gives its
// items no marker, where it gave "•". A paragraph outside a list is not
// numbered by its style's list style.
func TestListStyleFromParagraph(t *testing.T) {
	common := `<style:style style:name="Numbering_20_1" style:family="paragraph" style:list-style-name="Numbering_20_123"/>` +
		`<text:list-style style:name="Numbering_20_123"><text:list-level-style-number text:level="1" style:num-format="1" style:num-suffix="."/>` +
		`<text:list-level-style-number text:level="2" style:num-format="a" style:num-suffix=")"/></text:list-style>`
	content := `<text:list><text:list-item><text:p text:style-name="Numbering_20_1">first</text:p></text:list-item>` +
		`<text:list-item><text:p text:style-name="Numbering_20_1">second</text:p>` +
		`<text:list><text:list-item><text:p text:style-name="Numbering_20_1">inner</text:p></text:list-item></text:list></text:list-item>` +
		`<text:list-item><text:number>9.</text:number><text:p text:style-name="Numbering_20_1">given</text:p></text:list-item></text:list>` +
		`<text:p text:style-name="Numbering_20_1">outside</text:p>` +
		`<text:list><text:list-item><text:p>plain</text:p></text:list-item></text:list>`
	doc := extract(t, textDoc(t, "", content, member{name: "styles.xml", data: stylesXML(common, "", "")}), nil)
	check(t, body(t, doc), `
list_item1[1.] first
list_item1[2.] second
list_item2[a)] inner
list_item1[9.] given
paragraph outside
list_item1 plain`)
	b := body(t, doc)
	if !b[0].Ordered || !b[2].Ordered || b[5].Ordered {
		t.Errorf("ordered: %v %v %v", b[0].Ordered, b[2].Ordered, b[5].Ordered)
	}
}

// A table cell whose style declares text:display="none" is hidden, in a
// text document's table and a slide's, as a sheet's cell is; whether the
// style is the cell's, its row's default or its column's.
func TestTableCellStyleDisplay(t *testing.T) {
	auto := `<style:style style:name="HC" style:family="table-cell"><style:text-properties text:display="none"/></style:style>`
	table := `<table:table table:name="T"><table:table-column/><table:table-column table:default-cell-style-name="HC"/>` +
		`<table:table-row>` + cell("hidden cell", `table:style-name="HC"`) + cell("by column") + `</table:table-row>` +
		`<table:table-row table:default-cell-style-name="HC">` + cell("by row") + cell("x", `table:style-name="Other"`) + `</table:table-row>` +
		`<table:table-row>` + cell("vis") + `</table:table-row></table:table>`
	want := []gofastcore.DisplayCells{
		{Row: 0, Col: 0, RowSpan: 1, ColSpan: 1, Display: gofastcore.DisplayHidden},
		{Row: 0, Col: 1, RowSpan: 1, ColSpan: 1, Display: gofastcore.DisplayHidden},
		{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Display: gofastcore.DisplayHidden},
	}
	for name, data := range map[string][]byte{
		"text":  textDoc(t, auto, table),
		"slide": bodyDoc(t, slideMIME, auto, `<office:presentation><draw:page draw:name="s1"><draw:frame>`+table+`</draw:frame></draw:page></office:presentation>`),
	} {
		doc := extract(t, data, nil)
		var tb *gofastcore.Block
		for i := range doc.Parts[0].Blocks {
			if b := &doc.Parts[0].Blocks[i]; b.Kind == gofastcore.KindTable {
				tb = b
			}
		}
		if tb == nil {
			t.Fatalf("%s: no table", name)
		}
		if len(tb.Table.Display) != len(want) || tb.Display != gofastcore.DisplayHidden {
			t.Errorf("%s: display %v, regions %+v", name, tb.Display, tb.Table.Display)
			continue
		}
		for i := range want {
			if tb.Table.Display[i] != want[i] {
				t.Errorf("%s: region %d %+v, want %+v", name, i, tb.Table.Display[i], want[i])
			}
		}
	}
}

// What a table's rows past a cut hold besides their text (comments,
// footnotes) is not given: the document is cut off there. It was given
// after the rows kept.
func TestTableCutDropsRowNotes(t *testing.T) {
	var rows string
	for _, n := range []string{"0", "1", "2"} {
		rows += `<table:table-row>` + `<table:table-cell><text:p>r` + n + `<office:annotation><dc:creator>Bob</dc:creator><text:p>comment ` + n + `</text:p></office:annotation></text:p></table:table-cell>` +
			`<table:table-cell><text:p>x<text:note text:note-class="footnote"><text:note-citation>1</text:note-citation><text:note-body><text:p>note ` + n + `</text:p></text:note-body></text:note></text:p></table:table-cell></table:table-row>`
	}
	table := `<table:table table:name="T">` + rows + `</table:table>`
	for name, data := range map[string][]byte{
		"text":  textDoc(t, "", table+`<text:p>After</text:p>`),
		"slide": bodyDoc(t, slideMIME, "", `<office:presentation><draw:page draw:name="s1"><draw:frame>`+table+`</draw:frame></draw:page></office:presentation>`),
	} {
		doc, err := (&Extractor{MaxCells: 2}).Extract(t.Context(), bytes.NewReader(data), int64(len(data)), nil)
		if err != nil {
			t.Fatal(err)
		}
		check(t, doc.Parts[0].Blocks, `
table |r0|x
note comment 0
footnote[1] note 0`)
		if w := warningOf(doc, gofastcore.WarnLimitExceeded); w == nil {
			t.Errorf("%s: no limit.exceeded", name)
		}
	}
}
