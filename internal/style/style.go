// Package style reads the styles of an OpenDocument file (styles.xml and
// the automatic styles of each stream) as far as the extractor needs them:
// outline levels, list styles, the "Horizontal Line" style, what the file declares
// about display (text:display="none", a font colour with no opacity,
// hidden sheets, slides and layers), and emphasis (weight, slant, lines,
// position). Colours are not compared and sizes not judged.
//
// A style inherits from its parent (style:parent-style-name) and, at the
// root, from the default style of its family. Lookups walk that chain,
// bounded and safe against cycles, and cache the result.
package style

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
	"github.com/go-fast-docs/go-fast-odf/internal/num"
	"github.com/go-fast-docs/go-fast-odf/internal/odpkg"
)

// Color is a font colour as a style gives it. Only whether it is a
// definite colour matters: loext:opacity is read beside one.
type Color struct {
	Set  bool // the style says something
	None bool // transparent
	Auto bool // the program chooses (window font colour)
}

// Known reports whether the colour is a definite one.
func (c Color) Known() bool { return c.Set && !c.None && !c.Auto }

// Tri is a property that may be unset, on or off.
type Tri int8

const (
	Unset Tri = iota
	On
	Off
)

func (t Tri) on() bool { return t == On }

// textProps are the properties of style:text-properties.
type textProps struct {
	display   Tri // Off: text:display="none"
	color     Color
	opacity   float64 // percent, if opSet
	opSet     bool
	bold      Tri
	italic    Tri
	underline Tri
	strike    Tri
	position  int8 // 1 super, -1 sub, 2 explicitly normal
}

// Style is one style as written.
type Style struct {
	family    string
	parent    string
	text      textProps
	outline   int // -1: not set
	listStyle string
	hasList   bool
	master    string
	boxHidden Tri        // On: the sheet or slide is hidden
	noBgObj   Tri        // On: the slide does not show its master's objects
	hf        [NumHF]Tri // Off: the page does not show its header, footer, date or number
	name      string
	kind      Kind // what the name declares, once kindRead
	kindRead  bool
}

// The header and footer fields of a slide, a drawing's page or a notes
// page that its drawing-page style switches on or off
// (presentation:display-header and the others).
const (
	HFHeader = iota
	HFFooter
	HFDateTime
	HFPageNumber
	NumHF
)

// hfAttrs are the drawing-page properties that switch them.
var hfAttrs = [NumHF]string{"display-header", "display-footer", "display-date-time", "display-page-number"}

// Resolved is a style with everything it inherits applied.
type Resolved struct {
	// DisplayNone: the file declares the text not displayed
	// (text:display="none").
	DisplayNone bool
	// NoInk: the file declares the text's definite colour fully
	// transparent (loext:opacity="0%").
	NoInk bool

	Bold, Italic, Underline, Strike, Super, Sub bool

	// Outline is the default outline level; -1 if no style says.
	Outline int
	// ListStyle is the list style the style names.
	ListStyle string
	// Master is the master page the paragraph style asks for.
	Master string
	// BoxHidden says a table style hides its sheet (table:display="false")
	// or a drawing-page style its slide (presentation:visibility="hidden").
	BoxHidden bool
	// NoMasterObjects says a drawing-page style declares that its slide
	// does not show the objects of its master page
	// (presentation:background-objects-visible="false").
	NoMasterObjects bool
	// HFOff says, for each of the header, footer, date and page number
	// (HFHeader and the others), that a drawing-page style declares its
	// page does not show it (presentation:display-footer="false" and the
	// others).
	HFOff [NumHF]bool
	// HorizontalLine says the style is, or inherits from, LibreOffice's
	// "Horizontal Line" paragraph style.
	HorizontalLine bool
	// Kind is what the name of the style, or of the nearest style it
	// inherits from whose name declares one, declares (go-fast-core's
	// KindOfStyle: Title, Subtitle, Quotations, Preformatted Text and the
	// others), as a number (StyleKind gives it): a Resolved is copied
	// with every run of text, and is kept small.
	Kind Kind
}

// Kind is what a paragraph style's name declares, by number: 0 nothing.
type Kind uint8

// The kinds a name declares, as core's KindOfStyle gives them.
const (
	KindNone Kind = iota
	KindTitle
	KindSubtitle
	KindQuote
	KindCode
	KindBreak
	KindHeading // heading of level 1; KindHeading+n-1 of level n, to 10
)

// kindOfStyle returns the number of what core's KindOfStyle says a name
// declares.
func kindOfStyle(name string) Kind {
	// Every name the table has is four letters or more, its second a
	// letter: the automatic styles ("P1", "P123") are none of them.
	if len(name) < len("code") || (name[1]|0x20 < 'a' || name[1]|0x20 > 'z') {
		return KindNone
	}
	k, ok := gofastcore.KindOfStyle(name)
	switch {
	case !ok:
		return KindNone
	case k.Style == gofastcore.StyleTitle:
		return KindTitle
	case k.Style == gofastcore.StyleSubtitle:
		return KindSubtitle
	case k.Kind == gofastcore.KindQuote:
		return KindQuote
	case k.Kind == gofastcore.KindCode:
		return KindCode
	case k.Kind == gofastcore.KindThematicBreak:
		return KindBreak
	case k.Kind == gofastcore.KindHeading && k.Level >= 1 && k.Level <= 10:
		return KindHeading + Kind(k.Level-1)
	}
	return KindNone
}

