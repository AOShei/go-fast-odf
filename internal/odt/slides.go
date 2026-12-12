package odt

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/order"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// pageInfo is the drawn page being read (a slide, a drawing's page, a
// master page, a notes page): its size in points, for the order of its
// shapes (zero where the file does not say), and what its fields show.
type pageInfo struct {
	w, h float64
	// fields are what the header, footer, date and page-number fields
	// show (fieldHeader and the others), or with template the marks
	// that stand for them, filled for each slide later (fill): a master
	// page is read once for all the slides that show it.
	fields   [numFields]string
	template bool
	// asWritten: the fields show what the file writes in them, as no
	// page fills them (a master page no slide uses, storedMaster).
	asWritten bool
}

// masterInfo is the pageInfo of a master page or notes master of size w
// by h: its fields marked, to be filled for each slide that shows it,
// or as the file writes them where no slide uses it (reader.storing).
func (r *reader) masterInfo(w, h float64) *pageInfo {
	if r.storing {
		return &pageInfo{w: w, h: h, asWritten: true}
	}
	return &pageInfo{w: w, h: h, fields: fieldMarks, template: true}
}

// The fields of a drawn page whose values the page, not the master,
// says: its header, footer and date (presentation:header, footer,
// date-time, from the declarations the page names), and its number and
// the number of pages (text:page-number, text:page-count). The first
// four are in the order of style.HFHeader and the others.
const (
	fieldHeader = iota
	fieldFooter
	fieldDateTime
	fieldNumber
	fieldCount
	numFields
)

// fieldMarks stand for the fields in what a master page holds: each slide
// puts its values in their place (fill). They are characters of a
// private use area, which cleaning keeps, as go-fast-ooxml marks the
// slide number of its notes master.
var fieldMarks = [numFields]string{"\uF8F0", "\uF8F1", "\uF8F2", "\uF8F3", "\uF8F4"}

// placeholderClass is the field a placeholder of a master or notes
// master shows, by its presentation:class, and whether it is one.
func placeholderClass(class string) (int, bool) {
	switch class {
	case "header":
		return fieldHeader, true
	case "footer":
		return fieldFooter, true
	case "date-time":
		return fieldDateTime, true
	case "page-number":
		return fieldNumber, true
	}
	return 0, false
}

// maxDecls bounds the header, footer and date declarations kept.
const maxDecls = 1 << 12

// decl reads presentation:header-decl, footer-decl or date-time-decl,
// whose Start is current: the text a slide that names it shows in its
// header, footer or date field. A date of the current date
// (presentation:source "current-date") is filled in when the slide is
// shown, and has no text here.
func (r *reader) decl(local string) {
	s := &r.s
	i := fieldHeader
	switch local {
	case "footer-decl":
		i = fieldFooter
	case "date-time-decl":
		i = fieldDateTime
	}
	name := r.attr(ns.Presentation, "name")
	current := r.attr(ns.Presentation, "source") == "current-date"
	text, removed := clean.String(s.AppendText(nil), clean.Prose)
	r.removed += removed
	if current {
		text = ""
	}
	if r.decls[i] == nil {
		r.decls[i] = map[string]string{}
	}
	if _, dup := r.decls[i][name]; !dup && len(r.decls[i]) < maxDecls {
		r.decls[i][name] = text
	}
}

// declsOf gives the header, footer and date the current element (a
// draw:page, a presentation:notes) shows, by the declarations it names
// (presentation:use-header-name and the others).
func (r *reader) declsOf() [numFields]string {
	var f [numFields]string
	for i, a := range [...]string{"use-header-name", "use-footer-name", "use-date-time-name"} {
		if name, ok := r.s.Attr(ns.Presentation, a); ok {
			f[i] = r.decls[i][string(name)]
		}
	}
	return f
}

// presentation reads office:presentation, which is current, into one
// part per slide (draw:page), or office:drawing into one part per page:
// the two hold the same draw:page elements.
func (r *reader) presentation(serr error) []gofastcore.Part {
	kind, whole := gofastcore.PartSlide, "presentation"
	if r.pages {
		kind, whole = gofastcore.PartPage, "drawing"
	}
	var parts []gofastcore.Part
	var uses []slideUse
	var none gofastcore.Part // what is said of a presentation with no slide (addMasters)
	r.heldHits = map[int][]capHit{}
	if serr == nil && r.s.Depth() == 3 {
		s := &r.s
		depth := s.Depth()
		for {
			k := r.next()
			if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
				break
			}
			if k != xmlscan.Start || !r.alive() {
				continue
			}
			if s.Space() == ns.Presentation {
				if local := string(s.Local()); local == "header-decl" || local == "footer-decl" || local == "date-time-decl" {
					r.decl(local)
					continue
				}
			}
			if s.Space() != ns.Draw || string(s.Local()) != "page" {
				s.Skip()
				continue
			}
			if !r.newPart() {
				break
			}
			n := len(parts) + 1
			if !r.opts.Parts.Contains(n) {
				s.Skip()
				p := gofastcore.Part{Kind: kind, Number: n}
				p.Finish()
				parts = append(parts, p)
				uses = append(uses, slideUse{})
				continue
			}
			p, u := r.slide(n)
			parts = append(parts, p)
			uses = append(uses, u)
		}
		serr = s.Err()
		if serr == nil && !r.stopped && r.ctx.Err() == nil {
			r.partNo = 0 // the master pages are every slide's
			r.addMasters(parts, uses, &none)
		}
	}
	if len(parts) == 0 {
		parts = append(parts, gofastcore.Part{Kind: kind, Number: 1, Warnings: none.Warnings})
		r.finish(&parts[0], whole)
	}
	for i := range parts {
		for _, h := range r.heldHits[parts[i].Number] {
			w := h.warning()
			parts[i].Warn(w.Severity, w.Code, w.Message)
		}
	}
	r.heldHits = nil
	last := &parts[len(parts)-1]
	r.noteFailure(last, "content.xml", serr)
	if r.limitMsg != "" {
		last.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, r.limitMsg)
		r.limitMsg = ""
	}
	return parts
}

