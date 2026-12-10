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
// scripts (ActScriptFile) is read into the stored part, and so is what
// an event handler (ActEvents) or a link that runs a macro or script
// (ActMacroLink) runs or does, a macro code block of a line each where
// it is (action). What the others run or do (a field's macro, a DDE
// connection's program, file and item) is given as a field note where
// the file writes it; what no text gives is counted in
// input.unread_content.
func (a *Actives) Items() []gofastcore.Active {
	items := make([]gofastcore.Active, 0, NumActs)
	for k, n := range a {
		if n > 0 {
			switch Act(k) {
			case ActScript, ActMacro, ActScriptFile, ActEvents, ActMacroLink:
				items = append(items, gofastcore.Active{N: n, One: actNames[k][0], Many: actNames[k][1], Stored: true})
			default:
				items = append(items, gofastcore.Active{N: n, One: actNames[k][0], Many: actNames[k][1]})
			}
		}
	}
	return items
}

// act counts one piece of active content of a kind.
func (r *reader) act(k Act) { r.acts[k]++ }

// countActive reads office:scripts or office:event-listeners, whose
// Start is current: its modules of macros are kept for the stored part
// (macros), and each event handler is counted and given as an action
// (events) in dst, after what it belongs to, or in the stored part where
// dst is nil.
func (r *reader) countActive(dst *[]gofastcore.Block) {
	evs, past := r.readActive()
	r.events(evs, past, dst)
}

// readActive reads office:scripts or office:event-listeners, whose Start
// is current, as countActive does, and returns its event handlers and
// the number past the bound on them, neither counted nor given.
func (r *reader) readActive() ([]style.Event, int) {
	a := style.Active{Modules: r.bodyModules, ModulesPast: r.modulesPast}
	style.ReadActive(&r.s, &a, r.member)
	r.bodyModules, r.modulesPast = a.Modules, a.ModulesPast
	return a.Events, a.EventsPast
}

// event reads an event handler outside office:event-listeners, whose
// Start is current, as countActive reads one inside.
func (r *reader) event(dst *[]gofastcore.Block) {
	r.events([]style.Event{style.ReadEvent(&r.s, r.at, r.member)}, 0, dst)
}

// events counts event handlers, past the bound too, and gives each
// (giveEvents).
func (r *reader) events(evs []style.Event, past int, dst *[]gofastcore.Block) {
	r.countEvents(evs, past)
	r.giveEvents(evs, dst)
}

// countEvents counts event handlers in input.active_content, those past
// the bound on them in limit.exceeded too, and the names and addresses
// cut in them.
func (r *reader) countEvents(evs []style.Event, past int) {
	r.acts[ActEvents] += len(evs) + past
	r.lost(capEvents, int64(past))
	for _, e := range evs {
		r.lost(capLabel, int64(e.LabelCuts))
		r.lost(capAddress, int64(e.AddressCuts))
	}
}

// giveEvents gives each event handler, counted, as an action: its line
// (style.Event.Text), with the place of its element, in dst, or in the
// stored part where dst is nil.
func (r *reader) giveEvents(evs []style.Event, dst *[]gofastcore.Block) {
	for _, e := range evs {
		if e.Text != "" {
			r.action(dst, e.Text, e.Member, e.Offset, e.Offset+e.Length)
		}
	}
}

// macroLink gives what a link that runs a macro or script (isMacro),
// counted when its Start was read, runs: "Action link: " and its address
// as the file writes it, an action in dst with the place from to the
// scanner's offset, the link's element.
func (r *reader) macroLink(dst *[]gofastcore.Block, href string, from int64) {
	if v := r.address(href); v != "" {
		r.action(dst, "Action link: "+v, r.member, from, r.s.Offset())
	}
}

// apart says a block stands apart from the text around it: a note, a
// footnote, or an action (a code block, which in the content of a part is
// only ever an action). Its kind is kept: it is never made a header or
// footer, a heading, a speaker's note or part of a cell's text.
func apart(b *gofastcore.Block) bool {
	return b.Kind == gofastcore.KindNote || b.Kind == gofastcore.KindFootnote || b.Kind == gofastcore.KindCode
}

// action gives a line of what a piece of active content runs or does, as
// go-fast-msbin, go-fast-ooxml and go-fast-pdf give an action: a code
// block with no language, stored=macro (stored data, never shown), of one
// line: in dst, after what it belongs to, or in the stored part where dst
// is nil, its place the bytes from to end of member.
func (r *reader) action(dst *[]gofastcore.Block, line, member string, from, end int64) {
	b := gofastcore.Block{Kind: gofastcore.KindCode, Text: line,
		Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMacro}}
	r.storedBlock(dst, b, member, from, end)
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
	r.storedBlock(dst, b, member, from, end)
}

// storedBlock gives a block of stored data in dst, or in the stored part
// where dst is nil, its place the bytes from to end of member.
func (r *reader) storedBlock(dst *[]gofastcore.Block, b gofastcore.Block, member string, from, end int64) {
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
