package gofastodf

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-odf/internal/odpkg"
)

// pngOf is a PNG of w by h black pixels.
func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := imageRGBA(w, h)
	if err := pngEncode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const picturesBody = `<text:p>good<draw:frame><draw:image xlink:href="Pictures/good.png"/></draw:frame></text:p>` +
	`<text:p>missing<draw:frame><draw:image xlink:href="Pictures/missing.png"/></draw:frame></text:p>` +
	`<text:p>corrupt<draw:frame><draw:image xlink:href="Pictures/corrupt.png"/></draw:frame></text:p>` +
	`<text:p>again<draw:frame><draw:image xlink:href="Pictures/corrupt.png"/></draw:frame></text:p>`

// The bytes of a picture that cannot be read (a damaged member, one not
// in the package) are said in input.stream_damaged, each member once;
// they were left out with nothing said.
func TestUnreadPictureBytes(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, m := range []struct {
		name   string
		data   []byte
		method uint16
	}{
		{"mimetype", []byte(textMIME), zip.Store},
		{"content.xml", []byte(content("", picturesBody)), zip.Deflate},
		{"Pictures/good.png", pngOf(t, 4, 4), zip.Store},
		{"Pictures/corrupt.png", bytes.Repeat([]byte("corrupt "), 400), zip.Deflate},
	} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: m.name, Method: m.method})
		if err != nil {
			t.Fatal(err)
		}
		w.Write(m.data)
	}
	zw.Close()
	data := buf.Bytes()
	// Flip a byte inside the deflated data of corrupt.png: its CRC no
	// longer matches.
	i := bytes.Index(data, []byte("Pictures/corrupt.png")) + len("Pictures/corrupt.png") + 10
	data[i] ^= 0xff
	doc := extract(t, data, &gofastcore.Options{Images: gofastcore.ImagesData})
	w := warningOf(doc, gofastcore.WarnInputStreamDamaged)
	want := "the bytes of 2 pictures could not be read, and are not given: Pictures/missing.png (not in the package), Pictures/corrupt.png (damaged)"
	if w == nil || w.Message != want || w.Severity != gofastcore.SeverityWarning {
		t.Errorf("input.stream_damaged %+v, want %q", w, want)
	}
	images := 0
	for _, b := range body(t, doc) {
		if b.Image != nil {
			images++
			if (len(b.Image.Data) > 0) != (b.Image.ID == "Pictures/good.png") {
				t.Errorf("%s: %d bytes", b.Image.ID, len(b.Image.Data))
			}
		}
	}
	if images != 4 {
		t.Errorf("%d pictures, want 4", images)
	}
	// Without the bytes asked for, nothing is said.
	if doc := extract(t, data, nil); warningOf(doc, gofastcore.WarnInputStreamDamaged) != nil {
		t.Errorf("meta: %+v", doc.Warnings)
	}
}

// sealed encrypts data, raw-deflated, as LibreOffice does: AES-256-CBC,
// a PBKDF2 key from the SHA-256 of pw, a checksum of the first 1K; badSum
// gives a checksum that does not match.
func sealed(t *testing.T, pw string, data []byte, iter int, badSum bool) (ct []byte, enc string) {
	t.Helper()
	var comp bytes.Buffer
	fw, _ := flate.NewWriter(&comp, flate.BestCompression)
	fw.Write(data)
	fw.Close()
	pt := comp.Bytes()
	sum := sha256.Sum256(pt[:min(len(pt), 1024)])
	if badSum {
		sum[0] ^= 0xff
	}
	salt, iv := []byte("0123456789abcdef"), make([]byte, aes.BlockSize)
	start := sha256.Sum256([]byte(pw))
	key, err := pbkdf2.Key(sha1.New, string(start[:]), salt, iter, 32)
	if err != nil {
		t.Fatal(err)
	}
	pad := aes.BlockSize - len(pt)%aes.BlockSize
	pt = append(pt, bytes.Repeat([]byte{byte(pad)}, pad)...)
	block, _ := aes.NewCipher(key)
	ct = make([]byte, len(pt))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, pt)
	b := base64.StdEncoding.EncodeToString
	enc = fmt.Sprintf(`<manifest:encryption-data manifest:checksum-type="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0#sha256-1k" manifest:checksum="%s">`+
		`<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2001/04/xmlenc#aes256-cbc" manifest:initialisation-vector="%s"/>`+
		`<manifest:start-key-generation manifest:start-key-generation-name="http://www.w3.org/2000/09/xmldsig#sha256" manifest:key-size="32"/>`+
		`<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:key-size="32" manifest:iteration-count="%d" manifest:salt="%s"/></manifest:encryption-data>`,
		b(sum[:]), b(iv), iter, b(salt))
	return ct, enc
}

