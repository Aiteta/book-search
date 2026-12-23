package display

import (
	"strings"
	"testing"
)

func TestCleanTitle(t *testing.T) {
	cases := []struct {
		title   string
		authors []string
		alt     string // aggressive (alt titles)
		disp    string // display mode
	}{
		{"Pride and Prejudice by Jane Austen", []string{"Jane Austen"}, "Pride and Prejudice", "Pride and Prejudice"},
		{"Pride and Prejudice(a Classics Novel by Jane Austen)", []string{"Jane Austen"}, "Pride and Prejudice", "Pride and Prejudice"},
		{"Fahrenheit 451 Ray Bradbury", []string{"Ray Bradbury"}, "Fahrenheit 451", "Fahrenheit 451"},
		{"Walt Whitman", []string{"Walt Whitman"}, "", "Walt Whitman"},
		{"Animal Farm - George Orwell", []string{"George Orwell"}, "Animal Farm", "Animal Farm"},
		{"Frankenstein / Mary Shelley / Illustrated", []string{"Mary Shelley"}, "Frankenstein", "Frankenstein"},
		{"Stranger Albert Camus", []string{"Albert Camus"}, "Stranger", "Stranger"},
		{"Mary Shelley's Frankenstein", []string{"Mary Shelley"}, "Frankenstein", "Mary Shelley's Frankenstein"},
		{"The Odyssey of Homer", []string{"Homer"}, "The Odyssey", "The Odyssey of Homer"},
		{"Grimm's Fairy Tales", []string{"Jacob Grimm"}, "Fairy Tales", "Grimm's Fairy Tales"},
		{"Dune (Dune by Frank Herbert, Narrated by George Guidall)", []string{"Frank Herbert"}, "Dune", "Dune"},
		{"Wuthering Heights Annotated", []string{"Emily Brontë"}, "Wuthering Heights", "Wuthering Heights"},
		{"Hunger Games Special Edition", []string{"Suzanne Collins"}, "Hunger Games", "Hunger Games"},
		{"The Jungle Book", []string{"Rudyard Kipling"}, "The Jungle Book", "The Jungle Book"},
		{"The Fine Print", []string{"Lauren Asher"}, "The Fine Print", "The Fine Print"},
		{"Agatha Christie: An Autobiography", []string{"Agatha Christie"}, "Agatha Christie: An Autobiography", "Agatha Christie: An Autobiography"},
		{"Crime and Punishment by Fyodor Dostoevsky", []string{"Fiódor Dostoievski", "Fyodor Dostoevsky"}, "Crime and Punishment", "Crime and Punishment"},
	}
	for _, c := range cases {
		ns := NewNameSet(c.authors, nil)
		keep := map[string]bool{}
		// the main title for the "keep" set: the expected display form, as Titles() does with the canonical title
		for _, x := range toks(c.disp) {
			if c.title == "Agatha Christie: An Autobiography" {
				keep[x] = true
			}
		}
		if got := CleanTitle(c.title, ns, keep, true); got != c.alt {
			t.Errorf("alt %q: got %q want %q", c.title, got, c.alt)
		}
		if got := CleanTitle(c.title, ns, keep, false); got != c.disp {
			t.Errorf("display %q: got %q want %q", c.title, got, c.disp)
		}
	}
}

