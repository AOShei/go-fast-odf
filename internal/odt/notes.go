package odt

import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
)

// deletion is text removed by a tracked change, as text:tracked-changes
// keeps it.
type deletion struct {
	order        int
	author, date string
	cuts         int64 // of author and date, at the length of a label
	blocks       []gofastcore.Block
	loc          gofastcore.Location // of the text:deletion element
}

// flatten joins the text blocks read from a note, comment, deletion or
// table cell into one text, one line per block, with their spans and
// hidden reasons. Blocks that are not text (pictures, notes inside them)
// are returned as rest. What emit charged for the joined blocks is given
// back: the text is charged again with the block it becomes. With
// keepBreaks (footnotes and endnotes, which are part of the document's
// text), thematic breaks are returned in rest, to stand after the block.
// Without it they are dropped, as the empty paragraphs they were written
// as: a table cell's text is all it has, and a break inside a comment,
// a speaker's note or a tracked deletion is not a break in the document.
// cell says the blocks are a spreadsheet cell's, read with ctxt.cell: the
// white space their lines keep at the ends of the text is kept.
func (r *reader) flatten(blocks []gofastcore.Block, keepBreaks, cell bool) (text string, spans []gofastcore.Span, all gofastcore.Display, rest []gofastcore.Block) {
	if len(blocks) == 1 {
		// One paragraph with no label and no reasons of its own (most
		// cells): its text as it is.
		b := &blocks[0]
		if b.Table == nil && b.Image == nil && !apart(b) &&
			!(b.Kind == gofastcore.KindThematicBreak && keepBreaks) && b.Marker == "" && len(b.Spans) == 0 && b.DisplayWhole() == 0 {
			r.budget.Return(cost(b))
			return b.Text, nil, 0, nil
		}
	}
	// The blocks are lines of one text, joined by core's Lines: a line
	// hidden whole goes with the line break that sets it apart, so that
	// taking the spans out gives the text shown.
	lines := blocktext.Lines{KeepEnds: cell}
	for i := range blocks {
		b := &blocks[i]
		switch {
		case b.Table != nil:
			lines.AddTable(b.Table, b.DisplayWhole())
		case b.Image != nil, apart(b),
			b.Kind == gofastcore.KindThematicBreak && keepBreaks:
			rest = append(rest, *b)
		default:
			r.budget.Return(cost(b))
			lines.Add(b.Marker, b.Text, b.Spans, b.DisplayWhole())
		}
	}
	text, spans, all = lines.Finish()
	return text, spans, all, rest
}

// note reads text:note. A footnote and an endnote alike follow the
// paragraph they stand in (core's rule 9), though an endnote is printed at
// the end of the document. The citation is the label.
func (r *reader) note(p *para, ru run) {
	s := &r.s
	from := r.at
	var marker string
	var body []gofastcore.Block
	markerCut := false
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start || s.Space() != ns.Text {
			continue
		}
		switch string(s.Local()) {
		case "note-citation":
			label := r.attr(ns.Text, "label")
			v := s.AppendText(nil)
			if label == "" {
				label = string(v)
			}
			marker, _ = clean.String([]byte(label), clean.Prose)
			marker, markerCut = clean.LabelCut(marker)
		case "note-body":
			r.blocks(ctxt{hidden: reasons(&ru) & gofastcore.DisplayHidden}, &body)
		}
	}
	text, spans, all, rest := r.flatten(body, true, false)
	if markerCut && text != "" {
		r.lost(capLabel, 1)
	}
	dst := &p.after
	if text != "" {
		b := gofastcore.Block{Kind: gofastcore.KindFootnote, Marker: marker, Text: text, Spans: spans, Display: all, Loc: r.loc(from)}
		if !r.emit(dst, b) {
			return
		}
	}
	*dst = append(*dst, rest...) // charged when they were read
}

