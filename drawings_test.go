package gofastodf

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

const drawMIME = "application/vnd.oasis.opendocument.graphics"

// A drawing is read as one part of kind page per draw:page, its shapes in
// reading order, with the text of its master page and what its layers
// declare.
func TestDrawing(t *testing.T) {
	styles := stylesXML(``,
		`<style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="21cm" fo:page-height="29.7cm"/></style:page-layout>`,
		`<draw:layer-set><draw:layer draw:name="layout"/><draw:layer draw:name="Notes" draw:display="none"/><draw:layer draw:name="Print" draw:display="printer"/></draw:layer-set>`+
			`<style:master-page style:name="Default" style:page-layout-name="PM1">`+
			`<draw:frame svg:x="1cm" svg:y="1cm"><draw:text-box><text:p>Company</text:p></draw:text-box></draw:frame>`+
			`<draw:custom-shape svg:x="1cm" svg:y="27cm"><text:p>Drawing 12</text:p></draw:custom-shape>`+
			`</style:master-page>`)
	body := `<office:drawing>` +
		`<draw:page draw:name="Plan" draw:master-page-name="Default">` +
		`<draw:custom-shape svg:x="10cm" svg:y="12cm"><text:p>Pump</text:p></draw:custom-shape>` +
		`<draw:rect svg:x="2cm" svg:y="12cm"><text:p>Tank</text:p></draw:rect>` +
		`<draw:frame svg:x="2cm" svg:y="3cm"><draw:text-box><text:p>Water system</text:p></draw:text-box></draw:frame>` +
		`<draw:connector svg:x1="4cm" svg:y1="12cm" svg:x2="10cm" svg:y2="12cm"><text:p>flow</text:p></draw:connector>` +
		`<draw:g><draw:ellipse svg:x="2cm" svg:y="16cm"><text:p>In a group</text:p></draw:ellipse></draw:g>` +
		`<draw:custom-shape draw:layer="Notes" svg:x="2cm" svg:y="20cm"><text:p>check later</text:p></draw:custom-shape>` +
		`<draw:custom-shape draw:layer="Print" svg:x="2cm" svg:y="22cm"><text:p>printed only</text:p></draw:custom-shape>` +
		`<draw:custom-shape svg:x="2cm" svg:y="25cm"><text:p>Last</text:p></draw:custom-shape>` +
		`</draw:page>` +
		`<draw:page draw:name="page2" draw:master-page-name="Default"/>` +
		`</office:drawing>`
	doc := extract(t, bodyDoc(t, drawMIME, "", body, member{name: "styles.xml", data: styles}), nil)
	if doc.Source.Format != "odg" || doc.Source.MIME != drawMIME || len(doc.Parts) != 2 {
		t.Fatalf("format %s %s, %d parts", doc.Source.Format, doc.Source.MIME, len(doc.Parts))
	}
	p1 := doc.Parts[0]
	if p1.Kind != gofastcore.PartPage || p1.Name != "Plan" || p1.Number != 1 {
		t.Errorf("page %q %v %d", p1.Name, p1.Kind, p1.Number)
	}
	// Shapes from the top down and, at one height, from the left; a
	// connector stands at its start point (it follows the title, which
	// is higher, and comes before the pump, to its right); a group's
	// shapes are read in it, the group placed where its first shape
	// stands (16 cm, not at the layered shape before it in the file). The master's shapes come after the page's own, as header and
	// footer by where they stand on its A4 page.
	check(t, p1.Blocks, `
paragraph Water system
paragraph Tank
paragraph flow
paragraph Pump
paragraph In a group
paragraph{hidden} check later
paragraph printed only
paragraph Last
header Company
footer Drawing 12`)
	// A layer that is not displayed hides its shapes; one shown only when
	// printing is shown.
	if p1.Blocks[5].Display != gofastcore.DisplayHidden || p1.Blocks[6].Display != 0 {
		t.Errorf("layers %v %v", p1.Blocks[5].Display, p1.Blocks[6].Display)
	}
	// A page with nothing of its own still shows its master's text.
	p2 := doc.Parts[1]
	if p2.Kind != gofastcore.PartPage || p2.Name != "page2" {
		t.Errorf("page 2 %q %v", p2.Name, p2.Kind)
	}
	check(t, p2.Blocks, `
header Company
footer Drawing 12`)

	// One page asked for.
	one := extract(t, bodyDoc(t, drawMIME, "", body, member{name: "styles.xml", data: styles}), &gofastcore.Options{Parts: gofastcore.PartRange{First: 2, Last: 2}})
	if len(one.Parts) != 1 || one.Parts[0].Number != 2 || one.Parts[0].Kind != gofastcore.PartPage {
		t.Errorf("page 2 alone: %+v", one.Parts)
	}
}

