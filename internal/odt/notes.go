package odt

import (
	"bytes"
	"unicode"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-core/blocktext"
	"github.com/AOShei/go-fast-core/clean"
	"github.com/AOShei/go-fast-core/xmlscan"
	"github.com/AOShei/go-fast-odf/internal/ns"
)

// deletion is text removed by a tracked change, as text:tracked-changes
// keeps it.
type deletion struct {
	order        int
	author, date string
	cuts         int64 // of author and date, at the length of a label
	blocks       []gofastcore.Block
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
func (r *reader) flatten(blocks []gofastcore.Block, keepBreaks bool) (text string, spans []gofastcore.Span, all gofastcore.Display, rest []gofastcore.Block) {
	if len(blocks) == 1 {
		// One paragraph with no label and no reasons of its own (most
		// cells): its text as it is.
		b := &blocks[0]
		if b.Table == nil && b.Image == nil && b.Kind != gofastcore.KindNote && b.Kind != gofastcore.KindFootnote &&
			!(b.Kind == gofastcore.KindThematicBreak && keepBreaks) && b.Marker == "" && len(b.Spans) == 0 && b.DisplayWhole() == 0 {
			r.budget.Return(cost(b))
			return b.Text, nil, 0, nil
		}
	}
	// The blocks are lines of one text, joined by core's Lines: a line
	// hidden whole goes with the line break that sets it apart, so that
	// taking the spans out gives the text shown.
	var lines blocktext.Lines
	for i := range blocks {
		b := &blocks[i]
		switch {
		case b.Table != nil:
			text, spans := tableLine(b.Table)
			lines.Add("", text, spans, b.DisplayWhole())
		case b.Image != nil, b.Kind == gofastcore.KindNote, b.Kind == gofastcore.KindFootnote,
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

// tableLine writes a table as lines of tab-separated cells, trimmed, with
// spans for its display regions, so that taking them out gives the table
// shown: a region of whole rows covers each row with the line break that
// sets it apart (the one before it, or after it for the first), one of
// whole columns each cell with its tab (before it, or after it for the
// first column), and any other region its cells' text, as hidden cells
// still stand in the table.
func tableLine(t *gofastcore.Table) (string, []gofastcore.Span) {
	var buf []byte
	at := make([][][2]int, len(t.Rows)) // each cell's text in buf
	cols := 0
	for i, row := range t.Rows {
		if i > 0 {
			buf = append(buf, '\n')
		}
		cols = max(cols, len(row))
		at[i] = make([][2]int, len(row))
		for j, cell := range row {
			if j > 0 {
				buf = append(buf, '\t')
			}
			at[i][j][0] = len(buf)
			buf = append(buf, cell...)
			at[i][j][1] = len(buf)
		}
	}
	from := len(buf) - len(bytes.TrimLeftFunc(buf, unicode.IsSpace))
	to := len(bytes.TrimRightFunc(buf, unicode.IsSpace))
	if from >= to {
		return "", nil
	}
	var spans []gofastcore.Span
	add := func(start, end int, d gofastcore.Display) {
		start, end = max(start, from)-from, min(end, to)-from
		if start < end {
			spans = append(spans, gofastcore.Span{Start: start, End: end, Display: d})
		}
	}
	for _, d := range t.Display {
		r1, c1 := min(d.Row+max(d.RowSpan, 1), len(at)), d.Col+max(d.ColSpan, 1)
		wholeRows := d.Col == 0 && c1 >= cols
		wholeCols := d.Row == 0 && r1 >= len(at)
		for i := d.Row; i < r1; i++ {
			row := at[i]
			if len(row) == 0 {
				continue
			}
			if wholeRows {
				start, end := row[0][0], row[len(row)-1][1]
				if i > 0 {
					start-- // the line break before the row
				} else if i+1 < len(at) {
					end++ // the one after it
				}
				add(start, end, d.Display)
				continue
			}
			for j := d.Col; j < c1 && j < len(row); j++ {
				start, end := row[j][0], row[j][1]
				switch {
				case !wholeCols:
				case j > 0:
					start-- // the tab before the cell
				case j+1 < len(row):
					end++ // the one after it
				}
				add(start, end, d.Display)
			}
		}
	}
	return string(buf[from:to]), spans
}

// note reads text:note: a footnote after the paragraph, an endnote at the
// end of the document. The citation is the label.
func (r *reader) note(p *para, ru run) {
	s := &r.s
	class := r.attr(ns.Text, "note-class")
	var marker string
	var body []gofastcore.Block
	markerCut := false
	depth := s.Depth()
	for {
		k := s.Next()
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
	text, spans, all, rest := r.flatten(body, true)
	if markerCut && text != "" {
		r.lost(capLabel, 1)
	}
	dst := &p.after
	if class == "endnote" {
		dst = &r.endnotes
	}
	if text != "" {
		b := gofastcore.Block{Kind: gofastcore.KindFootnote, Marker: marker, Text: text, Spans: spans, Display: all}
		if !r.emit(dst, b) {
			return
		}
	}
	*dst = append(*dst, rest...) // charged when they were read
}

// annotation reads office:annotation: a comment, kept as a note.
func (r *reader) annotation(c ctxt, dst *[]gofastcore.Block) {
	s := &r.s
	var author, date string
	var cuts int64 // of author and date, said if the comment is given
	var body []gofastcore.Block
	depth := s.Depth()
	for {
		k := s.Next()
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
	text, spans, all, rest := r.flatten(body, false)
	if text != "" {
		attrs := map[string]string{gofastcore.AttrNoteType: gofastcore.NoteComment}
		r.lost(capLabel, cuts)
		if author != "" {
			attrs[gofastcore.AttrAuthor] = author
		}
		if date != "" {
			attrs[gofastcore.AttrDate] = date
		}
		b := gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Spans: spans, Display: all, Attrs: attrs}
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
		k := s.Next()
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
			d := &deletion{order: len(r.deletions)}
			r.readDeletion(d)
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
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start {
			continue
		}
		if s.Space() == ns.Office && string(s.Local()) == "change-info" {
			cd := s.Depth()
			for {
				k := s.Next()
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
	text, spans, all, rest := r.flatten(d.blocks, false)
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
		b := gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Spans: spans, Display: all, Attrs: attrs}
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
