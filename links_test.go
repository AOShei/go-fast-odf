package gofastodf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// imageHrefs gives each image block's alt text and Image.Href.
func imageHrefs(doc *gofastcore.Document) []string {
	var out []string
	for _, b := range doc.AllBlocks() {
		if b.Kind == gofastcore.KindImage {
			out = append(out, b.Text+"="+b.Image.Href)
		}
	}
	return out
}

// TestImageHref: a picture inside a drawing's link (draw:a), or inside a
// text link in a paragraph, has the link's address in Image.Href, whether
// or not Options.Spans asks for spans, as go-fast-html gives an img inside
// an a; an image map's areas are not this.
func TestImageHref(t *testing.T) {
	png := member{name: "Pictures/a.png", data: "png"}
	pic := func(alt string) string {
		return `<draw:frame><draw:image xlink:href="Pictures/a.png"/><svg:title>` + alt + `</svg:title></draw:frame>`
	}
	spans := &gofastcore.Options{Spans: true}
	for _, c := range []struct {
		name, body, want string
	}{
		{"draw:a", `<text:p>x<draw:a xlink:href="https://example.org/a b" office:target-frame-name="_blank">` + pic("A") + `</draw:a>` + pic("B") + `</text:p>`,
			"A=https://example.org/a b|B="},
		{"group", `<text:p><draw:a xlink:href="#Page 2"><draw:g>` + pic("G") + `</draw:g></draw:a></text:p>`, "G=#Page 2"},
		{"text:a", `<text:p><text:a xlink:href="https://example.org/t">see ` + pic("T") + `</text:a></text:p>`, "T=https://example.org/t"},
		{"no address", `<text:p><draw:a>` + pic("N") + `</draw:a></text:p>`, "N="},
		{"image map", `<text:p><draw:frame><draw:image xlink:href="Pictures/a.png"/><svg:title>M</svg:title><draw:image-map>` +
			`<draw:area-rectangle xlink:href="https://example.org/m"><svg:title>Area</svg:title></draw:area-rectangle></draw:image-map></draw:frame></text:p>`, "M="},
	} {
		data := textDoc(t, "", c.body, png)
		for _, opts := range []*gofastcore.Options{spans, nil} {
			if got := strings.Join(imageHrefs(extract(t, data, opts)), "|"); got != c.want {
				t.Errorf("%s (spans %v): got %q, want %q", c.name, opts != nil, got, c.want)
			}
		}
	}

	// On a slide, as Impress writes a picture with a link.
	slide := `<office:presentation><draw:page draw:name="S1"><draw:a xlink:href="https://example.org/s">` +
		`<draw:frame svg:x="1cm" svg:y="1cm"><draw:image xlink:href="Pictures/a.png"/><svg:desc>Logo</svg:desc></draw:frame></draw:a></draw:page></office:presentation>`
	for _, opts := range []*gofastcore.Options{spans, nil} {
		doc := extract(t, bodyDoc(t, slideMIME, "", slide, png), opts)
		if got := strings.Join(imageHrefs(doc), "|"); got != "Logo=https://example.org/s" {
			t.Errorf("slide (spans %v): %q", opts != nil, got)
		}
	}

	// Markdown writes the link around the picture.
	doc := extract(t, textDoc(t, "", `<text:p><draw:a xlink:href="https://example.org/">`+pic("Logo")+`</draw:a></text:p>`, png), spans)
	var md bytes.Buffer
	if err := doc.WriteMarkdown(&md, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md.String(), "[![Logo](Pictures/a.png)](<https://example.org/>)") {
		t.Errorf("markdown %q", md.String())
	}
}

