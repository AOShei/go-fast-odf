package style

import (
	"fmt"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-odf/internal/ns"
)

// attrCases are start tags whose attributes a reader might take wrongly
// in one pass: a name twice under prefixes bound to one namespace or to
// different ones, a prefix bound to a namespace not known or redeclared on
// the tag, an undeclared prefix (which ends the scan when the attribute is
// asked for, and stops the search for that name), a namespace declaration
// whose local name is one asked for, a name with no prefix, names and
// prefixes with bytes that are not UTF-8, values to decode (a reference,
// a tab) under a namespace not asked for.
var attrCases = []string{
	`<style:style style:name="A" style:family="text" style:parent-style-name="P" style:master-page-name="M" style:default-outline-level="2" style:list-style-name="L"/>`,
	`<style:text-properties text:display="none" fo:color="#000000" style:use-window-font-color="true" loext:opacity="0%" fo:font-weight="bold" fo:font-style="italic" style:text-underline-style="solid" style:text-line-through-style="solid" style:text-position="super 58%"/>`,
	`<style:style xmlns:s2="urn:oasis:names:tc:opendocument:xmlns:style:1.0" s2:name="Second" style:name="First" s2:family="text"/>`,
	`<style:style xmlns:s2="urn:oasis:names:tc:opendocument:xmlns:style:1.0" style:name="First" s2:name="Second"/>`,
	`<style:text-properties xmlns:x="urn:other" x:color="#ff0000" fo:color="transparent" x:font-weight="bold"/>`,
	`<style:text-properties fo:color="#ff0000" xmlns:x="urn:other" x:color="transparent"/>`,
	`<style:text-properties xmlns:x="urn:other" x:color="a&amp;b" x:font-weight="c&#9;d" fo:font-style="italic" x:opacity="&#10;50%"/>`,
	`<style:text-properties fo:color="#ff0000" fo:font-weight="b&amp;old" fo:font-style="italic"/>`,
	`<style:text-properties xmlns:fo="urn:other" fo:color="#ff0000" fo:font-weight="bold"/>`,
	`<style:text-properties xmlns:style="urn:other" style:text-position="super" style:use-window-font-color="true"/>`,
	`<style:text-properties xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:style:1.0" fo:color="#ff0000" fo:text-position="sub" fo:font-weight="bold"/>`,
	`<style:text-properties u:color="#ff0000" fo:color="transparent" fo:font-weight="bold"/>`,
	`<style:text-properties fo:color="#ff0000" u:color="transparent" v:font-weight="bold" fo:font-weight="normal"/>`,
	`<style:text-properties v:font-weight="bold" u:color="transparent"/>`,
	`<style:text-properties fo:font-weight="bold" fo:font-style="x&amp;y" v:color="#000000"/>`,
	`<style:text-properties xmlns:display="urn:x" text:display="none" color="#000000" fo:color="#000000"/>`,
	`<style:text-properties xml:display="none" xmlns:a="urn:oasis:names:tc:opendocument:xmlns:text:1.0" a:display="true"/>`,
	`<style:style style:name="N&amp;M" style:family="paragraph" name="Plain"/>`,
	"<style:text-properties fo:col\xffor=\"#000000\" fo:color=\"#000000\" st\xffyle:x=\"1\"/>",
	"<style:text-properties xmlns:f\xffo=\"urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0\" f\xffo:color=\"#000000\" f\xffo:font-weight=\"bold\"/>",
	"<style:text-properties xmlns:f\xffo=\"urn:other\" xmlns:f\xfeo=\"urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0\" f\xfeo:color=\"#000000\" f\xffo:font-weight=\"bold\"/>",
	`<style:drawing-page-properties presentation:visibility="hidden" presentation:background-objects-visible="false" presentation:display-header="false" presentation:display-footer="true" presentation:display-date-time="false" presentation:display-page-number="true" table:display="false"/>`,
	`<style:table-properties table:display="false" text:display="true" presentation:visibility="visible"/>`,
	`<text:list-level-style-number text:level="3" style:num-format="1" style:num-prefix="(" style:num-suffix=")" style:num-letter-sync="true" text:start-value="4" text:display-levels="2" text:bullet-char="*"/>`,
	`<text:list-level-style-number text:level="1" w:level="2" text:level="3"/>`,
	`<style:style/>`,
	`<:text-properties xmlns="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" :color="#000000" :font-weight="bold"/>`,
	`<xml:text-properties xml:display="none" xml:color="#000000"/>`,
}