// An encrypted picture past the caps on key derivation is limit.exceeded,
// with the number of pictures; one whose checksum the password does not
// match is input.stream_damaged. Both were left out with nothing said.
func TestEncryptedPictureBytes(t *testing.T) {
	defer odpkg.SetPackageIterationsForTest(35)()
	const pw = "go-fast"
	body := `<text:p>a<draw:frame><draw:image xlink:href="Pictures/a.png"/></draw:frame></text:p>` +
		`<text:p>b<draw:frame><draw:image xlink:href="Pictures/b.png"/></draw:frame></text:p>` +
		`<text:p>c<draw:frame><draw:image xlink:href="Pictures/c.png"/></draw:frame></text:p>`
	members := []struct {
		name string
		data []byte
		bad  bool
	}{
		{"content.xml", []byte(content("", body)), false},
		{"Pictures/a.png", pngOf(t, 2, 2), true},
		{"Pictures/b.png", pngOf(t, 3, 3), false},
		{"Pictures/c.png", pngOf(t, 4, 4), false},
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	w.Write([]byte(textMIME))
	manifest := `<?xml version="1.0" encoding="UTF-8"?><manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0">` +
		`<manifest:file-entry manifest:full-path="/" manifest:media-type="` + textMIME + `"/>`
	for _, m := range members {
		ct, enc := sealed(t, pw, m.data, 10, m.bad)
		manifest += `<manifest:file-entry manifest:full-path="` + m.name + `" manifest:media-type="image/png" manifest:size="100">` + enc + `</manifest:file-entry>`
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: m.name, Method: zip.Store})
		w.Write(ct)
	}
	w, _ = zw.CreateHeader(&zip.FileHeader{Name: "META-INF/manifest.xml", Method: zip.Store})
	w.Write([]byte(manifest + `</manifest:manifest>`))
	zw.Close()
	// content.xml takes 10 iterations of the 35, and a.png, whose checksum
	// does not match, 20: 10 as its manifest says and 10 with a SHA-256
	// start key, as LibreOffice tries such a member (the other ways give
	// the same key for this password). b.png and c.png pass the cap.
	doc := extract(t, buf.Bytes(), &gofastcore.Options{Password: pw, Images: gofastcore.ImagesData})
	if w := warningOf(doc, gofastcore.WarnInputStreamDamaged); w == nil || w.Message != "the bytes of 1 picture could not be read, and are not given: Pictures/a.png (the password given does not match its checksum)" {
		t.Errorf("input.stream_damaged %+v", w)
	}
	var cut *gofastcore.Warning
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, "key-derivation") {
			cut = &w
		}
	}
	if cut == nil || !strings.HasSuffix(cut.Message, "(2 pictures)") {
		t.Errorf("limit.exceeded %+v; warnings %+v", cut, doc.AllWarnings())
	}
}

