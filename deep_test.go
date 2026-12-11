package gofastodf

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
)

// limitMessages returns the messages of the document's limit.exceeded
// warnings, on the document and its parts, in order.
func limitMessages(doc *gofastcore.Document) []string {
	var out []string
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnLimitExceeded {
			out = append(out, w.Message)
		}
	}
	return out
}

// allText is the text of every block of every part, the cells of tables
// included, one after another.
func allText(doc *gofastcore.Document) string {
	var sb strings.Builder
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			sb.WriteString(b.Text + "\n")
			if b.Table != nil {
				for _, row := range b.Table.Rows {
					for _, c := range row {
						sb.WriteString(c + "\n")
					}
				}
			}
		}
	}
	return sb.String()
}

// inOrder reports the first of words not found in text after the one
// before it, or "".
func inOrder(text string, words []string) string {
	at := 0
	for _, w := range words {
		i := strings.Index(text[at:], w)
		if i < 0 {
			return w
		}
		at += i + len(w)
	}
	return ""
}

const nestingLimit = "elements nested deeper than the 512 levels of tables, lists, sections, frames, notes, comments and spans the reader follows were each read, with all they hold, as the text of their paragraphs, " +
	"without the tables, lists, frames, notes and comments in them, their pictures and embedded objects, or the formatting, links and hidden text of their runs"