// StyleKind returns what the kind is, as core's KindOfStyle gives it, and
// false for none.
func (k Kind) StyleKind() (gofastcore.StyleKind, bool) {
	switch {
	case k == KindTitle:
		return gofastcore.StyleKind{Kind: gofastcore.KindHeading, Level: 1, Style: gofastcore.StyleTitle}, true
	case k == KindSubtitle:
		return gofastcore.StyleKind{Kind: gofastcore.KindHeading, Level: 2, Style: gofastcore.StyleSubtitle}, true
	case k == KindQuote:
		return gofastcore.StyleKind{Kind: gofastcore.KindQuote, Level: 1}, true
	case k == KindCode:
		return gofastcore.StyleKind{Kind: gofastcore.KindCode}, true
	case k == KindBreak:
		return gofastcore.StyleKind{Kind: gofastcore.KindThematicBreak}, true
	case k >= KindHeading && k < KindHeading+10:
		return gofastcore.StyleKind{Kind: gofastcore.KindHeading, Level: uint8(k-KindHeading) + 1}, true
	}
	return gofastcore.StyleKind{}, false
}

// Scope says which automatic styles apply: those of content.xml or those
// of styles.xml (for headers and footers).
type Scope uint8

const (
	Content Scope = iota
	Styles
)

// ListLevel is one level of a list style.
type ListLevel struct {
	Kind          byte // 'n' number, 'b' bullet, 'i' image, 0 none given
	Format        string
	Prefix        string
	Suffix        string
	Bullet        string
	Start         int
	DisplayLevels int
	LetterSync    bool
}

// ListStyle is a list style: up to ten levels.
type ListStyle struct {
	Levels [10]ListLevel
}

// Level returns the definition for a nesting depth from 1; deeper levels
// use the deepest defined.
func (l *ListStyle) Level(depth int) ListLevel {
	if l == nil {
		return ListLevel{}
	}
	return l.Levels[min(max(depth, 1), 10)-1]
}

type key struct {
	family, name string
}

type scope struct {
	styles map[key]*Style
	lists  map[string]*ListStyle
}

// Set is the styles of one document.
type Set struct {
	common   scope
	auto     [2]scope
	defaults map[string]*Style
	outline  *ListStyle
	// hiddenLayers are the drawing layers that are not displayed.
	hiddenLayers map[string]bool
	cache        map[cacheKey]Resolved
	// layouts are the page sizes of the page layouts, in points, and
	// masters the page layouts of the master pages and of their notes
	// masters.
	layouts   map[string][2]float64
	masters   map[string][2]string
	handout   string // the page layout of the handout master
	count     int
	Truncated bool // more styles than MaxStyles; the rest were left out
	Damaged   bool // a stream's styles could not be read to their end
	// Active is what office:scripts and office:event-listeners hold, in
	// styles.xml and before the body of content.xml (ReadActive).
	Active Active
	flat   bool // the styles were read from a flat file

	// The styles and list styles are made in slabs, kept with the set when
	// it is reused (see Get). A slab is never grown in place, so that a
	// pointer to one of its styles stays valid.
	styles   slab[Style]
	lists    slab[ListStyle]
	chainBuf []*Style
}

// slab hands out zeroed values from chunks that are kept and reused.
type slab[T any] struct {
	chunks [][]T
	n      int // values handed out
}

const slabChunk = 64

func (s *slab[T]) new() *T {
	c, i := s.n/slabChunk, s.n%slabChunk
	if c == len(s.chunks) {
		s.chunks = append(s.chunks, make([]T, slabChunk))
	}
	s.n++
	v := &s.chunks[c][i]
	var zero T
	*v = zero
	return v
}

func (s *slab[T]) reset() { s.n = 0 }

type cacheKey struct {
	scope  Scope
	family string
	name   string
}

// MaxStyles bounds the styles kept from one document. A real document has
// hundreds; each costs memory.
const MaxStyles = 1 << 16

// maxChain bounds the length of an inheritance chain.
const maxChain = 32

// Sets are reused from one document to the next (Get and Release): their
// maps, emptied, keep their room, and their slabs their chunks. Go empties
// the pool as it collects garbage, so what it holds is bounded by what the
// workers use at once.
var pool sync.Pool

// maxPooled bounds the styles and cached resolutions of a set that is
// reused: a set that grew larger is left to be collected, since an
// emptied map keeps the room it grew to.
const maxPooled = 4096

// Get returns an empty set, reused if one is free. Release gives it back.
func Get() *Set {
	if set, ok := pool.Get().(*Set); ok {
		return set
	}
	return New()
}

// Release empties the set and makes it free for Get. Nothing may use the
// set, or anything it returned by pointer (a *ListStyle), after.
func (set *Set) Release() {
	if set.count > maxPooled || len(set.cache) > maxPooled || len(set.hiddenLayers) > maxPooled || len(set.layouts) > maxPooled || len(set.masters) > maxPooled {
		return
	}
	clear(set.common.styles)
	clear(set.common.lists)
	for i := range set.auto {
		clear(set.auto[i].styles)
		clear(set.auto[i].lists)
	}
	clear(set.defaults)
	clear(set.hiddenLayers)
	clear(set.cache)
	clear(set.layouts)
	clear(set.masters)
	set.handout = ""
	set.outline = nil
	set.count = 0
	set.Truncated, set.Damaged, set.Active, set.flat = false, false, Active{}, false
	set.styles.reset()
	set.lists.reset()
	set.chainBuf = set.chainBuf[:0]
	pool.Put(set)
}

// New returns an empty set.
func New() *Set {
	return &Set{
		common:   scope{styles: map[key]*Style{}, lists: map[string]*ListStyle{}},
		auto:     [2]scope{{styles: map[key]*Style{}, lists: map[string]*ListStyle{}}, {styles: map[key]*Style{}, lists: map[string]*ListStyle{}}},
		defaults: map[string]*Style{},

		hiddenLayers: map[string]bool{},
		cache:        map[cacheKey]Resolved{},
		layouts:      map[string][2]float64{},
		masters:      map[string][2]string{},
	}
}

