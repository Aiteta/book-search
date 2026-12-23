package build

// First-published year, rule F+ (spec §4.7): inputs from the group's editions in every language.

import (
	"strconv"
	"strings"

	"github.com/Aiteta/book-search/builder/internal/rules/firstyear"
)

// lifeBorn / lifeDied combine Wikidata and Open Library (firstyear.LifeYear): Wikidata wins at
// decade precision or better; with century precision the OL year wins when it parses, else the
// century's middle.
func lifeBorn(a *authorRec) (int, bool) {
	if a == nil {
		return 0, false
	}
	if a.hasWDBorn {
		if a.wdBornPrec >= 8 {
			return a.wdBorn, true
		}
		if a.hasBorn {
			return a.born, true
		}
		return firstyear.CenturyMid(a.wdBorn), true
	}
	return a.born, a.hasBorn
}

func lifeDied(a *authorRec) (int, bool) {
	if a == nil {
		return 0, false
	}
	if a.hasWDDied {
		if a.wdDiedPrec >= 8 {
			return a.wdDied, true
		}
		if a.hasDied {
			return a.died, true
		}
		return firstyear.CenturyMid(a.wdDied), true
	}
	return a.died, a.hasDied
}

// anachronic is firstyear.Anachronic on integer ISBN-13s.
func anachronic(year int, isbns []int64) bool {
	if len(isbns) == 0 {
		return false
	}
	xs := make([]string, len(isbns))
	for i, x := range isbns {
		xs[i] = strconv.FormatInt(x, 10)
	}
	return firstyear.Anachronic(year, xs)
}

// fyEditions: the F+ editions of the given members (every language). memberKeys are the main
// keys of the group's member titles (TitleMatch against any of them).
func fyEditions(d *candData, members []int32, memberKeys []string) []firstyear.Edition {
	match := func(k string) bool {
		for _, m := range memberKeys {
			if firstyear.TitleMatch(k, m) {
				return true
			}
		}
		return false
	}
	var out []firstyear.Edition
	for _, m := range members {
		w := d.ws[m]
		for _, e := range w.eds {
			if e.year == 0 {
				continue
			}
			y := int(e.year)
			out = append(out, firstyear.Edition{Year: y, Source: e.src, Scan: e.scan, ISBN: len(e.isbns) > 0,
				Anachronic: anachronic(y, e.isbns), TitleMatch: match(edMK(e))})
		}
		for _, e := range w.edo {
			if e.year == 0 {
				continue
			}
			out = append(out, firstyear.Edition{Year: int(e.year), Source: e.flags&1 != 0, ISBN: e.flags&2 != 0,
				Anachronic: e.flags&4 != 0, TitleMatch: match(e.mk)})
		}
	}
	return out
}

// bornDied: Born = earliest birth over the authors, Died = the first author's death.
func bornDied(d *candData, authors []uint32) (born int, hasBorn bool, died int, hasDied bool) {
	for i, a := range authors {
		ar := d.authors[a]
		if b, ok := lifeBorn(ar); ok && (!hasBorn || b < born) {
			born, hasBorn = b, true
		}
		if i == 0 {
			died, hasDied = lifeDied(ar)
		}
	}
	return
}

// memberKeys: MainKey of each member title, distinct.
func memberKeys(d *candData, members []int32) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range members {
		k := mainKeyCached(d.ws[m])
		if k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

func yearKindOf(k firstyear.Kind) int {
	if k == firstyear.KindAncient {
		return 1
	}
	return 0
}

var _ = strings.TrimSpace
