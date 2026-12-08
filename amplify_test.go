package gofastodf

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"strconv"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// Each case is a small file that stands for far more than it is: a
// member that inflates to gigabytes, a cell repeated over a whole sheet,
// a master page drawn on every slide, documents embedded in each other
// past the depth limit. Read under a limit of a few megabytes, it
// must cost memory in proportion to the limit, not to what it stands for
// (go-fast-core/limittest says the rule). A case about the text limit
// sets MaxTextBytes and MaxDecodedBytes both to the limit: the
// decompression limit is the documented bound on the decompressed bytes
// held (an embedded document, an encrypted package, held whole).
func TestAmplification(t *testing.T) {
	stands := int64(limittest.Ratio * limittest.High)

	// A text of short paragraphs, the commonest content.
	para := "<text:p>Lorem ipsum dolor sit amet, consectetur adipiscing elit.</text:p>"
	textBomb := bomb(content("", "\x00"), para, stands)

	// styles.xml: a style defined again and again (the decompression
	// limit), and a header of as many paragraphs (the text limit: the
	// header is the document's first blocks).
	styleDef := `<style:style style:name="P1" style:family="paragraph"><style:text-properties fo:font-weight="bold"/></style:style>`
	stylesBomb := bomb(stylesXML("\x00", "", ""), styleDef, stands)
	headerBomb := bomb(stylesXML("", "", `<style:master-page style:name="Standard"><style:header>`+"\x00"+`</style:header></style:master-page>`), para, stands)

	// meta.xml: keywords, one after another.
	metaBomb := bomb(metaXML("\x00"), "<meta:keyword>amplification</meta:keyword>", stands)

	// A sheet of one row repeated a million times, of one cell repeated
	// sixteen thousand times: some seventeen billion cells of text in a
	// few hundred bytes. The cells a sheet holds are charged CellCost
	// each besides their text.
	const rows, cols = 1 << 20, 1 << 14
	sheetText := "Lorem ipsum dolor sit amet"
	sheet := sheetDocOf(`<office:spreadsheet><table:table table:name="S"><table:table-row table:number-rows-repeated="` + strconv.Itoa(rows) + `">` +
		cell(sheetText, `office:value-type="string" table:number-columns-repeated="`+strconv.Itoa(cols)+`"`) + `</table:table-row></table:table></office:spreadsheet>`)
	// The same in a table of a text document.
	table := textDocOf(`<table:table table:name="T"><table:table-column table:number-columns-repeated="` + strconv.Itoa(cols) + `"/>` +
		`<table:table-row table:number-rows-repeated="` + strconv.Itoa(rows) + `">` +
		cell(sheetText, `table:number-columns-repeated="`+strconv.Itoa(cols)+`"`) + `</table:table-row></table:table>`)

	// A chart's table, in an object of its own: its rows repeated, each
	// of a cell repeated, its value 64 KiB.
	chartValue := strings.Repeat("9", 64<<10)
	chartContent := `<?xml version="1.0" encoding="UTF-8"?><office:document-content` + namespaces + ` office:version="1.3"><office:body><office:chart>` +
		`<chart:chart chart:class="chart:bar"><table:table table:name="local-table"><table:table-rows>` +
		`<table:table-row table:number-rows-repeated="1048576"><table:table-cell table:number-columns-repeated="1048576" office:value-type="string"><text:p>` + chartValue + `</text:p></table:table-cell></table:table-row>` +
		`</table:table-rows></table:table></chart:chart></office:chart></office:body></office:document-content>`
	chart := pack(textMIME, `<manifest:file-entry manifest:full-path="Object 1/" manifest:media-type="application/vnd.oasis.opendocument.chart"/>`,
		limittest.Member{Name: "content.xml", Data: []byte(content("", `<text:p><draw:frame draw:name="Chart"><draw:object xlink:href="./Object 1"/></draw:frame></text:p>`))},
		limittest.Member{Name: "Object 1/content.xml", Data: []byte(chartContent)})

	// A presentation of 32768 slides, each of which shows what its
	// master page holds: a frame of a thousand paragraphs. (What a slide
	// costs by itself is the case of empty slides.)
	master := `<style:master-page style:name="M"><draw:frame svg:x="1cm" svg:y="1cm" svg:width="20cm" svg:height="10cm"><draw:text-box>` +
		strings.Repeat(para, 1000) + `</draw:text-box></draw:frame></style:master-page>`
	slide := `<draw:page draw:master-page-name="M"/>`
	slides := bomb(bodyContent(`<office:presentation>`+"\x00"+`</office:presentation>`), slide, 1<<15*int64(len(slide)))
	masters := pack(slideMIME, "", limittest.Member{Name: "content.xml", Big: slides},
		limittest.Member{Name: "styles.xml", Data: []byte(stylesXML("", "", master))})

	// Empty slides, empty sheets and empty paragraphs: a part, or a
	// paragraph, for every few bytes. They hold no text: the
	// decompression limit is the one that bounds them.
	emptySlides := bomb(bodyContent(`<office:presentation>`+"\x00"+`</office:presentation>`), `<draw:page/>`, stands)
	emptySheets := bomb(bodyContent(`<office:spreadsheet>`+"\x00"+`</office:spreadsheet>`), `<table:table table:name="S"/>`, stands)
	emptyParas := bomb(content("", "\x00"), `<text:p/>`, stands)

	// Spaces said by count: 25 bytes for 64 KiB of spaces, between two
	// words so that they are not trimmed away.
	spaces := `<text:p>a` + strings.Repeat(`<text:s text:c="65536"/>`, 16) + `x</text:p>`
	const spaced = 4096 // 4 GiB of spaces in 1.6 MiB of XML, not compressed
	spacesData := []byte(content("", strings.Repeat(spaces, spaced)))

	// A list whose label is the list style's prefix, 2048 section signs
	// (4 KiB), on every item.
	listStyle := `<text:list-style style:name="L1"><text:list-level-style-number text:level="1" style:num-format="1" style:num-prefix="` + strings.Repeat(string(rune(0xA7)), 2048) + `"/></text:list-style>`
	listItem := `<text:list text:style-name="L1"><text:list-item><text:p>x</text:p></text:list-item></text:list>`
	listBomb := bomb(content(listStyle, "\x00"), listItem, int64(len(listItem))<<20)
	listStands := listBomb.Count * 4 << 10

	// A picture member that inflates to gigabytes, read for its data;
	// an OLE object member the same; a picture held in content.xml in
	// base64, inflating to gigabytes of it.
	zeros := limittest.Zeros(stands + 1)
	picture := pack(textMIME, "", limittest.Member{Name: "content.xml", Data: []byte(content("", `<text:p><draw:frame><draw:image xlink:href="Pictures/a.png"/></draw:frame></text:p>`))},
		limittest.Member{Name: "Pictures/a.png", Big: &zeros})
	ole := pack(textMIME, "", limittest.Member{Name: "content.xml", Data: []byte(content("", `<text:p><draw:frame><draw:object-ole xlink:href="./Object 2"/></draw:frame></text:p>`))},
		limittest.Member{Name: "Object 2", Big: &zeros})
	b64 := strings.Repeat(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x89, 0x50, 0x4E}, 1<<10)), 16) + "\n"
	inline := bomb(content("", `<text:p><draw:frame><draw:image><office:binary-data>`+"\x00"+`</office:binary-data></draw:image></draw:frame></text:p>`), b64, stands)

	// A text document that holds a text document as an object, which
	// holds another, one level past the depth limit; each level's
	// content.xml inflates to 320 MiB of long paragraphs after the
	// object. Long runs of one letter deflate a thousandfold, so that
	// the levels the decompression limit lets be read are as many as can
	// be.
	const levels = gofastcore.DefaultMaxDepth + 1
	object := `<text:p><draw:frame draw:name="Object 1"><draw:object xlink:href="./Object 1"/></draw:frame></text:p>`
	long := `<text:p>` + strings.Repeat("a", 1<<16) + `</text:p>`
	var nested []byte
	for level := levels; level >= 0; level-- {
		m := []limittest.Member{{Name: "content.xml", Big: bomb(content("", object+"\x00"), long, stands/levels)}}
		entries := ""
		if nested != nil {
			m = append(m, limittest.Member{Name: "Object 1", Data: nested})
			entries = `<manifest:file-entry manifest:full-path="Object 1" manifest:media-type="` + textMIME + `"/>`
		}
		nested = pack(textMIME, entries, m...)
	}
	// The same, each level a sub-document in the directory Object 1/ of
	// the one before (as LibreOffice stores objects): each is written
	// again as a package of its own to be handed on, with all it holds.
	var dirs []limittest.Member
	var dirEntries strings.Builder
	prefix := ""
	for level := 0; level <= levels; level++ {
		if level > 0 {
			dirEntries.WriteString(`<manifest:file-entry manifest:full-path="` + prefix + `" manifest:media-type="` + textMIME + `"/>`)
		}
		dirs = append(dirs, limittest.Member{Name: prefix + "content.xml", Big: bomb(content("", object+"\x00"), long, stands/levels)})
		prefix += "Object 1/"
	}
	dirNested := pack(textMIME, dirEntries.String(), dirs...)

	// content.xml encrypted (AES-256-CBC, a key by PBKDF2): the
	// ciphertext is the deflated bomb.
	encrypted := encryptedPack(textMIME, "content.xml", textBomb.Deflate(), stands)
	// A whole package encrypted (ODF 1.4's encrypted-package): it
	// inflates to a package whose content.xml is stored, the gigabytes
	// in the ciphertext's compression. The package it holds is larger
	// than MaxInputBytes, so it is refused whatever the limit.
	inner := storedPackage(textMIME, bomb(content("", "\x00"), para, stands))
	whole := encryptedPack(textMIME, "encrypted-package", inner.Deflate(), stands)

	child := func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		return Extract(ctx, r, size, o)
	}
	const decoded, text = "decoded", "text"
	cases := []struct {
		name   string
		data   []byte
		stands int64
		limits []string
		opts   gofastcore.Options
		// err is the error expected instead of a document.
		err error
		// depth: under the text limit the documents embedded are read
		// until a limit stops them, and the one past the deepest read is
		// listed with the limit's warning. The decompression limit is set
		// with the text limit, and each document is held whole, charged
		// to it: under the higher limit the documents are read as deep
		// as the depth limit lets them be; under the lower, the
		// decompression limit stops them first.
		depth bool
	}{
		{name: "content.xml", data: textPack(textBomb), stands: textBomb.Len(), limits: []string{decoded, text}},
		{name: "styles.xml", data: pack(textMIME, "", limittest.Member{Name: "content.xml", Data: []byte(content("", para))}, limittest.Member{Name: "styles.xml", Big: stylesBomb}),
			stands: stylesBomb.Len(), limits: []string{decoded}},
		{name: "header in styles.xml", data: pack(textMIME, "", limittest.Member{Name: "content.xml", Data: []byte(content("", para))}, limittest.Member{Name: "styles.xml", Big: headerBomb}),
			stands: headerBomb.Len(), limits: []string{decoded, text}},
		{name: "meta.xml", data: pack(textMIME, "", limittest.Member{Name: "content.xml", Data: []byte(content("", para))}, limittest.Member{Name: "meta.xml", Big: metaBomb}),
			stands: metaBomb.Len(), limits: []string{decoded}},
		{name: "repeated sheet cells", data: sheet, stands: rows * cols * int64(len(sheetText)), limits: []string{text}},
		{name: "repeated table cells", data: table, stands: rows * cols * int64(len(sheetText)), limits: []string{text}},
		{name: "repeated chart cells", data: chart, stands: 1 << 24 * int64(len(chartValue)), limits: []string{text}},
		{name: "master page on every slide", data: masters, stands: slides.Count * 1000 * int64(len(para)), limits: []string{text}},
		{name: "empty slides", data: pack(slideMIME, "", limittest.Member{Name: "content.xml", Big: emptySlides}), stands: emptySlides.Len(), limits: []string{decoded, text}},
		{name: "empty sheets", data: pack(sheetMIME, "", limittest.Member{Name: "content.xml", Big: emptySheets}), stands: emptySheets.Len(), limits: []string{decoded, text}},
		{name: "empty paragraphs", data: textPack(emptyParas), stands: emptyParas.Len(), limits: []string{decoded}},
		{name: "counted spaces", data: textPackOf(spacesData), stands: spaced * 16 << 16, limits: []string{text}},
		{name: "list labels", data: textPack(listBomb), stands: listStands, limits: []string{text}},
		{name: "picture member", data: picture, stands: zeros.Len(), limits: []string{decoded}, opts: gofastcore.Options{Images: gofastcore.ImagesData}},
		{name: "OLE object member", data: ole, stands: zeros.Len(), limits: []string{decoded}, opts: gofastcore.Options{Child: child}},
		{name: "base64 picture", data: textPack(inline), stands: inline.Len(), limits: []string{decoded}, opts: gofastcore.Options{Images: gofastcore.ImagesData}},
		{name: "nested documents", data: nested, stands: stands / levels * (levels + 1), limits: []string{decoded, text}, opts: gofastcore.Options{Child: child}, depth: true},
		{name: "nested sub-documents", data: dirNested, stands: stands / levels * (levels + 1), limits: []string{decoded, text}, opts: gofastcore.Options{Child: child}},
		{name: "encrypted content.xml", data: encrypted, stands: textBomb.Len(), limits: []string{decoded, text}, opts: gofastcore.Options{Password: password}},
		{name: "encrypted package", data: whole, stands: inner.Len(), limits: []string{decoded, text}, opts: gofastcore.Options{Password: password}, err: gofastcore.ErrLimitExceeded},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Logf("input %d bytes, stands for %d MiB", len(c.data), c.stands>>20)
			for _, which := range c.limits {
				limittest.Check(t, limittest.Case{Name: c.name + ", limit on " + which, Stands: c.stands, Run: func(limit int64) error {
					o := c.opts
					// A case about the text limit sets the decompression
					// limit to the same: that is the documented bound on
					// the decompressed bytes held (a child document, an
					// encrypted package held whole), which the text limit
					// alone does not lower.
					o.Limits.MaxDecodedBytes = limit
					if which == text {
						o.Limits.MaxTextBytes = limit
					}
					doc, err := Extract(context.Background(), bytes.NewReader(c.data), int64(len(c.data)), &o)
					if c.err != nil {
						if !errors.Is(err, c.err) {
							return errors.New("not the error expected: " + errString(err))
						}
						return nil
					}
					if err != nil {
						return err
					}
					if codes := limitInTree(doc); codes != "" {
						return errors.New("no limit warning; the warnings are " + codes)
					}
					if c.depth {
						read, past := depthOf(doc)
						t.Logf("%s, limit on %s, limit %d MiB: documents read %d deep", c.name, which, limit>>20, read)
						if which == text && !past {
							return errors.New("no document past the deepest read (" + strconv.Itoa(read) + ") is listed with the limit's warning")
						}
						if which == text && limit == limittest.High && read != gofastcore.DefaultMaxDepth {
							return errors.New("the depth limit was not reached: documents read " + strconv.Itoa(read) + " deep")
						}
					}
					return doc.Validate()
				}})
			}
		})
	}
}

