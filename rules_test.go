package gofastodf

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// countWarnings counts the warnings of a code on the document and its
// parts.
func countWarnings(doc *gofastcore.Document, code string) int {
	n := 0
	for _, w := range doc.AllWarnings() {
		if w.Code == code {
			n++
		}
	}
	return n
}

// TestSharedCodesOnce: a shared code is raised once for the document,
// with a count (core's rule). Control characters removed from the text
// and from the properties are one warning; streams that could not be
// read to their end are one warning naming each; a part with no text says
// so at info.
func TestSharedCodesOnce(t *testing.T) {
	data := textDoc(t, "", "<text:p>a\u0001b</text:p>",
		member{name: "meta.xml", data: metaXML("<dc:title>T\u0002itle</dc:title><dc:subject>S\u0003</dc:subject>")},
		member{name: "styles.xml", data: `<?xml version="1.0"?><office:document-styles` + namespaces + `><office:styles><style:style`})
	doc := extract(t, data, nil)
	if n := countWarnings(doc, gofastcore.WarnTextControlCharactersRemoved); n != 1 {
		t.Fatalf("%d control-character warnings, want 1", n)
	}
	if w := warningOf(doc, gofastcore.WarnTextControlCharactersRemoved); w.Message != "3 control characters with no meaning as text were removed from the text (1) and the document properties (2)" {
		t.Errorf("control characters: %q", w.Message)
	}
	if w := warningOf(doc, gofastcore.WarnInputStreamDamaged); w == nil || w.Message != "styles.xml could not be read to its end; what was read before is used" {
		t.Errorf("damaged: %+v", w)
	}
	empty := extract(t, textDoc(t, "", ""), nil)
	if w := warningOf(empty, gofastcore.WarnPartNoText); w == nil || w.Severity != gofastcore.SeverityInfo {
		t.Errorf("no text: %+v", w)
	}
}

// TestScannerCuts: attributes past the scanner's bound on one tag (6 on
// a paragraph, 8 on a style, which has its name and family too) are said
// as limit.exceeded with core's CutMessage, once for the document, though
// styles.xml is read more than once.
func TestScannerCuts(t *testing.T) {
	var attrs strings.Builder
	for i := range 1030 {
		fmt.Fprintf(&attrs, ` a%d="v"`, i)
	}
	data := textDoc(t, "", `<text:p`+attrs.String()+`>Wide</text:p><text:p>Narrow</text:p>`,
		member{name: "styles.xml", data: stylesXML(`<style:style style:name="S" style:family="paragraph"`+attrs.String()+`/>`, "", "")})
	doc := extract(t, data, nil)
	var got []string
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnLimitExceeded {
			got = append(got, w.Message)
		}
	}
	want := "bounds of the XML scanner reached: 14 attributes past the most kept of one tag not read"
	if len(got) != 1 || got[0] != want {
		t.Errorf("limit.exceeded %q, want %q", got, want)
	}
	if b := body(t, doc); len(b) != 2 || b[0].Text != "Wide" || b[1].Text != "Narrow" {
		t.Errorf("blocks %+v", b)
	}
}
