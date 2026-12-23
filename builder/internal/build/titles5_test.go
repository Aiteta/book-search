package build

import (
	"strings"
	"testing"

	"github.com/Aiteta/book-search/builder/internal/rules/display"
)

// shelf builds records for the tests: authors by name, editions as "title" x n in a language.
type shelf struct {
	d     *candData
	final []*gRec
	ids   map[string]uint32
}

func newShelf() *shelf {
	return &shelf{d: &candData{authors: map[uint32]*authorRec{}}, ids: map[string]uint32{}}
}

type eds struct {
	title string
	n     int
	lang  uint8
}

func (s *shelf) add(title string, year, readers int, authors string, es ...eds) *gRec {
	g := &gRec{canon: int32(len(s.d.ws)), members: []int32{int32(len(s.d.ws))}, dTitle: title, title: title, year: year, readersMax: readers, isbnSet: map[int64]*isbnRow{}}
	for _, a := range strings.Split(authors, "; ") {
		if s.ids[a] == 0 {
			s.ids[a] = uint32(len(s.ids) + 1)
			s.d.authors[s.ids[a]] = &authorRec{name: a}
		}
		g.authors = append(g.authors, s.ids[a])
	}
	w := &wRec{work: uint32(len(s.d.ws) + 1), title: title}
	for _, e := range es {
		for i := 0; i < e.n; i++ {
			w.eds = append(w.eds, &edRec{title: e.title, lang: e.lang})
		}
	}
	g.edCount = len(w.eds)
	g.dispLang = 1
	s.d.ws = append(s.d.ws, w)
	s.final = append(s.final, g)
	return g
}

func (g *gRec) alt(ts ...string) *gRec {
	for _, t := range ts {
		g.alts = append(g.alts, display.Alt{Title: t, Lang: 1})
	}
	return g
}

func rules(on ...string) *Config {
	c := &Config{Rules: map[string]bool{}}
	for _, x := range on {
		c.Rules[x] = true
	}
	return c
}