// annotation reads office:annotation: a comment, kept as a note.
func (r *reader) annotation(c ctxt, dst *[]gofastcore.Block) {
	s := &r.s
	from := r.at
	var author, date string
	var cuts int64 // of author and date, said if the comment is given
	var body []gofastcore.Block
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		switch {
		case s.Space() == ns.DC && string(s.Local()) == "creator":
			author = cutName(string(s.AppendText(nil)), &cuts)
		case s.Space() == ns.DC && string(s.Local()) == "date":
			date = cutLabel(string(s.AppendText(nil)), &cuts)
		case s.Space() == ns.Meta && string(s.Local()) == "date-string":
			if date == "" {
				date = cutLabel(string(s.AppendText(nil)), &cuts)
			} else {
				s.Skip()
			}
		default:
			r.blockAt(ctxt{hidden: c.hidden}, &body)
		}
	}
	text, spans, all, rest := r.flatten(body, false, false)
	if text != "" {
		attrs := map[string]string{gofastcore.AttrNoteType: gofastcore.NoteComment}
		r.lost(capLabel, cuts)
		if author != "" {
			attrs[gofastcore.AttrAuthor] = author
		}
		if date != "" {
			attrs[gofastcore.AttrDate] = date
		}
		b := gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Spans: spans, Display: all, Attrs: attrs, Loc: r.loc(from)}
		whole(&b, c.hidden)
		if !r.emit(dst, b) {
			return
		}
	}
	*dst = append(*dst, rest...) // charged when they were read
}

// trackedChanges reads text:tracked-changes, which keeps what each change
// removed. The body holds the text as if the changes were accepted.
func (r *reader) trackedChanges() {
	s := &r.s
	depth := s.Depth()
	var id string
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		switch {
		case s.Space() == ns.Text && string(s.Local()) == "changed-region":
			r.tracked = true
			id = r.attr(ns.Text, "id")
			if id == "" {
				id = r.attr(xmlscan.SpaceXML, "id")
			}
		case s.Space() == ns.Text && string(s.Local()) == "deletion":
			from := r.at
			d := &deletion{order: len(r.deletions)}
			r.readDeletion(d)
			d.loc = r.loc(from)
			if _, dup := r.deletions[id]; !dup {
				r.deletions[id] = d
				r.delOrder = append(r.delOrder, id)
			}
		case s.Space() == ns.Text && (string(s.Local()) == "insertion" || string(s.Local()) == "format-change"):
			s.Skip()
		}
	}
}

func (r *reader) readDeletion(d *deletion) {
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
		if s.Space() == ns.Office && string(s.Local()) == "change-info" {
			cd := s.Depth()
			for {
				k := r.next()
				if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < cd {
					break
				}
				if k != xmlscan.Start {
					continue
				}
				switch {
				case s.Space() == ns.DC && string(s.Local()) == "creator":
					d.author = cutName(string(s.AppendText(nil)), &d.cuts)
				case s.Space() == ns.DC && string(s.Local()) == "date":
					d.date = cutLabel(string(s.AppendText(nil)), &d.cuts)
				default:
					s.Skip()
				}
			}
			continue
		}
		r.blockAt(ctxt{}, &d.blocks)
	}
}

// useDeletion places the note for a deletion where the body marks it.
func (r *reader) useDeletion(id string, dst *[]gofastcore.Block) {
	d, ok := r.deletions[id]
	if !ok || r.usedDel[id] {
		return
	}
	r.usedDel[id] = true
	text, spans, all, rest := r.flatten(d.blocks, false, false)
	d.blocks = nil
	if text != "" {
		attrs := map[string]string{gofastcore.AttrNoteType: gofastcore.NoteDeletion}
		r.lost(capLabel, d.cuts)
		if d.author != "" {
			attrs[gofastcore.AttrAuthor] = d.author
		}
		if d.date != "" {
			attrs[gofastcore.AttrDate] = d.date
		}
		b := gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Spans: spans, Display: all, Attrs: attrs, Loc: d.loc}
		if !r.emit(dst, b) {
			return
		}
	}
	*dst = append(*dst, rest...) // charged when they were read
}

// deletionOrder lists the deletions not yet placed, in document order.
func (r *reader) deletionOrder() []string {
	var ids []string
	for _, id := range r.delOrder {
		if !r.usedDel[id] {
			ids = append(ids, id)
		}
	}
	return ids
}
