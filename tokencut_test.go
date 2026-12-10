package gofastodf

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// generated is an input of head, then n copies of the byte fill, then
// tail, read through ReaderAt without being held.
type generated struct {
	head, tail string
	fill       byte
	n          int64
}

func (g *generated) size() int64 { return int64(len(g.head)) + g.n + int64(len(g.tail)) }

func (g *generated) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, io.ErrUnexpectedEOF
	}
	k := 0
	for k < len(p) && off < g.size() {
		switch h := int64(len(g.head)); {
		case off < h:
			c := copy(p[k:], g.head[off:])
			k += c
			off += int64(c)
		case off < h+g.n:
			c := int(min(int64(len(p)-k), h+g.n-off))
			for i := range c {
				p[k+i] = g.fill
			}
			k += c
			off += int64(c)
		default:
			c := copy(p[k:], g.tail[off-h-g.n:])
			k += c
			off += int64(c)
		}
	}
	if k < len(p) {
		return k, io.EOF
	}
	return k, nil
}

// TestLongAttribute: a paragraph whose link has an address of 20 MiB, a
// tag longer than the scanner's token limit (16 MiB). Since go-fast-core
// v0.6.3 the tag is cut there and counted in the scanner's one
// limit.exceeded, and the paragraphs after it are read; with v0.6.2 the
// stream failed at it (part.failed) and the text after it was lost. In a
// package (.odt, its content.xml deflated without being held) and in a
// flat file (.fodt, read from a ReaderAt that makes it as it is read).
func TestLongAttribute(t *testing.T) {
	if testing.Short() {
		t.Skip("20 MiB attribute")
	}
	const long = 20 << 20
	head := `<text:p>text before</text:p><text:p><text:a xlink:type="simple" xlink:href="data:text/plain;base64,`
	tail := `">link</text:a></text:p><text:p>text after</text:p>`
	contentHead, contentTail, _ := strings.Cut(content("", "\x00"), "\x00")
	odt := textPack(&limittest.Repeat{Head: []byte(contentHead + head), Body: []byte("A"), Count: long, Tail: []byte(tail + contentTail)})
	flat := &generated{
		head: `<?xml version="1.0" encoding="UTF-8"?><office:document` + namespaces + ` office:version="1.3" office:mimetype="application/vnd.oasis.opendocument.text">` +
			`<office:body><office:text>` + head,
		fill: 'A',
		n:    long,
		tail: tail + `</office:text></office:body></office:document>`,
	}
	for _, c := range []struct {
		name string
		r    io.ReaderAt
		size int64
	}{
		{"odt", bytes.NewReader(odt), int64(len(odt))},
		{"fodt", flat, flat.size()},
	} {
		doc, err := Extract(context.Background(), c.r, c.size, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if err := doc.Validate(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var got []string
		for _, b := range body(t, doc) {
			got = append(got, b.Kind.String()+" "+b.Text)
		}
		if g := strings.Join(got, "|"); !strings.HasPrefix(g, "paragraph text before|") || !strings.HasSuffix(g, "|paragraph text after") {
			t.Errorf("%s: blocks %q", c.name, got)
		}
		var limits []string
		for _, w := range doc.AllWarnings() {
			switch w.Code {
			case gofastcore.WarnPartFailed:
				t.Errorf("%s: %s %q", c.name, w.Code, w.Message)
			case gofastcore.WarnLimitExceeded:
				if w.Severity != gofastcore.SeverityError {
					t.Errorf("%s: %s at %s", c.name, w.Code, w.Severity)
				}
				limits = append(limits, w.Message)
			}
		}
		if want := "bounds of the XML scanner reached: 1 tag longer than the token limit cut"; !strings.Contains(strings.Join(limits, "\n"), want) {
			t.Errorf("%s: limit.exceeded %q, want %q", c.name, limits, want)
		}
	}
}
