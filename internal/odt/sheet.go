package odt

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// Bounds on a sheet's coordinates. A sheet of LibreOffice has at most
// 16,384 columns and 1,048,576 rows; a file can say anything.
const (
	maxSheetCols = 1 << 16
	maxSheetRows = 1 << 24
)

// sheetCell is a cell of a sheet that has something: text, a span, a
// formula, a value.
//
// A sheet can hold millions of cells, so the struct is kept small: what
// few cells have is behind a pointer, shared by the copies of a repeated
// cell.
type sheetCell struct {
	row, col   int32
	rows, cols int32 // spans, at least 1
	text       string
	hidden     gofastcore.Display
	more       *cellMore
}

// heldCell is what a sheetCell takes in memory, in bytes.
const heldCell = int64(unsafe.Sizeof(sheetCell{}))

type cellMore struct {
	formula string
	typ     gofastcore.CellType
	value   string
	href    string
}

// run is a stretch of rows or columns, from and to inclusive.
type span struct {
	from, to int
	hidden   gofastcore.Display
	style    string // default cell style, for columns
}

type sheetIn struct {
	cells   []sheetCell
	rows    []span // hidden rows
	cols    []span // columns as declared
	notes   []placed
	extra   []gofastcore.Block // shapes on the sheet
	choices map[string]*[4]int // validation name -> bounds of the cells that use it
	order   []string
	noValue int64 // formula cells with no stored result
	// The rows of table:table-header-rows (print titles), from and to
	// inclusive; hdrTo < hdrFrom when there are none.
	hdrFrom, hdrTo int
}

// dbRange is a database range the file declares to contain a header row.
type dbRange struct {
	sheet string // as clean.Name writes it
	ref   string // A1 notation, as rangeRef writes it
}

// placed is a block that stands at a cell: a note the cell's text holds
// (a comment, a footnote, a field's code: core's rule 8), or, with
// drawn, a shape or picture anchored to the cell.
type placed struct {
	row, col int
	drawn    bool
	block    gofastcore.Block
}

// validation is what a content validation offers.
type validation struct {
	text string
}

// spreadsheet reads office:spreadsheet, which is current, into one part
// per sheet.
func (r *reader) spreadsheet(serr error) []gofastcore.Part {
	var parts []gofastcore.Part
	if serr != nil || r.s.Depth() != 3 {
		p := gofastcore.Part{Kind: gofastcore.PartSheet, Number: 1}
		r.noteFailure(&p, "content.xml", serr)
		r.finish(&p, "workbook")
		return []gofastcore.Part{p}
	}
	r.validations = map[string]validation{}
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
		switch {
		case s.Space() == ns.Table && string(s.Local()) == "table":
			if !r.newPart() {
				break
			}
			n := len(parts) + 1
			if !r.opts.Parts.Contains(n) {
				s.Skip()
				p := gofastcore.Part{Kind: gofastcore.PartSheet, Number: n}
				p.Finish()
				parts = append(parts, p)
				continue
			}
			parts = append(parts, r.sheet(n))
		case s.Space() == ns.Table && string(s.Local()) == "content-validations":
			r.readValidations()
		case s.Space() == ns.Table && (string(s.Local()) == "named-expressions" || string(s.Local()) == "database-ranges"):
			r.namedRanges("")
		case s.Space() == ns.Table && string(s.Local()) == "dde-links":
			// Each link to another program's data by DDE (table:dde-link,
			// with its office:dde-source), which DDE() formulas read, is
			// active content; the data it last received is cells that
			// formulas show.
			r.ddeLinks()
		default:
			s.Skip()
		}
	}
	if err := s.Err(); err != nil && len(parts) > 0 {
		r.noteFailure(&parts[len(parts)-1], "content.xml", err)
	} else if err != nil {
		p := gofastcore.Part{Kind: gofastcore.PartSheet, Number: 1}
		r.noteFailure(&p, "content.xml", err)
		r.finish(&p, "workbook")
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		p := gofastcore.Part{Kind: gofastcore.PartSheet, Number: 1}
		r.finish(&p, "workbook")
		parts = append(parts, p)
	}
	r.dbHeaders(parts)
	// A limit that stopped the reading is said on the last part read.
	if r.limitMsg != "" {
		last := &parts[len(parts)-1]
		last.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, r.limitMsg)
		r.limitMsg = ""
	}
	return parts
}

// ddeLinks reads table:dde-links, counting each office:dde-source.
func (r *reader) ddeLinks() {
	s := &r.s
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k == xmlscan.Start && s.Space() == ns.Office && string(s.Local()) == "dde-source" {
			r.dde(nil)
		}
	}
}

// dbHeaders gives a header row to each region that is exactly a database
// range declared to contain one: the file declares that table, so it is
// native. Database ranges come after the sheets, so this is done last.
func (r *reader) dbHeaders(parts []gofastcore.Part) {
	if len(r.dbRanges) == 0 {
		return
	}
	set := make(map[dbRange]bool, len(r.dbRanges))
	for _, d := range r.dbRanges {
		set[d] = true
	}
	for i := range parts {
		p := &parts[i]
		for j := range p.Blocks {
			b := &p.Blocks[j]
			if b.Kind != gofastcore.KindTable || b.Table == nil || b.Origin != gofastcore.OriginInferred ||
				len(b.Table.Rows) < 2 || !set[dbRange{sheet: p.Name, ref: b.Loc.Range}] {
				continue
			}
			b.Origin = gofastcore.OriginNative
			if b.Table.HeaderRows == 0 {
				b.Table.HeaderRows = 1
			}
		}
	}
}

