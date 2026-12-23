package guides

// Unit tests for the verifier follow-up (REPORT.md "Verifier follow-up"): the ISBN move, the
// one-book-in-parts merge, the "and"-list guard and the series-about stem. The cases are the real
// records the verifier named (ids = master ranks), cut down to the fields the rules read.

import "testing"

func TestMoveIndex(t *testing.T) {
	carroll, helfand, nagul := int64(16), int64(289362), int64(289363)
	alice := &MoveTarget{ID: 17, Title: "Alice's Adventures in Wonderland", AuthorIDs: []int64{carroll},
		AuthorNames: []string{"Lewis Carroll"}, Alts: []string{"Alice in Wonderland", "Sherlock Holmes", "Alice's Adventures in Wonderland Illustrated"}}
	campfire := &MoveTarget{ID: 485741, Title: "Alice in wonderland", AuthorIDs: []int64{helfand, nagul, carroll},
		AuthorNames: []string{"Lewis Helfand", "Rajesh Nagulakonda", "Lewis Carroll"}}
	o := MoveOmnibus{ID: 69029, Title: "Alice in Wonderland (Alice's Adventures in Wonderland / Through the Looking Glass / Phantasmagoria)",
		AuthorIDs: []int64{carroll}, AuthorNames: []string{"Lewis Carroll"}}
	x := NewMoveIndex(o, []*MoveTarget{alice, campfire})
	if x.Rejected[485741] != "rank" && x.Rejected[485741] != "author" {
		t.Errorf("campfire adaptation must be rejected, got %q", x.Rejected[485741])
	}
	for ed, want := range map[string]int{
		"Alice in Wonderland":                             17, // alt title, best-ranked part
		"Alice's Adventures in Wonderland":                17,
		"Alice's Adventures in Wonderland (Norton)":       17,
		"The Annotated Alice":                             0, // set word
		"Alice in Wonderland / Through the Looking-Glass": 0,
		"Sherlock Holmes":                                 0, // unrelated alt title is not used
	} {
		got := 0
		if m := x.Match(ed); m != nil {
			got = m.ID
		}
		if got != want {
			t.Errorf("Alice omnibus: %q -> %d, want %d", ed, got, want)
		}
	}

	// the set's own name is no part: "Sherlock Holmes" by Verral for "Sherlock Holmes (Hound … / …)"
	doyle, verral := int64(32), int64(8894)
	sh := MoveOmnibus{ID: 18464, Title: "Sherlock Holmes (Hound of the Baskervilles / Sign of Four / Study in Scarlet / Valley of Fear)",
		AuthorIDs: []int64{doyle}, AuthorNames: []string{"Arthur Conan Doyle"}}
	verralW := &MoveTarget{ID: 15980, Title: "Sherlock Holmes", AuthorIDs: []int64{verral, doyle}}
	doyleW := &MoveTarget{ID: 9000, Title: "Sherlock Holmes", AuthorIDs: []int64{doyle}}
	hound := &MoveTarget{ID: 300, Title: "The Hound of the Baskervilles", AuthorIDs: []int64{doyle}}
	x = NewMoveIndex(sh, []*MoveTarget{verralW, doyleW, hound})
	if x.Rejected[15980] == "" || x.Rejected[9000] != "series" {
		t.Errorf("Sherlock: series-name targets must be rejected: %v", x.Rejected)
	}
	if m := x.Match("The Hound of the Baskervilles"); m == nil || m.ID != 300 {
		t.Errorf("Sherlock: the Hound edition must move to the Hound")
	}

	// volume markers must agree; a series name that leads the set's name is no part
	tr := MoveOmnibus{ID: 381142, Title: "Tokyo Revengers (Omnibus) Vol. 9-10", AuthorIDs: []int64{1}}
	x = NewMoveIndex(tr, []*MoveTarget{{ID: 196242, Title: "Tokyo Revengers", AuthorIDs: []int64{1}}})
	if x.Match("TOKYO REVENGERS 09") != nil {
		t.Errorf("Tokyo Revengers 09 must not move to Tokyo Revengers")
	}
	mt := MoveOmnibus{ID: 11119, Title: "Magic Tree House, Books 33-35", AuthorIDs: []int64{2}}
	x = NewMoveIndex(mt, []*MoveTarget{{ID: 7382, Title: "Magic Tree House #4", AuthorIDs: []int64{2}}})
	if x.Match("Magic Tree House") != nil {
		t.Errorf("Magic Tree House edition must not move to #4")
	}
	// a list title starts with a part, not a series name
	dr := MoveOmnibus{ID: 8931, Title: "Dracula / Sign of Four", AuthorIDs: []int64{3}, AuthorNames: []string{"Bram Stoker"}}
	x = NewMoveIndex(dr, []*MoveTarget{{ID: 28, Title: "Dracula", AuthorIDs: []int64{3}}})
	if m := x.Match("Dracula Illustrated"); m == nil || m.ID != 28 {
		t.Errorf("Dracula Illustrated must move to Dracula")
	}
	if m := x.Match("Dracula - Bram Stoker"); m == nil || m.ID != 28 {
		t.Errorf("Dracula - Bram Stoker must move to Dracula")
	}
	// an author's name is no part
	au := MoveOmnibus{ID: 9245, Title: "Novels (Emma / Persuasion)", AuthorIDs: []int64{4}, AuthorNames: []string{"Jane Austen"}}
	x = NewMoveIndex(au, []*MoveTarget{{ID: 654, Title: "Jane Austen", AuthorIDs: []int64{4}}})
	if x.Rejected[654] != "authorname" {
		t.Errorf("Jane Austen target must be rejected as an author name: %v", x.Rejected)
	}
}

