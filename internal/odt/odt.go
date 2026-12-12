// Package odt reads the body of an OpenDocument document into parts and
// blocks: a text document (office:text) as one body part of headings,
// paragraphs, lists, tables, frames and text boxes in reading order,
// images, notes, comments, tracked deletions, and the headers and footers
// of its master pages; a spreadsheet (office:spreadsheet) as one part per
// sheet, its used regions as tables; a presentation (office:presentation)
// as one part per slide, with the text of its master page and its speaker
// notes; a drawing (office:drawing) as one part per page, with the text
// of its master page. Embedded formulas and charts become blocks, form controls
// paragraphs, and other embedded documents children. Values the document
// keeps and never shows go to the stored part.
//
// The streams are read once, front to back, with the streaming scanner.
// Every block is charged to the text budget as it is made, and a block
// that does not fit stops the reading there.
package odt

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/order"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/meta"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
	"github.com/go-fast-docs/go-fast-odf/internal/num"
	"github.com/go-fast-docs/go-fast-odf/internal/odpkg"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// Config holds the settings of the public Extractor that concern text
// documents.
type Config struct {
	// MaxCells bounds the table cells kept from the document; negative
	// means no limit.
	MaxCells int64
	// Lost is what bounds left out of the metadata and manifest, said
	// on the document.
	Lost Lost
	// Custom are the document's user-defined properties, which go first
	// in the stored part.
	Custom []meta.Property
}

// Result is what reading the document gave.
type Result struct {
	// Kind is the body element's local name: "text", "spreadsheet",
	// "presentation", "drawing", or another this package does not read (Parts is
	// then empty), or "" if the stream has no body.
	Kind string
	// Failed: content.xml could not be read as far as its body (it is
	// damaged, cut short or not XML), so what kind of document it holds
	// is not known.
	Failed bool
	// Parts are the body of a text document, the sheets of a spreadsheet,
	// the slides of a presentation, the pages of a drawing. Stored is the stored part, or nil.
	Parts  []gofastcore.Part
	Stored *gofastcore.Part
	// Children are the embedded documents handed to Options.Child.
	Children []*gofastcore.Document
	// Warnings concern the document as a whole.
	Warnings []gofastcore.Warning
	// Active counts the active content of the body by kind: scripts,
	// links and fields that run macros, event handlers, DDE connections.
	Active Actives
	// Removed counts the control characters removed from the text.
	Removed int
	// External counts the references to files or addresses outside the
	// document by kind; Warnings has their input.external_reference.
	External Refs
	// UnreadPictures are the members of pictures whose bytes, asked for
	// with Options.ImagesData, could not be read (damaged, missing, or
	// not opened by the password), each once, the first 16;
	// UnreadPictureCount counts them all.
	UnreadPictures     []UnreadPicture
	UnreadPictureCount int
}

var errStop = errors.New("odt: reading stopped")

// ctxt is what a block inherits from where it stands.
type ctxt struct {
	hidden gofastcore.Display // reasons the file declares for all of it
	list   *listCtx           // the list it is in, if any
	// link is the address of the link a drawing is in (draw:a, or text:a
	// around a drawing in a paragraph), whatever Options.Spans says: a
	// picture there links to it (Image.Href).
	link string
	// cell says that the paragraphs are a spreadsheet cell's: the white
	// space that text:s, text:tab and text:line-break state at the ends
	// of a paragraph is kept, as it is the cell's text (core's
	// blocktext.Builder.KeepStated). A table or a drawing inside does not
	// take it: its paragraphs are blocks.
	cell bool
}

