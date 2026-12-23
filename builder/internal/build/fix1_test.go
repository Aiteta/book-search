package build

import "testing"

// Fix round 1, problem 12: non-books by title; a title that is only the phrase is a book.
func TestNonBook(t *testing.T) {
	d := &candData{}
	cases := []struct {
		title, sub string
		drop       bool
	}{
		{"Pride and Prejudice", "Music from the Motion Picture Soundtrack", true},
		{"Harry Potter poster annual 2008", "", true},
		{"Onyx", "Lined Journal with elastic band", true},
		{"Fashion Sketchbook with Figure Templates 200 Pages", "", true},
		{"Songbook", "", false},    // Nick Hornby
		{"Sheet Music", "", false}, // a book about marriage
		{"The Blank Book", "", false},
		{"Onyx", "", false},
		{"The Notebook", "", false},
		{"Bullet Journal Method", "", false},
		{"My Little House Songbook", "", false}, // a golden "keep" row (GR070)
	}
	for _, c := range cases {
		g := &gRec{title: c.title, sub: c.sub}
		if got := nonBook(d, g) != ""; got != c.drop {
			t.Errorf("nonBook(%q, %q) = %v (%q), want %v", c.title, c.sub, got, nonBook(d, g), c.drop)
		}
	}
}

// Fix round 1, problem 6: a knock-off by "Tiffany Clear" is not by James Clear.
func TestSameName(t *testing.T) {
	d := &candData{authors: map[uint32]*authorRec{
		1: {name: "James Clear"}, 2: {name: "Tiffany Clear"}, 3: {name: "J. Clear"}, 4: {name: "Clear"},
		5: {name: "Harper Lee"}, 6: {name: "Stan Lee"},
	}}
	g := func(a uint32) *gRec { return &gRec{authors: []uint32{a}} }
	cases := []struct {
		a, b uint32
		same bool
	}{{1, 2, false}, {1, 3, true}, {1, 4, true}, {5, 6, false}, {1, 1, true}}
	for _, c := range cases {
		if got := sameName(d, g(c.a), g(c.b)); got != c.same {
			t.Errorf("sameName(%d, %d) = %v, want %v", c.a, c.b, got, c.same)
		}
	}
}

// Fix round 1, problems 8 and 9: titles that cannot be a single French title or a whole book.
func TestFix1Patterns(t *testing.T) {
	for s, want := range map[string]bool{
		"Annapurna, first conquest of an 8000-meter peak": true,
		"Triste tigre":                      false,
		"Ne tirez pas sur l'oiseau moqueur": false,
		"L'évangile du Nouveau Monde":       false,
	} {
		if got := englishWords(s); got != want {
			t.Errorf("englishWords(%q) = %v", s, got)
		}
	}
	for s, want := range map[string]bool{
		"Animal Farm / Nineteen Eighty-Four": true,
		"Of Mice and Men & Cannery Row":      true,
		"Of Mice and Men":                    false,
		"Pride and Prejudice":                false,
	} {
		if got := listTitleRe.MatchString(s); got != want {
			t.Errorf("listTitleRe(%q) = %v", s, got)
		}
	}
	for s, want := range map[string]bool{
		"Spooksville - Night of the vampire": true,
		"Tales from the Pizzaplex #4":        true,
		"Les Misérables":                     false,
		"The Green Mile":                     false,
	} {
		if got := cutPartRe.MatchString(s); got != want {
			t.Errorf("cutPartRe(%q) = %v", s, got)
		}
	}
}

// Fix round 1: the French display title is not used when the titles differ only by volume numbers.
func TestNoDigits(t *testing.T) {
	for in, want := range map[string]string{"persepolis 1-4": "persepolis", "persepolis 1 4": "persepolis",
		"1984": "", "fahrenheit 451": "fahrenheit", "triste tigre": "triste tigre"} {
		if got := noDigits(in); got != want {
			t.Errorf("noDigits(%q) = %q, want %q", in, got, want)
		}
	}
}