// item is one thing on a slide: a frame, a shape, a group, with its
// blocks. Its box is that of its blocks (boxOf).
type item struct {
	title  bool
	blocks []gofastcore.Block
}

// arrange puts a page's items in reading order, as go-fast-ooxml puts a
// slide's: the title first, then core's order (from the top down, and
// from the left among shapes that start beside each other; what lies
// outside the page after what is on it; what has no place last), on a
// page of the given size.
//
// The blocks are appended to dst, made room for once; the items to sort
// are kept in a buffer of the reader's, reused from page to page.
func (r *reader) arrange(dst []gofastcore.Block, items []item, w, h float64) []gofastcore.Block {
	n := 0
	for i := range items {
		n += len(items[i].blocks)
	}
	dst = slices.Grow(dst, n)
	rest := r.orderBuf[:0]
	for i := range items {
		if items[i].title {
			// The titles, in the order stored, before the rest.
			dst = append(dst, items[i].blocks...)
			continue
		}
		rest = append(rest, orderItem(items[i].blocks, i, w, h))
	}
	order.Sort(rest)
	for _, it := range rest {
		dst = append(dst, items[it.First].blocks...)
	}
	r.orderBuf = rest[:0]
	return dst
}

// slideUse is what the master pages need to know of a slide read.
type slideUse struct {
	read    bool   // the slide was read (Options.Parts asked for it)
	master  string // draw:master-page-name
	objects bool   // it shows its master's own objects (background-objects-visible)
	w, h    float64
	// items are the slide's own shapes, in the order stored, put in
	// order again with the master's placeholders.
	items []item
	// ownEnd and notesEnd are where the slide's own blocks end and where
	// its notes end, before its comments.
	ownEnd, notesEnd int
	fields           [numFields]string // what its header, footer and date show
	off              [style.NumHF]bool // which of them its drawing-page style switches off
	notesFields      [numFields]string // what the notes page's header, footer and date show
	notesOff         [style.NumHF]bool // which of them the notes page's style switches off
	ownHF            [style.NumHF]bool // the notes page has its own header or footer
	notes            bool              // it has a notes page (presentation:notes)
}