// parseDBRange reads a cell range address such as 'My Sheet'.A1:.C3 or
// $Data.$A$1:$Data.$C$3. Both ends must be on one sheet.
func parseDBRange(addr string) (dbRange, bool) {
	addr = strings.TrimSpace(addr)
	split := -1
	quoted := false
	for i := 0; i < len(addr); i++ {
		switch {
		case addr[i] == '\'':
			quoted = !quoted
		case addr[i] == ':' && !quoted:
			if split >= 0 {
				return dbRange{}, false
			}
			split = i
		}
	}
	if split < 0 {
		return dbRange{}, false
	}
	s0, r0, c0, ok0 := cellAddr(addr[:split])
	s1, r1, c1, ok1 := cellAddr(addr[split+1:])
	if !ok0 || !ok1 || s0 == "" || s1 != "" && s1 != s0 || r1 < r0 || c1 < c0 {
		return dbRange{}, false
	}
	return dbRange{sheet: clean.Name(s0), ref: rangeRef(r0, c0, r1, c1)}, true
}

// cellAddr reads one end of a range address: a sheet name, plain or in
// single quotes (a quote doubled inside), a dot, and a cell reference.
func cellAddr(a string) (sheet string, row, col int, ok bool) {
	a = strings.TrimPrefix(a, "$")
	dot := strings.LastIndexByte(a, '.')
	if dot < 0 {
		return "", 0, 0, false
	}
	sheet, ref := a[:dot], strings.ReplaceAll(a[dot+1:], "$", "")
	if len(sheet) >= 2 && sheet[0] == '\'' && sheet[len(sheet)-1] == '\'' {
		sheet = strings.ReplaceAll(sheet[1:len(sheet)-1], "''", "'")
	}
	i := 0
	for i < len(ref) && i < 4 && ref[i] >= 'A' && ref[i] <= 'Z' {
		col = col*26 + int(ref[i]-'A'+1)
		i++
	}
	if i == 0 || i == len(ref) || len(ref)-i > 8 {
		return "", 0, 0, false
	}
	for _, c := range ref[i:] {
		if c < '0' || c > '9' {
			return "", 0, 0, false
		}
		row = row*10 + int(c-'0')
	}
	if row < 1 || col-1 >= maxSheetCols || row-1 >= maxSheetRows {
		return "", 0, 0, false
	}
	return sheet, row - 1, col - 1, true
}

// maxValidations bounds the content validations kept.
const maxValidations = 1 << 14

// readValidations reads table:content-validations: the lists of values
// cells offer, and the event handlers of the macros a validation runs
// when a cell is given a value it does not allow (table:error-macro), in
// the stored part.
func (r *reader) readValidations() {
	s := &r.s
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k == xmlscan.Start && s.Space() == ns.Office && string(s.Local()) == "event-listeners" {
			r.countActive(nil)
			continue
		}
		if k != xmlscan.Start || s.Space() != ns.Table || string(s.Local()) != "content-validation" {
			continue
		}
		name := r.attr(ns.Table, "name")
		if text := listOf(r.attr(ns.Table, "condition")); text != "" {
			if len(r.validations) < maxValidations {
				r.validations[name] = validation{text: text}
			} else if _, ok := r.validations[name]; !ok {
				r.lost(capValidations, 1)
			}
		}
	}
}

// listOf reads a condition of the form cell-content-is-in-list(...): the
// values one per line, or a reference to cells, written "=" and the
// reference as the file gives it.
func listOf(cond string) string {
	const fn = "cell-content-is-in-list("
	i := strings.Index(cond, fn)
	if i < 0 {
		return ""
	}
	in := strings.TrimSpace(cond[i+len(fn):])
	if j := strings.LastIndexByte(in, ')'); j >= 0 {
		in = strings.TrimSpace(in[:j])
	}
	if in == "" {
		return ""
	}
	if in[0] != '"' {
		ref := strings.TrimSuffix(strings.TrimPrefix(in, "["), "]")
		v, _ := clean.String([]byte("="+ref), clean.Prose)
		return v
	}
	var values []string
	var cur strings.Builder
	quoted := false
	for k := 0; k < len(in); k++ {
		c := in[k]
		switch {
		case c == '"' && quoted && k+1 < len(in) && in[k+1] == '"':
			cur.WriteByte('"')
			k++
		case c == '"':
			quoted = !quoted
		case !quoted && (c == ';' || c == ','):
			values = append(values, cur.String())
			cur.Reset()
		case quoted:
			cur.WriteByte(c)
		}
	}
	values = append(values, cur.String())
	var lines []string
	for _, v := range values {
		if v, _ := clean.String([]byte(v), clean.Prose); v != "" {
			lines = append(lines, v)
		}
	}
	return strings.Join(lines, "\n")
}

// namedRanges reads table:named-expressions or table:database-ranges into
// the stored part. sheet prefixes the names local to a sheet.
func (r *reader) namedRanges(sheet string) {
	s := &r.s
	depth := s.Depth()
	var p pending
	for {
		k := r.next()
		r.endPending(&p, k)
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start || s.Space() != ns.Table {
			continue
		}
		var addr string
		switch string(s.Local()) {
		case "named-range", "database-range":
			addr = r.attr(ns.Table, "cell-range-address")
			if addr == "" {
				addr = r.attr(ns.Table, "target-range-address")
			}
		case "named-expression":
			addr = r.attr(ns.Table, "expression")
		default:
			continue
		}
		local := string(s.Local())
		name := r.name(r.attr(ns.Table, "name"))
		if sheet != "" && name != "" {
			name = sheet + "!" + name
		}
		value, _ := clean.String([]byte(addr), clean.Prose)
		text := name + ": " + value
		switch {
		case name == "" && value == "":
			continue
		case value == "":
			text = name
		case name == "":
			text = value
		}
		b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text,
			Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredDefinedName}}
		if name != "" {
			b.Attrs[gofastcore.AttrField] = name
		}
		if local == "database-range" {
			b.Attrs["kind"] = "database_range"
			// table:contains-header is true unless the file says
			// otherwise.
			if r.attr(ns.Table, "contains-header") != "false" && len(r.dbRanges) < 1<<14 {
				if d, ok := parseDBRange(addr); ok {
					r.dbRanges = append(r.dbRanges, d)
				}
			}
		}
		if !r.emit(&r.userVars, b) {
			return
		}
		r.startPending(&p)
	}
}

