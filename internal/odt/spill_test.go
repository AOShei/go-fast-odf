package odt_test

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/png"
	"strings"
	"testing"

	gofastodf "github.com/go-fast-docs/go-fast-odf"
	"github.com/go-fast-docs/go-fast-odf/internal/odt"
)

const ns = ` xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"` +
	` xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"` +
	` xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"` +
	` xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"` +
	` xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"` +
	` xmlns:xlink="http://www.w3.org/1999/xlink"` +
	` xmlns:dc="http://purl.org/dc/elements/1.1/"` +
	` xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"` +
	` xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"`

// TestSpilledBodySame reads a text document with its body spilled in
// pieces of every length from 1 to 40 blocks (the reader's spill, which
// keeps a long body from being grown and copied as one array), and with
// no spill: the document must be the same, byte for byte in JSON. The
// body holds headings, paragraphs, nested lists, a section, a table, a
// frame in a paragraph, a note, a tracked deletion and a frame at block
// level, alone and in a section, whose picture is put before its text
// box's paragraphs once the box is read: a piece taken from the body
// while the box is read would put the picture at the wrong index of the
// next piece, or past its end. Headers and footers come before and after.
func TestSpilledBodySame(t *testing.T) {
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewGray(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	box := `<draw:frame draw:name="F" text:anchor-type="page" svg:width="2cm" svg:height="1cm"><draw:image xlink:href="Pictures/a.png"/>` +
		`<svg:desc>Picture</svg:desc><draw:text-box>` + strings.Repeat(`<text:p>Boxed</text:p>`, 5) + `</draw:text-box></draw:frame>`
	run := `<text:h text:outline-level="1">Heading</text:h><text:p>Paragraph<text:note text:note-class="footnote"><text:note-body><text:p>Note</text:p></text:note-body></text:note></text:p>` +
		`<text:list><text:list-item><text:p>One</text:p><text:list><text:list-item><text:p>Inner</text:p></text:list-item></text:list></text:list-item>` +
		`<text:list-item><text:p>Two</text:p></text:list-item></text:list>` + box +
		`<text:section text:name="S"><text:p>In section</text:p>` + box + `</text:section>` +
		`<table:table table:name="T"><table:table-row><table:table-cell><text:p>Cell</text:p></table:table-cell></table:table-row></table:table>` +
		`<text:p>Before<draw:frame draw:name="G"><draw:text-box><text:p>Inline</text:p></draw:text-box></draw:frame> after</text:p>`
	changes := `<text:tracked-changes><text:changed-region text:id="c1"><text:deletion><office:change-info><dc:creator>A</dc:creator></office:change-info>` +
		`<text:p>Deleted</text:p></text:deletion></text:changed-region></text:tracked-changes>`
	content := `<?xml version="1.0" encoding="UTF-8"?><office:document-content` + ns + ` office:version="1.3"><office:body><office:text>` +
		changes + strings.Repeat(run, 3) + `<text:p><text:change text:change-id="c1"/>End</text:p></office:text></office:body></office:document-content>`
	styles := `<?xml version="1.0" encoding="UTF-8"?><office:document-styles` + ns + ` office:version="1.3"><office:master-styles>` +
		`<style:master-page style:name="Standard"><style:header><text:p>Head</text:p></style:header><style:footer><text:p>Foot</text:p></style:footer></style:master-page>` +
		`</office:master-styles></office:document-styles>`
	data := zipOf(t, map[string]string{"content.xml": content, "styles.xml": styles, "Pictures/a.png": pic.String()})

	read := func(n int) string {
		defer odt.SetSpillLen(n)()
		doc, err := gofastodf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.Validate(); err != nil {
			t.Fatal(err)
		}
		out, err := doc.AppendJSON(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	want := read(1 << 30)
	if !strings.Contains(want, `"Picture"`) || !strings.Contains(want, `"Deleted"`) || !strings.Contains(want, `"Foot"`) {
		t.Fatalf("the document lacks what the test reads: %s", want)
	}
	for n := 1; n <= 40; n++ {
		if got := read(n); got != want {
			t.Fatalf("spilled every %d blocks:\n%s\nnot spilled:\n%s", n, got, want)
		}
	}
}

// zipOf builds a text document's package: mimetype first and stored, a
// manifest, then the members.
func zipOf(t *testing.T, members map[string]string) []byte {
	const mime = "application/vnd.oasis.opendocument.text"
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(mime))
	man := `<?xml version="1.0" encoding="UTF-8"?><manifest:manifest` + ns + ` manifest:version="1.3">` +
		`<manifest:file-entry manifest:full-path="/" manifest:media-type="` + mime + `"/>`
	for _, name := range []string{"content.xml", "styles.xml", "Pictures/a.png"} {
		man += `<manifest:file-entry manifest:full-path="` + name + `" manifest:media-type=""/>`
	}
	man += `</manifest:manifest>`
	all := map[string]string{"META-INF/manifest.xml": man}
	for k, v := range members {
		all[k] = v
	}
	for _, name := range []string{"META-INF/manifest.xml", "content.xml", "styles.xml", "Pictures/a.png"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(all[name]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