// slide reads draw:page: a slide, or a drawing's page.
func (r *reader) slide(n int) (gofastcore.Part, slideUse) {
	s := &r.s
	part := gofastcore.Part{Kind: gofastcore.PartSlide, Number: n}
	r.partNo = n
	what := "slide"
	if r.pages {
		part.Kind, what = gofastcore.PartPage, "page"
	}
	name := r.attr(ns.Draw, "name") // as the file gives it: used if no title names the slide
	use := slideUse{read: true, master: r.attr(ns.Draw, "master-page-name")}
	page := r.set.Box(r.sc, "drawing-page", r.attr(ns.Draw, "style-name"))
	if page.BoxHidden {
		part.Display = gofastcore.DisplayHidden
	}
	use.objects = !page.NoMasterObjects
	use.off = page.HFOff
	use.fields = r.declsOf()
	if w, h, ok := r.set.PageSize(use.master, false); ok {
		use.w, use.h = w, h
		part.Width, part.Height = round(w), round(h)
	}
	pg := &pageInfo{w: use.w, h: use.h, fields: use.fields}
	pg.fields[fieldNumber] = strconv.Itoa(n)
	outer := r.page
	r.page = pg
	c := ctxt{}
	var items []item
	var notes []gofastcore.Block
	// A comment on a slide or page is placed at a point of it, not on a
	// shape: it follows the page's own content and its speaker's notes
	// (core's rule 9), as go-fast-ooxml gives PowerPoint's.
	var comments []gofastcore.Block
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		space, local := s.Space(), string(s.Local())
		switch {
		case space == ns.Presentation && local == "notes":
			notes = append(notes, r.notesPage(n, &use)...)
		case space == ns.Draw:
			class := r.attr(ns.Presentation, "class")
			it := item{title: class == "title"}
			r.drawing(c, &it.blocks)
			for i := range it.blocks {
				b := &it.blocks[i]
				if b.Table != nil || b.Image != nil || apart(b) {
					continue
				}
				switch class {
				case "title":
					b.Kind, b.Level, b.Marker, b.Ordered = gofastcore.KindHeading, 1, "", false
				case "subtitle":
					// A subtitle is a heading of level 2, as go-fast-ooxml
					// gives one.
					b.Kind, b.Level, b.Marker, b.Ordered = gofastcore.KindHeading, 2, "", false
				case "footer", "date-time", "page-number":
					markerInText(b)
					b.Kind, b.Level = gofastcore.KindFooter, 0
				case "header":
					markerInText(b)
					b.Kind, b.Level = gofastcore.KindHeader, 0
				default:
					continue
				}
				delete(b.Attrs, gofastcore.AttrStyle) // the kind is the place's, not the style's
			}
			if len(it.blocks) > 0 {
				items = append(items, it)
			}
		case space == ns.Office && local == "forms":
			r.readForms()
		case (space == ns.OfficeOOo || space == ns.Office) && local == "annotation":
			// LibreOffice writes officeooo:annotation.
			r.annotation(ctxt{}, &comments)
		default:
			s.Skip()
		}
	}
	r.page = outer
	use.items = items
	// The slide is named by its title: the whole text of the first title
	// frame that has some, its paragraphs joined with a space, its white
	// space collapsed, as go-fast-ooxml names a slide.
	for _, it := range items {
		if !it.title {
			continue
		}
		var title []string
		for _, b := range it.blocks {
			if b.Kind == gofastcore.KindHeading && b.Text != "" {
				title = append(title, b.Text)
			}
		}
		if len(title) > 0 {
			part.Name = r.label(strings.Join(strings.Fields(strings.Join(title, " ")), " "))
			break
		}
	}
	part.Blocks = r.arrange(nil, items, use.w, use.h)
	use.ownEnd = len(part.Blocks)
	part.Blocks = append(part.Blocks, notes...)
	use.notesEnd = len(part.Blocks)
	part.Blocks = append(part.Blocks, comments...)
	if part.Name == "" {
		part.Name = r.name(name)
	}
	r.finish(&part, what)
	return part, use
}

// notesPage reads presentation:notes, whose Start is current: the
// speaker's notes of slide n, as go-fast-ooxml reads a notes page:
// speaker notes are text with its formatting. The text of every shape on
// it is a note of type speaker for each paragraph (a list item's label is
// not given, as go-fast-ooxml gives none), in the order core's order puts
// the shapes in; a table is a table, and a comment or a footnote a block
// of its own. A picture, a chart, another object or a sound or video on
// it is counted in input.unread_content by kind ("picture in speaker
// notes"), not given (notesFrame). The picture of the slide
// (draw:page-thumbnail) and the date and page number placeholders, which
// are filled in when the notes are printed, are not read. A header or
// footer placeholder the page has of its own is a header or footer block
// after the notes, its fields filled as the notes page says, hidden where
// its style switches it off. The boxes of a notes page are not the
// slide's: its blocks have none.
func (r *reader) notesPage(n int, use *slideUse) []gofastcore.Block {
	s := &r.s
	st := r.set.Box(r.sc, "drawing-page", r.attr(ns.Draw, "style-name"))
	use.notes = true
	use.notesOff = st.HFOff
	use.notesFields = r.declsOf()
	w, h, _ := r.set.PageSize(use.master, true)
	pg := &pageInfo{w: w, h: h, fields: use.notesFields}
	pg.fields[fieldNumber] = strconv.Itoa(n)
	outer := r.page
	r.page = pg
	r.inNotes = true
	defer func() { r.inNotes = false }()
	var items []item
	var hf []gofastcore.Block
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		if s.Space() != ns.Draw || string(s.Local()) == "page-thumbnail" {
			s.Skip()
			continue
		}
		class := r.attr(ns.Presentation, "class")
		if f, ok := placeholderClass(class); ok {
			if f == fieldDateTime || f == fieldNumber {
				s.Skip()
				continue
			}
			var blocks []gofastcore.Block
			r.drawing(ctxt{}, &blocks)
			kind := gofastcore.KindFooter
			if f == fieldHeader {
				kind = gofastcore.KindHeader
			}
			for _, b := range furniture(blocks, kind) {
				if use.notesOff[f] {
					whole(&b, gofastcore.DisplayHidden)
				}
				hf = append(hf, b)
				use.ownHF[f] = true
			}
			continue
		}
		it := item{}
		r.drawing(ctxt{}, &it.blocks)
		if len(it.blocks) > 0 {
			items = append(items, it)
		}
	}
	r.page = outer
	out := r.arrange(nil, items, w, h)
	kept := out[:0]
	for _, b := range out {
		switch {
		case b.Kind == gofastcore.KindThematicBreak:
			// A break in the notes is not one in the document.
			r.budget.Return(cost(&b))
			continue
		case b.Table == nil && b.Image == nil && !apart(&b):
			// A list item's label is not given, as go-fast-ooxml gives a
			// paragraph of speaker notes: its text, with its formatting.
			r.budget.Return(int64(len(b.Marker)))
			b.Marker, b.Ordered = "", false
			b.Kind, b.Level = gofastcore.KindNote, 0
			b.Attrs = map[string]string{gofastcore.AttrNoteType: gofastcore.NoteSpeaker}
		}
		kept = append(kept, b)
	}
	kept = append(kept, hf...)
	for i := range kept {
		kept[i].Loc.BBox = gofastcore.Rect{} // a printed page's places are not the slide's
	}
	return kept
}

