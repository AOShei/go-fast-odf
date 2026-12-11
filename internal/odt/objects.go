package odt

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/oleobject"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
	"github.com/go-fast-docs/go-fast-odf/internal/odpkg"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// Media types of the sub-documents read here rather than handed on.
const (
	mimeFormula = "application/vnd.oasis.opendocument.formula"
	mimeChart   = "application/vnd.oasis.opendocument.chart"
)

// maxFormula bounds the text of one formula.
const maxFormula = 64 << 10

// object reads draw:object or draw:object-ole, whose Start is current. It
// reports whether the object became blocks of its own (a formula, a
// chart), in which case its frame's replacement picture is not given: it
// is a drawing of the same thing.
func (r *reader) object(c ctxt, name string, dst *[]gofastcore.Block) bool {
	s := &r.s
	ole := string(s.Local()) == "object-ole"
	href := r.attr(ns.XLink, "href")
	if href != "" && odpkg.IsExternal(href) {
		r.external[RefObject]++
		s.Skip()
		return false
	}
	if href == "" {
		// The object held in the element (a flat file): MathML, a whole
		// document, or an OLE object's compound file in base64.
		return r.inlineObject(c, name, ole, dst)
	}
	s.Skip()
	member := odpkg.Resolve(href)
	if member == "" || r.seenObjects[member] {
		return false
	}
	r.seenObjects[member] = true
	if ole || r.pkg.Has(member) {
		// An OLE object is one member, as its program stored it: a
		// compound file, whose file is taken out of it.
		data, err := r.readMember(member)
		r.oleObject(member, r.pkg.MediaType(member), data, err)
		return false
	}
	mime := r.pkg.MediaType(member + "/")
	contentName := member + "/content.xml"
	if !r.pkg.Has(contentName) {
		r.addUnread("embedded object", "embedded objects")
		return false
	}
	if mime == mimeFormula || mime == mimeChart || mime == "" {
		var sub xmlscan.Scanner
		closer, err := r.pkg.Scan(contentName, &sub)
		if err == nil {
			done, body := r.subDocument(&sub, c, name, dst)
			closer.Close()
			r.pkg.NoteCuts(contentName, &sub.Stats)
			sub.Release()
			if done {
				return true
			}
			if mime == "" {
				// The manifest does not say; the body does.
				mime = bodyMIME[body]
			}
		}
		if mime == mimeFormula || mime == mimeChart {
			r.addUnread("embedded object", "embedded objects")
			return false
		}
	}
	// Another kind of document: packed as a package of its own and handed
	// to the caller's extractor.
	return r.child(member, mime, func() ([]byte, error) { return r.repack(member, mime) })
}

// oleObject hands on the file an OLE object holds, read with core's
// oleobject as every go-fast library reads one: a file the object
// packager wrapped, with the name it was given; an OOXML file (a
// Package stream) or what the embedding program wrote (CONTENTS); a
// Word, Excel or PowerPoint document, with its extension and media
// type. An equation (Equation Native) is counted in
// input.unread_content, not handed on, and an object linked to a file
// outside is counted in input.external_reference. A member that is not
// a compound file is handed on as it is, with the media type the
// manifest gives it.
//
// member names the object (its member, or in a flat file the frame that
// holds it); data is what was read of it, err why it could not be.
func (r *reader) oleObject(member, mime string, data []byte, err error) {
	if r.stopped {
		return
	}
	if err != nil {
		r.child(member, mime, func() ([]byte, error) { return nil, err })
		return
	}
	f, err := cfb.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		r.child(member, mime, func() ([]byte, error) { return data, nil })
		return
	}
	label := r.label(member)
	o := oleobject.Inspect(f, label)
	switch {
	case o.Link:
		r.external[RefObject]++
		return
	case o.Kind == oleobject.Equation:
		r.addUnread("equation", "equations")
		return
	}
	// The file in it is no larger than the compound file that holds it,
	// which was charged to the budget as it was read.
	name, inner, cut, err := o.Read(f, int64(len(data)))
	switch {
	case errors.Is(err, oleobject.ErrWhole):
		// A compound document at the root: the member is the file.
		inner, err = data, nil
	case err != nil && len(inner) > 0:
		// Read as far as it could be: what was read is handed on.
		err = nil
	}
	if cut {
		r.lost(capLabel, 1)
	}
	r.child(name, o.MIME, func() ([]byte, error) { return inner, err })
}

