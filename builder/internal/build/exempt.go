package build

// Round 5, switch exempt_list (on by default): what the two owner rules (owner.go) take wrongly and is put
// back by hand. Two kinds of rows in data/work_overrides.tsv:
//
//	exempt  OL key  language|study|group   the record is no language course / no book about one single work /
//	        no member of the groups that drop non-reading books (drops_guarded).
//	        Only that rule skips it; every other drop rule still sees it, so a row changes nothing else.
//	isbn    ISBN    OL key           one record can hold an edition of a work next to books about it. When
//	        the record leaves as a study book, this ISBN goes to the work it is an edition of.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/clean"
)

func exemptRowOK(o workOverride, f []string) error {
	if o.sw != "exempt_list" {
		return fmt.Errorf("a row of this kind belongs below #switch exempt_list")
	}
	if len(f) < 4 || !strings.Contains(f[3], "source:") {
		return fmt.Errorf("an exempted book needs a reason and a source")
	}
	if o.kind == "exempt" {
		if !strings.HasPrefix(o.key, "OL") || o.value != "language" && o.value != "study" && o.value != "group" {
			return fmt.Errorf("an exempted book needs an OL key and the rule, language, study or group")
		}
		return nil
	}
	if n, err := strconv.ParseInt(o.key, 10, 64); err != nil || n == 0 || clean.ISBN13(o.key) != n {
		return fmt.Errorf("bad ISBN-13")
	}
	if !strings.HasPrefix(o.value, "OL") || !workKeyOK(o.value) {
		return fmt.Errorf("bad target")
	}
	return nil
}

func (h handLists) readExempt(o workOverride) {
	switch {
	case o.kind == "isbn":
		n, _ := strconv.ParseInt(o.key, 10, 64)
		h.isbn[n] = o.value
	case o.value == "language":
		h.notCourse[o.key] = true
	case o.value == "study":
		h.notStudy[o.key] = true
	case o.value == "group":
		h.notGroup[o.key] = true
	}
}

// exemptStudy: the work, or a record that joined it, is listed as no study book.
func exemptStudy(d *candData, g *gRec) bool {
	if d.hand.isListed(d, g, d.hand.notStudy) {
		return true
	}
	for _, w := range g.mergedIn {
		if exemptStudy(d, w) {
			return true
		}
	}
	return false
}

// handISBNs gives the listed ISBNs of the study books in gone to their work. An ISBN that a kept work holds
// already stays where it is, and one whose work is not in the file goes nowhere.
func handISBNs(d *candData, gone, final []*gRec) (int, []string) {
	if len(d.hand.isbn) == 0 {
		return 0, nil
	}
	held := map[int64]bool{}
	want := map[string]*gRec{}
	for _, k := range d.hand.isbn {
		want[k] = nil
	}
	for _, g := range final {
		for _, r := range g.isbns {
			held[r.isbn] = true
		}
		if !g.bnfOnly {
			k := fmt.Sprintf("OL%dW", g.ol)
			if _, ok := want[k]; ok {
				want[k] = g
			}
		}
	}
	n := 0
	var ex []string
	for _, g := range gone {
		for _, r := range g.isbns {
			to := want[d.hand.isbn[r.isbn]]
			if to == nil || held[r.isbn] {
				continue
			}
			held[r.isbn] = true
			x := *r
			x.part = ""
			to.isbnSet[x.isbn] = &x
			to.isbns = append(to.isbns, &x)
			to.langs |= x.lang
			n++
			ex = append(ex, fmt.Sprintf("%d: #%d %q -> %q", x.isbn, g.pos, g.dTitle, to.dTitle))
		}
	}
	return n, ex
}