// HandoutSize returns the width and height of the page of the handout
// master (style:handout-master), from its page layout, in points.
func (set *Set) HandoutSize() (w, h float64, ok bool) {
	size, ok := set.layouts[set.handout]
	return size[0], size[1], ok
}

// readMaster reads the page layouts a style:master-page, whose Start is
// current, and its notes master (presentation:notes) name, and reads past
// it.
func (set *Set) readMaster(s *xmlscan.Scanner) {
	name := string(attr(s, ns.Style, "name"))
	m := [2]string{string(attr(s, ns.Style, "page-layout-name"))}
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k == xmlscan.Start && s.Depth() == depth+1 && s.Space() == ns.Presentation && string(s.Local()) == "notes" {
			m[1] = string(attr(s, ns.Style, "page-layout-name"))
		}
		if k == xmlscan.Start {
			s.Skip()
		}
	}
	if _, ok := set.masters[name]; !ok && len(set.masters) < MaxStyles {
		set.masters[name] = m
	}
}

// PageSize returns the size in points of the pages of a master page (a
// slide, a drawing's page), or with notes of its notes pages, as its page
// layout gives it (fo:page-width, fo:page-height); ok is false where the
// file does not say.
func (set *Set) PageSize(master string, notes bool) (w, h float64, ok bool) {
	m, found := set.masters[master]
	if !found {
		return 0, 0, false
	}
	i := 0
	if notes {
		i = 1
	}
	size, ok := set.layouts[m[i]]
	return size[0], size[1], ok
}

// ReadStyles reads styles.xml. A package without one has only the styles
// of its content.
func (set *Set) ReadStyles(pkg *odpkg.Package) error {
	if !pkg.Has("styles.xml") {
		return nil
	}
	var s xmlscan.Scanner
	defer s.Release()
	c, err := pkg.Scan("styles.xml", &s)
	if err != nil {
		set.Damaged = true
		return err
	}
	defer c.Close()
	defer pkg.NoteCuts("styles.xml", &s.Stats)
	set.flat = pkg.Flat()
	return set.Read(&s, Styles)
}