// bodyMIME gives the media type of a document by its body element.
var bodyMIME = map[string]string{
	"text":         "application/vnd.oasis.opendocument.text",
	"spreadsheet":  "application/vnd.oasis.opendocument.spreadsheet",
	"presentation": "application/vnd.oasis.opendocument.presentation",
	"drawing":      "application/vnd.oasis.opendocument.graphics",
}

// subDocument reads the content of an embedded formula or chart from sub,
// which is at its start. It reports whether it found one, and otherwise
// the body element it met, if any.
func (r *reader) subDocument(sub *xmlscan.Scanner, c ctxt, name string, dst *[]gofastcore.Block) (bool, string) {
	for {
		switch sub.Next() {
		case xmlscan.EOF:
			return false, ""
		case xmlscan.Start:
			switch {
			case sub.Space() == ns.Math && string(sub.Local()) == "math":
				r.formula(sub, c, dst)
				return true, ""
			case sub.Space() == ns.Chart && string(sub.Local()) == "chart":
				r.chart(sub, c, name, dst)
				return true, ""
			case sub.Space() == ns.Office && bodyMIME[string(sub.Local())] != "":
				return false, string(sub.Local())
			}
		}
	}
}

// inlineObject reads an object held in its element. An OLE object's
// compound file is in office:binary-data, named by the frame.
func (r *reader) inlineObject(c ctxt, name string, ole bool, dst *[]gofastcore.Block) bool {
	s := &r.s
	depth := s.Depth()
	found := false
	// An office:document in the element: where its start tag ends, and
	// its name, depth and whether it was read from an entity.
	var docTag int64
	var docName []byte
	docDepth := 0
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start || found {
			continue
		}
		switch {
		case s.Space() == ns.Office && string(s.Local()) == "document" && docDepth == 0:
			// A document held whole: a formula, a chart, or a document
			// of a kind this library reads (its body element says).
			docDepth, docName = s.Depth(), append([]byte(nil), s.Name()...)
			if !s.InEntity() {
				docTag = s.Offset()
			}
		case s.Space() == ns.Math && string(s.Local()) == "math":
			r.formula(s, c, dst)
			found = true
		case s.Space() == ns.Chart && string(s.Local()) == "chart":
			r.chart(s, c, name, dst)
			found = true
		case s.Space() == ns.Office && bodyMIME[string(s.Local())] != "":
			r.flatDocument(name, bodyMIME[string(s.Local())], docTag, docDepth, docName)
			docDepth = 0
		case ole && s.Space() == ns.Office && string(s.Local()) == "binary-data":
			if data := r.binaryData(); len(data) > 0 {
				label := name
				if label == "" {
					label = "object"
				}
				r.oleObject(label, "", data, nil)
			}
			// The frame's picture of the object is still given, as for
			// an object in a member.
		}
	}
	return found
}

