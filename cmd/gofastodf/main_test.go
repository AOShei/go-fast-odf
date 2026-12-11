package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

const content = `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"` +
	` xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:xlink="http://www.w3.org/1999/xlink">`

// writeODT writes a text document with body, and extra members given as
// name and content pairs.
func writeODT(t *testing.T, path, body string, extra ...string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	w.Write([]byte("application/vnd.oasis.opendocument.text"))
	w, _ = zw.Create("content.xml")
	w.Write([]byte(content + `<office:body><office:text>` + body + `</office:text></office:body></office:document-content>`))
	for i := 0; i+1 < len(extra); i += 2 {
		w, _ = zw.Create(extra[i])
		w.Write([]byte(extra[i+1]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCommand(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.odt")
	writeODT(t, a, `<text:h text:outline-level="1">Title</text:h><text:p>Body text.</text:p>`)
	writeODT(t, filepath.Join(dir, "b.odt"), `<text:p>Second.</text:p>`)
	os.WriteFile(filepath.Join(dir, "bad.odt"), []byte("not a document"), 0o644)
	os.WriteFile(filepath.Join(dir, "skip.txt"), []byte("ignored"), 0o644)

	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{a}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	var doc gofastcore.Document
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil || doc.Source.Name != "a.odt" || doc.Parts[0].Blocks[0].Text != "Title" {
		t.Errorf("doc %+v %v", doc.Source, err)
	}

	out.Reset()
	errs.Reset()
	code := run(context.Background(), []string{"-format", "markdown", dir}, &out, &errs)
	if code != 1 || !strings.Contains(errs.String(), "bad.odt") {
		t.Errorf("exit %d, stderr %q", code, errs.String())
	}
	if md := out.String(); !strings.Contains(md, "# Title") || !strings.Contains(md, "Second.") || strings.Contains(md, "ignored") {
		t.Errorf("markdown %q", md)
	}

	for _, bad := range [][]string{{}, {"-format", "pdf", a}, {"-images", "all", a}, {"-parts", "3-1", a}, {"-exclude-display=nonsense", a}, {"-exclude-display=unknown", a}} {
		if code := run(context.Background(), bad, &out, &errs); code != 2 {
			t.Errorf("%v: exit %d", bad, code)
		}
	}
}

// The shared render flags: -exclude-display alone, with
// =hidden and =all, and =unknown an error; -stored adds the stored part.
func TestRenderFlags(t *testing.T) {
	exclude := func(v string) (gofastcore.Display, error) {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		rf := gofastcore.AddRenderFlags(fs)
		err := fs.Parse([]string{"-exclude-display=" + v})
		var ro gofastcore.RenderOptions
		rf.Apply(&ro)
		return ro.ExcludeDisplay, err
	}
	for v, want := range map[string]gofastcore.Display{
		"true": gofastcore.DisplayAny, "all": gofastcore.DisplayAny, "": 0, "false": 0,
		"hidden": gofastcore.DisplayHidden, "hidden,no_ink": gofastcore.DisplayHidden | gofastcore.DisplayNoInk,
		"no_ink+hidden": gofastcore.DisplayHidden | gofastcore.DisplayNoInk,
	} {
		if got, err := exclude(v); err != nil || got != want {
			t.Errorf("%q: %v %v", v, got, err)
		}
	}
	for _, v := range []string{"unknown", "hidden,unknown", "nonsense"} {
		if _, err := exclude(v); err == nil || !strings.Contains(err.Error(), "hidden") {
			t.Errorf("%q: %v", v, err)
		}
	}

	dir := t.TempDir()
	a := filepath.Join(dir, "a.odt")
	writeODT(t, a, `<text:user-field-decls><text:user-field-decl office:value-type="string" office:string-value="Kept value" text:name="Client"/></text:user-field-decls>`+
		`<text:p>Shown.</text:p>`+
		`<text:p><text:conditional-text text:condition="ooow:x==1" text:string-value-if-true="yes" text:string-value-if-false="nope" text:current-value="false">nope</text:conditional-text></text:p>`+
		`<text:section text:name="S" text:display="none"><text:p>Secret.</text:p></text:section>`)
	render := func(args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if code := run(context.Background(), append(append([]string{"-format", "text"}, args...), a), &out, &errs); code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errs.String())
		}
		return out.String()
	}
	const cond = "ooow:x==1"
	if got := render(); !strings.Contains(got, "Shown.") || !strings.Contains(got, "Secret.") || strings.Contains(got, "Kept value") ||
		!strings.Contains(got, "nope") || strings.Contains(got, cond) {
		t.Errorf("no flags: %q", got)
	}
	// Every row of the -stored table: alone, =true, =all for every kind;
	// =false and = for none; =kinds (comma or +) for those kinds only.
	for _, c := range []struct {
		args       []string
		vars, code bool
	}{
		{[]string{"-stored"}, true, true},
		{[]string{"-stored=true"}, true, true},
		{[]string{"-stored=all"}, true, true},
		{[]string{"-stored=false"}, false, false},
		{[]string{"-stored="}, false, false},
		{[]string{"-stored=field_code"}, false, true},
		{[]string{"-stored=document_variable"}, true, false},
		{[]string{"-stored=field_code,document_variable"}, true, true},
		{[]string{"-stored=field_code+document_variable"}, true, true},
	} {
		got := render(c.args...)
		if strings.Contains(got, "Kept value") != c.vars || strings.Contains(got, cond) != c.code || !strings.Contains(got, "nope") {
			t.Errorf("%v: %q", c.args, got)
		}
	}
	for _, v := range []string{"nonsense", "field_code,nonsense", ","} {
		var out, errs bytes.Buffer
		if code := run(context.Background(), []string{"-stored=" + v, a}, &out, &errs); code != 2 || !strings.Contains(errs.String(), "the kinds are "+strings.Join(gofastcore.StoredKindNames(), ", ")) {
			t.Errorf("-stored=%s: exit %d, %q", v, code, errs.String())
		}
	}
	for _, args := range [][]string{{"-exclude-display"}, {"-exclude-display=hidden"}, {"-exclude-display=all"}} {
		if got := render(args...); !strings.Contains(got, "Shown.") || strings.Contains(got, "Secret.") {
			t.Errorf("%v: %q", args, got)
		}
	}
	if got := render("-exclude-display=no_ink"); !strings.Contains(got, "Secret.") {
		t.Errorf("no_ink: %q", got)
	}
	if got := render("-stored"); !strings.Contains(got, "Kept value") {
		t.Errorf("-stored: %q", got)
	}
	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{"-exclude-display=unknown", a}, &out, &errs); code != 2 || !strings.Contains(errs.String(), "the reasons are hidden, no_ink\n") {
		t.Errorf("unknown: exit %d, %q", code, errs.String())
	}
}

// nested writes a text document that embeds a text document as Object 1,
// which embeds another, levels deep, and an OLE object beside the first.
func nested(t *testing.T, path string, levels int) {
	t.Helper()
	object := `<text:p><draw:frame><draw:object xlink:href="./Object 1"/></draw:frame></text:p>`
	var extra []string
	prefix := ""
	for level := 1; level <= levels; level++ {
		prefix += "Object 1/"
		extra = append(extra, prefix+"content.xml", content+`<office:body><office:text><text:p>Level `+strconv.Itoa(level)+`.</text:p>`+object+`</office:text></office:body></office:document-content>`)
	}
	extra = append(extra, "Object 2", "\xd0\xcf\x11\xe0 not really OLE")
	writeODT(t, path, `<text:p>Outer.</text:p>`+object+`<text:p><draw:frame><draw:object-ole xlink:href="./Object 2"/></draw:frame></text:p>`, extra...)
}

// The child dispatcher reads the OpenDocument objects a document embeds,
// as deep as core's depth limit, and lists anything else unread.
func TestChildren(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.odt")
	nested(t, a, gofastcore.DefaultMaxDepth+1)
	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{a}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	var doc gofastcore.Document
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(doc.Children) != 2 || doc.Children[0].Source.Format != "odt" || doc.Children[1].Warnings[0].Code != gofastcore.WarnChildUnsupported {
		t.Fatalf("children %+v", doc.Children)
	}
	depth := 0
	for d := doc.Children[0]; ; d = d.Children[0] {
		depth++
		if len(d.Parts) == 0 {
			if depth != gofastcore.DefaultMaxDepth+1 || d.Warnings[0].Code != gofastcore.WarnLimitExceeded {
				t.Errorf("depth %d: %+v", depth, d.Warnings)
			}
			break
		}
		if got := d.Parts[0].Blocks[0].Text; got != "Level "+strconv.Itoa(depth)+"." {
			t.Errorf("depth %d: %q", depth, got)
		}
		if len(d.Children) == 0 {
			t.Fatalf("depth %d: no children", depth)
		}
	}
}

// -children: on by default, a child's text and the line naming it are in
// the text output; -children=false leaves both out.
func TestChildrenFlag(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.odt")
	nested(t, a, 1)
	render := func(args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if code := run(context.Background(), append(append([]string{"-format", "text"}, args...), a), &out, &errs); code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errs.String())
		}
		return out.String()
	}
	if got := render(); !strings.Contains(got, "Outer.") || !strings.Contains(got, "Level 1.") || !strings.Contains(got, "[child 1: Object 1]") {
		t.Errorf("default: %q", got)
	}
	if got := render("-children=false"); !strings.Contains(got, "Outer.") || strings.Contains(got, "Level 1.") || strings.Contains(got, "[child") {
		t.Errorf("-children=false: %q", got)
	}
}