// furniture gives blocks of a header or footer placeholder as blocks of
// that kind: paragraphs with their labels in their text, a table as one
// block of tab-separated lines; pictures and notes stay as they are.
func furniture(blocks []gofastcore.Block, kind gofastcore.Kind) []gofastcore.Block {
	out := blocks[:0]
	for _, b := range blocks {
		switch {
		case b.Table != nil:
			if b = furnitureTable(b, kind); b.Text == "" {
				continue
			}
		case b.Image == nil && !apart(&b):
			markerInText(&b)
			b.Kind, b.Level = kind, 0
			delete(b.Attrs, gofastcore.AttrStyle)
		}
		out = append(out, b)
	}
	return out
}

// defaultSlideHeight is the height, in points, of LibreOffice's default
// 16:9 slide (15.75 cm), for a master whose page layout gives none;
// defaultPageHeight that of its default drawing page (A4, 29.7 cm).
const (
	defaultSlideHeight = 15.75 / 2.54 * 72
	defaultPageHeight  = 29.7 / 2.54 * 72
)

// maxRepeated bounds the blocks that slides take from their master
// pages over a presentation, as go-fast-ooxml bounds what slides take
// from their layouts and masters. A variable so that tests can lower it.
var maxRepeated int64 = 1 << 20

// SetMaxRepeatedForTest sets maxRepeated and returns a function that
// restores it. For tests only; not safe while documents are read.
func SetMaxRepeatedForTest(n int64) (restore func()) {
	old := maxRepeated
	maxRepeated = n
	return func() { maxRepeated = old }
}

// masterPage is what a master page puts on the slides that use it.
type masterPage struct {
	// own is its own text and pictures, in reading order: on every
	// slide that shows its objects, before the slide's notes.
	own []gofastcore.Block
	// placeholders are its header, footer, date and number
	// placeholders, their fields marked, read with the slide's own
	// shapes once filled; notesPlaceholders the notes master's header
	// and footer and its own text (field -1), in the order the file
	// stores them, as go-fast-ooxml gives a notes master's, after each
	// notes page.
	placeholders, notesPlaceholders []placeholder
}

// placeholder is a block of a placeholder of a master page, the field
// it shows by its class (fieldHeader and the others), or -1 for the
// notes master's own text.
type placeholder struct {
	field int
	block gofastcore.Block
}