// sheet reads table:table into a part.
func (r *reader) sheet(n int) gofastcore.Part {
	name := r.name(r.attr(ns.Table, "name"))
	part := gofastcore.Part{Kind: gofastcore.PartSheet, Number: n, Name: name}
	r.partNo = n
	// table:display="false", declared through the table's style. This
	// includes LibreOffice's copies of sheets of other files that
	// formulas refer to: the file declares them hidden.
	if r.set.Box(r.sc, "table", r.attr(ns.Table, "style-name")).BoxHidden {
		part.Display = gofastcore.DisplayHidden
	}
	sh := &sheetIn{choices: map[string]*[4]int{}, hdrFrom: 0, hdrTo: -1}
	row := 0
	r.sheetBody(sh, &row, name)
	part.Blocks = r.regions(sh, &part)
	if sh.noValue > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTableFormulaNoValue, strconv.FormatInt(sh.noValue, 10)+" formulas are stored without a result; their cells are empty")
	}
	if len(sh.extra) > 0 {
		part.Blocks = append(part.Blocks, sh.extra...)
	}
	r.finish(&part, "sheet")
	return part
}

// sheetBody reads the children of a table or of a group of rows or
// columns.
func (r *reader) sheetBody(sh *sheetIn, row *int, sheetName string) {
	if !r.enter() {
		r.flatSheetRows(sh, row)
		return
	}
	defer r.leave()
	s := &r.s
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		space, local := s.Space(), string(s.Local())
		switch {
		case space == ns.Table && local == "table-column":
			r.sheetColumn(sh)
		case space == ns.Table && local == "table-row":
			r.sheetRow(sh, row)
		case space == ns.Table && local == "table-header-rows":
			// Rows repeated at the top of every printed page: the
			// sheet's print titles. The first such group is kept.
			from := *row
			r.sheetBody(sh, row, sheetName)
			if sh.hdrTo < sh.hdrFrom && *row > from {
				sh.hdrFrom, sh.hdrTo = from, *row-1
			}
		case space == ns.Table && (local == "table-columns" || local == "table-header-columns" || local == "table-column-group" ||
			local == "table-rows" || local == "table-row-group"):
			r.sheetBody(sh, row, sheetName)
		case space == ns.Table && local == "named-expressions":
			r.namedRanges(sheetName)
		case space == ns.Table && local == "table-source":
			r.external[RefTable]++
			s.Skip()
		case space == ns.Office && local == "dde-source":
			// A sheet linked to another program's data by DDE.
			r.dde(&sh.extra)
		case space == ns.Table && local == "shapes":
			r.blocks(ctxt{}, &sh.extra)
		case space == ns.Office && local == "forms":
			r.readForms()
		case space == ns.Office && local == "event-listeners":
			// The sheet's own event handlers (when it is selected,
			// changed, calculated), after its blocks.
			r.countActive(&sh.extra)
		default:
			s.Skip()
		}
	}
}

// sheetColumn reads a sheet's table:table-column, whose Start is current.
func (r *reader) sheetColumn(sh *sheetIn) {
	n := repeat(r.attr(ns.Table, "number-columns-repeated"))
	from := 0
	if len(sh.cols) > 0 {
		from = sh.cols[len(sh.cols)-1].to + 1
	}
	if from < maxSheetCols {
		sh.cols = append(sh.cols, span{from: from, to: min(from+n, maxSheetCols) - 1,
			hidden: visibility(r.attr(ns.Table, "visibility")), style: r.attr(ns.Table, "default-cell-style-name")})
	}
	r.s.Skip()
}

// colStyle returns the default cell style of a column.
func (sh *sheetIn) colStyle(col int) string {
	i, found := slices.BinarySearchFunc(sh.cols, col, func(sp span, c int) int {
		switch {
		case sp.to < c:
			return -1
		case sp.from > c:
			return 1
		}
		return 0
	})
	if found {
		return sh.cols[i].style
	}
	return ""
}

