package build

import (
	"strings"
	"testing"

	"github.com/Aiteta/book-search/builder/internal/rules/firstyear"
)

// TestFixDisplayTitle (fix round 3): junk descriptors and junk work titles.
func TestFixDisplayTitle(t *testing.T) {
	rep := func(n int, s string) []string { return strings.Split(strings.Repeat(s+"\x00", n), "\x00")[:n] }
	cases := []struct {
		cur    string
		titles []string
		want   string
	}{
		{"Flyte [UNABRIDGED CD] (Audiobook) (Book 2, The Septimus Heap series)", append(rep(20, "Flyte"), "Flyte (Septimus Heap, Book 2)"), "Flyte"},
		{"The Adventures of Sherlock Holmes [12 stories]", rep(30, "Adventures of Sherlock Holmes"), "The Adventures of Sherlock Holmes"},
		{"The One Thing: The Suprisingly Simple Truth Behind Extraordinary Results [Jul 04, 2013] Keller, Gary and Papasan, Jay", rep(5, "The One Thing"), "The One Thing: The Suprisingly Simple Truth Behind Extraordinary Results"},
		{"Death at La Fenice (Unabridged Audio Tape)", rep(17, "Death at La Fenice"), "Death at La Fenice"},
		{"The Lincoln Lawyer (Mickey Haller #1)", rep(26, "The Lincoln Lawyer"), "The Lincoln Lawyer"},
		// unchanged: the title is the editions' own
		{"Dune", rep(100, "Dune"), ""},
		{"The hidden kingdom [graphic novel]", rep(4, "Wings of fire"), ""},
		{"Big Nate Genius Mode", rep(3, "Big Nate"), ""},
		{"Le roman du masque de fer", append(rep(166, "Man in the Iron Mask"), "Le roman du masque de fer"), ""},
	}
	for _, c := range cases {
		got := fixDisplayTitle(c.cur, c.titles)
		if got != c.want {
			t.Errorf("%q: got %q, want %q", c.cur, got, c.want)
		}
	}
	// the Bible: 1 of 4,907 editions carries the work title, 1,220 "(The) Holy Bible"
	bible := append(append(rep(701, "The Holy Bible"), rep(519, "Holy bible")...), rep(104, "Good News Bible")...)
	for i := 0; i < 3582; i++ {
		bible = append(bible, "Bible edition "+strings.Repeat("x", i%300))
	}
	if got := fixDisplayTitle("The Devotional Bible for Dads", append(bible, "The Devotional Bible for Dads")); got != "The Holy Bible" {
		t.Errorf("Bible: got %q", got)
	}
}

func TestArticleOnly(t *testing.T) {
	for _, s := range []string{"The", "Le", "L'", "les"} {
		if !articleOnly(s) {
			t.Errorf("%q should be article-only", s)
		}
	}
	for _, s := range []string{"Le crime de l'Orient-Express", "The Iliad", "It"} {
		if articleOnly(s) {
			t.Errorf("%q is not article-only", s)
		}
	}
}

func TestDescSub(t *testing.T) {
	for _, s := range []string{"a brief history of humankind", "or the modern prometheus", "the graphic novel", "special edition",
		"and the secret sharer", "and other stories", "reclams rote reihe fremdsprachentexte", "der tragodie erster teil",
		"t 1 5 chapitres bonus", "1857 1861 1866 suivi de mon coeur mis a nu"} {
		if !descSubRe.MatchString(s) {
			t.Errorf("%q should be descriptive", s)
		}
	}
	for _, s := range []string{"fetch 22", "a tale of two kitties", "lord of the fleas", "apprentice", "grime and punishment",
		"for whom the ball rolls", "twenty thousand fleas under the sea", "big jim begins", "the scarlet shedder", "the getaway"} {
		if descSubRe.MatchString(s) {
			t.Errorf("%q names a book", s)
		}
	}
}

// TestWholePagesTomeShare: long editions count only for a book sold in tomes.
func TestWholePagesTomeShare(t *testing.T) {
	d := &candData{authors: map[uint32]*authorRec{1: {hasBorn: true, born: 1812}}}
	g := &gRec{listed: []uint32{1}, pages: 100}
	var pages []int
	for i := 0; i < 1000; i++ {
		pages = append(pages, 100)
	}
	for i := 0; i < 60; i++ {
		pages = append(pages, 208) // large print and collected editions
	}
	if p, _ := wholePages(d, g, pages, 8, map[string]int{"1": 1, "2": 2, "10": 1}); p != 0 {
		t.Errorf("A Christmas Carol (tome 1 once): got %d pages, want no change", p)
	}
	if p, _ := wholePages(d, g, pages, 28, map[string]int{"1": 28}); p != 0 {
		t.Errorf("The Communist Manifesto (only Band 1 of collected works): got %d pages, want no change", p)
	}
	if p, _ := wholePages(d, g, pages, 300, map[string]int{"1": 116, "2": 75, "3": 72}); p != 208 {
		t.Errorf("a book sold in tomes: got %d, want 208", p)
	}
}