type reader struct {
	ctx    context.Context
	pkg    *odpkg.Package
	set    *style.Set
	opts   *gofastcore.Options
	budget *gofastcore.TextBudget
	s      xmlscan.Scanner
	sc     style.Scope
	// at is where the element whose Start was just read (by next) begins
	// in the stream; member is the stream being read ("content.xml",
	// "styles.xml"), whose bytes the places of its blocks are in, and
	// partPath the Path of the part being built (Location.Path is given
	// where they differ). In a flat file the streams are the file itself,
	// and places name none.
	at               int64
	member, partPath string
	// partNo is the number of the part being read, which a frame's
	// embedded document stands in (Source.Origin); 0 where none (master
	// pages, which every slide shares).
	partNo int

	stopped  bool
	limitMsg string
	removed  int
	clamped  int
	tracked  bool

	maxCells int64
	cells    int64

	hits []capHit // what fixed bounds left out of the part being read
	// heldHits, while a presentation is read, keeps what bounds left out of
	// each slide (by number) until its master's content is added, so
	// that both are said in one warning per bound.
	heldHits map[int][]capHit
	// pages: the body is office:drawing, whose draw:page elements are
	// pages, not slides.
	pages bool
	// page, while a slide, a drawing's page, a master page or a notes
	// page is read, is that page: its size, and the values of its fields.
	page *pageInfo
	// Buffers reused from page to page while slides are read (arrange,
	// addMasters).
	orderBuf                   []order.Item
	itemBuf                    []item
	shownBuf, ownBuf, notesBuf []gofastcore.Block
	// inNotes: a notes page or a notes master is being read, whose
	// pictures and objects are counted, not given (notesFrame).
	inNotes bool
	// onHandout: the handout master is being read (handoutMaster), as a
	// notes master is, with inNotes.
	onHandout bool
	// storing: a master page no slide or page uses is being read for
	// the stored part (storedMaster): its fields keep what the file
	// writes in them, and its notes master's own text is charged once.
	storing bool
	// handout is what the handout master puts on the first slide
	// (handoutMaster), if it has been read.
	handout *handoutPage
	// decls are a presentation's header, footer and date declarations,
	// by name (fieldHeader, fieldFooter, fieldDateTime).
	decls [3]map[string]string

	deletions map[string]*deletion
	usedDel   map[string]bool
	userVars  []gofastcore.Block

	lists    listState
	outline  counters
	images   map[string]imageInfo
	dataSent map[string]bool
	// The members of pictures whose bytes could not be read: each once,
	// the first maxUnreadPictures named.
	unreadSeen  map[string]bool
	unreadPics  int
	unreadNamed []UnreadPicture

	external    Refs
	acts        Actives
	bodyModules []style.Module      // modules of macros an office:scripts in the body holds
	modulesPast int                 // modules past the bound on them, not kept
	scriptsRead map[string]bool     // the members read as the code of a text:script
	unread      []gofastcore.Unread // content not read, by kind, in the order met
	validations map[string]validation
	dbRanges    []dbRange // database ranges with a header row
	delOrder    []string  // deletion ids in document order

	seq int // counts block-level elements

	cur  *para // the paragraph being read, if any
	held int   // bytes held by the paragraphs cur stands in
	// Paragraphs read and done with, their buffers kept for the next;
	// one read within another takes its own.
	freeParas []*para

	rowCells   []sheetCell        // sheetRow's buffer of a row's cells
	cellStyles cellStyles         // the cell styles resolved last (cellStyle)
	lastPara   lastStyle          // the last paragraph style resolved (paraStyle)
	cellBlocks []gofastcore.Block // sheetRow's buffer of a cell's blocks

	// A text document's body (textBody) is read into body; spill moves
	// what body holds to spilled from time to time, so that the body is
	// never grown, and copied, as one array. holding counts the readers
	// at work that hold an index into the blocks they write to (drawing).
	body    *[]gofastcore.Block
	spilled [][]gofastcore.Block
	holding int

	seenObjects  map[string]bool
	children     []*gofastcore.Document
	controls     map[string]*control
	controlOrder []string
	heldEvents   int // the event handlers controls hold (holdEvents)
	tick         int
	nest         int // levels of nesting being read as structure (enter)
}