func TestMoveEditionChecks(t *testing.T) {
	cases := []struct {
		name string
		o    MoveOmnibus
		t    *MoveTarget
		ed   string
	}{
		{"own subtitle", MoveOmnibus{ID: 113277, Title: "Plays (Hamlet / Macbeth / Othello)", AuthorIDs: []int64{1}},
			&MoveTarget{ID: 40, Title: "Hamlet", AuthorIDs: []int64{1}}, "Hamlet - Othello - Macbeth"},
		{"omnibus subtitle", MoveOmnibus{ID: 123676, Title: "Water Sleeps / Soldiers Live / The Black Company", AuthorIDs: []int64{1}},
			&MoveTarget{ID: 9529, Title: "The Black Company", AuthorIDs: []int64{1}}, "The Black Company: Glittering Stone II"},
		{"series-name alt", MoveOmnibus{ID: 14881, Title: "First term at Malory Towers / Second form at Malory Towers", AuthorIDs: []int64{1}},
			&MoveTarget{ID: 2868, Title: "First Term at Malory Towers", Alts: []string{"Malory Towers"}, AuthorIDs: []int64{1}}, "Malory Towers"},
		{"set's own name", MoveOmnibus{ID: 422118, Title: "Night World", AuthorIDs: []int64{1}},
			&MoveTarget{ID: 174988, Title: "Night World The Ultimate Fan Guide", Alts: []string{"Night World"}, AuthorIDs: []int64{1}}, "Night World"},
		{"shorter than the part", MoveOmnibus{ID: 595395, Title: "Elric", AuthorIDs: []int64{1}},
			&MoveTarget{ID: 4159, Title: "Elric of Melniboné", AuthorIDs: []int64{1}}, "Elric"},
		{"not listed", MoveOmnibus{ID: 318675, Title: "Five go to mystery moor / Five have plenty of fun", AuthorIDs: []int64{1}},
			&MoveTarget{ID: 7719, Title: "The Famous Five", AuthorIDs: []int64{1}}, "The Famous Five"},
	}
	for _, c := range cases {
		if m := NewMoveIndex(c.o, []*MoveTarget{c.t}).Match(c.ed); m != nil {
			t.Errorf("%s: %q must not move to %q", c.name, c.ed, c.t.Title)
		}
	}
}