// TestLifetimeLoneYear (fix round 3): a lone record within the author's life beats posthumous
// supported years (The Fall of the House of Usher 1839; Poe died 1849).
func TestLifetimeLoneYear(t *testing.T) {
	in := firstyear.Input{Born: 1809, HasBorn: true, Died: 1849, HasDied: true,
		Editions: []firstyear.Edition{{Year: 1839, TitleMatch: true}, {Year: 1900, Source: true, Scan: true, TitleMatch: true},
			{Year: 1919, Source: true, Scan: true, TitleMatch: true}, {Year: 1928, Source: true, Scan: true, TitleMatch: true},
			{Year: 1928, Source: true, Scan: true, TitleMatch: true}}}
	if y, _ := firstyear.Year(in, 2026); y != 1839 {
		t.Errorf("Usher: got %d, want 1839", y)
	}
	// the guard still holds while the author lived on (Doctor Zhivago 1940 against 1957, Pasternak died 1960)
	in = firstyear.Input{Born: 1890, HasBorn: true, Died: 1960, HasDied: true,
		Editions: []firstyear.Edition{{Year: 1940, TitleMatch: true, Source: true, Scan: true}, {Year: 1957, Source: true, ISBN: false, TitleMatch: true},
			{Year: 1958, Source: true, TitleMatch: true}, {Year: 1958, Source: true, TitleMatch: true}}}
	if y, _ := firstyear.Year(in, 2026); y != 1957 {
		t.Errorf("Zhivago: got %d, want 1957", y)
	}
}

func TestTomeNum(t *testing.T) {
	for in, want := range map[string]string{"Les Misérables, tome II": "2", "War and Peace, Volume 1": "1", "Le Comte de Monte-Cristo [3/4]": "3",
		"Anna Karénine, tome deuxième": "2", "Book 2": ""} {
		m := tomeMarkRe.FindStringSubmatch(in)
		got := ""
		if m != nil {
			got = tomeNum(m)
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// TestGenericHead (fix round 3, restart): a collection named by its form, not a book of its own.
func TestGenericHead(t *testing.T) {
	for _, s := range []string{"Works", "Seven Plays", "Three Screenplays", "The Comedies. Volume II", "Asimov Chronicles. Volume Three",
		"Stories from Shakespeare", "Norton Shakespeare - Histories", "Novels", "The Complete Works"} {
		if !genericHeadRe.MatchString(s) {
			t.Errorf("%q should be a generic collection head", s)
		}
	}
	for _, s := range []string{"The Forsyte Saga", "Dead Man's Mirror", "Wildflowers", "Love & Friendship", "Shooting Stars", "A Little Fate"} {
		if genericHeadRe.MatchString(s) {
			t.Errorf("%q is a book of its own", s)
		}
	}
}

func TestBareSlashList(t *testing.T) {
	if !bareSlashList("Shadow and Bone/Siege and Storm/Ruin and Rising") {
		t.Error("Grisha trilogy should be a list")
	}
	for _, s := range []string{"11/22/63", "Borderlands/La Frontera", "Magic Kingdom For Sale/Sold!", "Animal Farm / Nineteen Eighty-Four"} {
		if bareSlashList(s) {
			t.Errorf("%q is not a bare-slash list", s)
		}
	}
}

func TestBracketTome(t *testing.T) {
	m := bracketTomeRe.FindStringSubmatch("It [1/2]")
	if m == nil || m[1] != "It" || m[2] != "1" || m[3] != "2" {
		t.Errorf("It [1/2]: %v", m)
	}
	if bracketTomeRe.MatchString("History of England from the Accession of James II. [5/?]") {
		t.Error("[5/?] is no tome count")
	}
}

// TestWholePagesModernAuthor: the long-edition rule needs a classic author (born before 1900).
func TestWholePagesModernAuthor(t *testing.T) {
	d := &candData{authors: map[uint32]*authorRec{1: {hasBorn: true, born: 1947}}}
	g := &gRec{listed: []uint32{1}, pages: 500}
	var pages []int
	for i := 0; i < 100; i++ {
		pages = append(pages, 500)
	}
	for i := 0; i < 20; i++ {
		pages = append(pages, 1100)
	}
	if p, _ := wholePages(d, g, pages, 300, map[string]int{"1": 116, "2": 75}); p != 0 {
		t.Errorf("modern author: got %d, want no change", p)
	}
}

func TestNumKey(t *testing.T) {
	for in, want := range map[string]string{"nineteen eighty four": "1984", "1984": "1984", "the twenty one balloons": "the 21 balloons",
		"one hundred years of solitude": "1 hundred years of solitude", "catch twenty two": "catch 22", "dune": "dune"} {
		if got := numKey(in); got != want {
			t.Errorf("numKey(%q) = %q, want %q", in, got, want)
		}
	}
	if !similarTitles("nineteen eighty four", "1984") {
		t.Error("Nineteen Eighty-Four should be 1984")
	}
	if similarTitles("nineteen eighty four", "1985") {
		t.Error("1985 is another book")
	}
}
