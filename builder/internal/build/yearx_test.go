package build

import (
	"reflect"
	"testing"

	"github.com/Aiteta/book-search/builder/internal/rules/firstyear"
)

func yearTestData() (*candData, *gRec, *gRec, *gRec) {
	ed := func(id uint32, y int, src bool, t string) *edRec {
		return &edRec{id: id, year: uint16(y), src: src, title: t, lang: 1}
	}
	d := &candData{byWork: map[uint32]int32{}, authors: map[uint32]*authorRec{7: {name: "Edgar Allan Poe", born: 1809, hasBorn: true, died: 1849, hasDied: true}}, ws: []*wRec{
		{work: 1, title: "The Gold-Bug", mk: "gold bug", eds: []*edRec{ed(11, 1890, true, "The Gold-Bug"), ed(12, 1902, true, "The Gold-Bug")}},
		{work: 2, title: "Le scarabée d'or", mk: "scarabee d or", eds: []*edRec{ed(21, 1845, true, "Le scarabée d'or")}, edo: []edoRec{{1860, 1, "scarabee d or"}, {1860, 1, "scarabee d or"}}},
		{work: 3, title: "The Gold-Bug, tome 2", mk: "gold bug", eds: []*edRec{ed(31, 1838, true, "The Gold-Bug")}},
	}}
	g := &gRec{canon: 0, members: []int32{0}, authors: []uint32{7}, year: 1890}
	whole := &gRec{canon: 1, members: []int32{1}, dropReason: "same book as #1"}
	tome := &gRec{canon: 2, members: []int32{2}, dropReason: "tome of #1"}
	return d, g, whole, tome
}

func TestYearRecount(t *testing.T) {
	d, g, whole, tome := yearTestData()
	g.mergedIn = []*gRec{whole, tome}
	c := &Config{DumpYear: 2026, MaxYear: 2027, Rules: map[string]bool{}}
	yearPass(c, d, []*gRec{g})
	if g.year != 1890 {
		t.Fatalf("no switch: year %d", g.year)
	}
	c.Rules["year_recount"] = true
	yearPass(c, d, []*gRec{g})
	if g.year != 1845 { // the translation counts, the tome does not
		t.Fatalf("recount: year %d", g.year)
	}
	g.year, g.yearSet = 1843, true
	yearPass(c, d, []*gRec{g})
	if g.year != 1843 {
		t.Fatalf("a hand-set year was changed: %d", g.year)
	}
	// a year that came from a merged record is left alone without year_recount
	g.year, g.yearSet = 1850, false
	c.Rules = map[string]bool{"year_round": true}
	yearPass(c, d, []*gRec{g})
	if g.year != 1850 {
		t.Fatalf("round only: year %d", g.year)
	}
}

func TestUndated(t *testing.T) {
	n1, n2 := loadUndated(false).n, loadUndated(true).n
	if n1 < 100 || n2 >= n1 || n2 < n1-50 {
		t.Fatalf("data/undated_marc.tsv holds %d records, %d for the corrected reader", n1, n2)
	}
	d, g, whole, _ := yearTestData()
	u := parseUndated("# edition\twork\tyear\tlang\ttype\n21\t2\t1845\tk\tq\n99\t2\t1860\to\tq\nx\ty\n", false)
	if u.n != 2 {
		t.Fatal(u.n)
	}
	g.mergedIn = []*gRec{whole}
	p := yearParts(d, g)
	u.mark(p)
	var got []bool
	for _, v := range p[0].Votes {
		got = append(got, v.Undated)
	}
	if want := []bool{false, false, true, true, false}; !reflect.DeepEqual(got, want) { // one of the two 1860 records in another language
		t.Fatal(got)
	}
	if y, _ := yearOver(d, g, p, 2026, firstyear.Options{Dates: true}); y != 1860 {
		t.Fatal(y)
	}
}

func TestCorrectedReader(t *testing.T) {
	const f = "21\t2\t1845\tk\tq\t1845\t1849\t[1845?]\tsrc\tfirst\n12\t1\t1902\tk\tq\t1902\t1909\t[190-?]\tsrc\tboth\n99\t2\t1860\to\tq\t1860\t\t[1860?]\tsrc\tboth\n"
	a, b := parseUndated(f, false), parseUndated(f, true)
	if a.n != 3 || b.n != 2 || !a.ed[21] || b.ed[21] || !b.ed[12] {
		t.Fatal(a, b)
	}
	d, g, whole, _ := yearTestData()
	g.mergedIn = []*gRec{whole}
	p := yearParts(d, g)
	for _, c := range []struct {
		u    *undatedSet
		want int
	}{{a, 1860}, {b, 1845}, {a, 1860}} { // marking again starts from nothing
		c.u.mark(p)
		if y, _ := yearOver(d, g, p, 2026, firstyear.Options{Dates: true}); y != c.want {
			t.Fatal(y, c.want)
		}
	}
	// without year_recount the merged record is not looked at, whichever reader
	for _, s := range []string{"year_dates", "year_dates2"} {
		g.year = 1890
		yearPass(&Config{DumpYear: 2026, MaxYear: 2027, Rules: map[string]bool{s: true, "year_second": true}}, d, []*gRec{g})
		if g.year != 1890 {
			t.Fatal(s, g.year)
		}
	}
}

func TestYearSwitchesKnown(t *testing.T) {
	on, err := ParseRules("default,year_dates,year_dates2,year_round,year_recount,year_second")
	if err != nil || !on["year_dates2"] || !on["year_dates"] {
		t.Fatal(on, err)
	}
	// year_dates2 and year_second won the second blind test; the others stay off, and round4 has none
	for rules, want := range map[string]map[string]bool{"default": {"year_dates2": true, "year_second": true}, "round4": {}} {
		on, _ = ParseRules(rules)
		for _, r := range []string{"year_dates", "year_dates2", "year_round", "year_recount", "year_second"} {
			if on[r] != want[r] {
				t.Errorf("%s: %s is %v", rules, r, on[r])
			}
		}
	}
}