// TestImageHrefBudget: the address counts against the text budget, as a
// link's does.
func TestImageHrefBudget(t *testing.T) {
	png := member{name: "Pictures/a.png", data: "png"}
	long := strings.Repeat("x", 4000)
	data := textDoc(t, "", `<text:p><draw:a xlink:href="`+long+`"><draw:frame><draw:image xlink:href="Pictures/a.png"/></draw:frame></draw:a></text:p>`, png)
	for _, spans := range []bool{true, false} {
		at := func(limit int) bool {
			doc := extract(t, data, &gofastcore.Options{Spans: spans, Limits: gofastcore.Limits{MaxTextBytes: int64(limit)}})
			return len(imageHrefs(doc)) == 1
		}
		// Find the least budget that gives the picture, then check that
		// the address is in it.
		lo, hi := 0, 1<<20
		for lo < hi {
			m := (lo + hi) / 2
			if at(m) {
				hi = m
			} else {
				lo = m + 1
			}
		}
		if lo < gofastcore.BlockCost+len(long) {
			t.Errorf("spans %v: the picture is given with a budget of %d, less than a block and its address (%d)", spans, lo, gofastcore.BlockCost+len(long))
		}
	}
}

// TestAreaLinks: the notes of an image map's area (svg:title, svg:desc)
// carry its address as a link span over their whole text, with
// Options.Spans, as go-fast-html gives an area's alt; an area with an
// address and no text has no note.
func TestAreaLinks(t *testing.T) {
	area := func(attrs, inner string) string {
		return `<draw:area-rectangle svg:x="0cm" svg:y="0cm" svg:width="1cm" svg:height="1cm" ` + attrs + `>` + inner + `</draw:area-rectangle>`
	}
	areas := area(`xlink:href="https://example.org/x"`, `<svg:title>Go to X</svg:title><svg:desc>Section X</svg:desc>`) +
		area(`xlink:href="#page2"`, `<svg:desc>Y</svg:desc>`) +
		area(`xlink:href="https://example.org/z"`, ``) +
		area(`draw:nohref="nohref"`, `<svg:title>No link</svg:title>`)
	data := textDoc(t, "", `<text:p><draw:frame><draw:image xlink:href="Pictures/a.png"/><svg:title>Map</svg:title><draw:image-map>`+
		areas+`</draw:image-map></draw:frame></text:p>`, member{name: "Pictures/a.png", data: "png"})
	notes := func(doc *gofastcore.Document) []string {
		var out []string
		for _, b := range doc.AllBlocks() {
			if b.Kind != gofastcore.KindNote {
				continue
			}
			s := b.Attrs["attribute"] + ":" + b.Text
			for _, sp := range b.Spans {
				s += fmt.Sprintf("[%d,%d %s]", sp.Start, sp.End, sp.Href)
			}
			out = append(out, s)
		}
		return out
	}
	want := "svg:title:Go to X[0,7 https://example.org/x]|svg:desc:Section X[0,9 https://example.org/x]|svg:desc:Y[0,1 #page2]|svg:title:No link"
	if got := strings.Join(notes(extract(t, data, &gofastcore.Options{Spans: true})), "|"); got != want {
		t.Errorf("notes\n got %s\nwant %s", got, want)
	}
	if got := strings.Join(notes(extract(t, data, nil)), "|"); got != "svg:title:Go to X|svg:desc:Section X|svg:desc:Y|svg:title:No link" {
		t.Errorf("without spans: %s", got)
	}
}

// TestUnreadContentMessage: content not read is one input.unread_content
// for the document, every kind in it, worded by core's
// UnreadContentMessage as every go-fast library words it.
func TestUnreadContentMessage(t *testing.T) {
	body := `<text:p>` +
		`<draw:frame><draw:object xlink:href="./Object 1"/></draw:frame>` +
		`<draw:frame><draw:object xlink:href="./Object 2"/></draw:frame>` +
		`<draw:frame><draw:plugin xlink:href="p.swf"/></draw:frame>` +
		`<draw:frame><draw:floating-frame xlink:href="f.html"/></draw:frame></text:p>`
	var got []string
	for _, w := range extract(t, textDoc(t, "", body), nil).AllWarnings() {
		if w.Code == gofastcore.WarnInputUnreadContent {
			got = append(got, w.Message)
		}
	}
	if want := "2 embedded objects, 1 floating frame, 1 plug-in"; len(got) != 1 || got[0] != want {
		t.Errorf("unread content: %q, want %q", got, want)
	}
}
