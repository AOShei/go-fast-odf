package gofastodf

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestDeepNesting: a paragraph nested in 600 spans, deeper than the
// scanner's bound on nesting (512 elements). The spans past the bound are
// read as elements, their end tags counted and not matched, and counted
// in the scanner's limit.exceeded; the reader reads spans inside one
// another as such to its own bound of 512 levels and the span past it,
// with all it holds, as its text, said in a limit.exceeded of its own
// (TestDeepContainers); the paragraphs after it are read. Before, the
// stream failed there (part.failed) and everything after it was lost. In
// a package (.odt) and in a flat file (.fodt), whose one XML document
// holds the body at the same depth.
func TestDeepNesting(t *testing.T) {
	const spans = 600
	paras := `<text:p>Before</text:p><text:p>` + strings.Repeat(`<text:span>`, spans) + `Deep` + strings.Repeat(`</text:span>`, spans) +
		`</text:p><text:p>After</text:p><text:h text:outline-level="1">Heading after</text:h>`
	flat := []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document` + namespaces + ` office:version="1.3" office:mimetype="application/vnd.oasis.opendocument.text">` +
		`<office:body><office:text>` + paras + `</office:text></office:body></office:document>`)
	// office:document-content (or office:document), office:body,
	// office:text and text:p are four levels: 508 spans are on the
	// scanner's stack, the other 92 past it.
	const flattened = spans - (512 - 4)
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"odt", textDoc(t, "", paras)},
		{"fodt", flat},
	} {
		doc := extract(t, c.data, nil)
		var got []string
		for _, b := range body(t, doc) {
			got = append(got, b.Kind.String()+" "+b.Text)
		}
		if want := []string{"paragraph Before", "paragraph Deep", "paragraph After", "heading Heading after"}; strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s: blocks %q, want %q", c.name, got, want)
		}
		var limits []gofastcore.Warning
		for _, w := range doc.AllWarnings() {
			switch w.Code {
			case gofastcore.WarnPartFailed:
				t.Errorf("%s: %s %q", c.name, w.Code, w.Message)
			case gofastcore.WarnLimitExceeded:
				limits = append(limits, w)
			}
		}
		// The reader's levels: the body's content (1), the paragraph's
		// (2), and a span's for each: the 511th span is read as text.
		want := []string{"bounds of the XML scanner reached: 92 elements nested too deep read without their end tags matched to their start tags",
			"elements nested deeper than the 512 levels of tables, lists, sections, frames, notes, comments and spans the reader follows were each read, with all they hold, as the text of their paragraphs, " +
				"without the tables, lists, frames, notes and comments in them, their pictures and embedded objects, or the formatting, links and hidden text of their runs (1 elements)"}
		if flattened != 92 || len(limits) != 2 || limits[0].Message != want[0] || limits[1].Message != want[1] ||
			limits[0].Severity != gofastcore.SeverityError || limits[1].Severity != gofastcore.SeverityError {
			t.Errorf("%s: limit.exceeded %+v, want two at error: %q", c.name, limits, want)
		}
	}
}

// TestNestingAtTheBound: a paragraph nested in spans up to the bound and
// no deeper reads whole, with no warning.
func TestNestingAtTheBound(t *testing.T) {
	const spans = 512 - 4
	paras := `<text:p>` + strings.Repeat(`<text:span>`, spans) + `Deep` + strings.Repeat(`</text:span>`, spans) + `</text:p><text:p>After</text:p>`
	doc := extract(t, textDoc(t, "", paras), nil)
	if b := body(t, doc); len(b) != 2 || b[0].Text != "Deep" || b[1].Text != "After" {
		t.Errorf("blocks %+v", b)
	}
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnLimitExceeded || w.Code == gofastcore.WarnPartFailed {
			t.Errorf("%s %q", w.Code, w.Message)
		}
	}
}