// flatDocument hands on a document held whole in a flat file's object,
// whose body element is current: the office:document around it, from its
// start tag (which ends at tag, at depth) to its end tag, read from the
// file as a flat file of the kind mime says, named by the frame. One that
// cannot be (its bytes not found as they should be, no office:document
// around the body) is counted in input.unread_content.
func (r *reader) flatDocument(name, mime string, tag int64, depth int, qname []byte) {
	s := &r.s
	s.Skip()
	if depth == 0 || tag == 0 || !r.pkg.Flat() {
		r.addUnread(unreadFlatDocument, unreadFlatDocuments)
		return
	}
	// To the end of the office:document.
	for {
		k := r.next()
		if k == xmlscan.EOF {
			r.addUnread(unreadFlatDocument, unreadFlatDocuments)
			return
		}
		if k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k == xmlscan.Start {
			s.Skip()
		}
	}
	if s.InEntity() {
		r.addUnread(unreadFlatDocument, unreadFlatDocuments)
		return
	}
	data, ok := r.pkg.FlatElement(tag, s.Offset(), qname)
	if !ok {
		r.addUnread(unreadFlatDocument, unreadFlatDocuments)
		return
	}
	if name == "" {
		name = "object"
	}
	r.child(name, mime+"-flat-xml", func() ([]byte, error) { return data, nil })
}

const (
	unreadFlatDocument  = "embedded document held in a flat file"
	unreadFlatDocuments = "embedded documents held in a flat file"
)

// child hands an embedded file to Options.Child, with the decompression
// budget settled before and after, and keeps the document it gives.
func (r *reader) child(name, mime string, read func() ([]byte, error)) bool {
	if r.stopped {
		return false
	}
	if len(r.children) >= maxChildren {
		r.lost(capChildren, 1)
		return false
	}
	name = r.label(name)
	data, err := read()
	if err != nil {
		d := gofastcore.New("")
		d.Source = gofastcore.Source{Name: name, MIME: mime}
		if errors.Is(err, odpkg.ErrBudget) {
			// Not a damaged file: the limit was reached while it was read
			// (an OLE object's member, a sub-document's members).
			d.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.DecodeLimitMessage("the embedded file was not read"))
		} else {
			d.Warn(gofastcore.SeverityWarning, gofastcore.WarnChildFailed, clean.Label("the embedded file could not be read: "+err.Error()))
		}
		r.children = append(r.children, d)
		return false
	}
	budget := gofastcore.DecodeBudgetFrom(r.ctx)
	r.pkg.Sync(budget)
	// What read gives is the file's own: a member read or a package
	// written for this call, base64 decoded from a flat file, or what
	// oleobject takes out of one of those; nothing writes into it again.
	doc := r.opts.ExtractChild(r.ctx, name, mime, gofastcore.OwnedBytes(data), int64(len(data)))
	r.pkg.Sync(budget)
	r.children = append(r.children, doc)
	return false
}

// maxChildren bounds the embedded documents listed.
const maxChildren = 1 << 12