// addMasters reads what the slides' master pages show and gives it on
// every slide that uses the master:
//   - its own text and pictures, on a slide that shows its objects
//     (presentation:background-objects-visible), before the slide's
//     notes, as go-fast-ooxml gives a layout's and master's own text;
//   - its footer, date and page-number placeholders (a header one too),
//     filled as the slide says (the footer and date the slide names, its
//     number, the number of slides), read with the slide's own shapes
//     in reading order, with the reason hidden where the slide's
//     drawing-page style switches them off (presentation:display-footer
//     and the others);
//   - after a slide's notes, the notes master's header and footer
//     placeholders (but one the notes page has of its own) and its own
//     text, filled as the notes page says, as go-fast-ooxml gives the
//     notes master's, on a slide that has a notes page
//     (presentation:notes).
//
// A hidden slide's copy is hidden with the slide. The master's
// placeholders for the title, the outline and the like hold no content.
//
// The master's own text is read, and charged to the text budget, once;
// each further copy, and every placeholder and notes block given, is
// charged again, and the blocks repeated over the presentation are
// bounded by maxRepeated: each slide past that says so, the first with
// the number of slides left without their copy. What bounds left out of
// a master's own content is said on each slide given it.
func (r *reader) addMasters(parts []gofastcore.Part, uses []slideUse, noSlide *gofastcore.Part) {
	want := map[string]int{}
	for i, u := range uses {
		if _, ok := want[u.master]; u.read && u.master != "" && !ok {
			want[u.master] = i
		}
	}
	// A master page no slide uses is read for the stored part when
	// Options.UnusedMasters asks for it, with the whole document only: a
	// slide left out may use it. Otherwise it is not read.
	var unused map[string]bool
	if r.opts.UnusedMasters && r.opts.Parts == (gofastcore.PartRange{}) {
		unused = map[string]bool{}
		for _, u := range uses {
			if u.master != "" {
				unused[u.master] = false // used
			}
		}
	}
	if unused == nil && (len(parts) == 0 || len(want) == 0 && (r.pages || !r.pkg.Has("styles.xml"))) {
		return // no slide, nothing for a handout master to follow
	}
	// The masters are in another stream (or earlier in a flat file):
	// read with a scanner of their own.
	saved := r.s
	r.s = xmlscan.Scanner{}
	// What stops styles.xml is said on the last slide, or with none on
	// the part a presentation with none has (noSlide).
	failIn := noSlide
	if len(parts) > 0 {
		failIn = &parts[len(parts)-1]
	}
	masters, lostIn := r.slideMasters(failIn, want, unused)
	r.pkg.NoteCuts("styles.xml", &r.s.Stats)
	r.s.Release()
	r.s = saved
	left := maxRepeated
	full := false
	var skipped []int // slides whose copy is left out
	said := map[string]bool{}
	count := strconv.Itoa(len(parts))
	for i, u := range uses {
		m := masters[u.master]
		if m == nil || !u.read || i >= len(parts) {
			continue
		}
		p := &parts[i]
		number := strconv.Itoa(p.Number)
		// The placeholders, filled as the slide says.
		vals := u.fields
		vals[fieldNumber], vals[fieldCount] = number, count
		// What the slide is given is gathered in buffers of the reader's,
		// reused from slide to slide: it is copied into the slide's
		// blocks.
		shown := r.shownBuf[:0]
		need := 0
		for _, ph := range m.placeholders {
			if b, ok := fill(ph.block, vals); ok {
				if u.off[ph.field] {
					hideCopy(&b)
				}
				shown = append(shown, b)
				need += int(cost(&b))
			}
		}
		own := r.ownBuf[:0]
		// A page-number field in the master's own text shows the
		// slide's number. A slide that does not show its master's
		// objects is given them all the same, hidden.
		for _, b := range m.own {
			if b, ok := fill(b, vals); ok {
				if !u.objects {
					hideCopy(&b)
				}
				own = append(own, b)
			}
		}
		// A slide whose file writes its notes page (presentation:notes)
		// has the notes master's header, footer and own text after its
		// notes, as go-fast-ooxml gives them for a slide with a notes
		// slide; one with none has no notes page.
		notes := r.notesBuf[:0]
		if u.notes {
			nvals := u.notesFields
			nvals[fieldNumber], nvals[fieldCount] = number, count
			for _, ph := range m.notesPlaceholders {
				if ph.field >= 0 && u.ownHF[ph.field] {
					continue // the notes page has its own
				}
				if b, ok := fill(ph.block, nvals); ok {
					if ph.field >= 0 && u.notesOff[ph.field] {
						hideCopy(&b)
					}
					notes = append(notes, b)
					need += int(cost(&b))
				}
			}
		}
		n := int64(len(shown) + len(notes))
		first := want[u.master] == i
		if !first {
			n += int64(len(own))
			for j := range own {
				need += int(cost(&own[j]))
			}
		}
		switch {
		case n == 0 && len(own) == 0:
			continue
		case full:
			continue
		case left < n:
			skipped = append(skipped, i)
			continue
		case !r.budget.Take(need):
			p.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, textCut)
			r.stopped, full = true, true
			continue
		default:
			left -= n
		}
		blocks := p.Blocks
		out := make([]gofastcore.Block, 0, len(blocks)+len(shown)+len(own)+len(notes))
		if len(shown) > 0 {
			// The placeholders are read with the slide's own shapes,
			// each an item of one block.
			all := append(r.itemBuf[:0], u.items...)
			for k := range shown {
				all = append(all, item{blocks: shown[k : k+1 : k+1]})
			}
			out = r.arrange(out, all, u.w, u.h)
			clear(all)
			r.itemBuf = all[:0]
		} else {
			out = append(out, blocks[:u.ownEnd]...)
		}
		for _, b := range own {
			// A picture gets an Image of its own on each slide, so that
			// its bytes can be left with the first block that shows it
			// and taken from the others.
			if b.Image != nil {
				img := *b.Image
				b.Image = &img
			}
			out = append(out, b)
		}
		out = append(out, blocks[u.ownEnd:u.notesEnd]...)
		out = append(out, notes...)
		out = append(out, blocks[u.notesEnd:]...)
		clear(shown)
		clear(own)
		clear(notes)
		r.shownBuf, r.ownBuf, r.notesBuf = shown[:0], own[:0], notes[:0]
		p.Blocks = out
		p.Warnings = slices.DeleteFunc(p.Warnings, func(w gofastcore.Warning) bool { return w.Code == gofastcore.WarnPartNoText })
		// What bounds left out of the master is left out of every slide
		// that shows it.
		if len(own) > 0 {
			r.heldHits[p.Number] = mergeHits(r.heldHits[p.Number], lostIn[u.master])
			said[u.master] = true
		}
		p.Finish()
	}
	// What the handout master puts on every handout: once, after the
	// first slide's blocks, as go-fast-ooxml and go-fast-msbin give it.
	if h := r.handout; h != nil && len(uses) > 0 && uses[0].read && len(parts) > 0 && !full {
		p := &parts[0]
		vals := h.fields
		vals[fieldNumber], vals[fieldCount] = strconv.Itoa(p.Number), count
		var add []gofastcore.Block
		need := 0
		for _, ph := range h.items {
			if b, ok := fill(ph.block, vals); ok {
				if ph.field >= 0 && h.off[ph.field] {
					hideCopy(&b)
				}
				add = append(add, b)
				need += int(cost(&b))
			}
		}
		switch {
		case len(add) == 0:
		case !r.budget.Take(need):
			p.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, textCut)
			r.stopped = true
		default:
			p.Blocks = append(p.Blocks, add...)
			p.Warnings = slices.DeleteFunc(p.Warnings, func(w gofastcore.Warning) bool { return w.Code == gofastcore.WarnPartNoText })
			p.Finish()
		}
	}
	// Said on each slide it concerns, so that a slide read on its own
	// says it too; the first gives the count.
	for k, i := range skipped {
		msg := fmt.Sprintf("the text of the slide's master page is left out: the slides of the presentation repeat more of it than is kept (%d blocks)", maxRepeated)
		if r.pages {
			msg = fmt.Sprintf("the text of the page's master page is left out: the pages of the drawing repeat more of it than is kept (%d blocks)", maxRepeated)
		}
		if k == 0 {
			if r.pages {
				msg += fmt.Sprintf("; %d pages are left without it", len(skipped))
			} else {
				msg += fmt.Sprintf("; %d slides are left without it", len(skipped))
			}
		}
		parts[i].Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, msg)
	}
	// A master no slide was given: what was lost of it goes on the
	// document. The names are sorted so that the order does not vary.
	names := slices.Sorted(maps.Keys(lostIn))
	for _, name := range names {
		if !said[name] {
			r.hits = mergeHits(r.hits, lostIn[name])
		}
	}
}

