package gofastodf

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestHeaderTable: a table in a header or footer is one header or footer
// block, its rows as lines of tab-separated cells (core's rule for
// authors 6), as go-fast-ooxml and go-fast-msbin give one; a table in a
// header switched off is hidden with it, and one repeated in two master
// pages is given once.
func TestHeaderTable(t *testing.T) {
	table := `<table:table table:name="H"><table:table-row>` + cell("Left head") + cell("Right head") + `</table:table-row>` +
		`<table:table-row>` + cell("Second") + cell("row") + `</table:table-row></table:table>`
	master := `<style:master-page style:name="Standard"><style:header>` + table + `<text:p>Under</text:p></style:header>` +
		`<style:footer style:display="false">` + table + `</style:footer></style:master-page>` +
		`<style:master-page style:name="Other"><style:header>` + table + `</style:header></style:master-page>`
	data := textDoc(t, "", `<text:p>Body</text:p>`, member{name: "styles.xml", data: stylesXML("", "", master)})
	check(t, body(t, extract(t, data, nil)), "header Left head\tRight head/Second\trow\nheader Under\nparagraph Body\nfooter{hidden} Left head\tRight head/Second\trow")
}

// TestHeaderTableLoc: the header or footer block a table becomes records
// the table's location, in the member that holds it (styles.xml in a
// package, the file itself in a flat one), and the Markdown with
// LocMarkers gives that location before the block.
func TestHeaderTableLoc(t *testing.T) {
	head := `<table:table table:name="H"><table:table-row>` + cell("Left head") + cell("Right head") + `</table:table-row></table:table>`
	foot := `<table:table table:name="F"><table:table-row>` + cell("Left foot") + cell("Right foot") + `</table:table-row></table:table>`
	master := `<style:master-page style:name="Standard"><style:header>` + head + `</style:header><style:footer>` + foot + `</style:footer></style:master-page>`
	styles := stylesXML("", "", master)
	flat := `<office:document` + namespaces + ` office:mimetype="application/vnd.oasis.opendocument.text"><office:master-styles>` + master +
		`</office:master-styles><office:body><office:text><text:p>Body</text:p></office:text></office:body></office:document>`
	for _, c := range []struct {
		name, src, path string
		data            []byte
	}{
		{"package", styles, "styles.xml", textDoc(t, "", `<text:p>Body</text:p>`, member{name: "styles.xml", data: styles})},
		{"flat", flat, "", []byte(flat)},
	} {
		doc := extract(t, c.data, nil)
		b := body(t, doc)
		check(t, b, "header Left head\tRight head\nparagraph Body\nfooter Left foot\tRight foot")
		for i, want := range map[int]string{0: head, 2: foot} {
			l := b[i].Loc
			if l.Path != c.path || l.Length <= 0 || l.Offset+l.Length > int64(len(c.src)) || c.src[l.Offset:l.Offset+l.Length] != want {
				t.Errorf("%s: block %d loc %+v, want the table's bytes in %q", c.name, i, l, c.path)
			}
		}
		var md strings.Builder
		if err := doc.WriteMarkdown(&md, &gofastcore.RenderOptions{Furniture: true, LocMarkers: true}); err != nil {
			t.Fatal(err)
		}
		path := ""
		if c.path != "" {
			path = " path=" + c.path
		}
		for i, text := range map[int]string{0: "Left head\tRight head", 2: "Left foot\tRight foot"} {
			l := b[i].Loc
			want := fmt.Sprintf("<!-- loc body 1%s offset=%d length=%d -->\n\n%s\n", path, l.Offset, l.Length, text)
			if !strings.Contains(md.String(), want) {
				t.Errorf("%s: Markdown has no %q:\n%s", c.name, want, md.String())
			}
		}
	}
}