// repack writes the members of an embedded sub-document (the directory
// member/) as a package of its own, members stored, its mimetype first.
func (r *reader) repack(member, mime string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	prefix := member + "/"
	if mime != "" {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
		if err != nil {
			return nil, err
		}
		w.Write([]byte(mime))
	}
	for _, name := range r.pkg.Names() {
		if !strings.HasPrefix(name, prefix) || name == prefix+"mimetype" {
			continue
		}
		rc, err := r.pkg.Open(name)
		if err != nil {
			return nil, err
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name[len(prefix):], Method: zip.Store})
		if err == nil {
			_, err = io.Copy(w, rc)
		}
		rc.Close()
		if err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---- formulas ----

// formula reads math:math, whose Start is current in sub, into a formula
// block. The text is the MathML written out linearly (a/b as (a)/(b),
// powers with ^, indices with _); the StarMath source LibreOffice keeps
// in an annotation is given as Attrs["starmath"], and is the text when
// the MathML gives none.
func (r *reader) formula(sub *xmlscan.Scanner, c ctxt, dst *[]gofastcore.Block) {
	m := &mathReader{s: sub}
	text := strings.TrimSpace(m.elem("math"))
	if len(text) > maxFormula {
		text = text[:maxFormula]
		m.cut = true
	}
	text, _ = clean.String([]byte(text), clean.Prose)
	star, _ := clean.String(m.starmath, clean.Prose)
	attrs := map[string]string{gofastcore.AttrNotation: gofastcore.NotationPlain}
	if star != "" {
		attrs["starmath"] = star
		if text == "" {
			text = star
		}
	}
	if text == "" {
		return
	}
	if m.cut {
		r.lost(capFormula, 1)
	}
	r.lost(capMathDepth, int64(m.flat))
	if star != "" && !r.budget.Take(len(star)) {
		r.stop(textCut)
		return
	}
	b := gofastcore.Block{Kind: gofastcore.KindFormula, Text: text, Attrs: attrs}
	whole(&b, c.hidden)
	r.emit(dst, b)
}

type mathReader struct {
	s        *xmlscan.Scanner
	starmath []byte
	size     int
	cut      bool // text past maxFormula was left out
	depth    int  // elements being read inside one another (elem)
	flat     int  // elements nested past maxMathDepth, read as their text (plain)
}

// maxMathDepth bounds the elements of a formula read inside one another as
// its structure, so that reading one does not recurse without end: one
// nested deeper is read with all it holds as its text (plain). The
// scanner's own bound keeps a formula in an object's member within it; a
// formula in a flat file's content.xml, scanned with ns.BodyOptions, is
// not.
const maxMathDepth = xmlscan.DefaultMaxDepth

// plain returns the text of the element whose Start is current, at any
// depth, and reads to its end without recursion: what elem gives as the
// text of a token element, for every one in it, one after another.
func (m *mathReader) plain() string {
	s := m.s
	m.flat++
	var text []byte
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		switch k {
		case xmlscan.Text:
			if m.size < maxFormula {
				text = append(text, bytes.TrimSpace(s.Text())...)
				m.size += len(s.Text())
			} else if len(bytes.TrimSpace(s.Text())) > 0 {
				m.cut = true
			}
		case xmlscan.Start:
			if s.Space() != ns.Math || string(s.Local()) == "annotation" || string(s.Local()) == "annotation-xml" {
				s.Skip()
			}
		}
	}
	return string(text)
}

// elem renders the element whose Start is current and reads to its end.
func (m *mathReader) elem(local string) string {
	s := m.s
	var kids []string
	var text []byte
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		switch k {
		case xmlscan.Text:
			if m.size < maxFormula {
				text = append(text, bytes.TrimSpace(s.Text())...)
				m.size += len(s.Text())
			} else if len(bytes.TrimSpace(s.Text())) > 0 {
				m.cut = true
			}
		case xmlscan.Start:
			child := string(s.Local())
			if s.Space() != ns.Math {
				s.Skip()
				continue
			}
			switch child {
			case "annotation":
				// The attribute is read before the text: reading on reuses
				// the scanner's buffer.
				enc, _ := s.Attr(xmlscan.NoSpace, "encoding")
				star := strings.HasPrefix(string(enc), "StarMath")
				v := s.AppendText(nil)
				if star && len(m.starmath) == 0 {
					if len(v) > maxFormula {
						v, m.cut = v[:maxFormula], true
					}
					m.starmath = v
				}
			case "annotation-xml":
				s.Skip()
			default:
				if m.depth >= maxMathDepth {
					kids = append(kids, m.plain())
					continue
				}
				m.depth++
				kids = append(kids, m.elem(child))
				m.depth--
			}
		}
	}
	part := func(i int) string {
		if i >= len(kids) {
			return ""
		}
		return kids[i]
	}
	group := func(v string) string {
		if len([]rune(v)) <= 1 {
			return v
		}
		return "(" + v + ")"
	}
	switch local {
	case "mi", "mn", "mtext", "ms":
		return string(text)
	case "mo":
		switch op := string(text); op {
		case "=", "+", "-", "−", "<", ">", "≤", "≥", "≠", "±", "→", "×", "⋅":
			return " " + op + " "
		default:
			return op
		}
	case "mspace":
		return " "
	case "mfrac":
		return group(part(0)) + "/" + group(part(1))
	case "msup":
		return part(0) + "^" + group(part(1))
	case "msub":
		return part(0) + "_" + group(part(1))
	case "msubsup":
		return part(0) + "_" + group(part(1)) + "^" + group(part(2))
	case "msqrt":
		return "sqrt(" + strings.Join(kids, "") + ")"
	case "mroot":
		return "root(" + part(1) + ", " + part(0) + ")"
	case "munder":
		return part(0) + "_" + group(part(1))
	case "mover":
		return part(0) + "^" + group(part(1))
	case "munderover":
		return part(0) + "_" + group(part(1)) + "^" + group(part(2))
	case "mfenced":
		return "(" + strings.Join(kids, ", ") + ")"
	case "mtable":
		return strings.Join(kids, "; ")
	case "mtr", "mlabeledtr":
		return strings.Join(kids, ", ")
	case "semantics":
		return part(0)
	}
	return strings.Join(kids, "")
}

