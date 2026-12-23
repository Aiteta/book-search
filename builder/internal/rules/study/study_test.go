package study

import "testing"

var lc = []string{"Literary Criticism"}

func novels() []*Rec {
	n := func(pos int, id uint32, a, t string, more ...string) *Rec {
		return &Rec{Pos: pos, Title: t, OwnTitle: t, Names: more, Authors: []string{a}, IDs: []uint32{id}, Form: "novel", Fiction: 1, Genres: []string{"Literary Fiction"}}
	}
	republic := n(14, 14, "Plato", "The Republic")
	republic.Genres = []string{"Philosophy"}
	return []*Rec{n(1, 1, "Cormac McCarthy", "The Road"), n(2, 2, "Miguel de Cervantes", "Don Quixote"), n(3, 3, "Bram Stoker", "Dracula"), n(4, 4, "Albert Camus", "The Stranger", "L’étranger"),
		n(5, 5, "Jean Racine", "Phèdre"), n(6, 6, "Marcel Proust", "Sodome et Gomorrhe"), n(7, 7, "Vladimir Nabokov", "Lolita"), n(8, 8, "Sylvia Plath", "The Bell Jar"), n(9, 9, "Dante Alighieri", "The Inferno"),
		n(10, 10, "Charlotte Brontë", "Jane Eyre"), n(11, 11, "Henry James", "The American"), n(12, 12, "Agatha Christie", "Miss Marple"), n(13, 13, "Matthew Reilly", "Avenger"), republic}
}

// Real titles, all from the dev half.
func TestReason(t *testing.T) {
	x := NewIndex(novels())
	crit := func(a string) []string { return []string{a, "Criticism and interpretation", "History and criticism"} }
	for _, c := range []struct {
		title, sub, author string
		id                 uint32
		series             string
		genres, subj       []string
		a, b               bool
	}{
		{"Cormac McCarthy's The road", "", "Harold Bloom", 90, "Bloom's guides", lc, nil, true, true},
		{"Miguel De Cervantes' Don Quixote", "", "Harold Bloom", 90, "Bloom's modern critical interpretations", lc, nil, true, true},
		{"L' étranger, Albert Camus", "", "Franck Planeille", 91, "L'oeuvre au clair -- 6", lc, nil, true, true},
		{"Phèdre - Racine", "analyse critique.", "Roger Mathé", 92, "Profil d'une œuvre, 39", nil, nil, true, true},
		{"Sodome et Gomorrhe de Proust", "", "Françoise Leriche", 93, "Clefs concours", lc, crit("Proust, Marcel, 1871-1922"), true, true},
		{"\"Dracula\"", "", "Glennis Byron", 94, "New casebooks", lc, crit("Stoker, Bram, 1847-1912"), true, true},
		{"Reflecting on The bell jar", "", "Pat Macpherson", 95, "Heroines?", lc, crit("Plath, Sylvia"), false, true},
		{"Plato's Republic", "", "Tonnvane Wiswell", 89, "MAXnotes", []string{"Philosophy"}, nil, false, true}, // not a novel, play or poem
		// stay
		{"Don Quixote", "", "Miguel de Cervantes", 2, "", nil, crit("Cervantes Saavedra, Miguel de, 1547-1616"), false, false},                         // an edition of the work
		{"Lectures on Don Quixote", "", "Vladimir Nabokov", 7, "", []string{"Essays"}, crit("Cervantes Saavedra, Miguel de, 1547-1616"), false, false}, // by a novelist
		{"Avenger", "", "William Shatner", 96, "Monarch notes -- 00564", []string{"Science Fiction"}, nil, false, false},
		{"Thomas Hardy", "", "Harold Bloom", 90, "Modern critical views", lc, crit("Hardy, Thomas, 1840-1928"), false, false},
		{"Reflecting on Miss Marple", "", "Marion Shaw", 97, "Heroines?", lc, crit("Christie, Agatha, 1890-1976"), false, false},
		{"Henry James's American girl", "", "Virginia C. Fowler", 98, "", lc, crit("James, Henry, 1843-1916"), false, false},
		{"The Cambridge Companion to George Orwell", "", "John Rodden", 99, "Cambridge companions to literature", lc, crit("Orwell, George, 1903-1950"), false, false},
	} {
		r := &Rec{Pos: 1000, Title: c.title, OwnTitle: c.title, Sub: c.sub, OwnSub: c.sub, Authors: []string{c.author}, IDs: []uint32{c.id}, Series: []string{c.series}, Genres: c.genres, Subjects: c.subj, EdTitles: []string{c.title}}
		if got := x.Reason(r, false); (got != "") != c.a {
			t.Errorf("study_a %q: %q, want drop %v", c.title, got, c.a)
		}
		if got := x.Reason(r, true); (got != "") != c.b {
			t.Errorf("study_b %q: %q, want drop %v", c.title, got, c.b)
		}
		if (c.a || c.b) && !x.Names(r) {
			t.Errorf("Names misses %q", c.title)
		}
	}
}