// Read reads content.xml (and styles.xml for headers and footers).
func Read(ctx context.Context, pkg *odpkg.Package, set *style.Set, opts *gofastcore.Options, cfg Config) (*Result, error) {
	r := &reader{
		ctx: ctx, pkg: pkg, set: set, opts: opts, member: "content.xml",
		budget:    gofastcore.TextBudgetFrom(ctx),
		maxCells:  cfg.MaxCells,
		deletions: map[string]*deletion{},
		usedDel:   map[string]bool{},
		images:    map[string]imageInfo{},
		dataSent:  map[string]bool{},

		seenObjects: map[string]bool{},
		controls:    map[string]*control{},
	}
	r.lists.init()
	res := &Result{}

	// The scanner's window goes back for the next document once all is
	// read (deferred first, so run last).
	defer r.s.Release()
	c, err := pkg.ScanBody("content.xml", &r.s)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	// What the scanner's bounds cut, said by the caller (run before the
	// scanner is released).
	defer func() { pkg.NoteCuts("content.xml", &r.s.Stats) }()
	r.sc = style.Content
	// The properties come first in the stored part; the scanner is set,
	// so that a budget they spend stops it as any other.
	r.customProperties(cfg.Custom)
	serr := set.Read(&r.s, style.Content)
	if serr == nil {
		for res.Kind == "" {
			k := r.s.Next()
			if k == xmlscan.EOF {
				break
			}
			if k == xmlscan.Start && r.s.Depth() == 3 && r.s.Space() == ns.Office {
				res.Kind = clean.Label(string(r.s.Local()))
			}
		}
	}
	res.Failed = res.Kind == "" && (serr != nil || r.s.Err() != nil)
	switch res.Kind {
	case "spreadsheet":
		res.Parts = r.spreadsheet(serr)
	case "presentation":
		res.Parts = r.presentation(serr)
	case "drawing":
		r.pages = true
		res.Parts = r.presentation(serr)
	case "text", "":
		res.Parts = []gofastcore.Part{r.textBody(serr)}
	default:
		return res, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.unplacedControls()
	// The event handlers of the document (in office:scripts) and of its
	// styles, in the stored part.
	r.events(set.Active.Events, set.Active.EventsPast, nil)
	r.lost(capModules, int64(set.Active.ModulesPast+r.modulesPast))
	r.macros(append(set.Active.Modules, r.bodyModules...))
	// Said with those removed from the metadata, in one warning.
	res.Removed = r.removed
	// What the metadata and manifest lost, with what the body lost that
	// belongs to no part: one warning per bound.
	r.lost(capMetaValue, cfg.Lost.MetaValues)
	r.lost(capKeywords, cfg.Lost.Keywords)
	r.lost(capUserDefined, cfg.Lost.UserDefined)
	r.lost(capLabel, cfg.Lost.Labels)
	r.lost(capAddress, cfg.Lost.Addresses)
	r.sayLost(nil, &res.Warnings)
	res.Children = r.children
	if len(r.userVars) > 0 {
		// What the file keeps and shows nowhere, with no reason: it is
		// where it came from that this part records.
		st := &gofastcore.Part{Kind: gofastcore.PartStored, Number: len(res.Parts) + 1, Blocks: r.userVars}
		// Pictures alone (a master page's no slide uses) are image_only.
		if !slices.ContainsFunc(st.Blocks, func(b gofastcore.Block) bool { return b.Kind != gofastcore.KindImage }) {
			st.Warn(gofastcore.SeverityWarning, gofastcore.WarnPartImageOnly, "")
		}
		st.Finish()
		res.Stored = st
	}
	res.Active = r.acts
	res.External = r.external
	res.UnreadPictures, res.UnreadPictureCount = r.unreadNamed, r.unreadPics
	if n := r.external.Total(); n > 0 {
		res.Warnings = append(res.Warnings, gofastcore.Warning{Code: gofastcore.WarnInputExternalReference, Severity: gofastcore.SeverityWarning,
			Message: gofastcore.ExternalReferenceMessage(n, r.external.Detail())})
	}
	// One warning for all the kinds, worded as every go-fast library
	// words it.
	if msg := gofastcore.UnreadContentMessage(r.unread); msg != "" {
		res.Warnings = append(res.Warnings, gofastcore.Warning{Code: gofastcore.WarnInputUnreadContent, Severity: gofastcore.SeverityWarning,
			Message: msg})
	}
	return res, nil
}

// addUnread counts a piece of content that is not read, of the kind named
// one for a single piece and many for any other number.
func (r *reader) addUnread(one, many string) {
	if r.onHandout {
		// What the handout master holds that is not read is not
		// counted, as go-fast-ooxml and go-fast-msbin count none of a
		// handout master's.
		return
	}
	for i := range r.unread {
		if r.unread[i].One == one {
			r.unread[i].N++
			return
		}
	}
	r.unread = append(r.unread, gofastcore.Unread{N: 1, One: one, Many: many})
}

// textBody reads the body of a text document, whose office:text element
// is current, into its one part, with the headers and footers of its
// master pages.
func (r *reader) textBody(serr error) gofastcore.Part {
	part := gofastcore.Part{Kind: gofastcore.PartBody, Number: 1}
	r.partNo = 1
	if !r.pkg.Flat() {
		part.Path = "content.xml" // its blocks' places are in it
	}
	r.member, r.partPath = "content.xml", part.Path
	var body []gofastcore.Block
	r.body = &body
	if serr == nil && r.s.Depth() == 3 {
		r.blocks(ctxt{}, &body)
		serr = r.s.Err()
	}
	r.noteFailure(&part, "content.xml", serr)
	// Deletions nothing in the body points at are kept, at the end.
	if !r.stopped {
		for _, id := range r.deletionOrder() {
			r.useDeletion(id, &body)
		}
	}
	r.body = nil
	// The headers and footers are in another stream (or further on in a
	// flat file): read with a scanner of their own.
	var headers, footers []gofastcore.Block
	if !r.stopped && r.ctx.Err() == nil {
		saved := r.s
		r.s = xmlscan.Scanner{}
		headers, footers = r.masterPages(&part)
		r.pkg.NoteCuts("styles.xml", &r.s.Stats)
		r.s.Release()
		r.s = saved
	}
	part.Blocks = r.joinBody(headers, body, footers)
	r.finish(&part, "document body")
	return part
}

// spillLen is how many blocks the body holds before spill moves them
// (some 1 MiB of them). Tests set it lower.
var spillLen = 1 << 12

// spill moves the blocks of a text document's body read so far, once
// there are spillLen of them, to r.spilled, and starts the body again,
// when dst is the body and no reader at work holds an index into it.
// Grown by append to its end as one array, a body of many blocks was
// copied at each growth, the old array and the new held at once, then
// copied once more into the part, after the headers: under a
// decompression limit of 16 MiB, a body of 229,786 short paragraphs
// (54 MiB of blocks) took 333 MiB of arrays to grow, the last of them
// 68 MiB, and 54 MiB more for the part.
func (r *reader) spill(dst *[]gofastcore.Block) {
	if dst != r.body || r.holding > 0 || len(*dst) < spillLen {
		return
	}
	r.spilled = append(r.spilled, *dst)
	*dst = make([]gofastcore.Block, 0, spillLen)
}

// joinBody returns the blocks of a text document's body part: the
// headers, the body (what spill moved, then the rest) and the footers.
// A body spill did not move is the part's array, the headers moved in
// before its blocks rather than all copied into a new one, which would
// hold the body twice; a body it moved is copied once into an array of
// the part's length.
func (r *reader) joinBody(headers, body, footers []gofastcore.Block) []gofastcore.Block {
	if len(r.spilled) == 0 {
		return append(slices.Insert(body, 0, headers...), footers...)
	}
	n := len(headers) + len(body) + len(footers)
	for _, s := range r.spilled {
		n += len(s)
	}
	out := make([]gofastcore.Block, 0, n)
	out = append(out, headers...)
	for i, s := range r.spilled {
		out = append(out, s...)
		r.spilled[i] = nil // free to go as the copy goes on
	}
	r.spilled = nil
	out = append(out, body...)
	return append(out, footers...)
}

// finish adds the warnings a part's reading gave rise to and finishes it
// (gofastcore.Part.Finish).
func (r *reader) finish(part *gofastcore.Part, what string) {
	if r.stopped && r.limitMsg != "" {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, r.limitMsg)
		r.limitMsg = "" // said once, on the part where it happened
	}
	if r.tracked {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextTrackedChanges, "the document has tracked changes; its text is given as if all were accepted, and deleted text is kept in notes")
		r.tracked = false
	}
	if r.clamped > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnHeadingLevelClamped, fmt.Sprintf("%d headings deeper than level 6", r.clamped))
		r.clamped = 0
	}
	held := false
	if r.heldHits != nil {
		if own := r.takeHits(); len(own) > 0 {
			r.heldHits[part.Number] = own
			held = true
		}
	} else {
		r.sayLost(part, nil)
	}
	if len(part.Blocks) == 0 && len(part.Warnings) == 0 && !held {
		// Info: nothing is missing from the output (core's rule).
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "the "+what+" has no text and no images")
	}
	part.Finish()
}