// ---- charts ----

// Bounds on a chart's own table.
const (
	maxChartRows = 1 << 14
	maxChartCols = 1 << 10
)

// chart reads chart:chart, whose Start is current in sub: its title as a
// caption, its data (the table the chart keeps of its own) as a table with
// Attrs role "chart", its type (chart:class) and the titles of its axes.
func (r *reader) chart(sub *xmlscan.Scanner, c ctxt, name string, dst *[]gofastcore.Block) {
	class := strings.TrimPrefix(attrOf(sub, ns.Chart, "class"), "chart:")
	var title, axisX, axisY, dim string
	var cuts int64 // of the axis titles, said if the chart's table is given
	var rows [][]string
	header := 0
	inHeader := false
	depth := sub.Depth()
	for {
		k := sub.Next()
		if k == xmlscan.EOF || k == xmlscan.End && sub.Depth() < depth {
			break
		}
		if k == xmlscan.End && sub.Space() == ns.Table && string(sub.Local()) == "table-header-rows" {
			inHeader = false
		}
		if k != xmlscan.Start {
			continue
		}
		switch {
		case sub.Space() == ns.Chart && string(sub.Local()) == "axis":
			dim = attrOf(sub, ns.Chart, "dimension")
		case sub.Space() == ns.Chart && string(sub.Local()) == "title":
			t, _ := clean.String(sub.AppendText(nil), clean.Prose)
			switch {
			case sub.Depth() > depth+1 && dim == "x" && axisX == "":
				axisX = cutLabel(t, &cuts)
			case sub.Depth() > depth+1 && dim == "y" && axisY == "":
				axisY = cutLabel(t, &cuts)
			case title == "":
				title = t
			}
		case sub.Space() == ns.Chart && (string(sub.Local()) == "subtitle" || string(sub.Local()) == "footer"):
			sub.Skip()
		case sub.Space() == ns.Table && string(sub.Local()) == "table-header-rows":
			inHeader = true
		case sub.Space() == ns.Table && string(sub.Local()) == "table-row":
			n := asked(attrOf(sub, ns.Table, "number-rows-repeated"))
			row, lostCols, cut := chartRow(sub)
			kept := min(n, int64(maxChartRows-len(rows)))
			for range kept {
				rows = append(rows, row)
				if inHeader {
					header++
				}
			}
			if slices.ContainsFunc(row, func(v string) bool { return v != "" }) {
				r.lost(capChartRows, n-kept)
			}
			r.lost(capChartCols, satMul(lostCols, kept))
			r.lost(capChartCell, satMul(cut, kept))
		}
	}
	if title != "" {
		if !r.emit(dst, gofastcore.Block{Kind: gofastcore.KindCaption, Text: title}) {
			return
		}
	}
	width := 0
	for _, row := range rows {
		width = max(width, len(row))
	}
	if width == 0 {
		return
	}
	attrs := map[string]string{gofastcore.AttrRole: gofastcore.RoleChart}
	if class != "" {
		attrs[gofastcore.AttrChart] = cutLabel(class, &cuts)
	}
	if axisX != "" {
		attrs[gofastcore.AttrAxisX] = axisX
	}
	if axisY != "" {
		attrs[gofastcore.AttrAxisY] = axisY
	}
	if name := cutName(name, &cuts); name != "" {
		attrs[gofastcore.AttrName] = name
	}
	r.lost(capLabel, cuts)
	need := gofastcore.BlockCost + gofastcore.CellCost*width*len(rows)
	for _, v := range attrs {
		need += len(v)
	}
	for i, row := range rows {
		for _, cell := range row {
			need += len(cell)
		}
		for len(row) < width {
			row = append(row, "")
		}
		rows[i] = row
	}
	if !r.budget.Take(need) {
		r.stop(textCut)
		return
	}
	t := &gofastcore.Table{Rows: rows, HeaderRows: min(header, len(rows))}
	b := gofastcore.Block{Kind: gofastcore.KindTable, Table: t, Attrs: attrs}
	whole(&b, c.hidden)
	*dst = append(*dst, b)
}

