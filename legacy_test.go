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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// LibreOffice's testSHA1Wrong (sw/qa/extras/odfexport, tdf#114939): a
// file whose keys were made with the SHA-1 of StarOffice from a password
// of 52 bytes, which LibreOffice opens. Its first paragraph is "012".
func TestLegacySHA1File(t *testing.T) {
	root := os.Getenv("GOFAST_CORPUS")
	if root == "" {
		root = filepath.Join("..", ".testdata", "corpus")
	}
	data, err := os.ReadFile(filepath.Join(root, "dev", "odt", "lo-sha1_wrong.odt"))
	if err != nil {
		t.Skip("no corpus file:", err)
	}
	doc, err := extractFile(data, "1012345678901234567890123456789012345678901234567890")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := doc.Parts[0].Blocks[0].Text; got != "012" {
		t.Errorf("first paragraph %q, want %q", got, "012")
	}
	w := warningOf(doc, gofastcore.WarnInputRepaired)
	if w == nil || w.Severity != gofastcore.SeverityWarning || !strings.Contains(w.Message, "3 with the start key and checksum taken with the SHA-1 of StarOffice") {
		t.Errorf("input.repaired: %+v", w)
	}
	if !doc.Metadata.Encrypted || hasWarning(doc, gofastcore.WarnInputStreamDamaged) {
		t.Errorf("Encrypted %v, warnings %+v", doc.Metadata.Encrypted, doc.Warnings)
	}
}

// encMember is a member's bytes and its manifest:encryption-data.
type encMember struct {
	name, data, enc string
}

// sealMember encrypts data, raw-deflated, as LibreOffice does: AES-256-CBC
// with a PBKDF2 key from the SHA-256 of pw, checked by the SHA-256 of the
// first 1K. With sum given, the manifest gives that checksum instead.
func sealMember(t *testing.T, name, pw string, data []byte, iter int, sum []byte) encMember {
	t.Helper()
	var comp bytes.Buffer
	fw, _ := flate.NewWriter(&comp, flate.BestCompression)
	fw.Write(data)
	fw.Close()
	pt := comp.Bytes()
	if sum == nil {
		s := sha256.Sum256(pt[:min(len(pt), 1024)])
		sum = s[:]
	}
	salt, iv := []byte("salt salt salt!!"), make([]byte, aes.BlockSize)
	start := sha256.Sum256([]byte(pw))
	// A member past the caps is never decrypted: its key is made with 10
	// iterations at most, to keep the test quick.
	key, err := pbkdf2.Key(sha1.New, string(start[:]), salt, min(iter, 10), 32)
	if err != nil {
		t.Fatal(err)
	}
	pad := aes.BlockSize - len(pt)%aes.BlockSize
	pt = append(pt, bytes.Repeat([]byte{byte(pad)}, pad)...)
	block, _ := aes.NewCipher(key)
	ct := make([]byte, len(pt))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, pt)
	b := base64.StdEncoding.EncodeToString
	enc := fmt.Sprintf(`<manifest:encryption-data manifest:checksum-type="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0#sha256-1k" manifest:checksum="%s">`+
		`<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2001/04/xmlenc#aes256-cbc" manifest:initialisation-vector="%s"/>`+
		`<manifest:start-key-generation manifest:start-key-generation-name="http://www.w3.org/2000/09/xmldsig#sha256" manifest:key-size="32"/>`+
		`<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:key-size="32" manifest:iteration-count="%d" manifest:salt="%s"/></manifest:encryption-data>`,
		b(sum), b(iv), iter, b(salt))
	return encMember{name, string(ct), enc}
}

// sealedODT builds a text package of the given encrypted members.
func sealedODT(t *testing.T, members ...encMember) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	manifest := `<?xml version="1.0" encoding="UTF-8"?><manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0">` +
		`<manifest:file-entry manifest:full-path="/" manifest:media-type="application/vnd.oasis.opendocument.text"/>`
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	w.Write([]byte("application/vnd.oasis.opendocument.text"))
	for _, m := range members {
		manifest += `<manifest:file-entry manifest:full-path="` + m.name + `" manifest:media-type="text/xml" manifest:size="100">` + m.enc + `</manifest:file-entry>`
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: m.name, Method: zip.Store})
		w.Write([]byte(m.data))
	}
	w, _ = zw.CreateHeader(&zip.FileHeader{Name: "META-INF/manifest.xml", Method: zip.Store})
	w.Write([]byte(manifest + `</manifest:manifest>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// An encrypted meta.xml or styles.xml that the password does not open is
// said to be one that could not be opened, with why; it was said to be a
// stream that could not be read to its end. One whose key derivation is
// past the caps is limit.exceeded.
func TestEncryptedStreamUnopened(t *testing.T) {
	const pw = "go-fast"
	content := sealMember(t, "content.xml", pw, []byte(`<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:text><text:p>Body</text:p></office:text></office:body></office:document-content>`), 10, nil)
	meta := []byte(`<office:document-meta xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><office:meta><dc:title>T</dc:title></office:meta></office:document-meta>`)
	styles := []byte(`<office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"/>`)

	data := sealedODT(t, content, sealMember(t, "meta.xml", pw, meta, 10, make([]byte, 32)))
	doc, err := extractFile(data, pw)
	if err != nil {
		t.Fatal(err)
	}
	w := warningOf(doc, gofastcore.WarnInputStreamDamaged)
	if want := "meta.xml (the password given does not match its checksum) could not be opened, and is not read"; w == nil || w.Message != want {
		t.Errorf("input.stream_damaged: %+v, want %q", w, want)
	}
	if doc.Metadata.Title != "" || strings.TrimSpace(doc.Text()) != "Body" {
		t.Errorf("title %q, text %q", doc.Metadata.Title, doc.Text())
	}

	over := sealMember(t, "styles.xml", pw, styles, 20_000_000, nil)
	data = sealedODT(t, content, over, sealMember(t, "meta.xml", pw, meta, 10, nil))
	doc, err = extractFile(data, pw)
	if err != nil {
		t.Fatal(err)
	}
	if hasWarning(doc, gofastcore.WarnInputStreamDamaged) || doc.Metadata.Title != "T" {
		t.Errorf("warnings %+v, title %q", doc.Warnings, doc.Metadata.Title)
	}
	var cut *gofastcore.Warning
	for i := range doc.Warnings {
		if w := &doc.Warnings[i]; w.Code == gofastcore.WarnLimitExceeded && strings.HasPrefix(w.Message, "styles.xml is not read") {
			cut = w
		}
	}
	if cut == nil || cut.Severity != gofastcore.SeverityError || !strings.Contains(cut.Message, "PBKDF2 iteration count 20000000, limit 10000000") {
		t.Errorf("limit.exceeded for styles.xml: %+v; warnings %+v", cut, doc.Warnings)
	}
}
