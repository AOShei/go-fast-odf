package odt

import (
	"bytes"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
	"github.com/go-fast-docs/go-fast-odf/internal/num"
	"github.com/go-fast-docs/go-fast-odf/internal/odpkg"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// maxSpaces bounds what one text:s may ask for.
const maxSpaces = 1 << 16

// spaceRun is sliced for the spaces of text:s, so that a text:s costs no
// allocation of its own: blocktext copies what it keeps, and never writes
// into what it is given.
var spaceRun = bytes.Repeat([]byte{' '}, maxSpaces)

// reasons gives what the file declares about the display of text with
// the given formatting: text:display="none" (hidden), a definite colour
// with loext:opacity of 0 (no ink), and what a field or container
// declares (ru.hidden).
func reasons(ru *run) gofastcore.Display {
	h := ru.hidden
	if ru.eff.DisplayNone {
		h |= gofastcore.DisplayHidden
	}
	if ru.eff.NoInk {
		h |= gofastcore.DisplayNoInk
	}
	return h
}

func inlineStyle(o style.Resolved) gofastcore.Style {
	var st gofastcore.Style
	if o.Bold {
		st |= gofastcore.StyleBold
	}
	if o.Italic {
		st |= gofastcore.StyleItalic
	}
	if o.Underline {
		st |= gofastcore.StyleUnderline
	}
	if o.Strike {
		st |= gofastcore.StyleStrike
	}
	if o.Super {
		st |= gofastcore.StyleSuper
	}
	if o.Sub {
		st |= gofastcore.StyleSub
	}
	return st
}

// room reports whether n more bytes may go into the paragraph; the budget
// left bounds what one paragraph, together with the paragraphs it stands
// in (r.held), may hold before it is charged.
func (r *reader) room(p *para, n int) bool {
	if p.cut {
		return false
	}
	if r.budget != nil && int64(r.held+p.t.Len()+n) > r.budget.Left() {
		p.cut = true
		return false
	}
	return true
}

// spanOf returns the span a run's text has, and whether it says
// anything: its display reasons, and with Options.Spans its style and
// link.
func (r *reader) spanOf(ru *run) (gofastcore.Span, bool) {
	sp := gofastcore.Span{Display: reasons(ru)}
	if r.opts.Spans {
		sp.Style, sp.Href = ru.inline, ru.href
	}
	return sp, sp.Display != 0 || sp.Style != 0 || sp.Href != ""
}

// add appends a run's text to the paragraph in mode m, with the run's
// span: core's blocktext keeps the span's offsets, joins it to the one
// before when it says the same, and cleans the text.
func (r *reader) add(p *para, ru *run, b []byte, m blocktext.Mode) {
	removed := p.t.Removed
	if sp, ok := r.spanOf(ru); ok {
		h := p.t.Open(sp)
		p.t.Append(b, m)
		p.t.Close(h)
	} else {
		p.t.Append(b, m)
	}
	r.removed += p.t.Removed - removed
}

// text appends character data, white space collapsed as OpenDocument
// asks: a run of spaces, tabs and line ends is one space, and none at the
// start of the paragraph.
func (r *reader) text(p *para, ru *run, b []byte) {
	if !r.room(p, len(b)) {
		return
	}
	r.add(p, ru, b, blocktext.Collapse)
}

// literal appends text that is not collapsed: a tab, the spaces of
// text:s, a ruby's guide.
func (r *reader) literal(p *para, ru *run, s string) {
	if !r.room(p, len(s)) {
		return
	}
	r.add(p, ru, []byte(s), blocktext.Keep)
}

// lineBreak appends a line break (text:line-break): white space before
// it is dropped. A break in hidden text is in a span with the run's
// reasons, and keeps the white space shown before it (core's rule).
func (r *reader) lineBreak(p *para, ru *run) {
	if !r.room(p, 1) {
		return
	}
	if d := reasons(ru); d != 0 {
		h := p.t.Open(gofastcore.Span{Display: d})
		p.t.LineBreak()
		p.t.Close(h)
		return
	}
	p.t.LineBreak()
}

// inline reads the content of the current element as text of p, until
// the element at depth ends.
func (r *reader) inline(p *para, ru run, depth int) {
	if !r.enter() {
		r.flatInline(p, ru, depth)
		return
	}
	defer r.leave()
	s := &r.s
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		switch k {
		case xmlscan.Text:
			r.text(p, &ru, s.Text())
			continue
		case xmlscan.Start:
		default:
			continue
		}
		if !r.alive() {
			continue
		}
		// The name as the scanner holds it, until its next token: a
		// paragraph's elements are many, and a string of each was an
		// allocation.
		space, local := s.Space(), s.Local()
		switch space {
		case ns.Text:
			r.inlineText(p, ru, local)
		case ns.Draw:
			at := len(p.after)
			link := ru.href
			if !r.opts.Spans && ru.rawLink != "" {
				link = r.address(ru.rawLink)
			}
			r.drawing(ctxt{hidden: reasons(&ru) & gofastcore.DisplayHidden, link: link}, &p.after)
			p.drawn = append(p.drawn, [2]int{at, len(p.after)})
		case ns.Office:
			switch string(local) {
			case "annotation":
				r.annotation(ctxt{}, &p.after)
			case "annotation-end":
				s.Skip()
			case "event-listeners":
				r.countActive(&p.after)
			default:
				r.inline(p, ru, s.Depth())
			}
		case ns.Script:
			// An event handler outside office:event-listeners.
			r.event(&p.after)
		case ns.Presentation:
			// The header, footer and date a drawn page names
			// (presentation:header and the others).
			if f := presentationField(local); f >= 0 && r.page != nil && !r.page.asWritten {
				r.field(p, &ru, f)
				s.Skip()
				continue
			}
			r.inline(p, ru, s.Depth())
		default:
			r.inline(p, ru, s.Depth())
		}
	}
}