func (r *reader) sheetRow(sh *sheetIn, row *int) {
	s := &r.s
	// Rows are counted up to the sheet's bound, not the bound on other
	// repetitions, so that every row after keeps its address.
	want := asked(r.attr(ns.Table, "number-rows-repeated"))
	n := int(min(want, maxSheetRows))
	hidden := visibility(r.attr(ns.Table, "visibility"))
	rowStyle := r.attr(ns.Table, "default-cell-style-name")
	top := *row
	*row = min(top+n, maxSheetRows)
	// A row past the last row read is read as any other, to count it if
	// a cell of it holds something, and then left out.
	pastRow := top >= maxSheetRows
	rowHolds := false
	if hidden != 0 && !pastRow {
		sh.rows = append(sh.rows, span{from: top, to: *row - 1, hidden: hidden})
	}
	// The row's cells and a cell's blocks are read into buffers kept on
	// the reader, taken while in use so that a row read within a cell
	// (a sheet embedded in one) has its own.
	cells, content := r.rowCells[:0], r.cellBlocks[:0]
	r.rowCells, r.cellBlocks = nil, nil
	defer func() {
		clear(content[:cap(content)])
		r.rowCells, r.cellBlocks = cells[:0], content[:0]
	}()
	var notes []placed
	var noValue int64
	var lostCols int64               // cells with something past the last column
	var cutValues, cutFormulas int64 // cells given whose value or formula was cut
	col := 0
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		if s.Space() != ns.Table || (string(s.Local()) != "table-cell" && string(s.Local()) != "covered-table-cell") {
			s.Skip()
			continue
		}
		covered := string(s.Local()) == "covered-table-cell"
		// The cell's attributes, in one pass over them; what they hold
		// is the scanner's until the next token, and is taken before the
		// cell's content is read.
		var a cellAttrs
		a.read(s)
		wantCols := askedBytes(a.repeated)
		// Past the last column read, a cell is read as any other, to
		// count it if it holds something, and then left out.
		past := pastRow || col >= maxSheetCols
		reps := int(min(wantCols, maxRepeat))
		c := sheetCell{rows: 1, cols: 1}
		if !covered {
			c.rows = int32(min(int(min(askedBytes(a.rowsSpanned), maxRepeat)), maxSheetRows))
			c.cols = int32(min(int(min(askedBytes(a.colsSpanned), maxRepeat)), maxSheetCols))
		}
		if len(a.validation) > 0 && !past {
			if _, ok := r.validations[string(a.validation)]; ok {
				sh.choose(string(a.validation), top, col, *row-1, min(col+reps, maxSheetCols)-1)
			}
		}
		var cs style.Resolved
		switch {
		case len(a.style) > 0:
			cs = r.cellStyle(a.style, "")
		case rowStyle != "":
			cs = r.cellStyle(nil, rowStyle)
		default:
			cs = r.cellStyle(nil, sh.colStyle(col))
		}
		vt := valueType(a.valueType)
		var formula string
		if len(a.formula) > 0 {
			formula = string(a.formula)
		}
		value, valueCut := a.value(vt)
		formulaCut := false
		clear(content)
		content = content[:0]
		drawn := r.cellContent(&content)
		text, spans, hid, rest := r.flatten(content, false, true)
		if vt == "date" || vt == "time" {
			// A date or time stored as a value is written in ISO 8601,
			// whatever the display format.
			if iso := isoValue(vt, value); iso != "" {
				text, spans = iso, nil
			}
		}
		if text == "" && vt != "" && vt != "string" {
			text = value
			if vt == "boolean" {
				text = strings.ToUpper(value)
			}
		}
		if text != "" {
			// What the cell's style declares (text:display, no ink).
			hid |= reasons(&run{eff: cs})
		}
		c.text, c.hidden = text, hid
		if formula != "" && text == "" && value == "" && !past {
			noValue += int64(min(reps, maxSheetCols-col))
		}
		var more cellMore
		if r.opts.Cells {
			more.formula, formulaCut = clean.Bounded(formula, maxValue)
			more.typ, more.value = cellType(vt), value
			// A value whose type is text or one core does not name (a
			// value-type the file makes up) says nothing more than the
			// text: core's CellDetail has a value only with its type.
			if more.typ == 0 || more.typ == gofastcore.CellText || more.value == text {
				more.typ, more.value = 0, ""
			}
		}
		if r.opts.Spans {
			for _, sp := range spans {
				if sp.Href != "" {
					more.href = sp.Href
					break
				}
			}
		}
		if more != (cellMore{}) {
			m := more // on the heap only when the cell has more
			c.more = &m
		}
		if past {
			switch {
			case !holds(&c, rest) && len(drawn) == 0:
			case pastRow:
				rowHolds = true
			default:
				lostCols = satAdd(lostCols, wantCols)
			}
			continue
		}
		for _, b := range rest {
			notes = append(notes, placed{row: top, col: col, block: b})
		}
		for _, b := range drawn {
			notes = append(notes, placed{row: top, col: col, drawn: true, block: b})
		}
		// A covered cell (one a merge spans) is a cell of its own in the
		// grid, its text and value kept where the file puts them, as a
		// text document's table keeps them.
		has := holds(&c, nil) || c.rows > 1 || c.cols > 1
		if !has {
			col = min(col+reps, maxSheetCols)
		} else {
			kept := int64(min(reps, maxSheetCols-col))
			if holds(&c, nil) {
				lostCols = satAdd(lostCols, wantCols-kept)
			}
			// Cuts are counted for every copy of the cell given.
			if valueCut {
				cutValues += kept
			}
			if formulaCut {
				cutFormulas += kept
			}
			for k := 0; k < reps && col < maxSheetCols; k++ {
				c.col = int32(col)
				cells = append(cells, c)
				col++
			}
		}
	}
	if pastRow {
		if rowHolds {
			r.lost(capSheetRows, want)
		}
		return
	}
	// The row's cells, once for every row it stands for. The cells a
	// sheet holds before its tables are made are bounded by what they
	// take in memory (heldCell bytes each) against the text the document
	// may still hold, so that a few bytes repeated cannot fill memory;
	// the tables then charge the budget in full.
	// What bounds left out is counted for the rows given, not for rows
	// a limit stopped before.
	rr := top
	for ; rr < *row && len(cells) > 0; rr++ {
		if r.maxCells >= 0 && r.cells+int64(len(cells)) > r.maxCells {
			r.stop("the limit on table cells was reached; the workbook is cut off there")
			break
		}
		if r.budget != nil && int64(len(sh.cells)+len(cells))*heldCell > r.budget.Left() {
			r.stop(textCut)
			break
		}
		r.cells += int64(len(cells))
		for _, c := range cells {
			c.row = int32(rr)
			sh.cells = append(sh.cells, c)
		}
	}
	if len(cells) == 0 {
		rr = *row // rows with nothing kept: none is stopped before
	}
	r.lost(capSheetCols, satMul(lostCols, int64(rr-top)))
	r.lost(capCellValue, satMul(cutValues, int64(rr-top)))
	r.lost(capCellFormula, satMul(cutFormulas, int64(rr-top)))
	if rr < *row {
		return
	}
	if len(cells) > 0 || lostCols > 0 {
		r.lost(capSheetRows, want-int64(*row-top))
	}
	sh.notes = append(sh.notes, notes...)
	sh.noValue += noValue * int64(*row-top)
}