// TestStyleKinds: paragraph styles whose names declare a kind, read by
// go-fast-core's KindOfStyle as every library reads them, through
// style:parent-style-name: Title is a heading of level 1 with
// Attrs["style"] "title", Subtitle one of level 2, Quotations a quote,
// Preformatted Text code. A text:p in a heading style stays a paragraph,
// and a text:h keeps its own level.
func TestStyleKinds(t *testing.T) {
	common := `<style:style style:name="Title" style:family="paragraph"/><style:style style:name="Subtitle" style:family="paragraph"/>` +
		`<style:style style:name="Quotations" style:family="paragraph"/><style:style style:name="Preformatted_20_Text" style:display-name="Preformatted Text" style:family="paragraph"/>` +
		`<style:style style:name="Heading_20_1" style:family="paragraph" style:default-outline-level="1"/>` +
		`<style:style style:name="My_20_Title" style:family="paragraph" style:parent-style-name="Title"/>`
	auto := `<style:style style:name="P1" style:family="paragraph" style:parent-style-name="My_20_Title"/>`
	data := textDoc(t, auto, `<text:p text:style-name="Title">The title</text:p><text:p text:style-name="Subtitle">The subtitle</text:p>`+
		`<text:p text:style-name="Quotations">A quotation</text:p><text:p text:style-name="Preformatted_20_Text">x <text:s/>:= <text:s/>1</text:p>`+
		`<text:p text:style-name="P1">Inherited title</text:p><text:p text:style-name="Heading_20_1">Not a heading</text:p>`+
		`<text:h text:style-name="Title" text:outline-level="3">Own level</text:h>`,
		member{name: "styles.xml", data: stylesXML(common, "", "")})
	b := body(t, extract(t, data, nil))
	check(t, b, "heading1 The title\nheading2 The subtitle\nquote1 A quotation\ncode x  :=  1\nheading1 Inherited title\nparagraph Not a heading\nheading3 Own level")
	for i, want := range []string{"title", "subtitle", "", "", "title", "", ""} {
		if got := b[i].Attrs[gofastcore.AttrStyle]; got != want {
			t.Errorf("block %d style %q, want %q", i, got, want)
		}
	}
}

// TestStyleKindInHeader: a Title paragraph in a header is header text,
// with no style attribute.
func TestStyleKindInHeader(t *testing.T) {
	master := `<style:master-page style:name="Standard"><style:header><text:p text:style-name="Title">Head</text:p></style:header></style:master-page>`
	data := textDoc(t, "", `<text:p>Body</text:p>`, member{name: "styles.xml", data: stylesXML(`<style:style style:name="Title" style:family="paragraph"/>`, "", master)})
	b := body(t, extract(t, data, nil))
	check(t, b, "header Head\nparagraph Body")
	if len(b[0].Attrs) != 0 {
		t.Errorf("attrs %v", b[0].Attrs)
	}
}

// TestBookmarkAnchor: the bookmark that starts a paragraph or heading is
// its Loc.Anchor when it has no xml:id, as go-fast-rtf and go-fast-msbin
// anchor one; a bookmark after text is not.
func TestBookmarkAnchor(t *testing.T) {
	data := textDoc(t, "", `<text:h text:outline-level="1"><text:bookmark-start text:name="__RefHeading__1"/>Intro<text:bookmark-end text:name="__RefHeading__1"/></text:h>`+
		`<text:p> <text:span><text:bookmark text:name="first"/></text:span><text:bookmark text:name="second"/>Body</text:p>`+
		`<text:p>Late<text:bookmark text:name="late"/></text:p>`+
		`<text:p xml:id="own"><text:bookmark text:name="other"/>Own</text:p>`)
	b := body(t, extract(t, data, nil))
	for i, want := range []string{"__RefHeading__1", "first", "", "own"} {
		if b[i].Loc.Anchor != want {
			t.Errorf("block %d anchor %q, want %q", i, b[i].Loc.Anchor, want)
		}
	}
}

// TestFormTargets: where a form sends its data (form:form xlink:href) and
// the database it reads (form:connection-resource) are outside
// references, as go-fast-html counts a form's action.
func TestFormTargets(t *testing.T) {
	data := textDoc(t, "", `<office:forms><form:form form:name="F" xlink:href="https://example.org/submit">`+
		`<form:connection-resource xlink:href="file:///data/db.odb"/><form:text form:id="c1" form:name="N" form:current-value="v"/></form:form>`+
		`<form:form form:name="G"/></office:forms><text:p><draw:control draw:control="c1"/></text:p>`)
	doc := extract(t, data, nil)
	want := gofastcore.ExternalReferenceMessage(2, "a form target, a data source")
	if w := warningOf(doc, gofastcore.WarnInputExternalReference); w == nil || w.Message != want {
		t.Errorf("external %+v, want %q", w, want)
	}
}

// TestIndexMarks: the entry an index mark in point form adds is a field
// note after its paragraph, stored as a field code, as go-fast-ooxml and
// go-fast-rtf give Word's XE and TC fields; a range mark gives nothing.
func TestIndexMarks(t *testing.T) {
	data := textDoc(t, "", `<text:p>Apples<text:alphabetical-index-mark text:string-value="Apple" text:key1="Fruit"/> are red.</text:p>`+
		`<text:p>See <text:toc-mark text:string-value="Index entry" text:outline-level="2"/>here and `+
		`<text:user-index-mark-start text:id="m1" text:index-name="U"/>there<text:user-index-mark-end text:id="m1"/>.</text:p>`)
	b := body(t, extract(t, data, nil))
	check(t, b, "paragraph Apples are red.\nnote Fruit: Apple\nparagraph See here and there.\nnote Index entry")
	if a := b[1].Attrs; a[gofastcore.AttrNoteType] != gofastcore.NoteField || a[gofastcore.AttrField] != "alphabetical-index-mark" || a[gofastcore.AttrStored] != gofastcore.StoredFieldCode {
		t.Errorf("attrs %v", a)
	}
}