// TestTitleMergeProof: which thin records merge into the book that carries their title.
func TestTitleMergeProof(t *testing.T) {
	cases := []struct {
		name string
		make func(s *shelf) *gRec // returns the thin record
		want bool
	}{
		{"usual French title", func(s *shelf) *gRec {
			s.add("Never Lie", 2022, 1605, "Freida McFadden", eds{"Never Lie", 3, 1}, eds{"La Psy", 1, 2}).titleFR = "La Psy"
			return s.add("La Psy", 2024, 7, "Freida McFadden", eds{"La Psy", 1, 2})
		}, true},
		{"spelling", func(s *shelf) *gRec {
			s.add("Doctor Faustus", 1662, 190, "Christopher Marlowe", eds{"Doctor Faustus", 60, 1}, eds{"Dr. Faustus", 2, 1}).alt("Dr. Faustus")
			return s.add("Dr. Faustus", 1989, 10, "Christopher Marlowe", eds{"Dr. Faustus", 66, 1})
		}, true},
		{"old book, another translator, more than 100 editions", func(s *shelf) *gRec {
			s.add("Fathers and Sons", 1867, 178, "Ivan Turgenev", eds{"Fathers and Sons", 230, 1}, eds{"Fathers and Children", 29, 1}).alt("Fathers and Children")
			return s.add("Fathers and Children", 1901, 1, "Ivan Turgenev", eds{"Fathers and Children", 126, 1})
		}, true},
		{"Dead Souls and The Cloak", func(s *shelf) *gRec {
			s.add("Dead Souls", 1842, 400, "Nikolai Gogol", eds{"Dead Souls", 90, 1}, eds{"The Cloak", 6, 1}).alt("The Cloak")
			return s.add("The Cloak", 1842, 5, "Nikolai Gogol", eds{"The Cloak", 8, 1})
		}, false},
		{"Dead Souls and The Cloak, a tenth of the editions, but another original", func(s *shelf) *gRec {
			s.add("Dead Souls", 1842, 400, "Nikolai Gogol", eds{"Dead Souls", 50, 1}, eds{"The Cloak", 10, 1}).alt("The Cloak")
			for _, e := range s.d.ws[0].eds[:3] {
				e.trof = "Mertvye dushi"
			}
			s.d.ws[0].eds[55].trof = "Shinel'"
			return s.add("The Cloak", 1842, 5, "Nikolai Gogol", eds{"The Cloak", 8, 1})
		}, false},
		{"the same original in two spellings", func(s *shelf) *gRec {
			s.add("Fathers and Sons", 1862, 178, "Ivan Turgenev", eds{"Fathers and Sons", 60, 1}, eds{"Fathers and Children", 10, 1}).alt("Fathers and Children")
			s.d.ws[0].eds[0].trof = "Ottsy i deti"
			w := s.add("Fathers and Children", 1901, 1, "Ivan Turgenev", eds{"Fathers and Children", 12, 1})
			s.d.ws[1].eds[0].trof = "Otcy i deti"
			return w
		}, true},
		{"a better-read record has the title in its own", func(s *shelf) *gRec {
			s.add("Poetics", -322, 784, "Aristotle", eds{"Poetics", 457, 1}, eds{"The Metaphysics", 63, 1}).alt("The Metaphysics")
			s.add("Aristotle's Metaphysics", -322, 300, "Aristotle", eds{"Aristotle's Metaphysics", 90, 1})
			return s.add("The Metaphysics", -322, 20, "Aristotle", eds{"The Metaphysics", 40, 1})
		}, false},
		{"I, Claudius and Claudius the God", func(s *shelf) *gRec {
			s.add("I, Claudius", 1934, 900, "Robert Graves", eds{"I, Claudius", 40, 1}, eds{"Claudius the God", 6, 1}).alt("Claudius the God")
			return s.add("Claudius the God", 1934, 80, "Robert Graves", eds{"Claudius the God", 20, 1})
		}, false},
		{"a modern textbook's sibling", func(s *shelf) *gRec {
			s.add("Economics", 1966, 446, "Richard Lipsey", eds{"Economics", 50, 1}, eds{"Microeconomics", 9, 1}).alt("Microeconomics")
			return s.add("Microeconomics", 1990, 2, "Richard Lipsey", eds{"Microeconomics", 6, 1})
		}, false},
		{"a sequel whose title holds the book's", func(s *shelf) *gRec {
			s.add("The Jungle Book", 1894, 900, "Rudyard Kipling", eds{"The Jungle Book", 90, 1}, eds{"The Second Jungle Book", 4, 1}).alt("The Second Jungle Book")
			return s.add("The Second Jungle Book", 1895, 40, "Rudyard Kipling", eds{"The Second Jungle Book", 50, 1})
		}, false},
		{"not thin", func(s *shelf) *gRec {
			s.add("Fathers and Sons", 1867, 178, "Ivan Turgenev", eds{"Fathers and Sons", 230, 1}, eds{"Fathers and Children", 29, 1}).alt("Fathers and Children")
			return s.add("Fathers and Children", 1901, 50, "Ivan Turgenev", eds{"Fathers and Children", 126, 1})
		}, false},
		{"another author", func(s *shelf) *gRec {
			s.add("Never Lie", 2022, 1605, "Freida McFadden", eds{"Never Lie", 3, 1}, eds{"La Psy", 1, 2}).titleFR = "La Psy"
			return s.add("La Psy", 2024, 7, "Jean Dupont", eds{"La Psy", 1, 2})
		}, false},
	}
	for _, c := range cases {
		s := newShelf()
		w := c.make(s)
		final, st, _ := titleMerge5(rules("title_merge"), s.d, s.final)
		if (w.drop != "") != c.want || (len(final) < len(s.d.ws)) != c.want {
			t.Errorf("%s: merged %v, want %v (%v)", c.name, !c.want, c.want, st)
		}
	}
}