// cellContent reads the children of a table:table-cell, whose Start is
// current: its text into content, and the shapes, pictures and objects
// anchored to the cell (draw:* children of the cell, as OpenDocument
// anchors a drawing to a cell) into the blocks it returns, which stand at
// the cell and are not part of its text.
func (r *reader) cellContent(content *[]gofastcore.Block) []gofastcore.Block {
	s := &r.s
	var drawn []gofastcore.Block
	depth := s.Depth()
	for {
		k := r.next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return drawn
		}
		if k != xmlscan.Start || !r.alive() {
			continue
		}
		if s.Space() == ns.Draw {
			r.seq++
			r.drawing(ctxt{}, &drawn)
			continue
		}
		r.blockAt(ctxt{cell: true}, content)
	}
}

// choose records that cells use a validation.
func (sh *sheetIn) choose(name string, r0, c0, r1, c1 int) {
	b, ok := sh.choices[name]
	if !ok {
		sh.choices[name] = &[4]int{r0, c0, r1, c1}
		sh.order = append(sh.order, name)
		return
	}
	b[0], b[1], b[2], b[3] = min(b[0], r0), min(b[1], c0), max(b[2], r1), max(b[3], c1)
}

// cellAttrs are the attributes of a table:table-cell a sheet's reader
// takes, read in one pass (read) with the scanner's AttrAt rather than an
// Attr call each: they are the scanner's until its next token.
type cellAttrs struct {
	repeated, rowsSpanned, colsSpanned []byte // table:number-columns-repeated and the spans
	validation, style, formula         []byte // table:content-validation-name, style-name, formula
	valueType                          []byte // office:value-type
	// office:date-value, time-value, boolean-value, string-value and
	// value, one of which value-type names.
	date, time, boolean, str, number []byte
}

func (a *cellAttrs) read(s *xmlscan.Scanner) {
	for i := range s.NumAttr() {
		space, local, v := s.AttrAt(i)
		switch space {
		case ns.Table:
			switch string(local) {
			case "number-columns-repeated":
				a.repeated = v
			case "number-rows-spanned":
				a.rowsSpanned = v
			case "number-columns-spanned":
				a.colsSpanned = v
			case "content-validation-name":
				a.validation = v
			case "style-name":
				a.style = v
			case "formula":
				a.formula = v
			}
		case ns.Office:
			switch string(local) {
			case "value-type":
				a.valueType = v
			case "date-value":
				a.date = v
			case "time-value":
				a.time = v
			case "boolean-value":
				a.boolean = v
			case "string-value":
				a.str = v
			case "value":
				a.number = v
			}
		}
	}
}

// value returns the value a cell of the value type vt stores, as the
// file writes it, and whether it was cut at maxValue.
func (a *cellAttrs) value(vt string) (string, bool) {
	var v []byte
	switch vt {
	case "date":
		v = a.date
	case "time":
		v = a.time
	case "boolean":
		v = a.boolean
	case "string":
		v = a.str
	case "":
		return "", false
	default:
		v = a.number
	}
	out, _ := clean.String(v, clean.Prose)
	return clean.Bounded(out, maxValue)
}

// valueType returns office:value-type as a string, the usual ones
// without making one.
func valueType(b []byte) string {
	switch string(b) {
	case "":
		return ""
	case "float":
		return "float"
	case "string":
		return "string"
	case "date":
		return "date"
	case "time":
		return "time"
	case "boolean":
		return "boolean"
	case "percentage":
		return "percentage"
	case "currency":
		return "currency"
	}
	return string(b)
}

// askedBytes is asked for an attribute's value as the scanner gives it.
func askedBytes(b []byte) int64 {
	if len(b) == 0 {
		return 1
	}
	return asked(string(b))
}

// cellStyle returns the resolved style of a cell, by its name as the
// cell gives it (b) or as its row or column does (name). The styles
// resolved last are kept (cellStyles): a sheet's cells mostly share their
// neighbours' style, or that of a cell a few columns back.
func (r *reader) cellStyle(b []byte, name string) style.Resolved {
	c := &r.cellStyles
	if c.sc != r.sc {
		*c = cellStyles{sc: r.sc}
	}
	if b != nil {
		if i, ok := c.find(string(b)); ok {
			return c.box[i]
		}
		name = string(b)
	} else if i, ok := c.find(name); ok {
		return c.box[i]
	}
	box := r.set.Box(r.sc, "table-cell", name)
	c.add(name, box)
	return box
}

// cellStyleSlots is how many cell styles cellStyles keeps.
const cellStyleSlots = 8

// cellStyles is the cell styles resolved last, of one scope: the slot
// found last is tried first, and a new one takes the slot after the one
// added last, round.
type cellStyles struct {
	name [cellStyleSlots]string
	box  [cellStyleSlots]style.Resolved
	n    int         // slots in use
	last int         // the slot found or added last
	next int         // the slot the next one added takes
	sc   style.Scope // the scope of the styles kept
}

func (c *cellStyles) find(name string) (int, bool) {
	if c.n == 0 {
		return 0, false
	}
	if c.name[c.last] == name {
		return c.last, true
	}
	for i := range c.n {
		if c.name[i] == name {
			c.last = i
			return i, true
		}
	}
	return 0, false
}

