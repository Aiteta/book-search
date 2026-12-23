package build

import "testing"

// Fix round 2: Classics no longer ties with a strong plot genre and leads by name order; it leads
// only over a weak plot genre or on a pre-1900 book that has it from its own subjects.
func TestGenreOrderClassics(t *testing.T) {
	first := func(g *gRec) string {
		top := 0
		for j := range g.genres {
			if g.gscores[j] > g.gscores[top] {
				top = j
			}
		}
		return g.genres[top]
	}
	dune := &gRec{fiction: "fiction", year: 1965, genres: []string{"Science Fiction"}, gscores: []float64{4.3}}
	christie := &gRec{fiction: "fiction", year: 1939, genres: []string{"Mystery"}, gscores: []float64{7.7}}
	mockingbird := &gRec{fiction: "fiction", year: 1960, genres: []string{"Legal Thriller", "Coming-of-Age"}, gscores: []float64{2.6, 2.0}}
	pride := &gRec{fiction: "fiction", year: 1813, genres: []string{"Romance", "Classics"}, gscores: []float64{6.4, 3.0}}
	godfather := &gRec{fiction: "fiction", year: 1969, genres: []string{"Crime Fiction", "Classics"}, gscores: []float64{4.4, 1.0}}
	genreOrder([]*gRec{dune, christie, mockingbird, pride, godfather})
	for _, c := range []struct {
		g    *gRec
		want string
	}{{dune, "Science Fiction"}, {christie, "Mystery"}, {mockingbird, "Classics"}, {pride, "Classics"}, {godfather, "Crime Fiction"}} {
		if got := first(c.g); got != c.want {
			t.Errorf("%v %v: first %q, want %q", c.g.genres, c.g.gscores, got, c.want)
		}
	}
	if !hasGenre(dune, "Classics") || dune.gscores[1] >= dune.gscores[0] {
		t.Errorf("Dune: Classics should be added below Science Fiction: %v %v", dune.genres, dune.gscores)
	}
}

// Fix round 2: what follows a classic's title in a duplicate record is an edition note, not
// another book (the series-name guard counted those as series volumes).
func TestEditionNote(t *testing.T) {
	for _, c := range []struct {
		title, sub string
		want       bool
	}{
		{"Crime and Punishment", "", true},
		{"Crime and Punishment", "a novel", true},
		{"The Great Gatsby", "Illustrated", true},
		{"Pride and Prejudice", "Penguin Classics", true},
		{"Gatsby le Magnifique Illustrée", "", true}, // head "Gatsby le Magnifique"
		{"Dog Man", "Fetch-22", false},
		{"Les Misérables", "Fantine", false},
	} {
		head := c.title
		if c.title == "Gatsby le Magnifique Illustrée" {
			head = "Gatsby le Magnifique"
		}
		if got := editionNote(c.title, c.sub, head); got != c.want {
			t.Errorf("editionNote(%q, %q) = %v, want %v", c.title, c.sub, got, c.want)
		}
	}
}

// Fix round 2: a tome needs a part word with its number or a trailing Roman numeral; a bare
// number is often a year or another book.
func TestTomeMarkers(t *testing.T) {
	for s, want := range map[string]bool{
		"les miserables 3 bde tome 3 gavroche":   true,
		"micah clarke tome i":                    true,
		"personal memoirs of u s grant volume 1": true,
		"the book of enoch 1821":                 false,
		"synergetics 2":                          false,
		"psycho cybernetics 365":                 false,
	} {
		if got := partNumRe.MatchString(s); got != want {
			t.Errorf("partNumRe(%q) = %v, want %v", s, got, want)
		}
	}
	if k := firstWordsKey("miserables 3 bde tome 3 gavroche"); k != "miserables" {
		t.Errorf("firstWordsKey = %q", k)
	}
}

// Fix round 2: a " / " or ";" list of books is never a story collection.
func TestStrongList(t *testing.T) {
	if !strongList("Novels and Stories 1932-1937 (In Dubious Battle / Of Mice and Men / Tortilla Flat)") || strongList("Emma & Pride and prejudice") {
		t.Error("strongList")
	}
}

// Fix round 2: an OL work with no year, cover or pages is dropped; a BnF-only work is not.
func TestEmptyRecords(t *testing.T) {
	c := &Config{RefCut: 10}
	junk := &gRec{dTitle: "Farenheit 451"}
	bnf := &gRec{dTitle: "x", bnfOnly: true}
	ok := &gRec{dTitle: "Fahrenheit 451", year: 1953}
	if n, _ := emptyRecords(c, []*gRec{ok, junk, bnf}); n != 1 || junk.drop != "empty_record" || bnf.drop != "" || ok.drop != "" {
		t.Errorf("emptyRecords: n=%d drops %q %q %q", n, ok.drop, junk.drop, bnf.drop)
	}
}

// Fix round 2: an edition series names the series for the audience majority; "Novels of ..."
// and microfilm reels do not.
func TestNormSeries(t *testing.T) {
	for in, want := range map[string]string{
		"A Court of Thorns and Roses ; 1": "court of thorns and roses",
		"Throne of Glass, #3":             "throne of glass",
		"Novels of Jane Austen":           "",
		"Eighteenth century ; reel 1234":  "",
	} {
		if got := normSeries(in); got != want {
			t.Errorf("normSeries(%q) = %q, want %q", in, got, want)
		}
	}
}
