package search

import (
	"database/sql"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestTokens(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		// accents
		{"L'Étranger", []string{"l", "etranger"}},
		{"Qui a tué mon père", []string{"qui", "a", "tue", "mon", "pere"}},
		{"Les Misérables", []string{"les", "miserables"}},
		{"ÇA ÉTAIT NOËL", []string{"ca", "etait", "noel"}},
		{"Gödel, Escher, Bach", []string{"godel", "escher", "bach"}},
		{"Señor Vivo", []string{"senor", "vivo"}},
		{"Sigrid Undset — Kristin Lavransdatter", []string{"sigrid", "undset", "kristin", "lavransdatter"}},
		// decomposed accents (e + combining acute) fold like precomposed ones
		{"Ide\u0301es", []string{"idees"}},
		// apostrophes of every kind split words, like the index tokenizer
		{"Harry Potter and the Philosopher's Stone", []string{"harry", "potter", "and", "the", "philosopher", "s", "stone"}},
		{"Aujourd’hui", []string{"aujourd", "hui"}},
		{"Qu'est-ce que", []string{"qu", "est", "ce", "que"}},
		{"Ender`s Game", []string{"ender", "s", "game"}},
		// œ / æ / ß / ø / ł are kept as their own letters (FTS5 does not fold them)
		{"Œuvres complètes", []string{"œuvres", "completes"}},
		{"Cœur", []string{"cœur"}},
		{"Ægypt", []string{"ægypt"}},
		{"Straße", []string{"straße"}},
		{"Bjørn Łódź", []string{"bjørn", "łodz"}},
		// numbers
		{"Catch-22", []string{"catch", "22"}},
		{"1984", []string{"1984"}},
		{"Fahrenheit 451", []string{"fahrenheit", "451"}},
		{"1Q84", []string{"1q84"}},
		{"2001: A Space Odyssey", []string{"2001", "a", "space", "odyssey"}},
		{"E=mc²", []string{"e", "mc²"}},
		// punctuation
		{"Guards! Guards!", []string{"guards", "guards"}},
		{"Pride & Prejudice", []string{"pride", "prejudice"}},
		{"J.R.R. Tolkien", []string{"j", "r", "r", "tolkien"}},
		{"Dune (Dune Chronicles, #1)", []string{"dune", "dune", "chronicles", "1"}},
		{"\"Surely You're Joking, Mr. Feynman!\"", []string{"surely", "you", "re", "joking", "mr", "feynman"}},
		{"Who's Afraid of Virginia Woolf?", []string{"who", "s", "afraid", "of", "virginia", "woolf"}},
		{"Moi qui n'ai pas connu les hommes", []string{"moi", "qui", "n", "ai", "pas", "connu", "les", "hommes"}},
		{"  ", nil},
		{"", nil},
		{"...", nil},
		// other scripts pass through, lower-cased
		{"Преступление и наказание", []string{"преступление", "и", "наказание"}},
		{"海辺のカフカ", []string{"海辺のカフカ"}},
	}
	for _, c := range cases {
		got := Tokens(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Tokens(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestJoinedAndElision(t *testing.T) {
	if got := Joined("L'Étranger"); !reflect.DeepEqual(got, []string{"letranger"}) {
		t.Errorf("Joined = %q", got)
	}
	if got := Joined("Catch-22"); !reflect.DeepEqual(got, []string{"catch22"}) {
		t.Errorf("Joined = %q", got)
	}
	if got := Joined("J.R.R. Tolkien"); !reflect.DeepEqual(got, []string{"jrr"}) {
		t.Errorf("Joined = %q", got)
	}
	has := func(w string) bool { return w == "etranger" || w == "ecume" }
	if got := SplitElision("letranger", has); got != "etranger" {
		t.Errorf("SplitElision = %q", got)
	}
	if got := SplitElision("lecume", has); got != "ecume" {
		t.Errorf("SplitElision = %q", got)
	}
	if got := SplitElision("dune", has); got != "" {
		t.Errorf("SplitElision(dune) = %q", got)
	}
}

func TestNumberAlts(t *testing.T) {
	got := NumberAlts([]string{"catch", "22"})
	for _, w := range []string{"twenty", "two", "vingt", "deux"} {
		if !contains(got, w) {
			t.Errorf("NumberAlts(catch 22) lacks %q: %q", w, got)
		}
	}
	got = NumberAlts(Tokens("Nineteen Eighty-Four"))
	if !contains(got, "1984") {
		t.Errorf("NumberAlts(nineteen eighty four) = %q", got)
	}
	got = NumberAlts(Tokens("Vingt mille lieues sous les mers"))
	if !contains(got, "20000") {
		t.Errorf("NumberAlts(vingt mille) = %q", got)
	}
}

func contains(s []string, w string) bool {
	for _, x := range s {
		if x == w {
			return true
		}
	}
	return false
}

func TestMainKey(t *testing.T) {
	cases := map[string]string{
		"The Lord of the Rings: The Fellowship of the Ring": "lord of the rings",
		"L'Étranger":                 "etranger",
		"Quai d'Orsay, tome 2":       "quai d orsay",
		"Dune (Dune Chronicles, #1)": "dune",
		"A":                          "a",
		"Le Petit Prince":            "petit prince",
	}
	for in, want := range cases {
		if got := strings.Join(MainKey(in), " "); got != want {
			t.Errorf("MainKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEndsWithSeparator(t *testing.T) {
	for s, want := range map[string]bool{"dune": false, "dune ": true, "l'": true, "é": false, "": false, "the,": true} {
		if got := EndsWithSeparator(s); got != want {
			t.Errorf("EndsWithSeparator(%q) = %v", s, got)
		}
	}
}

func TestNormalizeISBN(t *testing.T) {
	cases := map[string]string{
		"9782707356741":     "9782707356741",
		"978-2-7073-5674-1": "9782707356741",
		"2707356743":        "9782707356741",
		"0-571-36487-X":     "9780571364879",
		"057136487X":        "9780571364879",
		"057136487x":        "9780571364879",
		"9782707356742":     "", // bad check digit
		"2707356744":        "", // bad check digit
		"dune":              "",
		"12345":             "",
	}
	for in, want := range cases {
		got, ok := NormalizeISBN(in)
		if want == "" {
			if ok {
				t.Errorf("NormalizeISBN(%q) = %q, want invalid", in, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("NormalizeISBN(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}

// sqliteTokens tokenizes each string with SQLite's own FTS5 tokenizer.
func sqliteTokens(t testing.TB, ss []string) [][]string {
	db, err := sql.Open("sqlite", "file::memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE VIRTUAL TABLE t USING fts5(x, tokenize="unicode61 remove_diacritics 2")`); err != nil {
		t.Fatal(err)
	}
	tx, _ := db.Begin()
	for i, s := range ss {
		if _, err := tx.Exec("INSERT INTO t(rowid, x) VALUES(?, ?)", i+1, s); err != nil {
			t.Fatal(err)
		}
	}
	tx.Commit()
	db.Exec("CREATE VIRTUAL TABLE temp.v USING fts5vocab(main, t, instance)")
	rows, err := db.Query("SELECT term, doc, offset FROM temp.v")
	if err != nil {
		t.Fatal(err)
	}
	type tok struct {
		off  int
		term string
	}
	docs := make([][]tok, len(ss))
	for rows.Next() {
		var term string
		var doc int64
		var off int
		rows.Scan(&term, &doc, &off)
		docs[doc-1] = append(docs[doc-1], tok{off, term})
	}
	rows.Close()
	out := make([][]string, len(ss))
	for i, d := range docs {
		sort.Slice(d, func(a, b int) bool { return d[a].off < d[b].off })
		for _, x := range d {
			out[i] = append(out[i], x.term)
		}
	}
	return out
}

// TestTokensMatchSQLite checks the Go normaliser against SQLite's tokenizer on
// awkward strings.
func TestTokensMatchSQLite(t *testing.T) {
	ss := []string{
		"L'Étranger", "Œuvres complètes de Molière", "Bjørn Łódź Đorđe ıstanbul", "Straße Þór Ðiðrik",
		"E=mc² ½ ¼ ①", "Ide\u0301es fi\u0303n", "Ǆemal ǅ", "ﬁnance ﬂower", "ＡＢＣ　ｄｅｆ", "İstanbul",
		"Ἀριστοτέλης Ὅμηρος", "Преступление Ёлка", "مرحبا", "שלום", "हिन्दी", "海辺のカフカ", "Ạ ẞ ǰ",
		"tab\there", "zero\u200bwidth", "soft\u00adhyphen", "nbsp\u00a0space", "emoji 📚 books",
	}
	want := sqliteTokens(t, ss)
	for i, s := range ss {
		if got := Tokens(s); !reflect.DeepEqual(got, want[i]) {
			t.Errorf("Tokens(%q) = %q, SQLite gives %q", s, got, want[i])
		}
	}
}

// TestTokensMatchRealTitles compares the normaliser with SQLite on every
// title and author string of the prototype file (skipped when it is absent).
func TestTokensMatchRealTitles(t *testing.T) {
	path := os.Getenv("OLSEARCH_DB")
	if path == "" {
		path = "../../work/v2_1000000.db"
	}
	if _, err := os.Stat(path); err != nil || testing.Short() {
		t.Skip("prototype file not available")
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT title || ' ' || coalesce(authors,'') FROM work WHERE id % 10 = 0")
	if err != nil {
		t.Fatal(err)
	}
	var ss []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		ss = append(ss, s)
	}
	rows.Close()
	want := sqliteTokens(t, ss)
	bad := 0
	for i, s := range ss {
		if got := Tokens(s); !reflect.DeepEqual(got, want[i]) {
			if bad < 10 {
				t.Errorf("Tokens(%q) = %q, SQLite gives %q", s, got, want[i])
			}
			bad++
		}
	}
	t.Logf("%d strings compared, %d differ", len(ss), bad)
}

func TestParsePages(t *testing.T) {
	cases := map[string]int{
		"xii, 320 p.":               320,
		"1 vol. (743 p.) ; 19 cm":   743,
		"[320] p.":                  320,
		"320 pages":                 320,
		"320":                       320,
		"2 vol. (320, 412 p.)":      412,
		"1 vol. (non paginé)":       0,
		"0":                         0,
		"":                          0,
		"ix, 210 p. : ill. ; 24 cm": 210,
	}
	for in, want := range cases {
		if got := ParsePages(in); got != want {
			t.Errorf("ParsePages(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestVolumeOf(t *testing.T) {
	for in, want := range map[string]string{
		"Monstress, Vol. 1":            "1",
		"Le Combat ordinaire, tome 02": "2",
		"The Way of Kings, Book 1: x":  "1",
		"Monstress Book Two":           "",
		"1984":                         "",
		"Vol. 3":                       "",
	} {
		if got := VolumeOf(in); got != want {
			t.Errorf("VolumeOf(%q) = %q, want %q", in, got, want)
		}
	}
}