// Read reads the style elements a stream holds, until the stream ends or,
// in content.xml, the body begins. Automatic styles go to the given scope.
//
// What it does not use (the fonts, the data styles, what properties
// elements hold beyond their attributes) is passed over with the
// scanner's Skip, which checks the structure of what it passes over but
// not its text and attribute values.
func (set *Set) Read(s *xmlscan.Scanner, sc Scope) error {
	var cur *Style
	var a attrs
	var list *ListStyle
	var layout string // the style:page-layout being read
	where := &set.common
	for {
		k := s.Next()
		if k == xmlscan.EOF {
			if err := s.Err(); err != nil {
				set.Damaged = true
				return err
			}
			return nil
		}
		if k == xmlscan.End {
			switch {
			case s.Space() == ns.Style && (string(s.Local()) == "style" || string(s.Local()) == "default-style"):
				cur = nil
			case s.Space() == ns.Text && (string(s.Local()) == "list-style" || string(s.Local()) == "outline-style"):
				list = nil
			case s.Space() == ns.Office && (string(s.Local()) == "automatic-styles" || string(s.Local()) == "styles"):
				where = &set.common
			}
			continue
		}
		if k != xmlscan.Start {
			continue
		}
		space, local := s.Space(), string(s.Local())
		switch space {
		case ns.Office:
			switch local {
			case "body":
				return nil // the styles come before the body
			case "scripts", "event-listeners":
				if sc == Styles && set.flat {
					// A flat file is one document, read for its styles
					// and again for its content: what it holds is
					// counted once, with the content.
					s.Skip()
					continue
				}
				member := "content.xml"
				if sc == Styles {
					member = "styles.xml"
				}
				ReadActive(s, &set.Active, member)
			case "automatic-styles":
				where = &set.auto[sc]
			case "styles":
				where = &set.common
			case "font-face-decls":
				// The fonts: nothing in them is read.
				s.Skip()
			}
		case ns.Number:
			// A data style (number:number-style, number:date-style and
			// the others), which says how a cell's value is shown: what
			// it holds (its parts, a text style, conditions) is not read.
			s.Skip()
		case ns.Style:
			switch local {
			case "style", "default-style":
				a.find(s)
				family := familyName(a.value(s, aFamily, ns.Style))
				st := set.styles.new()
				*st = Style{family: family, outline: -1, name: string(a.value(s, aName, ns.Style))}
				st.parent = string(a.value(s, aParent, ns.Style))
				st.master = string(a.value(s, aMaster, ns.Style))
				if v, ok := a.get(s, aOutline, ns.Style); ok {
					st.outline = 0
					if n, err := num.Atoi(strings.TrimSpace(string(v))); err == nil && n > 0 {
						st.outline = min(n, 10)
					}
				}
				if v, ok := a.get(s, aListStyle, ns.Style); ok {
					st.listStyle, st.hasList = string(v), true
				}
				if set.count >= MaxStyles {
					set.Truncated = true
					s.Skip()
					continue
				}
				set.count++
				if local == "default-style" {
					set.defaults[family] = st
				} else {
					// The name read above: Attr would return the same.
					where.styles[key{family, st.name}] = st
				}
				cur = st
			case "text-properties":
				if cur != nil {
					readText(s, &a, &cur.text)
				}
				// Only the attributes are read: what it holds (the
				// complex colours LibreOffice writes) is not.
				s.Skip()
			case "table-cell-properties", "table-row-properties", "table-column-properties", "section-properties",
				"list-level-properties", "presentation-page-layout", "header-style", "footer-style":
				// Nothing of them is read, nor of what they hold (a
				// background image, columns, the label alignment of a
				// list level, a layout's placeholders, a header's
				// properties).
				s.Skip()
			case "paragraph-properties", "table-properties", "drawing-page-properties":
				if cur != nil {
					a.find(s)
					// A hidden sheet, a hidden slide.
					if v, ok := a.get(s, aDisplay, ns.Table); ok && local == "table-properties" {
						cur.boxHidden = Off
						if string(v) == "false" {
							cur.boxHidden = On
						}
					}
					if v, ok := a.get(s, aBgObjects, ns.Presentation); ok && local == "drawing-page-properties" {
						cur.noBgObj = Off
						if string(v) == "false" {
							cur.noBgObj = On
						}
					}
					if v, ok := a.get(s, aVisibility, ns.Presentation); ok && local == "drawing-page-properties" {
						cur.boxHidden = Off
						if string(v) == "hidden" {
							cur.boxHidden = On
						}
					}
					if local == "drawing-page-properties" {
						for i := range hfAttrs {
							if v, ok := a.get(s, aHeader+i, ns.Presentation); ok {
								cur.hf[i] = On
								if string(v) == "false" {
									cur.hf[i] = Off
								}
							}
						}
					}
				}
				// Only the attributes are read: what they hold (tab
				// stops, a drop cap, a background image, a sound) is not.
				s.Skip()
			case "page-layout":
				layout = string(attr(s, ns.Style, "name"))
			case "page-layout-properties":
				w, okw := Length(string(attr(s, ns.FO, "page-width")))
				h, okh := Length(string(attr(s, ns.FO, "page-height")))
				if layout != "" && okw && okh && w > 0 && h > 0 && len(set.layouts) < MaxStyles {
					set.layouts[layout] = [2]float64{w, h}
				}
				// Its columns, footnote separator and background image
				// are not read.
				s.Skip()
			case "master-page":
				// The content of a master page is read by the body reader;
				// here only the page layouts of the master and of its notes
				// master.
				set.readMaster(s)
			case "handout-master":
				// Read by the body reader, with the first slide, its
				// actions too; here only its page layout.
				set.handout = string(attr(s, ns.Style, "page-layout-name"))
				s.Skip()
			}
		case ns.Draw:
			if local == "layer" && len(set.hiddenLayers) < MaxStyles {
				if v, _ := s.Attr(ns.Draw, "display"); string(v) == "none" {
					set.hiddenLayers[string(attr(s, ns.Draw, "name"))] = true
				}
			}
		case ns.Text:
			switch local {
			case "list-style", "outline-style":
				if set.count >= MaxStyles {
					set.Truncated = true
					s.Skip()
					continue
				}
				set.count++
				list = set.lists.new()
				if local == "outline-style" {
					set.outline = list
				} else {
					where.lists[string(attr(s, ns.Style, "name"))] = list
				}
			case "list-level-style-number", "list-level-style-bullet", "list-level-style-image", "outline-level-style":
				if list == nil {
					continue
				}
				a.find(s)
				lvl, _ := num.Atoi(strings.TrimSpace(string(a.value(s, aLevel, ns.Text))))
				if lvl < 1 || lvl > 10 {
					continue
				}
				l := &list.Levels[lvl-1]
				switch local {
				case "list-level-style-bullet":
					l.Kind = 'b'
					l.Bullet = string(a.value(s, aBullet, ns.Text))
				case "list-level-style-image":
					l.Kind = 'i'
				default:
					l.Kind = 'n'
				}
				l.Format = string(a.value(s, aFormat, ns.Style))
				l.Prefix = string(a.value(s, aPrefix, ns.Style))
				l.Suffix = string(a.value(s, aSuffix, ns.Style))
				l.LetterSync = string(a.value(s, aSync, ns.Style)) == "true"
				l.Start = 1
				if n, err := num.Atoi(strings.TrimSpace(string(a.value(s, aStart, ns.Text)))); err == nil && n >= 0 {
					l.Start = n
				}
				l.DisplayLevels = 1
				if n, err := num.Atoi(strings.TrimSpace(string(a.value(s, aDisplayLevels, ns.Text)))); err == nil && n > 1 {
					l.DisplayLevels = min(n, 10)
				}
				if cur == nil {
					// What the level holds (its properties, the text
					// properties of its label, an image) is read only
					// for a list style within a style, whose label's
					// text properties are taken as the style's.
					s.Skip()
				}
			}
		}
	}
}

// Module is a module of macros: in a flat file, an ooo:module of a
// library office:scripts holds, with its code (ooo:source-code); a
// library linked from another file (ooo:library-linked) is one with
// Linked set and no code.
type Module struct {
	Library, Name, Language, Code string
	Linked                        bool
	// Cut says the code was cut at MaxCode.
	Cut bool
	// Member is the stream the module's element is in ("content.xml",
	// "styles.xml", "Basic/<library>/<module>.xml"; in a flat file the
	// file itself, whatever it says), and Offset and Length its bytes
	// there.
	Member         string
	Offset, Length int64
	// Href is where a linked library is (xlink:href).
	Href string
}

