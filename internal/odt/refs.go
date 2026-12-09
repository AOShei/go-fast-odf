package odt

import "strings"

// Ref is a kind of reference to a file or address outside the document,
// as the message of input.external_reference names it. The names are
// those go-fast-html gives the same things.
type Ref uint8

const (
	RefPicture    Ref = iota // a linked draw:image
	RefObject                // a linked draw:object or draw:object-ole
	RefPlugin                // draw:plugin
	RefFrame                 // draw:floating-frame
	RefSection               // text:section-source
	RefTable                 // table:table-source
	RefReload                // meta:auto-reload with an address
	RefScript                // text:script with an address outside the package
	RefForm                  // form:form's xlink:href, where a form sends its data
	RefDataSource            // form:connection-resource, the database a form reads
	RefLibrary               // ooo:library-linked: a library of macros in another file
	NumRefs
)

// refNames are each kind's name, for one and for more than one, in the
// order a message lists them.
var refNames = [NumRefs][2]string{
	RefPicture:    {"a linked picture", "linked pictures"},
	RefObject:     {"a linked object", "linked objects"},
	RefPlugin:     {"a plug-in", "plug-ins"},
	RefFrame:      {"a frame", "frames"},
	RefSection:    {"a linked section", "linked sections"},
	RefTable:      {"a linked table", "linked tables"},
	RefReload:     {"an address to reload from", "addresses to reload from"},
	RefScript:     {"a script", "scripts"},
	RefForm:       {"a form target", "form targets"},
	RefDataSource: {"a data source", "data sources"},
	RefLibrary:    {"a linked macro library", "linked macro libraries"},
}

// Refs counts references outside the document by kind.
type Refs [NumRefs]int

// Total is the number of references of every kind.
func (r *Refs) Total() int {
	n := 0
	for _, v := range r {
		n += v
	}
	return n
}

// Detail names the kinds counted, for gofastcore.ExternalReferenceMessage:
// "linked pictures, a linked section".
func (r *Refs) Detail() string {
	var parts []string
	for i, v := range r {
		switch {
		case v == 1:
			parts = append(parts, refNames[i][0])
		case v > 1:
			parts = append(parts, refNames[i][1])
		}
	}
	return strings.Join(parts, ", ")
}
