package gofastodf

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// The elements the stored part is read from, each written once, so that a
// test can find the bytes a block's place should give.
const (
	slUserDefined = `<meta:user-defined meta:name="Client">Acme</meta:user-defined>`
	slModule      = `<script:module xmlns:script="http://openoffice.org/2000/script" script:name="Module1" script:language="StarBasic">Sub Main
End Sub
</script:module>`
	slFlatModule = `<ooo:module ooo:name="Main"><ooo:source-code>Sub Flat
End Sub</ooo:source-code></ooo:module>`
	slScript    = `<text:script xmlns:script="urn:oasis:names:tc:opendocument:xmlns:script:1.0" script:language="JavaScript">alert(1)</text:script>`
	slUserField = `<text:user-field-decl office:value-type="string" text:name="Ref" office:string-value="R-7"/>`
	slControl   = `<form:text form:id="c1" form:name="Loose" form:current-value="Cy"><form:properties><form:property form:property-name="x" office:value-type="string" office:string-value="y"/></form:properties></form:text>`
	slNamed     = `<table:named-range table:name="People" table:cell-range-address="$S.$A$1:.$A$2"/>`
	slDBRange   = `<table:database-range table:name="DB" table:target-range-address="S.A1:S.A2"><table:filter><table:filter-condition table:field-number="0" table:value="v" table:operator="="/></table:filter></table:database-range>`
)

// slScripts is an office:scripts holding a Basic library, as a flat file
// keeps it.
const slScripts = `<office:scripts><office:script script:language="ooo:Basic" xmlns:script="urn:oasis:names:tc:opendocument:xmlns:script:1.0"><ooo:libraries>` +
	`<ooo:library-embedded ooo:name="Standard">` + slFlatModule + `</ooo:library-embedded></ooo:libraries></office:script></office:scripts>`

// slTextBody holds a script, a declared user field and a form control no
// draw:control places: each read into the stored part.
const slTextBody = `<office:forms><form:form form:name="F">` + slControl + `</form:form></office:forms>` +
	`<text:user-field-decls>` + slUserField + `</text:user-field-decls>` +
	`<text:p>Body` + slScript + `</text:p>`

// slSheetBody holds a named range and a database range, with what the
// latter holds, read into the stored part.
const slSheetBody = `<office:spreadsheet><table:table table:name="S"><table:table-row><table:table-cell><text:p>a</text:p></table:table-cell></table:table-row>` +
	`<table:table-row><table:table-cell><text:p>b</text:p></table:table-cell></table:table-row></table:table>` +
	`<table:named-expressions>` + slNamed + `</table:named-expressions>` +
	`<table:database-ranges>` + slDBRange + `</table:database-ranges></office:spreadsheet>`

// TestStoredLocations: every block of the stored part records its
// location, as the other blocks do: the bytes of its element, in the
// member named (meta.xml, content.xml, a Basic module's own member) in a
// package, in the file itself in a flat file.
func TestStoredLocations(t *testing.T) {
	meta := member{name: "meta.xml", data: metaXML(slUserDefined)}
	basic := member{name: "Basic/Standard/Module1.xml", data: `<?xml version="1.0" encoding="UTF-8"?>` + slModule}
	cases := []struct {
		name string
		data []byte
		want map[string]string // element by block text
		flat bool
	}{
		{name: "odt", data: bodyDoc(t, textMIME, "", `<office:text>`+slTextBody+`</office:text>`, meta, basic), want: map[string]string{
			"Acme": slUserDefined, "Sub Main\nEnd Sub": slModule, "alert(1)": slScript, "Ref: R-7": slUserField, "Cy": slControl}},
		{name: "ods", data: bodyDoc(t, sheetMIME, "", slSheetBody, meta), want: map[string]string{
			"Acme": slUserDefined, "People: $S.$A$1:.$A$2": slNamed, "DB: S.A1:S.A2": slDBRange}},
		{name: "fodt", flat: true, data: []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document` + namespaces +
			` xmlns:ooo="http://openoffice.org/2004/office" office:version="1.3" office:mimetype="` + textMIME + `">` +
			`<office:meta>` + slUserDefined + `</office:meta>` + slScripts +
			`<office:body><office:text>` + slTextBody + `</office:text></office:body></office:document>`), want: map[string]string{
			"Acme": slUserDefined, "Sub Flat\nEnd Sub": slFlatModule, "alert(1)": slScript, "Ref: R-7": slUserField, "Cy": slControl}},
		{name: "fods", flat: true, data: []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document` + namespaces +
			` office:version="1.3" office:mimetype="` + sheetMIME + `">` +
			`<office:meta>` + slUserDefined + `</office:meta><office:body>` + slSheetBody + `</office:body></office:document>`), want: map[string]string{
			"Acme": slUserDefined, "People: $S.$A$1:.$A$2": slNamed, "DB: S.A1:S.A2": slDBRange}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := extract(t, c.data, nil)
			stored := doc.Parts[len(doc.Parts)-1]
			if stored.Kind != gofastcore.PartStored {
				t.Fatal("no stored part")
			}
			seen := map[string]bool{}
			for _, b := range stored.Blocks {
				want, ok := c.want[b.Text]
				if !ok {
					t.Errorf("stored block %q not expected", b.Text)
					continue
				}
				seen[b.Text] = true
				if c.flat != (b.Loc.Path == "") {
					t.Errorf("%q: path %q in a flat file %v", b.Text, b.Loc.Path, c.flat)
				}
				src := c.data
				if !c.flat {
					src = memberOf(t, c.data, b.Loc.Path)
				}
				if end := b.Loc.Offset + b.Loc.Length; b.Loc.Length == 0 || end > int64(len(src)) || string(src[b.Loc.Offset:end]) != want {
					t.Errorf("%q: place %+v, want the bytes of %s", b.Text, b.Loc, want)
				}
			}
			if len(seen) != len(c.want) {
				t.Errorf("stored blocks %v, want %d", seen, len(c.want))
			}
			// No block of any part is without a place.
			for _, p := range doc.Parts {
				for _, b := range p.Blocks {
					if b.Loc == (gofastcore.Location{}) {
						t.Errorf("part %d (%s): %s %q has no place", p.Number, p.Kind, b.Kind, b.Text)
					}
				}
			}
		})
	}
}

// memberOf is the content of a member of a package.
func memberOf(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			b, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
	}
	t.Fatalf("no member %q", name)
	return nil
}
