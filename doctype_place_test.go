package gofastodf

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// A document type declaration out of place (inside the root element, or
// a second one before it) is passed over by go-fast-core's scanner
// (v0.6.4), and the stream is read on after it: nothing it declares is
// read, a reference to an entity it declares is kept as written, and the
// document says so in its one input.repaired warning, in core's words for
// one with an internal subset (xmlscan.InternalSubsetMessage) and with
// what it breaks of the rules of XML (a declaration out of place, a
// reference to an entity not declared). Up to v0.6.3 the scanner stopped
// there (xmlscan.ErrDTD) and the rest of the stream was lost (part.failed).
// A stream read twice (styles.xml; the one document of a flat file) counts
// its declarations once.
func TestDoctypeOutOfPlace(t *testing.T) {
	const subset = `<!DOCTYPE x [<!ENTITY e "Expanded">]>`
	const noSubset = `<!DOCTYPE x SYSTEM "x.dtd">`
	paras := func(decl string) string {
		return `<text:p>Before</text:p>` + decl + `<text:p>After &e;</text:p>`
	}
	flat := func(decl string) []byte {
		return []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document` + namespaces + ` office:version="1.3" office:mimetype="application/vnd.oasis.opendocument.text">` +
			`<office:styles>` + decl + `<style:style style:name="S" style:family="paragraph"/></office:styles>` +
			`<office:body><office:text>` + paras(decl) + `</office:text></office:body></office:document>`)
	}
	secondInProlog := strings.Replace(content("", paras("")), "<office:document-content",
		`<!DOCTYPE office:document-content SYSTEM "office.dtd">`+subset+`<office:document-content`, 1)
	inStyles := member{name: "styles.xml", data: stylesXML(subset+`<style:style style:name="S" style:family="paragraph"/>`, "", "")}
	// The rules broken, as core words them: each declaration out of
	// place, and the reference to the entity it declared.
	malformed := map[int]string{
		1: `2 places break the rules of XML, read as written: 1 document type declaration out of place or not written "<!DOCTYPE", 1 reference to an entity that is not declared`,
		2: `3 places break the rules of XML, read as written: 2 document type declarations out of place or not written "<!DOCTYPE", 1 reference to an entity that is not declared`,
	}
	for _, c := range []struct {
		name     string
		data     []byte
		subsets  int
		doctypes int
	}{
		{"subset inside the root", textDoc(t, "", paras(subset)), 1, 1},
		{"no subset inside the root", textDoc(t, "", paras(noSubset)), 0, 1},
		{"second in the prolog", pkg(t, textMIME, member{name: "content.xml", data: secondInProlog}), 1, 1},
		{"in styles.xml, read twice, and in content.xml", textDoc(t, "", paras(subset), inStyles), 2, 2},
		{"flat file, its streams one document", flat(subset), 2, 2},
	} {
		doc := extract(t, c.data, nil)
		var got []string
		for _, b := range body(t, doc) {
			got = append(got, b.Kind.String()+" "+b.Text)
		}
		if want := "paragraph Before|paragraph After &e;"; strings.Join(got, "|") != want {
			t.Errorf("%s: blocks %q, want %q", c.name, got, want)
		}
		if w := warningOf(doc, gofastcore.WarnPartFailed); w != nil {
			t.Errorf("%s: %s %q", c.name, w.Code, w.Message)
		}
		var want []string
		if msg := xmlscan.InternalSubsetMessage(c.subsets); msg != "" {
			want = append(want, msg)
		}
		want = append(want, malformed[c.doctypes])
		if msgs, sevs := repairedOf(doc); len(msgs) != 1 || msgs[0] != strings.Join(want, "; ") || sevs[0] != gofastcore.SeverityWarning {
			t.Errorf("%s: input.repaired %q %v,\nwant %q", c.name, msgs, sevs, strings.Join(want, "; "))
		}
	}
}