// -children=separate writes each embedded document, at any depth, as a
// document of its own after its parent, traced to its frame: its path
// among the children, its parent, its part and its place.
func TestChildrenSeparate(t *testing.T) {
	a := filepath.Join(t.TempDir(), "a.odt")
	nested(t, a, 2)
	var out, errs bytes.Buffer
	if code := run(context.Background(), []string{"-children=separate", a}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	var paths []string
	dec := json.NewDecoder(&out)
	for dec.More() {
		var d gofastcore.Document
		if err := dec.Decode(&d); err != nil {
			t.Fatal(err)
		}
		if err := d.Validate(); err != nil {
			t.Errorf("%s: %v", d.Source.Name, err)
		}
		if o := d.Source.Origin; o != nil {
			if o.Part != 1 || o.Loc.Length == 0 || o.Parent == "" {
				t.Errorf("%s: origin %+v", d.Source.Name, o)
			}
			paths = append(paths, o.Path)
		}
	}
	// Object 1 and its Object 1, then Object 2 (OLE, listed).
	if strings.Join(paths, " ") != "1 1.1 2" {
		t.Errorf("paths %v", paths)
	}
	text := new(bytes.Buffer)
	run(context.Background(), []string{"-children=separate", "-format", "text", a}, text, &errs)
	if !strings.Contains(text.String(), "[child 1.1:") {
		t.Errorf("text %q", text.String())
	}
}

// -unused-masters reads the master pages no slide uses, into the stored
// part; without it they are not read.
func TestUnusedMastersFlag(t *testing.T) {
	const ns = ` xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"` +
		` xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"` +
		` xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"`
	frame := `<draw:frame svg:x="1cm" svg:y="0.5cm" svg:width="8cm" svg:height="1cm"><draw:text-box><text:p>%s</text:p></draw:text-box></draw:frame>`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	w.Write([]byte("application/vnd.oasis.opendocument.presentation"))
	w, _ = zw.Create("content.xml")
	w.Write([]byte(`<office:document-content` + ns + `><office:body><office:presentation><draw:page draw:master-page-name="M">` +
		strings.Replace(frame, "%s", "Slide text", 1) + `</draw:page></office:presentation></office:body></office:document-content>`))
	w, _ = zw.Create("styles.xml")
	w.Write([]byte(`<office:document-styles` + ns + `><office:master-styles>` +
		`<style:master-page style:name="M"/><style:master-page style:name="Spare">` + strings.Replace(frame, "%s", "Spare text", 1) + `</style:master-page>` +
		`</office:master-styles></office:document-styles>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "spare.odp")
	os.WriteFile(path, buf.Bytes(), 0o644)
	for _, on := range []bool{false, true} {
		args := []string{"-quiet", path}
		if on {
			args = append([]string{"-unused-masters"}, args...)
		}
		var out, errs bytes.Buffer
		if code := run(context.Background(), args, &out, &errs); code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errs.String())
		}
		var doc gofastcore.Document
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		got := len(doc.Parts) == 2 && len(doc.Parts[1].Blocks) == 1 && doc.Parts[1].Blocks[0].Text == "Spare text" &&
			doc.Parts[1].Blocks[0].Attrs[gofastcore.AttrStored] == gofastcore.StoredMaster && doc.Parts[1].Blocks[0].Attrs[gofastcore.AttrName] == "Spare"
		if got != on || !on && len(doc.Parts) != 1 {
			t.Errorf("-unused-masters %v: parts %+v", on, doc.Parts)
		}
	}
}