func TestDisplayName(t *testing.T) {
	wd := func(names ...string) map[string]bool {
		m := map[string]bool{}
		for _, n := range names {
			m[Fold(n)] = true
		}
		return m
	}
	cases := []struct {
		a    AuthorInfo
		want string
	}{
		{AuthorInfo{Name: "Fiódor Dostoievski", WDen: "Fyodor Dostoyevsky", WDnames: wd("Fyodor Dostoyevsky", "Fiódor Dostoievski")}, "Fyodor Dostoyevsky"},
		{AuthorInfo{Name: "Ὅμηρος", WDen: "Homer", WDnames: wd("Homer", "Ὅμηρος")}, "Homer"},
		{AuthorInfo{Name: "孙武 (Sun Tzu)", WDen: "Sun Tzu", WDnames: wd("Sun Tzu", "孙子")}, "Sun Tzu"},
		{AuthorInfo{Name: "村上春樹", AltOL: []string{"春樹 村上", "Haruki Murakami"}}, "Haruki Murakami"},
		{AuthorInfo{Name: "Kawaguchi, Toshikazu"}, "Toshikazu Kawaguchi"},
		{AuthorInfo{Name: "Finley, James R."}, "James R. Finley"},
		{AuthorInfo{Name: "Prince Harry, Duke of Sussex"}, "Prince Harry, Duke of Sussex"},
		{AuthorInfo{Name: "William Strunk, Jr."}, "William Strunk, Jr."},
		{AuthorInfo{Name: "E. L. James", WDen: "Alexandre Dumas", WDnames: wd("Alexandre Dumas")}, "E. L. James"},
		{AuthorInfo{Name: "Henry Patterson", WDen: "Jack Higgins", WDnames: wd("Jack Higgins", "Henry Patterson")}, "Henry Patterson"},
		{AuthorInfo{Name: "Spencer Johnson", WDen: "Patrick Spencer Johnson", WDnames: wd("Spencer Johnson")}, "Spencer Johnson"},
		{AuthorInfo{Name: "Erich Fromm", WDen: "Erick Fromm", WDnames: wd("Erich Fromm", "Erick Fromm")}, "Erich Fromm"},
		{AuthorInfo{Name: "Lukács György", WDen: "György Lukács", WDnames: wd("Lukács György", "György Lukács")}, "György Lukács"},
		{AuthorInfo{Name: "Percival L. Everett", WDen: "Percival Everett", WDnames: wd("Percival L. Everett")}, "Percival L. Everett"},
		{AuthorInfo{Name: "Jerome Klapka Jérôme", WDen: "Jerome K. Jerome", WDnames: wd("Jerome Klapka Jérôme", "Jerome K. Jerome")}, "Jerome K. Jerome"},
		{AuthorInfo{Name: "Darren Shan", WDen: "Darren O'Shaughnessy", WDnames: wd("Darren Shan", "Darren O'Shaughnessy")}, "Darren Shan"},
		{AuthorInfo{Name: "Chip; Heath, Dan Heath"}, "Chip; Heath, Dan Heath"},
		{AuthorInfo{Name: "M.D., Ben Carson"}, "M.D., Ben Carson"},
		{AuthorInfo{Name: "D T Niane, G. D. Pickett"}, "D T Niane, G. D. Pickett"},
		{AuthorInfo{Name: "William, S.J. Reiser"}, "William, S.J. Reiser"},
		{AuthorInfo{Name: "Fletcher, Banister Sir"}, "Sir Banister Fletcher"},
		{AuthorInfo{Name: "Morris, Heather teacher."}, "Morris, Heather teacher."},
		{AuthorInfo{Name: "Beauvoir, Simone de"}, "Simone de Beauvoir"},
		{AuthorInfo{Name: "(qing) Cao, xue qin"}, "(qing) Cao, xue qin"},
		{AuthorInfo{Name: "Eça de Queiroz", WDen: "José Maria de Eça de Queirós", WDnames: wd("Eça de Queiroz", "José Maria de Eça de Queirós"),
			BySurname: map[string]int{"queiroz": 12, "queiros": 2}}, "Eça de Queiroz"},
		{AuthorInfo{Name: "Simpson, O. J."}, "O. J. Simpson"},
		{AuthorInfo{Name: "Derf Backderf", WDen: "Derf", WDnames: wd("Derf Backderf", "Derf")}, "Derf Backderf"},
		{AuthorInfo{Name: "Yeonmi Park", WDen: "Park Yeon-mi", WDnames: wd("Yeonmi Park", "Park Yeon-mi")}, "Yeonmi Park"},
		{AuthorInfo{Name: "Thomas Tryon", WDen: "Tom Tryon", WDnames: wd("Thomas Tryon", "Tom Tryon")}, "Thomas Tryon"},
		{AuthorInfo{Name: "Montague Rhodes James", WDen: "M. R. James", WDnames: wd("Montague Rhodes James", "M. R. James")}, "M. R. James"},
	}
	for _, c := range cases {
		if got, _ := DisplayName(c.a); got != c.want {
			t.Errorf("%q: got %q want %q", c.a.Name, got, c.want)
		}
	}
}

