package gofastodf

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// Every block of a text document records its location: the bytes of its element
// in content.xml (the body's Part.Path) or in styles.xml (Loc.Path, a
// header's paragraph); a table's rows each theirs; a footnote its
// text:note. In a flat file the places are in the file itself.
func TestTextPlaces(t *testing.T) {
	body := `<text:h text:outline-level="1">Title</text:h>` +
		`<text:p>Body<text:note text:note-class="footnote"><text:note-citation>1</text:note-citation><text:note-body><text:p>A note.</text:p></text:note-body></text:note>.</text:p>` +
		`<table:table table:name="T"><table:table-column/><table:table-row><table:table-cell><text:p>A1</text:p></table:table-cell></table:table-row>` +
		`<table:table-row><table:table-cell><text:p>A2</text:p></table:table-cell></table:table-row></table:table>`
	master := `<style:master-page style:name="Standard"><style:header><text:p>Head</text:p></style:header></style:master-page>`
	contentXML, stylesData := content("", body), stylesXML("", "", master)
	data := textDoc(t, "", body, member{name: "styles.xml", data: stylesData})
	doc := extract(t, data, nil)
	part := doc.Parts[0]
	if part.Path != "content.xml" {
		t.Fatalf("part path %q", part.Path)
	}
	in := func(l gofastcore.Location) string {
		src := contentXML
		switch l.Path {
		case "":
		case "styles.xml":
			src = stylesData
		default:
			return "member " + l.Path
		}
		if l.Offset < 0 || l.Offset+l.Length > int64(len(src)) {
			return "out of range"
		}
		return src[l.Offset : l.Offset+l.Length]
	}
	check := func(blocks []gofastcore.Block, in func(gofastcore.Location) string) {
		t.Helper()
		want := map[string]string{
			"Title":   `<text:h text:outline-level="1">Title</text:h>`,
			"Body.":   `<text:p>Body<text:note`,
			"A note.": `<text:note text:note-class="footnote">`,
			"Head":    `<text:p>Head</text:p>`,
		}
		for _, b := range blocks {
			if b.Kind == gofastcore.KindTable {
				got := in(b.Loc)
				if !strings.HasPrefix(got, `<table:table table:name="T">`) || !strings.HasSuffix(got, `</table:table>`) || len(b.Table.RowLocs) != 2 {
					t.Errorf("table at %q, rows %+v", got, b.Table.RowLocs)
					continue
				}
				for i, l := range b.Table.RowLocs {
					if got := in(l); !strings.HasPrefix(got, "<table:table-row>") || !strings.HasSuffix(got, "</table:table-row>") || !strings.Contains(got, []string{"A1", "A2"}[i]) {
						t.Errorf("row %d at %q", i, got)
					}
				}
				continue
			}
			w, ok := want[b.Text]
			if !ok {
				t.Errorf("block %q not expected", b.Text)
				continue
			}
			if got := in(b.Loc); !strings.HasPrefix(got, w) {
				t.Errorf("%q at %q, want it to begin %q", b.Text, got, w)
			}
			delete(want, b.Text)
		}
		if len(want) > 0 {
			t.Errorf("not found: %v", want)
		}
	}
	check(part.Blocks, in)
	for _, b := range part.Blocks {
		if b.Text == "Head" && b.Loc.Path != "styles.xml" {
			t.Errorf("the header's place names %q", b.Loc.Path)
		}
	}

	// The same as a flat file: places in the file, none naming a stream.
	flat := []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document` + namespaces + ` office:version="1.3" office:mimetype="` + textMIME + `">` +
		`<office:master-styles>` + master + `</office:master-styles><office:body><office:text>` + body + `</office:text></office:body></office:document>`)
	fdoc, err := Extract(context.Background(), bytes.NewReader(flat), int64(len(flat)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if fdoc.Parts[0].Path != "" {
		t.Errorf("flat part path %q", fdoc.Parts[0].Path)
	}
	check(fdoc.Parts[0].Blocks, func(l gofastcore.Location) string {
		if l.Path != "" {
			return "member " + l.Path
		}
		if l.Offset < 0 || l.Offset+l.Length > int64(len(flat)) {
			return "out of range"
		}
		return string(flat[l.Offset : l.Offset+l.Length])
	})
}
