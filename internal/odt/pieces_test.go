package odt

import (
	"bytes"
	"context"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-odf/internal/odpkg"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// The pieces of the reader that can be tested alone: list numbering, the
// table builder, the address, value and repetition parsers, the counts of
// what bounds leave out, and what Read says of a document's kind.

func TestNumber(t *testing.T) {
	for _, c := range []struct {
		n      int
		format string
		sync   bool
		want   string
	}{
		{1, "1", false, "1"},
		{12, "", false, "12"},
		{3, "?", false, "3"}, // a format not known is written in arabic numerals
		{1, "a", false, "a"},
		{26, "a", false, "z"},
		{27, "a", false, "aa"},
		{28, "a", false, "ab"},
		{702, "A", false, "ZZ"},
		{703, "A", false, "AAA"},
		{27, "a", true, "aa"},
		{28, "a", true, "bb"},
		{53, "A", true, "AAA"},
		{0, "a", false, "0"},
		{-2, "A", false, "-2"},
		{4, "i", false, "iv"},
		{9, "i", false, "ix"},
		{14, "I", false, "XIV"},
		{1994, "I", false, "MCMXCIV"},
		{3999, "i", false, "mmmcmxcix"},
		{4000, "I", false, "4000"},
		{0, "i", false, "0"},
	} {
		if got := number(c.n, c.format, c.sync); got != c.want {
			t.Errorf("number(%d, %q, %v) = %q, want %q", c.n, c.format, c.sync, got, c.want)
		}
	}
	// Letters are bounded however large the number a file asks for.
	if got := number(math.MaxInt32, "a", true); len(got) != 64 {
		t.Errorf("synced letters for a huge number: %d of them", len(got))
	}
	if got := number(math.MaxInt, "a", false); len(got) > 64 {
		t.Errorf("letters for a huge number: %d of them", len(got))
	}
}

// listStyle builds a list style from its levels, from level 1.
func listStyle(levels ...style.ListLevel) *style.ListStyle {
	ls := &style.ListStyle{}
	copy(ls.Levels[:], levels)
	return ls
}

// labels counts items at the given depths in one list and returns their
// labels and whether each is ordered. A depth below 0 is an item at -depth
// that sets its start value to 5.
func labels(ls *style.ListStyle, depths ...int) []string {
	l := &listCtx{style: ls, count: &counters{}}
	var out []string
	for _, d := range depths {
		it := &itemCtx{list: l, depth: d, start: -1}
		if d < 0 {
			it.depth, it.start = -d, 5
		}
		l.depth = it.depth
		m, ordered := it.marker()
		if again, _ := it.marker(); again != m {
			out = append(out, "counted twice")
		}
		out = append(out, m+" "+strconv.FormatBool(ordered))
	}
	return out
}

func TestListLabels(t *testing.T) {
	ls := listStyle(
		style.ListLevel{Kind: 'n', Format: "1", Suffix: ".", Start: 1, DisplayLevels: 1},
		style.ListLevel{Kind: 'n', Format: "a", Suffix: ")", Start: 1, DisplayLevels: 2},
		style.ListLevel{Kind: 'n', Format: "i", Prefix: "(", Suffix: ")", Start: 3, DisplayLevels: 3},
		style.ListLevel{Kind: 'b', Bullet: "-"},
		style.ListLevel{Kind: 'i'},
		style.ListLevel{Kind: 'n', Format: "", Prefix: "[", Suffix: "]"},
		style.ListLevel{Kind: 'b'},
	)
	got := labels(ls, 1, 2, 2, 3, 3, 1, 2, 3, 4, 5, 6, 7, 8, -1, 1)
	want := []string{
		"1. true",
		"1.a) true", // display-levels 2: the level above, then its own
		"1.b) true",
		"(1.b.iii) true", // its own start value
		"(1.b.iv) true",
		"2. true",
		"2.a) true", // a new item above restarts the levels below
		"(2.a.iii) true",
		"- false",
		"• false",  // a picture bullet
		"[] false", // a number with no format: prefix and suffix only
		"• false",  // a bullet with no character
		"• false",  // no level style: a plain bullet
		"5. true",  // text:start-value on the item
		"6. true",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("labels\n%q\nwant\n%q", got, want)
	}
	// A level with no format between two with one is left out of the
	// levels shown.
	ls = listStyle(
		style.ListLevel{Kind: 'n', Format: "1", Start: 1, DisplayLevels: 1},
		style.ListLevel{Kind: 'n', Start: 1, DisplayLevels: 1},
		style.ListLevel{Kind: 'n', Format: "1", Start: 1, DisplayLevels: 3},
	)
	if got := labels(ls, 1, 2, 3); got[2] != "1.1 true" {
		t.Errorf("labels %q", got)
	}
}

func TestCounters(t *testing.T) {
	var c counters
	c.next(1, 1)
	c.next(2, 1)
	c.next(2, 1)
	if c.n[0] != 1 || c.n[1] != 2 {
		t.Fatalf("%v", c.n)
	}
	c.next(1, 1)
	if c.n[0] != 2 || c.started[1] {
		t.Fatalf("an item above does not restart the level below: %v %v", c.n, c.started)
	}
	c.restart(1, 10)
	c.next(1, 1)
	if c.n[0] != 10 {
		t.Fatalf("restart at 10 then next: %d", c.n[0])
	}
	// Depths outside 1..10 count at the nearest.
	c.next(0, 7)
	c.next(42, 4)
	if c.n[0] != 11 || c.n[9] != 4 {
		t.Fatalf("clamped depths: %v", c.n)
	}
}

// TestListMap: past maxListIDs names a list that continues one not kept
// is known to have lost its numbering, once; a name that was never set is
// not taken for one.
func TestListMap(t *testing.T) {
	var l listMap
	l.init()
	for i := range maxListIDs {
		l.set("list"+strconv.Itoa(i), &counters{})
	}
	if c, missed := l.get("list7"); c == nil || missed {
		t.Fatal("a kept name was lost")
	}
	if c, missed := l.get("never"); c != nil || missed {
		t.Error("a name never set is reported missed")
	}
	l.set("late", &counters{})
	if c, missed := l.get("late"); c != nil || !missed {
		t.Errorf("a name past the bound: %v missed %v", c, missed)
	}
	if _, missed := l.get("late"); missed {
		t.Error("a name not kept is missed twice")
	}
	// A kept name is still updated past the bound.
	up := &counters{}
	l.set("list7", up)
	if c, _ := l.get("list7"); c != up {
		t.Error("a kept name was not updated")
	}
}

// TestBuildTable: the table block a table's rows make: trailing empty rows
// and columns left out, header rows, merges cut to the table, and the
// regions the file declares hidden.
func TestBuildTable(t *testing.T) {
	r := &reader{ctx: context.Background(), maxCells: -1}
	hid := gofastcore.DisplayHidden
	// The reader gives every cell spans of 1 or more; a span is set here
	// only on the cells that span something.
	tin := &tableIn{
		cols: []gofastcore.Display{0, hid, 0, 0},
		rows: []rowIn{
			{header: true, repeat: 1, cells: []cellIn{{text: "H1", repeat: 1}, {text: "H2", repeat: 1, colSpan: 5, rowSpan: 1}, {repeat: 2}}},
			{repeat: 2, cells: []cellIn{{text: "a", repeat: 1, colSpan: 1, rowSpan: 9}, {text: "b", repeat: 1, hidden: hid}}},
			{repeat: 1, hidden: hid, cells: []cellIn{{text: "c", repeat: 2}}},
			{repeat: 3, cells: []cellIn{{repeat: 4}}}, // empty rows at the end
		},
	}
	b, ok := r.buildTable(tin)
	if !ok {
		t.Fatal("no table")
	}
	tb := b.Table
	if want := [][]string{{"H1", "H2"}, {"a", "b"}, {"a", "b"}, {"c", "c"}}; !reflect.DeepEqual(tb.Rows, want) {
		t.Errorf("rows %q, want %q", tb.Rows, want)
	}
	if tb.HeaderRows != 1 {
		t.Errorf("header rows %d", tb.HeaderRows)
	}
	// The spans are cut to the table's two columns and four rows; the
	// second copy of the repeated row starts a span that overlaps the
	// first and is dropped.
	if want := []gofastcore.Merge{{Row: 1, Col: 0, RowSpan: 3, ColSpan: 1}}; !reflect.DeepEqual(tb.Merges, want) {
		t.Errorf("merges %+v, want %+v", tb.Merges, want)
	}
	wantDisplay := []gofastcore.DisplayCells{
		{Row: 1, Col: 1, RowSpan: 1, ColSpan: 1, Display: hid}, // the hidden cell, in each copy of its row
		{Row: 2, Col: 1, RowSpan: 1, ColSpan: 1, Display: hid},
		{Row: 3, Col: 0, RowSpan: 1, ColSpan: 2, Display: hid}, // the hidden row
		{Row: 0, Col: 1, RowSpan: 4, ColSpan: 1, Display: hid}, // the hidden column
	}
	if !reflect.DeepEqual(tb.Display, wantDisplay) || b.Display != hid {
		t.Errorf("display %+v (%v), want %+v", tb.Display, b.Display, wantDisplay)
	}
	if b.Kind != gofastcore.KindTable || b.Origin != gofastcore.OriginNative {
		t.Errorf("kind %v origin %v", b.Kind, b.Origin)
	}

	// A table of header rows only has them all as header rows, as the file
	// declares (core: HeaderRows may be every row); a table with no text
	// gives no block.
	b, ok = r.buildTable(&tableIn{rows: []rowIn{{header: true, repeat: 2, cells: []cellIn{{text: "x", repeat: 1}}}}})
	if !ok || b.Table.HeaderRows != 2 || len(b.Table.Rows) != 2 {
		t.Errorf("header rows only: %+v", b.Table)
	}
	if _, ok := r.buildTable(&tableIn{rows: []rowIn{{repeat: 5, cells: []cellIn{{repeat: 3}}}}}); ok {
		t.Error("a table with no text gave a block")
	}

	// The cell limit cuts the table between rows and stops the reading.
	r = &reader{ctx: context.Background(), maxCells: 5}
	b, ok = r.buildTable(&tableIn{rows: []rowIn{{repeat: 10, cells: []cellIn{{text: "x", repeat: 2}}}}})
	if !ok || len(b.Table.Rows) != 2 || !r.stopped || r.limitMsg == "" {
		t.Errorf("cell limit: ok %v rows %d stopped %v", ok, len(b.Table.Rows), r.stopped)
	}
}

func TestRepeatAndVisibility(t *testing.T) {
	for v, want := range map[string]int64{"": 1, "1": 1, " 3 ": 3, "0": 1, "-4": 1, "x": 1, "1e3": 1, "99999999999": 99999999999} {
		if got := asked(v); got != want {
			t.Errorf("asked(%q) = %d, want %d", v, got, want)
		}
	}
	if repeat("99999999999") != maxRepeat || repeat("7") != 7 {
		t.Error("repeat is not bounded by maxRepeat")
	}
	for v, want := range map[string]gofastcore.Display{"collapse": gofastcore.DisplayHidden, "filter": gofastcore.DisplayHidden, "visible": 0, "": 0, "Collapse": 0} {
		if got := visibility(v); got != want {
			t.Errorf("visibility(%q) = %v", v, got)
		}
	}
}

func TestSaturating(t *testing.T) {
	if satAdd(math.MaxInt64-1, 5) != math.MaxInt64 || satAdd(2, 3) != 5 {
		t.Error("satAdd")
	}
	if satMul(math.MaxInt64/2, 3) != math.MaxInt64 || satMul(6, 7) != 42 || satMul(0, math.MaxInt64) != 0 {
		t.Error("satMul")
	}
}

func TestMergeHits(t *testing.T) {
	a := []capHit{{id: capTableCols, n: 2}, {id: capLabel, n: 1}}
	b := []capHit{{id: capLabel, n: math.MaxInt64}, {id: capFormula, n: 4}}
	got := mergeHits(a, b)
	want := []capHit{{id: capTableCols, n: 2}, {id: capLabel, n: math.MaxInt64}, {id: capFormula, n: 4}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mergeHits %+v, want %+v", got, want)
	}
	var r reader
	r.lost(capTableRows, 0)
	r.lost(capTableRows, 3)
	r.lost(capTableRows, 4)
	if len(r.hits) != 1 || r.hits[0].n != 7 {
		t.Errorf("lost %+v", r.hits)
	}
}

func TestRangeAddresses(t *testing.T) {
	for _, c := range []struct {
		addr       string
		sheet, ref string
		ok         bool
	}{
		{"'My Sheet'.A1:.C3", "My Sheet", "A1:C3", true},
		{"$Data.$A$1:$Data.$C$3", "Data", "A1:C3", true},
		{"'It''s'.B2:.B2", "It's", "B2", true},
		{"'a:b'.A1:.B2", "a:b", "A1:B2", true},
		{"Data.AA10:.AB12", "Data", "AA10:AB12", true},
		{"Data.A1:Other.B2", "", "", false}, // two sheets
		{"Data.C3:.A1", "", "", false},      // ends reversed
		{"Data.A1", "", "", false},          // one end
		{"Data.A1:.B2:.C3", "", "", false},
		{".A1:.B2", "", "", false}, // no sheet
		{"Data.A0:.B2", "", "", false},
		{"Data.1:.2", "", "", false},
		{"Data.a1:.b2", "", "", false},
	} {
		got, ok := parseDBRange(c.addr)
		if ok != c.ok || got.sheet != c.sheet || got.ref != c.ref {
			t.Errorf("parseDBRange(%q) = %+v %v, want %q %q %v", c.addr, got, ok, c.sheet, c.ref, c.ok)
		}
	}
	for c, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA", 16383: "XFD"} {
		if got := ColName(c); got != want {
			t.Errorf("ColName(%d) = %q, want %q", c, got, want)
		}
	}
	if rangeRef(0, 0, 0, 0) != "A1" || rangeRef(1, 2, 3, 27) != "C2:AB4" {
		t.Error("rangeRef")
	}
}

