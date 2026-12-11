package odt

import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
)

// Nesting. content.xml and the master pages of styles.xml are scanned
// with xmlscan's DeepNames (odpkg.ScanBody): an element nested deeper than
// the scanner's bound is given as an element, so that the text of a
// paragraph in it is read. The reader reads tables, lists, sections,
// frames, groups, notes, comments and spans inside one another by
// recursion, which the scanner's bound kept within 512 elements and now
// does not: it follows them as such to maxNesting levels, a level being
// one of the readers of what such an element holds in progress (blocks,
// blockAt, list, drawing, inline, tableBody, sheetBody), and reads an
// element nested deeper without recursion (flat, flatInline, flatRows,
// flatSheetRows), so that neither the stack nor the memory a reading
// takes grows with the depth of the file. What each reads so is counted
// in capNesting.

// maxNesting bounds the levels of elements read as structure inside one
// another: a table in a table cell is two (its rows, its cell's content),
// a list in a list item one, a frame in a paragraph two (the frame, its
// text box's content), a span in a span one. Each level is an element at
// least, so that a file nested no deeper than the scanner's bound, which
// is the same, reads as it did before the bound.
const maxNesting = xmlscan.DefaultMaxDepth

// enter counts a level of nesting about to be read as structure. It
// reports false, counting nothing, when maxNesting are being read.
func (r *reader) enter() bool {
	if r.nest >= maxNesting {
		return false
	}
	r.nest++
	return true
}

func (r *reader) leave() { r.nest-- }

// flatSkipped reports whether the element whose Start is current holds
// nothing an element nested past maxNesting gives as text: what a
// reading as structure gives as no text either (deletions, declarations,
// metadata, code, the bytes of a picture or an object, descriptions of
// shapes).
func flatSkipped(s *xmlscan.Scanner) bool {
	local := string(s.Local())
	switch s.Space() {
	case ns.Text:
		switch local {
		case "tracked-changes", "sequence-decls", "variable-decls", "user-field-decls", "dde-connection-decls", "number":
			return true
		}
		return skipped[local] || len(local) > 7 && local[len(local)-7:] == "-source"
	case ns.Table:
		return local == "table-source" || local == "named-expressions"
	case ns.Office:
		switch local {
		case "binary-data", "event-listeners", "scripts", "script", "forms", "dde-source":
			return true
		}
	case ns.DC, ns.Meta, ns.Script, ns.Form, ns.Style, ns.Number, ns.SVG:
		return true
	}
	return false
}

// flat reads the element whose Start is current, nested past maxNesting,
// to its end without recursion: each paragraph and heading in it, at any
// depth, is read by paragraph into dst, its text alone (flatInline);
// tables, lists, sections, frames, notes and comments are not read as
// such, and pictures are not read.
func (r *reader) flat(c ctxt, dst *[]gofastcore.Block) {
	s := &r.s
	r.lost(capNesting, 1)
	if s.Space() == ns.Text && (string(s.Local()) == "p" || string(s.Local()) == "h") {
		r.paragraph(c, string(s.Local()) == "h", nil, dst)
		return
	}
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		switch {
		case s.Space() == ns.Text && (string(s.Local()) == "p" || string(s.Local()) == "h"):
			r.paragraph(c, string(s.Local()) == "h", nil, dst)
		case flatSkipped(s):
			s.Skip()
		}
	}
}

// flatInline reads what is in a paragraph past maxNesting, the content of
// the element at depth, as text of p without recursion: its character
// data at any depth, the spaces, tabs and line breaks it asks for, a line
// break after each paragraph in it (a text box's, a note's, a comment's),
// all with the formatting of the run around it.
func (r *reader) flatInline(p *para, ru run, depth int) {
	s := &r.s
	r.lost(capNesting, 1)
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		switch k {
		case xmlscan.Text:
			r.text(p, &ru, s.Text())
			continue
		case xmlscan.End:
			if s.Space() == ns.Text && (string(s.Local()) == "p" || string(s.Local()) == "h") {
				r.lineBreak(p, &ru)
			}
			continue
		case xmlscan.Start:
		default:
			continue
		}
		if !r.alive() {
			continue
		}
		switch {
		case s.Space() == ns.Text && (string(s.Local()) == "s" || string(s.Local()) == "tab" || string(s.Local()) == "line-break"):
			r.inlineText(p, ru, s.Local())
		case flatSkipped(s):
			s.Skip()
		}
	}
}

// flatRows reads the rows of a group of rows or columns of a table nested
// past maxNesting, whose Start is current, without recursion: the groups
// in it are read through, its rows and columns read as any are.
func (r *reader) flatRows(c ctxt, t *tableIn, header bool) {
	s := &r.s
	r.lost(capNesting, 1)
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		if s.Space() != ns.Table {
			s.Skip()
			continue
		}
		switch string(s.Local()) {
		case "table-column":
			r.tableColumn(t)
		case "table-columns", "table-header-columns", "table-column-group", "table-rows", "table-row-group", "table-header-rows":
		case "table-row":
			r.row(c, t, header)
		default:
			s.Skip()
		}
	}
}

// flatSheetRows is flatRows for a sheet: the groups in it are read
// through, its rows and columns read as any are, and what else it holds
// is read by flat into the blocks after the sheet's.
func (r *reader) flatSheetRows(sh *sheetIn, row *int) {
	s := &r.s
	r.lost(capNesting, 1)
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		switch local := string(s.Local()); {
		case s.Space() == ns.Table && local == "table-column":
			r.sheetColumn(sh)
		case s.Space() == ns.Table && (local == "table-columns" || local == "table-header-columns" || local == "table-column-group" ||
			local == "table-rows" || local == "table-row-group" || local == "table-header-rows"):
		case s.Space() == ns.Table && local == "table-row":
			r.sheetRow(sh, row)
		case flatSkipped(s):
			s.Skip()
		default:
			r.flat(ctxt{}, &sh.extra)
		}
	}
}