// attrSpace is the namespace each attribute is read in.
var attrSpace = [numAttrs]xmlscan.Space{
	aDisplay: ns.Text, aColor: ns.FO, aWindowColor: ns.Style, aOpacity: ns.LOExt, aWeight: ns.FO, aSlant: ns.FO,
	aUnderline: ns.Style, aStrike: ns.Style, aPosition: ns.Style,
	aFamily: ns.Style, aName: ns.Style, aParent: ns.Style, aMaster: ns.Style, aOutline: ns.Style, aListStyle: ns.Style,
	aBgObjects: ns.Presentation, aVisibility: ns.Presentation,
	aHeader: ns.Presentation, aFooter: ns.Presentation, aDateTime: ns.Presentation, aPageNumber: ns.Presentation,
	aLevel: ns.Text, aBullet: ns.Text, aFormat: ns.Style, aPrefix: ns.Style, aSuffix: ns.Style, aSync: ns.Style,
	aStart: ns.Text, aDisplayLevels: ns.Text,
}

type ask struct {
	k     int
	space xmlscan.Space
}

// TestAttrsAsAttr: what find and get return, when the scan ends, and
// what the scanner counts, are what the scanner's Attr gives asked the
// same in the same order: every attribute the readers take, in the
// namespace each is read in and in each of several, forward and
// backward, and the table's display in the table's namespace (read
// before the text's in one of the paragraph properties); with the
// readers' bounds and with values cut at four bytes.
func TestAttrsAsAttr(t *testing.T) {
	var plans [][]ask
	for _, sp := range []xmlscan.Space{0, ns.Style, ns.Text, ns.FO, ns.LOExt, ns.Table, ns.Presentation} {
		var fw, bw []ask
		for k := range numAttrs {
			fsp, bsp := sp, sp
			if sp == 0 {
				fsp, bsp = attrSpace[k], attrSpace[numAttrs-1-k]
			}
			fw = append(fw, ask{k, fsp})
			bw = append(bw, ask{numAttrs - 1 - k, bsp})
		}
		plans = append(plans, fw, bw)
	}
	plans = append(plans, []ask{{aDisplay, ns.Table}, {aColor, ns.FO}, {aDisplay, ns.Text}, {aDisplay, ns.Table}})
	cut := &xmlscan.Options{Spaces: ns.Spaces, MaxValueBytes: 4}
	for _, c := range attrCases {
		stream := `<office:document-styles` + nsDecl + `>` + c + `</office:document-styles>`
		for i := range 2 * len(plans) {
			plan, opts := plans[i/2], ns.Options
			if i%2 == 1 {
				opts = cut
			}
			var want, got xmlscan.Scanner
			want.ResetBytes([]byte(stream), opts)
			got.ResetBytes([]byte(stream), opts)
			for range 2 {
				want.Next()
				got.Next()
			}
			var a attrs
			a.find(&got)
			for _, q := range plan {
				wv, wok := want.Attr(q.space, attrLocal[q.k])
				gv, gok := a.get(&got, q.k, q.space)
				if string(wv) != string(gv) || wok != gok || fmt.Sprint(want.Err()) != fmt.Sprint(got.Err()) || want.Stats != got.Stats {
					t.Errorf("%q: %d:%s: got %q %v (%v, %+v), want %q %v (%v, %+v)", c, q.space, attrLocal[q.k], gv, gok, got.Err(), got.Stats, wv, wok, want.Err(), want.Stats)
				}
			}
			want.Release()
			got.Release()
		}
	}
}

// TestFamilyNames: a family is kept as written.
func TestFamilyNames(t *testing.T) {
	for _, f := range []string{"paragraph", "text", "table", "table-column", "table-row", "table-cell", "graphic",
		"presentation", "drawing-page", "section", "ruby", "chart", "Paragraph", "", "other"} {
		if got := familyName([]byte(f)); got != f {
			t.Errorf("familyName(%q) = %q", f, got)
		}
	}
}
