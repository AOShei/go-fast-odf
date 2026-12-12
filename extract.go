package gofastodf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/meta"
	"github.com/go-fast-docs/go-fast-odf/internal/odpkg"
	"github.com/go-fast-docs/go-fast-odf/internal/odt"
	"github.com/go-fast-docs/go-fast-odf/internal/style"
)

// Defaults for the limits of gofastcore.Options.Limits, used where a limit
// is zero. A negative limit means no limit.
const (
	// DefaultMaxInputBytes bounds the size of the file.
	DefaultMaxInputBytes = 1 << 30
	// DefaultMaxDecodedBytes bounds the decompressed bytes read from the
	// archive, over all its members. It is what stops a decompression
	// bomb.
	DefaultMaxDecodedBytes = 2 << 30
	// DefaultMaxArchiveMembers bounds the number of files in the archive.
	DefaultMaxArchiveMembers = 100_000
	// DefaultMaxCells bounds the table cells kept from a document. Each
	// cell kept costs memory whatever the size of the file; repetition
	// attributes let a few bytes ask for millions.
	DefaultMaxCells = 20_000_000
)

// Extractor extracts OpenDocument files. The zero value is ready to use
// and safe for concurrent use. Its fields are the settings only this
// library has; everything else is in gofastcore.Options.
type Extractor struct {
	// MaxArchiveMembers bounds the number of files in the zip archive.
	// Zero means DefaultMaxArchiveMembers; negative means no limit.
	MaxArchiveMembers int
	// MaxCells bounds the table cells kept from a document. A table that
	// reaches it is cut off there, with a limit.exceeded warning. Zero
	// means DefaultMaxCells; negative means no limit.
	MaxCells int64
}

var _ gofastcore.Extractor = (*Extractor)(nil)

// Formats lists the formats this library extracts, as they appear in
// gofastcore.Source.Format. Templates and master documents are reported
// as the format they are a variant of; flat XML files as fodt, fods,
// fodp and fodg.
func (e *Extractor) Formats() []string {
	return []string{"odt", "ods", "odp", "odg", "fodt", "fods", "fodp", "fodg"}
}

// Extract reads an OpenDocument file with default settings. It is
// (&Extractor{}).Extract.
func Extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return (&Extractor{}).Extract(ctx, r, size, opts)
}

// ExtractFile opens the named file and extracts it with default settings.
func ExtractFile(ctx context.Context, path string, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return (&Extractor{}).ExtractFile(ctx, path, opts)
}

// ExtractBytes extracts a file held in memory with default settings.
func ExtractBytes(ctx context.Context, data []byte, opts *gofastcore.Options) (*gofastcore.Document, error) {
	return (&Extractor{}).Extract(ctx, bytes.NewReader(data), int64(len(data)), opts)
}

// ExtractFile opens the named file and extracts it. The file name is
// recorded as the document's source name unless opts.Name is set.
func (e *Extractor) ExtractFile(ctx context.Context, path string, opts *gofastcore.Options) (*gofastcore.Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var o gofastcore.Options
	if opts != nil {
		o = *opts
	}
	if o.Name == "" {
		o.Name = path
	}
	return e.Extract(ctx, f, info.Size(), &o)
}

