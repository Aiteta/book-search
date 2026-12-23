package search

// Fix round 3 (round-4 review, iteration 3): a 1-letter word after a typo,
// the recent-book boost against the exact title or the original book, the
// surname alone, and display titles for series books. Real-file tests use
// the 256 MB file (index256) and skip without it.

import (
	"context"
	"strings"
	"testing"
)

func posOf(t *testing.T, ix *Index, q, key string) (int, *Result) {
	t.Helper()
	r, err := ix.Search(context.Background(), q, Options{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range r.Works {
		if w.Key == key {
			return i + 1, r
		}
	}
	return 0, r
}

// After a typo, typing the first letter of the next word keeps the book in
// the top 3 (stage B also runs without the 1-letter word).
func TestTypoThenLetter(t *testing.T) {
	ix := index256(t)
	for _, c := range []struct{ q, key string }{
		{"the grat g", "/works/OL468431W"},        // The Great Gatsby (was: not in the top 10)
		{"the grat ga", "/works/OL468431W"},       // already fine
		{"harry poter and t", "/works/OL82563W"},  // Philosopher's Stone (was: partial, Lincoln and his generals)
		{"harry poter and th", "/works/OL82563W"}, // already fine
		{"the left hnad o", "/works/OL59800W"},    // The Left Hand of Darkness (was: only The New Left)
	} {
		p, r := posOf(t, ix, c.q, c.key)
		if p == 0 || p > 3 {
			t.Errorf("%q: %s at %d, want top 3 (stage %s, partial %v)", c.q, c.key, p, r.Stage, r.Partial)
		}
		if r.Partial {
			t.Errorf("%q: partial (dropped %q)", c.q, r.Dropped)
		}
	}
}

// The recent-book boost no longer lifts a newer book above the exact title
// or the original book that matches as well.
func TestRecentBoostKeepsOriginal(t *testing.T) {
	ix := index256(t)
	for _, c := range []struct{ q, key string }{
		{"le mage d", "/works/OL27966102W"},          // Da Empoli's novel, not the 2026 comic
		{"le mage du kremlin", "/works/OL27966102W"}, // same
		{"wild", "/works/OL16142316W"},               // Wild (Strayed), not Wildfire (2023)
		{"boy", "/works/OL45887W"},                   // Boy (Dahl), not The Boyfriend (2024)
		{"we", "/works/OL10215W"},                    // We (Zamyatin), not Weyward (2023)
		{"choke", "/works/OL18940W"},                 // Choke (Palahniuk), not Chokehold (2024)
	} {
		if w, _ := firstKey(t, ix, c.q); w.Key != c.key {
			t.Errorf("%q: first %s %q (%d, rank %d), want %s", c.q, w.Key, w.Title, w.Year, w.Rank, c.key)
		}
	}
	// A recent book that ranks below the most popular book of the same title
	// anyway keeps its boost: Heir (Tahir, 2024) stays in the top 10.
	if p, _ := posOf(t, ix, "heir", "/works/OL37829080W"); p == 0 {
		t.Errorf("heir: Heir (2024) left the top 10")
	}
}

func TestUnboostRecent(t *testing.T) {
	m := Match{Words: 1}
	mk := func(id int64, title string, score float64, boosted, lit bool) *Work {
		return &Work{id: id, Title: title, Score: score, boosted: boosted, litExact: lit, titleExact: true, Match: m}
	}
	// "wild": Wild (exact as typed) vs Wildfire (exact only by completion, boosted).
	wild, wildfire := mk(1446, "Wild", 100, false, true), mk(1867, "Wildfire", 101, true, false)
	unboostRecent([]*Work{wild, wildfire}, 5)
	if wildfire.boosted || wildfire.Score != 96 {
		t.Errorf("wildfire: boosted %v score %v, want unboosted 96", wildfire.boosted, wildfire.Score)
	}
	// Same title: the most popular one is older; the newer one is above only by the boost.
	novel, comic := mk(38329, "Le mage du Kremlin", 100, false, true), mk(105085, "Le Mage du Kremlin", 102, true, true)
	unboostRecent([]*Work{novel, comic}, 5)
	if comic.boosted {
		t.Errorf("comic keeps its boost")
	}
	// Below the original even with the boost: keeps it.
	cass, tahir := mk(500, "The Heir", 110, false, true), mk(9000, "Heir", 104, true, true)
	unboostRecent([]*Work{cass, tahir}, 5)
	if !tahir.boosted || tahir.Score != 104 {
		t.Errorf("heir: boost removed although the book is below the original anyway")
	}
	// Above the other even without the boost (a better match): keeps it.
	a, b := mk(100, "Women", 90, false, true), mk(200, "The Women", 101, true, true)
	unboostRecent([]*Work{a, b}, 5)
	if !b.boosted {
		t.Errorf("women: boost removed although it wins without it")
	}
}

// The surname alone shows the author's popular books before a much less
// popular book titled with the surname, but a popular title stays first.
func TestSurnameAlone(t *testing.T) {
	ix := index256(t)
	for _, q := range []string{"tolkien", "orwell", "dickens", "camus", "hugo", "austen", "steinbeck", "hemingway"} {
		w, _ := firstKey(t, ix, q)
		if !hasKey(Tokens(strings.Join(w.Authors, " ")), q) {
			t.Errorf("%q: first %q by %v, want a book by the author", q, w.Title, w.Authors)
		}
	}
	for _, c := range []struct{ q, key string }{
		{"tolkien", "/works/OL27482W"},     // The Hobbit
		{"james", "/works/OL36506504W"},    // James (Everett, 2024), not Fifty Shades (E. L. James)
		{"hamilton", "/works/OL17762159W"}, // Hamilton (Miranda), not Mythology (Edith Hamilton)
		{"ende", "/works/OL49488W"},        // Ender's Game while typing, not Michael Ende
		{"rosen", "/works/OL804979W"},      // Rosencrantz & Guildenstern, not Michael Rosen
		{"rowling", "/works/OL82563W"},     // unchanged
	} {
		if w, _ := firstKey(t, ix, c.q); w.Key != c.key {
			t.Errorf("%q: first %s %q by %v, want %s", c.q, w.Key, w.Title, w.Authors, c.key)
		}
	}
	if w, _ := firstKey(t, ix, "tolkien"); w.Match.Author != "surname" {
		t.Errorf("tolkien: match.author %q, want surname", w.Match.Author)
	}
}

func TestIsSurnameOf(t *testing.T) {
	for _, c := range []struct {
		q       string
		authors []string
		want    bool
	}{
		{"tolkien", []string{"J.R.R. Tolkien"}, true},
		{"tolkien", []string{"Tolkien, J. R. R."}, true},
		{"orwell", []string{"George Orwell"}, true},
		{"george", []string{"George Orwell"}, false}, // first name
		{"homer", []string{"Homer"}, false},          // one-word name: not a surname
		{"eco", []string{"Umberto Eco"}, false},      // under minSurname letters
		{"king", []string{"A", "B", "C", "Stephen King"}, false},
	} {
		if got := isSurnameOf(c.q, c.authors); got != c.want {
			t.Errorf("isSurnameOf(%q, %v) = %v, want %v", c.q, c.authors, got, c.want)
		}
	}
}

func TestSetDisplayTitles(t *testing.T) {
	ws := []Work{
		{Title: "Dog Man"},
		{Title: "Dog Man", Subtitle: "A Tale of Two Kitties"},
		{Title: "DOG MAN:", Subtitle: "Fetch-22"},
		{Title: "Atomic Habits", Subtitle: "An Easy & Proven Way to Build Good Habits & Break Bad Ones"},
		{Title: "Twice", Subtitle: ""},
	}
	SetDisplayTitles(ws)
	want := []string{"Dog Man", "Dog Man: A Tale of Two Kitties", "DOG MAN: Fetch-22", "Atomic Habits", "Twice"}
	for i, w := range ws {
		if w.DisplayTitle != want[i] {
			t.Errorf("%d: %q, want %q", i, w.DisplayTitle, want[i])
		}
	}
}

// Series books with one title: the rows differ by display_title.
func TestDisplayTitleSeries(t *testing.T) {
	ix := index256(t)
	r, err := ix.Search(context.Background(), "dog man", Options{Limit: 8})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, w := range r.Works {
		if w.DisplayTitle == "" {
			t.Errorf("%s: empty display_title", w.Key)
		}
		if seen[w.DisplayTitle+"|"+strings.Join(w.Authors, ",")] {
			t.Errorf("two rows show %q by %v", w.DisplayTitle, w.Authors)
		}
		seen[w.DisplayTitle+"|"+strings.Join(w.Authors, ",")] = true
	}
}