// TestSameTitleRepair: records with the book's own title.
func TestSameTitleRepair(t *testing.T) {
	book := func(s *shelf, title, author string, year int) *gRec {
		return s.add(title, year, 1000, author, eds{title, 60, 1})
	}
	cases := []struct {
		name string
		make func(s *shelf) *gRec
		want bool
	}{
		{"a wrong comic label on the book", func(s *shelf) *gRec {
			book(s, "Sapiens", "Yuval Noah Harari", 2011).form = "graphic"
			for _, x := range []string{"A Graphic History, Volume 1", "A Graphic History, Volume 2"} {
				s.add("Sapiens", 2020, 300, "Yuval Noah Harari", eds{"Sapiens", 2, 1}).dSub = x
			}
			return s.add("Sapiens", 2015, 46, "Yuval Noah Harari", eds{"Sapiens", 1, 1})
		}, true},
		{"a real comic", func(s *shelf) *gRec {
			book(s, "Macbeth", "William Shakespeare", 1606)
			w := s.add("Macbeth", 2003, 0, "William Shakespeare", eds{"Macbeth", 1, 1})
			w.form = "graphic"
			return w
		}, false},
		{"surname only", func(s *shelf) *gRec {
			book(s, "Notre-Dame de Paris", "Victor Hugo", 1831)
			return s.add("Notre-Dame De Paris", 1975, 0, "Hugo", eds{"Notre-Dame De Paris", 1, 2})
		}, true},
		{"the translator listed first", func(s *shelf) *gRec {
			book(s, "The Wind-Up Bird Chronicle", "Haruki Murakami", 1997)
			return s.add("Wind-Up Bird Chronicle", 2011, 6, "Jay Rubin; Haruki Murakami", eds{"Wind-Up Bird Chronicle", 2, 1})
		}, true},
		{"a play by somebody else", func(s *shelf) *gRec {
			book(s, "Misery", "Stephen King", 1987)
			w := s.add("Misery", 1989, 6, "William Goldman; Stephen King", eds{"Misery", 3, 1})
			w.form = "drama"
			return w
		}, false},
		{"another writer with the same surname", func(s *shelf) *gRec {
			book(s, "Dune", "Frank Herbert", 1965)
			return s.add("Dune", 1999, 40, "Brian Herbert", eds{"Dune", 74, 1})
		}, false},
		{"another book of a series named after the first", func(s *shelf) *gRec {
			book(s, "Dog Man", "Dav Pilkey", 2015)
			w := s.add("Dog Man", 2024, 90, "Dav Pilkey", eds{"Dog Man", 4, 1})
			w.dSub = "Big Jim Begins"
			return w
		}, false},
		{"a series name that many records carry", func(s *shelf) *gRec {
			book(s, "Death Note", "Tsugumi Ohba", 2003)
			for _, x := range []string{"Boredom", "Confluence", "Hard Run", "Love"} {
				s.add("Death Note", 2005, 300, "Tsugumi Ohba", eds{"Death Note", 2, 1}).dSub = x
			}
			return s.add("Death Note", 2023, 0, "Tsugumi Ohba", eds{"Death Note", 2, 1})
		}, false},
		{"a book about the author", func(s *shelf) *gRec {
			book(s, "Pablo Picasso", "Pablo Picasso", 1940)
			return s.add("Pablo Picasso", 1999, 2, "Jane Doe; Pablo Picasso", eds{"Pablo Picasso", 2, 1})
		}, false},
	}
	for _, c := range cases {
		s := newShelf()
		w := c.make(s)
		_, st, _ := titleMerge5(rules("title_merge"), s.d, s.final)
		if (w.drop != "") != c.want {
			t.Errorf("%s: merged %v, want %v (%v)", c.name, !c.want, c.want, st)
		}
	}
}

// TestVolumeWithoutYear: "Les Miserables Volume of 2" has no year; only title_merge accepts it.
func TestVolumeWithoutYear(t *testing.T) {
	for _, on := range []bool{false, true} {
		s := newShelf()
		s.add("Les Misérables", 1862, 1284, "Victor Hugo", eds{"Les Misérables", 50, 2}, eds{"Les Misérables, tome 1", 5, 2})
		s.d.authors[1].hasBorn, s.d.authors[1].born = true, 1802
		w := s.add("Les Miserables Volume of 2", 0, 6, "Victor Hugo", eds{"Les Miserables Volume of 2", 1, 1})
		c := rules()
		if on {
			c = rules("title_merge")
		}
		c.RefCut = 1000
		sameBookPass(c, s.d, s.final)
		if (w.drop != "") != on {
			t.Errorf("title_merge %v: merged %v", on, w.drop != "")
		}
	}
}

func TestSpelling(t *testing.T) {
	for _, p := range [][2]string{{"dr dolittle", "doctor dolittle"}, {"on the duty of civil disobedience", "civil disobedience"}, {"notes from underground", "notes from the underground"}} {
		if !spelling(p[0], p[1]) {
			t.Errorf("%v should be spellings of one title", p)
		}
	}
	for _, p := range [][2]string{{"second jungle book", "jungle book"}, {"claudius the god", "i claudius"}, {"dead souls", "cloak"}, {"henry iv", "henry vi"}} {
		if spelling(p[0], p[1]) {
			t.Errorf("%v are two books", p)
		}
	}
}

// TestTitleNot: the hand-made list is read, and wins over the editions.
func TestTitleNot(t *testing.T) {
	if len(titleNot) != 3 {
		t.Fatalf("title_not.tsv: %d rows, want 3", len(titleNot))
	}
	s := newShelf()
	g := s.add("Poetics", -322, 784, "Aristotle", eds{"Poetics", 130, 1}, eds{"The Metaphysics", 53, 1}).alt("The Metaphysics")
	g.ol = 151515
	w := s.add("The Metaphysics", -322, 12, "Aristotle", eds{"The Metaphysics", 27, 1})
	titleMerge5(rules("title_merge"), s.d, s.final)
	if w.drop != "" {
		t.Error("The Metaphysics was merged into Poetics")
	}
}