// kinds maps the media types of OpenDocument to formats.
var kinds = map[string]string{
	"application/vnd.oasis.opendocument.text":                  "odt",
	"application/vnd.oasis.opendocument.text-template":         "odt",
	"application/vnd.oasis.opendocument.text-master":           "odt",
	"application/vnd.oasis.opendocument.text-master-template":  "odt",
	"application/vnd.oasis.opendocument.text-web":              "odt",
	"application/vnd.oasis.opendocument.spreadsheet":           "ods",
	"application/vnd.oasis.opendocument.spreadsheet-template":  "ods",
	"application/vnd.oasis.opendocument.presentation":          "odp",
	"application/vnd.oasis.opendocument.presentation-template": "odp",
	"application/vnd.oasis.opendocument.graphics":              "odg",
	"application/vnd.oasis.opendocument.graphics-template":     "odg",
	"application/vnd.oasis.opendocument.chart":                 "odc",
	"application/vnd.oasis.opendocument.formula":               "odf",
	"application/vnd.oasis.opendocument.image":                 "odi",
	"application/vnd.oasis.opendocument.database":              "odb",
	"application/vnd.sun.xml.writer":                           "sxw",
	"application/vnd.sun.xml.writer.template":                  "stw",
	"application/vnd.sun.xml.writer.global":                    "sxg",
	"application/vnd.sun.xml.calc":                             "sxc",
	"application/vnd.sun.xml.calc.template":                    "stc",
	"application/vnd.sun.xml.impress":                          "sxi",
	"application/vnd.sun.xml.impress.template":                 "sti",
	"application/vnd.sun.xml.draw":                             "sxd",
	"application/vnd.sun.xml.draw.template":                    "std",
	"application/vnd.sun.xml.math":                             "sxm",
	"application/vnd.oasis.opendocument.spreadsheet-flat-xml":  "fods",
	"application/vnd.oasis.opendocument.text-flat-xml":         "fodt",
	"application/vnd.oasis.opendocument.presentation-flat-xml": "fodp",
	"application/vnd.oasis.opendocument.graphics-flat-xml":     "fodg",
}

// read are the formats this version reads.
var read = map[string]bool{"odt": true, "ods": true, "odp": true, "odg": true, "fodt": true, "fods": true, "fodp": true, "fodg": true}

// mimeOf gives the media type of a format, for a file that does not say.
var mimeOf = map[string]string{
	"odt":  "application/vnd.oasis.opendocument.text",
	"ods":  "application/vnd.oasis.opendocument.spreadsheet",
	"odp":  "application/vnd.oasis.opendocument.presentation",
	"odg":  "application/vnd.oasis.opendocument.graphics",
	"fodt": "application/vnd.oasis.opendocument.text-flat-xml",
	"fods": "application/vnd.oasis.opendocument.spreadsheet-flat-xml",
	"fodp": "application/vnd.oasis.opendocument.presentation-flat-xml",
	"fodg": "application/vnd.oasis.opendocument.graphics-flat-xml",
}