func TestListOf(t *testing.T) {
	for cond, want := range map[string]string{
		`of:cell-content-is-in-list("Yes";"No")`:          "Yes\nNo",
		`cell-content-is-in-list( "a" , "b" )`:            "a\nb",
		`of:cell-content-is-in-list("say ""hi""";"";"x")`: "say \"hi\"\nx",
		`of:cell-content-is-in-list([.$Lists.$A$1:$A$3])`: "=.$Lists.$A$1:$A$3",
		`of:cell-content-is-in-list(Names)`:               "=Names",
		`of:cell-content-is-in-list()`:                    "",
		`of:cell-content-is-between(1;10)`:                "",
		``:                                                "",
	} {
		if got := listOf(cond); got != want {
			t.Errorf("listOf(%q) = %q, want %q", cond, got, want)
		}
	}
}

func TestCellValues(t *testing.T) {
	for vt, want := range map[string]gofastcore.CellType{
		"float": gofastcore.CellNumber, "percentage": gofastcore.CellNumber, "currency": gofastcore.CellNumber,
		"date": gofastcore.CellDate, "time": gofastcore.CellDate, "boolean": gofastcore.CellBool, "string": gofastcore.CellText, "": 0, "void": 0,
	} {
		if got := cellType(vt); got != want {
			t.Errorf("cellType(%q) = %v, want %v", vt, got, want)
		}
	}
	for _, c := range []struct{ vt, v, want string }{
		{"date", "2026-03-04", "2026-03-04"},
		{"date", "2026-03-04T14:30:00.25", "2026-03-04T14:30:00.25"},
		{"time", "PT14H30M00S", "14:30:00"},
		{"time", "PT5S", "00:00:05"},
		{"time", "PT1H2M3.5S", "01:02:03.5"},
		{"time", "P1DT2H", "26:00:00"},
		{"time", "-PT1H", "-01:00:00"},
		{"time", "-P1DT2H30M", "-26:30:00"},
		{"time", "14:30", ""},
		{"time", "PTxH", ""},
	} {
		if got := isoValue(c.vt, c.v); got != c.want {
			t.Errorf("isoValue(%q, %q) = %q, want %q", c.vt, c.v, got, c.want)
		}
	}
}

