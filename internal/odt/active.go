package odt

import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// Act is a kind of active content, as the message of input.active_content
// names it (core's ActiveContentMessage).
type Act uint8

const (
	ActMacro         Act = iota // a module of macros, read into the stored part: Basic/, the modules of office:scripts
	ActMacroNotRead             // a module of macros whose code is not read (encrypted, compiled only, damaged)
	ActScriptFile               // a file of scripts in another language (Scripts/), not read
	ActLinkedLibrary            // a library of macros linked from another file, not read
	ActEvents                   // an event handler (script:event-listener and the like)
	ActMacroLink                // a link whose address runs a macro or script
	ActMacroField               // text:execute-macro
	ActApplet                   // draw:applet
	ActScript                   // text:script whose code is read into the stored part
	ActLinkedScript             // text:script whose code is in another file
	ActDDE                      // a DDE connection: text:dde-connection-decl, text:dde-source, office:dde-source
	NumActs
)

// actNames are each kind's name, for one and for more than one.
var actNames = [NumActs][2]string{
	ActMacro:         {"macro module", "macro modules"},
	ActMacroNotRead:  {"macro module not read", "macro modules not read"},
	ActScriptFile:    {"script file", "script files"},
	ActLinkedLibrary: {"linked macro library", "linked macro libraries"},
	ActEvents:        {"event handler", "event handlers"},
	ActMacroLink:     {"link that runs a macro or script", "links that run a macro or script"},
	ActMacroField:    {"field that runs a macro", "fields that run a macro"},
	ActApplet:        {"applet", "applets"},
	ActScript:        {"script", "scripts"},
	ActLinkedScript:  {"linked script", "linked scripts"},
	ActDDE:           {"DDE connection, which asks another program for data", "DDE connections, which ask another program for data"},
}

// Actives counts active content by kind.
type Actives [NumActs]int

// Items gives the counts for gofastcore.ActiveContentMessage. The code of
// a script (ActScript) and of a module of macros (ActMacro) is read
// into the stored part; nothing else is read.
func (a *Actives) Items() []gofastcore.Active {
	items := make([]gofastcore.Active, 0, NumActs)
	for k, n := range a {
		if n > 0 {
			items = append(items, gofastcore.Active{N: n, One: actNames[k][0], Many: actNames[k][1], Stored: Act(k) == ActScript || Act(k) == ActMacro})
		}
	}
	return items
}

// act counts one piece of active content of a kind.
func (r *reader) act(k Act) { r.acts[k]++ }

// countActive counts what office:scripts or office:event-listeners, whose
// Start is current, holds, and reads past it.
func (r *reader) countActive() {
	var events int
	r.bodyModules, events = style.ReadActive(&r.s, r.bodyModules, r.member)
	r.acts[ActEvents] += events
}
