package gofastodf

import (
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// The elements the action tests read, each written once so that a
// block's place can be checked against its bytes.
const (
	atScript = ` xmlns:script="urn:oasis:names:tc:opendocument:xmlns:script:1.0"`

	atLink       = `<text:a xlink:href="vnd.sun.star.script:Standard.M.Go?language=Basic&amp;location=document">there</text:a>`
	atJSLink     = `<text:a xlink:href="javascript:alert(1)">js</text:a>`
	atFieldEvent = `<script:event-listener script:language="ooo:script" script:event-name="dom:click" xlink:href="vnd.sun.star.script:Standard.M.Run?language=Basic&amp;location=document"/>`
	atBareEvent  = `<script:event-listener script:language="ooo:StarBasic" script:event-name="dom:mouseover" script:macro-name="Standard.M.Over"/>`
	atTextBody   = `<office:text><text:p>Go ` + atLink + `</text:p><text:p>` + atJSLink + `</text:p>` +
		`<text:p><text:execute-macro text:name="Standard.M.Run"><office:event-listeners>` + atFieldEvent + `</office:event-listeners>Click</text:execute-macro></text:p>` +
		`<text:p>Bare` + atBareEvent + `</text:p></office:text>`

	atValidation = `<script:event-listener script:language="ooo:script" script:event-name="office:error" xlink:href="vnd.sun.star.script:Standard.M.Bad?language=Basic&amp;location=document"/>`
	atPress      = `<script:event-listener script:language="ooo:script" script:event-name="form:performaction" xlink:href="vnd.sun.star.script:Standard.M.Press?language=Basic&amp;location=document"/>`
	atURLButton  = `<form:button form:name="U" form:id="c2" form:label="Url" form:button-type="url" xlink:href="vnd.sun.star.script:Standard.M.Url?language=Basic&amp;location=document"/>`
	atSheetEvent = `<script:event-listener script:language="ooo:script" script:event-name="dom:focus" xlink:href="vnd.sun.star.script:Standard.M.Focus?language=Basic&amp;location=document"/>`
	atSheetBody  = `<office:spreadsheet><table:content-validations><table:content-validation table:name="v1" table:condition="of:cell-content() &gt; 0">` +
		`<table:error-macro table:execute="true"><office:event-listeners>` + atValidation + `</office:event-listeners></table:error-macro></table:content-validation></table:content-validations>` +
		`<table:table table:name="S"><office:forms><form:form form:name="F">` +
		`<form:button form:name="B" form:id="c1" form:label="Go" form:button-type="push"><office:event-listeners>` + atPress + `</office:event-listeners></form:button>` +
		atURLButton + `</form:form></office:forms>` +
		`<office:event-listeners>` + atSheetEvent + `</office:event-listeners>` +
		`<table:table-row><table:table-cell><text:p>a</text:p><draw:control draw:control="c1" svg:width="2cm" svg:height="1cm"/></table:table-cell>` +
		`<table:table-cell><draw:control draw:control="c2" svg:width="2cm" svg:height="1cm"/></table:table-cell></table:table-row></table:table></office:spreadsheet>`

	atExecute   = `<presentation:event-listener script:event-name="dom:click" presentation:action="execute" xlink:href="/usr/bin/tool"/>`
	atVerb      = `<presentation:event-listener script:event-name="dom:click" presentation:action="verb" presentation:verb="1"/>`
	atShow      = `<presentation:event-listener script:event-name="dom:click" presentation:action="show" xlink:href="#Two"/>`
	atSound     = `<presentation:event-listener script:event-name="dom:click" presentation:action="sound"><presentation:sound xlink:href="bell.wav"/></presentation:event-listener>`
	atNext      = `<presentation:event-listener script:event-name="dom:click" presentation:action="next-page"/>`
	atOver      = `<script:event-listener script:language="ooo:script" script:event-name="dom:mouseover" xlink:href="vnd.sun.star.script:Standard.M.Hover?language=Basic&amp;location=document"/>`
	atShapeLink = `<draw:a xlink:href="macro:///Standard.M.Main()"><draw:custom-shape svg:x="1cm" svg:y="8cm" svg:width="2cm" svg:height="1cm"><text:p>Link</text:p></draw:custom-shape></draw:a>`
)

var atSlideBody = `<office:presentation><draw:page draw:name="One">` +
	atShape(1, "Tool", atExecute) + atShape(2, "Object", atVerb) + atShape(3, "Jump", atShow) +
	atShape(4, "Bell", atSound) + atShape(5, "Next", atNext) + atShape(6, "Hover", atOver) + atShapeLink +
	`</draw:page><draw:page draw:name="Two"><draw:custom-shape svg:x="1cm" svg:y="1cm" svg:width="2cm" svg:height="1cm"><text:p>Two</text:p></draw:custom-shape></draw:page></office:presentation>`

const (
	atSubmit = `<script:event-listener script:language="ooo:script" script:event-name="form:submit" xlink:href="vnd.sun.star.script:Standard.M.Submit?language=Basic&amp;location=document"/>`
	atTree   = `<script:event-listener script:language="ooo:StarBasic" script:event-name="form:performaction" script:macro-name="Standard.TreeInfo.Main"/>`
	atFree   = `<script:event-listener script:language="ooo:script" script:event-name="dom:mouseover" xlink:href="vnd.sun.star.script:Standard.M.Free?language=Basic&amp;location=document"/>`
	atForm   = `<form:form form:name="F" xlink:href="vnd.sun.star.script:Standard.M.Send?language=Basic&amp;location=document"><office:event-listeners>` + atSubmit + `</office:event-listeners>` +
		`<form:button form:id="b1" form:label="Tree"><office:event-listeners>` + atTree + `</office:event-listeners></form:button>` +
		`<form:button form:id="b2" form:label="Free"><office:event-listeners>` + atFree + `</office:event-listeners></form:button></form:form>`
	atDrawBody = `<office:drawing><draw:page draw:name="P"><office:forms>` + atForm + `</office:forms>` +
		`<draw:control draw:control="b1" svg:x="1cm" svg:y="1cm" svg:width="2cm" svg:height="1cm"/></draw:page></office:drawing>`
)

// atShape is a shape of a slide with its text and an event handler.
func atShape(n int, text, listener string) string {
	y := string(rune('0' + n))
	return `<draw:custom-shape svg:x="1cm" svg:y="` + y + `cm" svg:width="2cm" svg:height="1cm"><text:p>` + text + `</text:p>` +
		`<office:event-listeners>` + listener + `</office:event-listeners></draw:custom-shape>`
}

// atAction is an action expected: the kind of the part it is in, its
// line, and the element whose bytes it records.
type atAction struct {
	part    gofastcore.PartKind
	line    string
	element string
}

// TestActionTargets: what an event handler, or a link whose address runs
// a macro or script, runs or does is given as go-fast-msbin,
// go-fast-ooxml and go-fast-pdf give an action: a code block with no
// language, stored=macro, of one line naming what it does, its target and
// its event as the file writes them, after what it belongs to (a
// paragraph, a shape, a form control where it is placed, a sheet) or in
// the stored part (a form's own handler and address, a control placed
// nowhere, a content validation's error macro), each recording its element's location: in
// a text document, a spreadsheet, a presentation and a drawing, packaged
// and flat. A text:execute-macro field stays a field note, as a Word
// MACROBUTTON field's code is.
func TestActionTargets(t *testing.T) {
	cases := []struct {
		name, mime, body string
		want             []atAction
		active           string
	}{
		{name: "text", mime: textMIME, body: atTextBody, want: []atAction{
			{gofastcore.PartBody, "Action link: vnd.sun.star.script:Standard.M.Go?language=Basic&location=document", atLink},
			{gofastcore.PartBody, "Action link: javascript:alert(1)", atJSLink},
			{gofastcore.PartBody, "Action run macro: vnd.sun.star.script:Standard.M.Run?language=Basic&location=document (on dom:click)", atFieldEvent},
			{gofastcore.PartBody, "Action run macro: Standard.M.Over (on dom:mouseover)", atBareEvent},
		}, active: "2 event handlers (read as text into the stored part), 2 links that run a macro or script (read as text into the stored part), 1 field that runs a macro; none of it is run"},
		{name: "spreadsheet", mime: sheetMIME, body: atSheetBody, want: []atAction{
			{gofastcore.PartSheet, "Action run macro: vnd.sun.star.script:Standard.M.Press?language=Basic&location=document (on form:performaction)", atPress},
			{gofastcore.PartSheet, "Action link: vnd.sun.star.script:Standard.M.Url?language=Basic&location=document", atURLButton},
			{gofastcore.PartSheet, "Action run macro: vnd.sun.star.script:Standard.M.Focus?language=Basic&location=document (on dom:focus)", atSheetEvent},
			{gofastcore.PartStored, "Action run macro: vnd.sun.star.script:Standard.M.Bad?language=Basic&location=document (on office:error)", atValidation},
		}, active: "3 event handlers (read as text into the stored part), 1 link that runs a macro or script (read as text into the stored part); none of it is run"},
		{name: "presentation", mime: slideMIME, body: atSlideBody, want: []atAction{
			{gofastcore.PartSlide, "Action execute: /usr/bin/tool (on dom:click)", atExecute},
			{gofastcore.PartSlide, "Action verb: 1 (on dom:click)", atVerb},
			{gofastcore.PartSlide, "Action show: #Two (on dom:click)", atShow},
			{gofastcore.PartSlide, "Action sound: bell.wav (on dom:click)", atSound},
			{gofastcore.PartSlide, "Action next-page (on dom:click)", atNext},
			{gofastcore.PartSlide, "Action run macro: vnd.sun.star.script:Standard.M.Hover?language=Basic&location=document (on dom:mouseover)", atOver},
			{gofastcore.PartSlide, "Action link: macro:///Standard.M.Main()", atShapeLink},
		}, active: "6 event handlers (read as text into the stored part), 1 link that runs a macro or script (read as text into the stored part); none of it is run"},
		{name: "drawing", mime: drawMIME, body: atDrawBody, want: []atAction{
			{gofastcore.PartPage, "Action run macro: Standard.TreeInfo.Main (on form:performaction)", atTree},
			{gofastcore.PartStored, "Action run macro: vnd.sun.star.script:Standard.M.Submit?language=Basic&location=document (on form:submit)", atSubmit},
			{gofastcore.PartStored, "Action link: vnd.sun.star.script:Standard.M.Send?language=Basic&location=document", atForm},
			{gofastcore.PartStored, "Action run macro: vnd.sun.star.script:Standard.M.Free?language=Basic&location=document (on dom:mouseover)", atFree},
		}, active: "3 event handlers (read as text into the stored part), 1 link that runs a macro or script (read as text into the stored part); none of it is run"},
	}
	for _, c := range cases {
		for _, flat := range []bool{false, true} {
			name := c.name
			var data []byte
			if flat {
				name += " flat"
				data = []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document` + namespaces + atScript +
					` office:version="1.3" office:mimetype="` + c.mime + `"><office:body>` + c.body + `</office:body></office:document>`)
			} else {
				data = pkg(t, c.mime, member{name: "content.xml", data: `<?xml version="1.0" encoding="UTF-8"?><office:document-content` + namespaces + atScript +
					` office:version="1.3"><office:body>` + c.body + `</office:body></office:document-content>`})
			}
			t.Run(name, func(t *testing.T) {
				doc := extract(t, data, nil)
				var got []atAction
				for _, p := range doc.Parts {
					for _, b := range p.Blocks {
						if b.Kind != gofastcore.KindCode || !strings.HasPrefix(b.Text, "Action") {
							continue
						}
						if len(b.Attrs) != 1 || b.Attrs[gofastcore.AttrStored] != gofastcore.StoredMacro || b.Language != "" {
							t.Errorf("%q: attrs %v, language %q", b.Text, b.Attrs, b.Language)
						}
						src := data
						if !flat {
							path := b.Loc.Path
							if path == "" {
								path = p.Path
							}
							src = memberOf(t, data, path)
						} else if b.Loc.Path != "" {
							t.Errorf("%q: path %q in a flat file", b.Text, b.Loc.Path)
						}
						element := ""
						if end := b.Loc.Offset + b.Loc.Length; b.Loc.Length > 0 && end <= int64(len(src)) {
							element = string(src[b.Loc.Offset:end])
						}
						got = append(got, atAction{p.Kind, b.Text, element})
					}
				}
				if len(got) != len(c.want) {
					t.Errorf("%d actions, want %d: %+v", len(got), len(c.want), got)
				}
				for i := range min(len(got), len(c.want)) {
					if got[i] != c.want[i] {
						t.Errorf("action %d:\n got %+v\nwant %+v", i, got[i], c.want[i])
					}
				}
				if w := warningOf(doc, gofastcore.WarnInputActiveContent); w == nil || w.Severity != gofastcore.SeverityInfo || w.Message != c.active {
					t.Errorf("active content %+v, want %q", w, c.active)
				}
				if w := warningOf(doc, gofastcore.WarnInputUnreadContent); w != nil {
					t.Errorf("unread %+v", w)
				}
				// A form whose address runs a macro sends nothing outside.
				if w := warningOf(doc, gofastcore.WarnInputExternalReference); w != nil {
					t.Errorf("external %+v", w)
				}
				if c.name == "text" {
					// The field's macro stays its note, after the action
					// of its handler.
					var notes []string
					for _, b := range body(t, doc) {
						if b.Kind == gofastcore.KindNote {
							notes = append(notes, b.Attrs[gofastcore.AttrField]+" "+b.Text)
						}
					}
					if strings.Join(notes, "|") != "execute-macro Standard.M.Run" {
						t.Errorf("notes %q", notes)
					}
				}
			})
		}
	}
}

// TestEventsBound: event handlers past style.MaxEvents (16,384), in one
// list of handlers or held for the form controls of the document, are
// counted in input.active_content and in limit.exceeded, and not given.
func TestEventsBound(t *testing.T) {
	const max = 1 << 14
	listeners := func(n int) string {
		return `<office:event-listeners>` + strings.Repeat(`<script:event-listener script:language="ooo:script" script:event-name="dom:click" script:macro-name="M"/>`, n) + `</office:event-listeners>`
	}
	control := func(id string, n int) string {
		return `<form:button form:id="` + id + `" form:label="` + id + `">` + listeners(n) + `</form:button>`
	}
	for _, c := range []struct {
		name, body string
		past       int
	}{
		{"one list", `<office:text><text:p>x` + listeners(max+5) + `</text:p></office:text>`, 5},
		{"controls", `<office:text><office:forms><form:form>` + control("a", 10000) + control("b", 10000) + `</form:form></office:forms>` +
			`<text:p><draw:control draw:control="a"/><draw:control draw:control="b"/></text:p></office:text>`, 2*10000 - max},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := pkg(t, textMIME, member{name: "content.xml", data: `<?xml version="1.0" encoding="UTF-8"?><office:document-content` + namespaces + atScript +
				` office:version="1.3"><office:body>` + c.body + `</office:body></office:document-content>`})
			doc := extract(t, data, nil)
			given := 0
			for _, p := range doc.Parts {
				for _, b := range p.Blocks {
					if b.Kind == gofastcore.KindCode && b.Text == "Action run macro: M (on dom:click)" {
						given++
					}
				}
			}
			total := max + c.past
			if given != max {
				t.Errorf("%d given, want %d", given, max)
			}
			if w := warningOf(doc, gofastcore.WarnInputActiveContent); w == nil || !strings.HasPrefix(w.Message, strconv.Itoa(total)+" event handlers") {
				t.Errorf("active %+v, want %d", w, total)
			}
			w := warningOf(doc, gofastcore.WarnLimitExceeded)
			if w == nil || w.Severity != gofastcore.SeverityError || !strings.Contains(w.Message, "event handlers past the first 16384 were counted and not given") ||
				!strings.Contains(w.Message, strconv.Itoa(c.past)+" event handlers") {
				t.Errorf("limit %+v, want %d past", w, c.past)
			}
		})
	}
}

// TestActionsStandApart: an action keeps its kind wherever what it
// belongs to is read: after a text table whose cell holds the link, after
// a comment, in a header of styles.xml, in a sheet's cell, after a title
// placeholder, a master page's shape (on the slide that shows it) and a
// paragraph of speaker notes. None is made a header, a footer, a heading,
// a speaker's note or part of a cell's text.
func TestActionsStandApart(t *testing.T) {
	const link = `<text:a xlink:href="vnd.sun.star.script:S.M.X?language=Basic&amp;location=document">x</text:a>`
	const action = "code Action link: vnd.sun.star.script:S.M.X?language=Basic&location=document"
	const ev = `<office:event-listeners><presentation:event-listener` + atScript + ` script:event-name="dom:click" presentation:action="next-page"/></office:event-listeners>`
	doc := func(mime, body string, more ...member) []byte {
		return pkg(t, mime, append([]member{{name: "content.xml", data: `<?xml version="1.0" encoding="UTF-8"?><office:document-content` + namespaces + atScript +
			` office:version="1.3"><office:body>` + body + `</office:body></office:document-content>`}}, more...)...)
	}
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"text", doc(textMIME, `<office:text><table:table table:name="T"><table:table-row><table:table-cell><text:p>cell `+link+`</text:p></table:table-cell></table:table-row></table:table>`+
			`<text:p>c<office:annotation><dc:creator>A</dc:creator><text:p>comment `+link+`</text:p></office:annotation></text:p></office:text>`,
			member{name: "styles.xml", data: stylesXML("", `<style:page-layout style:name="pm1"/>`,
				`<style:master-page style:name="Standard" style:page-layout-name="pm1"><style:header><text:p>head `+link+`</text:p></style:header></style:master-page>`)}),
			"header head x\n" + action + "\ntable \n" + action + "\nparagraph c\nnote comment x\n" + action},
		{"spreadsheet", doc(sheetMIME, `<office:spreadsheet><table:table table:name="S"><table:table-row><table:table-cell><text:p>cell `+link+`</text:p></table:table-cell></table:table-row></table:table></office:spreadsheet>`),
			"table \n" + action},
		{"presentation", doc(slideMIME, `<office:presentation><draw:page draw:name="One" draw:master-page-name="M">`+
			`<draw:frame presentation:class="title" svg:x="1cm" svg:y="1cm" svg:width="5cm" svg:height="1cm"><draw:text-box><text:p>Title</text:p></draw:text-box>`+ev+`</draw:frame>`+
			`<presentation:notes><draw:frame presentation:class="notes"><draw:text-box><text:p>note `+link+`</text:p></draw:text-box></draw:frame></presentation:notes></draw:page></office:presentation>`,
			member{name: "styles.xml", data: stylesXML("", "", `<style:master-page style:name="M"><draw:custom-shape svg:x="1cm" svg:y="14cm" svg:width="2cm" svg:height="1cm"><text:p>Next</text:p>`+ev+`</draw:custom-shape></style:master-page>`)}),
			"heading Title\ncode Action next-page (on dom:click)\nfooter Next\ncode Action next-page (on dom:click)\nnote note x\n" + action},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := extract(t, c.data, nil)
			var got []string
			for _, p := range d.Parts {
				if p.Kind == gofastcore.PartStored {
					continue
				}
				for _, b := range p.Blocks {
					got = append(got, b.Kind.String()+" "+b.Text)
					if b.Kind == gofastcore.KindCode && (b.Attrs[gofastcore.AttrStored] != gofastcore.StoredMacro || b.Loc.Length == 0) {
						t.Errorf("%q: attrs %v, loc %+v", b.Text, b.Attrs, b.Loc)
					}
				}
			}
			if g := strings.Join(got, "\n"); g != c.want {
				t.Errorf("blocks:\n%s\nwant:\n%s", g, c.want)
			}
		})
	}
}