// Event is an event handler (script:event-listener,
// presentation:event-listener) with the place of its element. Text is
// what it runs or does, as a line of a macro code block in go-fast-msbin's
// shape, the event last: "Action run macro: <target> (on <event>)" for a
// script:event-listener, its target the xlink:href or else the
// script:macro-name ("Action run macro:
// vnd.sun.star.script:Standard.M.Main?language=Basic&location=document
// (on dom:click)"); for a presentation:event-listener "Action " and its
// presentation:action as the file writes it, then what it names
// ("Action show: #two (on dom:click)", "Action execute: /usr/bin/tool",
// "Action verb: 1", "Action sound: bell.wav", "Action next-page"). Text
// is empty for one that names neither an event nor anything it does.
type Event struct {
	Text           string
	Member         string // the stream its element is in, as Module.Member
	Offset, Length int64
	// LabelCuts and AddressCuts count the names and the addresses in
	// Text cut at the length of a label or of an address.
	LabelCuts, AddressCuts int
}

// Active is the active content of office:scripts and
// office:event-listeners: the modules of macros and the event handlers,
// in the order of the file, and those past the bounds on each, which are
// not kept.
type Active struct {
	Modules                 []Module
	Events                  []Event
	ModulesPast, EventsPast int
}

// MaxEvents bounds the event handlers kept.
const MaxEvents = 1 << 14

// MaxCode bounds the code of one module of macros kept.
const MaxCode = 16 << 20

// MaxModules bounds the modules of macros kept.
const MaxModules = 1 << 12

// ReadActive reads past the current element (office:scripts,
// office:event-listeners) and returns the active content it holds: the
// modules of macros, appended to modules (ooo:module in a flat file,
// whose libraries are written there, and a library linked from another
// file), and the number of event handlers (script:event-listener,
// presentation:event-listener), appended to a. member is the stream s
// reads, which a module and an event handler record with the bytes of
// their element.
func ReadActive(s *xmlscan.Scanner, a *Active, member string) {
	library, language := "", ""
	depth := s.Depth()
	for {
		at := s.Offset() // where the element of a Start token begins
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start {
			continue
		}
		switch string(s.Local()) {
		case "event-listener":
			a.AddEvent(ReadEvent(s, at, member))
		case "script":
			language = anyAttr(s, "language")
		case "library-embedded":
			library = anyAttr(s, "name")
		case "library-linked":
			a.addModule(Module{Name: anyAttr(s, "name"), Language: language, Linked: true, Href: anyAttr(s, "href")})
		case "module":
			m := Module{Library: library, Name: anyAttr(s, "name"), Language: language, Member: member, Offset: at}
			mdepth := s.Depth()
			for {
				k := s.Next()
				if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < mdepth {
					break
				}
				if k == xmlscan.Start && string(s.Local()) == "source-code" {
					code := s.AppendText(nil)
					if len(code) > MaxCode {
						code, m.Cut = code[:MaxCode], true
					}
					m.Code = string(code)
				}
			}
			m.Length = max(s.Offset()-at, 0)
			a.addModule(m)
		}
	}
}

func (a *Active) addModule(m Module) {
	if len(a.Modules) >= MaxModules {
		a.ModulesPast++
		return
	}
	a.Modules = append(a.Modules, m)
}

// AddEvent keeps an event handler, or counts it past the bound.
func (a *Active) AddEvent(e Event) {
	if len(a.Events) >= MaxEvents {
		a.EventsPast++
		return
	}
	a.Events = append(a.Events, e)
}

// ReadEvent reads the event handler whose Start is current, which began
// at at in member, to its end: the event (script:event-name) and what it
// runs (xlink:href, else script:macro-name) or, on a slide, does
// (presentation:action, with its xlink:href, presentation:verb and the
// presentation:sound it plays), as the file writes them, in the line
// Event.Text describes.
func ReadEvent(s *xmlscan.Scanner, at int64, member string) Event {
	e := Event{Member: member, Offset: at}
	label := func(v string) string {
		out, cut := clean.LabelCut(v)
		if cut {
			e.LabelCuts++
		}
		return out
	}
	address := func(v string) string {
		out, cut := clean.AddressCut(v)
		if cut {
			e.AddressCuts++
		}
		return out
	}
	// What it does: a script's "run macro", a slide's action as written.
	did := ""
	if s.Space() == ns.Script {
		did = "run macro"
	}
	action := label(anyAttr(s, "action"))
	if did == "" {
		did = action
	}
	// What it names, each the action's own target bare ("Action verb:
	// 1"), any other with its kind ("Action show: #two verb 1").
	var what []string
	if v := address(anyAttr(s, "href")); v != "" {
		what = append(what, v)
	} else if v := label(anyAttr(s, "macro-name")); v != "" {
		what = append(what, v)
	}
	if v := label(anyAttr(s, "verb")); v != "" {
		if action != "verb" {
			v = "verb " + v
		}
		what = append(what, v)
	}
	name := label(anyAttr(s, "event-name"))
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k == xmlscan.Start && string(s.Local()) == "sound" {
			if v := address(anyAttr(s, "href")); v != "" {
				if action != "sound" || len(what) > 0 {
					v = "sound " + v
				}
				what = append(what, v)
			}
		}
	}
	e.Length = max(s.Offset()-at, 0)
	if name == "" && action == "" && len(what) == 0 {
		return e
	}
	var b strings.Builder
	b.WriteString("Action")
	if did != "" {
		b.WriteString(" " + did)
	}
	if len(what) > 0 {
		b.WriteString(": " + strings.Join(what, " "))
	}
	if name != "" {
		b.WriteString(" (on " + name + ")")
	}
	e.Text = b.String()
	return e
}

// anyAttr is the value of the attribute of the local name in any
// namespace.
func anyAttr(s *xmlscan.Scanner, local string) string {
	v, _ := s.AttrAny(local)
	return string(v)
}