// TestDDE: each DDE connection a document declares (text:dde-connection-
// decl, a section's text:dde-source, a sheet's table:dde-link) is active
// content, as a DDE field is in the Word libraries, and not an outside
// reference; the data it last received stays the text. What it asks for
// (program, topic, item) is a field note: a section's before the
// section's text, a declaration's in the stored part, with its name.
func TestDDE(t *testing.T) {
	data := textDoc(t, "", `<text:dde-connection-decls><text:dde-connection-decl office:name="soffice C:\data\book.ods" office:dde-application="soffice" office:dde-topic="C:\data\book.ods" office:dde-item="A1"/></text:dde-connection-decls>`+
		`<text:p>Value: <text:dde-connection text:connection-name="soffice C:\data\book.ods">42</text:dde-connection></text:p>`+
		`<text:section text:name="S"><text:dde-source office:dde-application="soffice" office:dde-topic="x.odt" office:dde-item="B"/><text:p>Linked</text:p></text:section>`)
	doc := extract(t, data, nil)
	b := body(t, doc)
	check(t, b, "paragraph Value: 42\nnote application: soffice/topic: x.odt/item: B\nparagraph Linked")
	if a := b[1].Attrs; a[gofastcore.AttrNoteType] != gofastcore.NoteField || a[gofastcore.AttrField] != "dde-source" || a[gofastcore.AttrStored] != gofastcore.StoredFieldCode {
		t.Errorf("attrs %v", a)
	}
	stored := doc.Parts[len(doc.Parts)-1]
	if stored.Kind != gofastcore.PartStored || len(stored.Blocks) != 1 || stored.Blocks[0].Text != "application: soffice\ntopic: C:\\data\\book.ods\nitem: A1" ||
		stored.Blocks[0].Attrs[gofastcore.AttrName] != `soffice C:\data\book.ods` || stored.Blocks[0].Attrs[gofastcore.AttrField] != "dde-connection-decl" {
		t.Errorf("stored %+v", stored.Blocks)
	}
	if w := warningOf(doc, gofastcore.WarnInputActiveContent); w == nil || w.Message != "2 DDE connections, which ask another program for data; none of it is run" {
		t.Errorf("active %+v", w)
	}
	if hasWarning(doc, gofastcore.WarnInputExternalReference) {
		t.Error("a DDE connection counted as an outside reference")
	}
	sheet := bodyDoc(t, "application/vnd.oasis.opendocument.spreadsheet", "", `<office:spreadsheet><table:table table:name="S"><table:table-row>`+cell("1")+`</table:table-row></table:table>`+
		`<table:dde-links><table:dde-link><office:dde-source office:dde-application="soffice" office:dde-topic="x.ods" office:dde-item="A1"/><table:table/></table:dde-link></table:dde-links></office:spreadsheet>`)
	sdoc := extract(t, sheet, nil)
	if w := warningOf(sdoc, gofastcore.WarnInputActiveContent); w == nil || !strings.HasPrefix(w.Message, "1 DDE connection,") {
		t.Errorf("sheet: active %+v", w)
	}
	if st := sdoc.Parts[len(sdoc.Parts)-1]; st.Kind != gofastcore.PartStored || len(st.Blocks) != 1 || st.Blocks[0].Text != "application: soffice\ntopic: x.ods\nitem: A1" {
		t.Errorf("sheet: stored %+v", st.Blocks)
	}
}

// TestTableCellLinks: with Options.Spans, a cell of a text document's
// table that holds a link says where it links to in Table.Cells, as a
// sheet's cell does (and go-fast-rtf's tables), once for each copy of a
// repeated cell.
func TestTableCellLinks(t *testing.T) {
	data := textDoc(t, "", `<table:table table:name="T"><table:table-row>`+cell("Plain")+
		`<table:table-cell table:number-columns-repeated="2"><text:p>See <text:a xlink:href="https://example.org/a">a</text:a> and <text:a xlink:href="https://example.org/b">b</text:a></text:p></table:table-cell>`+
		`</table:table-row></table:table>`)
	b := body(t, extract(t, data, &gofastcore.Options{Spans: true}))
	want := []gofastcore.CellDetail{{Row: 0, Col: 1, Href: "https://example.org/a"}, {Row: 0, Col: 2, Href: "https://example.org/a"}}
	if len(b) != 1 || b[0].Table == nil || len(b[0].Table.Cells) != 2 || b[0].Table.Cells[0] != want[0] || b[0].Table.Cells[1] != want[1] {
		t.Errorf("cells %+v", b[0].Table)
	}
	if b := body(t, extract(t, data, nil)); b[0].Table.Cells != nil {
		t.Errorf("without spans: %+v", b[0].Table.Cells)
	}
}