// Extract reads size bytes from r and returns the document.
//
// The input is a package (a zip archive) or a flat file (one XML
// document). The format is decided from the file itself (its mimetype
// member, its manifest, the office:mimetype of a flat file, or the body of
// its content), never from a file name. An error wraps one of the
// gofastcore errors:
//
//   - ErrMalformed: neither a zip archive nor XML, or a package too
//     damaged to read.
//   - ErrUnsupported: a zip archive or XML document that is not
//     OpenDocument; an OpenDocument file of a kind this version does not
//     read (charts, formulas, images, databases, the
//     OpenOffice.org 1 formats sxw, sxc, sxi, sxd, sxm, sxg and their
//     templates); a file whose media type is not OpenDocument's and whose
//     content.xml has no OpenDocument body; an encryption this version does not decrypt
//     (an algorithm, key derivation or checksum other than AES-CBC,
//     AES-GCM, Blowfish CFB, PBKDF2, Argon2id, SHA-1 and SHA-256).
//   - ErrPasswordRequired: the file is encrypted and Options.Password is
//     empty.
//   - ErrWrongPassword: the file is encrypted and its checksum or
//     authentication tag does not match Options.Password.
//   - ErrLimitExceeded: the input is larger than Limits.MaxInputBytes, or
//     a limit was reached before anything could be read.
//   - ErrNoPartsSelected: Options.Parts selects none of the parts.
func (e *Extractor) Extract(ctx context.Context, r io.ReaderAt, size int64, opts *gofastcore.Options) (*gofastcore.Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var o gofastcore.Options
	if opts != nil {
		o = *opts
	}
	if r == nil {
		return nil, fmt.Errorf("gofastodf: no input to read: %w", gofastcore.ErrMalformed)
	}
	if limit := gofastcore.ResolveLimit(o.Limits.MaxInputBytes, DefaultMaxInputBytes); size > limit {
		return nil, fmt.Errorf("gofastodf: input is %d bytes, limit is %d: %w", size, limit, gofastcore.ErrLimitExceeded)
	}
	if size < 4 {
		return nil, fmt.Errorf("gofastodf: input is %d bytes: %w", size, gofastcore.ErrMalformed)
	}
	ctx, decode := gofastcore.WithDecodeBudget(ctx, o.Limits, DefaultMaxDecodedBytes)
	defer decode.Close()
	ctx, text := gofastcore.WithTextBudget(ctx, o.Limits)
	defer text.Close()

	members := int(gofastcore.ResolveLimit(int64(e.MaxArchiveMembers), DefaultMaxArchiveMembers))
	allowed := max(decode.Left(), 0)
	limits := odpkg.Limits{MaxDecodedBytes: allowed, MaxMembers: members}
	pkg, err := odpkg.Open(r, size, limits)
	if errors.Is(err, odpkg.ErrNotZip) {
		// Not an archive: perhaps a flat file, one XML document.
		if flat, ferr := odpkg.OpenFlat(r, size, limits); ferr == nil {
			pkg, err = flat, nil
		} else if errors.Is(ferr, odpkg.ErrNotPackage) {
			err = ferr
		}
	}
	if err != nil {
		return nil, wrap(err)
	}
	defer pkg.Sync(decode)

	mime := pkg.MIME()
	format, known := kinds[mime]
	switch {
	case !known && mime != "" && !pkg.Has("content.xml"):
		return nil, fmt.Errorf("gofastodf: package of type %s: %w", clean.Label(mime), gofastcore.ErrUnsupported)
	case known && !read[format]:
		return nil, fmt.Errorf("gofastodf: %s files are not read by this version: %w", format, gofastcore.ErrUnsupported)
	}
	if encrypted(pkg) {
		if o.Password == "" {
			return nil, fmt.Errorf("gofastodf: the document is encrypted: %w", gofastcore.ErrPasswordRequired)
		}
		pkg.SetPassword(o.Password)
		pkg.SetContext(ctx)
		if outer, ok := ctx.Value(innerKey{}).(*odpkg.Package); ok {
			pkg.ShareWork(outer)
		}
		if !pkg.Has("content.xml") && pkg.Encrypted(encryptedPackage) {
			return e.extractWhole(ctx, pkg, decode, size, &o)
		}
		if pkg.Has("content.xml") {
			// The password is checked on the content first, so that a
			// wrong one is an error rather than a damaged stream.
			if err := pkg.Check("content.xml"); err != nil {
				return nil, wrap(err)
			}
		}
	}
	if !pkg.Has("content.xml") {
		if pkg.Recovered() != nil {
			return nil, wrap(odpkg.ErrCutOff)
		}
		return nil, fmt.Errorf("gofastodf: the package has no content.xml: %w", gofastcore.ErrMalformed)
	}

	doc := gofastcore.New("odt")
	md := meta.Read(pkg)
	if stopped(md.Err) {
		// The context's deadline passed, or it was cancelled, while the
		// key of an encrypted meta.xml was derived.
		return nil, md.Err
	}
	doc.Metadata = md.Metadata
	warn := func(sev gofastcore.Severity, code, msg string) { doc.Warn(sev, code, msg) }
	if outer, ok := ctx.Value(innerKey{}).(*odpkg.Package); ok {
		// The whole package was encrypted (ODF 1.4); this is what it
		// decrypted to.
		doc.Metadata.Encrypted = true
		warn(gofastcore.SeverityInfo, gofastcore.WarnInputDecrypted,
			"the whole package was encrypted with "+outer.Scheme(encryptedPackage)+", and was decrypted with the password given")
	} else if encrypted(pkg) || pkg.Encrypted("meta.xml") {
		doc.Metadata.Encrypted = true
		name := "content.xml"
		if !pkg.Encrypted(name) {
			name = "meta.xml"
		}
		warn(gofastcore.SeverityInfo, gofastcore.WarnInputDecrypted,
			"the package's members were encrypted with "+pkg.Scheme(name)+", and were decrypted with the password given")
	}
	if rec := pkg.Recovered(); rec != nil {
		warn(gofastcore.SeverityWarning, gofastcore.WarnInputRepaired, rec.Message(clean.Label))
	}
	for _, d := range md.Dates {
		// Read as written, nothing lost: info, as go-fast-pdf says it.
		repairedAt(doc, gofastcore.SeverityInfo, fmt.Sprintf("the %s of the metadata is not a date that can be read; it is kept as written in Metadata.Extra[%q]", d[0], d[1]))
	}
	if n := pkg.Ambiguous(); n > 0 {
		warn(gofastcore.SeverityWarning, gofastcore.WarnInputAmbiguous, fmt.Sprintf("%d archive members are named twice or share a name; programs differ in which they read", n))
	}
	// The streams that could not be read to their end, said in one
	// warning (core's rule: a shared code once per document).
	var damaged []string
	if pkg.ManifestDamaged() {
		damaged = append(damaged, "META-INF/manifest.xml")
	}
	if pkg.ManifestFull() {
		warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf("META-INF/manifest.xml has more than %d entries; the rest were not read", odpkg.MaxManifestEntries))
	}
	// The streams that could not be opened at all, with why.
	var unopened []string
	switch {
	case md.Budget:
		warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.DecodeLimitMessage("meta.xml is cut off there; the properties read before are kept"))
	case errors.Is(md.Err, odpkg.ErrWork):
		warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, "meta.xml is not read, so the document properties are not given: "+errReason(md.Err))
	case md.Err != nil && unopenedReason(md.Err) != "":
		unopened = append(unopened, "meta.xml ("+unopenedReason(md.Err)+")")
	case md.Damaged:
		damaged = append(damaged, "meta.xml")
	}

	// The styles are read and used only while the document is: nothing
	// in it refers to them.
	set := style.Get()
	defer set.Release()
	if err := set.ReadStyles(pkg); err != nil {
		switch {
		case stopped(err):
			return nil, err
		case errors.Is(err, odpkg.ErrBudget):
			warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.DecodeLimitMessage("styles.xml is cut off there; the styles read before are used"))
		case errors.Is(err, odpkg.ErrWork):
			warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, "styles.xml is not read, so its styles are not used: "+errReason(err))
		case unopenedReason(err) != "":
			unopened = append(unopened, "styles.xml ("+unopenedReason(err)+")")
		default:
			damaged = append(damaged, "styles.xml")
		}
	}
	if len(damaged) > 0 || len(unopened) > 0 {
		warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged, damagedMessage(damaged, unopened))
	}
	if set.Truncated {
		warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf("the document defines more than %d styles; the rest are not used", style.MaxStyles))
	}

	lost := odt.Lost{MetaValues: int64(md.CutValues), Keywords: int64(md.Keywords), UserDefined: int64(md.UserDefined),
		Labels: int64(md.CutNames + pkg.CutLabels()), Addresses: int64(md.CutAddresses)}
	res, err := odt.Read(ctx, pkg, set, &o, odt.Config{MaxCells: gofastcore.ResolveLimit(e.MaxCells, DefaultMaxCells), Lost: lost, Custom: md.Custom})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, wrap(err)
	}
	// What the bounds of the XML scanner cut, over every stream read, in
	// one warning: core's README asks that any such cut be said. So are
	// the document type declarations with an internal subset it passed
	// over unread (one out of place: inside or after the root element, or
	// after another) and what it read past that breaks a rule of XML,
	// kept as written, in the document's one input.repaired warning.
	if msg := legacyMessage(pkg); msg != "" {
		repaired(doc, msg)
	}
	st := pkg.Cuts()
	if st.Cuts() > 0 {
		warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, st.CutMessage())
	}
	if msg := xmlscan.InternalSubsetMessage(st.InternalSubsets); msg != "" {
		repaired(doc, msg)
	}
	if msg := st.Malformed.Message(); msg != "" {
		repaired(doc, msg)
	}
	byBody := map[string]string{"text": "odt", "": "odt", "spreadsheet": "ods", "presentation": "odp", "drawing": "odg"}
	if !known {
		if res.Kind == "" && !res.Failed {
			// Neither the media type nor the content says what the file
			// is: its content.xml was read and has no OpenDocument body.
			// One that could not be read so far is a damaged document,
			// read for what it has (metadata, headers and footers) with a
			// warning, as before.
			return nil, fmt.Errorf("gofastodf: the package's content has no OpenDocument body: %w", gofastcore.ErrUnsupported)
		}
		f, ok := byBody[res.Kind]
		if !ok {
			return nil, fmt.Errorf("gofastodf: the document's body is office:%s, which this version does not read: %w", res.Kind, gofastcore.ErrUnsupported)
		}
		format = f
		if pkg.Flat() {
			format = "f" + f
		}
		mime = mimeOf[format]
	} else if res.Kind == "" && len(res.Parts) == 1 {
		// No body: one empty part of the kind the format has.
		switch strings.TrimPrefix(format, "f") {
		case "ods":
			res.Parts[0].Kind = gofastcore.PartSheet
		case "odp":
			res.Parts[0].Kind = gofastcore.PartSlide
		case "odg":
			res.Parts[0].Kind = gofastcore.PartPage
		}
	} else if declared := strings.TrimPrefix(format, "f"); declared != byBody[res.Kind] {
		// The media type and the body disagree: the body, which holds
		// the content, is read, and the disagreement said.
		f, ok := byBody[res.Kind]
		if !ok {
			return nil, fmt.Errorf("gofastodf: a %s file whose body is office:%s, which this version does not read: %w", format, res.Kind, gofastcore.ErrUnsupported)
		}
		format, mime = f, mimeOf[f]
		sayOnce(doc, gofastcore.WarnInputAmbiguous, gofastcore.SeverityWarning,
			fmt.Sprintf("the file's media type says %s (%s), but its body is office:%s; it is read as its body says (%s)", declared, clean.Label(pkg.MIME()), res.Kind, f))
	}
	if pkg.Flat() {
		// A flat file names the kind of document it holds, which is that
		// of a package; it is reported as the flat format.
		format = "f" + strings.TrimPrefix(format, "f")
		mime = mimeOf[format]
	}
	doc.Source = gofastcore.Source{Format: format, MIME: mime, Name: o.Name, Size: size}

	active := res.Active
	if msg := gofastcore.ActiveContentMessage(active.Items()); msg != "" {
		warn(gofastcore.SeverityInfo, gofastcore.WarnInputActiveContent, msg)
	}
	if n := md.Removed + res.Removed; n > 0 {
		warn(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, controlsMessage(n, md.Removed, res.Removed))
	}
	// The metadata's instruction to reload from an address is one more
	// reference, in the one warning the content's have, or alone.
	refs := res.External
	reload := md.Refresh != ""
	if reload {
		refs[odt.RefReload]++
	}
	for _, w := range res.Warnings {
		if w.Code == gofastcore.WarnInputExternalReference && reload {
			w.Message = gofastcore.ExternalReferenceMessage(refs.Total(), refs.Detail())
			reload = false
		}
		warn(w.Severity, w.Code, w.Message)
	}
	if reload {
		warn(gofastcore.SeverityWarning, gofastcore.WarnInputExternalReference, gofastcore.ExternalReferenceMessage(refs.Total(), refs.Detail()))
	}
	if msg := unreadPicturesMessage(res.UnreadPictures, res.UnreadPictureCount); msg != "" {
		streamDamaged(doc, msg)
	}

	// The parts Options.Parts selects, kept in place rather than copied
	// (a file can have a great many); the stored part comes only with the
	// whole document.
	whole := o.Parts == (gofastcore.PartRange{})
	all := len(res.Parts)
	doc.Parts = res.Parts[:0]
	for _, p := range res.Parts {
		if o.Parts.Contains(p.Number) {
			doc.Parts = append(doc.Parts, p)
		}
	}
	clear(res.Parts[len(doc.Parts):])
	doc.Children = res.Children
	if whole && res.Stored != nil {
		doc.Parts = append(doc.Parts, *res.Stored)
	}
	if len(doc.Parts) == 0 {
		return nil, fmt.Errorf("gofastodf: the document has %d parts, numbered from 1: %w", all, gofastcore.ErrNoPartsSelected)
	}
	if limit := o.Limits.MaxParts; limit > 0 && len(doc.Parts) > limit {
		warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, fmt.Sprintf("%d parts were asked for; the first %d are given", len(doc.Parts), limit))
		doc.Parts = doc.Parts[:limit]
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return doc, nil
}

