package search

// Round-5 rules on a tiny file of invented books: each rule alone, what it
// must not do, and the bundles.

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type book5 struct {
	id             int
	title, authors string
	alts           []string
}

var books5 = []book5{
	{40, "The Lantern", "Mira Holloway", nil},
	{60, "The Glass Orchard", "J. K. Verrano", []string{"Le verger de verre"}},
	{90, "Le Phare", "Hélène Marchand", nil},
	{120, "The Journal of a Quiet Girl", "Nora Blum", []string{"Nora Blum, her journal"}},
	{150, "Quinx 451", "Ray Tolland", nil},
	{200, "Around the Lake in Eighty Hours", "Jules Ormond", nil},
	{300, "L'Étrave", "Albert Cassan", nil},
	{400, "Moth-22", "Joseph Kellar", nil},
	{500, "Un cœur léger", "Gustave Flamand", nil},
	{600, "Salt and Thunder", "Jane Orwin", nil},
	{700, "The Fifth Harbour", "Nella Jemson", nil},
	{800, "The Girl Before Dawn", "JP Delmare", nil},
	{900, "Bon Sommeil", "Lars Kjærvik", nil},
	{2600, "The Journal of Nora Blum", "Frances Goodwell", nil},
	{5000, "Lantern by Lantern", "Anne Lamour", nil},
	{9000, "Glass Orchard Workbook", "Ida Penn", nil},
	{20000, "The Lantern by Mira Holloway", "Study Press", nil},
	{30000, "Seven Winters", "Ola Brandt", nil},
	{30500, "7", "Ivo Kern", nil},
	{31000, "The Dc Handbook", "Paul Stone", nil},
	{31500, "Compass Days", "D. C. Coville", nil},
	{32000, "Phare de nuit", "Yves Colin", nil},
	{33000, "Gold Rush Days", "Sam Pell", nil},
	{33500, "The Quillons", "Ada Finch", []string{"Quillon's"}},
	{34000, "The Gold-Bug Affair", "Edna Poll", nil},
	{35000, "Moth Hunter 22", "Rob Lane", nil},
	{36000, "Saltz Mill", "Karl Orwen", nil},
	{37000, "Salt & Thunder", "Kim Dole", nil},
}

func file5(t *testing.T) string {
	t.Helper()
	return file5Of(t, books5)
}

func file5Of(t *testing.T, books []book5) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "five.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ex := func(q string, a ...any) {
		if _, err := db.Exec(q, a...); err != nil {
			t.Fatal(q, err)
		}
	}
	ex("CREATE TABLE work(id integer primary key, ol integer, title text, authors text, year integer)")
	ex("CREATE TABLE alt_title(work integer, title text, lang integer)")
	ex("CREATE TABLE author(id integer primary key, name text)")
	ex("CREATE TABLE author_alt(author integer, name text)")
	ex("CREATE TABLE work_author(work integer, author integer, pos integer)")
	ex("CREATE TABLE isbn(isbn13 integer primary key, work integer, pages integer, cover integer)")
	ex(`CREATE VIRTUAL TABLE work_fts using fts5(title, authors, content='', detail=none, columnsize=0, prefix='2 3', tokenize="unicode61 remove_diacritics 2")`)
	for i, b := range books {
		ex("INSERT INTO work VALUES(?,?,?,?,1990)", b.id, 1000+b.id, b.title, b.authors)
		ex("INSERT INTO author VALUES(?,?)", i+1, b.authors)
		ex("INSERT INTO work_author VALUES(?,?,1)", b.id, i+1)
		for _, a := range b.alts {
			ex("INSERT INTO alt_title VALUES(?,?,0)", b.id, a)
		}
		ex("INSERT INTO work_fts(rowid,title,authors) VALUES(?,?,?)", b.id, strings.Join(append([]string{b.title}, b.alts...), " "), b.authors)
	}
	ex("INSERT INTO work VALUES(700000,1,'Zzyzx','Nobody',1990)")
	return path
}

func open5(t *testing.T, path, rules string) *Index {
	t.Helper()
	r, err := ParseRules(rules)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := Open(path, OpenOptions{Rules: &r})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ix.Close() })
	return ix
}

func ids5(t *testing.T, ix *Index, q string) []int {
	t.Helper()
	r, err := ix.Search(context.Background(), q, Options{RecentBoost: -1})
	if err != nil {
		t.Fatal(err)
	}
	out := []int{}
	for _, w := range r.Works {
		out = append(out, int(w.Rank))
	}
	return out
}

func has5(xs []int, x int) bool { return containsInt(xs, x) }

