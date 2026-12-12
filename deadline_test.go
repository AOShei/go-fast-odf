package gofastodf

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
)

// pastDeadline is a context whose deadline has passed but whose Err is
// still nil, as a context.WithTimeout's is until its timer has run.
type pastDeadline struct{ context.Context }

func (pastDeadline) Deadline() (time.Time, bool) { return time.Now().Add(-time.Second), true }

// A deadline that passes while a key is derived, for meta.xml,
// styles.xml or content.xml, is the context's error, not a damaged
// stream or a damaged file, though the context's Err does not say so yet.
func TestDeadlineDuringKeyDerivation(t *testing.T) {
	const pw, iter = "pw", 100_000 // past the first look at the context
	meta := `<?xml version="1.0" encoding="UTF-8"?><office:document-meta xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><office:meta><dc:title>T</dc:title></office:meta></office:document-meta>`
	styles := `<?xml version="1.0" encoding="UTF-8"?><office:document-styles xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"/>`
	body := []byte(content("", `<text:p>text</text:p>`))
	// content.xml's key, of one iteration, is derived without a look at
	// the context; the deadline is seen in the key of the stream named.
	quick := sealMember(t, "content.xml", pw, body, 1, nil)
	for name, members := range map[string][]encMember{
		"meta.xml":    {quick, sealMember(t, "meta.xml", pw, []byte(meta), iter, nil)},
		"styles.xml":  {quick, sealMember(t, "styles.xml", pw, []byte(styles), iter, nil)},
		"content.xml": {sealMember(t, "content.xml", pw, body, iter, nil)},
	} {
		data := sealedODT(t, members...)
		doc, err := Extract(pastDeadline{context.Background()}, bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Password: pw})
		if !errors.Is(err, context.DeadlineExceeded) {
			var ws []gofastcore.Warning
			if doc != nil {
				for _, w := range doc.AllWarnings() {
					ws = append(ws, w)
				}
			}
			t.Errorf("%s: %v, want context.DeadlineExceeded; warnings %+v", name, err, ws)
		}
	}
}
