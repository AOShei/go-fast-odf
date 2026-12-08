package gofastodf

import (
	"bytes"
	"context"
	b64 "encoding/base64"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb/cfbtest"
)

// TestOwnedChildren: every embedded file is handed over as bytes the
// child may keep (go-fast-core's OwnedBytes): a sub-document packed as a
// package of its own, a member that is not a compound file, the file
// oleobject takes out of one (packaged, a stream, a storage written out),
// a compound file handed on whole, and in a flat file the base64 of
// office:binary-data decoded.
func TestOwnedChildren(t *testing.T) {
	objects := []string{
		string(cfbtest.Compound(map[string][]byte{"\x01Ole10Native": packagedFile("notes.txt", `C:\notes.txt`, []byte("the notes"))})),
		string(cfbtest.Compound(map[string][]byte{"Package": []byte("PK\x03\x04 a package")})),
		string(cfbtest.Compound(map[string][]byte{"WordDocument": []byte("a document"), "1Table": []byte("t")})),
		"not a compound file",
		string(cfbtest.Compound(map[string][]byte{"contents": {}, "CorelDRAW": []byte("a drawing")})),
	}
	sheet := `<office:document-content` + namespaces + `><office:body><office:spreadsheet><table:table table:name="Inner"><table:table-row>` + cell("inside") +
		`</table:table-row></table:table></office:spreadsheet></office:body></office:document-content>`
	body := `<text:p><draw:frame><draw:object xlink:href="./Sheet"/></draw:frame></text:p>`
	members := []member{{name: "Sheet/content.xml", data: sheet}}
	for i, o := range objects {
		name := "Object " + string(rune('1'+i))
		body += `<text:p><draw:frame><draw:object-ole xlink:href="./` + name + `"/></draw:frame></text:p>`
		members = append(members, member{name: name, data: o})
	}
	var got []string
	opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		b, ok := gofastcore.BytesOf(r, size)
		if ok {
			read := make([]byte, size)
			if n, _ := r.ReadAt(read, 0); int64(n) != size || !bytes.Equal(read, b) {
				t.Errorf("%s: the bytes handed over are not what is read", name)
			}
		}
		if !ok {
			name += " not owned"
		}
		got = append(got, name)
		return nil, gofastcore.ErrUnsupported
	}}
	extract(t, textDoc(t, "", body, members...), opts)
	want := []string{"Sheet", "notes.txt", "Object 2", "Object 3.doc", "Object 4", "Object 5"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("children\n%q\nwant\n%q", got, want)
	}

	flat := []byte(`<office:document` + namespaces + ` office:mimetype="application/vnd.oasis.opendocument.text"><office:body><office:text>` +
		`<text:p><draw:frame draw:name="Notes"><draw:object-ole><office:binary-data>` + b64.StdEncoding.EncodeToString([]byte(objects[3])) + `</office:binary-data></draw:object-ole></draw:frame></text:p>` +
		`<text:p><draw:frame draw:name="Packaged"><draw:object-ole><office:binary-data>` + b64.StdEncoding.EncodeToString([]byte(objects[0])) + `</office:binary-data></draw:object-ole></draw:frame></text:p>` +
		`</office:text></office:body></office:document>`)
	got = nil
	extract(t, flat, opts)
	if want := []string{"Notes", "notes.txt"}; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("flat file: %q, want %q", got, want)
	}
}
