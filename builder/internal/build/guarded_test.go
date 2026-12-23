package build

import "testing"

// "The Choice": Russell Roberts wrote the textbook, Nora Roberts the novel.
func TestSameInitial(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"Russell Roberts", "Nora Roberts", false}, {"Russell D. Roberts", "R. Roberts", true}, {"Roberts", "Nora Roberts", true}} {
		if got := sameInitial(initialOf(x.a, "roberts"), initialOf(x.b, "roberts")); got != x.want {
			t.Errorf("%s, %s: %v", x.a, x.b, got)
		}
	}
	if sameInitial("", "?") {
		t.Error("a name that is missing on one side matches nothing")
	}
}

// drops_narrow and drops_guarded exclude each other; the older one can be put back.
func TestDropsSwitch(t *testing.T) {
	if _, err := ParseRules("default,drops_narrow"); err == nil {
		t.Error("both at once should be refused")
	}
	if on, err := ParseRules("default,-drops_guarded,drops_narrow"); err != nil || on["drops_guarded"] || !on["drops_narrow"] {
		t.Errorf("%v %v", on, err)
	}
}

func TestExemptGroup(t *testing.T) {
	h := exemptHand(t, "exempt\tOL1W\tgroup\twhy; source: x")
	if !h.notGroup["OL1W"] || len(h.notCourse)+len(h.notStudy) != 0 {
		t.Errorf("%v", h)
	}
}

// A novel under the title and surname of a textbook stays although one edition comes from a publisher of
// textbooks; a course book by another person of that name goes, and so does the textbook's own second record.
func TestRestOtherFirstName(t *testing.T) {
	d := &candData{authors: map[uint32]*authorRec{1: {name: "Russell Roberts"}, 2: {name: "Nora Roberts"}, 3: {name: "R. Roberts"}, 4: {name: "Peter Roberts"}}}
	mk := func(id, author uint32, pos int, pubs ...string) *gRec {
		var eds []*edRec
		for _, p := range pubs {
			eds = append(eds, &edRec{title: "The choice", pub: p})
		}
		g := repGroup(d, id, "The choice", author, eds...)
		g.pos, g.fiction = pos, "unknown"
		return g
	}
	book := mk(1, 1, 10, "Prentice Hall")
	novel := mk(2, 2, 20, "St. Martin's Press", "Prentice Hall", "Little, Brown Book Group", "Cengage Gale")
	same := mk(3, 3, 30, "Prentice Hall", "Free Press", "Free Press")
	course := mk(4, 4, 40, "Prentice Hall")
	kept, rest, _, _ := restTextbooks(&Config{RefCut: 100}, d, []*gRec{book}, []*gRec{novel, same, course})
	if len(kept) != 1 || kept[0] != novel || len(rest) != 2 {
		t.Errorf("kept %d, gone %d", len(kept), len(rest))
	}
}