// chartRow reads the cells of a row of a chart's table, and counts the
// cells with text past the last column kept and the cells kept that were
// cut.
func chartRow(sub *xmlscan.Scanner) (row []string, lost, cut int64) {
	depth := sub.Depth()
	for {
		k := sub.Next()
		if k == xmlscan.EOF || k == xmlscan.End && sub.Depth() < depth {
			return row, lost, cut
		}
		if k != xmlscan.Start || sub.Space() != ns.Table || (string(sub.Local()) != "table-cell" && string(sub.Local()) != "covered-table-cell") {
			continue
		}
		n := asked(attrOf(sub, ns.Table, "number-columns-repeated"))
		v, _ := clean.String(sub.AppendText(nil), clean.Prose)
		kept := min(n, int64(maxChartCols-len(row)))
		if len(v) > maxFormula {
			// Cut where the bound is; a character split there becomes
			// U+FFFD.
			v, _ = clean.String([]byte(v[:maxFormula]), clean.Prose)
			cut = satAdd(cut, kept)
		}
		for range kept {
			row = append(row, v)
		}
		if v != "" {
			lost = satAdd(lost, n-kept)
		}
	}
}

func attrOf(s *xmlscan.Scanner, space xmlscan.Space, local string) string {
	v, _ := s.Attr(space, local)
	return string(v)
}

// ---- form controls ----

// control is a form control as office:forms describes it.
type control struct {
	kind, name, label, value string
	options                  []string
	hidden                   bool // a hidden control, or a password, whose value is never shown
	used                     bool
	cuts                     int64 // of kind and name, said if the control is given
	// loc is the place of its element, which the blocks of a control
	// placed nowhere record in the stored part.
	loc  gofastcore.Location
	from int64 // where its element begins
	// link is what the control's address runs, where it runs a macro or
	// script (isMacro), and events its event handlers, each an action
	// given after its blocks (style.Event.Text empty where none).
	link   style.Event
	events []style.Event
}

// formLink is an element of office:forms, open, whose address runs a
// macro or script: ctl the control it is, if it is one kept.
type formLink struct {
	href  string
	from  int64
	depth int
	ctl   *control
}

// maxControls bounds the controls remembered.
const maxControls = 1 << 14

// maxOptions bounds the values a list control or a drop-down field
// offers.
const maxOptions = 1 << 12

