package gofastodf

import (
	"context"
	b64 "encoding/base64"
	"encoding/binary"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
)

// packagedFile is what the object packager writes in an
// "\x01Ole10Native" stream: its length, then a label, the path the file
// came from, and the file.
func packagedFile(label, path string, data []byte) []byte {
	le := binary.LittleEndian
	b := []byte{2, 0}
	b = append(append(b, label...), 0)
	b = append(append(b, path...), 0)
	b = append(b, 0, 0, 3, 0)
	b = le.AppendUint32(b, uint32(len(path)+1))
	b = append(append(b, path...), 0)
	b = le.AppendUint32(b, uint32(len(data)))
	b = append(b, data...)
	return append(le.AppendUint32(nil, uint32(len(b))), b...)
}

// TestOLEObjects: an OLE object (an "Object N" member that is a compound
// file) is unwrapped by core's oleobject, as every go-fast library
// unwraps one: a packaged file is handed on with its own name, a Package
// stream as the OOXML file it is, a Word document with its extension and
// media type; an equation is counted in input.unread_content, a linked
// object in input.external_reference; a member that is not a compound
// file is handed on as it is; one whose only stream core takes is empty
// is another program's compound document, handed on whole. In a flat
// file, the compound file is in the object's office:binary-data.
func TestOLEObjects(t *testing.T) {
	link := make([]byte, 20)
	binary.LittleEndian.PutUint32(link, 0x02000001)
	binary.LittleEndian.PutUint32(link[4:], 1)
	objects := []string{
		string(cfbtest.Compound(map[string][]byte{"\x01Ole10Native": packagedFile("notes.txt", `C:\notes.txt`, []byte("the notes"))})),
		string(cfbtest.Compound(map[string][]byte{"Package": []byte("PK\x03\x04 a package")})),
		string(cfbtest.Compound(map[string][]byte{"WordDocument": []byte("a document"), "1Table": []byte("t")})),
		string(cfbtest.Compound(map[string][]byte{"Equation Native": []byte("mtef")})),
		string(cfbtest.Compound(map[string][]byte{"\x01Ole": link, "CONTENTS": []byte("x")})),
		"not a compound file",
		string(cfbtest.Compound(map[string][]byte{"contents": {}, "Workbook": []byte("a workbook")})),
		string(cfbtest.Compound(map[string][]byte{"contents": {}, "CorelDRAW": []byte("a drawing")})),
	}
	var body strings.Builder
	var members []member
	for i, o := range objects {
		name := "Object " + string(rune('1'+i))
		body.WriteString(`<text:p><draw:frame><draw:object-ole xlink:href="./` + name + `"/></draw:frame></text:p>`)
		members = append(members, member{name: name, data: o})
	}
	data := textDoc(t, "", `<text:p>Before</text:p>`+body.String(), members...)
	var got []string
	opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		b := make([]byte, size)
		r.ReadAt(b, 0)
		got = append(got, name+"|"+mime+"|"+string(b[:min(len(b), 10)]))
		return nil, gofastcore.ErrUnsupported
	}}
	doc := extract(t, data, opts)
	// An empty stream is no file: an Excel workbook's streams beside it
	// are the object (core v0.2.1); where nothing else is a file core
	// knows, the compound file is another program's, handed on whole
	// (core v0.2.2).
	want := []string{"notes.txt||the notes", "Object 2||PK\x03\x04 a pac", "Object 3.doc|application/msword|" + objects[2][:10], "Object 6||not a comp",
		"Object 7.xls|application/vnd.ms-excel|" + objects[6][:10], "Object 8|application/x-ole-storage|" + objects[7][:10]}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("children\n%q\nwant\n%q", got, want)
	}
	if w := warningOf(doc, gofastcore.WarnInputUnreadContent); w == nil || w.Message != "1 equation" {
		t.Errorf("unread %+v", w)
	}
	if w := warningOf(doc, gofastcore.WarnInputExternalReference); w == nil || !strings.HasPrefix(w.Message, "1 reference to a file or address outside the document (a linked object)") {
		t.Errorf("external %+v", w)
	}

	// The same packaged file in a flat file, named by its frame.
	flat := []byte(`<office:document` + namespaces + ` office:mimetype="application/vnd.oasis.opendocument.text"><office:body><office:text>` +
		`<text:p><draw:frame draw:name="Notes"><draw:object-ole><office:binary-data>` + b64.StdEncoding.EncodeToString([]byte(objects[0])) + `</office:binary-data></draw:object-ole></draw:frame></text:p>` +
		`</office:text></office:body></office:document>`)
	got = nil
	extract(t, flat, opts)
	if len(got) != 1 || got[0] != "notes.txt||the notes" {
		t.Errorf("flat file: %q", got)
	}
}
