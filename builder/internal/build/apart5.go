package build

// Round 5: records that title_merge2 must never join, by hand (data/title_apart.tsv). For famous books whose small
// record is an adaptation although its editions do not say so in words the rule knows.

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed data/title_apart.tsv
var titleApartTSV string

// titleApart: small record's work key -> the book it stays apart from, or "*": it joins no book by its title. A
// record that holds other volumes under the series name needs the star: kept from one volume it joined the next.
var titleApart = func() map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(titleApartTSV, "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) != 3 || !workKeyOK(f[0]) || f[1] != "*" && !workKeyOK(f[1]) || !strings.Contains(f[2], "source:") || m[f[0]] != "" {
			panic("title_apart.tsv: bad line " + l)
		}
		m[f[0]] = f[1]
	}
	return m
}()

// handApart: a listed record (o or one of its members) and its book (g or one of its members).
func handApart(d *candData, g, o *gRec) bool {
	has := func(x *gRec, key string) bool {
		if x.bnfOnly {
			return x.ark == key // a record of the French national library ("Spy x family", a novel)
		}
		if fmt.Sprintf("OL%dW", x.ol) == key {
			return true
		}
		for _, m := range x.members {
			if fmt.Sprintf("OL%dW", d.ws[m].work) == key {
				return true
			}
		}
		return false
	}
	for small, book := range titleApart {
		if has(o, small) && (book == "*" || has(g, book)) {
			return true
		}
	}
	return false
}