// hideCopy declares a copy of a block of a master page hidden, with
// spans and table regions of its own, so that what the master's other
// copies share is left as it is.
func hideCopy(b *gofastcore.Block) {
	if len(b.Spans) > 0 {
		b.Spans = slices.Clone(b.Spans)
	}
	if t := b.Table; t != nil && len(t.Display) > 0 {
		tc := *t
		tc.Display = slices.Clone(t.Display)
		b.Table = &tc
	}
	whole(b, gofastcore.DisplayHidden)
}

// handoutPage is what the handout master puts on every handout: its
// header and footer placeholders and its own text (field -1), in the
// order the file stores them; the header and footer it shows (fields,
// from the declarations it names) and which of them its drawing-page
// style switches off.
type handoutPage struct {
	items  []placeholder
	fields [numFields]string
	off    [style.NumHF]bool
}

// handoutMaster reads style:handout-master, whose Start is current, as
// notesMaster reads a notes master and as go-fast-ooxml reads a .pptx
// handout master: its header and footer placeholders, filled from the
// declarations it names (presentation:use-header-name and
// use-footer-name), hidden where its drawing-page style switches them
// off, and its own text and tables, a header in the upper half of its
// page and a footer in the lower, with what their actions would run. Its
// date and page-number placeholders and the frames of the slides it
// prints are not read; its pictures and objects are neither read nor
// counted, as go-fast-ooxml and go-fast-msbin count none of a handout
// master's.
func (r *reader) handoutMaster() *handoutPage {
	s := &r.s
	h := &handoutPage{fields: r.declsOf()}
	h.off = r.set.Box(r.sc, "drawing-page", r.attr(ns.Draw, "style-name")).HFOff
	w, ht, ok := r.set.HandoutSize()
	if !ok {
		w, ht = 0, defaultPageHeight
	}
	outer := r.page
	r.page = &pageInfo{w: w, h: ht, fields: fieldMarks, template: true}
	r.inNotes, r.onHandout = true, true
	defer func() { r.inNotes, r.onHandout = false, false }()
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		if s.Space() != ns.Draw {
			s.Skip()
			continue
		}
		class := r.attr(ns.Presentation, "class")
		if f, ok := placeholderClass(class); ok && (f == fieldHeader || f == fieldFooter) {
			h.items = append(h.items, r.placeholderItems(f, true)...)
			continue
		}
		if class != "" || r.attr(ns.Presentation, "placeholder") == "true" {
			s.Skip()
			continue
		}
		var blocks []gofastcore.Block
		r.drawing(ctxt{}, &blocks)
		byPlace(blocks, ht)
		for _, b := range blocks {
			r.budget.Return(cost(&b))
			b.Loc.BBox = gofastcore.Rect{} // a printed page's places are not the slide's
			h.items = append(h.items, placeholder{field: -1, block: b})
		}
	}
	r.page = outer
	return h
}

