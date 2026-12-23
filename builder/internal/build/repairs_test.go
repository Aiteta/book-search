package build

import (
	"testing"

	"github.com/Aiteta/book-search/builder/internal/genre"
)

// one group with one member record.
func repGroup(d *candData, work uint32, title string, author uint32, eds ...*edRec) *gRec {
	d.ws = append(d.ws, &wRec{work: work, title: title, eds: eds, authors: []uint32{author}})
	i := int32(len(d.ws) - 1)
	return &gRec{canon: i, members: []int32{i}, ol: work, title: title, dTitle: title, authors: []uint32{author}, listed: []uint32{author},
		isbnSet: map[int64]*isbnRow{}, pos: int(i) + 1}
}

func TestComicSubject(t *testing.T) {
	d := &candData{}
	mk := func(subj ...string) *gRec {
		var eds []*edRec
		for i := 0; i < 12; i++ {
			eds = append(eds, &edRec{title: "Thomas Jefferson"})
		}
		g := repGroup(d, 1, "Thomas Jefferson", 1, eds...)
		d.ws[g.canon].subjects = subj
		g.form, g.fiction = "graphic", "nonfiction"
		return g
	}
	for _, c := range []struct {
		subj         []string
		exact, stays bool
	}{
		{[]string{"Presidents\x1fGraphic novels"}, true, true},
		{[]string{"Presidents\x1fGraphic novels"}, false, false},
		{[]string{"Comics & graphic novels, adaptations", "Comic books, strips"}, true, false}, // Sapiens
	} {
		g := mk(c.subj...)
		clearGraphicForm(d, []*gRec{g}, c.exact)
		if (g.form == "graphic") != c.stays {
			t.Errorf("%v exact %v: form %q", c.subj, c.exact, g.form)
		}
	}
}

func TestStudentEditions(t *testing.T) {
	run := func(on bool, bookFic, bookDrop, title string, author uint32, nEds int, joins bool) (first, last string) {
		d := &candData{}
		book := repGroup(d, 1, "Heart of Darkness", 1)
		book.fiction, book.drop = bookFic, bookDrop
		var eds []*edRec
		for i := 0; i < nEds; i++ {
			eds = append(eds, &edRec{title: title})
		}
		se := repGroup(d, 2, title, author, eds...)
		se.drop = "school"
		s := &studentEditions{on: on, kept: map[string]*gRec{}}
		s.look(d, book)
		s.look(d, se)
		first = se.drop
		final := []*gRec{book, se}
		if joins && se.drop == "" {
			mergeInto(d, book, se, false)
			se.mergedTo = book
			final = final[:1]
		}
		kept, gone, _ := s.close(final)
		if len(kept)+len(gone) != len(final) {
			t.Error("a record got lost")
		}
		return first, se.drop
	}
	title := "Heart of Darkness Student Edition"
	for _, c := range []struct {
		on              bool
		fic, drop, t    string
		author          uint32
		eds             int
		joins           bool
		inM7, afterward string
	}{
		{true, "fiction", "", title, 1, 1, true, "", "same_book"},
		{true, "fiction", "", title, 1, 1, false, "", "school"}, // joined nothing: out after all
		{false, "fiction", "", title, 1, 1, true, "school", "school"},
		{true, "nonfiction", "", title, 1, 1, true, "school", "school"},
		{true, "fiction", "guide", title, 1, 1, true, "school", "school"}, // the book itself is gone
		{true, "fiction", "", title, 9, 1, true, "school", "school"},      // another author
		{true, "fiction", "", title, 1, 3, true, "school", "school"},
		{true, "fiction", "", "Heart of Darkness Teacher Edition", 1, 1, true, "school", "school"},
	} {
		if a, b := run(c.on, c.fic, c.drop, c.t, c.author, c.eds, c.joins); a != c.inM7 || b != c.afterward {
			t.Errorf("%+v: got %q then %q", c, a, b)
		}
	}
}