func attr(s *xmlscan.Scanner, space xmlscan.Space, local string) []byte {
	v, _ := s.Attr(space, local)
	return v
}

// The attributes of the style elements read (a style, its text
// properties, its paragraph, table and drawing-page properties, a list
// level), by local name: what attrs finds.
const (
	aDisplay = iota // text:display, table:display
	aColor
	aWindowColor
	aOpacity
	aWeight
	aSlant
	aUnderline
	aStrike
	aPosition
	aFamily
	aName
	aParent
	aMaster
	aOutline
	aListStyle
	aBgObjects
	aVisibility
	aHeader // presentation:display-header and the three after it, in hfAttrs' order
	aFooter
	aDateTime
	aPageNumber
	aLevel
	aBullet
	aFormat
	aPrefix
	aSuffix
	aSync
	aStart
	aDisplayLevels
	numAttrs
)

// attrLocal is the local name of each.
var attrLocal = [numAttrs]string{
	"display", "color", "use-window-font-color", "opacity", "font-weight", "font-style",
	"text-underline-style", "text-line-through-style", "text-position",
	"family", "name", "parent-style-name", "master-page-name", "default-outline-level", "list-style-name",
	"background-objects-visible", "visibility",
	"display-header", "display-footer", "display-date-time", "display-page-number",
	"level", "bullet-char", "num-format", "num-prefix", "num-suffix", "num-letter-sync", "start-value", "display-levels",
}

// attrs holds where the attributes of the current start tag are, found
// in one pass (find), so that an attribute the tag does not have costs no
// pass of the scanner's Attr over them all.
type attrs struct {
	// at is, for each local name (attrLocal), 0 if no attribute has it,
	// i+1 if the i-th alone has it, manyAttrs if more than one has (or
	// i+1 does not fit).
	at [numAttrs]uint8
	// The prefixes whose namespace is known for the tag (an ASCII prefix
	// is resolved as written): the tag's own, once looked at (elemRead),
	// and those of attributes Attr found.
	known    [4]knownPrefix
	nKnown   int
	elemRead bool
}

type knownPrefix struct {
	prefix []byte
	space  xmlscan.Space
}

const manyAttrs = 255

// find records the attributes of the current start tag by local name.
// It reads their names only: an attribute's prefix is resolved when it
// is asked for (get), as Attr resolves it, so that an undeclared prefix
// ends the scan only where Attr would.
func (a *attrs) find(s *xmlscan.Scanner) {
	a.at, a.nKnown, a.elemRead = [numAttrs]uint8{}, 0, false
	for i := range s.NumAttr() {
		name := s.AttrNameAt(i)
		for j, c := range name {
			if c == ':' {
				name = name[j+1:]
				break
			}
		}
		k := -1
		switch string(name) {
		case "name":
			k = aName
		case "color":
			k = aColor
		case "level":
			k = aLevel
		case "family":
			k = aFamily
		case "display":
			k = aDisplay
		case "opacity":
			k = aOpacity
		case "font-style":
			k = aSlant
		case "visibility":
			k = aVisibility
		case "num-format":
			k = aFormat
		case "num-prefix":
			k = aPrefix
		case "num-suffix":
			k = aSuffix
		case "font-weight":
			k = aWeight
		case "bullet-char":
			k = aBullet
		case "start-value":
			k = aStart
		case "text-position":
			k = aPosition
		case "display-header":
			k = aHeader
		case "display-footer":
			k = aFooter
		case "display-levels":
			k = aDisplayLevels
		case "list-style-name":
			k = aListStyle
		case "num-letter-sync":
			k = aSync
		case "master-page-name":
			k = aMaster
		case "parent-style-name":
			k = aParent
		case "display-date-time":
			k = aDateTime
		case "display-page-number":
			k = aPageNumber
		case "text-underline-style":
			k = aUnderline
		case "use-window-font-color":
			k = aWindowColor
		case "default-outline-level":
			k = aOutline
		case "text-line-through-style":
			k = aStrike
		case "background-objects-visible":
			k = aBgObjects
		default:
			continue
		}
		if a.at[k] == 0 && i+1 < manyAttrs {
			a.at[k] = uint8(i + 1)
		} else {
			a.at[k] = manyAttrs
		}
	}
}

// get returns what the scanner's Attr(space, attrLocal[k]) returns, for
// the start tag find was given, and does what it does: resolves the same
// prefixes (an undeclared one ends the scan) and decodes the same value
// (which may count a repair or a cut, and takes room from the tag's other
// values). Where no attribute has the local name, Attr would find none.
func (a *attrs) get(s *xmlscan.Scanner, k int, space xmlscan.Space) (v []byte, ok bool) {
	if a.at[k] != 0 {
		v, ok = a.lookup(s, k, space)
	}
	return v, ok
}

// lookup is get where an attribute has the local name. Where one has it,
// under a prefix whose namespace is known, it is that attribute's value or
// nothing; otherwise Attr answers.
func (a *attrs) lookup(s *xmlscan.Scanner, k int, space xmlscan.Space) ([]byte, bool) {
	i := int(a.at[k]) - 1
	if i+1 == manyAttrs {
		return s.Attr(space, attrLocal[k])
	}
	p := prefixOf(s.AttrNameAt(i))
	if p == nil {
		return s.Attr(space, attrLocal[k])
	}
	if !a.elemRead {
		a.elemRead = true
		if e := prefixOf(s.Name()); e != nil {
			a.known[a.nKnown] = knownPrefix{e, s.Space()}
			a.nKnown++
		}
	}
	for _, kp := range a.known[:a.nKnown] {
		if string(kp.prefix) == string(p) {
			if kp.space != space {
				return nil, false
			}
			_, _, v := s.AttrAt(i)
			return v, true
		}
	}
	v, ok := s.Attr(space, attrLocal[k])
	if ok && a.nKnown < len(a.known) {
		// The only attribute of the name is the one found.
		a.known[a.nKnown] = knownPrefix{p, space}
		a.nKnown++
	}
	return v, ok
}

