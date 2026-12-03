package odpkg

import (
	"bytes"
	"io"
	"regexp"
)

// maxFlatTag bounds the bytes looked through for a start tag of a flat
// file: the root's, or an embedded document's (LibreOffice writes some
// forty namespace declarations, about 3 KB).
const maxFlatTag = 64 << 10

// FlatElement returns an element of a flat file as a document of its own:
// its bytes, from the start tag that ends at tagEnd (the scanner's Offset
// at its Start) to end (its Offset after the element's End), with the
// file's XML declaration before it, and the namespace declarations of the
// file's root element that its start tag lacks added to that tag, so that
// it reads as it read in the file. qname is the element's name as written.
// ok is false where the bytes are not that element: one read from an
// entity's replacement, or in a file not in UTF-8 or ASCII.
func (p *Package) FlatElement(tagEnd, end int64, qname []byte) (data []byte, ok bool) {
	if p.flat == nil || tagEnd <= 0 || end <= tagEnd || end > p.flatSize {
		return nil, false
	}
	// The start tag: from the last '<' before its end, which a value in
	// it cannot hold.
	from := max(tagEnd-maxFlatTag, 0)
	win := make([]byte, tagEnd-from)
	if _, err := p.flat.ReadAt(win, from); err != nil && err != io.EOF {
		return nil, false
	}
	lt := bytes.LastIndexByte(win, '<')
	if lt < 0 {
		return nil, false
	}
	tag := win[lt:]
	if !bytes.HasPrefix(tag[1:], qname) || len(tag) < 2+len(qname) || !nameEnd(tag[1+len(qname)]) {
		return nil, false
	}
	body := make([]byte, end-tagEnd)
	if _, err := p.flat.ReadAt(body, tagEnd); err != nil && err != io.EOF {
		return nil, false
	}
	closing := bytes.TrimRight(body, " \t\r\n")
	if !bytes.HasSuffix(closing, []byte(">")) || !bytes.Contains(closing[max(len(closing)-len(qname)-8, 0):], append([]byte("</"), qname...)) {
		// An element written <x/> has no end tag: it holds no document.
		return nil, false
	}
	decl, rootNS := p.flatRoot()
	own := map[string]bool{}
	for _, m := range xmlnsDecl.FindAllSubmatch(tag, -1) {
		own[string(m[1])] = true
	}
	out := make([]byte, 0, len(decl)+len(tag)+len(body)+len(rootNS)*64)
	out = append(out, decl...)
	out = append(out, '<')
	out = append(out, qname...)
	for _, d := range rootNS {
		if !own[d.prefix] {
			out = append(out, ' ')
			out = append(out, d.decl...)
		}
	}
	out = append(out, tag[1+len(qname):]...)
	out = append(out, body...)
	return out, true
}

// nameEnd reports whether c can follow an element's name in its tag.
func nameEnd(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '>' || c == '/'
}

// xmlnsDecl matches a namespace declaration in a start tag: its prefix
// ("" for the default namespace).
var xmlnsDecl = regexp.MustCompile(`[ \t\r\n]xmlns(?::([^ \t\r\n=]+))?[ \t\r\n]*=[ \t\r\n]*(?:"[^"]*"|'[^']*')`)

type nsDecl struct {
	prefix string
	decl   []byte // as written: xmlns:p="uri"
}

// flatRoot returns the flat file's XML declaration, if any, and the
// namespace declarations of its root element's start tag.
func (p *Package) flatRoot() (decl []byte, list []nsDecl) {
	head := make([]byte, min(p.flatSize, maxFlatTag))
	n, _ := p.flat.ReadAt(head, 0)
	head = head[:n]
	rest := head
	if bytes.HasPrefix(rest, []byte("\xEF\xBB\xBF")) {
		rest = rest[3:]
	}
	if bytes.HasPrefix(rest, []byte("<?xml")) {
		if i := bytes.Index(rest, []byte("?>")); i >= 0 {
			decl = rest[:i+2]
			rest = rest[i+2:]
		}
	}
	// The root's start tag: the first '<' that opens an element, past
	// comments, processing instructions and a document type.
	for {
		i := bytes.IndexByte(rest, '<')
		if i < 0 || i+1 >= len(rest) {
			return decl, nil
		}
		rest = rest[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			j := bytes.Index(rest, []byte("-->"))
			if j < 0 {
				return decl, nil
			}
			rest = rest[j+3:]
			continue
		case rest[1] == '?' || rest[1] == '!':
			j := bytes.IndexByte(rest, '>')
			if j < 0 {
				return decl, nil
			}
			rest = rest[j+1:]
			continue
		}
		j := bytes.IndexByte(rest, '>')
		if j < 0 {
			return decl, nil
		}
		for _, m := range xmlnsDecl.FindAllSubmatchIndex(rest[:j], -1) {
			prefix := ""
			if m[2] >= 0 {
				prefix = string(rest[m[2]:m[3]])
			}
			list = append(list, nsDecl{prefix: prefix, decl: rest[m[0]+1 : m[1]]})
		}
		return decl, list
	}
}
