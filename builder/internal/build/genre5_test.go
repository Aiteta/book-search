package build

import (
	"reflect"
	"testing"

	"github.com/Aiteta/book-search/builder/internal/genre"
)

func TestRulesExcludeEachOther(t *testing.T) {
	if _, err := ParseRules("round4,stories_wide_fixed"); err != nil {
		t.Error(err)
	}
	for _, s := range []string{"default,stories_back,form_tags_back", "stories_wide,stories_wide_fixed"} {
		if _, err := ParseRules(s); err == nil {
			t.Errorf("%s: no error", s)
		}
	}
	// the winner of the second blind test is the default; round4 has none of the set
	for rules, want := range map[string]string{"default": wideFixed, "round4": ""} {
		if on, _ := ParseRules(rules); pickRule(&Config{Rules: on}, oneOf[0]) != want {
			t.Errorf("%s: %q, want %q", rules, pickRule(&Config{Rules: on}, oneOf[0]), want)
		}
	}
}

// TestFormTags: a "novel" with 10 editions that have subjects, of which some carry a poetry or drama subject.
func TestFormTags(t *testing.T) {
	M := genre.Load()
	run := func(rule string, poetryEds int, tags ...string) []string {
		var eds []*edRec
		for i := 0; i < 10; i++ {
			s := "Fiction"
			if i < poetryEds {
				s = "Poetry"
			}
			eds = append(eds, &edRec{subj: []string{s}})
		}
		eds = append(eds, &edRec{}) // an edition without subjects does not count
		d := &candData{ws: []*wRec{{eds: eds}}}
		g := &gRec{members: []int32{0}, form: "novel", fiction: "fiction", genres: append([]string{"Fantasy"}, tags...), gscores: []float64{3, 2, 1}}
		genreFix3([]*gRec{g}, nil, nil, func(g *gRec, x string) bool { return keepFormTag(rule, M, d, g, x) })
		return g.genres
	}
	S, P, D := storyTag, "Poetry", "Plays"
	for _, c := range []struct {
		rule string
		eds  int
		want []string
	}{
		{"", 10, []string{"Fantasy"}},
		{"form_tags_back", 0, []string{"Fantasy", S, P}},
		{"stories_back", 10, []string{"Fantasy", S}},
		{"form_tags_backed", 0, []string{"Fantasy", S}},
		{"form_tags_backed", 1, []string{"Fantasy", S, P}},
		{"stories_wide", 1, []string{"Fantasy", S, P}},
	} {
		if got := run(c.rule, c.eds, S, P); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q with %d poetry editions: %v, want %v", c.rule, c.eds, got, c.want)
		}
	}
	if got := run("form_tags_backed", 5, D); !reflect.DeepEqual(got, []string{"Fantasy"}) {
		t.Errorf("poetry editions backed a Plays tag: %v", got)
	}
}