// depthOf returns how deep the documents embedded in doc were read (0
// for none), and whether one past the deepest read was listed, unread,
// with the limit's warning.
func depthOf(doc *gofastcore.Document) (read int, past bool) {
	limited := map[int]bool{}
	doc.Walk(func(d *gofastcore.Document, depth int) bool {
		switch {
		case len(d.Parts) > 0:
			read = max(read, depth)
		case hasWarning(d, gofastcore.WarnLimitExceeded):
			limited[depth] = true
		}
		return true
	})
	return read, limited[read+1]
}

func errString(err error) string {
	if err == nil {
		return "none"
	}
	return err.Error()
}

// limitInTree returns "" if the document, or one embedded in it, says a
// limit was reached, and otherwise the warnings they have.
func limitInTree(doc *gofastcore.Document) string {
	var all []string
	found := false
	doc.Walk(func(d *gofastcore.Document, _ int) bool {
		for _, w := range d.AllWarnings() {
			found = found || w.Code == gofastcore.WarnLimitExceeded
			all = append(all, w.Code+" ("+w.Message+")")
		}
		return !found
	})
	if found {
		return ""
	}
	return strings.Join(all, "; ")
}

// bomb stands for head, then body as many times as it takes to stand for
// n bytes, then tail; doc is head and tail with a NUL between them.
func bomb(doc, body string, n int64) *limittest.Repeat {
	head, tail, _ := strings.Cut(doc, "\x00")
	return &limittest.Repeat{Head: []byte(head), Body: []byte(body), Tail: []byte(tail), Count: n/int64(len(body)) + 1}
}

