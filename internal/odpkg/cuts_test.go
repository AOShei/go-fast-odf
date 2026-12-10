package odpkg

import (
	"reflect"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// TestNoteCutsCarriesEveryCount: every count of xmlscan.Stats that its
// Cuts adds up, those of a later core too, is carried by NoteCuts (the
// largest of a stream's readings) and Cuts (summed over the streams).
// With v0.6.2's counts copied one by one, DoctypesCut and the counts
// core v0.6.3 adds (TagsCut, PIsCut, RefsCut) were left out.
func TestNoteCutsCarriesEveryCount(t *testing.T) {
	typ := reflect.TypeFor[xmlscan.Stats]()
	for i := range typ.NumField() {
		f := typ.Field(i)
		if f.Type.Kind() != reflect.Int {
			continue
		}
		with := func(n int) *xmlscan.Stats {
			var st xmlscan.Stats
			reflect.ValueOf(&st).Elem().Field(i).SetInt(int64(n))
			st.Malformed[xmlscan.RuleComment] = n
			return &st
		}
		var p Package
		p.NoteCuts("content.xml", with(2))
		p.NoteCuts("./content.xml", with(1)) // the same stream read again
		p.NoteCuts("styles.xml", with(3))
		got := p.Cuts()
		if want := with(2 + 3).Cuts(); got.Cuts() != want {
			t.Errorf("%s: Cuts %d, want %d", f.Name, got.Cuts(), want)
		}
		if got.Malformed[xmlscan.RuleComment] != 5 {
			t.Errorf("%s: Malformed %v, want 5", f.Name, got.Malformed)
		}
	}
}

// TestNoteCutsCarriesInternalSubsets: the document type declarations with
// an internal subset the scanner passed over (xmlscan.Stats.
// InternalSubsets, core v0.6.4), which are no cut, are carried as the
// cuts are: the largest of a stream's readings, summed over the streams.
// Alone in a stream's counts (no cut, nothing malformed) they are kept.
func TestNoteCutsCarriesInternalSubsets(t *testing.T) {
	var p Package
	p.NoteCuts("content.xml", &xmlscan.Stats{InternalSubsets: 2})
	p.NoteCuts("./content.xml", &xmlscan.Stats{InternalSubsets: 1}) // the same stream read again
	p.NoteCuts("styles.xml", &xmlscan.Stats{InternalSubsets: 3})
	p.NoteCuts("meta.xml", &xmlscan.Stats{})
	if got := p.Cuts().InternalSubsets; got != 5 {
		t.Errorf("InternalSubsets %d, want 5", got)
	}
}
