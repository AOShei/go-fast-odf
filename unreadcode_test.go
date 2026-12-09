package gofastodf

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestCodeNotRead: active content whose code is in the file and is not
// read as text is counted in input.unread_content (severity warning), as
// well as in input.active_content: a file of scripts in another language
// (Scripts/), and a module of a Basic library whose code cannot be read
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
		{name: "script file", members: []member{{name: "Scripts/python/tool.py", data: "print(1)"}, {name: "Scripts/python/parcel-descriptor.xml", data: "<x/>"}},
			active: "1 script file; none of it is run", unread: "1 script file"},
		{name: "library with a password", members: []member{{name: "Basic/Lib/M.xml", data: module, encrypted: true}, {name: "Basic/Lib/M.bin", data: "\x00\x01compiled"}, {name: "Basic/Lib/script-lb.xml", data: "<x/>"}},
			active: "1 macro module not read; none of it is run", unread: "1 macro module"},
		{name: "compiled code alone", members: []member{{name: "Basic/Lib/M.bin", data: "\x00\x01compiled"}},
			active: "1 macro module not read; none of it is run", unread: "1 macro module"},
		{name: "no module element", members: []member{{name: "Basic/Lib/M.xml", data: `<?xml version="1.0" encoding="UTF-8"?><other/>`}},
			active: "1 macro module not read; none of it is run", unread: "1 macro module"},
		{name: "read and not read", members: []member{{name: "Basic/Lib/M.xml", data: module}, {name: "Basic/Other/N.xml", data: module, encrypted: true}, {name: "Scripts/js/a.js", data: "x()"}, {name: "Scripts/js/b.js", data: "y()"}},
			active: "2 script files, 1 macro module (read as text into the stored part), 1 macro module not read; none of it is run", unread: "2 script files, 1 macro module"},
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