// encryptedPackage is the member in which ODF 1.4 encrypts a whole
// package (LibreOffice writes it with AES-GCM and Argon2id): its content,
// decrypted and inflated, is a package in its own right.
const encryptedPackage = "encrypted-package"

// innerKey marks the context of a package read from an encrypted-package
// member, which must not hold another.
type innerKey struct{}

// extractWhole reads a package held, encrypted, in one member.
func (e *Extractor) extractWhole(ctx context.Context, pkg *odpkg.Package, decode *gofastcore.DecodeBudget, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
	if ctx.Value(innerKey{}) != nil {
		return nil, fmt.Errorf("gofastodf: an encrypted package holds another: %w", gofastcore.ErrMalformed)
	}
	// The inner package is a file in its own right: it may be no larger
	// than MaxInputBytes, counted as it is inflated, and it is counted
	// against the decompression limit too.
	limit := gofastcore.ResolveLimit(o.Limits.MaxInputBytes, DefaultMaxInputBytes)
	inner, err := pkg.ReadEncryptedPackage(encryptedPackage, limit)
	if err != nil {
		return nil, wrap(err)
	}
	pkg.Sync(decode)
	// Its members share the outer package's key-derivation caps.
	doc, err := e.Extract(context.WithValue(ctx, innerKey{}, pkg), bytes.NewReader(inner), int64(len(inner)), o)
	if err != nil {
		return nil, err
	}
	doc.Source.Size = size
	doc.Metadata.Encrypted = true
	if msg := legacyMessage(pkg); msg != "" {
		repaired(doc, msg) // the member that holds the package
	}
	return doc, nil
}

