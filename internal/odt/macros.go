package odt

import (
	"errors"
	"path"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/odpkg"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// macros reads the macros the document holds into the stored part, as
// go-fast-ooxml reads a VBA project's: the code of each module of a Basic
// library (Basic/<library>/<module>.xml; script-lc.xml and script-lb.xml
// only list them), and of each module a flat file's office:scripts
// holds, a code block, stored=macro, its name the module's, its language
// as script:language gives it, and Attrs["library"] its library. Each is
// counted as a macro module in input.active_content, read into the stored
// part. A module whose code cannot be read (its member encrypted with the
// password of its library, only its compiled code, <module>.bin, there,
// or no script:module in it) is counted as a macro module not read, and
// in input.unread_content. A file of scripts in another language
// (Scripts/...; parcel-descriptor.xml describes them) is counted as a
// script file, and in input.unread_content; a library linked from
// another file as a linked macro library, which is not in the file. None
// of it is run.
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
			switch {
			case base == "script-lc.xml" || base == "script-lb.xml" || strings.Count(name, "/") < 2:
			case strings.HasSuffix(name, ".bin") && r.pkg.Has(strings.TrimSuffix(name, ".bin")+".xml"):
				// The compiled code of a module of a library with a
				// password, beside its source (<module>.xml): one
				// module, counted with its source.
			case strings.HasSuffix(name, ".bin"):
				r.macroNotRead()
			default:
				r.basicModule(name)
			}
		case strings.HasPrefix(name, "Scripts/"):
			if base != "parcel-descriptor.xml" {
				r.act(ActScriptFile)
				r.addUnread(unreadScriptFile, unreadScriptFiles)
			}
		}
	}
}

// The kinds of content not read that input.unread_content names here.
const (
	unreadScriptFile   = "script file"
	unreadScriptFiles  = "script files"
	unreadMacroModule  = "macro module"
	unreadMacroModules = "macro modules"
)

// macroNotRead counts a module of macros whose code is not read.
func (r *reader) macroNotRead() {
	r.act(ActMacroNotRead)
	r.addUnread(unreadMacroModule, unreadMacroModules)
}

// basicModule reads a module of a Basic library: script:module, whose
// text is the code. A module the decompression limit cuts off or stops
// is counted in limit.exceeded; one that cannot be read otherwise
// (encrypted with its library's password, not XML, no script:module) in
// input.unread_content.
func (r *reader) basicModule(name string) {
	if r.stopped {
		r.act(ActMacro) // the text limit, said already, cut it off
		return
	}
	var s xmlscan.Scanner
	defer s.Release()
	c, err := r.pkg.ScanSpans(name, &s) // the module's element is the root, after a declaration and a document type
	if err != nil {
		r.moduleFailed(err)
		return
	}
	defer c.Close()
	defer r.pkg.NoteCuts(name, &s.Stats)
	library := path.Base(path.Dir(name))
	for {
		k := s.Next()
		if k == xmlscan.EOF {
			r.moduleFailed(s.Err())
			return
		}
		if k != xmlscan.Start || string(s.Local()) != "module" {
			continue
		}
		at, _ := s.Span()
		m := style.Module{Library: library, Name: attrAny(&s, "name"), Language: attrAny(&s, "language"), Member: name, Offset: at}
		code := s.AppendText(nil)
		m.Length = max(s.Offset()-at, 0)
		if len(code) > style.MaxCode {
			code, m.Cut = code[:style.MaxCode], true
			r.lost(capMacro, 1)
		}
		if errors.Is(s.Err(), odpkg.ErrBudget) {
			// The code read before the limit is kept.
			r.lost(capMacroBudget, 1)
		}
		m.Code = string(code)
		r.act(ActMacro)
		r.storeModule(m)
		return
	}
}

// moduleFailed counts a module of a Basic library whose code was not
// read, as err says why.
func (r *reader) moduleFailed(err error) {
	if errors.Is(err, odpkg.ErrBudget) {
		r.act(ActMacroNotRead)
		r.lost(capMacroBudget, 1)
		return
	}
	r.macroNotRead()
}

// storeModule gives a module's code as a code block of the stored part.
func (r *reader) storeModule(m style.Module) {
	code, removed := clean.String([]byte(m.Code), clean.Verbatim)
	r.removed += removed
	code = strings.Trim(code, "\r\n")
	if strings.TrimSpace(code) == "" {
		return
	}
	b := gofastcore.Block{Kind: gofastcore.KindCode, Text: code, Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMacro},
		Loc: r.memberLoc(m.Member, m.Offset, m.Offset+m.Length)}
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