// fill returns a block of a master page with the values of its fields
// in place of their marks (fieldMarks), its spans moved with the text,
// as go-fast-ooxml fills its notes master's slide number; false for one
// left with no text. A picture or a table is given as it is.
func fill(b gofastcore.Block, vals [numFields]string) (gofastcore.Block, bool) {
	if b.Image != nil || b.Table != nil {
		return b, true
	}
	text := b.Text
	if strings.IndexFunc(text, isMark) < 0 {
		return b, true
	}
	spans := slices.Clone(b.Spans)
	for f := numFields - 1; f >= 0; f-- {
		mark, val := fieldMarks[f], vals[f]
		for at := strings.LastIndex(text, mark); at >= 0; at = strings.LastIndex(text[:at], mark) {
			end := at + len(mark)
			text = text[:at] + val + text[end:]
			grow := len(val) - len(mark)
			for j := range spans {
				sp := &spans[j]
				sp.Start = moved(sp.Start, at, end, grow)
				sp.End = moved(sp.End, at, end, grow)
			}
		}
	}
	// The values may leave white space at the ends, or nothing.
	from := len(text) - len(strings.TrimLeftFunc(text, isSpace))
	to := len(strings.TrimRightFunc(text, isSpace))
	if from >= to {
		return b, false
	}
	b.Text = text[from:to]
	b.Spans = gofastcore.AppendSpansIn(spans[:0], spans, from, to, b.Text)
	if len(b.Spans) == 0 {
		b.Spans = nil
	}
	return b, true
}

// isMark reports whether c is one of fieldMarks.
func isMark(c rune) bool { return c >= 0xF8F0 && c <= 0xF8F4 }

// isSpace is white space as core's text conventions mean it.
func isSpace(c rune) bool { return unicode.IsSpace(c) }

// moved returns where the place n of a text is once the bytes from at to
// end are replaced by grow more: after them it moves by grow, within them
// it goes to their start.
func moved(n, at, end, grow int) int {
	switch {
	case n >= end:
		return n + grow
	case n > at:
		return at
	}
	return n
}

// slideMasters reads the master pages named in want from styles.xml.
func (r *reader) slideMasters(part *gofastcore.Part, want map[string]int, unused map[string]bool) (map[string]*masterPage, map[string][]capHit) {
	if !r.pkg.Has("styles.xml") {
		return nil, nil
	}
	c, err := r.pkg.ScanBody("styles.xml", &r.s)
	defer func(m string) { r.member = m }(r.member)
	r.member = "styles.xml" // places in it are in it
	if err != nil {
		return nil, nil
	}
	lost := map[string][]capHit{}
	defer c.Close()
	r.sc = style.Styles
	defer func() { r.sc = style.Content }()
	out := map[string]*masterPage{}
	s := &r.s
	for {
		k := r.next()
		if k == xmlscan.EOF {
			break
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		space, local := s.Space(), string(s.Local())
		switch {
		case space == ns.Office && local == "body":
			return out, lost // a flat file: the master pages came before
		case space == ns.Office && s.Depth() == 2 && local != "master-styles":
			s.Skip()
		case space == ns.Style && local == "handout-master":
			if r.handout == nil && !r.pages {
				r.handout = r.handoutMaster()
			} else {
				s.Skip()
			}
		case space == ns.Style && local == "master-page":
			name := r.attr(ns.Style, "name")
			_, wanted := want[name]
			_, done := out[name]
			if _, seen := unused[name]; unused != nil && !wanted && !seen {
				unused[name] = true // read once
				r.storedMaster(name)
				continue
			}
			if !wanted || done {
				s.Skip()
				continue
			}
			// What bounds leave out of a master is said on the slides
			// that show it.
			// What is lost once for the document (an embedded document,
			// a picture) stays with the document.
			outer := r.hits
			r.hits = nil
			out[name] = r.masterItems(name)
			for _, hit := range r.hits {
				if caps[hit.id].once {
					outer = mergeHits(outer, []capHit{hit})
				} else {
					lost[name] = append(lost[name], hit)
				}
			}
			r.hits = outer
		}
	}
	if err := s.Err(); err != nil && !r.stopped {
		r.noteFailure(part, "styles.xml", err)
	}
	return out, lost
}

// storedMaster reads a style:master-page no slide or page uses, whose
// Start is current, into the stored part: its own text, pictures and
// tables and those of its notes master, as a slide or notes page that
// used it would be given them, with their places in styles.xml, each
// block stored as `master` with the master page's name in `name` (its
// style:display-name, or else its style:name), as go-fast-ooxml and
// go-fast-msbin give a master no slide uses; what the event handlers of
// its shapes would run is with them, as `macro`. Its placeholders are
// filled only by a slide, and are not given; a field in its own text
// shows what the file writes in it, as no slide gives it a number.
func (r *reader) storedMaster(name string) {
	label := r.attr(ns.Style, "display-name")
	if label == "" {
		label = name
	}
	r.storing = true
	m := r.masterItems(name)
	r.storing = false
	blocks := m.own
	for _, ph := range m.notesPlaceholders {
		if ph.field < 0 {
			blocks = append(blocks, ph.block)
		}
	}
	for _, b := range blocks {
		if b.Attrs[gofastcore.AttrStored] == "" {
			attrs := map[string]string{gofastcore.AttrStored: gofastcore.StoredMaster, gofastcore.AttrName: label}
			for k, v := range b.Attrs {
				attrs[k] = v
			}
			b.Attrs = attrs
		}
		r.userVars = append(r.userVars, b) // charged as read
	}
}

// masterItems reads the children of a style:master-page: the shapes that
// are not placeholders, as header text if they stand in the upper half
// of the page and footer text if in the lower, as go-fast-ooxml gives a
// master's, in reading order; its header, footer, date and page-number
// placeholders, their fields marked; and its notes master
// (presentation:notes). The other placeholders (title, outline, and the
// like) hold no content.
func (r *reader) masterItems(name string) *masterPage {
	s := &r.s
	m := &masterPage{}
	w, h, ok := r.set.PageSize(name, false)
	if !ok {
		w, h = 0, defaultSlideHeight
		if r.pages {
			h = defaultPageHeight
		}
	}
	outer := r.page
	r.page = r.masterInfo(w, h)
	var items []item
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		switch {
		case s.Space() == ns.Presentation && string(s.Local()) == "notes":
			r.notesMaster(name, m)
		case s.Space() != ns.Draw:
			s.Skip() // forms
		default:
			class := r.attr(ns.Presentation, "class")
			if f, ok := placeholderClass(class); ok {
				m.placeholders = append(m.placeholders, r.placeholderItems(f, false)...)
				continue
			}
			if class != "" || r.attr(ns.Presentation, "placeholder") == "true" {
				s.Skip() // the title, the outline and the like
				continue
			}
			it := item{}
			r.drawing(ctxt{}, &it.blocks)
			byPlace(it.blocks, h)
			if len(it.blocks) > 0 {
				items = append(items, it)
			}
		}
	}
	r.page = outer
	m.own = r.arrange(nil, items, w, h)
	return m
}

