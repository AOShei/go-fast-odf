package gofastodf

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestCodeNotRead: active content whose code is in the file and is not
// read as text is counted in input.unread_content (severity warning), as
// well as in input.active_content: a file of scripts (Scripts/) that is
// not text, and a module of a Basic library whose code cannot be read
// (its member encrypted with the password of its library, as LibreOffice
// keeps the source of a library with a password, beside the compiled
// code in <module>.bin; compiled code alone; no script:module). The
// compiled code beside a source is the same module, counted once. A
// module the decompression limit stops is counted in limit.exceeded.
func TestCodeNotRead(t *testing.T) {
	module := `<?xml version="1.0" encoding="UTF-8"?><script:module xmlns:script="http://openoffice.org/2000/script" script:name="M" script:language="StarBasic">Sub Main
End Sub</script:module>`
	cases := []struct {
		name           string
		members        []member
		active, unread string
	}{
		{name: "script file not text", members: []member{{name: "Scripts/java/Tool.class", data: "\xca\xfe\xba\xbe\x00\xff"}, {name: "Scripts/java/parcel-descriptor.xml", data: "<x/>"}},
			active: "1 script file not read; none of it is run", unread: "1 script file"},
		{name: "library with a password", members: []member{{name: "Basic/Lib/M.xml", data: module, encrypted: true}, {name: "Basic/Lib/M.bin", data: "\x00\x01compiled"}, {name: "Basic/Lib/script-lb.xml", data: "<x/>"}},
			active: "1 macro module not read; none of it is run", unread: "1 macro module"},
		{name: "compiled code alone", members: []member{{name: "Basic/Lib/M.bin", data: "\x00\x01compiled"}},
			active: "1 macro module not read; none of it is run", unread: "1 macro module"},
		{name: "no module element", members: []member{{name: "Basic/Lib/M.xml", data: `<?xml version="1.0" encoding="UTF-8"?><other/>`}},
			active: "1 macro module not read; none of it is run", unread: "1 macro module"},
		{name: "read and not read", members: []member{{name: "Basic/Lib/M.xml", data: module}, {name: "Basic/Other/N.xml", data: module, encrypted: true}, {name: "Scripts/js/a.js", data: "x()"}, {name: "Scripts/js/b.bin", data: "\xff\xfe"}, {name: "Scripts/js/c.bin", data: "\xff"}},
			active: "2 script files not read, 1 macro module (read as text into the stored part), 1 macro module not read, 1 script file (read as text into the stored part); none of it is run", unread: "2 script files, 1 macro module"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := extract(t, textDoc(t, "", `<text:p>Body</text:p>`, c.members...), nil)
			if w := warningOf(doc, gofastcore.WarnInputActiveContent); w == nil || w.Severity != gofastcore.SeverityInfo || w.Message != c.active {
				t.Errorf("active content %+v, want %q", w, c.active)
			}
			if w := warningOf(doc, gofastcore.WarnInputUnreadContent); w == nil || w.Severity != gofastcore.SeverityWarning || !strings.Contains(w.Message, c.unread) {
				t.Errorf("unread content %+v, want %q", w, c.unread)
			}
		})
	}

	// A module read in full raises no input.unread_content.
	doc := extract(t, textDoc(t, "", `<text:p>Body</text:p>`, member{name: "Basic/Lib/M.xml", data: module}), nil)
	if hasWarning(doc, gofastcore.WarnInputUnreadContent) {
		t.Errorf("a module read counted as not read: %+v", warningOf(doc, gofastcore.WarnInputUnreadContent))
	}

	// The decompression limit: the module is cut off there, what was read
	// before kept, and counted in limit.exceeded, not as content of a kind
	// not read.
	big := strings.Replace(module, "Sub Main", "Sub Main\n"+strings.Repeat("' a comment line of the module\n", 8<<10), 1)
	doc = extract(t, textDoc(t, "", `<text:p>Body</text:p>`, member{name: "Basic/Lib/M.xml", data: big}),
		&gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: 64 << 10}})
	saysOnce(t, doc, -1, "the code of modules of macros was cut off there or not read", "(1 modules)")
	if hasWarning(doc, gofastcore.WarnInputUnreadContent) {
		t.Errorf("a module the limit stopped counted as not read: %+v", warningOf(doc, gofastcore.WarnInputUnreadContent))
	}
	stored := doc.Parts[len(doc.Parts)-1]
	if stored.Kind != gofastcore.PartStored || len(stored.Blocks) != 1 || !strings.HasPrefix(stored.Blocks[0].Text, "Sub Main\n' a comment") ||
		len(stored.Blocks[0].Text) >= len(big)-200 {
		t.Errorf("stored %d blocks", len(stored.Blocks))
	}
}