// inlineText handles an element of the text namespace inside a paragraph,
// its local name as the scanner holds it (good until the scanner reads
// on).
func (r *reader) inlineText(p *para, ru run, local []byte) {
	s := &r.s
	switch string(local) {
	case "span":
		eff, own := r.set.Text(r.sc, r.attr(ns.Text, "style-name"), ru.eff)
		inner := ru
		inner.eff = eff
		inner.inline |= inlineStyle(own)
		r.inline(p, inner, s.Depth())
	case "a":
		href, from := r.attr(ns.XLink, "href"), r.at
		macro := isMacro(href)
		if macro {
			r.act(ActMacroLink)
		}
		inner := ru
		inner.rawLink = href // for a drawing in the link (Image.Href)
		if r.opts.Spans {
			inner.href = r.address(href)
			if inner.href != "" && !r.budget.Take(len(inner.href)) {
				r.stop(textCut)
				return
			}
		}
		r.inline(p, inner, s.Depth())
		if macro {
			// What it runs, an action after the paragraph.
			r.macroLink(&p.after, href, from)
		}
	case "s":
		n := 1
		if v, err := num.Atoi(strings.TrimSpace(r.attr(ns.Text, "c"))); err == nil && v > 0 {
			n = min(v, maxSpaces)
			r.lost(capSpaces, int64(v-n))
		}
		if r.room(p, n) {
			r.add(p, &ru, spaceRun[:n], blocktext.Keep)
		}
		s.Skip()
	case "tab":
		r.literal(p, &ru, "\t")
		s.Skip()
	case "line-break":
		r.lineBreak(p, &ru)
		s.Skip()
	case "number":
		// The label of a numbered heading or list item as the producer
		// computed it.
		v := s.AppendText(nil)
		p.marker, _ = clean.String(v, clean.Prose)
		p.marker, p.markerCut = clean.LabelCut(p.marker)
		p.hasMarker = p.marker != ""
	case "note":
		r.note(p, ru)
	case "change":
		r.useDeletion(r.attr(ns.Text, "change-id"), &p.after)
		s.Skip()
	case "hidden-paragraph":
		if recordedHidden(r.attr(ns.Text, "is-hidden")) {
			p.hidden |= gofastcore.DisplayHidden
		}
		s.Skip()
	case "hidden-text":
		inner := ru
		if recordedHidden(r.attr(ns.Text, "is-hidden")) {
			inner.hidden |= gofastcore.DisplayHidden
		}
		start := p.t.Len()
		r.inline(p, inner, s.Depth())
		if p.t.Len() == start {
			// No content written: the text is in the attribute.
			if v := r.attrValue("string-value"); v != "" {
				r.text(p, &inner, []byte(v))
			}
		}
	case "conditional-text":
		r.conditional(p, ru)
	case "variable-set", "variable-get", "variable-input", "user-field-get", "user-field-input",
		"expression", "sequence", "user-defined":
		inner := ru
		if r.attr(ns.Text, "display") == "none" {
			inner.hidden |= gofastcore.DisplayHidden
		}
		r.inline(p, inner, s.Depth())
	case "drop-down":
		r.dropDown(p, ru)
	case "ruby":
		r.ruby(p, ru)
	case "script":
		r.script()
	case "page-number", "page-count":
		// On a drawn page, its number and the number of pages, as the
		// page shows them; in a text, what the file saved.
		f := fieldNumber
		if string(local) == "page-count" {
			f = fieldCount
		}
		if r.page != nil && !r.page.asWritten && (f == fieldNumber || r.page.template) {
			r.field(p, &ru, f)
			s.Skip()
			return
		}
		r.inline(p, ru, s.Depth())
	case "execute-macro":
		// A field that runs a macro when clicked: its text is in the
		// paragraph, the macro it runs (text:name) a field note after it.
		r.act(ActMacroField)
		from, name := r.at, r.attrValue("name")
		r.inline(p, ru, s.Depth())
		if name != "" {
			r.instruction(&p.after, "execute-macro", name, nil, r.member, from, s.Offset())
		}
	case "bookmark", "bookmark-start":
		if p.t.Empty() && p.bookmark == "" {
			p.bookmark = r.attr(ns.Text, "name")
		}
		s.Skip()
	case "alphabetical-index-mark", "toc-mark", "user-index-mark":
		r.indexMark(p, string(local))
		s.Skip()
	case "soft-page-break", "bookmark-end", "reference-mark",
		"reference-mark-start", "reference-mark-end", "change-start", "change-end",
		"toc-mark-start", "toc-mark-end",
		"alphabetical-index-mark-start", "alphabetical-index-mark-end",
		"user-index-mark-start", "user-index-mark-end", "bibliography-mark-end":
		s.Skip()
	case "p", "h":
		// A paragraph inside a paragraph is not allowed; its text is kept
		// as part of this one, on a line of its own.
		if !p.t.Empty() {
			r.lineBreak(p, &ru)
		}
		r.inline(p, ru, s.Depth())
	default:
		// Fields (dates, page numbers, titles, references, ...) show their
		// value as their content.
		r.inline(p, ru, s.Depth())
	}
}