func TestStoryEvidence(t *testing.T) {
	ev := func(title, sub string, own []string, eds ...*edRec) string {
		d := &candData{ws: []*wRec{{subjects: own, eds: eds}}}
		return storyEvidence(d, &gRec{dTitle: title, dSub: sub, members: []int32{0}})
	}
	for title, want := range map[string]string{
		"Nightfall and Other Stories": "title", "The Go-Away Bird and other eerie tales": "title", "Stories": "title", "Collected Stories": "title",
		"La nouvelle Héloïse": "", "Sans nouvelles de Gurb": "", "The Story of My Life": "", "A Tale of Two Cities": "",
		"Le Horla et autres nouvelles": "title", "The NeverEnding Story": "", "Toy Stories": "", "Love Story": "",
	} {
		if got := ev(title, "", nil); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
	if ev("Cursed Bunny", "Stories", nil) != "title" {
		t.Error("subtitle")
	}
	st, fi := &edRec{subj: []string{"Short stories"}}, &edRec{subj: []string{"Fiction"}}
	if ev("X", "", []string{"American Short stories"}, st, fi, fi, fi) != "subjects" || ev("X", "", []string{"American Short stories"}, st, fi, fi, fi, fi) != "" {
		t.Error("a quarter of the editions")
	}
	bisac := []string{"Fiction, short stories (single author)"}
	if ev("X", "", bisac, &edRec{subj: bisac}) != "subjects" {
		t.Error("the trade heading for one author's stories")
	}
	two := []string{"English Short stories", "Short Stories"}
	if ev("X", "", two, st, fi, fi, fi, fi, fi, fi, fi, fi, fi) != "subjects" || ev("X", "", two, st, fi, fi, fi, fi, fi, fi, fi, fi, fi, fi) != "" {
		t.Error("a tenth of the editions with two headings")
	}
	if ev("X", "", []string{"Short stories", "SHORT STORIES."}, st, fi, fi, fi, fi) != "" {
		t.Error("one heading written twice counted as two")
	}
	if ev("X", "", nil, st) != "" {
		t.Error("the book itself needs a heading")
	}
	// the French library heading for fiction is no story heading
	fr := []string{"Boutiques de cadeaux -- Maine -- Romans, nouvelles, etc", "Short stories -- History and criticism"}
	if ev("X", "", fr, &edRec{subj: fr}) != "" {
		t.Error("Romans, nouvelles, etc.")
	}
	named, other := &edRec{title: "The Invention", sub: "and Other Stories", lang: 1}, &edRec{title: "The Invention", lang: 1}
	if ev("The Invention", "", nil, named, other, other) != "title" || ev("The Invention", "", nil, named, other, other, other) != "" {
		t.Error("30% of the edition titles")
	}
}

func TestAddStoryTags(t *testing.T) {
	d := &candData{ws: []*wRec{{}}}
	mk := func(form, fic string, genres []string, sc []float64) *gRec {
		return &gRec{ol: 1, dTitle: "X and Other Stories", members: []int32{0}, form: form, fiction: fic, genres: genres, gscores: sc, genreSrc: 1}
	}
	a := mk("novel", "fiction", []string{"Horror"}, []float64{4})
	b := mk("poetry", "fiction", []string{"Poetry"}, []float64{4})
	c := mk("novel", "nonfiction", []string{"History"}, []float64{4})
	e := mk("novel", "fiction", nil, nil)
	addStoryTags(d, []*gRec{a, b, c, e}, nil, nil)
	if !reflect.DeepEqual(a.genres, []string{"Horror", storyTag}) || a.gscores[1] >= a.gscores[0] || len(b.genres) != 1 || len(c.genres) != 1 || !reflect.DeepEqual(e.genres, []string{storyTag}) {
		t.Errorf("%v %v %v %v %v", a.genres, a.gscores, b.genres, c.genres, e.genres)
	}
	o := mk("novel", "fiction", []string{"Horror"}, []float64{4})
	addStoryTags(d, []*gRec{o}, map[uint32][]string{1: {"Horror"}}, nil)
	if len(o.genres) != 1 {
		t.Error("a hand-set work was changed")
	}
}

// TestWideFixed: the three repairs of stories_wide.
func TestWideFixed(t *testing.T) {
	M := genre.Load()
	fi, po, dr := &edRec{subj: []string{"Fiction"}}, &edRec{subj: []string{"Poetry"}}, &edRec{subj: []string{"Drama"}}
	pi := &edRec{subj: []string{"Picture books for children"}}
	rep := func(e *edRec, n int, rest ...*edRec) []*edRec {
		var out []*edRec
		for i := 0; i < n; i++ {
			out = append(out, e)
		}
		return append(out, rest...)
	}
	S, P := storyTag, "Poetry"
	for i, c := range []struct {
		own    []string
		eds    []*edRec
		form   string
		genres []string
		wide   []string
		fixed  []string
	}{
		// Stories: kept on a plain collection, not on a picture book
		{nil, rep(fi, 3), "novel", []string{"Horror", S}, []string{"Horror", S}, []string{"Horror", S}},
		{[]string{"Picture books"}, rep(fi, 3), "novel", []string{"Folklore", S}, []string{"Folklore", S}, []string{"Folklore"}},
		{[]string{"Livres d'images"}, rep(fi, 3), "novel", []string{"Folklore", S}, []string{"Folklore", S}, []string{"Folklore"}},
		// one picture-book edition in ten counts, one in eleven does not
		{nil, rep(fi, 9, pi), "novel", []string{"Folklore", S}, []string{"Folklore", S}, []string{"Folklore"}},
		{nil, rep(fi, 10, pi), "novel", []string{"Folklore", S}, []string{"Folklore", S}, []string{"Folklore", S}},
		// headings about picture books say nothing
		{[]string{"Picture books -- History and criticism"}, rep(fi, 3), "novel", []string{"Folklore", S}, []string{"Folklore", S}, []string{"Folklore", S}},
		// the genre alone is no heading: it stops Poetry, not Stories
		{nil, rep(po, 3), "novel", []string{"Picture Books", S, P}, []string{"Picture Books", S, P}, []string{"Picture Books", S}},
		// Poetry: backed on a verse epic, not with the genre Picture Books; Plays never
		{nil, rep(po, 3), "novel", []string{"Classics", P, "Epic Poetry"}, []string{"Classics", P, "Epic Poetry"}, []string{"Classics", P, "Epic Poetry"}},
		{nil, rep(fi, 3), "novel", []string{"Classics", P}, []string{"Classics"}, []string{"Classics"}},
		{nil, rep(dr, 3), "novel", []string{"Classics", "Plays"}, []string{"Classics", "Plays"}, []string{"Classics"}},
		// what a book has today stays: a book that is not a "novel", and one whose only genre is such a tag
		{[]string{"Picture books"}, rep(pi, 3), "short-stories", []string{"Folklore", S}, []string{"Folklore", S}, []string{"Folklore", S}},
		{[]string{"Picture books"}, rep(pi, 3), "novel", []string{S}, []string{S}, []string{S}},
		{nil, rep(dr, 3), "drama", []string{"Classics", "Plays"}, []string{"Classics", "Plays"}, []string{"Classics", "Plays"}},
	} {
		for _, r := range []struct {
			rule string
			want []string
		}{{"stories_wide", c.wide}, {wideFixed, c.fixed}} {
			d := &candData{ws: []*wRec{{subjects: c.own, eds: c.eds}}}
			g := &gRec{members: []int32{0}, form: c.form, fiction: "fiction", genres: append([]string(nil), c.genres...), gscores: []float64{3, 2, 1}[:len(c.genres)]}
			genreFix3([]*gRec{g}, nil, nil, func(g *gRec, x string) bool { return keepFormTag(r.rule, M, d, g, x) })
			if !reflect.DeepEqual(g.genres, r.want) {
				t.Errorf("case %d, %s: %v, want %v", i, r.rule, g.genres, r.want)
			}
		}
	}
	// a tag added because of the title: not on a picture book
	for _, own := range [][]string{nil, {"Picture books"}} {
		d := &candData{ws: []*wRec{{subjects: own, eds: rep(fi, 3)}}}
		g := &gRec{members: []int32{0}, dTitle: "X and Other Stories", form: "novel", fiction: "fiction", genres: []string{"Folklore"}, gscores: []float64{1}}
		addStoryTags(d, []*gRec{g}, nil, func(g *gRec) bool { return saysPictureBook(d, g) })
		if hasGenre(g, S) != (own == nil) {
			t.Errorf("headings %v: %v", own, g.genres)
		}
	}
}