// bodyContent returns a content.xml whose office:body holds body.
func bodyContent(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><office:document-content` + namespaces + ` office:version="1.3">` +
		`<office:body>` + body + `</office:body></office:document-content>`
}

// pack builds a package of the media type: mimetype first and stored, a
// manifest with the entries given and one for every other member, then
// the members, those with Big deflated without holding what they stand
// for.
func pack(mime, entries string, members ...limittest.Member) []byte {
	var man strings.Builder
	man.WriteString(`<?xml version="1.0" encoding="UTF-8"?><manifest:manifest` + namespaces + ` manifest:version="1.3">`)
	man.WriteString(`<manifest:file-entry manifest:full-path="/" manifest:media-type="` + mime + `"/>`)
	man.WriteString(entries)
	for _, m := range members {
		if strings.Contains(entries, `manifest:full-path="`+m.Name+`"`) {
			continue
		}
		mt := ""
		if strings.HasSuffix(m.Name, ".xml") {
			mt = "text/xml"
		}
		man.WriteString(`<manifest:file-entry manifest:full-path="` + m.Name + `" manifest:media-type="` + mt + `"/>`)
	}
	man.WriteString(`</manifest:manifest>`)
	all := append([]limittest.Member{{Name: "mimetype", Data: []byte(mime)}, {Name: "META-INF/manifest.xml", Data: []byte(man.String())}}, members...)
	return limittest.Zip(all...)
}

// textPack is a text document whose content.xml is c.
func textPack(c *limittest.Repeat) []byte {
	return pack(textMIME, "", limittest.Member{Name: "content.xml", Big: c})
}

func textPackOf(c []byte) []byte {
	return pack(textMIME, "", limittest.Member{Name: "content.xml", Data: c})
}

func textDocOf(body string) []byte { return textPackOf([]byte(content("", body))) }

func sheetDocOf(body string) []byte {
	return pack(sheetMIME, "", limittest.Member{Name: "content.xml", Data: []byte(bodyContent(body))})
}

// password opens the encrypted cases.
const password = "amplify"

// encryptedPack builds a package of the media type with one member,
// encrypted as LibreOffice encrypted before ODF 1.4 (AES-256-CBC, its key
// by PBKDF2 from the SHA-256 of the password, a SHA-1 checksum of the
// first kilobyte): deflated is the member's content, deflated; n what it
// stands for, given as its size.
func encryptedPack(mime, name string, deflated []byte, n int64) []byte {
	salt, iv := bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{2}, 16)
	start := sha256.Sum256([]byte(password))
	key, err := pbkdf2.Key(sha1.New, string(start[:]), salt, 1, 32)
	if err != nil {
		panic(err)
	}
	sum := sha1.Sum(deflated[:min(len(deflated), 1024)])
	pad := aes.BlockSize - len(deflated)%aes.BlockSize
	ct := append(bytes.Clone(deflated), bytes.Repeat([]byte{byte(pad)}, pad)...)
	block, _ := aes.NewCipher(key)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, ct)
	b64 := base64.StdEncoding.EncodeToString
	entry := `<manifest:file-entry manifest:full-path="` + name + `" manifest:media-type="" manifest:size="` + strconv.FormatInt(n, 10) + `">` +
		`<manifest:encryption-data manifest:checksum-type="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0#sha1-1k" manifest:checksum="` + b64(sum[:]) + `">` +
		`<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2001/04/xmlenc#aes256-cbc" manifest:initialisation-vector="` + b64(iv) + `"/>` +
		`<manifest:start-key-generation manifest:start-key-generation-name="http://www.w3.org/2000/09/xmldsig#sha256" manifest:key-size="32"/>` +
		`<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:key-size="32" manifest:iteration-count="1" manifest:salt="` + b64(salt) + `"/>` +
		`</manifest:encryption-data></manifest:file-entry>`
	return pack(mime, entry, limittest.Member{Name: name, Data: ct})
}

