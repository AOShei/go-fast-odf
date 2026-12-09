package odt

import (
	"errors"
	"path"
	"strings"
	"unicode/utf8"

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
// (Scripts/<language>/...; parcel-descriptor.xml describes them) is read
// the same way (scriptFile), unless a text:script has read it. A library
// linked from another file is counted as a linked macro library and, its
// address given, as an outside reference. None of it is run.
func (r *reader) macros(flat []style.Module) {
	for _, m := range flat {
		if m.Linked {
			r.act(ActLinkedLibrary)
			if m.Href != "" {
				r.external[RefLibrary]++
			}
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
			if base != "parcel-descriptor.xml" && !r.scriptsRead[odpkg.Canonical(name)] {
				lang := strings.TrimPrefix(name, "Scripts/")
				if i := strings.IndexByte(lang, '/'); i >= 0 {
					lang = lang[:i]
				} else {
					lang = ""
				}
				r.scriptFile(name, lang, ActScriptFile)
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

// scriptFile reads a member of the package that holds a script's code
// into the stored part, counted as read: a code block, stored=macro, its
// name the member's base name, its language lang, its place the whole
// member. Code that is not text (UTF-8), or that the decompression limit
// stops, is not given: the first counted in input.unread_content, the
// second in limit.exceeded; both as a script file not read.
func (r *reader) scriptFile(name, lang string, read Act) {
	if r.stopped {
		r.act(read) // the text limit, said already, cut it off
		return
	}
	data, err := r.readMember(name)
	switch {
	case errors.Is(err, odpkg.ErrBudget):
		r.act(ActScriptFileNotRead)
		r.lost(capScriptBudget, 1)
		return
	case err != nil || !utf8.Valid(data):
		r.act(ActScriptFileNotRead)
		r.addUnread(unreadScriptFile, unreadScriptFiles)
		return
	}
	r.act(read)
	size := int64(len(data))
	if len(data) > style.MaxCode {
		n := style.MaxCode
		for n > 0 && !utf8.RuneStart(data[n]) {
			n--
		}
		data = data[:n]
		r.lost(capScriptCode, 1)
	}
	code, removed := clean.String(data, clean.Verbatim)
	r.removed += removed
	code = strings.Trim(code, "\r\n")
	if strings.TrimSpace(code) == "" {
		return
	}
	b := gofastcore.Block{Kind: gofastcore.KindCode, Text: code, Attrs: map[string]string{gofastcore.AttrStored: gofastcore.StoredMacro},
		Loc: r.memberLoc(name, 0, size)}
	if v := r.label(path.Base(name)); v != "" {
		b.Attrs[gofastcore.AttrName] = v
	}
	b.Language = r.label(lang)
	r.emit(&r.userVars, b)
}

// applet counts draw:applet, whose Start is current, and reads past it:
// its code is compiled (a Java class, draw:code, at its code base), so it
// is counted in input.unread_content as well as input.active_content.
func (r *reader) applet() {
	r.act(ActApplet)
	r.addUnread("applet", "applets")
	r.s.Skip()
}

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