// TestDeepContainers: tables, sections, lists, frames, groups of rows and
// formulas nested deeper than the scanner's bound (512 elements), in a
// text document, a spreadsheet and a presentation. The text of every
// level is read, in order: the reader follows them as such to 512 levels
// and reads what is nested deeper as the text of its paragraphs, said in
// a limit.exceeded with a count; the scanner says how many elements it
// gave past its bound. Before, the paragraphs past the scanner's bound
// were passed over, their text lost.
func TestDeepContainers(t *testing.T) {
	// levels nests open and close n times around inner, %d in them the
	// level, and returns the words in order: those of the paragraphs of
	// each level, before and after inner.
	word := regexp.MustCompile(`>([A-Z][a-z]+[0-9]+)<`)
	levels := func(open, inner, close string, n int) (string, []string) {
		var b strings.Builder
		var want []string
		for i := range n {
			o := strings.ReplaceAll(open, "%d", fmt.Sprint(i))
			b.WriteString(o)
			for _, m := range word.FindAllStringSubmatch(o, -1) {
				want = append(want, m[1])
			}
		}
		b.WriteString(inner)
		want = append(want, "Inmost words")
		for i := n - 1; i >= 0; i-- {
			c := strings.ReplaceAll(close, "%d", fmt.Sprint(i))
			b.WriteString(c)
			for _, m := range word.FindAllStringSubmatch(c, -1) {
				want = append(want, m[1])
			}
		}
		return b.String(), want
	}
	p := `<text:p>Inmost <text:span>words</text:span></text:p>`
	type tc struct {
		name, mime string
		body       string
		want       []string
		flat       bool // whether the reader reads elements past its bound as text
	}
	var cases []tc
	add := func(name, mime, wrapOpen, wrapClose, open, inner, close string, n int, flat bool) {
		b, want := levels(open, inner, close, n)
		cases = append(cases, tc{name, mime, wrapOpen + b + wrapClose, want, flat})
	}
	text := func(name, open, close string, n int, flat bool) {
		add(name, textMIME, `<office:text><text:p>Before</text:p>`, `<text:p>After</text:p></office:text>`, open, p, close, n, flat)
	}
	text("tables", `<table:table><table:table-column/><table:table-row><table:table-cell><text:p>Level%d</text:p>`, `</table:table-cell><table:table-cell><text:p>Side%d</text:p></table:table-cell></table:table-row></table:table>`, 300, true)
	text("row groups", `<table:table-row-group>`, `</table:table-row-group>`, 600, true)
	text("sections", `<text:section><text:p>Level%d</text:p>`, `</text:section>`, 600, true)
	text("lists", `<text:list><text:list-item><text:p>Level%d</text:p>`, `</text:list-item></text:list>`, 300, false)
	text("frames", `<text:p>Level%d<draw:frame><draw:text-box>`, `</draw:text-box></draw:frame></text:p>`, 300, true)
	text("notes", `<text:p>Level%d<text:note><text:note-body>`, `</text:note-body></text:note></text:p>`, 300, true)
	text("formula", `<text:p><draw:frame><draw:object><math:math>`+strings.Repeat(`<math:mrow>`, 600)+`<math:mi>x</math:mi><math:mn>2</math:mn>`+strings.Repeat(`</math:mrow>`, 600)+
		`</math:math></draw:object></draw:frame></text:p>`, ``, 1, false)
	// Row groups hold rows, whose paragraphs are the cells'.
	cases[1].body = strings.Replace(cases[1].body, p, `<table:table-row><table:table-cell>`+p+`</table:table-cell></table:table-row>`, 1)
	cases[1].body = strings.Replace(cases[1].body, `<table:table-row-group>`, `<table:table><table:table-column/><table:table-row-group>`, 1)
	cases[1].body = strings.Replace(cases[1].body, `<text:p>After</text:p>`, `</table:table><text:p>After</text:p>`, 1)
	cases[6].want = []string{"Before", "x2", "After"}
	add("sheet row groups", sheetMIME, `<office:spreadsheet><table:table table:name="S"><table:table-column/>`, `<table:table-row><table:table-cell><text:p>After</text:p></table:table-cell></table:table-row></table:table></office:spreadsheet>`,
		`<table:table-row-group><table:table-row><table:table-cell><text:p>Level%d</text:p></table:table-cell></table:table-row>`, `<table:table-row><table:table-cell>`+p+`</table:table-cell></table:table-row>`, `</table:table-row-group>`, 600, true)
	add("slide groups", slideMIME, `<office:presentation><draw:page draw:name="One"><draw:frame><draw:text-box><text:p>Before</text:p></draw:text-box></draw:frame>`, `</draw:page></office:presentation>`,
		`<draw:g><draw:frame><draw:text-box><text:p>Level%d</text:p></draw:text-box></draw:frame>`, `<draw:frame><draw:text-box>`+p+`</draw:text-box></draw:frame>`, `</draw:g>`, 600, true)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.name == "formula" {
				// The formula is in a flat file, where the object's
				// MathML is in content.xml.
				data := []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document` + namespaces + ` office:version="1.3" office:mimetype="` + textMIME + `"><office:body>` + c.body + `</office:body></office:document>`)
				doc := extract(t, data, nil)
				if w := inOrder(allText(doc), c.want); w != "" {
					t.Errorf("%q not read in order: %q", w, allText(doc))
				}
				msgs := strings.Join(limitMessages(doc), "|")
				if !strings.Contains(msgs, "bounds of the XML scanner reached: ") ||
					!strings.Contains(msgs, "elements of a formula nested deeper than 512 in it were each read, with all they hold, as their text, without their structure (1 elements)") {
					t.Errorf("limit.exceeded %q", msgs)
				}
				return
			}
			doc := extract(t, bodyDoc(t, c.mime, "", c.body), nil)
			text := allText(doc)
			if w := inOrder(text, c.want); w != "" {
				i := strings.Index(text, "Level500")
				t.Errorf("%q not read in order: %.300q", w, text[max(i, 0):])
			}
			// The scanner's, then the reader's: what it read as text, an
			// element with all it holds for each (a table's cell past
			// the bound, each of a list's items) counted.
			msgs := limitMessages(doc)
			scanner := regexp.MustCompile(`^bounds of the XML scanner reached: [0-9]+ elements nested too deep read without their end tags matched to their start tags$`)
			nesting := regexp.MustCompile(`^` + regexp.QuoteMeta(nestingLimit) + ` \([1-9][0-9]* elements\)$`)
			if n := map[bool]int{false: 1, true: 2}[c.flat]; len(msgs) != n || !scanner.MatchString(msgs[0]) || c.flat && !nesting.MatchString(msgs[1]) {
				t.Errorf("limit.exceeded %q, want the scanner's and, if %v, the reader's", msgs, c.flat)
			}
		})
	}
}

// TestDeepHostile: a document nested about a million elements deep, in
// each of the ways the reader reads elements inside one another, is read
// in memory that does not grow with the depth and without the reader's
// recursion growing with it, which would end the process: its text is
// read, and each reading stays under a ceiling.
func TestDeepHostile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds documents of a million elements")
	}
	const elements = 1_000_000
	inner := `<text:p>Inmost</text:p>`
	cases := []struct {
		name, mime  string
		open, close string
		per         int
		wrapOpen    string
		wrapClose   string
		in          string
	}{
		{"tables", textMIME, `<table:table><table:table-row><table:table-cell>`, `</table:table-cell></table:table-row></table:table>`, 3, `<office:text>`, `</office:text>`, inner},
		{"sections", textMIME, `<text:section>`, `</text:section>`, 1, `<office:text>`, `</office:text>`, inner},
		{"lists", textMIME, `<text:list><text:list-item>`, `</text:list-item></text:list>`, 2, `<office:text>`, `</office:text>`, inner},
		{"spans", textMIME, `<text:span>`, `</text:span>`, 1, `<office:text><text:p>`, `</text:p></office:text>`, `Inmost`},
		{"frames", textMIME, `<text:p><draw:frame><draw:text-box>`, `</draw:text-box></draw:frame></text:p>`, 3, `<office:text>`, `</office:text>`, inner},
		{"unknown wrappers", textMIME, `<text:index-body>`, `</text:index-body>`, 1, `<office:text>`, `</office:text>`, inner},
		{"table row groups", textMIME, `<table:table-row-group>`, `</table:table-row-group>`, 1, `<office:text><table:table>`, `</table:table></office:text>`, `<table:table-row><table:table-cell>` + inner + `</table:table-cell></table:table-row>`},
		{"sheet row groups", sheetMIME, `<table:table-row-group>`, `</table:table-row-group>`, 1, `<office:spreadsheet><table:table table:name="S">`, `</table:table></office:spreadsheet>`, `<table:table-row><table:table-cell>` + inner + `</table:table-cell></table:table-row>`},
		{"slide groups", slideMIME, `<draw:g>`, `</draw:g>`, 1, `<office:presentation><draw:page draw:name="One">`, `</draw:page></office:presentation>`, `<draw:frame><draw:text-box>` + inner + `</draw:text-box></draw:frame>`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			levels := elements / c.per
			data := bodyDoc(t, c.mime, "", c.wrapOpen+strings.Repeat(c.open, levels)+c.in+strings.Repeat(c.close, levels)+c.wrapClose)
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			var doc *gofastcore.Document
			done := make(chan struct{})
			go func() {
				defer close(done)
				doc = extract(t, data, nil)
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Minute):
				t.Fatalf("not read in 2 minutes")
			}
			runtime.ReadMemStats(&after)
			// All that the reading allocated, garbage too, bounds what it
			// held at once: under what keeping some 24 bytes for each
			// level open would take at these depths.
			const ceiling = 16 << 20
			alloc := after.TotalAlloc - before.TotalAlloc
			if alloc > ceiling {
				t.Errorf("reading it allocated %d MB", alloc>>20)
			}
			t.Logf("%d levels, %d KB compressed: %d MB allocated", levels, len(data)>>10, alloc>>20)
			if !strings.Contains(allText(doc), "Inmost") {
				t.Errorf("the text is not read: %q", limitMessages(doc))
			}
			if msgs := strings.Join(limitMessages(doc), "|"); !strings.Contains(msgs, "read without their end tags matched to their start tags") || !strings.Contains(msgs, nestingLimit) {
				t.Errorf("limit.exceeded %q", msgs)
			}
		})
	}
}