// encrypted reports whether the document's content is encrypted: its
// content stream is, or it has none and some member is (an encrypted
// package within the package).
func encrypted(pkg *odpkg.Package) bool {
	if pkg.Encrypted("content.xml") {
		return true
	}
	if pkg.Has("content.xml") {
		return false
	}
	for _, name := range pkg.Names() {
		if pkg.Encrypted(name) {
			return true
		}
	}
	return false
}

// stopped reports whether err is a context's error: key derivation
// returns context.DeadlineExceeded once the deadline has passed, before
// the context's Err says so.
func stopped(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// wrap turns a package error into one that wraps the matching shared
// error.
func wrap(err error) error {
	if stopped(err) {
		return err
	}
	shared := gofastcore.ErrMalformed
	switch {
	case errors.Is(err, odpkg.ErrNotPackage):
		shared = gofastcore.ErrUnsupported
	case errors.Is(err, odpkg.ErrBudget), errors.Is(err, odpkg.ErrTooManyParts), errors.Is(err, odpkg.ErrWork):
		shared = gofastcore.ErrLimitExceeded
	case errors.Is(err, odpkg.ErrWrongPassword):
		shared = gofastcore.ErrWrongPassword
	case errors.Is(err, odpkg.ErrCipher):
		shared = gofastcore.ErrUnsupported
	case errors.Is(err, odpkg.ErrEncrypted):
		shared = gofastcore.ErrPasswordRequired
	}
	return fmt.Errorf("gofastodf: %s: %w", clean.Label(err.Error()), shared)
}

// controlsMessage says that n control characters were removed, from the
// document properties (meta of them) and from the text (text of them).
func controlsMessage(n, meta, text int) string {
	what := "the text"
	switch {
	case meta > 0 && text > 0:
		what = fmt.Sprintf("the text (%d) and the document properties (%d)", text, meta)
	case meta > 0:
		what = "the document properties"
	}
	if n == 1 {
		return "1 control character with no meaning as text was removed from " + what
	}
	return fmt.Sprintf("%d control characters with no meaning as text were removed from %s", n, what)
}

// damagedMessage says which streams could not be read to their end.
func damagedMessage(names, unopened []string) string {
	var msg []string
	switch len(names) {
	case 0:
	case 1:
		msg = append(msg, names[0]+" could not be read to its end; what was read before is used")
	default:
		msg = append(msg, strings.Join(names[:len(names)-1], ", ")+" and "+names[len(names)-1]+" could not be read to their end; what was read before each is used")
	}
	switch len(unopened) {
	case 0:
	case 1:
		msg = append(msg, unopened[0]+" could not be opened, and is not read")
	default:
		msg = append(msg, strings.Join(unopened[:len(unopened)-1], ", ")+" and "+unopened[len(unopened)-1]+" could not be opened, and are not read")
	}
	return strings.Join(msg, "; ")
}

// unopenedReason says why an encrypted stream could not be opened, for
// err from opening it: the password given does not match its checksum,
// or its encryption is one this version does not decrypt. It is "" for
// any other error.
func unopenedReason(err error) string {
	switch {
	case errors.Is(err, odpkg.ErrWrongPassword):
		return "the password given does not match its checksum"
	case errors.Is(err, odpkg.ErrCipher):
		return "encrypted in a way this version does not decrypt: " + strings.TrimPrefix(errReason(err), "unsupported encryption: ")
	}
	return ""
}

// legacyMessage says how many encrypted members opened only as
// LibreOffice opens files that older writers made wrongly, and how, or ""
// if none did.
func legacyMessage(pkg *odpkg.Package) string {
	var ways []string
	if n := pkg.LegacyMembers(odpkg.LegacySHA1); n > 0 {
		ways = append(ways, fmt.Sprintf("%d with the start key and checksum taken with the SHA-1 of StarOffice and OpenOffice.org, which is wrong for data of some lengths (LibreOffice bug tdf#114939)", n))
	}
	if n := pkg.LegacyMembers(odpkg.LegacySHA256); n > 0 {
		ways = append(ways, fmt.Sprintf("%d with a start key taken with SHA-256 where the manifest names SHA-1, as LibreOffice up to 3.6 wrote some files", n))
	}
	if n := pkg.LegacyMembers(odpkg.LegacyWindows1252); n > 0 {
		ways = append(ways, fmt.Sprintf("%d with the password in Windows-1252 and the SHA-1 of StarOffice, as OpenOffice.org 1 made the key", n))
	}
	if len(ways) == 0 {
		return ""
	}
	return "encrypted members that do not open as the manifest says were opened as LibreOffice opens them: " + strings.Join(ways, "; ")
}

// errReason is the message of a package error, for a warning.
func errReason(err error) string {
	return clean.Label(strings.TrimPrefix(err.Error(), "odpkg: "))
}

// unreadPicturesMessage says that the bytes of n pictures could not be
// read, naming those in named with why, or "" for none.
func unreadPicturesMessage(named []odt.UnreadPicture, n int) string {
	if n == 0 {
		return ""
	}
	list := make([]string, len(named))
	for i, p := range named {
		list[i] = p.Name + " (" + p.Why + ")"
	}
	if more := n - len(named); more > 0 {
		list = append(list, fmt.Sprintf("%d more", more))
	}
	what := "the bytes of 1 picture"
	if n > 1 {
		what = fmt.Sprintf("the bytes of %d pictures", n)
	}
	return what + " could not be read, and are not given: " + strings.Join(list, ", ")
}

// streamDamaged says msg with input.stream_damaged at severity warning,
// in the one warning of that code the document has, after the message of
// one said before.
func streamDamaged(doc *gofastcore.Document, msg string) {
	sayOnce(doc, gofastcore.WarnInputStreamDamaged, gofastcore.SeverityWarning, msg)
}

// sayOnce says msg with code at severity sev, in the one warning of that
// code the document has (core's rule: a shared code once per document),
// after the message of one said before; that warning's severity is the
// highest of what it says.
func sayOnce(doc *gofastcore.Document, code string, sev gofastcore.Severity, msg string) {
	for i := range doc.Warnings {
		if w := &doc.Warnings[i]; w.Code == code {
			w.Message += "; " + msg
			w.Severity = max(w.Severity, sev)
			return
		}
	}
	doc.Warn(sev, code, msg)
}

// repaired says msg with input.repaired at severity warning, in the one
// warning of that code the document has (core's rule: a shared code once
// per document), after the message of one said before.
func repaired(doc *gofastcore.Document, msg string) {
	repairedAt(doc, gofastcore.SeverityWarning, msg)
}

// repairedAt is repaired at severity sev: the one warning's severity is
// the highest of what it says.
func repairedAt(doc *gofastcore.Document, sev gofastcore.Severity, msg string) {
	sayOnce(doc, gofastcore.WarnInputRepaired, sev, msg)
}