// script reads text:script, whose Start is current: a script the text
// holds, which is never part of the text. Its code is active content,
// read as data into the stored part (a code block, stored=macro, its
// language as script:language gives it), as go-fast-html stores a
// script's. A script whose code is in a member of the package
// (xlink:href) is read from it the same way (scriptFile); one whose code
// is outside the package is a linked script and an outside reference
// ("a script", as go-fast-html names it).
func (r *reader) script() {
	s := &r.s
	from := r.at
	href := r.attr(ns.XLink, "href")
	lang := r.attr(ns.Script, "language")
	code, removed := clean.String(s.AppendText(nil), clean.Verbatim)
	r.removed += removed
	code = strings.Trim(code, "\r\n")
	if href != "" && odpkg.IsExternal(href) {
		r.external[RefScript]++
	}
	member := strings.TrimPrefix(href, "./")
	switch {
	case strings.TrimSpace(code) != "":
		r.act(ActScript)
		b := gofastcore.Block{Kind: gofastcore.KindCode, Text: code, Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMacro},
			Loc: r.storedLoc(from)}
		b.Language = r.label(lang)
		r.emit(&r.userVars, b)
	case href != "" && !odpkg.IsExternal(href) && !r.pkg.Flat() && r.pkg.Has(member):
		if r.scriptsRead == nil {
			r.scriptsRead = map[string]bool{}
		}
		r.scriptsRead[odpkg.Canonical(member)] = true
		r.scriptFile(member, lang, ActScript)
	case href != "":
		r.act(ActLinkedScript)
	}
}

// presentationField is the field of presentation:header, footer or
// date-time, or -1.
func presentationField(local []byte) int {
	switch string(local) {
	case "header":
		return fieldHeader
	case "footer":
		return fieldFooter
	case "date-time":
		return fieldDateTime
	}
	return -1
}