// TestActiveAsText: what active content runs or does, where the file
// writes it as text, is given as text: an event handler's script address
// (or a slide action and its target) and its event as a macro code block
// of a line after what it belongs to, or in the stored part for the
// document's own; the macro a text:execute-macro field runs as a field
// note after
// its paragraph; the code of a text:script kept in a member of the
// package read from it, counted once. A library of macros linked from
// another file is an outside reference, and an applet, whose code is
// compiled, is counted in input.unread_content.
func TestActiveAsText(t *testing.T) {
	const script = ` xmlns:script="urn:oasis:names:tc:opendocument:xmlns:script:1.0" xmlns:ooo="http://openoffice.org/2004/office"`
	content := `<?xml version="1.0" encoding="UTF-8"?><office:document-content` + namespaces + script + ` office:version="1.3">` +
		`<office:scripts><office:script script:language="ooo:Basic"><ooo:libraries><ooo:library-linked ooo:name="Tools" xlink:href="$(INST)/share/basic/Tools/script.xlb/"/></ooo:libraries></office:script>` +
		`<office:event-listeners><script:event-listener script:language="ooo:script" script:event-name="dom:load" xlink:href="vnd.sun.star.script:Standard.M.Open?language=Basic&amp;location=document"/>` +
		`<presentation:event-listener script:event-name="dom:click" presentation:action="execute" xlink:href="/usr/bin/tool"/></office:event-listeners></office:scripts>` +
		`<office:body><office:text>` +
		`<text:p><text:execute-macro text:name="Standard.M.Run">Click</text:execute-macro> here</text:p>` +
		`<text:p><text:a xlink:href="https://example.com/"><office:event-listeners><script:event-listener script:language="ooo:script" script:event-name="dom:mouseover" xlink:href="vnd.sun.star.script:Standard.M.Hover?language=Basic&amp;location=document"/></office:event-listeners>Link</text:a></text:p>` +
		`<text:p>Run<text:script script:language="javascript" xlink:href="./Scripts/javascript/app.js"/></text:p>` +
		`<text:p><draw:frame draw:name="A"><draw:applet draw:code="Clock.class" xlink:href="https://example.com/applets/"/></draw:frame></text:p>` +
		`</office:text></office:body></office:document-content>`
	data := pkg(t, textMIME, member{name: "content.xml", data: content}, member{name: "Scripts/javascript/app.js", data: "start();\n"})
	doc := extract(t, data, nil)
	b := body(t, doc)
	check(t, b, `
paragraph Click here
note Standard.M.Run
paragraph Link
code Action run macro: vnd.sun.star.script:Standard.M.Hover?language=Basic&location=document (on dom:mouseover)
paragraph Run`)
	if a := b[1].Attrs; a[gofastcore.AttrNoteType] != gofastcore.NoteField || a[gofastcore.AttrStored] != gofastcore.StoredFieldCode || b[1].Loc.Length == 0 {
		t.Errorf("block 1: %+v", b[1])
	}
	if b[1].Attrs[gofastcore.AttrField] != "execute-macro" {
		t.Errorf("field %q", b[1].Attrs[gofastcore.AttrField])
	}
	if a := b[3].Attrs; len(a) != 1 || a[gofastcore.AttrStored] != gofastcore.StoredMacro || b[3].Language != "" || b[3].Loc.Length == 0 {
		t.Errorf("block 3: %+v", b[3])
	}
	stored := doc.Parts[len(doc.Parts)-1]
	var got []string
	for _, sb := range stored.Blocks {
		got = append(got, sb.Kind.String()+" "+sb.Text)
		if sb.Loc.Path == "" || sb.Loc.Length == 0 {
			t.Errorf("stored %q has no place: %+v", sb.Text, sb.Loc)
		}
	}
	if want := "code start();|code Action run macro: vnd.sun.star.script:Standard.M.Open?language=Basic&location=document (on dom:load)|code Action execute: /usr/bin/tool (on dom:click)"; strings.Join(got, "|") != want {
		t.Errorf("stored %q, want %q", strings.Join(got, "|"), want)
	}
	if w := warningOf(doc, gofastcore.WarnInputActiveContent); w == nil ||
		w.Message != "3 event handlers (read as text into the stored part), 1 applet, 1 field that runs a macro, 1 linked macro library, 1 script (read as text into the stored part); none of it is run" {
		t.Errorf("active %+v", w)
	}
	if w := warningOf(doc, gofastcore.WarnInputUnreadContent); w == nil || w.Message != "1 applet" {
		t.Errorf("unread %+v", w)
	}
	if w := warningOf(doc, gofastcore.WarnInputExternalReference); w == nil || !strings.Contains(w.Message, "a linked macro library") {
		t.Errorf("external %+v", w)
	}
}