func TestChooseAuthors(t *testing.T) {
	ev := func(ea, ba, tr, il, ed, sl int) AuthorEvidence {
		return AuthorEvidence{EdAuth: ea, BsAuth: ba, RoleTr: tr, RoleIl: il, RoleEd: ed, Fame: sl}
	}
	cases := []struct {
		name string
		in   []Listed
		want []string
	}{
		{"translator of a foreign edition", []Listed{{ID: 1, Name: "Sally Rooney", Ev: ev(18, 0, 0, 0, 0, 51)}, {ID: 2, Name: "Katia Benovich", Ev: ev(0, 0, 0, 0, 0, 0)}}, []string{"Sally Rooney"}},
		{"editor", []Listed{{ID: 1, Name: "J.R.R. Tolkien", Ev: ev(90, 15, 0, 2, 0, 206)}, {ID: 2, Name: "Christopher Tolkien", Ev: ev(18, 1, 0, 0, 26, 49)}}, []string{"J.R.R. Tolkien"}},
		{"co-authors", []Listed{{ID: 1, Name: "Terry Pratchett", Ev: ev(18, 3, 0, 0, 0, 104)}, {ID: 2, Name: "Neil Gaiman", Ev: ev(17, 3, 0, 0, 0, 82)}}, []string{"Terry Pratchett", "Neil Gaiman"}},
		{"comics co-creator credited for drawings", []Listed{{ID: 1, Name: "René Goscinny", Ev: ev(15, 7, 0, 0, 0, 61)}, {ID: 2, Name: "Albert Uderzo", Ev: AuthorEvidence{EdAuth: 2, RoleIl: 8, Creator: true, Fame: 60}}}, []string{"René Goscinny", "Albert Uderzo"}},
		{"comics artist", []Listed{{ID: 1, Name: "Alan Moore", Ev: ev(9, 8, 0, 0, 0, 69)}, {ID: 2, Name: "Dave Gibbons", Ev: AuthorEvidence{EdAuth: 2, BsAuth: 1, RoleIl: 10, Creator: true, Fame: 22}}, {ID: 3, Name: "John Higgins", Ev: ev(0, 0, 0, 7, 0, 0)}}, []string{"Alan Moore", "Dave Gibbons"}},
		{"novel illustrator", []Listed{{ID: 1, Name: "Lemony Snicket", Ev: ev(38, 10, 0, 0, 0, 43)}, {ID: 2, Name: "Brett Helquist", Ev: ev(8, 1, 0, 10, 0, 0)}}, []string{"Lemony Snicket"}},
		{"adapter first", []Listed{{ID: 1, Name: "Michael Dean", Ev: ev(1, 0, 0, 0, 1, 0)}, {ID: 2, Name: "George Orwell", Ev: ev(2, 1, 0, 0, 0, 213)}}, []string{"George Orwell"}},
		{"translator first, famous author second", []Listed{{ID: 1, Name: "Gregory Hays", Ev: ev(5, 0, 0, 0, 0, 0)}, {ID: 2, Name: "Marcus Aurelius", Ev: ev(5, 0, 0, 0, 0, 177)}}, []string{"Marcus Aurelius", "Gregory Hays"}},
		{"duplicate records", []Listed{{ID: 1, Name: "P. T. Barnum", Key: "barnum p", Ev: ev(189, 0, 0, 0, 0, 95)}, {ID: 2, Name: "P. T. Barnum", Key: "barnum p", Ev: ev(104, 0, 0, 0, 0, 0)}}, []string{"P. T. Barnum"}},
		{"anthology editor stays first", []Listed{{ID: 1, Name: "Robert Silverberg", Ev: ev(11, 0, 0, 0, 13, 50)}, {ID: 2, Name: "Robert A. Heinlein", Ev: ev(2, 0, 0, 0, 0, 120)}}, []string{"Robert Silverberg"}},
	}
	for _, c := range cases {
		d := ChooseAuthors(c.in)
		var got []string
		for _, k := range d.Kept {
			got = append(got, k.Name)
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: got %v want %v", c.name, got, c.want)
				break
			}
		}
	}
}