// prefixOf returns the prefix of a qualified name if it has one and it
// is ASCII, else nil. The scanner hands a name out as written or made
// valid UTF-8: an ASCII prefix is as written, and resolves for an element
// as for an attribute. (An empty one does not: it is the default
// namespace's for an element, none for an attribute.)
func prefixOf(name []byte) []byte {
	for i, c := range name {
		switch {
		case c == ':':
			if i == 0 {
				return nil
			}
			return name[:i]
		case c >= 0x80:
			return nil
		}
	}
	return nil
}

// value is get's value alone.
func (a *attrs) value(s *xmlscan.Scanner, k int, space xmlscan.Space) (v []byte) {
	if a.at[k] != 0 {
		v, _ = a.lookup(s, k, space)
	}
	return v
}

// familyName returns a style's family as a string, the families ODF
// defines without making one.
func familyName(v []byte) string {
	switch string(v) {
	case "paragraph":
		return "paragraph"
	case "text":
		return "text"
	case "table":
		return "table"
	case "table-column":
		return "table-column"
	case "table-row":
		return "table-row"
	case "table-cell":
		return "table-cell"
	case "graphic":
		return "graphic"
	case "presentation":
		return "presentation"
	case "drawing-page":
		return "drawing-page"
	case "section":
		return "section"
	case "ruby":
		return "ruby"
	case "chart":
		return "chart"
	}
	return string(v)
}

func readText(s *xmlscan.Scanner, a *attrs, t *textProps) {
	a.find(s)
	if v, ok := a.get(s, aDisplay, ns.Text); ok {
		switch string(v) {
		case "none":
			t.display = Off
		case "true":
			t.display = On
		}
	}
	if v, ok := a.get(s, aColor, ns.FO); ok {
		t.color = ParseColor(string(v))
	}
	if v, ok := a.get(s, aWindowColor, ns.Style); ok && string(v) == "true" {
		t.color = Color{Set: true, Auto: true}
	}
	// loext:opacity is the alpha of the font colour: "0%" declares the
	// text drawn with no ink. LibreOffice writes "0%" beside the automatic
	// colour (use-window-font-color), whose alpha means nothing; it is
	// read only with a definite colour, and a definite colour given
	// without it is opaque.
	if v, ok := a.get(s, aOpacity, ns.LOExt); ok && t.color.Known() {
		if p, ok := percent(string(v)); ok {
			t.opacity, t.opSet = p, true
		}
	} else if t.color.Set {
		t.opacity, t.opSet = 100, true
	}
	if v, ok := a.get(s, aWeight, ns.FO); ok {
		t.bold = Off
		switch w := string(v); w {
		case "bold", "bolder", "600", "700", "800", "900":
			t.bold = On
		}
	}
	if v, ok := a.get(s, aSlant, ns.FO); ok {
		t.italic = Off
		if w := string(v); w == "italic" || w == "oblique" {
			t.italic = On
		}
	}
	if v, ok := a.get(s, aUnderline, ns.Style); ok {
		t.underline = Off
		if string(v) != "none" {
			t.underline = On
		}
	}
	if v, ok := a.get(s, aStrike, ns.Style); ok {
		t.strike = Off
		if string(v) != "none" {
			t.strike = On
		}
	}
	if v, ok := a.get(s, aPosition, ns.Style); ok {
		f := strings.Fields(string(v))
		t.position = 2
		if len(f) > 0 {
			switch {
			case f[0] == "super":
				t.position = 1
			case f[0] == "sub":
				t.position = -1
			default:
				if p, ok := percent(f[0]); ok && p > 0 {
					t.position = 1
				} else if strings.HasPrefix(f[0], "-") {
					t.position = -1
				}
			}
		}
	}
}

// ParseColor reads "#rrggbb" or "transparent".
func ParseColor(v string) Color {
	v = strings.TrimSpace(v)
	if v == "transparent" {
		return Color{Set: true, None: true}
	}
	if len(v) == 7 && v[0] == '#' {
		if _, err := strconv.ParseUint(v[1:], 16, 32); err == nil {
			return Color{Set: true}
		}
	}
	return Color{}
}

func percent(v string) (float64, bool) {
	v = strings.TrimSpace(v)
	if !strings.HasSuffix(v, "%") {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v[:len(v)-1]), 64)
	if err != nil || f != f {
		return 0, false
	}
	return f, true
}

// Length converts a length ("12pt", "0.5cm", "3mm", "1in", "16px", "1pc")
// to points. A length is not negative.
func Length(v string) (float64, bool) {
	f, ok := Coordinate(v)
	if !ok || f < 0 {
		return 0, false
	}
	return f, true
}

// Coordinate converts a coordinate ("-0.5cm", "12pt") to points, as Length
// does, a negative one too: a shape may start left of or above its page.
func Coordinate(v string) (float64, bool) {
	v = strings.TrimSpace(v)
	units := []struct {
		suffix string
		pt     float64
	}{{"pt", 1}, {"cm", 72 / 2.54}, {"mm", 72 / 25.4}, {"in", 72}, {"px", 0.75}, {"pc", 12}}
	for _, u := range units {
		if strings.HasSuffix(v, u.suffix) {
			f, err := strconv.ParseFloat(strings.TrimSpace(v[:len(v)-len(u.suffix)]), 64)
			if err != nil || f != f || math.IsInf(f, 0) {
				return 0, false
			}
			return f * u.pt, true
		}
	}
	return 0, false
}