// noteFailure turns the error that ended a stream into a warning.
func (r *reader) noteFailure(part *gofastcore.Part, name string, err error) {
	switch {
	case err == nil, errors.Is(err, errStop):
	case errors.Is(err, odpkg.ErrBudget):
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.DecodeLimitMessage("the document is cut off in "+name))
		r.stopped = true
	default:
		msg := clean.Label(name + " could not be read to its end: " + err.Error())
		// One warning a part (core's rule): a second stream that fails
		// is said in the first's.
		for i := range part.Warnings {
			if w := &part.Warnings[i]; w.Code == gofastcore.WarnPartFailed {
				w.Message += "; " + msg
				return
			}
		}
		part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, msg)
	}
}

// stop ends the reading because a limit was reached.
func (r *reader) stop(msg string) {
	if !r.stopped {
		r.stopped = true
		r.limitMsg = msg
	}
	r.s.Abort(errStop)
}

// textCut is the message of the limit.exceeded a full text budget
// raises, worded by core as every library words it.
var textCut = gofastcore.TextLimitMessage("the document is cut off there")

// emit charges a block to the budget and appends it. It reports false,
// and stops the reading, if the block does not fit.
func (r *reader) emit(dst *[]gofastcore.Block, b gofastcore.Block) bool {
	if r.stopped {
		return false
	}
	if !r.budget.Take(int(cost(&b))) {
		r.stop(textCut)
		return false
	}
	*dst = append(*dst, b)
	return true
}

// newPart charges a part (a slide, a page, a sheet) to the decompression
// budget, BlockCost, before it is made. A file decides how many parts
// there are as freely as how many blocks: an empty slide is a dozen bytes
// of XML and costs memory whatever it holds, so that a stream of empty
// parts would hold some hundred times the decompressed bytes it took.
// newPart reports false, and stops the reading there, when the budget has
// run out.
func (r *reader) newPart() bool {
	if r.stopped {
		return false
	}
	if !r.pkg.Charge(gofastcore.BlockCost) {
		r.stop(gofastcore.DecodeLimitMessage("the document is cut off in content.xml"))
		return false
	}
	return true
}

// cost is what emit charged for a block: an image's link counts as a
// link target over text does.
func cost(b *gofastcore.Block) int64 {
	n := gofastcore.BlockCost + len(b.Text) + len(b.Marker)
	if b.Image != nil {
		n += len(b.Image.Href)
	}
	return int64(n)
}

