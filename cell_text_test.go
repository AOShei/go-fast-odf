package gofastodf

import (
	"reflect"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// A sheet cell's text keeps the white space that text:s, text:tab and
// text:line-break state at its ends (D21): it is what the cell holds.
// Ordinary spaces at the ends collapse away, as OpenDocument says: at the
// start of a paragraph, and after the last stated white space; between
// text and a stated space one is kept. A cell of stated white space alone is a cell. A table in a
// text document, a comment and a shape's text keep the rule for blocks.
func TestSheetCellStatedSpace(t *testing.T) {
	p := func(s string) string { return `<text:p>` + s + `</text:p>` }
	tc := func(ps ...string) string {
		return `<table:table-cell>` + strings.Join(ps, "") + `</table:table-cell>`
	}
	body := `<office:spreadsheet><table:table table:name="Ends">` +
		`<table:table-row>` + tc(p(`<text:s text:c="2"/>au bord<text:s text:c="2"/>`)) + tc(p(`  au bord  `)) + tc(p(`<text:s/>`)) +
		tc(p(`<text:tab/>x<text:line-break/>`)) + tc(p(`a <text:s/>`)) + tc(p(`x<text:s/> `)) + `</table:table-row>` +
		`<table:table-row>` + tc(p(`<text:s/>one`), p(`two<text:s/>`)) + tc(p(` <text:s/>b`)) +
		`<table:table-cell><office:annotation><dc:creator>A</dc:creator>` + p(`<text:s/>note<text:s/>`) + `</office:annotation>` + p(`<text:s/>c`) + `</table:table-cell>` +
		tc(p(`<text:span><text:s/>d</text:span>`)) + `</table:table-row>` +
		`</table:table></office:spreadsheet>`
	doc := extract(t, bodyDoc(t, sheetMIME, "", body), nil)
	var table *gofastcore.Table
	var notes []string
	for i := range doc.Parts[0].Blocks {
		b := &doc.Parts[0].Blocks[i]
		switch {
		case b.Table != nil:
			table = b.Table
		case b.Kind == gofastcore.KindNote:
			notes = append(notes, b.Text)
		}
	}
	if table == nil {
		t.Fatalf("no table: %+v", doc.Parts[0].Blocks)
	}
	want := [][]string{
		{"  au bord  ", "au bord", " ", "\tx\n", "a  ", "x "},
		{" one\ntwo ", " b", " c", " d", "", ""},
	}
	if !reflect.DeepEqual(table.Rows, want) {
		t.Errorf("cells:\n%q\nwant\n%q", table.Rows, want)
	}
	if !reflect.DeepEqual(notes, []string{"note"}) {
		t.Errorf("notes %q", notes)
	}

	// A table of a text document: its cells are a table's, trimmed.
	text := extract(t, bodyDoc(t, textMIME, "", `<office:text><table:table table:name="T"><table:table-row>`+
		tc(p(`<text:s text:c="2"/>au bord<text:s/>`))+`</table:table-row></table:table></office:text>`), nil)
	for _, b := range text.Parts[0].Blocks {
		if b.Table != nil && !reflect.DeepEqual(b.Table.Rows, [][]string{{"au bord"}}) {
			t.Errorf("text table %q", b.Table.Rows)
		}
	}
}
