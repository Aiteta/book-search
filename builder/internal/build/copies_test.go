package build

import "testing"

// TestCopies: what copies_title does with books that name a famous book.
func TestCopies(t *testing.T) {
	run := func(rules string) []string {
		d := &candData{authors: map[uint32]*authorRec{1: {name: "Harper Lee"}, 2: {name: "Harold Bloom"}, 3: {name: "Some Scholar"},
			4: {name: "Neil Campbell"}, 5: {name: "Lisa Urry"}, 6: {name: "Barbara Kingsolver"}, 7: {name: "Anne Weale"}}}
		mk := func(a uint32, title, sub string, readers, pages int, fic string, genres ...string) *gRec {
			return &gRec{authors: []uint32{a}, listed: []uint32{a}, dTitle: title, dSub: sub, title: title, readersMax: readers, year: 1990, pages: pages, fiction: fic, genres: genres, genreSrc: 1}
		}
		lc := "Literary Criticism"
		all := []*gRec{
			mk(1, "To Kill a Mockingbird", "", 9000, 300, "fiction", "Classics"),
			mk(4, "Biology", "", 1000, 1200, "nonfiction", "Biology"),
			mk(7, "Now or Never", "", 900, 190, "fiction", "Romance"),
			mk(2, "Harper Lee's To Kill a Mockingbird", "", 5, 200, "nonfiction", lc),                     // 3 study-guide maker
			mk(3, "Harper Lee's To Kill a Mockingbird", "", 5, 90, "nonfiction", lc),                      // 4 short
			mk(3, "Harper Lee and To Kill a Mockingbird", "", 5, 400, "nonfiction", lc),                   // 5 title and author in the title
			mk(3, "Understanding To Kill a Mockingbird", "", 5, 230, "nonfiction", lc),                    // 6 guide word, novel
			mk(5, "Campbell Biology in Focus", "", 5, 1000, "nonfiction", "Biology"),                      // 7 another textbook
			mk(6, "High Tide in Tucson", "Essays from Now or Never", 5, 288, "nonfiction", "Essays"),      // 8 title in the subtitle
			mk(3, "A Guide for Using Now or Never in the Classroom", "", 5, 0, "nonfiction", "Education"), // 9 study aid
		}
		on, err := ParseRules(rules)
		if err != nil {
			t.Fatal(err)
		}
		copycatPass(&Config{RefCut: 100, Rules: on}, d, all)
		var out []string
		for _, g := range all[3:] {
			out = append(out, g.drop)
		}
		return out
	}
	x := "copycat"
	for rules, want := range map[string][]string{
		"copycat":              {x, x, x, x, x, x, x},
		"copycat,copies_title": {x, x, x, x, "", "", x},
	} {
		got := run(rules)
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%q case %d: got %q, want %q", rules, i+3, got[i], want[i])
			}
		}
	}
}
