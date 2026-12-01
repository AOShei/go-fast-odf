package gofastodf

import (
	"testing"

	"github.com/AOShei/go-fast-core"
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
