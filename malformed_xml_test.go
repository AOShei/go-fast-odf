package gofastodf

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// repairedOf returns the messages and severities of the document's
// input.repaired warnings.
func repairedOf(doc *gofastcore.Document) (msgs []string, sevs []gofastcore.Severity) {
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnInputRepaired {
			msgs, sevs = append(msgs, w.Message), append(sevs, w.Severity)
		}
	}
	return msgs, sevs
}

// XML that breaks a rule of XML the scanner reads past is read as written
// and said with input.repaired at severity warning, once for the
// document, with go-fast-core's message (xmlscan's Malformed.Message):
// the counts of every stream read, summed, a stream read more than once
// (styles.xml) counted once.
func TestMalformedXMLIsSaid(t *testing.T) {
	styles := member{name: "styles.xml", data: stylesXML(`<!-- a -- b --><style:style style:name="S" style:family="paragraph"/>`, "", "")}
	broken := extract(t, textDoc(t, "", `<text:p>a & b</text:p><text:p text:style-name="S"text:id="x">c</text:p>`, styles), nil)
	want := `3 places break the rules of XML, read as written: 1 "&" that starts no reference, ` +
		`1 attribute with no white space before it, 1 comment holding "--"`
	if msgs, sevs := repairedOf(broken); len(msgs) != 1 || msgs[0] != want || sevs[0] != gofastcore.SeverityWarning {
		t.Errorf("input.repaired %q %v, want %q", msgs, sevs, want)
	}
	styles = member{name: "styles.xml", data: stylesXML(`<!-- a - b --><style:style style:name="S" style:family="paragraph"/>`, "", "")}
	well := extract(t, textDoc(t, "", `<text:p>a &amp; b</text:p><text:p text:style-name="S" text:id="x">c</text:p>`, styles), nil)
	if msgs, _ := repairedOf(well); len(msgs) != 0 {
		t.Errorf("well-formed: %q", msgs)
	}
	if got, want := body(t, broken), body(t, well); len(got) != len(want) || got[0].Text != "a & b" || got[0].Text != want[0].Text || got[1].Text != want[1].Text {
		t.Errorf("blocks %+v, want %+v", got, want)
	}
}

// A package cut short, whose members were found by their own headers,
// says both in its one input.repaired warning.
func TestMalformedXMLIsSaidOnce(t *testing.T) {
	data := textDoc(t, "", `<text:p>a & b</text:p>`)
	doc := extract(t, data[:len(data)-10], nil)
	msgs, sevs := repairedOf(doc)
	if len(msgs) != 1 || !strings.HasPrefix(msgs[0], "the archive's directory cannot be read") ||
		!strings.HasSuffix(msgs[0], `; 1 place breaks the rules of XML, read as written: 1 "&" that starts no reference`) ||
		sevs[0] != gofastcore.SeverityWarning {
		t.Errorf("input.repaired %q %v", msgs, sevs)
	}
}

// The rules go-fast-core counts besides (an attribute given twice in one
// tag, "]]>" in text, a namespace declaration Namespaces in XML does not
// allow) are said in the same way, the text read as written.
func TestMalformedXMLIsSaidMoreRules(t *testing.T) {
	doc := extract(t, textDoc(t, "", `<text:p text:id="a" text:id="b" xmlns:e="">x ]]> y</text:p>`), nil)
	want := `3 places break the rules of XML, read as written: 1 "]]>" in text, 1 attribute given twice in one tag, ` +
		`1 prefix not declared or namespace declaration not allowed`
	if msgs, sevs := repairedOf(doc); len(msgs) != 1 || msgs[0] != want || sevs[0] != gofastcore.SeverityWarning {
		t.Errorf("input.repaired %q %v, want %q", msgs, sevs, want)
	}
	if got := body(t, doc); len(got) != 1 || got[0].Text != "x ]]> y" {
		t.Errorf("blocks %+v", got)
	}
}

// An end tag's name is counted as its start tag's is (go-fast-core
// v0.6.2): an element whose name breaks a rule of names is two places
// where the file writes it. A comment left open at the end of a stream
// is read to the end before the stream fails, so what it holds is
// counted, however the stream comes in.
func TestMalformedXMLIsSaidEndTags(t *testing.T) {
	for _, c := range []struct{ body, want, text string }{
		{`<text:p>x<text:a:b>y</text:a:b></text:p>`, `2 places break the rules of XML, read as written: 2 names with a colon out of place`, "xy"},
		{`<text:p>x<a$b>y</a$b></text:p>`, `2 places break the rules of XML, read as written: 2 names holding characters names may not hold`, "xy"},
		{"<text:p>x</text:p><!-- open \x01", `1 place breaks the rules of XML, read as written: 1 character XML does not allow (a control character, U+FFFE or U+FFFF)`, "x"},
	} {
		doc := extract(t, textDoc(t, "", c.body), nil)
		if msgs, sevs := repairedOf(doc); len(msgs) != 1 || msgs[0] != c.want || sevs[0] != gofastcore.SeverityWarning {
			t.Errorf("%q: input.repaired %q %v, want %q", c.body, msgs, sevs, c.want)
		}
		if got := body(t, doc); len(got) != 1 || got[0].Text != c.text {
			t.Errorf("%q: blocks %+v", c.body, got)
		}
	}
}
