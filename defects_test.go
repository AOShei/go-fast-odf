package gofastodf

import (
	"testing"

	_ "github.com/AOShei/go-fast-core"
)

// TestHeaderTable: a table in a header or footer is one header or footer
// block, its rows as lines of tab-separated cells (core's rule for
// authors 6), as go-fast-ooxml and go-fast-msbin give one; a table in a
// header switched off is hidden with it, and one repeated in two master
// pages is given once.
func TestHeaderTable(t *testing.T) {
	table := `<table:table table:name="H"><table:table-row>` + cell("Left head") + cell("Right head") + `</table:table-row>` +
		`<table:table-row>` + cell("Second") + cell("row") + `</table:table-row></table:table>`
	master := `<style:master-page style:name="Standard"><style:header>` + table + `<text:p>Under</text:p></style:header>` +
		`<style:footer style:display="false">` + table + `</style:footer></style:master-page>` +
		`<style:master-page style:name="Other"><style:header>` + table + `</style:header></style:master-page>`
	data := textDoc(t, "", `<text:p>Body</text:p>`, member{name: "styles.xml", data: stylesXML("", "", master)})
	check(t, body(t, extract(t, data, nil)), "header Left head\tRight head/Second\trow\nheader Under\nparagraph Body\nfooter{hidden} Left head\tRight head/Second\trow")
}
