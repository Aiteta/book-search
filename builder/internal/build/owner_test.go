package build

import (
	"testing"

	"github.com/Aiteta/book-search/builder/internal/rules/groups"
)

func TestOwnerSwitches(t *testing.T) {
	defer func(o string) { groups.Course = o }(groups.Course)
	for _, r := range []string{"lang_a", "study_a", "lang_a,lang_b", "study_a,study_b"} {
		if _, err := ParseRules("default," + r); err == nil {
			t.Errorf("%s: no error", r)
		}
	}
	for rules, want := range map[string]string{"default": "b", "default,-lang_b,-study_b": "", "default,-lang_b,lang_a": "a"} {
		on, err := ParseRules(rules)
		if err != nil {
			t.Fatal(err)
		}
		c := &Config{Rules: on}
		setOwnerRules(c)
		if groups.Course != want {
			t.Errorf("%s: language version %q, want %q", rules, groups.Course, want)
		}
		if want := rules != "default,-lang_b,-study_b"; c.on("study_a") || c.on("study_b") != want {
			t.Errorf("%s: study_a %v, study_b %v, want only study_b to be %v", rules, c.on("study_a"), c.on("study_b"), want)
		}
	}
}

// A marked study book leaves with its ISBNs; what M11 joined to a novel under another title is taken out again.
func TestStudiesLeaveLate(t *testing.T) {
	row := func(n int64) *isbnRow { return &isbnRow{isbn: n} }
	mk := func(title, study string, rows ...*isbnRow) *gRec {
		g := &gRec{study: study, dTitle: title, isbns: rows, edCount: len(rows), isbnSet: map[int64]*isbnRow{}}
		for _, r := range rows {
			g.isbnSet[r.isbn] = r
		}
		return g
	}
	a, b, c := row(1), row(2), row(3)
	novel := mk("The Road", "", a, b)
	in := mk("Cormac McCarthy's The road", "series", b)
	novel.mergedIn = []*gRec{in}
	novel.edCount = 2
	alone := mk("William Golding's Lord of the flies", "possessive", c)
	kept, gone, st := takeStudies(&candData{}, []*gRec{novel, alone})
	if len(kept) != 1 || kept[0] != novel || len(gone) != 2 || st["dropped"] != 1 {
		t.Fatalf("kept %d gone %d %v", len(kept), len(gone), st)
	}
	if len(novel.isbns) != 1 || novel.isbns[0] != a || novel.edCount != 1 || novel.isbnSet[2] != nil {
		t.Errorf("the novel holds %d isbns, %d editions", len(novel.isbns), novel.edCount)
	}
	k2, g2, _ := takeStudies(&candData{}, []*gRec{mk("The Road", "", a)})
	if len(k2) != 1 || len(g2) != 0 {
		t.Error("nothing marked, yet something left")
	}
}