// readForms reads office:forms: the controls, by their id, for
// draw:control elements to place.
//
// The event handlers of a control (office:event-listeners in its
// element), and what its address runs where that runs a macro or script
// (a button's xlink:href), are actions given after the control's blocks,
// where it is placed or in the stored part; those of a form, and of a
// control not kept, are given in the stored part.
func (r *reader) readForms() {
	s := &r.s
	depth := s.Depth()
	var cur *control
	curDepth := 0
	curKept := false
	var links []formLink // open, the innermost last
	for {
		k := r.next()
		for len(links) > 0 && (k == xmlscan.EOF || k == xmlscan.End && s.Depth() < links[len(links)-1].depth) {
			// The element whose address runs a macro has ended.
			l := links[len(links)-1]
			links = links[:len(links)-1]
			if v := r.address(l.href); v != "" {
				e := style.Event{Text: "Action link: " + v, Member: r.member, Offset: l.from, Length: max(s.Offset()-l.from, 0)}
				if l.ctl != nil {
					l.ctl.link = e
				} else {
					r.giveEvents([]style.Event{e}, nil)
				}
			}
		}
		if cur != nil && (k == xmlscan.EOF || k == xmlscan.End && s.Depth() < curDepth) {
			// The control's element has ended (or the stream, up to
			// where it was read).
			cur.loc = r.storedLoc(cur.from)
			cur, curKept = nil, false
		}
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k == xmlscan.Start && s.Space() == ns.Office && string(s.Local()) == "event-listeners" {
			evs, past := r.readActive()
			r.countEvents(evs, past)
			if curKept {
				r.holdEvents(cur, evs)
			} else {
				r.giveEvents(evs, nil)
			}
			continue
		}
		if k != xmlscan.Start || s.Space() != ns.Form {
			continue
		}
		local := string(s.Local())
		href := r.attr(ns.XLink, "href")
		macro := isMacro(href)
		switch local {
		case "form", "connection-resource":
			// Where a form sends its data, and the database it reads: each
			// a place that refers outside, as go-fast-html counts a form's
			// action. A form whose address runs a macro or script sends
			// nothing outside: it is active content.
			switch {
			case macro && local == "form":
				r.act(ActMacroLink)
				links = append(links, formLink{href: href, from: r.at, depth: s.Depth()})
			case href != "" && local == "form":
				r.external[RefForm]++
			case href != "":
				r.external[RefDataSource]++
			}
			continue
		case "properties", "property", "list-property", "list-value":
			continue
		case "option", "item":
			if cur != nil && len(cur.options) >= maxOptions {
				label, _ := s.Attr(ns.Form, "label")
				value, _ := s.Attr(ns.Form, "value")
				if len(label) > 0 || len(value) > 0 {
					r.lost(capOptions, 1)
				}
			} else if cur != nil {
				label := r.plain([]byte(r.attr(ns.Form, "label")))
				if label == "" {
					label = r.plain([]byte(r.attr(ns.Form, "value")))
				}
				if label != "" {
					cur.options = append(cur.options, label)
				}
				if local == "option" && (r.attr(ns.Form, "current-selected") == "true" || r.attr(ns.Form, "selected") == "true") && cur.value == "" {
					cur.value = label
				}
			}
			continue
		}
		if macro {
			r.act(ActMacroLink)
			links = append(links, formLink{href: href, from: r.at, depth: s.Depth()})
		}
		id := r.attr(ns.Form, "id")
		if id == "" {
			id = r.attr(xmlscan.SpaceXML, "id")
		}
		c := &control{label: r.plain([]byte(r.attr(ns.Form, "label"))), from: r.at}
		c.kind, c.name = cutLabel(local, &c.cuts), cutName(r.attr(ns.Form, "name"), &c.cuts)
		c.value = r.plain([]byte(r.attr(ns.Form, "current-value")))
		if c.value == "" {
			c.value = r.plain([]byte(r.attr(ns.Form, "value")))
		}
		switch local {
		case "checkbox", "radio":
			state := r.attr(ns.Form, "current-state")
			if state == "" {
				state = r.attr(ns.Form, "state")
			}
			if state == "" && r.attr(ns.Form, "current-selected") == "true" {
				state = "checked"
			}
			c.value = ""
			if state == "checked" {
				c.value = "checked"
			}
		case "password", "hidden":
			c.hidden = true
		}
		if id == "" {
			continue
		}
		if _, dup := r.controls[id]; !dup && len(r.controls) >= maxControls {
			r.lost(capControls, 1)
			continue
		}
		if _, dup := r.controls[id]; !dup {
			r.controls[id] = c
			r.controlOrder = append(r.controlOrder, id)
		}
		// A control whose id another took first is not given: what it
		// runs is given in the stored part.
		cur, curDepth, curKept = c, s.Depth(), r.controls[id] == c
		if macro && curKept {
			links[len(links)-1].ctl = c
		}
	}
}