func TestNoOverlap(t *testing.T) {
	ms := []gofastcore.Merge{
		{Row: 0, Col: 0, RowSpan: 2, ColSpan: 2},
		{Row: 1, Col: 1, RowSpan: 2, ColSpan: 2}, // overlaps the first
		{Row: 0, Col: 2, RowSpan: 1, ColSpan: 2},
		{Row: 2, Col: 0, RowSpan: 1, ColSpan: 2},
	}
	want := []gofastcore.Merge{ms[0], ms[2], ms[3]}
	if got := noOverlap(ms, 3, 4); !reflect.DeepEqual(got, want) {
		t.Errorf("noOverlap %+v, want %+v", got, want)
	}
}

// TestDisplayReasons: the reasons a run of text carries are what its
// resolved style declares and what a field or container around it
// declares, and nothing else; a block with nothing in it takes none.
func TestDisplayReasons(t *testing.T) {
	for _, c := range []struct {
		ru   run
		want gofastcore.Display
	}{
		{run{}, 0},
		{run{eff: style.Resolved{Bold: true, Super: true}}, 0},
		{run{eff: style.Resolved{DisplayNone: true}}, gofastcore.DisplayHidden},
		{run{eff: style.Resolved{NoInk: true}}, gofastcore.DisplayNoInk},
		{run{hidden: gofastcore.DisplayHidden, eff: style.Resolved{NoInk: true}}, gofastcore.DisplayHidden | gofastcore.DisplayNoInk},
	} {
		if got := reasons(&c.ru); got != c.want {
			t.Errorf("reasons(%+v) = %v, want %v", c.ru.eff, got, c.want)
		}
	}
	if st := inlineStyle(style.Resolved{Bold: true, Sub: true, DisplayNone: true}); st != gofastcore.StyleBold|gofastcore.StyleSub {
		t.Errorf("inlineStyle %v", st)
	}
	empty := gofastcore.Block{Kind: gofastcore.KindParagraph}
	whole(&empty, gofastcore.DisplayHidden)
	if empty.Display != 0 {
		t.Error("an empty block took a reason")
	}
	b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: "x"}
	whole(&b, gofastcore.DisplayHidden)
	if b.Display != gofastcore.DisplayHidden {
		t.Error("a block did not take its container's reason")
	}
}