func (set *Set) lookup(sc Scope, family, name string) *Style {
	k := key{family, name}
	if st, ok := set.auto[sc].styles[k]; ok {
		return st
	}
	return set.common.styles[k]
}

// chain returns the style named and its ancestors, nearest first, then the
// family's default style.
//
// The slice returned is the set's own, valid until the next call.
func (set *Set) chain(sc Scope, family, name string) []*Style {
	out := set.chainBuf[:0]
	defer func() { set.chainBuf = out[:0] }()
	for name != "" && len(out) < maxChain && !seen(out, name) {
		st := set.lookup(sc, family, name)
		if st == nil {
			break
		}
		out = append(out, st)
		name = st.parent
	}
	if d := set.defaults[family]; d != nil {
		out = append(out, d)
	}
	return out
}

// seen reports whether a style of the name is in the chain so far: a
// parent named again closes a cycle.
func seen(chain []*Style, name string) bool {
	for _, st := range chain {
		if st.name == name {
			return true
		}
	}
	return false
}

// Para returns the resolved paragraph style of the given name (family
// "paragraph"). An unknown name resolves to the default.
func (set *Set) Para(sc Scope, name string) Resolved {
	return set.resolve(sc, "paragraph", name, Resolved{Outline: -1})
}

// Box returns the resolved style of a box of the given family
// ("table-cell", "table", "drawing-page"): whether it hides its sheet or
// slide, and the text properties it gives its content.
func (set *Set) Box(sc Scope, family, name string) Resolved {
	return set.resolve(sc, family, name, Resolved{Outline: -1})
}

// Text returns the properties of text in a span of the given text style,
// on top of base (the paragraph's), and the inline formatting that the
// span's style itself sets.
func (set *Set) Text(sc Scope, name string, base Resolved) (eff, own Resolved) {
	own = set.resolve(sc, "text", name, Resolved{Outline: -1})
	chain := set.chain(sc, "text", name)
	eff = base
	for i := len(chain) - 1; i >= 0; i-- {
		apply(&eff, chain[i])
	}
	return eff, own
}

func (set *Set) resolve(sc Scope, family, name string, r Resolved) Resolved {
	k := cacheKey{sc, family, name}
	if v, ok := set.cache[k]; ok {
		return v
	}
	chain := set.chain(sc, family, name)
	for i := len(chain) - 1; i >= 0; i-- {
		apply(&r, chain[i])
	}
	if family == "paragraph" {
		r.Kind = set.kindOf(sc, name)
		r.HorizontalLine = r.Kind == KindBreak
	}
	if len(set.cache) < MaxStyles {
		set.cache[k] = r
	}
	return r
}

// apply lays a style's own properties over r.
func apply(r *Resolved, st *Style) {
	t := &st.text
	switch t.display {
	case Off:
		r.DisplayNone = true
	case On:
		r.DisplayNone = false
	}
	if t.opSet {
		r.NoInk = t.opacity <= 0
	}
	set3 := func(dst *bool, v Tri) {
		if v != Unset {
			*dst = v.on()
		}
	}
	set3(&r.Bold, t.bold)
	set3(&r.Italic, t.italic)
	set3(&r.Underline, t.underline)
	set3(&r.Strike, t.strike)
	switch t.position {
	case 1:
		r.Super, r.Sub = true, false
	case -1:
		r.Super, r.Sub = false, true
	case 2:
		r.Super, r.Sub = false, false
	}
	if st.outline >= 0 {
		r.Outline = st.outline
	}
	if st.hasList {
		r.ListStyle = st.listStyle
	}
	if st.master != "" {
		r.Master = st.master
	}

	if st.boxHidden != Unset {
		r.BoxHidden = st.boxHidden == On
	}
	if st.noBgObj != Unset {
		r.NoMasterObjects = st.noBgObj == On
	}
	for i, v := range st.hf {
		if v != Unset {
			r.HFOff[i] = v == Off
		}
	}
}

// kindOf returns what the name of a paragraph style declares (core's
// KindOfStyle), or the name of the nearest style it inherits from that
// declares something: the name of a parent counts even when the file
// does not define that style, as files that name LibreOffice's built-in
// "Title" without writing it do.
func (set *Set) kindOf(sc Scope, name string) Kind {
	// What a style and its ancestors declare is worked out once for the
	// style (kindRead), and kept for the styles that inherit from it.
	var walked [maxChain]*Style
	n := 0
	k := KindNone
	for ; name != "" && n < maxChain; n++ {
		st := set.lookup(sc, "paragraph", name)
		if st == nil {
			k = kindOfStyle(name)
			break
		}
		if st.kindRead {
			k = st.kind
			break
		}
		if own := kindOfStyle(name); own != KindNone {
			st.kind, st.kindRead = own, true
			k = own
			break
		}
		walked[n] = st
		name = st.parent
	}
	for _, st := range walked[:n] {
		if st != nil {
			st.kind, st.kindRead = k, true
		}
	}
	return k
}

// List returns the list style of the given name.
func (set *Set) List(sc Scope, name string) *ListStyle {
	if l, ok := set.auto[sc].lists[name]; ok {
		return l
	}
	return set.common.lists[name]
}

// Outline returns the outline numbering style, or nil.
func (set *Set) Outline() *ListStyle { return set.outline }

// LayerHidden reports whether the named drawing layer is not displayed
// (draw:display="none" in the layer set).
func (set *Set) LayerHidden(name string) bool { return name != "" && set.hiddenLayers[name] }
