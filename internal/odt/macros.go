package odt

import (
	"path"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// macros reads the macros the document holds into the stored part, as
// go-fast-ooxml reads a VBA project's: the code of each module of a Basic
// library (Basic/<library>/<module>.xml; script-lc.xml and script-lb.xml
// only list them), and of each module a flat file's office:scripts
// holds, a code block, stored=macro, its name the module's, its language
// as script:language gives it, and Attrs["library"] its library. Each is
// counted as a macro module in input.active_content, read into the stored
// part. A file of scripts in another language (Scripts/...;
// parcel-descriptor.xml describes them) is counted as a script file, and
// a library linked from another file as a linked macro library: neither
// is read. None of it is run.
func (r *reader) macros(flat []style.Module) {
	for _, m := range flat {
		if m.Linked {
			r.act(ActLinkedLibrary)
			continue
		}
		r.act(ActMacro)
		if m.Cut {
			r.lost(capMacro, 1)
		}
		r.storeModule(m)
	}
	for _, name := range r.pkg.Names() {
		base := path.Base(name)
		switch {
		case strings.HasSuffix(name, "/"):
		case strings.HasPrefix(name, "Basic/"):
			if base != "script-lc.xml" && base != "script-lb.xml" && strings.Count(name, "/") >= 2 {
				r.act(ActMacro)
				r.basicModule(name)
			}
		case strings.HasPrefix(name, "Scripts/"):
			if base != "parcel-descriptor.xml" {
				r.act(ActScriptFile)
			}
		}
	}
}

// basicModule reads a module of a Basic library: script:module, whose
// text is the code.
func (r *reader) basicModule(name string) {
	if r.stopped {
		return
	}
	var s xmlscan.Scanner
	defer s.Release()
	c, err := r.pkg.Scan(name, &s)
	if err != nil {
		return
	}
	defer c.Close()
	defer r.pkg.NoteCuts(name, &s.Stats)
	library := path.Base(path.Dir(name))
	for {
		k := s.Next()
		if k == xmlscan.EOF {
			return
		}
		if k != xmlscan.Start || string(s.Local()) != "module" {
			continue
		}
		m := style.Module{Library: library, Name: attrAny(&s, "name"), Language: attrAny(&s, "language")}
		code := s.AppendText(nil)
		if len(code) > style.MaxCode {
			code, m.Cut = code[:style.MaxCode], true
			r.lost(capMacro, 1)
		}
		m.Code = string(code)
		r.storeModule(m)
		return
	}
}

// storeModule gives a module's code as a code block of the stored part.
func (r *reader) storeModule(m style.Module) {
	code, removed := clean.String([]byte(m.Code), clean.Verbatim)
	r.removed += removed
	code = strings.Trim(code, "\r\n")
	if strings.TrimSpace(code) == "" {
		return
	}
	b := gofastcore.Block{Kind: gofastcore.KindCode, Text: code, Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMacro}}
	for k, v := range map[string]string{gofastcore.AttrName: m.Name, "library": m.Library} {
		if v = r.label(v); v != "" {
			b.Attrs[k] = v
		}
	}
	b.Language = r.label(m.Language)
	r.emit(&r.userVars, b)
}

func attrAny(s *xmlscan.Scanner, local string) string {
	v, _ := s.AttrAny(local)
	return string(v)
}