func (c *cellStyles) add(name string, box style.Resolved) {
	i := c.next
	c.name[i], c.box[i], c.last = name, box, i
	c.next = (i + 1) % cellStyleSlots
	c.n = max(c.n, i+1)
}

// lastStyle is a style's name and its resolution.
type lastStyle struct {
	name string
	sc   style.Scope
	box  style.Resolved
	ok   bool
}

// holds reports whether a cell, read, holds something to give: text,
// details (a formula, a value, a link) or notes that stand in it. Cells
// in the sheet and cells past its bounds are judged by it alike.
func holds(c *sheetCell, rest []gofastcore.Block) bool {
	return c.text != "" || c.more != nil || len(rest) > 0
}

func cellType(vt string) gofastcore.CellType {
	switch vt {
	case "float", "percentage", "currency":
		return gofastcore.CellNumber
	case "date", "time":
		return gofastcore.CellDate
	case "boolean":
		return gofastcore.CellBool
	case "string":
		return gofastcore.CellText
	}
	return 0
}

// isoValue writes a date or time value in ISO 8601: a date as it is
// (xsd:date or xsd:dateTime), a time from its duration form
// (PT14H30M00S) as 14:30:00, a negative one (-PT1H30M) with its sign
// (-01:30:00).
func isoValue(vt, v string) string {
	if vt == "date" {
		return v
	}
	d, neg := strings.CutPrefix(v, "-")
	if !strings.HasPrefix(d, "P") {
		return ""
	}
	d = d[1:]
	days := 0
	if i := strings.IndexByte(d, 'D'); i >= 0 {
		n, err := strconv.Atoi(d[:i])
		if err != nil {
			return ""
		}
		days, d = n, d[i+1:]
	}
	d = strings.TrimPrefix(d, "T")
	var h, m int
	var sec string = "00"
	for d != "" {
		i := strings.IndexAny(d, "HMS")
		if i <= 0 {
			return ""
		}
		num := d[:i]
		switch d[i] {
		case 'H':
			n, err := strconv.Atoi(num)
			if err != nil {
				return ""
			}
			h = n
		case 'M':
			n, err := strconv.Atoi(num)
			if err != nil {
				return ""
			}
			m = n
		case 'S':
			if _, err := strconv.ParseFloat(num, 64); err != nil {
				return ""
			}
			sec = num
			if j := strings.IndexByte(sec, '.'); j == 1 || len(sec) == 1 {
				sec = "0" + sec
			}
		}
		d = d[i+1:]
	}
	sign := ""
	if neg {
		sign = "-"
	}
	return fmt.Sprintf("%s%02d:%02d:%s", sign, h+24*days, m, sec)
}

// ColName writes a column index from 0 as letters: A, Z, AA.
func ColName(c int) string {
	var b []byte
	for c >= 0 {
		b = append([]byte{byte('A' + c%26)}, b...)
		c = c/26 - 1
	}
	return string(b)
}

func cellRef(row, col int) string { return ColName(col) + strconv.Itoa(row+1) }

func rangeRef(r0, c0, r1, c1 int) string {
	if r0 == r1 && c0 == c1 {
		return cellRef(r0, c0)
	}
	return cellRef(r0, c0) + ":" + cellRef(r1, c1)
}

// region is a rectangle of a sheet written as one table.
type region struct {
	r0, c0, r1, c1 int
	cells          []sheetCell
}

// regions turns a sheet's cells into tables, one per area of cells that
// touch, and puts them, the notes that stand at cells and the drawings
// anchored to cells in the order of their cells, as go-fast-ooxml orders
// a sheet's blocks (sheetItems).
func (r *reader) regions(sh *sheetIn, part *gofastcore.Part) []gofastcore.Block {
	var tables []gofastcore.Block
	var rects []region // each table's rectangle, its cells left out
	add := func(reg region) bool {
		if !r.sheetTable(sh, reg, &tables) {
			return false
		}
		rects = append(rects, region{r0: reg.r0, c0: reg.c0, r1: reg.r1, c1: reg.c1})
		return true
	}
	split := 0
	for _, reg := range findRegions(sh.cells) {
		area := int64(reg.r1-reg.r0+1) * int64(reg.c1-reg.c0+1)
		if area > 4*int64(len(reg.cells))+1024 {
			split++
			for _, row := range rowRuns(reg.cells) {
				if !add(row) {
					return tables
				}
			}
			continue
		}
		if !add(reg) {
			return tables
		}
	}
	if split > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTableRegionSplit, fmt.Sprintf("%d areas of thinly spread cells were written as one table per run of cells in a row", split))
	}
	items := make([]sheetItem, 0, len(tables)+len(sh.notes)+len(sh.order))
	for i := range tables {
		items = append(items, sheetItem{row: rects[i].r0, col: rects[i].c0, block: tables[i]})
	}
	var notes, drawn []sheetItem
	for _, n := range sh.notes {
		b := n.block
		b.Loc.Range = cellRef(n.row, n.col) // charged as it was read
		it := sheetItem{row: n.row, col: n.col, rank: rankNote, block: b}
		if n.drawn {
			it.rank = rankDrawing
			drawn = append(drawn, it)
		} else {
			notes = append(notes, it)
		}
	}
	for _, name := range sh.order {
		v, ok := r.validations[name]
		if !ok {
			continue
		}
		b := sh.choices[name]
		note := gofastcore.Block{Kind: gofastcore.KindNote, Text: v.text, Loc: gofastcore.Location{Range: rangeRef(b[0], b[1], b[2], b[3])},
			Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteChoices, gofastcore.AttrField: r.name(name)}}
		var one []gofastcore.Block
		if !r.emit(&one, note) {
			break
		}
		// A list stands at the first cell it is for.
		notes = append(notes, sheetItem{row: b[0], col: b[1], rank: rankList, block: one[0]})
	}
	follow(rects, notes)
	items = append(items, notes...)
	items = append(items, drawn...)
	return arrangeSheet(items)
}