// storedPackage stands for a package of the media type whose content.xml
// is c, stored: the package inflated from an encrypted-package member.
// It is written with the content's head and tail only, content.xml last,
// its sizes and checksum those of the whole content; the offset of the
// central directory is then moved past the copies of the body.
func storedPackage(mime string, c *limittest.Repeat) *limittest.Repeat {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	raw := func(name string, data []byte, n int64, crc uint32) {
		w, err := zw.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Store, CRC32: crc, CompressedSize64: uint64(n), UncompressedSize64: uint64(n)})
		if err != nil {
			panic(err)
		}
		w.Write(data)
	}
	man := `<?xml version="1.0" encoding="UTF-8"?><manifest:manifest` + namespaces + ` manifest:version="1.3">` +
		`<manifest:file-entry manifest:full-path="/" manifest:media-type="` + mime + `"/>` +
		`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/></manifest:manifest>`
	raw("mimetype", []byte(mime), int64(len(mime)), crc32.ChecksumIEEE([]byte(mime)))
	raw("META-INF/manifest.xml", []byte(man), int64(len(man)), crc32.ChecksumIEEE([]byte(man)))
	zw.Flush()
	split := buf.Len() + 30 + len("content.xml") + len(c.Head)
	raw("content.xml", append(bytes.Clone(c.Head), c.Tail...), c.Len(), c.CRC32())
	if err := zw.Close(); err != nil {
		panic(err)
	}
	data := buf.Bytes()
	end := bytes.LastIndex(data, []byte("PK\x05\x06"))
	off := binary.LittleEndian.Uint32(data[end+16:])
	binary.LittleEndian.PutUint32(data[end+16:], off+uint32(int64(len(c.Body))*c.Count))
	return &limittest.Repeat{Head: data[:split], Body: c.Body, Count: c.Count, Tail: data[split:]}
}
