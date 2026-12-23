package build

import (
	"strings"
	"testing"

	"github.com/Aiteta/book-search/builder/internal/rules/groups"
)

func exemptHand(t *testing.T, rows string) handLists {
	t.Helper()
	ov, err := parseWorkOverrides("#switch exempt_list\n" + rows)
	if err != nil {
		t.Fatal(err)
	}
	return readHandLists(ov)
}

func TestExemptRows(t *testing.T) {
	for _, bad := range []string{
		"exempt\tOL1W\tstudy\twhy; source: x", // not below its switch
		"#switch exempt_list\nexempt\tOL1W\tstudy",
		"#switch exempt_list\nexempt\tOL1W\tstudy\tno reason given",
		"#switch exempt_list\nexempt\tOL1W\ttextbook\twhy; source: x",
		"#switch exempt_list\nexempt\tark:/12148/x\tstudy\twhy; source: x",
		"#switch exempt_list\nexempt\tOL1W\tstudy\twhy; source: x\nexempt\tOL1W\tstudy\twhy; source: x",
		"#switch exempt_list\nisbn\t9781472518386\tOL1W\twhy; source: x", // check digit
		"#switch exempt_list\nisbn\t9781472518385\tark:/12148/x\twhy; source: x",
		"#switch exempt_list\nisbn\t9781472518385\tOL1W\tno reason given",
	} {
		if _, err := parseWorkOverrides(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	// the shipped rows count only with the switch
	ov, err := parseWorkOverrides(workOverridesTSV)
	if err != nil {
		t.Fatal(err)
	}
	for rules, want := range map[string]int{"default": 23, "default,-exempt_list": 0, "round4": 0} {
		on, _ := ParseRules(rules)
		h := readHandLists(overridesOn(&Config{Rules: on}, ov))
		if n := len(h.notCourse) + len(h.notStudy) + len(h.notGroup) + len(h.isbn); n != want {
			t.Errorf("%s: %d rows, want %d", rules, n, want)
		}
	}
}

// Every rule but the listed one still applies.
func TestExemptCourse(t *testing.T) {
	defer func(o string) { groups.Course = o }(groups.Course)
	groups.Course = "b"
	r := &groups.Rec{Title: "Speak English Like an American", EdTitles: []string{"Speak English Like an American"}, Genres: []string{"Language & Words"}}
	if groups.CourseReason(r) == "" {
		t.Fatal("the rule does not take the book, so the test shows nothing")
	}
	r.NoCourse = true
	if why := groups.CourseReason(r); why != "" {
		t.Errorf("exempted, but %q", why)
	}
}

func TestExemptStudy(t *testing.T) {
	setup := func(rows string) *candData { return &candData{hand: exemptHand(t, rows)} }
	row := func(n int64) *isbnRow { return &isbnRow{isbn: n} }
	hold := func(g *gRec, study string, rows ...*isbnRow) *gRec {
		g.study = study
		for _, r := range rows {
			g.isbns, g.isbnSet[r.isbn] = append(g.isbns, r), r
		}
		g.edCount = len(rows)
		return g
	}
	const list = "exempt\tOL1W\tstudy\twhy; source: x"
	for _, c := range []struct {
		name          string
		study         [2]string // of the work and of the record that joined it
		title         string    // of the record that joined it
		work          [2]uint32
		kept          bool
		isbns, leaves int
	}{
		{"not listed: the same title takes the work along", [2]string{"", "s"}, "Iliad", [2]uint32{7, 8}, false, 2, 1},
		{"listed: a marked record of the same title stays in it", [2]string{"", "s"}, "Iliad", [2]uint32{1, 8}, true, 2, 0},
		{"listed: a marked record of another title is taken out", [2]string{"", "s"}, "Homer's Iliad", [2]uint32{1, 8}, true, 1, 1},
		{"a listed record joined a marked work", [2]string{"s", ""}, "Iliad", [2]uint32{7, 1}, true, 2, 0},
		{"nothing listed joined a marked work", [2]string{"s", ""}, "Iliad", [2]uint32{7, 8}, false, 2, 1},
	} {
		d := setup(list)
		g := hold(repGroup(d, c.work[0], "Iliad", 1), c.study[0], row(1))
		w := hold(repGroup(d, c.work[1], c.title, 1), c.study[1], row(2))
		mergeInto(d, g, w, false)
		kept, gone, _ := takeStudies(d, []*gRec{g})
		if (len(kept) == 1) != c.kept || len(gone) != c.leaves || len(g.isbns) != c.isbns {
			t.Errorf("%s: kept %d, gone %d, isbns %d", c.name, len(kept), len(gone), len(g.isbns))
		}
	}
}

func TestHandISBNs(t *testing.T) {
	const a, b, other = 9781472518385, 9781472518392, 9781472571380
	list := "isbn\t9781472518385\tOL1W\twhy; source: x\nisbn\t9781472518392\tOL1W\twhy; source: x"
	run := func(rows string, heldBy int64, target uint32) (*gRec, *gRec, int) {
		d := &candData{hand: exemptHand(t, rows)}
		play, essays, third := repGroup(d, target, "Hamlet", 1), repGroup(d, 2, "Hamlet", 2), repGroup(d, 3, "Another", 3)
		for _, n := range []int64{a, b, other} {
			r := &isbnRow{isbn: n, lang: 1, year: 2016}
			essays.isbns, essays.isbnSet[n] = append(essays.isbns, r), r
		}
		if heldBy != 0 {
			r := &isbnRow{isbn: heldBy}
			third.isbns, third.isbnSet[heldBy] = append(third.isbns, r), r
		}
		n, _ := handISBNs(d, []*gRec{essays}, []*gRec{play, third})
		return play, third, n
	}
	play, _, n := run(list, 0, 1)
	if n != 2 || len(play.isbns) != 2 || play.isbnSet[other] != nil || play.isbnSet[a] == nil || play.isbnSet[b] == nil || play.langs != 1 {
		t.Errorf("%d given, the play holds %d", n, len(play.isbns))
	}
	if play, third, n := run(list, a, 1); n != 1 || play.isbnSet[a] != nil || len(third.isbns) != 1 {
		t.Error("an ISBN was taken from a book that stays")
	}
	if _, _, n := run(list, 0, 9); n != 0 {
		t.Error("the work is not in the file, yet an ISBN was given")
	}
	if _, _, n := run("", 0, 1); n != 0 {
		t.Error("nothing listed, yet an ISBN was given")
	}
	// while the record stays, nothing is given: the build passes only what left
	if !strings.Contains(workOverridesTSV, "isbn\t9781472518385\tOL9170454W") {
		t.Error("the Arden Hamlet is not listed")
	}
}
