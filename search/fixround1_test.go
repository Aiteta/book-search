package search

// Fix round 1 (round-4 review): author names, the exact-title bonus against
// popularity, and "&" typed as "and". Real-file tests use the 256 MB file
// (index256) and skip without it.

import (
	"context"
	"reflect"
	"testing"
)

func firstKey(t *testing.T, ix *Index, q string) (Work, *Result) {
	t.Helper()
	r, err := ix.Search(context.Background(), q, Options{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Works) == 0 {
		t.Fatalf("%q: no results", q)
	}
	return r.Works[0], r
}

// Typing an author's full name shows that author's books first, not books
// titled with the name (biographies, studies).
func TestAuthorFullName(t *testing.T) {
	ix := index256(t)
	for _, c := range []struct{ q, key string }{
		{"stephen king", "/works/OL81613W"},      // It, not Rocky Wood's "Stephen King"
		{"victor hugo", "/works/OL1063588W"},     // Les Misérables
		{"jane austen", "/works/OL66554W"},       // Pride and Prejudice
		{"j.r.r. tolkien", "/works/OL27482W"},    // The Hobbit
		{"toni morrison", "/works/OL50548W"},     // Beloved
		{"anne frank", "/works/OL266178W"},       // The Diary of a Young Girl
		{"colleen hoover", "/works/OL18020194W"}, // unchanged: It Ends With Us
	} {
		w, _ := firstKey(t, ix, c.q)
		if w.Key != c.key {
			t.Errorf("%q: first %s %q by %v, want %s", c.q, w.Key, w.Title, w.Authors, c.key)
		}
		if w.Match.Author != "exact" {
			t.Errorf("%q: match.author = %q, want exact", c.q, w.Match.Author)
		}
	}
	// While the surname is being typed, the author's books are already on top.
	if w, _ := firstKey(t, ix, "stephen kin"); w.Key != "/works/OL81613W" {
		t.Errorf("stephen kin: first %q by %v", w.Title, w.Authors)
	}
}

// The exact-title bonus no longer lets a far less popular exact title (box
// set, poster annual, a play) beat the book whose title starts with the
// typed words.
func TestExactTitleVsPopularity(t *testing.T) {
	ix := index256(t)
	const ps = "/works/OL82563W" // Harry Potter and the Philosopher's Stone, rank 1
	for _, c := range []struct{ q, key string }{
		{"har", ps}, {"harry p", ps}, {"harry pot", ps}, {"harry potter", ps}, {"harry potter ", ps},
		{"harry poter", ps}, // typo: was the box set, Turtledove's Powerless, the poster annual, then PS
		{"harry potter rowling", ps},
		// Controls: an exact title still wins when it is the popular one.
		{"dune", "/works/OL893414W"},
		{"pride and prejudice", "/works/OL66554W"},
		{"it ends with us", "/works/OL18020194W"},
	} {
		if w, _ := firstKey(t, ix, c.q); w.Key != c.key {
			t.Errorf("%q: first %s %q (rank %d), want %s", c.q, w.Key, w.Title, w.Rank, c.key)
		}
	}
	// The diary comes before the Goodrich & Hackett play that has exactly this
	// title, and the play comes second (cautious default, round 5; the owner may
	// decide otherwise). Rule diary; without it the play is first. The order does
	// not hang on the exact ranks: TestDiaryBeforePlay.
	if !ix.rules.Diary {
		return
	}
	for _, q := range []string{"the diary of anne frank", "The Diary of Anne Frank ", "diary of anne frank"} {
		r, err := ix.Search(context.Background(), q, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Works) < 2 || r.Works[0].Key != "/works/OL266178W" || r.Works[1].Key != "/works/OL5259772W" {
			t.Errorf("%q: want the diary, then the play; got %d works, first %+v", q, len(r.Works), r.Works[:min(2, len(r.Works))])
		}
	}
}

// "&" titles typed with "and" are found in the exact stage (no wasted online
// call through the partial stage).
func TestAmpersandAsAnd(t *testing.T) {
	ix := index256(t)
	for _, c := range []struct{ q, key string }{
		{"angels and demons brown", "/works/OL76833W"},
		{"angels and demons", "/works/OL76833W"},
		{"noughts and crosses blackman", "/works/OL4126109W"},
		{"the city and the city mieville", "/works/OL19341943W"},
		{"fire and blood martin", "/works/OL18016709W"},
		{"the mirror and the light mantel", "/works/OL20665410W"},
	} {
		w, r := firstKey(t, ix, c.q)
		if w.Key != c.key || r.Stage != "exact" {
			t.Errorf("%q: first %s %q, stage %s; want %s, exact", c.q, w.Key, w.Title, r.Stage, c.key)
		}
	}
}

func TestAuthorFitUnit(t *testing.T) {
	cases := []struct {
		q             []string
		lastDone      bool
		authors       []string
		exact, starts bool
	}{
		{[]string{"stephen", "king"}, false, []string{"Stephen King"}, true, true},
		{[]string{"stephen", "ki"}, false, []string{"Stephen King"}, false, true},
		{[]string{"stephen", "ki"}, true, []string{"Stephen King"}, false, false}, // "ki" is finished
		{[]string{"king"}, false, []string{"Stephen King"}, false, false},         // the surname alone is not enough
		{[]string{"jrr", "tolkien"}, false, []string{"J. R. R. Tolkien"}, true, true},
		{[]string{"j", "r", "r", "tolkien"}, false, []string{"Tolkien, J. R. R."}, true, true},
		{[]string{"ursula", "le", "guin"}, false, []string{"Ursula K. Le Guin"}, true, true},
		{[]string{"king", "stephen"}, false, []string{"Stephen King"}, false, false},
		{[]string{"stephen", "king"}, false, []string{"A", "B", "C", "Stephen King"}, false, false}, // 4th author is not shown
		{[]string{"stephen", "kng"}, false, []string{"Stephen King"}, false, false},                 // no typos
	}
	for _, c := range cases {
		f := authorFit(c.q, c.lastDone, c.authors)
		if f.exact != c.exact || f.starts != c.starts {
			t.Errorf("authorFit(%v, %v, %v) = exact %v starts %v, want %v %v", c.q, c.lastDone, c.authors, f.exact, f.starts, c.exact, c.starts)
		}
	}
}

func TestAmpAlts(t *testing.T) {
	got := ampAlts("Angels & Demons", []string{"Les Misérables", "Marley & Me"})
	want := []string{"Angels and Demons", "Angels et Demons", "Marley and Me", "Marley et Me"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ampAlts = %q, want %q", got, want)
	}
	if ampAlts("Dune", nil) != nil {
		t.Error("no & → no variants")
	}
}

func TestDemoteExact(t *testing.T) {
	old := ExactRatio
	defer func() { ExactRatio = old }()
	ExactRatio = 10
	mk := func(id int64, score float64, exact, starts bool, words, typos int) *Work {
		return &Work{id: id, Score: score, titleExact: exact, startsLike: starts || exact, Match: Match{Words: words, Typos: typos}}
	}
	boxSet := mk(982, 1059.53, true, true, 2, 0)
	ps := mk(1, 1051.43, false, true, 2, 0)
	near := mk(5, 1060, true, true, 2, 0)     // within 10x of the most popular: keeps the bonus
	fewer := mk(3000, 1040, true, true, 2, 1) // one typo more than ps: still compared (ps has fewer)
	other := mk(50000, 940, true, true, 2, 1)
	demoteExact([]*Work{boxSet, ps, near, fewer, other})
	if boxSet.Score != 1034.53 || near.Score != 1060 || fewer.Score != 1015 || ps.Score != 1051.43 {
		t.Errorf("scores: box set %v, near %v, typo %v, ps %v", boxSet.Score, near.Score, fewer.Score, ps.Score)
	}
	// A more popular work that matched fewer words does not count.
	a := mk(1, 900, false, true, 1, 0)
	b := mk(5000, 1040, true, true, 2, 0)
	demoteExact([]*Work{a, b})
	if b.Score != 1040 {
		t.Errorf("fewer words must not demote: %v", b.Score)
	}
}