func TestIsMacro(t *testing.T) {
	for href, want := range map[string]bool{
		"vnd.sun.star.script:Standard.Module1.Main?language=Basic&location=document": true,
		" Macro:Foo":             true,
		"JavaScript:alert(1)":    true,
		"https://example.com/":   false,
		"#Bookmark":              false,
		"../macro:not-a-scheme/": false,
	} {
		if got := isMacro(href); got != want {
			t.Errorf("isMacro(%q) = %v", href, got)
		}
	}
	if !recordedHidden("true") || recordedHidden("false") || recordedHidden("") {
		t.Error("recordedHidden")
	}
}

const flatNS = ` xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"` +
	` xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"` +
	` xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"` +
	` xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"` +
	` xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"` +
	` xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"` +
	` xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0"`

// readFlat reads a flat file with the given body as Read is called.
func readFlat(t *testing.T, doc string) *Result {
	t.Helper()
	pkg, err := odpkg.OpenFlat(bytes.NewReader([]byte(doc)), int64(len(doc)), odpkg.Limits{MaxDecodedBytes: 1 << 24})
	if err != nil {
		t.Fatal(err)
	}
	set := style.New()
	res, err := Read(context.Background(), pkg, set, &gofastcore.Options{}, Config{MaxCells: -1})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func flat(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><office:document` + flatNS + ` office:version="1.3">` +
		`<office:automatic-styles><style:style style:name="dp1" style:family="drawing-page"><style:drawing-page-properties presentation:visibility="hidden"/></style:style></office:automatic-styles>` +
		`<office:body>` + body + `</office:body></office:document>`
}

// TestReadKinds: Read says what the body is, reads the kinds it knows
// into their parts, and says when the content could not be read as far
// as its body.
func TestReadKinds(t *testing.T) {
	for _, c := range []struct {
		doc    string
		kind   string
		parts  []gofastcore.PartKind
		failed bool
	}{
		{flat(`<office:text><text:p>x</text:p></office:text>`), "text", []gofastcore.PartKind{gofastcore.PartBody}, false},
		{flat(`<office:spreadsheet><table:table table:name="A"/><table:table table:name="B"/></office:spreadsheet>`), "spreadsheet",
			[]gofastcore.PartKind{gofastcore.PartSheet, gofastcore.PartSheet}, false},
		{flat(`<office:presentation><draw:page draw:style-name="dp1"/></office:presentation>`), "presentation", []gofastcore.PartKind{gofastcore.PartSlide}, false},
		{flat(`<office:drawing><draw:page/><draw:page/></office:drawing>`), "drawing", []gofastcore.PartKind{gofastcore.PartPage, gofastcore.PartPage}, false},
		{flat(`<office:chart/>`), "chart", nil, false},
		{flat(``), "", []gofastcore.PartKind{gofastcore.PartBody}, false},
		{flat(`<office:text>`)[:120+len(flatNS)], "", []gofastcore.PartKind{gofastcore.PartBody}, true},
	} {
		res := readFlat(t, c.doc)
		var kinds []gofastcore.PartKind
		for _, p := range res.Parts {
			kinds = append(kinds, p.Kind)
		}
		if res.Kind != c.kind || !reflect.DeepEqual(kinds, c.parts) || res.Failed != c.failed {
			t.Errorf("%.60q...: kind %q parts %v failed %v, want %q %v %v", strings.TrimPrefix(c.doc, `<?xml version="1.0" encoding="UTF-8"?>`), res.Kind, kinds, res.Failed, c.kind, c.parts, c.failed)
		}
	}
	// The hidden slide is hidden by its drawing-page style.
	res := readFlat(t, flat(`<office:presentation><draw:page draw:style-name="dp1"><draw:frame><draw:text-box><text:p>s</text:p></draw:text-box></draw:frame></draw:page></office:presentation>`))
	if p := res.Parts[0]; p.Display != gofastcore.DisplayHidden || len(p.Blocks) != 1 || p.Blocks[0].Display != gofastcore.DisplayHidden {
		t.Errorf("hidden slide %+v", p)
	}
}