// placeholderItems reads a header, footer, date or page-number
// placeholder of a master or notes master, whose Start is current, as
// blocks of a header (one for a header) or footer, their fields marked.
// Each is charged when a slide is given it: what reading charged is
// given back.
func (r *reader) placeholderItems(field int, paper bool) []placeholder {
	var blocks []gofastcore.Block
	r.drawing(ctxt{}, &blocks)
	kind := gofastcore.KindFooter
	if field == fieldHeader {
		kind = gofastcore.KindHeader
	}
	var out []placeholder
	for _, b := range furniture(blocks, kind) {
		r.budget.Return(cost(&b))
		if paper {
			b.Loc.BBox = gofastcore.Rect{}
		}
		out = append(out, placeholder{field: field, block: b})
	}
	return out
}

// notesMaster reads the presentation:notes of a master page, whose Start
// is current: its header and footer placeholders, and its own text, as a
// header in the upper half of the notes page and a footer in the lower,
// as go-fast-ooxml reads a notes master. Its date and page number, which
// are filled in when the notes are printed, the picture of the slide and
// the notes placeholder are not read. Each is charged when a slide's
// notes are given it.
func (r *reader) notesMaster(name string, m *masterPage) {
	s := &r.s
	w, h, ok := r.set.PageSize(name, true)
	if !ok {
		w, h = 0, defaultPageHeight
	}
	outer := r.page
	r.page = r.masterInfo(w, h)
	r.inNotes = true
	defer func() { r.inNotes = false }()
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		if s.Space() != ns.Draw {
			s.Skip()
			continue
		}
		class := r.attr(ns.Presentation, "class")
		if f, ok := placeholderClass(class); ok && (f == fieldHeader || f == fieldFooter) {
			m.notesPlaceholders = append(m.notesPlaceholders, r.placeholderItems(f, true)...)
			continue
		}
		if class != "" || r.attr(ns.Presentation, "placeholder") == "true" {
			s.Skip()
			continue
		}
		var blocks []gofastcore.Block
		r.drawing(ctxt{}, &blocks)
		byPlace(blocks, h)
		for _, b := range blocks {
			if !r.storing {
				r.budget.Return(cost(&b)) // charged on each notes page
			}
			b.Loc.BBox = gofastcore.Rect{} // a printed page's places are not the slide's
			m.notesPlaceholders = append(m.notesPlaceholders, placeholder{field: -1, block: b})
		}
	}
	r.page = outer
}

// byPlace makes the text of a shape of a master its header, if the
// middle of its box is in the upper half of a page of height h, or its
// footer, as go-fast-ooxml makes a master's.
func byPlace(blocks []gofastcore.Block, h float64) {
	kind := gofastcore.KindFooter
	if box, boxed := boxOf(blocks); boxed && (box.Y0+box.Y1)/2 < h/2 {
		kind = gofastcore.KindHeader
	}
	for i := range blocks {
		b := &blocks[i]
		if b.Table != nil || b.Image != nil || apart(b) {
			continue
		}
		markerInText(b)
		b.Kind, b.Level = kind, 0
		delete(b.Attrs, gofastcore.AttrStyle) // the kind is the place's, not the style's
	}
}

// markerInText puts a block's label into its text, for a block that
// becomes furniture and so has no label of its own.
func markerInText(b *gofastcore.Block) {
	if b.Marker == "" {
		return
	}
	b.MarkerInText()
	b.Ordered = false
}
