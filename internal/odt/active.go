package odt

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// Act is a kind of active content, as the message of input.active_content
// names it (core's ActiveContentMessage).
type Act uint8

const (
	ActMacro             Act = iota // a module of macros, read into the stored part: Basic/, the modules of office:scripts
	ActMacroNotRead                 // a module of macros whose code is not read (encrypted, compiled only, damaged)
	ActScriptFile                   // a file of scripts in another language (Scripts/), read into the stored part
	ActScriptFileNotRead            // such a file whose code is not read (not text, or the limit)
	ActLinkedLibrary                // a library of macros linked from another file, not read
	ActEvents                       // an event handler (script:event-listener and the like)
	ActMacroLink                    // a link whose address runs a macro or script
	ActMacroField                   // text:execute-macro
	ActApplet                       // draw:applet
	ActScript                       // text:script whose code is read into the stored part
	ActLinkedScript                 // text:script whose code is in another file
	ActDDE                          // a DDE connection: text:dde-connection-decl, text:dde-source, office:dde-source
	NumActs
)

// actNames are each kind's name, for one and for more than one.
var actNames = [NumActs][2]string{
	ActMacro:             {"macro module", "macro modules"},
	ActMacroNotRead:      {"macro module not read", "macro modules not read"},
	ActScriptFile:        {"script file", "script files"},
	ActScriptFileNotRead: {"script file not read", "script files not read"},
	ActLinkedLibrary:     {"linked macro library", "linked macro libraries"},
	ActEvents:            {"event handler", "event handlers"},
	ActMacroLink:         {"link that runs a macro or script", "links that run a macro or script"},
	ActMacroField:        {"field that runs a macro", "fields that run a macro"},
	ActApplet:            {"applet", "applets"},
	ActScript:            {"script", "scripts"},
	ActLinkedScript:      {"linked script", "linked scripts"},
	ActDDE:               {"DDE connection, which asks another program for data", "DDE connections, which ask another program for data"},
}

// Actives counts active content by kind.
type Actives [NumActs]int

// Items gives the counts for gofastcore.ActiveContentMessage. The code of
// a script (ActScript), of a module of macros (ActMacro) and of a file of
// scripts (ActScriptFile) is read into the stored part. What the others
// run or do (an event handler's macro, a link's address, a DDE
// connection's program, file and item) is given as a field note where
// the file writes it; what no text gives is counted in
// input.unread_content.
func (a *Actives) Items() []gofastcore.Active {
	items := make([]gofastcore.Active, 0, NumActs)
	for k, n := range a {
		if n > 0 {
			items = append(items, gofastcore.Active{N: n, One: actNames[k][0], Many: actNames[k][1], Stored: Act(k) == ActScript || Act(k) == ActMacro || Act(k) == ActScriptFile})
		}
	}
	return items
}

// act counts one piece of active content of a kind.
func (r *reader) act(k Act) { r.acts[k]++ }

// countActive reads office:scripts or office:event-listeners, whose
// Start is current: its modules of macros are kept for the stored part
// (macros), and each event handler is counted and given as a field note
// (events) in dst, after what it belongs to, or in the stored part where
// dst is nil.
func (r *reader) countActive(dst *[]gofastcore.Block) {
	a := style.Active{Modules: r.bodyModules, ModulesPast: r.modulesPast}
	style.ReadActive(&r.s, &a, r.member)
	r.bodyModules, r.modulesPast = a.Modules, a.ModulesPast
	r.events(a.Events, a.EventsPast, dst)
}

// event reads an event handler outside office:event-listeners, whose
// Start is current, as countActive reads one inside.
func (r *reader) event(dst *[]gofastcore.Block) {
	r.events([]style.Event{style.ReadEvent(&r.s, r.at, r.member)}, 0, dst)
}

// events counts event handlers, past the bound too, and gives each as a
// note of type field, stored=field_code, Attrs["field"] its element's
// name, its text the event and what it runs or does as the file writes
// them: in dst, or in the stored part where dst is nil, with the place of
// its element.
func (r *reader) events(evs []style.Event, past int, dst *[]gofastcore.Block) {
	r.acts[ActEvents] += len(evs) + past
	r.lost(capEvents, int64(past))
	for _, e := range evs {
		r.lost(capLabel, int64(e.LabelCuts))
		r.lost(capAddress, int64(e.AddressCuts))
		if e.Text != "" {
			r.instruction(dst, e.Element, e.Text, nil, e.Member, e.Offset, e.Offset+e.Length)
		}
	}
}

// instruction gives what a piece of active content runs or does, as the
// file writes it, as a note of type field, stored=field_code (stored
// data, never shown), Attrs["field"] the name of its element: in dst, or
// in the stored part where dst is nil, its place the bytes from to end of
// member.
func (r *reader) instruction(dst *[]gofastcore.Block, element, text string, attrs map[string]string, member string, from, end int64) {
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: text,
		Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteField, gofastcore.AttrField: element,
			gofastcore.AttrStored: gofastcore.StoredFieldCode}}
	for k, v := range attrs {
		if v != "" {
			b.Attrs[k] = v
		}
	}
	if dst == nil {
		b.Loc = r.memberLoc(member, from, end)
		r.emit(&r.userVars, b)
		return
	}
	b.Loc = gofastcore.Location{Offset: from, Length: max(end-from, 0)}
	if !r.pkg.Flat() && member != r.partPath {
		b.Loc.Path = member
	}
	r.emit(dst, b)
}

// dde reads a DDE connection whose Start is current
// (text:dde-connection-decl, office:dde-source, text:dde-source) to its
// end: active content, as a DDE field is in the Word libraries, given as
// a field note with the program, the file (topic) and the item it asks
// for, one a line, as the file writes them, and the connection's name in
// Attrs["name"]: in dst, or in the stored part where dst is nil.
func (r *reader) dde(dst *[]gofastcore.Block) {
	s := &r.s
	from, element := r.at, string(s.Local())
	r.act(ActDDE)
	name := r.label(attrAny(s, "name"))
	var lines []string
	for _, a := range [...]struct{ attr, label string }{{"dde-application", "application"}, {"dde-topic", "topic"}, {"dde-item", "item"}} {
		if v := r.address(attrAny(s, a.attr)); v != "" {
			lines = append(lines, a.label+": "+v)
		}
	}
	s.Skip()
	if len(lines) > 0 {
		r.instruction(dst, element, strings.Join(lines, "\n"), map[string]string{gofastcore.AttrName: name}, r.member, from, s.Offset())
	}
}