// The ranks of what stands at one cell, in the order they come there: a
// table, then notes (comments and what a cell's text holds before
// drop-down lists), then what is drawn over the sheet.
const (
	rankTable = iota
	rankNote
	rankList
	rankDrawing
)

// sheetItem is a block at a cell of a sheet.
type sheetItem struct {
	row, col int
	rank     int
	// own is the note's own cell, by which the notes of one table are
	// ordered once they stand at its first cell.
	ownRow, ownCol int
	block          gofastcore.Block
}

// follow puts each note that stands at a cell of a table at the table's
// first cell, so that it follows the table rather than stand among the
// blocks of the rows the table spans (core's rules 8 and 9), as
// go-fast-ooxml does. A note at a cell outside every table stays at its
// cell. The tables' rectangles do not overlap. The notes are swept down
// the rows with the tables that span the row in hand, by their first
// column.
func follow(rects []region, notes []sheetItem) {
	for i := range notes {
		notes[i].ownRow, notes[i].ownCol = notes[i].row, notes[i].col
	}
	if len(rects) == 0 || len(notes) == 0 {
		return
	}
	order := make([]int, len(notes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if d := notes[a].row - notes[b].row; d != 0 {
			return d
		}
		return notes[a].col - notes[b].col
	})
	byRow := make([]int, len(rects))
	for i := range byRow {
		byRow[i] = i
	}
	slices.SortStableFunc(byRow, func(a, b int) int { return rects[a].r0 - rects[b].r0 })
	var active []int
	next, row := 0, -1
	for _, n := range order {
		at := &notes[n]
		if at.row != row {
			row = at.row
			for next < len(byRow) && rects[byRow[next]].r0 <= row {
				active = append(active, byRow[next])
				next++
			}
			active = slices.DeleteFunc(active, func(t int) bool { return rects[t].r1 < row })
			slices.SortFunc(active, func(a, b int) int { return rects[a].c0 - rects[b].c0 })
		}
		// The table that starts nearest at or left of the note's column
		// is the only one that can cover it.
		i, _ := slices.BinarySearchFunc(active, at.col+1, func(t, col int) int { return rects[t].c0 - col })
		if i > 0 {
			if t := &rects[active[i-1]]; t.c1 >= at.col {
				at.row, at.col = t.r0, t.c0
			}
		}
	}
}

// arrangeSheet puts a sheet's blocks in the order of the cells they
// stand at, row by row and from left to right; at one cell a table
// first, then notes, then drawings; the notes a table's cells hold, at
// its first cell, in the order of their own cells.
func arrangeSheet(items []sheetItem) []gofastcore.Block {
	slices.SortStableFunc(items, func(a, b sheetItem) int {
		switch {
		case a.row != b.row:
			return a.row - b.row
		case a.col != b.col:
			return a.col - b.col
		case a.rank == rankTable || b.rank == rankTable:
			return a.rank - b.rank
		case a.rank == rankDrawing || b.rank == rankDrawing:
			return a.rank - b.rank
		case a.ownRow != b.ownRow:
			return a.ownRow - b.ownRow
		case a.ownCol != b.ownCol:
			return a.ownCol - b.ownCol
		}
		return a.rank - b.rank
	})
	out := make([]gofastcore.Block, len(items))
	for i := range items {
		out[i] = items[i].block
	}
	return out
}

// findRegions groups cells into rectangles: rows that follow one another
// with cells form a band, and within a band the columns with cells that
// touch form a region. The cells come in row order.
func findRegions(cells []sheetCell) []region {
	var out []region
	var cols, groups []span
	var counts []int
	for i := 0; i < len(cells); {
		// A band: rows with cells, each next to the one before, or under
		// a cell that spans down to it.
		j, bottom := i, int(cells[i].row)
		for j < len(cells) && int(cells[j].row) <= bottom+1 {
			bottom = max(bottom, int(cells[j].row+cells[j].rows)-1)
			j++
		}
		band := cells[i:j:j]
		cols, groups = cols[:0], groups[:0]
		for _, c := range band {
			// Cells come in row and column order: one that starts within
			// or just after the last run (in its row or the row before)
			// extends it, which leaves the columns covered, and so the
			// groups, as they are.
			from, to := int(c.col), int(c.col+c.cols)-1
			if n := len(cols); n > 0 && from >= cols[n-1].from && from <= cols[n-1].to+1 {
				cols[n-1].to = max(cols[n-1].to, to)
				continue
			}
			cols = append(cols, span{from: from, to: to})
		}
		slices.SortFunc(cols, func(a, b span) int { return a.from - b.from })
		for _, c := range cols {
			if n := len(groups); n > 0 && c.from <= groups[n-1].to+1 {
				groups[n-1].to = max(groups[n-1].to, c.to)
				continue
			}
			groups = append(groups, c)
		}
		if len(groups) == 1 {
			g := groups[0]
			// Read only, and capped: nothing can append into the cells
			// after.
			out = append(out, region{r0: int(band[0].row), r1: bottom, c0: g.from, c1: g.to, cells: band})
			i = j
			continue
		}
		// Each cell to its group, in one pass over the band (O16): the
		// group whose columns hold its first column, found among the
		// groups, which are sorted and apart. A pass per group cost the
		// band's cells times its groups, as much as rows x columns^2/4
		// for a wide band of columns filled and empty in turn.
		of := func(c *sheetCell) int {
			k, found := slices.BinarySearchFunc(groups, int(c.col), func(g span, col int) int {
				switch {
				case g.to < col:
					return -1
				case g.from > col:
					return 1
				}
				return 0
			})
			if !found { // not reached: every cell's column is in a group
				k = min(k, len(groups)-1)
			}
			return k
		}
		counts = slices.Grow(counts[:0], len(groups))[:len(groups)]
		clear(counts)
		for k := range band {
			counts[of(&band[k])]++
		}
		first := len(out)
		for k, g := range groups {
			out = append(out, region{r0: int(band[0].row), r1: bottom, c0: g.from, c1: g.to, cells: make([]sheetCell, 0, counts[k])})
		}
		for k := range band {
			reg := &out[first+of(&band[k])]
			reg.cells = append(reg.cells, band[k])
		}
		i = j
	}
	return out
}