// A date of the metadata that is not a date that can be read is kept as
// written in Metadata.Extra, under the element's name, and said in
// input.repaired (info); a user-defined property with no value or no
// name is kept. Each was dropped.
func TestMetaKeptAsWritten(t *testing.T) {
	m := `<?xml version="1.0" encoding="UTF-8"?><office:document-meta` + namespaces + ` office:version="1.3"><office:meta>` +
		`<meta:creation-date>01/12/2026</meta:creation-date><dc:date>2026-12-01T10:20:30</dc:date>` +
		`<meta:user-defined meta:name="Empty"></meta:user-defined><meta:user-defined meta:name="">no name</meta:user-defined>` +
		`<meta:user-defined meta:name="Client" meta:value-type="string">ACME</meta:user-defined>` +
		`</office:meta></office:document-meta>`
	doc := extract(t, textDoc(t, "", `<text:p>x</text:p>`, member{name: "meta.xml", data: m}), nil)
	if doc.Metadata.Extra["creation-date"] != "01/12/2026" || !doc.Metadata.Created.IsZero() || doc.Metadata.Modified.IsZero() {
		t.Errorf("metadata %+v", doc.Metadata)
	}
	w := warningOf(doc, gofastcore.WarnInputRepaired)
	if w == nil || w.Severity != gofastcore.SeverityInfo ||
		w.Message != `the meta:creation-date of the metadata is not a date that can be read; it is kept as written in Metadata.Extra["creation-date"]` {
		t.Errorf("input.repaired %+v", w)
	}
	var props []string
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Attrs[gofastcore.AttrStored] == gofastcore.StoredCustomProperty {
				props = append(props, b.Attrs[gofastcore.AttrName]+"="+b.Text)
			}
		}
	}
	if got := strings.Join(props, ";"); got != "Empty=Empty;=no name;Client=ACME" {
		t.Errorf("properties %q", got)
	}
}

// A styles.xml read twice, its styles with FlattenDeep and its master
// pages with DeepNames, counts its elements nested too deep once; they
// were counted by each reading.
func TestDeepStylesCountedOnce(t *testing.T) {
	n := 700
	master := `<style:master-page style:name="Standard"><style:header>` + strings.Repeat(`<text:section text:name="s">`, n) +
		`<text:p>Deep header</text:p>` + strings.Repeat(`</text:section>`, n) + `</style:header></style:master-page>`
	doc := extract(t, textDoc(t, "", `<text:p>Body</text:p>`, member{name: "styles.xml", data: stylesXML("", "", master)}), &gofastcore.Options{})
	var scanner *gofastcore.Warning
	for i := range doc.Warnings {
		if w := &doc.Warnings[i]; w.Code == gofastcore.WarnLimitExceeded && strings.HasPrefix(w.Message, "bounds of the XML scanner") {
			scanner = w
		}
	}
	if scanner == nil || strings.Contains(scanner.Message, "read as part of their ancestor") || !strings.Contains(scanner.Message, "elements nested too deep read without their end tags matched") {
		t.Errorf("scanner's cut %+v", scanner)
	}
}

// A slide is named by the whole text of its title, its paragraphs
// joined with a space; it was named by the first.
func TestSlideNameWholeTitle(t *testing.T) {
	body := `<office:presentation><draw:page draw:name="page1">` +
		`<draw:frame presentation:class="title"><draw:text-box><text:p>Bilan</text:p><text:p>de   l'année</text:p></draw:text-box></draw:frame>` +
		`<draw:frame><draw:text-box><text:p>Body</text:p></draw:text-box></draw:frame></draw:page></office:presentation>`
	doc := extract(t, bodyDoc(t, slideMIME, "", body), nil)
	if got := doc.Parts[0].Name; got != "Bilan de l'année" {
		t.Errorf("slide name %q", got)
	}
}

func imageRGBA(w, h int) *image.RGBA { return image.NewRGBA(image.Rect(0, 0, w, h)) }

func pngEncode(buf *bytes.Buffer, img image.Image) error { return png.Encode(buf, img) }