func TestRule5(t *testing.T) {
	path := file5(t)
	for _, c := range []struct {
		rule, q string
		first   int
	}{
		{"connector", "the lantern by mira holloway", 40},
		{"connector", "the lantern by holloway", 40},
		{"connector", "the lantern by holl", 40},
		{"connector", "le phare de marchand", 90},
		{"connector", "le phare par hélène marchand", 90},
		{"connector", "l'étrave d'albert cassan", 300},
		{"connector", "lantern by lantern", 5000},    // the title itself holds "by"
		{"connector", "lantern by lan", 5000},        // ... half typed
		{"connector", "lantern by ", 5000},           // nothing typed after "by" yet: books that start so come first
		{"connector", "phare de nuit", 32000},        // "de" inside a title
		{"connector", "phare de n", 32000},           //
		{"initials", "jk verrano", 60},               //
		{"initials", "jk ver", 60},                   //
		{"initials", "glass orchard jk verrano", 60}, //
		{"initials", "j p delmare", 800},             // the file has JP Delmare
		{"initials", "the dc handbook", 31000},       // not the author D. C. Coville
		{"letters", "un coeur léger", 500},           //
		{"letters", "un coeur", 500},                 //
		{"letters", "kjaervik", 900},                 //
		{"numbers", "quinx four fifty one", 150},     //
		{"numbers", "around the lake in 80 hours", 200},
		{"numbers", "the 5th harbour", 700},
		{"numbers", "7 winters", 30000},
		{"numbers", "seven", 30000}, // the book called 7 does not go ahead of a more popular one that starts with "seven"
		{"amp", "salt & thunder", 600},
		{"glued", "letrave", 300},
		{"glued", "letrave cassan", 300},
		{"glued", "moth22", 400},
		{"glued", "the qu", 33500}, // "quillons" is a word of its own beside "Quillon's"
		{"diary", "the journal of nora blum", 120},
		{"api", "the glass orchard by jk verrano", 60},
		{"api", "salt & thunder by jane orwin", 600},
	} {
		if got := ids5(t, open5(t, path, c.rule), c.q); len(got) == 0 || got[0] != c.first {
			t.Errorf("%s: %q gives %v, want %d first", c.rule, c.q, got, c.first)
		}
	}
}

// Each rule is needed: without it the text does not give the book first, or
// not as a sure match.
func TestRule5Off(t *testing.T) {
	path := file5(t)
	off := open5(t, path, "none")
	for _, c := range []struct {
		q    string
		want int
	}{{"the lantern by mira holloway", 40}, {"kjaervik", 900}, {"moth22", 400}, {"the journal of nora blum", 120}, {"quinx four fifty one", 150}} {
		r, err := off.Search(context.Background(), c.q, Options{RecentBoost: -1})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Works) > 0 && int(r.Works[0].Rank) == c.want && r.Stage == "exact" {
			t.Errorf("%q already works without a rule", c.q)
		}
	}
}

// typogate: no typo search when the typed text is a popular book and its author.
func TestRule5TypoGate(t *testing.T) {
	path := file5(t)
	for rule, want := range map[string]bool{"connector": true, "connector,typogate": false} {
		r, err := open5(t, path, rule).Search(context.Background(), "salt and thunder orwin", Options{})
		if err != nil || (r.Corrections != nil) != want || r.Works[0].Rank != 600 {
			t.Errorf("%s: corrections %v, %v", rule, r.Corrections, err)
		}
	}
	// a typo is still corrected
	if got := ids5(t, open5(t, path, "api"), "salt and thundr"); len(got) == 0 || got[0] != 600 {
		t.Errorf("typo: %v", got)
	}
}

// "the diary of anne frank": the diary comes before the play named after its
// author, whatever the ranks of the two are, as long as the diary is the better
// known one. Until round 5 this hung on the play being 20 times less known.
func TestDiaryBeforePlay(t *testing.T) {
	const book = 120
	diary := book5{book, "The Journal of a Quiet Girl", "Nora Blum", []string{"Nora Blum, her journal"}}
	const play = "Frances Goodwell & Albert Hacker & Nora Blum" // the diarist is credited last
	const typed = "the journal of nora blum"
	for _, c := range []struct {
		name        string
		play        int
		by          string
		typed       string
		first, then int
	}{
		{"next in rank", book + 1, play, typed, book, book + 1},
		{"5 times", 5 * book, play, typed, book, 5 * book},
		{"just under ExactRatio", 20*book - 1, play, typed, book, 20*book - 1},
		{"at ExactRatio", 20 * book, play, typed, book, 20 * book},
		{"just over", 20*book + 1, play, typed, book, 20*book + 1},
		{"far", 400000, play, typed, book, 400000},
		{"without the article", 5 * book, play, "journal of nora blum", book, 5 * book},
		{"half typed", 5 * book, play, "the journal of nora blu", book, 5 * book},
		// What must not change: the exact title stays first.
		{"the better known of the two", book - 1, play, typed, book - 1, book},
		{"the author's own", 5 * book, "Nora Blum", typed, 5 * book, book},
		{"the author's own, with an editor", 5 * book, "Nora Blum & Frances Goodwell", typed, 5 * book, book},
		{"the author's own, with a foundation named after her", 5 * book, "Nora Blum & Nora Blum Trust", typed, 5 * book, book},
		{"a book about the author", 5 * book, "Frances Goodwell & Albert Hacker", typed, 5 * book, book},
	} {
		ix := open5(t, file5Of(t, []book5{diary, {c.play, "The Journal of Nora Blum", c.by, nil}}), "api")
		if got := ids5(t, ix, c.typed); len(got) != 2 || got[0] != c.first || got[1] != c.then {
			t.Errorf("%s: %q gives %v, want %d, %d", c.name, c.typed, got, c.first, c.then)
		}
	}
	// A whole title that only begins an author's name: "state of the world"
	// beside "State of the World 2002" by The Worldwatch Institute.
	ix := open5(t, file5Of(t, []book5{{book, "Birds of the River 2002", "The Riverside Trust", nil}, {5 * book, "Birds of the River", "Lena Brun & The Riverside Trust", nil}}), "api")
	if got := ids5(t, ix, "birds of the river"); len(got) != 2 || got[0] != 5*book {
		t.Errorf("name only begun: %v, want %d first", got, 5*book)
	}
}