func TestSameBook(t *testing.T) {
	m := func(id int, title, sub string, authors ...int64) *Member {
		return &Member{ID: id, Main: mainKey(title), Title: title, Sub: sub, AuthorIDs: authors, First: authors[0]}
	}
	cases := []struct {
		name  string
		w     *Work
		comps []*Member
		want  int
	}{
		{"Hilberg 3 volume set", &Work{Title: "The Destruction of the European Jews, 3 Volume Set", AuthorIDs: []int64{1}},
			[]*Member{m(19677, "The destruction of the European Jews", "", 1)}, 19677},
		{"Principia: first author among the book's authors", &Work{Title: "Principia Mathematica 3 volume set", AuthorIDs: []int64{2}},
			[]*Member{m(16854, "Principia mathematica", "", 3, 2)}, 16854},
		{"Misérables intégrale", &Work{Title: "MISÉRABLES Integrale Victor Hugo", AuthorIDs: []int64{4}, Authors: []string{"Victor Hugo"}},
			[]*Member{m(88, "Les Misérables", "", 4)}, 88},
		{"AoT Omnibus 12 -> Vol. 1: no merge", &Work{Title: "Attack on Titan Omnibus 12 (Vol. 33-34)", AuthorIDs: []int64{5}},
			[]*Member{m(5472, "Attack On Titan, Vol. 1", "", 5)}, 0},
		{"Thorgal intégrale 1 -> tome 15: no merge", &Work{Title: "Thorgal, L'intégrale 1 (La Magicienne trahie / L'Île des Mers gelées)", AuthorIDs: []int64{6}},
			[]*Member{m(129819, "Thorgal, tome 15", "", 6)}, 0},
		{"Left Behind Kids collection: no merge", &Work{Title: "Left Behind: The Kids: Collection 1", Sub: "Vols. 1-6", AuthorIDs: []int64{7}},
			[]*Member{m(9077, "Left Behind", "", 8, 7)}, 0},
		{"Algorithms in C, Parts 1-4 -> C++: no merge", &Work{Title: "Algorithms in C, Parts 1-4", AuthorIDs: []int64{9}},
			[]*Member{m(66513, "Algorithms in C++", "", 9)}, 0},
		{"Le trône de fer, l'intégrale 3: numbered", &Work{Title: "Le trône de fer", Sub: "l'intégrale 3", AuthorIDs: []int64{10}},
			[]*Member{m(50358, "Le Trône de Fer", "", 10)}, 0},
		{"Fire force: 04 subtitle is a volume", &Work{Title: "Fire Force 3 volume set", AuthorIDs: []int64{11}},
			[]*Member{m(92612, "Fire force", "04", 11)}, 0},
		{"Manual: different first author", &Work{Title: "Manual of Clinical Microbiology, 4 Volume Set", AuthorIDs: []int64{12}},
			[]*Member{m(138255, "Manual of clinical microbiology", "", 13)}, 0},
	}
	for _, c := range cases {
		kind, stem := OmnibusKind(c.w)
		if got := SameBook(c.w, kind, stem, c.comps); got != c.want {
			t.Errorf("%s: kind %q stem %q -> %d, want %d", c.name, kind, stem, got, c.want)
		}
	}
}

func TestAndListNeedsRankedPart(t *testing.T) {
	mk := func(id int, title string) *Member {
		return &Member{ID: id, Main: mainKey(title), Text: pad(title), First: 1, Title: title, AuthorIDs: []int64{1}}
	}
	by := map[int64][]*Member{1: {mk(154162, "Nancy Drew"), mk(89012, "Hardy Boys"),
		mk(25351, "The Hardy Boys (Caribbean Cruise Caper / Daredevils / Skin & Bones)")}}
	w := &Work{ID: 25649, Title: "Nancy Drew and the Hardy boys, super sleuths!", AuthorIDs: []int64{1}}
	if _, list := Components(w, "", by); list {
		t.Errorf("Nancy Drew and the Hardy Boys: parts ranked below the set must not make a list")
	}
	by = map[int64][]*Member{1: {mk(257, "East of Eden"), mk(13518, "The Wayward Bus")}}
	w = &Work{ID: 23955, Title: "East of Eden and The Wayward Bus", AuthorIDs: []int64{1}}
	if _, list := Components(w, "", by); !list {
		t.Errorf("East of Eden and The Wayward Bus must stay a list")
	}
}

func TestSeriesAboutStem(t *testing.T) {
	k, word := SeriesAboutStem(&Work{Title: "A Good Girl's Guide to Murder The Collection"})
	if k != "good girl s guide to murder" || word != "collection" {
		t.Errorf("got %q %q", k, word)
	}
	if k, _ := SeriesAboutStem(&Work{Title: "The Hunger Games Trilogy"}); k != "" {
		t.Errorf("no preposition: got %q", k)
	}
}

// Fix round 1: box sets named only in the edition titles.
func TestIsPack(t *testing.T) {
	for s, want := range map[string]bool{"Harry Potter Box Set: Books 1-5": true, "Harry Potter": false,
		"Empyrean Serise, Fourth Wing and Iron Flame. Set of 2 Books": true, "The Box": false} {
		if got := IsPack(s, ""); got != want {
			t.Errorf("IsPack(%q) = %v", s, got)
		}
	}
}