// alive checks for cancellation now and then.
func (r *reader) alive() bool {
	if r.stopped {
		return false
	}
	r.tick++
	if r.tick&255 == 0 && r.ctx.Err() != nil {
		r.stopped = true
		r.s.Abort(errStop)
		return false
	}
	return true
}

func (r *reader) attr(space xmlscan.Space, local string) string {
	v, _ := r.s.Attr(space, local)
	return string(v)
}

// skipped are elements at block level that hold no content to read here.
var skipped = map[string]bool{
	"sequence-decls": true, "variable-decls": true,
	"soft-page-break": true, "bookmark": true, "bookmark-start": true, "bookmark-end": true,
	"alphabetical-index-auto-mark-file": true, "change-start": true, "change-end": true,
}

// blocks reads the children of the current element as block-level
// content, until the element ends.
func (r *reader) blocks(c ctxt, dst *[]gofastcore.Block) {
	if !r.enter() {
		r.flat(c, dst)
		return
	}
	defer r.leave()
	s := &r.s
	depth := s.Depth()
	for {
		r.spill(dst)
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		r.seq++
		space, local := s.Space(), string(s.Local())
		switch space {
		case ns.Text:
			switch {
			case local == "p":
				r.paragraph(c, false, nil, dst)
			case local == "h":
				r.paragraph(c, true, nil, dst)
			case local == "list":
				r.list(c, dst)
			case local == "numbered-paragraph":
				r.numberedParagraph(c, dst)
			case local == "section":
				r.section(c, dst)
			case local == "tracked-changes":
				r.trackedChanges()
			case local == "user-field-decls":
				r.userFields()
			case local == "dde-connection-decls":
				r.ddeDecls()
			case local == "change":
				r.useDeletion(r.attr(ns.Text, "change-id"), dst)
			case skipped[local], strings.HasSuffix(local, "-source"):
				s.Skip()
			default:
				// Indexes, their bodies and titles, and wrappers this
				// reader does not know: their content is read.
				r.blocks(c, dst)
			}
		case ns.Table:
			if local == "table" {
				r.table(c, dst)
			} else {
				r.blocks(c, dst)
			}
		case ns.Draw:
			r.drawing(c, dst)
		case ns.Office:
			switch local {
			case "forms":
				r.readForms()
			case "event-listeners", "scripts":
				// A shape's or a text box's handlers, after its blocks.
				r.countActive(dst)
			case "dde-source":
				r.dde(nil)
			case "annotation":
				r.annotation(c, dst)
			default:
				r.blocks(c, dst)
			}
		case ns.Script:
			// An event handler outside office:event-listeners.
			r.event(dst)
		default:
			r.blocks(c, dst)
		}
	}
}

// section reads text:section.
func (r *reader) section(c ctxt, dst *[]gofastcore.Block) {
	switch r.attr(ns.Text, "display") {
	case "none":
		c.hidden |= gofastcore.DisplayHidden
	case "condition":
		// Hidden when its condition holds. Conditions are never
		// evaluated: the section is reported hidden only where the file
		// records it so (text:is-hidden="true").
		if r.attr(ns.Text, "is-hidden") == "true" {
			c.hidden |= gofastcore.DisplayHidden
		}
	}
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
		if s.Space() == ns.Text && (string(s.Local()) == "section-source" || string(s.Local()) == "dde-source") {
			switch {
			case string(s.Local()) == "dde-source":
				// A section that takes its content from another program
				// by DDE: active content, as a DDE field is in the Word
				// libraries (core's fieldcode), not an outside reference.
				r.dde(dst)
				continue
			case r.attr(ns.XLink, "href") != "":
				r.external[RefSection]++
			}
			s.Skip()
			continue
		}
		// Hand the rest to the block reader: it starts at this element.
		r.blockAt(c, dst)
		r.blocks(c, dst)
		return
	}
}

// blockAt reads the element whose Start is current as block content.
func (r *reader) blockAt(c ctxt, dst *[]gofastcore.Block) {
	if !r.enter() {
		r.flat(c, dst)
		return
	}
	defer r.leave()
	s := &r.s
	r.seq++
	space, local := s.Space(), string(s.Local())
	switch {
	case space == ns.Text && local == "p":
		r.paragraph(c, false, nil, dst)
	case space == ns.Text && local == "h":
		r.paragraph(c, true, nil, dst)
	case space == ns.Text && local == "list":
		r.list(c, dst)
	case space == ns.Text && local == "section":
		r.section(c, dst)
	case space == ns.Table && local == "table":
		r.table(c, dst)
	case space == ns.Draw:
		r.drawing(c, dst)
	case space == ns.Office && local == "annotation":
		r.annotation(c, dst)
	case space == ns.Text && (skipped[local] || strings.HasSuffix(local, "-source")):
		s.Skip()
	default:
		r.blocks(c, dst)
	}
}