func TestBestForm(t *testing.T) {
	cases := []struct {
		m       map[string]int
		english bool
		want    string
	}{
		{map[string]int{"Trial": 380, "The trial": 36, "The Trial": 31, "The trial.": 14}, true, "The Trial"},
		{map[string]int{"Republic": 406, "The Republic": 67, "The republic": 19}, true, "The Republic"},
		{map[string]int{"The idiot": 40, "The Idiot": 12}, true, "The Idiot"},
		{map[string]int{"Le petit prince": 40, "Le Petit Prince": 30}, false, "Le petit prince"},
		{map[string]int{"Dune": 50, "The Dune": 1}, true, "Dune"},
	}
	for _, c := range cases {
		if got := bestForm(c.m, c.english); got != c.want {
			t.Errorf("%v: got %q want %q", c.m, got, c.want)
		}
	}
}

func TestTitleCase(t *testing.T) {
	for in, want := range map[string]string{
		"The magic mountain":                   "The Magic Mountain",
		"A vindication of the rights of woman": "A Vindication of the Rights of Woman",
		"The Shadow of the Wind":               "The Shadow of the Wind",
		"The sputnik sweetheart":               "The Sputnik Sweetheart",
		"Paws off, Cheddarface!":               "Paws off, Cheddarface!", // short words are not looked at
	} {
		got := in
		if sentenceCase(in) {
			got = toTitleCase(in)
		}
		if got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestUsualSpelling(t *testing.T) {
	wd := map[string]bool{"fyodor dostoyevsky": true, "fyodor dostoevsky": true, "fiodor dostoievski": true}
	a := AuthorInfo{Name: "Fiódor Dostoievski", WDen: "Fyodor Dostoyevsky", WDnames: wd,
		WDlatin:   []string{"Fyodor Dostoyevsky", "Fyodor Dostoevsky", "Fyodor Mikhailovich Dostoevsky", "Dostoevsky"},
		BySurname: map[string]int{"dostoevsky": 120, "dostoyevsky": 30, "dostoievski": 2}}
	if got, _ := DisplayName(a); got != "Fyodor Dostoevsky" {
		t.Errorf("got %q", got)
	}
	a.BySurname = map[string]int{"dostoevsky": 30, "dostoyevsky": 30}
	if got, _ := DisplayName(a); got != "Fyodor Dostoyevsky" {
		t.Errorf("tie: got %q", got)
	}
	p := AuthorInfo{Name: "Henry Patterson", WDen: "Jack Higgins", WDnames: map[string]bool{"henry patterson": true, "jack higgins": true},
		WDlatin: []string{"Jack Higgins", "Harry Patterson"}, BySurname: map[string]int{"higgins": 200, "patterson": 3}}
	if got, _ := DisplayName(p); got != "Henry Patterson" {
		t.Errorf("pen name: got %q", got)
	}
}

func TestRedundant(t *testing.T) {
	k := func(s string) []string { return strings.Fields(MainKey(s)) }
	cases := []struct {
		alt, disp string
		want      bool
	}{
		{"Persepolis", "Persepolis 1-4", false},
		{"Harry Potter", "Harry Potter et l'Ordre du Phénix", true},
		{"Confessions of a Shopaholic", "Confessions of a Shopaholic, Shopaholic Takes Manhattan", true},
		{"Becket ou l'honneur de Dieu", "Becket", false},
		{"Brave New World and Brave New World Revisited", "Brave New World", true},
		{"Emma Annotated and Illustrated Book", "Emma", true},
		{"Nineteen Eighty-Four", "1984", false},
	}
	for _, c := range cases {
		if got := redundant(k(c.alt), [][]string{k(c.disp)}); got != c.want {
			t.Errorf("%q vs %q: got %v (keys %v %v)", c.alt, c.disp, got, k(c.alt), k(c.disp))
		}
	}
}

func TestArticleForm(t *testing.T) {
	s := &keyStat{dispEN: map[string]int{"Wager": 10, "The Wager": 9, "The wager": 1}, dispFR: map[string]int{}}
	if got := articleForm("Wager", s); got != "The Wager" {
		t.Errorf("got %q", got)
	}
	s = &keyStat{dispEN: map[string]int{"Dune": 100, "The Dune": 1}, dispFR: map[string]int{}}
	if got := articleForm("Dune", s); got != "" {
		t.Errorf("Dune: got %q", got)
	}
	s = &keyStat{dispFR: map[string]int{"Étranger": 5, "L'étranger": 20}, dispEN: map[string]int{}, nFR: 25}
	if got := articleForm("Étranger", s); got != "L'étranger" {
		t.Errorf("got %q", got)
	}
	// verifier P3: no French article on an English-shown title, no German article at all, no "THE",
	// no article on generic titles, French lower case after the article
	cases := []struct {
		title string
		s     *keyStat
		want  string
	}{
		{"World of Ptavvs", &keyStat{dispEN: map[string]int{"World of Ptavvs": 38, "The World of Ptavvs": 4}, dispFR: map[string]int{}, nEN: 16}, ""},
		{"Wager", &keyStat{dispEN: map[string]int{"Wager": 71, "The Wager": 26}, dispFR: map[string]int{}, nEN: 7}, "The Wager"},
		{"Edda", &keyStat{dispEN: map[string]int{"Edda": 10}, dispFR: map[string]int{"L'Edda": 5}, nEN: 10, nFR: 5}, ""},
		{"Fröhliche Wissenschaft", &keyStat{dispEN: map[string]int{"Fröhliche Wissenschaft": 3, "Die fröhliche Wissenschaft": 4}, dispFR: map[string]int{}, nEN: 7}, ""},
		{"Hobbit", &keyStat{dispEN: map[string]int{"Hobbit": 4, "THE HOBBIT": 5}, dispFR: map[string]int{}, nEN: 15}, "The Hobbit"},
		{"Poems", &keyStat{dispEN: map[string]int{"Poems": 10, "The Poems": 5}, dispFR: map[string]int{}, nEN: 15}, ""},
		{"Saison en enfer", &keyStat{dispFR: map[string]int{"Saison en enfer": 2, "Une saison en enfer": 9}, dispEN: map[string]int{}, nFR: 11}, "Une saison en enfer"},
	}
	for _, c := range cases {
		if got := articleForm(c.title, c.s); got != c.want {
			t.Errorf("%q: got %q want %q", c.title, got, c.want)
		}
	}
}

func TestMarkerRefusal(t *testing.T) {
	ed := func(title string, n int) []Ed {
		var out []Ed
		for i := 0; i < n; i++ {
			out = append(out, Ed{Lang: 1, Title: title, ID: int64(i)})
		}
		return out
	}
	for _, canon := range []string{"Bram Stoker's Dracula omnibus", "The Kite Runner--the graphic novel", "Maximum Ride. The Manga 1",
		"Novels (Screwtape Letters / Screwtape Proposes a Toast)", "Study Guide -- The Other Wes Moore by Wes Moore"} {
		r := Titles(canon, "", ed("Some Real Book", 30), nil, nil, NameSet{}, true, true)
		if r.Switched || r.Title != canon {
			t.Errorf("%q: switched to %q", canon, r.Title)
		}
	}
	// weak markers in a canonical subtitle do not block a switch; strong ones do
	if r := Titles("Ab urbe condita", "History of Rome, Volume XIV, Summaries. Fragments", ed("The History of Rome", 30), nil, nil, NameSet{}, true, true); !r.Switched {
		t.Errorf("Ab urbe condita: not switched")
	}
	if r := Titles("Ab urbe condita", "the graphic novel", ed("The History of Rome", 30), nil, nil, NameSet{}, true, true); r.Switched {
		t.Errorf("graphic novel subtitle: switched")
	}
	r := Titles("O Alquimista", "", ed("The Alchemist", 30), nil, nil, NameSet{}, true, true)
	if !r.Switched || r.Title != "The Alchemist" {
		t.Errorf("O Alquimista: got %q", r.Title)
	}
}

func TestSubtitleTieBreak(t *testing.T) {
	// two subtitles on 2 editions each: more reading logs wins, then the lowest edition id, whatever the order
	eds := []Ed{{Lang: 1, Title: "Office in a Minute", Sub: "Office 2010", ID: 5}, {Lang: 1, Title: "Office in a Minute", Sub: "Office 2013", ID: 3},
		{Lang: 1, Title: "Office in a Minute", Sub: "Office 2010", ID: 7}, {Lang: 1, Title: "Office in a Minute", Sub: "Office 2013", ID: 9}}
	for i := 0; i < 2; i++ {
		r := Titles("Office en una minuto", "", eds, nil, nil, NameSet{}, true, true)
		if r.Sub != "Office 2013" {
			t.Errorf("run %d: got %q", i, r.Sub)
		}
		eds[0], eds[3] = eds[3], eds[0]
	}
}

func TestRunnerUpEnglishAlt(t *testing.T) {
	// verifier P6: Spanish and English titles tied at 2 English editions: no switch, the English title stays an alt
	eds := []Ed{{Lang: 1, Title: "El coronel no tiene quien le escriba", ID: 1, Logs: 5}, {Lang: 1, Title: "El coronel no tiene quien le escriba", ID: 2},
		{Lang: 1, Title: "No one writes to the colonel", ID: 3}, {Lang: 1, Title: "No One Writes to the Colonel", ID: 4}}
	for i := 0; i < 8; i++ {
		eds = append(eds, Ed{Lang: 2, Title: "Pas de lettre pour le colonel", ID: int64(10 + i)})
	}
	r := Titles("El coronel no tiene quien le escriba", "", eds, nil, nil, NameSet{}, true, true)
	found := false
	for _, a := range r.Alts {
		if MainKey(a.Title) == MainKey("No one writes to the colonel") {
			found = true
		}
	}
	if r.Switched || !found {
		t.Errorf("got title %q alts %v", r.Title, r.Alts)
	}
}

func TestAuthorListVerifier(t *testing.T) {
	ev := func(ea, ba, sl int) AuthorEvidence { return AuthorEvidence{EdAuth: ea, BsAuth: ba, Fame: sl} }
	cases := []struct {
		name string
		in   []Listed
		ctx  WorkCtx
		want string
	}{
		{"honorific duplicate", []Listed{{ID: 1, Name: "Karl Popper", Key: "popper k", Ev: ev(60, 20, 129)}, {ID: 2, Name: "Sir Karl Raimund Popper", Key: "popper s", Ev: ev(20, 3, 0)}}, WorkCtx{}, "Karl Popper"},
		{"role word and flipped duplicates", []Listed{{ID: 1, Name: "Heather Morris", Key: "morris h", Ev: ev(9, 2, 5)}, {ID: 2, Name: "Morris, Heather teacher.", Key: "morris", Ev: ev(4, 0, 0)}, {ID: 3, Name: "Morris Heather", Key: "heather m", Ev: ev(4, 0, 0)}}, WorkCtx{}, "Heather Morris"},
		{"non-Latin record with a Latin alternate", []Listed{{ID: 1, Name: "Ryū Murakami", Key: "murakami r", Ev: ev(8, 3, 45)}, {ID: 2, Name: "村上 龍", Key: "村上 龍", Ev: ev(4, 0, 0), Alts: []string{"Ryu Murakami"}}}, WorkCtx{}, "Ryū Murakami"},
		{"translator of a translated work", []Listed{{ID: 1, Name: "Sayaka Murata", Key: "murata s", Ev: ev(9, 0, 31)}, {ID: 2, Name: "Ginny Tapley Takemori", Key: "takemori g", Ev: ev(3, 0, 0)}}, WorkCtx{Translated: true}, "Sayaka Murata"},
		{"translator with some fame", []Listed{{ID: 1, Name: "Haruki Murakami", Key: "murakami h", Ev: ev(5, 2, 130)}, {ID: 2, Name: "Philip Gabriel", Key: "gabriel p", Ev: AuthorEvidence{EdAuth: 2, RoleTr: 1, Fame: 5}}}, WorkCtx{Translated: true}, "Haruki Murakami"},
		{"co-author of an original work", []Listed{{ID: 1, Name: "James Patterson", Key: "patterson j", Ev: ev(15, 4, 51)}, {ID: 2, Name: "Gabrielle Charbonnet", Key: "charbonnet g", Ev: ev(5, 4, 8)}}, WorkCtx{Translated: true}, "James Patterson|Gabrielle Charbonnet"},
		{"bare middle name", []Listed{{ID: 1, Name: "Marilyn Jager Adams", Key: "adams m", Ev: ev(10, 3, 5)}, {ID: 2, Name: "Jager", Key: "jager", Ev: ev(5, 0, 0)}}, WorkCtx{}, "Marilyn Jager Adams"},
		{"alternate names do not make duplicates of Latin names", []Listed{{ID: 1, Name: "James Patterson", Key: "patterson j", Ev: ev(15, 4, 51), Alts: []string{"James Patterson and Maxine Paetro"}}, {ID: 2, Name: "Maxine Paetro", Key: "paetro m", Ev: ev(12, 4, 8), Alts: []string{"James Patterson"}}}, WorkCtx{}, "James Patterson|Maxine Paetro"},
		{"credited only on untagged editions", []Listed{{ID: 1, Name: "Milan Kundera", Key: "kundera m", Ev: AuthorEvidence{EdAuth: 6, EFCredit: 3, EFEds: 3, Fame: 116}}, {ID: 2, Name: "Xavier Lloveras Puchercós", Key: "puchercos x", Ev: AuthorEvidence{EdAuth: 2, EFEds: 3}}}, WorkCtx{}, "Milan Kundera"},
		{"title subject is not junk", []Listed{{ID: 1, Name: "Alex Haley", Key: "haley a", Ev: ev(20, 5, 50)}, {ID: 2, Name: "Malcolm X", Key: "x m", Ev: ev(18, 5, 100)}}, WorkCtx{Title: "The Autobiography of Malcolm X"}, "Alex Haley|Malcolm X"},
		{"junk record does not swallow a co-author", []Listed{{ID: 1, Name: "Eleanor Noss Whitney", Key: "whitney e", Ev: ev(20, 5, 0)}, {ID: 2, Name: "ELLIE WHITNEY / SHARON RADY ROLFES", Key: "z", Ev: ev(3, 0, 0)}, {ID: 3, Name: "Sharon Rady Rolfes", Key: "rolfes s", Ev: ev(15, 5, 0)}}, WorkCtx{}, "Eleanor Noss Whitney|Sharon Rady Rolfes"},
		{"duplicate credits merged", []Listed{{ID: 1, Name: "Andrew S. Tanenbaum", Key: "tanenbaum a", Ev: ev(20, 5, 30)}, {ID: 2, Name: "David Wetherall", Key: "wetherall d", Ev: ev(1, 0, 0)}, {ID: 3, Name: "David J. Wetherall", Key: "wetherall d", Ev: ev(12, 3, 0)}}, WorkCtx{}, "Andrew S. Tanenbaum|David Wetherall"},
		{"junk: separators", []Listed{{ID: 1, Name: "Piers Paul Read", Key: "read p", Ev: ev(20, 5, 20)}, {ID: 2, Name: "Parrado, Nando; Rause, Vince", Key: "x", Ev: ev(10, 0, 0)}}, WorkCtx{}, "Piers Paul Read"},
		{"junk: all caps", []Listed{{ID: 1, Name: "Joe Girard", Key: "girard j", Ev: ev(6, 2, 3)}, {ID: 2, Name: "GIRARD JOE/BROWN", Key: "y", Ev: ev(3, 0, 0)}}, WorkCtx{}, "Joe Girard"},
		{"junk: title words", []Listed{{ID: 1, Name: "William H. McRaven", Key: "mcraven w", Ev: ev(5, 2, 0)}, {ID: 2, Name: "Make Your Make Your Bed", Key: "bed m", Ev: ev(2, 0, 0)}}, WorkCtx{Title: "Make Your Bed"}, "William H. McRaven"},
		{"junk: publisher", []Listed{{ID: 1, Name: "G. K. Chesterton", Key: "chesterton g", Ev: ev(20, 5, 80)}, {ID: 2, Name: "Chesterton Books", Key: "books c", Ev: ev(8, 0, 0)}}, WorkCtx{}, "G. K. Chesterton"},
		{"real co-authors kept", []Listed{{ID: 1, Name: "Terry Pratchett", Key: "pratchett t", Ev: ev(18, 3, 104)}, {ID: 2, Name: "Neil Gaiman", Key: "gaiman n", Ev: ev(17, 3, 82)}}, WorkCtx{Title: "Good Omens"}, "Terry Pratchett|Neil Gaiman"},
	}
	for _, c := range cases {
		d := ChooseAuthorsW(c.in, c.ctx)
		var got []string
		for _, k := range d.Kept {
			got = append(got, k.Name)
		}
		if strings.Join(got, "|") != c.want {
			t.Errorf("%s: got %v want %s (dropped %v)", c.name, got, c.want, d.Dropped)
		}
	}
}

func TestAuthorDuplicates(t *testing.T) {
	d := ChooseAuthors([]Listed{
		{ID: 1, Name: "Eric Freeman", Key: "freeman e", Ev: AuthorEvidence{EdAuth: 6}},
		{ID: 2, Name: "Elisabeth Freeman", Key: "freeman e", Ev: AuthorEvidence{EdAuth: 5}},
		{ID: 3, Name: "Michael Morpurgo", Key: "morpurgo m", Ev: AuthorEvidence{EdAuth: 6}},
		{ID: 4, Name: "Christian Birmingham (illustrator)", Key: "birmingham c", Ev: AuthorEvidence{EdAuth: 6}},
		{ID: 5, Name: "Bruce Duncan Perry", Key: "perry b", Ev: AuthorEvidence{EdAuth: 6}},
		{ID: 6, Name: "Bruce D. Perry", Key: "perry b", Ev: AuthorEvidence{EdAuth: 6}},
	})
	var got []string
	for _, k := range d.Kept {
		got = append(got, k.Name)
	}
	want := "Eric Freeman|Elisabeth Freeman|Michael Morpurgo|Bruce Duncan Perry"
	if strings.Join(got, "|") != want {
		t.Errorf("got %v", got)
	}
}

func TestOnlyRoleNamedAuthor(t *testing.T) {
	d := ChooseAuthors([]Listed{{ID: 1, Name: "Arthur Rackham (illustrator)", Key: "rackham a", Ev: AuthorEvidence{EdAuth: 3}}})
	if len(d.Kept) != 1 {
		t.Errorf("got %v", d.Kept)
	}
}

func TestFrenchish(t *testing.T) {
	for in, want := range map[string]bool{"La vérité sur l'affaire Harry Quebert": true, "Le roman du masque de fer": true, "Triste tigre": false,
		"Le avventure di Pinocchio": false, "La sombra del viento": false, "Pride and Prejudice": false, "Die Verwandlung": false} {
		if Frenchish(in) != want {
			t.Errorf("%q: want %v", in, want)
		}
	}
}

func TestForeignTitle(t *testing.T) {
	for in, want := range map[string]bool{"Los únicos indios buenos": true, "Calibán y la bruja": true, "Kaliban eta sorgina": true,
		"色彩を持たない多崎つくると": true, "Black House, The Talisman 2 Books Collection Set": false, "Caliban et la sorcière": false,
		"The Only Good Indians": false, "Dune": false} {
		if ForeignTitle(in) != want {
			t.Errorf("%q: want %v", in, want)
		}
	}
}