// field writes what a field of the drawn page being read shows, or on a
// master page the mark that stands for it.
func (r *reader) field(p *para, ru *run, f int) {
	v := r.page.fields[f]
	switch {
	case v == "":
	case r.page.template:
		r.literal(p, ru, v)
	default:
		r.text(p, ru, []byte(v))
	}
}

// indexMark reads an index mark in point form (text:alphabetical-index-mark,
// text:toc-mark, text:user-index-mark), whose Start is current: the entry
// it adds to an index, which the text does not show, is a note of type
// field after the paragraph, stored data (stored=field_code), as
// go-fast-ooxml and go-fast-rtf give Word's XE and TC fields. The keys of
// an alphabetical index entry come first, each followed by a colon, as
// XE writes them ("Fruit: Apple"). A mark in range form marks text the
// paragraph shows, and gives nothing more.
func (r *reader) indexMark(p *para, local string) {
	entry := r.attrValue("string-value")
	if entry == "" {
		return
	}
	if local == "alphabetical-index-mark" {
		for _, key := range []string{r.attrValue("key2"), r.attrValue("key1")} {
			if key != "" {
				entry = key + ": " + entry
			}
		}
	}
	r.emit(&p.after, gofastcore.Block{Kind: gofastcore.KindNote, Text: entry,
		Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteField, gofastcore.AttrField: local,
			gofastcore.AttrStored: gofastcore.StoredFieldCode}})
}

func (r *reader) attrValue(local string) string {
	v, _ := r.s.Attr(ns.Text, local)
	out, removed := clean.String(v, clean.Prose)
	r.removed += removed
	return out
}

func isMacro(href string) bool {
	h := strings.ToLower(strings.TrimSpace(href))
	return strings.HasPrefix(h, "vnd.sun.star.script:") || strings.HasPrefix(h, "macro:") || strings.HasPrefix(h, "javascript:")
}

// recordedHidden reads text:is-hidden of a conditionally hidden paragraph
// or text: what the file records as hidden. The condition itself is never
// evaluated.
func recordedHidden(isHidden string) bool { return isHidden == "true" }

// conditional reads text:conditional-text: its content is what is shown;
// the value for the other outcome of its condition is kept in a note.
func (r *reader) conditional(p *para, ru run) {
	cond := r.attrValue("condition")
	ifTrue := r.attrValue("string-value-if-true")
	ifFalse := r.attrValue("string-value-if-false")
	r.inline(p, ru, r.s.Depth())
	if cond == "" && ifTrue == "" && ifFalse == "" {
		return
	}
	text := "IF " + cond + " THEN \"" + ifTrue + "\" ELSE \"" + ifFalse + "\""
	// The field's instruction: stored data (a field code), with no reason.
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: strings.TrimSpace(text),
		Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteField, gofastcore.AttrField: "conditional-text",
			gofastcore.AttrStored: gofastcore.StoredFieldCode}}
	r.emit(&p.after, b)
}

// dropDown reads text:drop-down: the value chosen is in the text, and the
// values offered become a choices note.
func (r *reader) dropDown(p *para, ru run) {
	s := &r.s
	var cuts int64
	name := cutName(r.attr(ns.Text, "name"), &cuts)
	var values []string
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		switch k {
		case xmlscan.Text:
			r.text(p, &ru, s.Text())
		case xmlscan.Start:
			if s.Space() == ns.Text && string(s.Local()) == "label" {
				if len(values) >= maxOptions {
					if v, _ := s.Attr(ns.Text, "value"); len(v) > 0 {
						r.lost(capDropDown, 1)
					}
				} else if v := r.attrValue("value"); v != "" {
					values = append(values, v)
				}
			}
		}
	}
	if len(values) == 0 {
		return
	}
	r.lost(capLabel, cuts)
	b := gofastcore.Block{Kind: gofastcore.KindNote, Text: strings.Join(values, "\n"),
		Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteChoices}}
	if name != "" {
		b.Attrs[gofastcore.AttrField] = name
	}
	r.emit(&p.after, b)
}

// ruby reads text:ruby: the base text, then its annotation in brackets.
func (r *reader) ruby(p *para, ru run) {
	s := &r.s
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start {
			continue
		}
		switch {
		case s.Space() == ns.Text && string(s.Local()) == "ruby-text":
			v, _ := clean.String(s.AppendText(nil), clean.Prose)
			if v != "" {
				r.literal(p, &ru, "("+v+")")
			}
		default:
			r.inline(p, ru, s.Depth())
		}
	}
}