// customProperties gives the document's user-defined properties as
// paragraphs of the stored part, with the stored kind custom_property
// and the property's name in Attrs["name"], as every go-fast library
// gives a property the author or a program defined. Each records the
// place of its meta:user-defined element in meta.xml.
func (r *reader) customProperties(props []meta.Property) {
	for _, p := range props {
		text := p.Value
		if text == "" {
			// No value: the name alone, as go-fast-ooxml gives such a
			// property.
			text = p.Name
		}
		b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text,
			Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredCustomProperty, gofastcore.AttrName: p.Name},
			Loc:   r.memberLoc("meta.xml", p.Offset, p.Offset+p.Length)}
		if !r.budget.Take(len(p.Name)) || !r.emit(&r.userVars, b) {
			r.stop(textCut)
			return
		}
	}
}

// ddeDecls reads text:dde-connection-decls: each connection to another
// program by DDE (text:dde-connection-decl), which text:dde-connection
// fields show the data of, is active content, as a DDE field is in the
// Word libraries (core's fieldcode). The fields show the data last
// received, as their text.
func (r *reader) ddeDecls() {
	s := &r.s
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k == xmlscan.Start && s.Space() == ns.Text && string(s.Local()) == "dde-connection-decl" {
			r.dde(nil)
		}
	}
}

// userFields reads text:user-field-decls: values the document stores for
// its fields, kept in the stored part.
func (r *reader) userFields() {
	s := &r.s
	depth := s.Depth()
	var p pending
	for {
		k := r.next()
		r.endPending(&p, k)
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start || s.Space() != ns.Text || string(s.Local()) != "user-field-decl" {
			continue
		}
		name := r.name(r.attr(ns.Text, "name"))
		value := ""
		for _, a := range []string{"string-value", "value", "date-value", "time-value", "boolean-value"} {
			if v, ok := s.Attr(ns.Office, a); ok {
				value, _ = clean.String(v, clean.Prose)
				break
			}
		}
		text := name + ": " + value
		switch {
		case value == "" && name == "":
			continue
		case value == "":
			text = name
		case name == "":
			text = value
		}
		b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text,
			Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredDocumentVariable}}
		if name != "" {
			b.Attrs[gofastcore.AttrField] = name
		}
		if !r.emit(&r.userVars, b) {
			return
		}
		r.startPending(&p)
	}
}

// ---- paragraphs ----

// run is the formatting in force for a stretch of text.
type run struct {
	eff    style.Resolved // the style, with what it declares about display
	inline gofastcore.Style
	href   string
	// rawLink is the address of the text:a the run is in, as the file
	// writes it, for a drawing there (Image.Href) when href is not kept
	// (no spans).
	rawLink string
	hidden  gofastcore.Display // reasons declared by fields (hidden text) and containers
}

type para struct {
	t         blocktext.Builder // the paragraph's text and spans
	after     []gofastcore.Block
	marker    string
	hasMarker bool
	markerCut bool               // the producer's label was cut at the length of a label
	hidden    gofastcore.Display // the paragraph is hidden (text:hidden-paragraph)
	// bookmark is the name of the bookmark that starts the paragraph
	// (text:bookmark or text:bookmark-start before any text), its
	// anchor when it has no xml:id.
	bookmark string
	cut      bool
	// drawn holds the ranges of after that drawings anchored in the
	// paragraph added (pictures, text boxes): what hides the paragraph
	// hides them.
	drawn [][2]int
}