// samesigns (off by default): the title with "&" goes before the better-known
// one with "and"; a book that fits as typed, and the diary, keep their place.
func TestRule5SameSigns(t *testing.T) {
	path := file5(t)
	on, def := open5(t, path, "api,samesigns"), open5(t, path, "api")
	for _, c := range []struct {
		q             string
		first, before int
	}{
		{"salt & thunder", 37000, 600},
		{"Salt  &  Thunder", 37000, 600},
		{"salt and thunder", 600, 600},
		{"the lantern", 40, 40},
		{"the journal of nora blum", 120, 120},
	} {
		if got := ids5(t, on, c.q); len(got) == 0 || got[0] != c.first {
			t.Errorf("samesigns: %q gives %v, want %d first", c.q, got, c.first)
		}
		if got := ids5(t, def, c.q); len(got) == 0 || got[0] != c.before {
			t.Errorf("api: %q gives %v, want %d first", c.q, got, c.before)
		}
	}
}

// The default is "api", without samesigns; "none" turns every rule off.
func TestDefaultRules(t *testing.T) {
	path := file5(t)
	ix, err := Open(path, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer ix.Close()
	api, _ := ParseRules("api")
	if ix.rules != api || ix.rules.SameSigns {
		t.Errorf("default rules %+v", ix.rules)
	}
	if off := open5(t, path, "none"); off.rules.On() || off.special != nil || off.initials != nil {
		t.Errorf("none: %+v", off.rules)
	}
}

func TestRule5HalfTypedGlued(t *testing.T) {
	path := file5(t)
	// "gold" is the start of Gold-Bug, not the whole of a title "goldbug"
	if got := ids5(t, open5(t, path, "api"), "gol"); len(got) != 2 || got[0] != 33000 {
		t.Errorf("gol: %v", got)
	}
	if got := ids5(t, open5(t, path, "api"), "goldb"); !has5(got, 34000) {
		t.Errorf("goldb: %v", got)
	}
}

func TestCanon(t *testing.T) {
	for in, want := range map[string]string{
		"fahrenheit four fifty one":          "fahrenheit 451",
		"one hundred and one nights":         "101 nights",
		"nineteen eighty four":               "1984",
		"around the lake in eighty hours":    "around the lake in 80 hours",
		"quatre vingts jours":                "80 jours",
		"the fifth harbour":                  "the 5th harbour",
		"one of us":                          "one of us",
		"cent ans":                           "100 ans",
		"la cinquieme saison":                "la 5e saison",
		"la 5eme saison":                     "la 5e saison",
		"vingt mille lieues sous les mers":   "20000 lieues sous les mers",
		"twenty thousand leagues under them": "20000 leagues under them",
	} {
		if got := strings.Join(Canon(strings.Fields(in)), " "); got != want {
			t.Errorf("Canon(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseRules(t *testing.T) {
	r, err := ParseRules("api,-numbers")
	if err != nil || r.Numbers || !r.Connector || r.SameSigns {
		t.Errorf("%+v %v", r, err)
	}
	if r, _ := ParseRules("none"); r.On() {
		t.Error("none is on")
	}
	if _, err := ParseRules("nonsense"); err == nil {
		t.Error("no error for an unknown rule")
	}
}

func TestInitialsOf(t *testing.T) {
	for n, want := range map[string][2]string{"J. K. Rowling": {"jk", "rowling"}, "J.R.R. Tolkien": {"jrr", "tolkien"}, "Lewis, C. S.": {"cs", "lewis"},
		"George R. R. Martin": {"rr", "martin"}, "Ann Leckie": {"", "leckie"}, "Franklin D. Roosevelt": {"", "roosevelt"}, "Kurt Vonnegut, Jr.": {"", "vonnegut"}} {
		a, b := initialsOf(n)
		if !reflect.DeepEqual([2]string{a, b}, want) {
			t.Errorf("initialsOf(%q) = %q %q", n, a, b)
		}
	}
}