func TestHandDrops(t *testing.T) {
	d := &candData{}
	a, b := repGroup(d, 5, "Campbell biologie", 1), repGroup(d, 6, "Biology", 1)
	b.members = append(b.members, a.canon) // the listed record is a member of a bigger book
	c := &gRec{canon: -1, bnfOnly: true, ark: "ark:/12148/x"}
	n := handDrops([]*gRec{a, b, c}, map[string]string{"OL5W": "textbook", "ark:/12148/x": "copycat"})
	if n != 2 || a.drop != "" || a.textbook == "" || b.textbook != "" || b.drop != "" || c.drop != "copycat" {
		t.Errorf("%d: %q %q %q", n, a.drop, b.drop, c.drop)
	}
}

func TestNotTextbook(t *testing.T) {
	ov, err := parseWorkOverrides(workOverridesTSV)
	if err != nil {
		t.Fatal(err)
	}
	for rules, want := range map[string]bool{"default": true, "default,-textbook_fixed": false} {
		on, _ := ParseRules(rules)
		d := &candData{}
		d.hand = readHandLists(overridesOn(&Config{Rules: on}, ov))
		if got := d.hand.isListed(d, repGroup(d, 266290, "Options as a Strategic Investment", 1), d.hand.notTextbook); got != want {
			t.Errorf("%s: %v", rules, got)
		}
		if d.hand.isListed(d, repGroup(d, 266291, "Another", 1), d.hand.notTextbook) {
			t.Error("a work that is not listed")
		}
	}
}

// TestReleaseISBNs: Annie Ernaux under Harrison's.
func TestReleaseISBNs(t *testing.T) {
	d := &candData{authors: map[uint32]*authorRec{1: {name: "Tinsley R. Harrison"}, 2: {name: "Annie Ernaux"}, 3: {name: "Jean Harrison"}, 4: {name: "Somebody Else"}}}
	ed := func(id uint32, title string, lang uint8, isbn int64, a ...uint32) *edRec {
		return &edRec{id: id, title: title, lang: lang, isbns: []int64{isbn}, authors: a}
	}
	book := repGroup(d, 10, "Principles of internal medicine", 1,
		ed(1, "Harrison's Principles of Internal Medicine", 1, 101, 1),
		ed(2, "Use of Photography", 1, 102, 2, 4),
		ed(3, "L'usage de la photo", 2, 103, 2),
		ed(4, "Médecine interne", 2, 104, 3),                 // shares a surname
		ed(5, "Study guide to internal medicine", 1, 105, 4), // shares words
		ed(6, "The West", 1, 106, 4),                         // no book of its own is kept
		ed(7, "Happening", 1, 107, 2),                        // same author, neither the title nor a translation
		ed(8, "Use of Photography", 1, 108, 2))               // another kept book holds this ISBN
	book.bnfAdded = []*bnfEd{{title: "L'usage de la photo", author: "Annie Ernaux", isbns: []int64{109}}, {title: "Les années", author: "Annie Ernaux", isbns: []int64{110}}}
	d.ws[book.canon].authors = []uint32{1, 2, 4} // the record lists the authors of its misfiled editions too
	own, other := repGroup(d, 11, "The Use of Photography", 2), repGroup(d, 12, "Other", 4)
	namesake := repGroup(d, 13, "The Use of Photography", 4)
	other.isbns = []*isbnRow{{isbn: 108}}
	n, ex := releaseISBNs(d, []*gRec{book}, []*gRec{namesake, own, other})
	got := map[int64]bool{}
	for _, r := range own.isbns {
		got[r.isbn] = true
	}
	if n != 3 || len(ex) != 3 || !got[102] || !got[103] || !got[109] || len(namesake.isbns) != 0 || len(other.isbns) != 1 {
		t.Errorf("%d moved: %v %v", n, got, ex)
	}
	if own.langs != 3 {
		t.Errorf("langs %d", own.langs)
	}
}

// TestGenreOverridesSwitch: the eight rows that go with the wider story rule leave with it.
func TestGenreOverridesSwitch(t *testing.T) {
	all, err := genre.Overrides(func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	none, err := genre.Overrides(func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(none)+8 || all[41078] == nil || none[41078] != nil || none[15202030] == nil {
		t.Errorf("%d rows, %d without the rule", len(all), len(none))
	}
}