// paragraph reads text:p or text:h. item, if set, is the list item it
// opens.
func (r *reader) paragraph(c ctxt, heading bool, item *itemCtx, dst *[]gofastcore.Block) {
	s := &r.s
	from := r.at // reading its content sets r.at again
	ps := r.paraStyle()
	var cuts int64     // of the anchor, said if the paragraph is given
	markerCut := false // of the label given, said likewise
	anchor := cutLabel(r.attr(xmlscan.SpaceXML, "id"), &cuts)
	level := 0
	isHeader := false
	if heading {
		if n, err := num.Atoi(strings.TrimSpace(r.attr(ns.Text, "outline-level"))); err == nil && n > 0 {
			level = n
		} else if ps.Outline > 0 {
			level = ps.Outline
		} else {
			level = 1
		}
		level = min(level, 1<<10)
		isHeader = r.attr(ns.Text, "is-list-header") == "true"
		if r.attr(ns.Text, "restart-numbering") == "true" {
			start := 1
			if n, err := num.Atoi(strings.TrimSpace(r.attr(ns.Text, "start-value"))); err == nil && n >= 0 {
				start = n
			}
			r.outline.restart(level, start)
		}
		if anchor == "" {
			anchor = cutLabel(r.attr(ns.Text, "id"), &cuts)
		}
	}
	p := r.newPara()
	defer r.freePara(p)
	p.t.KeepIndent, p.t.KeepStated = c.cell, c.cell
	// A paragraph in a paragraph (a text box anchored in it, a note) has
	// a buffer of its own while the outer one is held: both count.
	outer, held := r.cur, r.held
	if outer != nil {
		r.held += outer.t.Len()
	}
	r.cur = p
	r.inline(p, run{eff: ps}, s.Depth())
	r.cur, r.held = outer, held
	if anchor == "" && p.bookmark != "" {
		// The bookmark that starts the paragraph names it, as go-fast-rtf
		// and go-fast-msbin anchor a paragraph.
		anchor = cutLabel(p.bookmark, &cuts)
	}

	written := p.t.Len()
	text, spans, display := p.t.Finish()
	// White space trimmed off was written all the same (text:s can ask
	// for much of it in few bytes), so it is charged too.
	if waste := written - len(text); waste > 0 && !r.stopped && !r.budget.Take(waste) {
		r.stop(textCut)
	}
	b := gofastcore.Block{Kind: gofastcore.KindParagraph, Loc: r.loc(from)}
	b.Loc.Anchor = anchor
	if text != "" {
		b.Text, b.Spans, b.Display = text, spans, display
	}
	whole(&b, c.hidden|p.hidden)

	switch {
	case heading:
		b.Kind = gofastcore.KindHeading
		if level > 6 {
			b.Attrs = map[string]string{gofastcore.AttrLevel: strconv.Itoa(level)}
			r.clamped++
		}
		b.Level = uint8(min(level, 6))
		switch {
		case item != nil:
			b.Marker, b.Ordered = item.marker()
			markerCut = item.cut
		case !isHeader:
			b.Marker, markerCut = r.outlineMarker(level)
		}
		if p.hasMarker {
			b.Marker, markerCut = p.marker, p.markerCut // as the producer numbered it
		}
	case item != nil:
		b.Kind = gofastcore.KindListItem
		b.Level = uint8(min(item.depth, 255))
		if p.hasMarker {
			b.Marker, markerCut = p.marker, p.markerCut
			_, b.Ordered = item.marker()
		} else {
			b.Marker, b.Ordered = item.marker()
			markerCut = item.cut
		}
	case c.list != nil:
		// A further paragraph of a list item: part of the item, with no
		// label of its own.
		b.Kind = gofastcore.KindListItem
		b.Level = uint8(min(c.list.depth, 255))
		b.Ordered = c.list.ordered()
	case ps.Kind != style.KindNone && ps.Kind != style.KindBreak:
		if k, ok := ps.Kind.StyleKind(); ok {
			styleKind(&b, k)
		}
	}
	if !heading {
		r.thematicBreak(ps, b.Text == "" && len(p.after) == 0, dst)
	}
	if b.Text != "" {
		if !r.emit(dst, b) {
			return
		}
		if markerCut {
			cuts++
		}
		r.lost(capLabel, cuts)
	}
	// The drawings anchored in the paragraph are hidden by what hides
	// it: its section, a hidden-paragraph field. Stored data among their
	// blocks (a field code in a text box) takes no reason.
	if h := c.hidden | p.hidden; h != 0 {
		for _, d := range p.drawn {
			for i := d[0]; i < d[1]; i++ {
				if b := &p.after[i]; b.Attrs[gofastcore.AttrStored] == "" {
					whole(b, h)
				}
			}
		}
	}
	// What stands after the paragraph was charged when it was read.
	*dst = append(*dst, p.after...)
	if p.cut {
		r.stop(textCut)
	}
}

// paraStyle returns the resolved style of the current text:p or text:h
// (text:style-name). The last one resolved is kept: paragraphs one after
// another, and the cells of a sheet, mostly share one.
func (r *reader) paraStyle() style.Resolved {
	raw, _ := r.s.Attr(ns.Text, "style-name")
	if l := &r.lastPara; l.ok && l.sc == r.sc && string(raw) == l.name {
		return l.box
	}
	name := string(raw) // one string, for the lookup and the cache
	box := r.set.Para(r.sc, name)
	r.lastPara = lastStyle{name: name, sc: r.sc, box: box, ok: true}
	return box
}

// newPara gives an empty paragraph, from the free list if it has one.
func (r *reader) newPara() *para {
	n := len(r.freeParas)
	if n == 0 {
		return &para{t: blocktext.Builder{Flags: clean.Ligatures}}
	}
	p := r.freeParas[n-1]
	r.freeParas = r.freeParas[:n-1]
	return p
}

// freePara empties a paragraph whose text and blocks were given (copied)
// and puts it on the free list.
func (r *reader) freePara(p *para) {
	clear(p.after)
	p.t.Reset()
	p.t.Flags, p.t.KeepIndent, p.t.KeepStated = clean.Ligatures, false, false
	*p = para{t: p.t, after: p.after[:0], drawn: p.drawn[:0]}
	r.freeParas = append(r.freeParas, p)
}

