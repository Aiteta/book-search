package build

import "testing"

func TestAdaptedEd(t *testing.T) {
	novel := &gRec{dTitle: "Black Beauty", form: "novel", audience: "adult"}
	play := &gRec{dTitle: "Hamlet", form: "drama", audience: "adult"}
	child := &gRec{dTitle: "The Tailor of Gloucester", form: "novel", audience: "children"}
	cases := []struct {
		g    *gRec
		e    edRec
		want bool
	}{
		{novel, edRec{title: "Black Beauty", bs: "by Anna Sewell ; adapted by Robin McKinley ; pictures by Susan Jeffers."}, true},
		{novel, edRec{title: "Black Beauty", contrib: "Adaptation of original work by\x1eAnn Other"}, true},
		{novel, edRec{title: "Black Beauty", contrib: "Illustrator\x1eRetold Adapted"}, false}, // a name is no credit
		{novel, edRec{title: "Black Beauty (Abridged, Annotated)"}, true},
		{novel, edRec{title: "Black Beauty", sub: "Complete and Unabridged"}, false},
		{novel, edRec{title: "Black Beauty", sub: "un-abridged"}, false},
		{novel, edRec{title: "Black Beauty", sub: "version abrégée"}, true},
		{novel, edRec{title: "Black Beauty", bs: "Anna Sewell ; adapté en français facile par X."}, true},
		{novel, edRec{title: "Black Beauty", sub: "with questions adapted to the use of schools"}, false},
		{novel, edRec{title: "Black Beauty", bs: "story and art by X ; English adaptation by Y"}, false},
		{novel, edRec{title: "Black Beauty", bs: "retold by Y"}, true},
		{novel, edRec{title: "Black Beauty", bs: "Étienne X ; d'après le roman d'Anna Sewell"}, true},
		{novel, edRec{title: "Black Beauty", bs: "traduit d'après l'édition de 1877"}, false},
		{novel, edRec{title: "Black Beauty", bs: "based on the classic novel by Anna Sewell"}, true},
		{novel, edRec{title: "Black Beauty", sub: "based on the BBC television series"}, false},
		{novel, edRec{title: "Black Beauty: The Graphic Novel"}, true},
		{novel, edRec{title: "Black Beauty", sub: "a comic novel"}, false},
		{novel, edRec{title: "Black Beauty", sub: "the play"}, true},
		{play, edRec{title: "Hamlet", sub: "a play in five acts"}, false},
		{play, edRec{title: "Hamlet", sub: "the graphic novel"}, true},
		{play, edRec{title: "Hamlet", bs: "retold by Leon Garfield"}, true},
		{novel, edRec{title: "Black Beauty", sub: "special edition for young readers"}, true},
		{novel, edRec{title: "Black Beauty", sub: "children's picture book"}, true},
		{child, edRec{title: "The Tailor of Gloucester", sub: "children's picture book"}, false},
		{child, edRec{title: "The Tailor of Gloucester", bs: "adapted by Y"}, true},
		{novel, edRec{title: "Black Beauty", sub: "Illustrated edition"}, false},
		{novel, edRec{title: "Black Beauty", sub: "a school edition with notes"}, false},
		{&gRec{dTitle: "The Play's the Thing", form: "novel"}, edRec{title: "Play's the Thing"}, false},
		{&gRec{dTitle: "The story of Peter Pan", dSub: "retold from the fairy play"}, edRec{title: "The story of Peter Pan", sub: "Retold from the fairy play"}, false},
	}
	for _, c := range cases {
		if got := adaptedEd(c.g, &c.e); got != c.want {
			t.Errorf("%s: %q | %q | %q | %q: %v, want %v", c.g.dTitle, c.e.title, c.e.sub, c.e.bs, c.e.contrib, got, c.want)
		}
	}
}

// TestAdaptationShare: a third of the small record's editions is enough, less is not; title_merge does not look;
// both ways of merging (same title, another title) and the volume without a year obey.
func TestAdaptationShare(t *testing.T) {
	same := func(said, plain int) func(*shelf) *gRec {
		return func(s *shelf) *gRec {
			s.add("Black Beauty", 1877, 1000, "Anna Sewell", eds{"Black Beauty", 60, 1})
			w := s.add("Black Beauty", 1986, 3, "Robin McKinley; Anna Sewell", eds{"Black Beauty", said + plain, 1})
			for _, e := range s.d.ws[1].eds[:said] {
				e.bs = "by Anna Sewell ; adapted by Robin McKinley"
			}
			return w
		}
	}
	cases := []struct {
		name string
		make func(*shelf) *gRec
		want bool // merged by title_merge2
	}{
		{"1 of 3", same(1, 2), false},
		{"1 of 4", same(1, 3), true},
		{"3 of 3", same(3, 0), false},
		{"none", same(0, 3), true},
		{"another title, abridged", func(s *shelf) *gRec {
			s.add("Fathers and Sons", 1867, 178, "Ivan Turgenev", eds{"Fathers and Sons", 230, 1}, eds{"Fathers and Children", 29, 1}).alt("Fathers and Children")
			return s.add("Fathers and Children", 1901, 1, "Ivan Turgenev", eds{"Fathers and Children (Abridged)", 2, 1}, eds{"Fathers and Children", 2, 1})
		}, false},
	}
	for _, c := range cases {
		for _, sw := range []string{"title_merge", "title_merge2"} {
			s := newShelf()
			w := c.make(s)
			_, st, _ := titleMerge5(rules(sw), s.d, s.final)
			if want := c.want || sw == "title_merge"; (w.drop != "") != want {
				t.Errorf("%s, %s: merged %v, want %v (%v)", c.name, sw, !want, want, st)
			}
		}
	}
}

// TestVolumeAdapted: the volume without a year is joined by both switches, but not when it says it is abridged.
func TestVolumeAdapted(t *testing.T) {
	for _, sub := range []string{"", "abridged"} {
		for _, sw := range []string{"", "title_merge", "title_merge2"} {
			s := newShelf()
			s.add("Les Misérables", 1862, 1284, "Victor Hugo", eds{"Les Misérables", 50, 2}, eds{"Les Misérables, tome 1", 5, 2})
			s.d.authors[1].hasBorn, s.d.authors[1].born = true, 1802
			w := s.add("Les Miserables Volume of 2", 0, 6, "Victor Hugo", eds{"Les Miserables Volume of 2", 1, 1})
			s.d.ws[1].eds[0].sub = sub
			c := rules(sw)
			c.RefCut = 1000
			sameBookPass(c, s.d, s.final)
			if want := sw == "title_merge" || sw == "title_merge2" && sub == ""; (w.drop != "") != want {
				t.Errorf("%q %q: merged %v, want %v", sub, sw, !want, want)
			}
		}
	}
}