// rowRuns splits the cells of a region into runs of cells side by side
// in a row, each a region of its own.
func rowRuns(cells []sheetCell) []region {
	var out []region
	for _, c := range cells {
		c.rows, c.cols = 1, 1
		row, col := int(c.row), int(c.col)
		if n := len(out); n > 0 && out[n-1].r0 == row && out[n-1].c1+1 == col {
			out[n-1].c1 = col
			out[n-1].cells = append(out[n-1].cells, c)
			continue
		}
		out = append(out, region{r0: row, r1: row, c0: col, c1: col, cells: []sheetCell{c}})
	}
	return out
}

// sheetTable writes a region as a table block, charging its cells. It
// reports false if the budget ran out.
func (r *reader) sheetTable(sh *sheetIn, reg region, out *[]gofastcore.Block) bool {
	h, w := reg.r1-reg.r0+1, reg.c1-reg.c0+1
	need := gofastcore.BlockCost + gofastcore.CellCost*h*w
	for _, c := range reg.cells {
		need += len(c.text)
		if m := c.more; m != nil {
			need += len(m.formula) + len(m.value) + len(m.href)
		}
	}
	if !r.budget.Take(need) {
		r.stop(textCut)
		return false
	}
	t := &gofastcore.Table{Rows: make([][]string, h)}
	for i := range t.Rows {
		t.Rows[i] = make([]string, w)
	}
	var all gofastcore.Display
	for _, c := range reg.cells {
		i, j := int(c.row)-reg.r0, int(c.col)-reg.c0
		t.Rows[i][j] = c.text
		if c.hidden != 0 {
			t.Display = append(t.Display, gofastcore.DisplayCells{Row: i, Col: j, RowSpan: 1, ColSpan: 1, Display: c.hidden})
			all |= c.hidden
		}
		if rs, cs := min(int(c.rows), h-i), min(int(c.cols), w-j); rs*cs > 1 {
			t.Merges = append(t.Merges, gofastcore.Merge{Row: i, Col: j, RowSpan: rs, ColSpan: cs})
		}
		if m := c.more; m != nil {
			t.Cells = append(t.Cells, gofastcore.CellDetail{Row: i, Col: j, Formula: m.formula, Type: m.typ, Value: m.value, Href: m.href})
		}
	}
	t.Merges = noOverlap(t.Merges, h, w)
	// Print titles that are the first rows of the region (rows above it
	// in the titles are empty) are its header rows.
	if sh.hdrFrom <= reg.r0 && reg.r0 <= sh.hdrTo {
		if n := sh.hdrTo - reg.r0 + 1; n <= h {
			t.HeaderRows = n
		}
	}
	for _, rs := range sh.rows {
		if a, b := max(rs.from, reg.r0), min(rs.to, reg.r1); a <= b {
			t.Display = append(t.Display, gofastcore.DisplayCells{Row: a - reg.r0, Col: 0, RowSpan: b - a + 1, ColSpan: w, Display: rs.hidden})
			all |= rs.hidden
		}
	}
	for _, cs := range sh.cols {
		if a, b := max(cs.from, reg.c0), min(cs.to, reg.c1); a <= b && cs.hidden != 0 {
			t.Display = append(t.Display, gofastcore.DisplayCells{Row: 0, Col: a - reg.c0, RowSpan: h, ColSpan: b - a + 1, Display: cs.hidden})
			all |= cs.hidden
		}
	}
	*out = append(*out, gofastcore.Block{Kind: gofastcore.KindTable, Origin: gofastcore.OriginInferred, Table: t, Display: all,
		Loc: gofastcore.Location{Range: rangeRef(reg.r0, reg.c0, reg.r1, reg.c1)}})
	return true
}

// noOverlap drops merges that overlap one before them, on a grid of the
// table's cells. A hostile file can give many merges over one area, so
// the work is bounded: past a few passes over the table the rest are
// dropped.
func noOverlap(ms []gofastcore.Merge, h, w int) []gofastcore.Merge {
	if len(ms) < 2 {
		return ms
	}
	grid := make([]bool, h*w)
	work := 4 * h * w
	kept := ms[:0]
	for _, m := range ms {
		ok := true
		for i := m.Row; i < m.Row+m.RowSpan && ok; i++ {
			for j := m.Col; j < m.Col+m.ColSpan; j++ {
				work--
				if grid[i*w+j] || work < 0 {
					ok = false
					break
				}
			}
		}
		if work < 0 {
			break
		}
		if !ok {
			continue
		}
		for i := m.Row; i < m.Row+m.RowSpan; i++ {
			for j := m.Col; j < m.Col+m.ColSpan; j++ {
				grid[i*w+j] = true
			}
		}
		kept = append(kept, m)
	}
	return kept
}