// styleKind gives a paragraph the kind its paragraph style declares by
// its name, as go-fast-core's KindOfStyle reads it for every library:
// Title a heading of level 1 with Attrs["style"] "title", Subtitle one
// of level 2 with "subtitle", Quotations and the like a quote, Preformatted
// Text and the like code. A heading style ("Heading 1") on a text:p
// declares nothing: OpenDocument writes a heading as text:h, and
// LibreOffice writes a paragraph of a heading style as text:p only once
// its outline level is taken away.
func styleKind(b *gofastcore.Block, k gofastcore.StyleKind) {
	switch {
	case k.Kind == gofastcore.KindHeading && k.Style != "":
		b.Kind, b.Level = gofastcore.KindHeading, k.Level
		b.Attrs = map[string]string{gofastcore.AttrStyle: k.Style}
	case k.Kind == gofastcore.KindQuote:
		b.Kind, b.Level = gofastcore.KindQuote, max(k.Level, 1)
	case k.Kind == gofastcore.KindCode:
		b.Kind = gofastcore.KindCode
	}
}

// thematicBreak emits a break where the file declares one. ODF has no
// element for a rule; LibreOffice writes an HTML <hr> as an empty
// paragraph in its built-in style "Horizontal Line", so an empty paragraph
// in that style (or one inheriting from it) is a native break. An empty
// paragraph with only a bottom border is a border, not a declared break.
func (r *reader) thematicBreak(ps style.Resolved, empty bool, dst *[]gofastcore.Block) {
	if empty && ps.HorizontalLine {
		r.emit(dst, gofastcore.Block{Kind: gofastcore.KindThematicBreak, Origin: gofastcore.OriginNative})
	}
}

// whole adds reasons that apply to all of a block, taking them off its
// spans, where they would say they apply only there (core's
// SetDisplayWhole). A block with no text, table or picture takes none.
func whole(b *gofastcore.Block, h gofastcore.Display) {
	if b.Text == "" && b.Table == nil && b.Image == nil {
		return
	}
	b.SetDisplayWhole(h)
}

// next reads the next token, noting where it begins (r.at): a block
// element's place begins there.
func (r *reader) next() xmlscan.Kind {
	r.at = r.s.Offset()
	return r.s.Next()
}

// loc is the place of the element that began at from and has just ended:
// its bytes in the stream being read, named where it is not the part's.
func (r *reader) loc(from int64) gofastcore.Location {
	l := gofastcore.Location{Offset: from, Length: max(r.s.Offset()-from, 0)}
	if !r.pkg.Flat() && r.member != r.partPath {
		l.Path = r.member
	}
	return l
}

// storedLoc is the place of the element that began at from and has just
// ended, for a block of the stored part: a part with no Path of its own,
// so that the stream is named unless the file is flat.
func (r *reader) storedLoc(from int64) gofastcore.Location {
	return r.memberLoc(r.member, from, r.s.Offset())
}

// memberLoc is the place of the bytes from from to end of a stream of
// the package, for a block of the stored part: the stream is named
// unless the file is flat, whose streams are the file itself. A name
// that cannot be given as a path (gofastcore.PathOK) gives no place,
// since the offsets would not be in the source.
func (r *reader) memberLoc(member string, from, end int64) gofastcore.Location {
	l := gofastcore.Location{Offset: from, Length: max(end-from, 0)}
	if !r.pkg.Flat() {
		if !gofastcore.PathOK(member) {
			return gofastcore.Location{}
		}
		l.Path = member
	}
	return l
}

// pending is a block of the stored part whose element, its Start read,
// is being read on: the block records the element's place once it ends.
type pending struct {
	i, depth int   // the block's index in r.userVars; the element's depth
	from     int64 // where the element begins
	on       bool
}

// startPending makes the block just added to the stored part, whose
// element's Start is current, wait for the element's end.
func (r *reader) startPending(p *pending) {
	*p = pending{i: len(r.userVars) - 1, depth: r.s.Depth(), from: r.at, on: true}
}

// endPending gives the waiting block its place when k, just read, ends
// its element or the stream (up to where the stream was read).
func (r *reader) endPending(p *pending, k xmlscan.Kind) {
	if !p.on || k != xmlscan.EOF && (k != xmlscan.End || r.s.Depth() >= p.depth) {
		return
	}
	if p.i >= 0 && p.i < len(r.userVars) {
		r.userVars[p.i].Loc = r.storedLoc(p.from)
	}
	p.on = false
}

// placeFrom gives the blocks of dst from index start on that have no byte
// place the place of the element that began at from and has just ended.
func (r *reader) placeFrom(dst []gofastcore.Block, start int, from int64) {
	if start >= len(dst) {
		return
	}
	l := r.loc(from)
	for i := start; i < len(dst); i++ {
		if b := &dst[i]; b.Loc.Length == 0 && b.Loc.Offset == 0 {
			b.Loc.Offset, b.Loc.Length, b.Loc.Path = l.Offset, l.Length, l.Path
		}
	}
}