// holdEvents keeps the event handlers of a control, counted, to give
// after its blocks; past style.MaxEvents held for all the controls, they
// are counted in limit.exceeded and not given.
func (r *reader) holdEvents(ctl *control, evs []style.Event) {
	for _, e := range evs {
		if r.heldEvents >= style.MaxEvents {
			r.lost(capEvents, 1)
			continue
		}
		r.heldEvents++
		ctl.events = append(ctl.events, e)
	}
}

// controlActions gives what a control runs, its address's and its event
// handlers' actions (readForms), after its blocks: in dst, or in the
// stored part where dst is nil.
func (r *reader) controlActions(ctl *control, dst *[]gofastcore.Block) {
	if ctl.link.Text != "" {
		r.giveEvents([]style.Event{ctl.link}, dst)
	}
	r.giveEvents(ctl.events, dst)
}

// text is what a control holds: its label and its value.
func (c *control) text() string {
	switch {
	case c.label != "" && c.value != "":
		return c.label + ": " + c.value
	case c.value != "":
		return c.value
	}
	return c.label
}

// placeControl handles draw:control: the control's text where it stands,
// and the values a list offers as a choices note.
func (r *reader) placeControl(c ctxt, dst *[]gofastcore.Block) {
	id := r.attr(ns.Draw, "control")
	r.s.Skip()
	ctl, ok := r.controls[id]
	if !ok || ctl.used {
		return
	}
	ctl.used = true
	r.controlBlocks(ctl, c.hidden, dst, false)
	r.controlActions(ctl, dst)
}

// controlBlocks writes a control's blocks. The value of a hidden control
// or a password field is a form value, given with no reason; the reasons
// are those declared for where the control stands.
func (r *reader) controlBlocks(ctl *control, hidden gofastcore.Display, dst *[]gofastcore.Block, stored bool) {
	if ctl.text() != "" || len(ctl.options) > 0 {
		r.lost(capLabel, ctl.cuts)
	}
	if text := ctl.text(); text != "" {
		b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Attrs: map[string]string{"control": ctl.kind}}
		if ctl.name != "" {
			b.Attrs[gofastcore.AttrField] = ctl.name
		}
		whole(&b, hidden)
		if !r.emit(dst, b) {
			return
		}
	}
	if len(ctl.options) > 0 {
		b := gofastcore.Block{Kind: gofastcore.KindNote, Text: strings.Join(ctl.options, "\n"),
			Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteChoices}}
		if ctl.name != "" {
			b.Attrs[gofastcore.AttrField] = ctl.name
		}
		whole(&b, hidden)
		r.emit(dst, b)
	}
}

// unplacedControls puts the controls no draw:control shows into the
// stored part: fields of a form shown on no page.
func (r *reader) unplacedControls() {
	for _, id := range r.controlOrder {
		ctl := r.controls[id]
		if ctl.used || r.stopped {
			continue
		}
		var blocks []gofastcore.Block
		r.controlBlocks(ctl, 0, &blocks, true)
		for _, b := range blocks {
			b.Attrs[gofastcore.AttrStored] = gofastcore.StoredFormField
			b.Loc = ctl.loc
			r.userVars = append(r.userVars, b)
		}
		r.controlActions(ctl, nil)
	}
}