// TestSheetOrder: a sheet's blocks follow their cells, as go-fast-ooxml
// orders them (core's rules 8 and 9): a note on a cell of a table follows
// that table, before the next table; a note outside every table, and a
// drop-down list, stand at their cell; a shape anchored to a cell stands
// there, after the notes, and is not part of the cell's text; a table
// that floats over the sheet (table:shapes) comes last.
func TestSheetOrder(t *testing.T) {
	body := `<office:spreadsheet><table:content-validations><table:content-validation table:name="v" table:condition="of:cell-content-is-in-list(&quot;x&quot;;&quot;y&quot;)"/></table:content-validations>` +
		`<table:table table:name="S"><table:shapes><draw:frame draw:name="Page"><draw:text-box><text:p>On the page</text:p></draw:text-box></draw:frame></table:shapes>` +
		`<table:table-row>` + cell("A1") + `<table:table-cell><office:annotation><text:p>On A1's table</text:p></office:annotation><text:p>B1</text:p></table:table-cell></table:table-row>` +
		`<table:table-row>` + cell("A2") + cell("B2") + `</table:table-row>` +
		`<table:table-row><table:table-cell/><table:table-cell/><table:table-cell table:content-validation-name="v"><office:annotation><text:p>Alone</text:p></office:annotation>` +
		`<draw:frame draw:name="Box"><draw:text-box><text:p>In a box</text:p></draw:text-box></draw:frame></table:table-cell></table:table-row>` +
		`<table:table-row>` + cell("A4") + `</table:table-row>` +
		`</table:table></office:spreadsheet>`
	b := extract(t, bodyDoc(t, sheetMIME, "", body), nil).Parts[0].Blocks
	check(t, b, "table |A1|B1 |A2|B2\nnote On A1's table\nnote Alone\nnote x/y\nparagraph In a box\ntable |A4\nparagraph On the page")
	for i, want := range []string{"A1:B2", "B1", "C3", "C3", "C3", "A4", ""} {
		if b[i].Loc.Range != want {
			t.Errorf("block %d range %q, want %q", i, b[i].Loc.Range, want)
		}
	}
}

// TestFlatMacros: a flat file keeps its Basic libraries in
// office:scripts; each module's code is read into the stored part, a
// library linked from another file is counted and not read, and an
// empty office:scripts, as LibreOffice writes in every flat file, counts
// nothing.
func TestFlatMacros(t *testing.T) {
	flat := func(scripts string) []byte {
		return []byte(`<office:document` + namespaces + ` xmlns:ooo="http://openoffice.org/2004/office" office:mimetype="application/vnd.oasis.opendocument.text">` +
			scripts + `<office:body><office:text><text:p>Body</text:p></office:text></office:body></office:document>`)
	}
	doc := extract(t, flat(`<office:scripts><office:script script:language="ooo:Basic" xmlns:script="urn:oasis:names:tc:opendocument:xmlns:script:1.0"><ooo:libraries>`+
		`<ooo:library-embedded ooo:name="Standard"><ooo:module ooo:name="Main"><ooo:source-code>Sub Main
End Sub</ooo:source-code></ooo:module></ooo:library-embedded><ooo:library-linked ooo:name="Tools" xlink:href="file:///lib.xlb"/>`+
		`</ooo:libraries></office:script></office:scripts>`), nil)
	if w := warningOf(doc, gofastcore.WarnInputActiveContent); w == nil || w.Message != "1 linked macro library, 1 macro module (read as text into the stored part); none of it is run" {
		t.Errorf("active %+v", w)
	}
	stored := doc.Parts[len(doc.Parts)-1]
	if stored.Kind != gofastcore.PartStored || len(stored.Blocks) != 1 || stored.Blocks[0].Text != "Sub Main\nEnd Sub" || stored.Blocks[0].Attrs["library"] != "Standard" {
		t.Errorf("stored %+v", stored.Blocks)
	}
	empty := extract(t, flat(`<office:scripts><office:script script:language="ooo:Basic" xmlns:script="urn:oasis:names:tc:opendocument:xmlns:script:1.0"><ooo:libraries/></office:script></office:scripts>`), nil)
	if hasWarning(empty, gofastcore.WarnInputActiveContent) {
		t.Error("an empty office:scripts counted")
	}
}