// Templates, flat files, a drawing whose media type is not said, and an
// empty drawing.
func TestDrawingVariants(t *testing.T) {
	page := `<office:drawing><draw:page draw:name="page1"><draw:custom-shape><text:p>Box</text:p></draw:custom-shape></draw:page></office:drawing>`
	cases := []struct {
		name, mime, wantMIME string
	}{
		{"drawing", drawMIME, drawMIME},
		{"template", "application/vnd.oasis.opendocument.graphics-template", "application/vnd.oasis.opendocument.graphics-template"},
		// A media type no standard names (as an old producer wrote): the
		// body says what the document is.
		{"unnamed", "application/vnd.oasis.opendocument.drawing", drawMIME},
		{"none", "", drawMIME},
	}
	for _, c := range cases {
		doc := extract(t, bodyDoc(t, c.mime, "", page), nil)
		if doc.Source.Format != "odg" || doc.Source.MIME != c.wantMIME || doc.Parts[0].Kind != gofastcore.PartPage {
			t.Errorf("%s: %s %s %v", c.name, doc.Source.Format, doc.Source.MIME, doc.Parts[0].Kind)
		}
		check(t, doc.Parts[0].Blocks, `paragraph Box`)
	}
	flat := []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document` + namespaces + ` office:version="1.3" office:mimetype="` + drawMIME + `"><office:body>` + page + `</office:body></office:document>`)
	doc := extract(t, flat, nil)
	if doc.Source.Format != "fodg" || doc.Source.MIME != "application/vnd.oasis.opendocument.graphics-flat-xml" || doc.Parts[0].Kind != gofastcore.PartPage {
		t.Errorf("fodg: %+v %v", doc.Source, doc.Parts[0].Kind)
	}
	// No page at all: one empty page, said to be empty.
	empty := extract(t, bodyDoc(t, drawMIME, "", `<office:drawing/>`), nil)
	if len(empty.Parts) != 1 || empty.Parts[0].Kind != gofastcore.PartPage || !empty.Parts[0].Has(gofastcore.WarnPartNoText) {
		t.Errorf("empty drawing %+v", empty.Parts)
	}
	// No body: one part of the drawing's kind.
	bare := extract(t, pkg(t, drawMIME, member{name: "content.xml", data: "<x/>"}), nil)
	if bare.Source.Format != "odg" || bare.Parts[0].Kind != gofastcore.PartPage {
		t.Errorf("no body %s %v", bare.Source.Format, bare.Parts[0].Kind)
	}
	// A package that says it is a drawing and holds a presentation is
	// read as its body says, and the disagreement said (it was
	// ErrMalformed).
	odd := extract(t, bodyDoc(t, drawMIME, "", `<office:presentation><draw:page/></office:presentation>`), nil)
	w := warningOf(odd, gofastcore.WarnInputAmbiguous)
	if odd.Source.Format != "odp" || odd.Source.MIME != slideMIME || odd.Parts[0].Kind != gofastcore.PartSlide || w == nil ||
		w.Message != "the file's media type says odg ("+drawMIME+"), but its body is office:presentation; it is read as its body says (odp)" {
		t.Errorf("a drawing holding a presentation: %+v %v %+v", odd.Source, odd.Parts[0].Kind, odd.Warnings)
	}
}

// A drawing embedded in a text document is handed to the caller's
// extractor, which reads it; one held whole in a flat file is said to be
// left unread.
func TestEmbeddedDrawing(t *testing.T) {
	inner := `<office:document-content` + namespaces + `><office:body><office:drawing><draw:page draw:name="page1">` +
		`<draw:custom-shape><text:p>Inside</text:p></draw:custom-shape></draw:page></office:drawing></office:body></office:document-content>`
	data := textDoc(t, "", `<text:p>Before</text:p><text:p><draw:frame><draw:object xlink:href="./Object 1"/></draw:frame></text:p>`,
		member{name: "Object 1/content.xml", data: inner})
	var mimes []string
	opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		mimes = append(mimes, mime)
		return Extract(ctx, r, size, o)
	}}
	doc := extract(t, data, opts)
	if len(doc.Children) != 1 || doc.Children[0].Source.Format != "odg" {
		t.Fatalf("children %d %v", len(doc.Children), mimes)
	}
	if mimes[0] != drawMIME {
		t.Errorf("child media type %q", mimes[0])
	}
	check(t, doc.Children[0].Parts[0].Blocks, `paragraph Inside`)
	// It stands where its frame does, in the body's content.xml.
	if o := doc.Children[0].Source.Origin; o == nil || o.Part != 1 || o.Loc.Length == 0 || o.Loc.Path != "" {
		t.Errorf("child origin %+v", o)
	} else if body := content("", `<text:p>Before</text:p><text:p><draw:frame><draw:object xlink:href="./Object 1"/></draw:frame></text:p>`); body[o.Loc.Offset:o.Loc.Offset+o.Loc.Length] != `<draw:frame><draw:object xlink:href="./Object 1"/></draw:frame>` {
		t.Errorf("child origin at %q", body[o.Loc.Offset:o.Loc.Offset+o.Loc.Length])
	}

	flat := []byte(`<office:document` + namespaces + ` office:mimetype="application/vnd.oasis.opendocument.text"><office:body><office:text>` +
		`<text:p>Before</text:p><text:p><draw:frame><draw:object><office:document><office:body><office:drawing><draw:page><draw:custom-shape><text:p>Held</text:p></draw:custom-shape></draw:page></office:drawing></office:body></office:document></draw:object></draw:frame></text:p>` +
		`</office:text></office:body></office:document>`)
	// Held whole in a flat file, the drawing is a flat file of its own,
	// with the namespaces the file's root declares and it does not.
	mimes = nil
	fdoc, err := Extract(context.Background(), bytes.NewReader(flat), int64(len(flat)), opts)
	if err != nil {
		t.Fatal(err)
	}
	if hasWarning(fdoc, gofastcore.WarnInputUnreadContent) || len(fdoc.Children) != 1 || len(mimes) != 1 || mimes[0] != drawMIME+"-flat-xml" {
		t.Fatalf("a drawing held in a flat file: children %d %v, warnings %+v", len(fdoc.Children), mimes, fdoc.AllWarnings())
	}
	child := fdoc.Children[0]
	if child.Source.Name != "object" || child.Source.Format != "fodg" {
		t.Errorf("child source %+v", child.Source)
	}
	check(t, child.Parts[0].Blocks, `paragraph Held`)
	check(t, fdoc.Parts[0].Blocks, `paragraph Before`)
}

// TestTextOnPicture: the text a picture holds (draw:image with text:p or
// text:list, as LibreOffice writes text typed on a picture) is read after
// the picture's block, in the frame's place and with the frame's display
// reasons, and with ImagesNone as well; the other forms of the same
// picture are not read again.
func TestTextOnPicture(t *testing.T) {
	styles := stylesXML(``, ``, `<draw:layer-set><draw:layer draw:name="layout"/><draw:layer draw:name="secret" draw:display="none"/></draw:layer-set>`)
	body := `<office:drawing><draw:page draw:name="page1">` +
		`<draw:custom-shape svg:x="2cm" svg:y="12cm"><text:p>Below</text:p></draw:custom-shape>` +
		`<draw:frame draw:layer="layout" svg:x="2cm" svg:y="5cm"><draw:image xlink:href="Pictures/a.svg">` +
		`<text:p>ABC</text:p><text:list><text:list-item><text:p>SVG With Text</text:p></text:list-item></text:list></draw:image>` +
		`<draw:image xlink:href="Pictures/a.png"><text:p>ABC</text:p></draw:image><svg:title>Logo</svg:title></draw:frame>` +
		`<draw:frame draw:layer="secret" svg:x="2cm" svg:y="8cm"><draw:image xlink:href="Pictures/a.svg"><text:p>Draft</text:p></draw:image></draw:frame>` +
		`<draw:custom-shape svg:x="2cm" svg:y="1cm"><text:p>Above</text:p></draw:custom-shape>` +
		`</draw:page></office:drawing>`
	data := bodyDoc(t, drawMIME, "", body, member{name: "styles.xml", data: styles},
		member{name: "Pictures/a.svg", data: "<svg/>"}, member{name: "Pictures/a.png", data: "png"})
	check(t, extract(t, data, nil).Parts[0].Blocks, `
paragraph Above
image Logo
paragraph ABC
list_item1[•] SVG With Text
image{hidden}
paragraph{hidden} Draft
paragraph Below`)
	check(t, extract(t, data, &gofastcore.Options{Images: gofastcore.ImagesNone}).Parts[0].Blocks, `
paragraph Above
paragraph ABC
list_item1[•] SVG With Text
paragraph{hidden} Draft
paragraph Below`)
}

// TestQRCodeAndSignatureLine: the text a QR code encodes
// (loext:qrcode office:string-value) and the signer's name, title,
// e-mail address and instructions of a signature line
// (loext:signatureline) are attribute notes after the frame's picture,
// with no display reason, whatever Options.Images says.
func TestQRCodeAndSignatureLine(t *testing.T) {
	data := textDoc(t, "",
		`<text:p>Scan<draw:frame draw:name="Shape1"><draw:image xlink:href="Pictures/q.svg"><text:p/></draw:image>`+
			`<draw:image xlink:href="Pictures/q.png"/>`+
			`<loext:qrcode office:string-value=" www.libreoffice.org " loext:qrcode-errorcorrection="low" loext:qrcode-border="5"/></draw:frame></text:p>`+
			`<text:p>Sign<draw:frame draw:name="Sig" draw:display="none"><draw:image xlink:href="Pictures/s.svg"/>`+
			`<loext:signatureline loext:id="{1}" loext:suggested-signer-name="Ada Lovelace" loext:suggested-signer-title="Director"`+
			` loext:suggested-signer-email="ada@example.com" loext:signing-instructions="Sign here." loext:show-sign-date="true"/></draw:frame></text:p>`+
			`<text:p><draw:frame><draw:image xlink:href="Pictures/q.svg"/><loext:qrcode office:string-value=""/></draw:frame></text:p>`,
		member{name: "Pictures/q.svg", data: "<svg/>"}, member{name: "Pictures/q.png", data: "png"}, member{name: "Pictures/s.svg", data: "<svg/>"})
	b := body(t, extract(t, data, nil))
	check(t, b, `
paragraph Scan
image
note www.libreoffice.org
paragraph Sign
image{hidden}
note Ada Lovelace
note Director
note ada@example.com
note Sign here.
image`)
	want := []string{"office:string-value", "loext:suggested-signer-name", "loext:suggested-signer-title", "loext:suggested-signer-email", "loext:signing-instructions"}
	var got []string
	for _, x := range b {
		if x.Kind == gofastcore.KindNote {
			if x.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute {
				t.Errorf("note type %q", x.Attrs[gofastcore.AttrNoteType])
			}
			got = append(got, x.Attrs["attribute"])
		}
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("attributes %v, want %v", got, want)
	}
	check(t, body(t, extract(t, data, &gofastcore.Options{Images: gofastcore.ImagesNone})), `
paragraph Scan
note www.libreoffice.org
paragraph Sign
note Ada Lovelace
note Director
note ada@example.com
note Sign here.`)
}

// TestImageMap: the title and description of each area of a picture's
// image map (svg:title, svg:desc in draw:area-*) are attribute notes
// after the picture, a description repeating the title given once; an
// area's address is an ordinary hyperlink, not an external reference,
// unless it runs a macro, which is active content, as are an area's
// event handlers: what each runs is a macro code block after the area's
// notes.
func TestImageMap(t *testing.T) {
	const script = `xmlns:script="urn:oasis:names:tc:opendocument:xmlns:script:1.0"`
	area := func(kind, attrs, inner string) string {
		return `<draw:area-` + kind + ` ` + attrs + `>` + inner + `</draw:area-` + kind + `>`
	}
	frame := func(areas string) string {
		return `<text:p>Plan<draw:frame draw:name="Map"><draw:image xlink:href="Pictures/a.png"/><svg:title>Site plan</svg:title>` +
			`<draw:image-map>` + areas + `</draw:image-map></draw:frame></text:p>`
	}
	links := area("rectangle", `xlink:href="https://example.com/north" office:target-frame-name="_blank" svg:x="0cm" svg:y="0cm" svg:width="1cm" svg:height="1cm"`,
		`<svg:title>North door</svg:title><svg:desc>Entrance from the car park</svg:desc>`) +
		area("circle", `xlink:href="#page2" svg:cx="1cm" svg:cy="1cm" svg:r="1cm"`, `<svg:title> Lobby </svg:title><svg:desc>Lobby</svg:desc>`) +
		area("polygon", `draw:nohref="nohref" svg:points="0,0 1,1 0,1"`, `<svg:desc>Garden</svg:desc>`)
	png := member{name: "Pictures/a.png", data: "png"}
	data := textDoc(t, "", frame(links), png)
	doc := extract(t, data, nil)
	b := body(t, doc)
	check(t, b, `
paragraph Plan
image Site plan
note North door
note Entrance from the car park
note Lobby
note Garden`)
	var got []string
	for _, x := range b[2:] {
		if x.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute {
			t.Errorf("note type %q", x.Attrs[gofastcore.AttrNoteType])
		}
		got = append(got, x.Attrs["attribute"])
	}
	if want := "svg:title svg:desc svg:title svg:desc"; strings.Join(got, " ") != want {
		t.Errorf("attributes %v, want %s", got, want)
	}
	if hasWarning(doc, gofastcore.WarnInputExternalReference) || hasWarning(doc, gofastcore.WarnInputActiveContent) {
		t.Errorf("warnings %+v", doc.Warnings)
	}
	check(t, body(t, extract(t, data, &gofastcore.Options{Images: gofastcore.ImagesNone})), `
paragraph Plan
note North door
note Entrance from the car park
note Lobby
note Garden`)
	for name, areas := range map[string]string{
		"macro": area("rectangle", `xlink:href="vnd.sun.star.script:Standard.Module1.Main?language=Basic&amp;location=document"`, `<svg:title>Run</svg:title>`),
		"event handler": area("rectangle", `xlink:href="https://example.com/"`,
			`<svg:title>Run</svg:title><office:event-listeners><script:event-listener `+script+` script:language="ooo:script" script:event-name="dom:mouseover" xlink:href="vnd.sun.star.script:Standard.Module1.Main?language=Basic&amp;location=document"/></office:event-listeners>`),
	} {
		doc := extract(t, textDoc(t, "", frame(areas), png), nil)
		if !hasWarning(doc, gofastcore.WarnInputActiveContent) {
			t.Errorf("%s: no input.active_content", name)
		}
		// What the address or the handler runs, an action after the
		// area it belongs to.
		want := "paragraph Plan\nimage Site plan\nnote Run\ncode Action link: vnd.sun.star.script:Standard.Module1.Main?language=Basic&location=document"
		if name == "event handler" {
			want = "paragraph Plan\nimage Site plan\nnote Run\ncode Action run macro: vnd.sun.star.script:Standard.Module1.Main?language=Basic&location=document (on dom:mouseover)"
		}
		check(t, body(t, doc), want)
	}
}

// As LibreOffice writes a flat file: an XML declaration, and a text
// document held in a spreadsheet's frame with its own namespace
// declarations and its own styles. It is handed on as a flat text file
// named by its frame, its text read there and not in the spreadsheet.
func TestFlatHeldDocument(t *testing.T) {
	flat := []byte(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<office:document` + namespaces + ` office:mimetype="application/vnd.oasis.opendocument.spreadsheet">` +
		`<office:body><office:spreadsheet><table:table table:name="S"><table:table-row><table:table-cell office:value-type="string"><text:p>Cell</text:p>` +
		`<draw:frame draw:name="Notes"><draw:object>` + "\n   " +
		`<office:document` + namespaces + ` office:version="1.3" office:mimetype="application/vnd.oasis.opendocument.text">` +
		`<office:automatic-styles><style:style style:name="P1" style:family="paragraph"/></office:automatic-styles>` +
		`<office:body><office:text><text:h text:outline-level="1">Title</text:h><text:p text:style-name="P1">Inner &amp; text</text:p></office:text></office:body>` +
		`</office:document>` + "\n  " + `</draw:object></draw:frame>` +
		`</table:table-cell></table:table-row></table:table></office:spreadsheet></office:body></office:document>`)
	var mimes []string
	opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		mimes = append(mimes, mime)
		return Extract(ctx, r, size, o)
	}}
	doc, err := Extract(context.Background(), bytes.NewReader(flat), int64(len(flat)), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Children) != 1 || len(mimes) != 1 || mimes[0] != textMIME+"-flat-xml" || hasWarning(doc, gofastcore.WarnInputUnreadContent) {
		t.Fatalf("children %d %v, warnings %+v", len(doc.Children), mimes, doc.AllWarnings())
	}
	child := doc.Children[0]
	if child.Source.Name != "Notes" || child.Source.Format != "fodt" {
		t.Errorf("child source %+v", child.Source)
	}
	check(t, child.Parts[0].Blocks, "heading1 Title\nparagraph Inner & text")
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if strings.Contains(b.Text, "Inner") || b.Table != nil && strings.Contains(strings.Join(b.Table.Rows[0], " "), "Inner") {
				t.Errorf("the held document's text is in the spreadsheet: %+v", b)
			}
		}
	}
}
