package gofastodf

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// Well-formed XML that the decompression limit cuts says nothing of
// broken rules of XML, wherever the cut falls: the bytes read before the
// limit are read to it, and what the cut leaves unfinished (a reference
// without its ";", a comment without its end) is not counted as malformed
// (go-fast-core v0.6.2's xmlscan). With v0.6.1 a cut just after a "&" or
// inside "&#233;" gave input.repaired ("1 character reference without its
// digits or ";"") or ("1 "&" that starts no reference") on XML with
// nothing wrong in it. Cut at a budget every few bytes: content.xml of
// under 64 KiB (read in one window) and of more.
func TestDecodeLimitCutIsNotMalformed(t *testing.T) {
	for _, c := range []struct {
		paras, step int
	}{{300, 7}, {1200, 41}} {
		var sb strings.Builder
		for i := range c.paras {
			fmt.Fprintf(&sb, `<text:p>para %d &amp; <text:span>x&#233;y</text:span><!-- c --> tail &lt;</text:p>`, i)
		}
		data := textDoc(t, "", sb.String())
		size := len(content("", sb.String()))
		cut, wrong := 0, 0
		for b := 2000; b < size+2000; b += c.step {
			doc := extract(t, data, &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: int64(b)}})
			if hasWarning(doc, gofastcore.WarnLimitExceeded) {
				cut++
			}
			if msgs, _ := repairedOf(doc); len(msgs) > 0 {
				if wrong++; wrong <= 3 {
					t.Errorf("content.xml of %d bytes, MaxDecodedBytes %d: input.repaired %q", size, b, msgs)
				}
			}
		}
		if wrong > 0 || cut == 0 {
			t.Errorf("content.xml of %d bytes: %d of the cuts said input.repaired, %d cut", size, wrong, cut)
		}
	}
}
